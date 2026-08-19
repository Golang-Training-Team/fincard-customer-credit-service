package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/gin-gonic/gin"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/handler"
)

// mockDB implements handler.DynamoDBPinger.
type mockDB struct {
	err error
}

func (m *mockDB) ListTables(_ context.Context, _ *dynamodb.ListTablesInput, _ ...func(*dynamodb.Options)) (*dynamodb.ListTablesOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &dynamodb.ListTablesOutput{}, nil
}

func setupRouter(h *handler.HealthHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/health", h.Liveness)
	r.GET("/ready", h.Readiness)
	return r
}

func TestLiveness(t *testing.T) {
	h := handler.NewHealthHandler(&mockDB{})
	r := setupRouter(h)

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

func TestReadiness_Success(t *testing.T) {
	h := handler.NewHealthHandler(&mockDB{})
	r := setupRouter(h)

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

func TestReadiness_DBDown(t *testing.T) {
	h := handler.NewHealthHandler(&mockDB{err: errors.New("connection refused")})
	r := setupRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/ready", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body["status"] != "DOWN" || body["database"] != "DOWN" {
		t.Fatalf("expected DOWN/DOWN, got %s/%s", body["status"], body["database"])
	}
}

func TestReadiness_Timeout(t *testing.T) {
	h := handler.NewHealthHandler(&mockDB{err: context.DeadlineExceeded})
	r := setupRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/ready", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on timeout, got %d", rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body["status"] != "DOWN" || body["database"] != "DOWN" {
		t.Fatalf("expected DOWN/DOWN on timeout, got %s/%s", body["status"], body["database"])
	}
}
