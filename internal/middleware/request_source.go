package middleware

import (
	"context"

	"github.com/gin-gonic/gin"
)

// TODO: Replace the hardcoded configuration with the common package when available.
func RequestSource() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestSource := c.GetHeader(RequestSourceHeader)
		if requestSource == "" {
			requestSource = RequestSourceUnknown
		}
		c.Set(string(requestSourceKey), requestSource)

		// TODO: Replace code with the common package when available.
		ctx := context.WithValue(c.Request.Context(), requestSourceKey, requestSource)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}
