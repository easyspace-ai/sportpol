package risk

import (
	"context"

	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/clobtypes"
)

// Trader is the subset of trading used by the risk engine (mockable in tests).
type Trader interface {
	MarketSellShares(ctx context.Context, tokenID string, shares float64, dryRun bool) (*clobtypes.OrderResponse, error)
	CancelAllOrders(ctx context.Context) error
}
