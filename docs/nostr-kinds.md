# Kuberbolt Nostr Event Kinds

| Event | Kind | Standard | Tags | Content |
|---|---|---|---|---|
| Profile | `0` | NIP-01 | `[]` | JSON `{ name, about, lud16 }` |
| Service Listing | `31990` | NIP-89 | `["d", "<author_pubkey_hex>"]`, `["t", "kuberbolt/<normalized-category>"]` | JSON `{ service_name, service_description, category, price_sats, price_unit }` |
| Private Handshake | `4420` | Regular stored + NIP-44 v2 + NIP-40 | `["p", "<peer_pubkey_hex>"]`, `["expiration", "<unix_ts_now_plus_5m>"]` | NIP-44 v2 encrypted JSON `{ action, job_id, host, port }` |
| Reputation Assertion | `30382` | NIP-85 | `["d", "<target_pubkey_hex>:<job_id>"]`, `["p", "<target_pubkey_hex>"]`, `["job_id", "<job_id>"]`, `["rating", "<1..5>"]` | Optional plaintext review comment |

## Notes
- Tags passed to `#t` are normalized: lowercased, trimmed, `_` and spaces replaced with `-`.
- `kind:4420` is used instead of ephemeral `kind:21000` so relays briefly store handshakes for reconnecting pods while NIP-40 `expiration` cleans them up after 5 minutes. Expiration is also enforced locally by the Go SDK.
- No private keys, Lightning credentials, L402 tokens, preimages, or live endpoints ever appear in public events.
