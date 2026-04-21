package httpserver

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"liujie/backend/internal/accounts"
	"liujie/backend/internal/application/board"
	"liujie/backend/internal/models"
	"liujie/backend/internal/positions"
)

// Handler implements REST + WS entrypoints; keeps transport thin (parse → call app → JSON).
type Handler struct {
	d *Deps
}

func NewHandler(d *Deps) *Handler { return &Handler{d: d} }

func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *Handler) GetHomeMarkets(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	tzOff := 0
	if v := strings.TrimSpace(c.Query("tz_offset")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			tzOff = n
		}
	}
	q := board.Query{
		League:   c.Query("league"),
		Date:     c.Query("date"),
		Status:   c.Query("status"),
		SeriesID: c.Query("series_id"),
		TzOffset: tzOff,
	}
	markets, cached, err := h.d.Board.GetHomeMarkets(ctx, q)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, models.APIResponse[models.HomeMarketsData]{
		Success:   true,
		Data:      models.HomeMarketsData{Markets: markets},
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Cached:    cached,
	})
}

func (h *Handler) GetNBAMarket(c *gin.Context) {
	home := c.Query("home")
	away := c.Query("away")
	if home == "" || away == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "query params home and away are required"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	resolved, err := h.d.Match.ResolveNBAMarket(ctx, home, away)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resolved)
}

func (h *Handler) GetMarketQuote(c *gin.Context) {
	marketID := c.Param("marketId")
	if marketID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "market id is required"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	market, err := h.d.Poly.MarketByID(ctx, marketID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	tokens := market.ParsedTokens()
	if len(tokens) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "market has less than 2 tokens"})
		return
	}
	homeQuote, err := h.d.Poly.GetQuote(ctx, tokens[0].TokenID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	awayQuote, err := h.d.Poly.GetQuote(ctx, tokens[1].TokenID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, models.MarketQuote{
		MarketID:  marketID,
		HomeToken: homeQuote,
		AwayToken: awayQuote,
	})
}

func (h *Handler) PlaceOrder(c *gin.Context) {
	var req models.PlaceOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json body"})
		return
	}
	key := c.GetHeader("Idempotency-Key")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	resp, err := h.d.Trading.PlaceOrder(ctx, req, key)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) GetOrder(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order id is required"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	resp, err := h.d.Trading.GetOrder(ctx, id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) RegisterPosition(c *gin.Context) {
	var req models.RegisterPositionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json body"})
		return
	}
	if req.MarketID == "" || req.TokenID == "" || req.Shares <= 0 || req.CostUSDC <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "marketId, tokenId, shares, and costUsdc are required"})
		return
	}
	paper := false
	if req.Paper != nil {
		paper = *req.Paper
	}
	p := positions.Position{
		ID:               req.ID,
		MarketID:         req.MarketID,
		EventID:          req.EventID,
		TokenID:          req.TokenID,
		Shares:           req.Shares,
		AvgEntryPrice:    req.AvgEntryPrice,
		CostUSDC:         req.CostUSDC,
		StopTrailPct:     req.StopTrailPct,
		OutcomeLabel:     strings.TrimSpace(req.OutcomeLabel),
		State:            positions.StateOpen,
		HighWaterMark:    req.AvgEntryPrice,
		MonitoringActive: false,
		Paper:            paper,
	}
	out := h.d.Pos.Upsert(p)
	c.JSON(http.StatusOK, out)
}

func (h *Handler) ListPositions(c *gin.Context) {
	all := h.d.Pos.List()
	q := strings.TrimSpace(strings.ToLower(c.Query("paper")))
	switch q {
	case "true":
		out := make([]positions.Position, 0, len(all))
		for _, p := range all {
			if p.Paper {
				out = append(out, p)
			}
		}
		c.JSON(http.StatusOK, out)
	case "false":
		out := make([]positions.Position, 0, len(all))
		for _, p := range all {
			if !p.Paper {
				out = append(out, p)
			}
		}
		c.JSON(http.StatusOK, out)
	default:
		c.JSON(http.StatusOK, all)
	}
}

func (h *Handler) PatchRiskConfig(c *gin.Context) {
	var req models.PatchRiskConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json body"})
		return
	}
	cur := h.d.Pos.RiskConfig()
	if req.DefaultStopTrailPct != nil {
		cur.DefaultStopTrailPct = *req.DefaultStopTrailPct
	}
	if req.GlobalTakeProfitPct != nil {
		cur.GlobalTakeProfitPct = *req.GlobalTakeProfitPct
	}
	if req.MinTickDebounceMs != nil {
		cur.MinTickDebounceMs = *req.MinTickDebounceMs
	}
	h.d.Pos.ReplaceRiskConfig(cur)
	c.JSON(http.StatusOK, cur)
}

