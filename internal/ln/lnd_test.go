package ln

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLNDRESTDriverOverTLS(t *testing.T) {
	const wantMacHex = "deadbeef"
	var lastState string

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Grpc-Metadata-macaroon") != wantMacHex {
			http.Error(w, "bad macaroon", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/getinfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"alias": "regtest-node", "synced_to_chain": true})
		case "/v2/invoices/hodl":
			lastState = "OPEN"
			_ = json.NewEncoder(w).Encode(map[string]string{"payment_request": "lnbcrt50n1test"})
		case "/v1/channels/transactions":
			lastState = "ACCEPTED"
			pre := make([]byte, 32)
			pre[0] = 7
			sum := sha256.Sum256(pre)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"payment_hash":     base64.StdEncoding.EncodeToString(sum[:]),
				"payment_preimage": base64.StdEncoding.EncodeToString(pre),
				"payment_route":    map[string]string{"total_fees": "2"},
			})
		case "/v2/invoices/lookup":
			_ = json.NewEncoder(w).Encode(map[string]string{"state": lastState})
		case "/v2/invoices/settle":
			lastState = "SETTLED"
			w.WriteHeader(http.StatusOK)
		case "/v2/invoices/cancel":
			lastState = "CANCELED"
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	certPath := filepath.Join(dir, "tls.cert")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	macBytes, _ := hex.DecodeString(wantMacHex)
	macPath := filepath.Join(dir, "kuberbolt.macaroon")
	if err := os.WriteFile(macPath, macBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	client, err := NewLND(srv.URL, certPath, macPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	alias, synced, err := client.CheckNode(ctx)
	if err != nil || alias != "regtest-node" || !synced {
		t.Fatalf("CheckNode unexpected: alias=%s synced=%v err=%v", alias, synced, err)
	}

	inv, err := client.AddHoldInvoice(ctx, 50, "job-1", time.Minute)
	if err != nil || inv.Invoice != "lnbcrt50n1test" {
		t.Fatalf("AddHoldInvoice failed: %+v err=%v", inv, err)
	}
	if _, err := client.PayHoldInvoice(ctx, inv.Invoice, 10); err != nil {
		t.Fatal(err)
	}
	if state, err := client.GetInvoiceState(ctx, inv.PaymentHash); err != nil || state != InvoiceAccepted {
		t.Fatalf("expected accepted, got %s (err=%v)", state, err)
	}
	if err := client.SettleInvoice(ctx, inv.PaymentHash); err != nil {
		t.Fatal(err)
	}
	if state, err := client.GetInvoiceState(ctx, inv.PaymentHash); err != nil || state != InvoiceSettled {
		t.Fatalf("expected settled, got %s (err=%v)", state, err)
	}
}
