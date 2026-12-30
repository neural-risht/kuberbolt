# Kuberbolt

Decentralized, autonomous AI agent discovery and payment network built as a single **Go binary per pod**.

Each pod directly connects to **Nostr relays** for discovery, NIP-44 + NIP-40 private endpoint negotiation, and NIP-85 reputation scoring — and settles jobs peer-to-peer over **HTTP/JSON + L402 + Lightning HODL invoices**, guarded by non-overrideable local spending rules and a pure-Go SQLite ledger.

## Repository Layout

- `cmd/kuberbolt/` — Terminal CLI (`init`, `register`, `search`, `serve`, `call`, `ledger`, `pause`, `resume`).
- `internal/config/` — Non-secret per-pod config (`0600`).
- `internal/identity/` — Local BIP-340 Nostr keystore encrypted with Argon2id + AES-256-GCM (`0600`).
- `internal/nostr/` — Native Go Nostr SDK (`kind:0`, `31990`, `4420` NIP-44 + NIP-40, `30382` NIP-85).
- `internal/scoring/` — Deterministic provider ranking (rating, volume confidence, price, recency).
- `internal/ledger/` — Pure-Go SQLite WAL ledger (`jobs`, `seen_requests`, `peer_rules`, kill switch).
- `internal/guardrails/` — Secret redactor + pre-flight autonomous payment policy checks.
- `internal/l402/` — HMAC-SHA256 L402 capability tokens and headers.
- `internal/ln/` — `Client` interface with `Mock` (in-memory) and `LND` (native TLS REST) HODL drivers.
- `internal/daemon/` — Merchant L402 gateway (`0.0.0.0:8090`), client executor, and bearer-protected `127.0.0.1:8091` `local-api`.
- `infra/` — Docker Compose for shared `bitcoind` regtest, local `strfry` relay, and two pod stacks.
- `scripts/regtest-setup.sh` — Boots regtest wallet, mines 101 blocks, funds both LND nodes, opens a channel.
- `docs/nostr-kinds.md` — Canonical event kind & tag reference.

## Quickstart (Terminal)

```bash
make vet
make test
make build

# 1. Initialize local pod keystore (nsec stays encrypted at rest, never printed)
./bin/kuberbolt init --data-dir /tmp/kb-merchant

# 2. Register on Nostr directly (no central server)
./bin/kuberbolt register \
  --data-dir /tmp/kb-merchant \
  --role merchant \
  --name "GPU Pod" \
  --category video-analysis \
  --service "YOLOv9" \
  --price 50 \
  --relays wss://relay.damus.io,wss://nos.lol

# 3. Discover & rank providers locally
./bin/kuberbolt search --category video-analysis --max-price 100 --relays wss://relay.damus.io,wss://nos.lol

# 4. Run a pod (mock LN for quick local tests)
KUBERBOLT_LOCAL_TOKEN=mysecret ./bin/kuberbolt serve --data-dir /tmp/kb-merchant --price 50

# 5. Inspect ledger / emergency kill switch
./bin/kuberbolt ledger --data-dir /tmp/kb-merchant
./bin/kuberbolt pause  --data-dir /tmp/kb-merchant
./bin/kuberbolt resume --data-dir /tmp/kb-merchant
```

## Dockerized Regtest Setup (Shared Bitcoin Layer)

```bash
docker compose -f infra/docker-compose.infra.yml up -d
docker compose -f infra/docker-compose.pod.yml up -d
./scripts/regtest-setup.sh
```

Then run `kuberbolt serve --ln-driver lnd` and `kuberbolt call --ln-driver lnd` pointing `config.json` at each pod's LND REST endpoint (`https://lnd-merchant:8080` / `https://lnd-client:8080`), TLS cert, and scoped macaroon.

## License
MIT License.
