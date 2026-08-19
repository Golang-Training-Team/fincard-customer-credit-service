package middleware

import (
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func Correlation() gin.HandlerFunc {
	return func(c *gin.Context) {
		correlationIDHeader := logger.CorrelationIDHeader

		correlationID := c.GetHeader(correlationIDHeader)
		if correlationID == "" {
			correlationID = uuid.NewString()
		}

		c.Set(string(logger.CorrelationIDAttr), correlationID)
		c.Header(correlationIDHeader, correlationID)

		ctx := logger.WithCorrelationID(c.Request.Context(), correlationID)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}
