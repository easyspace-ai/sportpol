package polymarket

import "liujie/backend/internal/domain/ports"

// Compile-time check: Service is the Polymarket adapter for application ports.
var _ ports.PolymarketGateway = (*Service)(nil)
