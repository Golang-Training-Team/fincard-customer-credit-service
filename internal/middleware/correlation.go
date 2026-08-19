package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	// HeaderCorrelationID is the canonical header name.
	HeaderCorrelationID = "X-Correlation-ID"
	// HeaderRequestID is accepted as an alias.
	HeaderRequestID = "X-Request-ID"
	// ContextKeyCorrelationID is the gin context key.
	ContextKeyCorrelationID = "correlation_id"
)

// CorrelationID reads X-Correlation-ID or X-Request-ID from the request,
// generates a UUID when both are missing, and sets it on context + response.
func CorrelationID() gin.HandlerFunc {
	return func(c *gin.Context) {
		cid := c.GetHeader(HeaderCorrelationID)
		if cid == "" {
			cid = c.GetHeader(HeaderRequestID)
		}
		if cid == "" {
			cid = uuid.NewString()
		}

		c.Set(ContextKeyCorrelationID, cid)
		c.Header(HeaderCorrelationID, cid)
		c.Next()
	}
}
