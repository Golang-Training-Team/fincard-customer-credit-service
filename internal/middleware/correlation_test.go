package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestTracingCorrelation(t *testing.T) {
	// Set Gin to test mode to avoid verbose logs during test execution
	gin.SetMode(gin.TestMode)

	t.Run("extracts headers and propagates them correctly", func(t *testing.T) {
		const (
			customCorrelationID = "772d6ea8-9bf9-4e9c-afd8-0724414b530b"
		)

		router := gin.New()
		router.Use(Correlation())

		var ginCorrelationID string
		var goCorrelationID string

		router.GET("/test", func(c *gin.Context) {
			// Extract from Gin context
			if val, ok := c.Get(logger.CorrelationIDAttr); ok {
				ginCorrelationID = val.(string)
			}

			// Extract from Go context
			goCorrelationID, _ = logger.CorrelationIDFromContext(c.Request.Context())

			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set(logger.CorrelationIDHeader, customCorrelationID)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status code 200, got %d", w.Code)
		}

		// Verify header is echoed in the response
		echoedCorrelationID := w.Header().Get(logger.CorrelationIDHeader)
		if echoedCorrelationID != customCorrelationID {
			t.Errorf("expected echoed response header %q to be %q, got %q", logger.CorrelationIDHeader, customCorrelationID, echoedCorrelationID)
		}

		// Verify Gin context values
		if ginCorrelationID != customCorrelationID {
			t.Errorf("expected correlation ID in Gin context to be %q, got %q", customCorrelationID, ginCorrelationID)
		}

		// Verify Go context values
		if goCorrelationID != customCorrelationID {
			t.Errorf("expected correlation ID in Go context to be %q, got %q", customCorrelationID, goCorrelationID)
		}
	})

	t.Run("generates UUID when correlation ID is missing", func(t *testing.T) {
		router := gin.New()
		router.Use(Correlation())

		var ginCorrelationID string
		var goCorrelationID string

		router.GET("/test", func(c *gin.Context) {
			if val, ok := c.Get(logger.CorrelationIDAttr); ok {
				ginCorrelationID = val.(string)
			}
			goCorrelationID, _ = logger.CorrelationIDFromContext(c.Request.Context())
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status code 200, got %d", w.Code)
		}

		// Verify header is echoed in the response and is a valid UUID
		echoedCorrelationID := w.Header().Get(logger.CorrelationIDHeader)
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
}

func TestGetCorrelationIDAndRequestSource(t *testing.T) {
	t.Run("retrieves values from context", func(t *testing.T) {
		ctx := context.Background()

		// Missing values
		if val, _ := logger.CorrelationIDFromContext(ctx); val != "" {
			t.Errorf("expected empty correlation ID, got %q", val)
		}
		if val, _ := logger.RequestSourceFromContext(ctx); val != "" {
			t.Errorf("expected empty request source, got %q", val)
		}

		// Set values
		ctx = logger.WithCorrelationID(ctx, "test-id")
		ctx = logger.WithRequestSource(ctx, "test-src")

		if val, _ := logger.CorrelationIDFromContext(ctx); val != "test-id" {
			t.Errorf("expected correlation ID 'test-id', got %q", val)
		}
		if val, _ := logger.RequestSourceFromContext(ctx); val != "test-src" {
			t.Errorf("expected request source 'test-src', got %q", val)
		}
	})
}
