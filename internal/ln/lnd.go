package ln

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// LND talks to an LND node over its built-in REST API using TLS and a scoped hex macaroon.
// Using REST instead of gRPC avoids pulling in lightningnetwork/lnd + protobuf dependencies.
type LND struct {
	endpoint    string
	macaroonHex string
	http        *http.Client

	mu        sync.Mutex
	preimages map[string]string // paymentHashHex -> preimageHex (ponytail: in-memory; persist if merchant restarts mid-job)
}

func NewLND(endpoint, tlsCertPath, macaroonPath string) (*LND, error) {
	endpoint = strings.TrimRight(endpoint, "/")
	if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		endpoint = "https://" + endpoint
	}
	macBytes, err := os.ReadFile(macaroonPath)
	if err != nil {
		return nil, fmt.Errorf("read LND macaroon: %w", err)
	}
	pool := x509.NewCertPool()
	certPEM, err := os.ReadFile(tlsCertPath)
	if err != nil {
		return nil, fmt.Errorf("read LND TLS cert: %w", err)
	}
	if !pool.AppendCertsFromPEM(certPEM) {
		return nil, errors.New("invalid LND TLS certificate PEM")
	}
	return &LND{
		endpoint:    endpoint,
		macaroonHex: hex.EncodeToString(macBytes),
		http: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
			},
		},
		preimages: make(map[string]string),
	}, nil
}

func (l *LND) do(ctx context.Context, method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, l.endpoint+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Grpc-Metadata-macaroon", l.macaroonHex)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := l.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("LND %s %s returned HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// CheckNode verifies connectivity and sync status via GET /v1/getinfo.
func (l *LND) CheckNode(ctx context.Context) (alias string, synced bool, err error) {
	var info struct {
		Alias         string `json:"alias"`
		SyncedToChain bool   `json:"synced_to_chain"`
	}
	if err := l.do(ctx, http.MethodGet, "/v1/getinfo", nil, &info); err != nil {
		return "", false, err
	}
	return info.Alias, info.SyncedToChain, nil
}

func (l *LND) AddHoldInvoice(ctx context.Context, amountSats int64, memo string, timeout time.Duration) (HoldInvoice, error) {
	if amountSats <= 0 {
		return HoldInvoice{}, errors.New("amount must be positive")
	}
	var pre [32]byte
	if _, err := rand.Read(pre[:]); err != nil {
		return HoldInvoice{}, err
	}
	sum := sha256.Sum256(pre[:])
	hashHex := hex.EncodeToString(sum[:])

	var resp struct {
		PaymentRequest string `json:"payment_request"`
	}
	err := l.do(ctx, http.MethodPost, "/v2/invoices/hodl", map[string]any{
		"memo":   memo,
		"hash":   base64.StdEncoding.EncodeToString(sum[:]),
		"value":  fmt.Sprintf("%d", amountSats),
		"expiry": fmt.Sprintf("%d", int64(timeout.Seconds())),
	}, &resp)
	if err != nil {
		return HoldInvoice{}, err
	}

	l.mu.Lock()
	l.preimages[hashHex] = hex.EncodeToString(pre[:])
	l.mu.Unlock()
	return HoldInvoice{
		PaymentHash: hashHex,
		Invoice:     resp.PaymentRequest,
		AmountSats:  amountSats,
		ExpiresAt:   time.Now().Add(timeout),
	}, nil
}

func (l *LND) PayHoldInvoice(ctx context.Context, invoice string, maxFeeSats int64) (PaymentReceipt, error) {
	var resp struct {
		PaymentError    string `json:"payment_error"`
		PaymentHash     string `json:"payment_hash"`
		PaymentPreimage string `json:"payment_preimage"`
		PaymentRoute    struct {
			TotalFees string `json:"total_fees"`
		} `json:"payment_route"`
	}
	err := l.do(ctx, http.MethodPost, "/v1/channels/transactions", map[string]any{
		"payment_request": invoice,
		"fee_limit":       map[string]string{"fixed": fmt.Sprintf("%d", maxFeeSats)},
	}, &resp)
	if err != nil {
		return PaymentReceipt{}, err
	}
	if resp.PaymentError != "" {
		return PaymentReceipt{}, fmt.Errorf("LND payment error: %s", resp.PaymentError)
	}
	hashBytes, _ := base64.StdEncoding.DecodeString(resp.PaymentHash)
	preBytes, _ := base64.StdEncoding.DecodeString(resp.PaymentPreimage)
	var fee int64
	_, _ = fmt.Sscanf(resp.PaymentRoute.TotalFees, "%d", &fee)
	return PaymentReceipt{
		PaymentHash: hex.EncodeToString(hashBytes),
		Preimage:    hex.EncodeToString(preBytes),
		FeeSats:     fee,
	}, nil
}

func (l *LND) SettleInvoice(ctx context.Context, paymentHash string) error {
	l.mu.Lock()
	preHex, ok := l.preimages[paymentHash]
	l.mu.Unlock()
	if !ok {
		return errors.New("preimage not found for payment hash")
	}
	preBytes, err := hex.DecodeString(preHex)
	if err != nil {
		return err
	}
	if err := l.do(ctx, http.MethodPost, "/v2/invoices/settle", map[string]string{
		"preimage": base64.StdEncoding.EncodeToString(preBytes),
	}, nil); err != nil {
		return err
	}
	l.mu.Lock()
	delete(l.preimages, paymentHash)
	l.mu.Unlock()
	return nil
}

func (l *LND) CancelInvoice(ctx context.Context, paymentHash string) error {
	hashBytes, err := hex.DecodeString(paymentHash)
	if err != nil {
		return err
	}
	if err := l.do(ctx, http.MethodPost, "/v2/invoices/cancel", map[string]string{
		"payment_hash": base64.StdEncoding.EncodeToString(hashBytes),
	}, nil); err != nil {
		return err
	}
	l.mu.Lock()
	delete(l.preimages, paymentHash)
	l.mu.Unlock()
	return nil
}

func (l *LND) GetInvoiceState(ctx context.Context, paymentHash string) (string, error) {
	hashBytes, err := hex.DecodeString(paymentHash)
	if err != nil {
		return "", err
	}
	var resp struct {
		State string `json:"state"`
	}
	path := "/v2/invoices/lookup?payment_hash=" + base64.URLEncoding.EncodeToString(hashBytes)
	if err := l.do(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return "", err
	}
	switch strings.ToUpper(resp.State) {
	case "OPEN":
		return InvoiceOpen, nil
	case "ACCEPTED":
		return InvoiceAccepted, nil
	case "SETTLED":
		return InvoiceSettled, nil
	case "CANCELED", "CANCELLED":
		return InvoiceCancelled, nil
	default:
		return strings.ToLower(resp.State), nil
	}
}
