package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestTracing(t *testing.T) {
	// Set Gin to test mode to avoid verbose logs during test execution
	gin.SetMode(gin.TestMode)

	t.Run("extracts headers and propagates them correctly", func(t *testing.T) {
		const (
			customCorrelationID = "772d6ea8-9bf9-4e9c-afd8-0724414b530b"
			customRequestSource = "test-service-client"
		)

		router := gin.New()
		router.Use(Tracing())

		var ginCorrelationID string
		var ginRequestSource string
		var goCorrelationID string
		var goRequestSource string

		router.GET("/test", func(c *gin.Context) {
			// Extract from Gin context
			if val, ok := c.Get(string(correlationIDKey)); ok {
				ginCorrelationID = val.(string)
			}
			if val, ok := c.Get(string(requestSourceKey)); ok {
				ginRequestSource = val.(string)
			}

			// Extract from Go context
			goCorrelationID = GetCorrelationID(c.Request.Context())
			goRequestSource = GetRequestSource(c.Request.Context())

			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set(CorrelationIDHeader, customCorrelationID)
		req.Header.Set(RequestSourceHeader, customRequestSource)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status code 200, got %d", w.Code)
		}

		// Verify header is echoed in the response
		echoedCorrelationID := w.Header().Get(CorrelationIDHeader)
		if echoedCorrelationID != customCorrelationID {
			t.Errorf("expected echoed response header %q to be %q, got %q", CorrelationIDHeader, customCorrelationID, echoedCorrelationID)
		}

		// Verify Gin context values
		if ginCorrelationID != customCorrelationID {
			t.Errorf("expected correlation ID in Gin context to be %q, got %q", customCorrelationID, ginCorrelationID)
		}
		if ginRequestSource != customRequestSource {
			t.Errorf("expected request source in Gin context to be %q, got %q", customRequestSource, ginRequestSource)
		}

		// Verify Go context values
		if goCorrelationID != customCorrelationID {
			t.Errorf("expected correlation ID in Go context to be %q, got %q", customCorrelationID, goCorrelationID)
		}
		if goRequestSource != customRequestSource {
			t.Errorf("expected request source in Go context to be %q, got %q", customRequestSource, goRequestSource)
		}
	})

	t.Run("generates UUID when correlation ID is missing", func(t *testing.T) {
		router := gin.New()
		router.Use(Tracing())

		var ginCorrelationID string
		var goCorrelationID string

		router.GET("/test", func(c *gin.Context) {
			if val, ok := c.Get(string(correlationIDKey)); ok {
				ginCorrelationID = val.(string)
			}
			goCorrelationID = GetCorrelationID(c.Request.Context())
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status code 200, got %d", w.Code)
		}

		// Verify header is echoed in the response and is a valid UUID
		echoedCorrelationID := w.Header().Get(CorrelationIDHeader)
		if echoedCorrelationID == "" {
			t.Errorf("expected correlation ID header in response to not be empty")
		}
		if _, err := uuid.Parse(echoedCorrelationID); err != nil {
			t.Errorf("expected generated correlation ID %q to be a valid UUID, got error: %v", echoedCorrelationID, err)
		}

		// Verify Gin context has the generated UUID
		if ginCorrelationID != echoedCorrelationID {
			t.Errorf("expected Gin context correlation ID %q to match response header %q", ginCorrelationID, echoedCorrelationID)
		}

		// Verify Go context has the generated UUID
		if goCorrelationID != echoedCorrelationID {
			t.Errorf("expected Go context correlation ID %q to match response header %q", goCorrelationID, echoedCorrelationID)
		}
	})

	t.Run("uses fallback value when request source is missing", func(t *testing.T) {
		router := gin.New()
		router.Use(Tracing())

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

		// Verify fallback is RequestSourceUnknown ("unknown")
		if ginRequestSource != RequestSourceUnknown {
			t.Errorf("expected Gin context request source to be fallback %q, got %q", RequestSourceUnknown, ginRequestSource)
		}
		if goRequestSource != RequestSourceUnknown {
			t.Errorf("expected Go context request source to be fallback %q, got %q", RequestSourceUnknown, goRequestSource)
		}
	})
}

func TestGetContextValue(t *testing.T) {
	t.Run("returns zero value for missing key or type mismatch", func(t *testing.T) {
		ctx := context.Background()

		// Test key not present
		if val := GetContextValue[string](ctx, correlationIDKey); val != "" {
			t.Errorf("expected empty string for missing key, got %q", val)
		}

		// Test nil context
		// Wait, context.Background() is not nil, but what if we pass a ctx with a wrong type?
		wrongTypeCtx := context.WithValue(ctx, correlationIDKey, 12345) // int instead of string
		if val := GetContextValue[string](wrongTypeCtx, correlationIDKey); val != "" {
			t.Errorf("expected empty string due to type mismatch, got %q", val)
		}
	})
}

func TestGetCorrelationIDAndRequestSource(t *testing.T) {
	t.Run("retrieves values from context", func(t *testing.T) {
		ctx := context.Background()

		// Missing values
		if val := GetCorrelationID(ctx); val != "" {
			t.Errorf("expected empty correlation ID, got %q", val)
		}
		if val := GetRequestSource(ctx); val != "" {
			t.Errorf("expected empty request source, got %q", val)
		}

		// Set values
		ctx = context.WithValue(ctx, correlationIDKey, "test-id")
		ctx = context.WithValue(ctx, requestSourceKey, "test-src")

		if val := GetCorrelationID(ctx); val != "test-id" {
			t.Errorf("expected correlation ID 'test-id', got %q", val)
		}
		if val := GetRequestSource(ctx); val != "test-src" {
			t.Errorf("expected request source 'test-src', got %q", val)
		}
	})
}
