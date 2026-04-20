package polymarket

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	polymarket "github.com/GoPolymarket/polymarket-go-sdk"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/auth"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/clobtypes"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/ws"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/gamma"
	"liujie/backend/internal/config"
	"liujie/backend/internal/models"
)

type Service struct {
	root       *polymarket.Client
	authedRoot *polymarket.Client // WithAuth clone: CLOB + CLOBWS share credentials
	gamma      gamma.Client
	clob       clob.Client
	signer     auth.Signer
	apiKey     *auth.APIKey
	authed     clob.Client
	hasAuth    bool
}

func NewService(cfg config.Config) (*Service, error) {
	// SDK CLOB WS uses gorilla/websocket default dialer, which reads proxy from env.
	// Keep WS and HTTP proxy independently configurable.
	if cfg.PolymarketWSProxy != "" {
		_ = os.Setenv("HTTPS_PROXY", cfg.PolymarketWSProxy)
		_ = os.Setenv("HTTP_PROXY", cfg.PolymarketWSProxy)
	}

	sdkCfg := polymarket.DefaultConfig()
	sdkCfg.Timeout = 3 * time.Second
	httpClient := &http.Client{Timeout: sdkCfg.Timeout}
	if cfg.PolymarketHTTPProxy != "" {
		proxyURL, err := url.Parse(cfg.PolymarketHTTPProxy)
		if err != nil {
			return nil, fmt.Errorf("invalid POLYMARKET_HTTP_PROXY: %w", err)
		}
		httpClient.Transport = &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		}
	}
	sdkCfg.HTTPClient = httpClient
	root := polymarket.NewClient(
		polymarket.WithConfig(sdkCfg),
		polymarket.WithUseServerTime(true),
	)
	svc := &Service{
		root:  root,
		gamma: root.Gamma,
		clob:  root.CLOB,
	}

	if cfg.PolymarketPK != "" &&
		cfg.PolymarketAPIKey != "" &&
		cfg.PolymarketAPISecret != "" &&
		cfg.PolymarketPassphrase != "" {
		signer, err := auth.NewPrivateKeySigner(cfg.PolymarketPK, cfg.PolymarketChainID)
		if err != nil {
			return nil, fmt.Errorf("build signer: %w", err)
		}
		apiKey := &auth.APIKey{
			Key:        cfg.PolymarketAPIKey,
			Secret:     cfg.PolymarketAPISecret,
			Passphrase: cfg.PolymarketPassphrase,
		}
		svc.signer = signer
		svc.apiKey = apiKey
		svc.authedRoot = root.WithAuth(signer, apiKey)
		svc.authed = svc.authedRoot.CLOB
		svc.hasAuth = true
	}

	return svc, nil
}

func (s *Service) Events(ctx context.Context, req *gamma.EventsRequest) ([]gamma.Event, error) {
	return s.gamma.Events(ctx, req)
}

func (s *Service) EventBySlug(ctx context.Context, slug string) (*gamma.Event, error) {
	return s.gamma.EventBySlug(ctx, &gamma.EventBySlugRequest{Slug: slug})
}

func (s *Service) MarketByID(ctx context.Context, id string) (*gamma.Market, error) {
	return s.gamma.MarketByID(ctx, &gamma.MarketByIDRequest{ID: id})
}

func (s *Service) Markets(ctx context.Context, req *gamma.MarketsRequest) ([]gamma.Market, error) {
	return s.gamma.Markets(ctx, req)
}

func (s *Service) EventsAll(ctx context.Context, req *gamma.EventsRequest) ([]gamma.Event, error) {
	return s.gamma.EventsAll(ctx, req)
}

func (s *Service) GetQuote(ctx context.Context, tokenID string) (models.Quote, error) {
	mid, err := s.clob.Midpoint(ctx, &clobtypes.MidpointRequest{TokenID: tokenID})
	if err != nil {
		return models.Quote{}, err
	}
	buy, _ := s.clob.Price(ctx, &clobtypes.PriceRequest{TokenID: tokenID, Side: "BUY"})
	sell, _ := s.clob.Price(ctx, &clobtypes.PriceRequest{TokenID: tokenID, Side: "SELL"})

	q := models.Quote{TokenID: tokenID}
	q.Midpoint, _ = strconv.ParseFloat(mid.Midpoint, 64)
	if buy.Price != "" {
		q.BuyPrice, _ = strconv.ParseFloat(buy.Price, 64)
		q.BestAsk = q.BuyPrice
	}
	if sell.Price != "" {
		q.SellPrice, _ = strconv.ParseFloat(sell.Price, 64)
		q.BestBid = q.SellPrice
	}
	return q, nil
}

