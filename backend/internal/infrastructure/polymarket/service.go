package polymarket

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	polymarket "github.com/GoPolymarket/polymarket-go-sdk"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/auth"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/clobtypes"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/ws"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/data"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/gamma"
	"github.com/GoPolymarket/polymarket-go-sdk/pkg/types"
	"github.com/ethereum/go-ethereum/common"
	"liujie/backend/internal/accounts"
	"liujie/backend/internal/config"
	"liujie/backend/internal/models"
)

type Service struct {
	mu sync.RWMutex

	cfg          config.Config
	accountStore *accounts.FileStore

	root       *polymarket.Client
	authedRoot *polymarket.Client // WithAuth clone: CLOB + CLOBWS share credentials
	gamma      gamma.Client
	clob       clob.Client
	signer     auth.Signer
	apiKey     *auth.APIKey
	authed     clob.Client
	hasAuth    bool
}

// NewService builds the Gamma + public CLOB client, then applies trading auth from env
// merged with the default row in accountStore (when non-nil). Call ReloadTradingAuth after
// changing the default account so CLOB uses the new credentials without restarting.
func NewService(cfg config.Config, accountStore *accounts.FileStore) (*Service, error) {
	// SDK CLOB WS uses gorilla/websocket default dialer, which reads proxy from env.
	// Keep WS and HTTP proxy independently configurable.
	if cfg.PolymarketWSProxy != "" {
		_ = os.Setenv("HTTPS_PROXY", cfg.PolymarketWSProxy)
		_ = os.Setenv("HTTP_PROXY", cfg.PolymarketWSProxy)
	}

	sdkCfg := polymarket.DefaultConfig()
	// DeriveAPIKey and other CLOB calls may exceed a few seconds on slow networks.
	sdkCfg.Timeout = 60 * time.Second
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
		cfg:          cfg,
		accountStore: accountStore,
		root:         root,
		gamma:        root.Gamma,
		clob:         root.CLOB,
	}
	if err := svc.reloadAuth(); err != nil {
		return nil, err
	}
	return svc, nil
}

func (s *Service) reloadAuth() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	pk := s.cfg.PolymarketPK
	ak := s.cfg.PolymarketAPIKey
	ask := s.cfg.PolymarketAPISecret
	pp := s.cfg.PolymarketPassphrase
	if s.accountStore != nil {
		s.accountStore.OverlayConfig(&pk, &ak, &ask, &pp)
	}

	if pk == "" || ak == "" || ask == "" || pp == "" {
		s.hasAuth = false
		s.signer = nil
		s.apiKey = nil
		s.authedRoot = nil
		s.authed = nil
		return nil
	}

	signer, err := auth.NewPrivateKeySigner(pk, s.cfg.PolymarketChainID)
	if err != nil {
		s.hasAuth = false
		s.signer = nil
		s.apiKey = nil
		s.authedRoot = nil
		s.authed = nil
		return fmt.Errorf("build signer: %w", err)
	}
	apiKey := &auth.APIKey{
		Key:        ak,
		Secret:     ask,
		Passphrase: pp,
	}
	s.signer = signer
	s.apiKey = apiKey
	s.authedRoot = s.root.WithAuth(signer, apiKey)
	// Orders must use the same funder + signature type as BalanceAllowance (CollateralUSDCBalance),
	// otherwise UI shows Safe collateral ~$9 while CreateOrder debits a different context ~$1 (micro-USDC).
	funder, ferr := s.tradingFunderAddress(signer)
	if ferr != nil {
		s.hasAuth = false
		s.signer = nil
		s.apiKey = nil
		s.authedRoot = nil
		s.authed = nil
		return fmt.Errorf("resolve trading funder (Safe): %w", ferr)
	}
	s.authed = s.root.CLOB.WithAuth(signer, apiKey).
		WithSignatureType(auth.SignatureGnosisSafe).
		WithFunder(types.Address(funder))
	s.hasAuth = true
	return nil
}

