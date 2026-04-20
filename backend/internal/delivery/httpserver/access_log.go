package httpserver

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

// slogAccess emits one structured line per HTTP request (replaces gin.Logger noise).
func slogAccess() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.Info("http_request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", time.Since(start).Milliseconds(),
			"client_ip", c.ClientIP(),
		)
	}
}
