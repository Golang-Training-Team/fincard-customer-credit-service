package internal_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/gin-gonic/gin"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/handler"
	"github.com/Golang-Training-Team/pkg/common/logger"
)

// mockDB implements handler.DynamoDBPinger for router-level tests.
type mockDB struct {
	err error
}

func (m *mockDB) ListTables(_ context.Context, _ *dynamodb.ListTablesInput, _ ...func(*dynamodb.Options)) (*dynamodb.ListTablesOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &dynamodb.ListTablesOutput{}, nil
}

func newTestRouter(db handler.DynamoDBPinger) http.Handler {
	gin.SetMode(gin.TestMode)
	return internal.NewRouter(handler.NewHealthHandler(db))
}

func TestRouter_HealthRegistered(t *testing.T) {
	r := newTestRouter(&mockDB{})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body["status"] != "UP" {
		t.Fatalf("expected status UP, got %s", body["status"])
	}
}

func TestRouter_ReadyRegistered(t *testing.T) {
	r := newTestRouter(&mockDB{})

	req := httptest.NewRequest(http.MethodGet, "/ready", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body["status"] != "READY" || body["database"] != "UP" {
		t.Fatalf("expected READY/UP, got %s/%s", body["status"], body["database"])
	}
}

func TestRouter_MiddlewareExecutesOnProbes(t *testing.T) {
	r := newTestRouter(&mockDB{})

	t.Run("correlation middleware sets header on /health", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		corrID := rec.Header().Get(logger.CorrelationIDHeader)
		if corrID == "" {
			t.Fatalf("expected %s response header to be set by middleware", logger.CorrelationIDHeader)
		}
	})

	t.Run("correlation middleware echoes provided ID on /ready", func(t *testing.T) {
		const want = "test-corr-id-42"

		req := httptest.NewRequest(http.MethodGet, "/ready", nil)
		req.Header.Set(logger.CorrelationIDHeader, want)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		got := rec.Header().Get(logger.CorrelationIDHeader)
		if got != want {
			t.Fatalf("expected echoed correlation ID %q, got %q", want, got)
		}
	})

	t.Run("request source middleware defaults to unknown", func(t *testing.T) {
		// We can't directly observe RequestSource from the response,
		// but we can verify the middleware doesn't panic and the
		// request completes successfully through the full chain.
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 through full middleware chain, got %d", rec.Code)
		}
	})
}
