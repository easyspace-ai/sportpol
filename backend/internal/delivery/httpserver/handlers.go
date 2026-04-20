package httpserver

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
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
	p := positions.Position{
		ID:               req.ID,
		MarketID:         req.MarketID,
		EventID:          req.EventID,
		TokenID:          req.TokenID,
		Shares:           req.Shares,
		AvgEntryPrice:    req.AvgEntryPrice,
		CostUSDC:         req.CostUSDC,
		StopTrailPct:     req.StopTrailPct,
		State:            positions.StateOpen,
		HighWaterMark:    req.AvgEntryPrice,
		MonitoringActive: false,
	}
	out := h.d.Pos.Upsert(p)
	c.JSON(http.StatusOK, out)
}

func (h *Handler) ListPositions(c *gin.Context) {
	c.JSON(http.StatusOK, h.d.Pos.List())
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
