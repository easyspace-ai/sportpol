package trading

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/clobtypes"
	"liujie/backend/internal/domain/ports"
	"liujie/backend/internal/models"
	"liujie/backend/internal/store"
)

type Service struct {
	poly ports.PolymarketGateway
	db   *store.MemoryStore
}

func NewService(poly ports.PolymarketGateway, db *store.MemoryStore) *Service {
	return &Service{poly: poly, db: db}
}

func (s *Service) PlaceOrder(ctx context.Context, req models.PlaceOrderRequest, idempotencyKey string) (*clobtypes.OrderResponse, error) {
	if req.TokenID == "" {
		return nil, errors.New("tokenId is required")
	}
	if req.AmountUSDC <= 0 {
		return nil, errors.New("amountUsdc must be > 0")
	}

	if idempotencyKey != "" {
		if rec, ok := s.db.Get(idempotencyKey); ok {
			if rec.Response != nil {
				return rec.Response, nil
			}
			return nil, fmt.Errorf("previous request failed: %s", rec.Error)
		}
	}

	quote, err := s.poly.GetQuote(ctx, req.TokenID)
	if err != nil {
		return nil, fmt.Errorf("pre-trade quote failed: %w", err)
	}
	if quote.BuyPrice > 0 && quote.BuyPrice < 0.01 {
		return nil, errors.New("risk guard: token buy price too low")
	}
	if quote.BuyPrice > 0.99 {
		return nil, errors.New("risk guard: token buy price too high")
	}

	if req.DryRun {
		fake := &clobtypes.OrderResponse{
			ID:        "dry-run",
			Status:    "DRY_RUN",
			AssetID:   req.TokenID,
			Side:      req.Side,
			Price:     fmt.Sprintf("%.6f", req.Price),
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		s.save(idempotencyKey, req, fake, nil)
		return fake, nil
	}

	resp, err := s.poly.PlaceOrder(ctx, req)
	s.save(idempotencyKey, req, resp, err)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func (s *Service) GetOrder(ctx context.Context, orderID string) (*clobtypes.OrderResponse, error) {
	return s.poly.GetOrder(ctx, orderID)
}

// MarketSellShares places a market SELL for outcome shares (FAK).
func (s *Service) MarketSellShares(ctx context.Context, tokenID string, shares float64, dryRun bool) (*clobtypes.OrderResponse, error) {
	if tokenID == "" || shares <= 0 {
		return nil, errors.New("tokenId and positive shares are required")
	}
	if dryRun {
		return &clobtypes.OrderResponse{
			ID:        "dry-run-sell",
			Status:    "DRY_RUN",
			AssetID:   tokenID,
			Side:      "SELL",
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}, nil
	}
	return s.poly.PlaceMarketSellShares(ctx, tokenID, shares, clobtypes.OrderTypeFAK)
}

// CancelAllOrders cancels every open order for the authenticated account.
func (s *Service) CancelAllOrders(ctx context.Context) error {
	_, err := s.poly.CancelAll(ctx)
	return err
}

func (s *Service) save(key string, req models.PlaceOrderRequest, resp *clobtypes.OrderResponse, err error) {
	if key == "" {
		return
	}
	rec := store.OrderRecord{
		IdempotencyKey: key,
		CreatedAt:      time.Now().UTC(),
		Request: map[string]any{
			"tokenId":    req.TokenID,
			"side":       req.Side,
			"amountUsdc": req.AmountUSDC,
			"price":      req.Price,
			"orderType":  req.OrderType,
			"dryRun":     req.DryRun,
		},
		Response: resp,
	}
	if err != nil {
		rec.Error = err.Error()
	}
	s.db.Save(key, rec)
}
