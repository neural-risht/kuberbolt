#!/usr/bin/env bash
set -euo pipefail

# Guided regtest bootstrap: creates bitcoind wallet, mines 101 blocks,
# funds lnd-client & lnd-merchant, and opens a channel for HODL invoices.
BTC="docker exec kuberbolt-bitcoind bitcoin-cli -regtest -rpcuser=kuberbolt -rpcpassword=kuberbolt-regtest-pass"
LND_M="docker exec kuberbolt-lnd-merchant lncli --network=regtest"
LND_C="docker exec kuberbolt-lnd-client lncli --network=regtest"

echo "1) Creating/loading bitcoind regtest wallet..."
$BTC createwallet kuberbolt >/dev/null 2>&1 || $BTC loadwallet kuberbolt >/dev/null 2>&1 || true

MINER_ADDR=$($BTC getnewaddress)
echo "2) Mining 101 blocks to $MINER_ADDR..."
$BTC generatetoaddress 101 "$MINER_ADDR" >/dev/null

echo "3) Funding lnd-client and lnd-merchant..."
C_ADDR=$($LND_C newaddress p2wkh | grep -o '"address": *"[^"]*"' | cut -d'"' -f4)
M_ADDR=$($LND_M newaddress p2wkh | grep -o '"address": *"[^"]*"' | cut -d'"' -f4)
$BTC sendtoaddress "$C_ADDR" 1 >/dev/null
$BTC sendtoaddress "$M_ADDR" 1 >/dev/null
$BTC generatetoaddress 6 "$MINER_ADDR" >/dev/null

echo "4) Connecting lnd-client -> lnd-merchant and opening 500,000 sat channel..."
M_PK=$($LND_M getinfo | grep -o '"identity_pubkey": *"[^"]*"' | cut -d'"' -f4)
$LND_C connect "${M_PK}@lnd-merchant:9735" || true
$LND_C openchannel --node_key="$M_PK" --local_amt=500000
$BTC generatetoaddress 6 "$MINER_ADDR" >/dev/null

echo "Done! Verify with:"
echo "  $LND_C listchannels"
echo "  $LND_M listchannels"
