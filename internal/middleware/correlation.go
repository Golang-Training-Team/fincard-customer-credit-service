package middleware

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	CorrelationIDHeader  = "X-Correlation-ID"
	RequestSourceHeader  = "X-Request-Source"
	RequestSourceUnknown = "unknown"
)

type contextKey string

const (
	correlationIDKey contextKey = "correlation_id"
	requestSourceKey contextKey = "request_source"
)

func Correlation() gin.HandlerFunc {
	return func(c *gin.Context) {
		correlationID := c.GetHeader(CorrelationIDHeader)
		if correlationID == "" {
			correlationID = uuid.NewString()
		}

		// Store in Gin context.
		c.Set(string(correlationIDKey), correlationID)
		c.Header(CorrelationIDHeader, correlationID)

		requestSource := c.GetHeader(RequestSourceHeader)
		if requestSource == "" {
			requestSource = RequestSourceUnknown
		}

		c.Set(string(requestSourceKey), requestSource)

		// Store in Go context for outbound HTTP requests.
		ctx := context.WithValue(c.Request.Context(), correlationIDKey, correlationID)
		ctx = context.WithValue(ctx, requestSourceKey, requestSource)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

func GetContextValue[T any](ctx context.Context, key contextKey) T {
	value, _ := ctx.Value(key).(T)
	return value
}

func GetCorrelationID(ctx context.Context) string {
	return GetContextValue[string](ctx, correlationIDKey)
}

func GetRequestSource(ctx context.Context) string {
	return GetContextValue[string](ctx, requestSourceKey)
}
