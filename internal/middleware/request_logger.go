package middleware

import (
	"time"

	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
)

// These constants can move to common pkg in the future
const (
	correlationIDAttr = logger.CorrelationIDAttr
	requestSourceAttr = logger.RequestSourceAttr
	requestMethodAttr = "request_method"
	requestPathAttr   = "request_path"
	statusAttr        = "status"
	durationAttr      = "duration_ms"
	clientIPAttr      = "client_ip"
	userAgentAttr     = "user_agent"
	errorAttr         = "error"
)

func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		startTime := time.Now()

		c.Next()

		duration := time.Since(startTime)
		ctx := c.Request.Context()

		correlationID, _ := logger.CorrelationIDFromContext(ctx)
		requestSource, _ := logger.RequestSourceFromContext(ctx)

		args := []any{
			correlationIDAttr, correlationID,
			requestSourceAttr, requestSource,
			requestMethodAttr, c.Request.Method,
			requestPathAttr, c.Request.URL.Path,
			statusAttr, c.Writer.Status(),
			durationAttr, duration.Milliseconds(),
			clientIPAttr, c.ClientIP(),
			userAgentAttr, c.Request.UserAgent(),
		}
		logger.InfoContext(ctx, "HTTP Request", args...)
	}
}
