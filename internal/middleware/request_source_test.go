package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
)

func TestRequestSource(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("extracts request source header and propagates it correctly", func(t *testing.T) {
		const customRequestSource = "test-service-client"

		router := gin.New()
		router.Use(RequestSource())

		var ginRequestSource string
		var goRequestSource string

		router.GET("/test", func(c *gin.Context) {
			if val, ok := c.Get(logger.RequestSourceAttr); ok {
				ginRequestSource = val.(string)
			}
			goRequestSource, _ = logger.RequestSourceFromContext(c.Request.Context())
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set(logger.RequestSourceHeader, customRequestSource)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status code 200, got %d", w.Code)
		}

		if ginRequestSource != customRequestSource {
			t.Errorf("expected request source in Gin context to be %q, got %q", customRequestSource, ginRequestSource)
		}
		if goRequestSource != customRequestSource {
			t.Errorf("expected request source in Go context to be %q, got %q", customRequestSource, goRequestSource)
		}
	})

	t.Run("uses fallback value when request source is missing", func(t *testing.T) {
		router := gin.New()
		router.Use(RequestSource())

		var ginRequestSource string
		var goRequestSource string

		router.GET("/test", func(c *gin.Context) {
			if val, ok := c.Get(logger.RequestSourceAttr); ok {
				ginRequestSource = val.(string)
			}
			goRequestSource, _ = logger.RequestSourceFromContext(c.Request.Context())
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status code 200, got %d", w.Code)
		}

		if ginRequestSource != logger.RequestSourceUnknown {
			t.Errorf("expected Gin context request source to be fallback %q, got %q", logger.RequestSourceUnknown, ginRequestSource)
		}
		if goRequestSource != logger.RequestSourceUnknown {
			t.Errorf("expected Go context request source to be fallback %q, got %q", logger.RequestSourceUnknown, goRequestSource)
		}
	})
}
