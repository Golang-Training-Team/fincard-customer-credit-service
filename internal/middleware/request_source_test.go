package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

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
			if val, ok := c.Get(string(requestSourceKey)); ok {
				ginRequestSource = val.(string)
			}
			goRequestSource = GetRequestSource(c.Request.Context())
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set(RequestSourceHeader, customRequestSource)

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
			if val, ok := c.Get(string(requestSourceKey)); ok {
				ginRequestSource = val.(string)
			}
			goRequestSource = GetRequestSource(c.Request.Context())
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status code 200, got %d", w.Code)
		}

		if ginRequestSource != RequestSourceUnknown {
			t.Errorf("expected Gin context request source to be fallback %q, got %q", RequestSourceUnknown, ginRequestSource)
		}
		if goRequestSource != RequestSourceUnknown {
			t.Errorf("expected Go context request source to be fallback %q, got %q", RequestSourceUnknown, goRequestSource)
		}
	})
}