func (h *Handler) ArmPosition(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "position id is required"})
		return
	}
	updated, ok := h.d.Pos.Update(id, func(p *positions.Position) {
		p.MonitoringActive = true
	})
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "position not found"})
		return
	}
	c.JSON(http.StatusOK, updated)
}

// ClosePosition marks a position manual_closed after the client has sold on-chain (or via /trading/market-sell).
func (h *Handler) ClosePosition(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "position id is required"})
		return
	}
	updated, ok := h.d.Pos.Update(id, func(p *positions.Position) {
		p.State = positions.StateManualClosed
		p.MonitoringActive = false
	})
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "position not found"})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handler) MonitorStart(c *gin.Context) {
	if err := h.d.Monitor.Start(); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"running": true})
}

func (h *Handler) MonitorStop(c *gin.Context) {
	h.d.Monitor.Stop()
	c.JSON(http.StatusOK, gin.H{"running": false})
}

func (h *Handler) MonitorSnapshot(c *gin.Context) {
	c.JSON(http.StatusOK, h.d.Monitor.Snapshot())
}

func (h *Handler) MonitorWebSocket(c *gin.Context) {
	h.d.Hub.HandleMonitorWS(c.Writer, c.Request)
}

func (h *Handler) PaperResolve(c *gin.Context) {
	var req models.PaperResolveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json body"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	out, err := h.d.Paper.Resolve(ctx, req.URL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) PaperSimulateBuy(c *gin.Context) {
	var req models.PaperSimulateBuyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json body"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	out, err := h.d.Paper.SimulateBuy(ctx, req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) ListAccounts(c *gin.Context) {
	defID, recs := h.d.Accounts.Snapshot()
	out := make([]models.AccountView, 0, len(recs))
	for _, r := range recs {
		out = append(out, h.accountView(c.Request.Context(), r, defID))
	}
	c.JSON(http.StatusOK, models.AccountsListResponse{
		DefaultID: defID,
		Accounts:  out,
	})
}

func (h *Handler) CreateAccount(c *gin.Context) {
	var req models.CreateAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json body"})
		return
	}
	if h.d.DeriveTradingAccount == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "account derivation is not configured"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 90*time.Second)
	defer cancel()
	rec, err := h.d.DeriveTradingAccount(ctx, req.EVMPrivateKey, req.Label)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	saved, err := h.d.Accounts.Add(rec)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !h.reloadTradingAuth(c) {
		return
	}
	defID, _ := h.d.Accounts.Snapshot()
	c.JSON(http.StatusOK, h.accountView(c.Request.Context(), saved, defID))
}

func (h *Handler) DeleteAccount(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "account id is required"})
		return
	}
	if err := h.d.Accounts.Remove(id); err != nil {
		if err == accounts.ErrNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !h.reloadTradingAuth(c) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) SetDefaultAccount(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "account id is required"})
		return
	}
	if err := h.d.Accounts.SetDefault(id); err != nil {
		if err == accounts.ErrNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !h.reloadTradingAuth(c) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "defaultId": id})
}

func (h *Handler) reloadTradingAuth(c *gin.Context) bool {
	if h.d.ReloadPolyAuth == nil {
		return true
	}
	if err := h.d.ReloadPolyAuth(); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "trading auth reload failed: " + err.Error()})
		return false
	}
	return true
}

// ReloadTradingAuthNow re-applies env + default account credentials (e.g. after fixing a bad key in JSON).
func (h *Handler) ReloadTradingAuthNow(c *gin.Context) {
	if !h.reloadTradingAuth(c) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) accountView(ctx context.Context, r accounts.Record, defID string) models.AccountView {
	holder := r.BalanceHolder()
	var bal float64
	var note string
	if h.d.AccountUSDCBalance != nil && r.HasCLOBCreds() {
		b, n, err := h.d.AccountUSDCBalance(ctx, r)
		if err == nil {
			bal, note = b, n
		} else {
			bal, note, _ = accounts.FetchUSDCBalance(h.d.PolygonRPC, holder)
			if note == "" {
				note = "链上"
			}
			note = fmt.Sprintf("%s（CLOB 余额不可用：%v）", note, err)
		}
	} else {
		bal, note, _ = accounts.FetchUSDCBalance(h.d.PolygonRPC, holder)
	}

	var portfolio float64
	if h.d.PortfolioValueUSDC != nil {
		if p, err := h.d.PortfolioValueUSDC(ctx, r); err == nil {
			portfolio = p
		}
	}
	return models.AccountView{
		ID:                 r.ID,
		Label:              r.Label,
		EOAAddress:         r.EOAAddress,
		ProxyWalletAddress: r.ProxyWalletAddress,
		IsDefault:          r.ID == defID,
		USDCBalance:        bal,
		PortfolioValueUSDC: portfolio,
		BalanceNote:        note,
		HasCLOBCredentials: r.HasCLOBCreds(),
	}
}
