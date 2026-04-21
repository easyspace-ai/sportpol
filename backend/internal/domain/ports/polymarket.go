package ports

import (
	"context"

	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/clobtypes"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/ws"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/gamma"
	"liujie/backend/internal/models"
)

// PolymarketGateway is the application-facing port for Gamma discovery + CLOB quotes/trading.
// Implemented by infrastructure/polymarket.Service (hexagonal adapter).
type PolymarketGateway interface {
	EventsAll(ctx context.Context, req *gamma.EventsRequest) ([]gamma.Event, error)
	Events(ctx context.Context, req *gamma.EventsRequest) ([]gamma.Event, error)
	EventBySlug(ctx context.Context, slug string) (*gamma.Event, error)
	MarketByID(ctx context.Context, id string) (*gamma.Market, error)
	GetQuote(ctx context.Context, tokenID string) (models.Quote, error)
	GetDepth(ctx context.Context, tokenID string) (bidDepth float64, askDepth float64, err error)
	PlaceOrder(ctx context.Context, req models.PlaceOrderRequest) (*clobtypes.OrderResponse, error)
	GetOrder(ctx context.Context, id string) (*clobtypes.OrderResponse, error)
	PlaceMarketSellShares(ctx context.Context, tokenID string, shares float64, orderType clobtypes.OrderType) (*clobtypes.OrderResponse, error)
	CancelAll(ctx context.Context) (clobtypes.CancelAllResponse, error)
	// ListOrders returns authenticated CLOB orders (open + history per API filters).
	ListOrders(ctx context.Context, req *clobtypes.OrdersRequest) (clobtypes.OrdersResponse, error)
	// ListTrades returns authenticated CLOB trades.
	ListTrades(ctx context.Context, req *clobtypes.TradesRequest) (clobtypes.TradesResponse, error)
	PublicCLOBWS() (ws.Client, error)
	CLOBWS() (ws.Client, error)
}