// tradingFunderAddress is the Gnosis Safe (Polymarket "proxy") that holds CLOB collateral for this key.
func (s *Service) tradingFunderAddress(signer auth.Signer) (common.Address, error) {
	if s.accountStore != nil {
		if rec, ok := s.accountStore.Default(); ok {
			if h := strings.TrimSpace(rec.ProxyWalletAddress); h != "" {
				return common.HexToAddress(h), nil
			}
		}
	}
	return auth.DeriveSafeWalletForChain(signer.Address(), s.cfg.PolymarketChainID)
}

// ReloadTradingAuth re-merges env + default account row and rebuilds authenticated CLOB clients.
func (s *Service) ReloadTradingAuth() error {
	return s.reloadAuth()
}

// DeriveTradingAccount derives Polymarket proxy wallet + CLOB API credentials from an EVM private key.
func (s *Service) DeriveTradingAccount(ctx context.Context, evmPKHex, name string) (accounts.Record, error) {
	pk := accounts.NormalizePrivateKeyHex(evmPKHex)
	if pk == "" {
		return accounts.Record{}, fmt.Errorf("empty private key")
	}
	signer, err := auth.NewPrivateKeySigner(pk, s.cfg.PolymarketChainID)
	if err != nil {
		return accounts.Record{}, fmt.Errorf("invalid private key: %w", err)
	}
	eoa := signer.Address()
	// Polymarket 链上 USDC / 展示地址与 zengpol 一致：使用 Gnosis Safe（非 Proxy 工厂钱包）。
	// DeriveProxyWallet 会得到另一地址，余额会对不上。
	safe, err := auth.DeriveSafeWalletForChain(eoa, s.cfg.PolymarketChainID)
	if err != nil {
		return accounts.Record{}, fmt.Errorf("derive safe wallet: %w", err)
	}
	l1 := s.root.CLOB.WithAuth(signer, nil)
	resp, err := l1.DeriveAPIKey(ctx)
	if err != nil {
		return accounts.Record{}, fmt.Errorf("derive CLOB API key: %w", err)
	}
	return accounts.Record{
		Label:              strings.TrimSpace(name),
		EVMPrivateKey:      pk,
		EOAAddress:         eoa.Hex(),
		ProxyWalletAddress: safe.Hex(),
		APIKey:             resp.APIKey,
		APISecret:          resp.Secret,
		Passphrase:         resp.Passphrase,
		DerivedAt:          time.Now().Local().Format(time.RFC3339Nano),
	}, nil
}

// CollateralUSDCBalance returns Polymarket CLOB collateral balance (same path as zengpol verify_creds:
// BalanceAllowance COLLATERAL + GNOSIS_SAFE + funder = Safe). This matches the Polymarket UI, unlike
// raw Polygon USDC.e ERC20 balance on the Safe address.
func (s *Service) CollateralUSDCBalance(ctx context.Context, rec accounts.Record) (float64, string, error) {
	if !rec.HasCLOBCreds() {
		return 0, "", fmt.Errorf("missing CLOB API credentials")
	}
	pk := accounts.NormalizePrivateKeyHex(rec.EVMPrivateKey)
	if pk == "" {
		return 0, "", fmt.Errorf("empty private key")
	}
	signer, err := auth.NewPrivateKeySigner(pk, s.cfg.PolymarketChainID)
	if err != nil {
		return 0, "", err
	}
	apiKey := &auth.APIKey{
		Key:        rec.APIKey,
		Secret:     rec.APISecret,
		Passphrase: rec.Passphrase,
	}
	safeHex := strings.TrimSpace(rec.ProxyWalletAddress)
	var funder common.Address
	if safeHex != "" {
		funder = common.HexToAddress(safeHex)
	} else {
		safe, err := auth.DeriveSafeWalletForChain(signer.Address(), s.cfg.PolymarketChainID)
		if err != nil {
			return 0, "", err
		}
		funder = safe
	}
	sigType := int(auth.SignatureGnosisSafe)
	cl := s.root.CLOB.WithAuth(signer, apiKey).
		WithSignatureType(auth.SignatureGnosisSafe).
		WithFunder(types.Address(funder))
	resp, err := cl.BalanceAllowance(ctx, &clobtypes.BalanceAllowanceRequest{
		AssetType:       clobtypes.AssetTypeCollateral,
		SignatureType:   &sigType,
	})
	if err != nil {
		return 0, "", err
	}
	raw := strings.TrimSpace(resp.Balance)
	v := accounts.ParseCollateralBalanceUSDC(raw)
	return v, "CLOB 现金（USDC）", nil
}

