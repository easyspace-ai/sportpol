#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"

echo "== Health =="
curl --max-time 5 -sS "$BASE_URL/health"
echo

echo "== Home Markets (NBA) =="
curl --max-time 15 -sS "$BASE_URL/api/home/markets?league=NBA&status=active" || true
echo

echo "== Resolve NBA Market (Lakers vs Warriors) =="
curl --max-time 15 -sS "$BASE_URL/markets/nba?home=Lakers&away=Warriors" || true
echo

echo "== Dry-run Order (expected to fail without valid token/market) =="
curl --max-time 20 -sS -X POST "$BASE_URL/orders" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: smoke-test-1" \
  -d '{"tokenId":"1","side":"BUY","amountUsdc":5,"dryRun":true}' || true
echo
