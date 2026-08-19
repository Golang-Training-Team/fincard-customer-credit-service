package middleware

import (
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
)

func RequestSource() gin.HandlerFunc {
	return func(c *gin.Context) {

		requestSource := c.GetHeader(logger.RequestSourceHeader)
		if requestSource == "" {
			requestSource = logger.RequestSourceUnknown
		}
		c.Set(string(logger.RequestSourceAttr), requestSource)

		ctx := logger.WithRequestSource(c.Request.Context(), requestSource)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}
