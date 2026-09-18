package docs_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/docs"
	"github.com/gin-gonic/gin"
)

func TestDocsHandler_UI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := docs.NewHandler([]byte("openapi: 3.0.0"))

	r := gin.New()
	r.GET("/swagger", h.UI)

	req := httptest.NewRequest(http.MethodGet, "/swagger", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	contentType := rec.Header().Get("Content-Type")
	if !strings.Contains(contentType, "text/html") {
		t.Fatalf("expected Content-Type text/html, got %s", contentType)
	}

	if !strings.Contains(rec.Body.String(), "SwaggerUIBundle") {
		t.Fatalf("expected response body to contain SwaggerUIBundle")
	}
}

func TestDocsHandler_Spec(t *testing.T) {
	gin.SetMode(gin.TestMode)
	specContent := "openapi: 3.0.0\ninfo:\n  title: Test Service\n"
	h := docs.NewHandler([]byte(specContent))

	r := gin.New()
	r.GET("/swagger.yaml", h.Spec)

	req := httptest.NewRequest(http.MethodGet, "/swagger.yaml", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	contentType := rec.Header().Get("Content-Type")
	if !strings.Contains(contentType, "application/yaml") {
		t.Fatalf("expected Content-Type application/yaml, got %s", contentType)
	}

	if rec.Body.String() != specContent {
		t.Fatalf("expected %q, got %q", specContent, rec.Body.String())
	}
}
