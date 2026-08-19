package middleware

import (
	"log/slog"
	"time"

	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
)

// StructuredLogger logs each request in structured JSON via slog.
func StructuredLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		latency := time.Since(start)
		cid, _ := c.Get(string(logger.CorrelationIDAttr))

		slog.InfoContext(c.Request.Context(), "request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", latency.Milliseconds(),
			"correlation_id", cid,
			"client_ip", c.ClientIP(),
		)
	}
}
