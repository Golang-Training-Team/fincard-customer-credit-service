package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/middleware"
)

func TestCorrelationID_FromRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.CorrelationID())
	r.GET("/ping", func(c *gin.Context) {
		cid, _ := c.Get(middleware.ContextKeyCorrelationID)
		c.String(http.StatusOK, cid.(string))
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(middleware.HeaderCorrelationID, "my-id-123")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Body.String() != "my-id-123" {
		t.Fatalf("expected my-id-123, got %s", rec.Body.String())
	}
	if rec.Header().Get(middleware.HeaderCorrelationID) != "my-id-123" {
		t.Fatalf("response header mismatch")
	}
}

func TestCorrelationID_GeneratedWhenMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.CorrelationID())
	r.GET("/ping", func(c *gin.Context) {
		cid, _ := c.Get(middleware.ContextKeyCorrelationID)
		c.String(http.StatusOK, cid.(string))
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Fatal("expected generated UUID in body")
	}
	if rec.Header().Get(middleware.HeaderCorrelationID) == "" {
		t.Fatal("expected correlation ID in response header")
	}
}

func TestCorrelationID_PrefersXCorrelationID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.CorrelationID())
	r.GET("/ping", func(c *gin.Context) {
		cid, _ := c.Get(middleware.ContextKeyCorrelationID)
		c.String(http.StatusOK, cid.(string))
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(middleware.HeaderCorrelationID, "corr-abc")
	req.Header.Set(middleware.HeaderRequestID, "req-xyz")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Body.String() != "corr-abc" {
		t.Fatalf("expected corr-abc, got %s", rec.Body.String())
	}
}
