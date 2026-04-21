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

	r.GET("/api/accounts", h.ListAccounts)
	r.POST("/api/accounts", h.CreateAccount)
	r.POST("/api/accounts/reload-auth", h.ReloadTradingAuthNow)
	r.DELETE("/api/accounts/:id", h.DeleteAccount)
	r.POST("/api/accounts/:id/default", h.SetDefaultAccount)

	r.GET("/api/home/markets", h.GetHomeMarkets)
	r.POST("/api/home/ticks", h.PostHomeTicks)

	r.GET("/ws/board", h.BoardWebSocket)

	r.GET("/markets/nba/:marketId/quote", h.GetMarketQuote)
	r.GET("/markets/nba", h.GetNBAMarket)

	r.POST("/orders", h.PlaceOrder)
	r.GET("/orders/:id", h.GetOrder)

	r.POST("/trading/market-sell", h.MarketSell)
	r.POST("/trading/close-all", h.CloseAllTrading)
	r.GET("/trading/orders", h.ListCLOBOrders)
	r.GET("/trading/trades", h.ListCLOBTrades)

	r.POST("/positions", h.RegisterPosition)
	r.GET("/positions", h.ListPositions)
	r.POST("/positions/:id/arm", h.ArmPosition)
	r.POST("/positions/:id/close", h.ClosePosition)

	r.POST("/paper/resolve", h.PaperResolve)
	r.POST("/paper/simulate-buy", h.PaperSimulateBuy)

	r.PATCH("/risk/config", h.PatchRiskConfig)

	r.POST("/monitor/start", h.MonitorStart)
	r.POST("/monitor/stop", h.MonitorStop)
	r.GET("/monitor/snapshot", h.MonitorSnapshot)

	r.GET("/ws/monitor", h.MonitorWebSocket)

	return r
}
