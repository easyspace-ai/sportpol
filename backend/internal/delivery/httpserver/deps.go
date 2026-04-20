package httpserver

import (
	"liujie/backend/internal/application/board"
	"liujie/backend/internal/application/match"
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
}
