# NBA Trading Backend (Go)

Polymarket-first NBA trading backend that reuses the team mapping and market matching strategy from `polysniper`.

## Architecture (Gin + DDD)

| Layer | Path | Role |
|-------|------|------|
| **Delivery** | `internal/delivery/httpserver` | Gin routes, CORS, JSON (thin HTTP adapters) |
| **Application** | `internal/application/board`, `internal/application/match` | Use cases / orchestration |
| **Domain ports** | `internal/domain/ports` | Interfaces the app depends on (e.g. `PolymarketGateway`) |
| **Infrastructure** | `internal/infrastructure/polymarket` | Polymarket SDK adapter implementing ports |
| **Shared** | `internal/config`, `internal/models`, `internal/positions`, … | Config, DTOs, persistence helpers |

`cmd/server` composes infrastructure → application services → Gin router.

## Features

- NBA team mapping extracted into Go-loadable config (`internal/config/teams.json`)
- Polymarket-first matching funnel:
  - slug direct lookup
  - nba events fallback scan
  - winner-market filtering
- SDK-first integration (`polymarket-go-sdk`):
  - Gamma events/markets
  - CLOB quote (midpoint + buy/sell)
  - real order placement + order status query
- Basic risk guards + idempotency key support

## Endpoints

- `GET /health`
- `GET /api/home/markets?league=NBA&status=active`
- `GET /markets/nba?home=<team>&away=<team>`
- `GET /markets/nba/:marketId/quote` (Gin param; same URL shape as `/markets/nba/<id>/quote`)
- `POST /orders`
- `GET /orders/{orderId}`

## Environment

Create `.env` (or export env vars):

```bash
PORT=8080

# Logging (slog): console + optional file, text or JSON
LOG_LEVEL=INFO          # DEBUG | INFO | WARN | ERROR
LOG_FORMAT=text         # text | json
LOG_CONSOLE=true        # false to disable stdout (file-only if LOG_FILE set)
LOG_FILE=               # e.g. ./var/app.log — append mode

POLYMARKET_CHAIN_ID=137
POLYMARKET_GAMMA_API_URL=https://gamma-api.polymarket.com
POLYMARKET_CLOB_API_URL=https://clob.polymarket.com
POLYMARKET_HTTP_PROXY=http://127.0.0.1:15236
POLYMARKET_WS_PROXY=http://127.0.0.1:15236

# Required for real trading:
POLYMARKET_PK=
POLYMARKET_API_KEY=
POLYMARKET_API_SECRET=
POLYMARKET_API_PASSPHRASE=
```

## Run

```bash
cd backend
go mod tidy
go run ./cmd/server
```

## Example

```bash
curl "http://localhost:8080/api/home/markets?league=NBA&status=active"

curl "http://localhost:8080/markets/nba?home=Lakers&away=Warriors"

curl "http://localhost:8080/markets/nba/<marketId>/quote"

curl -X POST "http://localhost:8080/orders" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: demo-1" \
  -d '{"tokenId":"<tokenId>","side":"BUY","amountUsdc":5,"dryRun":true}'
```
