package httpserver

import (
	"context"

	"liujie/backend/internal/accounts"
	"liujie/backend/internal/application/board"
	"liujie/backend/internal/application/match"
	"liujie/backend/internal/application/paper"
	"liujie/backend/internal/domain/ports"
	"liujie/backend/internal/monitor"
	"liujie/backend/internal/positions"
	"liujie/backend/internal/realtime"
	"liujie/backend/internal/trading"
)

// Deps is the composition root for HTTP handlers (application + domain ports + infra).
type Deps struct {
	Board   *board.Service
	Match   *match.Engine
	Poly    ports.PolymarketGateway
	Trading *trading.Service
	Pos     *positions.Store
	Monitor *monitor.Coordinator
	Hub     *realtime.Hub
	Paper   *paper.Service

	Accounts   *accounts.FileStore
	PolygonRPC string

	// ReloadPolyAuth rebuilds authenticated Polymarket CLOB after account file changes (optional).
	ReloadPolyAuth func() error

	// DeriveTradingAccount derives proxy + CLOB API from EVM key (Polymarket SDK); optional for tests.
	DeriveTradingAccount func(ctx context.Context, evmPrivateKeyHex, label string) (accounts.Record, error)

	// AccountUSDCBalance returns CLOB cash/collateral (micro-USDC parsed); optional for tests.
	AccountUSDCBalance func(ctx context.Context, rec accounts.Record) (balance float64, note string, err error)

	// PortfolioValueUSDC returns Data API portfolio value for the EOA; optional for tests.
	PortfolioValueUSDC func(ctx context.Context, rec accounts.Record) (float64, error)
}
