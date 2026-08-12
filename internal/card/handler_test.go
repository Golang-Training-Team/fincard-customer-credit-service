package card

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListCards(t *testing.T) {
	repo := NewRepository()
	service := NewService(repo)
	mux := http.NewServeMux()
	RegisterRoutes(mux, service)

	req := httptest.NewRequest(http.MethodGet, "/cards", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
}

func TestGetCardByID(t *testing.T) {
	repo := NewRepository()
	service := NewService(repo)
	mux := http.NewServeMux()
	RegisterRoutes(mux, service)

	req := httptest.NewRequest(http.MethodGet, "/cards/card-123", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
}

func TestCreateCard(t *testing.T) {
	repo := NewRepository()
	service := NewService(repo)
	mux := http.NewServeMux()
	RegisterRoutes(mux, service)

	body := bytes.NewBufferString(`{"card_number":"1234-5678-9012-3456","card_holder_name":"John Doe"}`)
	req := httptest.NewRequest(http.MethodPost, "/cards", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("expected status %d, got %d", http.StatusCreated, rec.Code)
	}
}