func (s *Service) GetDepth(ctx context.Context, tokenID string) (bidDepth float64, askDepth float64, err error) {
	book, err := s.clob.OrderBook(ctx, &clobtypes.BookRequest{TokenID: tokenID})
	if err != nil {
		return 0, 0, err
	}
	sumDepth := func(levels []clobtypes.PriceLevel) float64 {
		max := 5
		if len(levels) < max {
			max = len(levels)
		}
		var total float64
		for i := 0; i < max; i++ {
			size, _ := strconv.ParseFloat(levels[i].Size, 64)
			price, _ := strconv.ParseFloat(levels[i].Price, 64)
			total += size * price
		}
		return total
	}
	return sumDepth(book.Bids), sumDepth(book.Asks), nil
}

func (s *Service) PlaceOrder(ctx context.Context, req models.PlaceOrderRequest) (*clobtypes.OrderResponse, error) {
	if !s.hasAuth {
		return nil, errors.New("trading credentials are missing: set POLYMARKET_PK/API_KEY/API_SECRET/API_PASSPHRASE")
	}
	side := req.Side
	if side == "" {
		side = "BUY"
	}
	orderType := clobtypes.OrderTypeGTC
	if req.OrderType != "" {
		orderType = clobtypes.OrderType(req.OrderType)
	}

	builder := clob.NewOrderBuilder(s.authed, s.signer).
		TokenID(req.TokenID).
		Side(side).
		AmountUSDC(req.AmountUSDC).
		OrderType(orderType)

	var err error
	if req.Price > 0 {
		order, buildErr := builder.Price(req.Price).Build()
		if buildErr != nil {
			return nil, buildErr
		}
		resp, createErr := s.authed.CreateOrder(ctx, order)
		if createErr != nil {
			return nil, createErr
		}
		return &resp, nil
	} else {
		var signable *clobtypes.SignableOrder
		signable, err = builder.BuildMarket()
		if err != nil {
			return nil, err
		}
		resp, createErr := s.authed.CreateOrderFromSignable(ctx, signable)
		if createErr != nil {
			return nil, createErr
		}
		return &resp, nil
	}
	return nil, errors.New("unexpected order path")
}

func (s *Service) GetOrder(ctx context.Context, id string) (*clobtypes.OrderResponse, error) {
	if !s.hasAuth {
		return nil, errors.New("trading credentials are missing")
	}
	resp, err := s.authed.Order(ctx, id)
	if err != nil {
		return nil, err
	}
	out := clobtypes.OrderResponse(resp)
	return &out, nil
}

// CLOBWS returns the authenticated CLOB WebSocket client (market + user streams).
// Returns an error when trading credentials are not configured.
func (s *Service) CLOBWS() (ws.Client, error) {
	if !s.hasAuth || s.authedRoot == nil {
		return nil, errors.New("trading credentials are missing: set POLYMARKET_PK/API_KEY/API_SECRET/API_PASSPHRASE")
	}
	if s.authedRoot.CLOBWS == nil {
		return nil, errors.New("CLOB websocket client is not initialized")
	}
	return s.authedRoot.CLOBWS, nil
}

// PublicCLOBWS returns the public market WebSocket client (BBO / orderbook; no auth).
func (s *Service) PublicCLOBWS() (ws.Client, error) {
	if s.root == nil || s.root.CLOBWS == nil {
		return nil, errors.New("CLOB websocket client is not initialized")
	}
	return s.root.CLOBWS, nil
}

// CancelAll cancels all open orders for the authenticated account.
func (s *Service) CancelAll(ctx context.Context) (clobtypes.CancelAllResponse, error) {
	if !s.hasAuth {
		return clobtypes.CancelAllResponse{}, errors.New("trading credentials are missing")
	}
	return s.authed.CancelAll(ctx)
}

// PlaceMarketSellShares submits a market SELL for a share amount (FAK by default).
func (s *Service) PlaceMarketSellShares(ctx context.Context, tokenID string, shares float64, orderType clobtypes.OrderType) (*clobtypes.OrderResponse, error) {
	if !s.hasAuth {
		return nil, errors.New("trading credentials are missing")
	}
	if tokenID == "" || shares <= 0 {
		return nil, errors.New("tokenId and positive shares are required")
	}
	ot := orderType
	if ot == "" {
		ot = clobtypes.OrderTypeFAK
	}
	signable, err := clob.NewOrderBuilder(s.authed, s.signer).
		TokenID(tokenID).
		Side("SELL").
		AmountShares(shares).
		OrderType(ot).
		BuildMarket()
	if err != nil {
		return nil, err
	}
	resp, err := s.authed.CreateOrderFromSignable(ctx, signable)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}
