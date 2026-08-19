package middleware_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/middleware"
)

func TestStructuredLogger(t *testing.T) {
	// Capture slog output via a custom JSON handler writing to a buffer.
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.CorrelationID())
	r.Use(middleware.StructuredLogger())
	r.GET("/ping", func(c *gin.Context) {
		c.String(http.StatusOK, "pong")
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	// Parse the structured log entry.
	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("invalid log JSON: %v\nraw: %s", err, buf.String())
	}

	assertField := func(key string, want any) {
		t.Helper()
		got, ok := entry[key]
		if !ok {
			t.Errorf("missing log field %q", key)
			return
		}
		if got != want {
			t.Errorf("log field %q = %v (%T), want %v (%T)", key, got, got, want, want)
		}
	}

	assertField("method", "GET")
	assertField("path", "/ping")
	assertField("level", "INFO")
	assertField("msg", "request")

	// correlation_id should be a non-empty string (generated UUID).
	cid, _ := entry["correlation_id"].(string)
	if cid == "" {
		t.Error("expected non-empty correlation_id in log")
	}

	// client_ip should be present.
	if _, ok := entry["client_ip"]; !ok {
		t.Error("missing client_ip in log")
	}
}