// PortfolioValueUSDC sums Data API /value entries for the EOA (same as zengpol portfolio tracker).
func (s *Service) PortfolioValueUSDC(ctx context.Context, rec accounts.Record) (float64, error) {
	var eoa common.Address
	if a := strings.TrimSpace(rec.EOAAddress); a != "" {
		eoa = common.HexToAddress(a)
	} else {
		pk := accounts.NormalizePrivateKeyHex(rec.EVMPrivateKey)
		if pk == "" {
			return 0, fmt.Errorf("no eoa for portfolio")
		}
		signer, err := auth.NewPrivateKeySigner(pk, s.cfg.PolymarketChainID)
		if err != nil {
			return 0, err
		}
		eoa = signer.Address()
	}
	vals, err := s.root.Data.Value(ctx, &data.ValueRequest{User: eoa})
	if err != nil {
		return 0, err
	}
	var sum float64
	for _, v := range vals {
		f, _ := v.Value.Float64()
		sum += f
	}
	return sum, nil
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
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !s.hasAuth {
		return nil, errors.New("trading credentials are missing: set POLYMARKET_PK/API_KEY/API_SECRET/API_PASSPHRASE or default account in accounts file")
	}
	side := req.Side
	if side == "" {
		side = "BUY"
	}
	// Limit orders use GTC by default; market orders (no price) require FAK or FOK per CLOB.
	orderType := clobtypes.OrderTypeGTC
	if req.OrderType != "" {
		orderType = clobtypes.OrderType(req.OrderType)
	} else if req.Price <= 0 {
		orderType = clobtypes.OrderTypeFAK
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
}

func (s *Service) GetOrder(ctx context.Context, id string) (*clobtypes.OrderResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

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
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !s.hasAuth || s.authedRoot == nil {
		return nil, errors.New("trading credentials are missing: set POLYMARKET_PK/API_KEY/API_SECRET/API_PASSPHRASE or default account in accounts file")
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
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !s.hasAuth {
		return clobtypes.CancelAllResponse{}, errors.New("trading credentials are missing")
	}
	return s.authed.CancelAll(ctx)
}

// PlaceMarketSellShares submits a market SELL for a share amount (FAK by default).
func (s *Service) PlaceMarketSellShares(ctx context.Context, tokenID string, shares float64, orderType clobtypes.OrderType) (*clobtypes.OrderResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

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

// ListOrders proxies to authenticated CLOB GET /data/orders.
func (s *Service) ListOrders(ctx context.Context, req *clobtypes.OrdersRequest) (clobtypes.OrdersResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.hasAuth {
		return clobtypes.OrdersResponse{}, errors.New("trading credentials are missing")
	}
	if req == nil {
		req = &clobtypes.OrdersRequest{}
	}
	return s.authed.Orders(ctx, req)
}

// ListTrades proxies to authenticated CLOB GET /data/trades.
func (s *Service) ListTrades(ctx context.Context, req *clobtypes.TradesRequest) (clobtypes.TradesResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.hasAuth {
		return clobtypes.TradesResponse{}, errors.New("trading credentials are missing")
	}
	if req == nil {
		req = &clobtypes.TradesRequest{}
	}
	return s.authed.Trades(ctx, req)
}
