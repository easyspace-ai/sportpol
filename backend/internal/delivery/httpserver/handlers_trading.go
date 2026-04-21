package httpserver

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/clobtypes"
	"github.com/gin-gonic/gin"
	"liujie/backend/internal/models"
	"liujie/backend/internal/positions"
)

// MarketSell submits a market SELL for a share amount (FAK).
func (h *Handler) MarketSell(c *gin.Context) {
	var req models.MarketSellRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json body"})
		return
	}
	if req.TokenID == "" || req.Shares <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "tokenId and positive shares are required"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	resp, err := h.d.Trading.MarketSellShares(ctx, req.TokenID, req.Shares, req.DryRun)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// CloseAllTrading cancels open orders then market-sells positions.
// If JSON body lists `sells`, those legs are sold first; otherwise open rows from the positions store are sold.
func (h *Handler) CloseAllTrading(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 180*time.Second)
	defer cancel()

	var req models.CloseAllTradingRequest
	_ = c.ShouldBindJSON(&req)

	if err := h.d.Trading.CancelAllOrders(ctx); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	out := make([]gin.H, 0, 8)

	if len(req.Sells) > 0 {
		for _, leg := range req.Sells {
			if leg.TokenID == "" || leg.Shares <= 0 {
				out = append(out, gin.H{"tokenId": leg.TokenID, "error": "missing tokenId or shares"})
				continue
			}
			resp, err := h.d.Trading.MarketSellShares(ctx, leg.TokenID, leg.Shares, false)
			if err != nil {
				out = append(out, gin.H{"tokenId": leg.TokenID, "error": err.Error()})
				continue
			}
			out = append(out, gin.H{"tokenId": leg.TokenID, "order": resp})
		}
		// Mark any matching open positions closed
		for _, p := range h.d.Pos.ListOpen() {
			if p.Paper {
				continue
			}
			for _, leg := range req.Sells {
				if leg.TokenID == p.TokenID {
					_, _ = h.d.Pos.Update(p.ID, func(x *positions.Position) {
						x.State = positions.StateManualClosed
					})
					break
				}
			}
		}
		c.JSON(http.StatusOK, gin.H{"results": out})
		return
	}

	open := h.d.Pos.ListOpen()
	for _, p := range open {
		if p.Paper {
			_, _ = h.d.Pos.Update(p.ID, func(x *positions.Position) {
				x.State = positions.StateManualClosed
			})
			out = append(out, gin.H{"positionId": p.ID, "paper": true, "closed": true})
			continue
		}
		if p.TokenID == "" || p.Shares <= 0 {
			out = append(out, gin.H{"positionId": p.ID, "error": "missing tokenId or shares"})
			continue
		}
		resp, err := h.d.Trading.MarketSellShares(ctx, p.TokenID, p.Shares, false)
		if err != nil {
			out = append(out, gin.H{"positionId": p.ID, "tokenId": p.TokenID, "error": err.Error()})
			continue
		}
		_, _ = h.d.Pos.Update(p.ID, func(x *positions.Position) {
			x.State = positions.StateManualClosed
		})
		out = append(out, gin.H{"positionId": p.ID, "tokenId": p.TokenID, "order": resp})
	}

	c.JSON(http.StatusOK, gin.H{"results": out})
}

// ListCLOBOrders returns recent orders for the authenticated trader (CLOB).
func (h *Handler) ListCLOBOrders(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancel()
	resp, err := h.d.Poly.ListOrders(ctx, &clobtypes.OrdersRequest{Limit: limit})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// ListCLOBTrades returns recent trades for the authenticated trader (CLOB).
func (h *Handler) ListCLOBTrades(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancel()
	resp, err := h.d.Poly.ListTrades(ctx, &clobtypes.TradesRequest{Limit: limit})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}
