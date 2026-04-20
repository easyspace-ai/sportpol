package httpserver

import (
	"github.com/gin-gonic/gin"
)

// NewRouter registers all HTTP routes (transport layer). Handlers stay thin.
func NewRouter(d *Deps) *gin.Engine {
	r := gin.New()
	r.Use(slogAccess(), gin.Recovery(), corsMiddleware())
	h := NewHandler(d)

	r.GET("/health", h.Health)

	r.GET("/api/home/markets", h.GetHomeMarkets)

	r.GET("/markets/nba/:marketId/quote", h.GetMarketQuote)
	r.GET("/markets/nba", h.GetNBAMarket)

	r.POST("/orders", h.PlaceOrder)
	r.GET("/orders/:id", h.GetOrder)

	r.POST("/positions", h.RegisterPosition)
	r.GET("/positions", h.ListPositions)
	r.POST("/positions/:id/arm", h.ArmPosition)

	r.PATCH("/risk/config", h.PatchRiskConfig)

	r.POST("/monitor/start", h.MonitorStart)
	r.POST("/monitor/stop", h.MonitorStop)
	r.GET("/monitor/snapshot", h.MonitorSnapshot)

	r.GET("/ws/monitor", h.MonitorWebSocket)

	return r
}
