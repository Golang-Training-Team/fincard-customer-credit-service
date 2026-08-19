package middleware

import (
	"time"

	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
)

// These constants can move to common pkg in the future
const (
	MethodAttr    = "method"
	PathAttr      = "path"
	statusAttr    = "status"
	durationAttr  = "duration_ms"
	clientIPAttr  = "client_ip"
	userAgentAttr = "user_agent"
	errorAttr     = "error"
)

func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		startTime := time.Now()

		c.Next()

		duration := time.Since(startTime)
		ctx := c.Request.Context()

		args := []any{

			MethodAttr, c.Request.Method,
			PathAttr, c.Request.URL.Path,
			statusAttr, c.Writer.Status(),
			durationAttr, duration.Milliseconds(),
			clientIPAttr, c.ClientIP(),
			userAgentAttr, c.Request.UserAgent(),
		}
		if len(c.Errors) > 0 {
			args = append(args, errorAttr, c.Errors.String())
		}
		logger.InfoContext(ctx, "HTTP Request", args...)
	}
}
