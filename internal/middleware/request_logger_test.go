package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
)

func TestRequestLogger(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("logs HTTP request details successfully", func(t *testing.T) {
		// Set up a buffer to capture log output
		var buf bytes.Buffer
		h := slog.NewJSONHandler(&buf, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		})
		testLogger := slog.New(h)

		// Save original logger and set default logger to our test logger
		origLogger := logger.Default()
		logger.SetDefault(testLogger)
		defer logger.SetDefault(origLogger)

		router := gin.New()
		router.Use(RequestLogger())

		router.GET("/test-path", func(c *gin.Context) {
			c.String(http.StatusOK, "response content")
		})

		const (
			correlationID = "test-correlation-uuid"
			requestSource = "test-service-src"
			userAgent     = "Go-Test-Agent"
			clientIP      = "192.0.2.1"
		)

		req := httptest.NewRequest(http.MethodGet, "/test-path", nil)
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("X-Forwarded-For", clientIP)

		// Inject correlation ID and request source into request context
		ctx := req.Context()
		ctx = logger.WithCorrelationID(ctx, correlationID)
		ctx = logger.WithRequestSource(ctx, requestSource)
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status code 200, got %d", w.Code)
		}

		// Parse output log entry
		logData := make(map[string]any)
		if err := json.Unmarshal(buf.Bytes(), &logData); err != nil {
			t.Fatalf("failed to parse log JSON: %v", err)
		}

		// Verify expected fields
		if msg, ok := logData["msg"].(string); !ok || msg != "HTTP Request" {
			t.Errorf("expected msg 'HTTP Request', got %q", msg)
		}

		if val, ok := logData[logger.CorrelationIDAttr].(string); !ok || val != correlationID {
			t.Errorf("expected correlation_id %q, got %v", correlationID, logData[logger.CorrelationIDAttr])
		}

		if val, ok := logData[logger.RequestSourceAttr].(string); !ok || val != requestSource {
			t.Errorf("expected request_source %q, got %v", requestSource, logData[logger.RequestSourceAttr])
		}

		if val, ok := logData["request_method"].(string); !ok || val != http.MethodGet {
			t.Errorf("expected request_method %q, got %v", http.MethodGet, logData["request_method"])
		}

		if val, ok := logData["request_path"].(string); !ok || val != "/test-path" {
			t.Errorf("expected request_path '/test-path', got %v", logData["request_path"])
		}

		if val, ok := logData["status"].(float64); !ok || int(val) != http.StatusOK {
			t.Errorf("expected status %d, got %v", http.StatusOK, logData["status"])
		}

		if val, ok := logData["user_agent"].(string); !ok || val != userAgent {
			t.Errorf("expected user_agent %q, got %v", userAgent, logData["user_agent"])
		}

		if val, ok := logData["client_ip"].(string); !ok || val == "" {
			t.Errorf("expected non-empty client_ip, got %v", logData["client_ip"])
		}

		if val, ok := logData["duration_ms"].(float64); !ok || val < 0 {
			t.Errorf("expected valid non-negative duration_ms, got %v", logData["duration_ms"])
		}
	})

	t.Run("logs empty attributes if context is missing tracking data", func(t *testing.T) {
		// Set up a buffer to capture log output
		var buf bytes.Buffer
		h := slog.NewJSONHandler(&buf, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		})
		testLogger := slog.New(h)

		origLogger := logger.Default()
		logger.SetDefault(testLogger)
		defer logger.SetDefault(origLogger)

		router := gin.New()
		router.Use(RequestLogger())

		router.POST("/test-path", func(c *gin.Context) {
			c.String(http.StatusOK, "ok")
		})

		req := httptest.NewRequest(http.MethodPost, "/test-path", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status code 200, got %d", w.Code)
		}

		logData := make(map[string]any)
		if err := json.Unmarshal(buf.Bytes(), &logData); err != nil {
			t.Fatalf("failed to parse log JSON: %v", err)
		}

		// Verify msg and method
		if msg, ok := logData["msg"].(string); !ok || msg != "HTTP Request" {
			t.Errorf("expected msg 'HTTP Request', got %q", msg)
		}

		if val, ok := logData["request_method"].(string); !ok || val != http.MethodPost {
			t.Errorf("expected request_method %q, got %v", http.MethodPost, logData["request_method"])
		}

		// correlation_id and request_source should be empty strings since they are not in the context
		if val, ok := logData[logger.CorrelationIDAttr].(string); !ok || val != "" {
			t.Errorf("expected empty correlationIDAttr, got %v", logData[logger.CorrelationIDAttr])
		}

		if val, ok := logData[logger.RequestSourceAttr].(string); !ok || val != "" {
			t.Errorf("expected empty requestSourceAttr, got %v", logData[logger.RequestSourceAttr])
		}
	})
}
