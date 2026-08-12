package customer

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/entity"
)

func TestListCustomersStatus(t *testing.T) {
	repo := NewRepository()
	service := NewService(repo)
	mux := http.NewServeMux()
	RegisterRoutes(mux, service)

	req := httptest.NewRequest(http.MethodGet, "/customers", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
}

func TestGetCustomerByID(t *testing.T) {
	repo := NewRepository()
	service := NewService(repo)
	mux := http.NewServeMux()
	RegisterRoutes(mux, service)

	customer := entity.Customer{
		ID:          "123",
		Name:        "John Doe",
		PhoneNumber: "1234567890",
		Email:       "john@example.com",
	}

	_, err := repo.Create(context.Background(), customer)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/customers/123", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
}

func TestCreateCustomer(t *testing.T) {
	repo := NewRepository()
	service := NewService(repo)
	mux := http.NewServeMux()
	RegisterRoutes(mux, service)

	body := bytes.NewBufferString(`{"name":"John Doe","email":"john@example.com"}`)
	req := httptest.NewRequest(http.MethodPost, "/customers", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("expected status %d, got %d", http.StatusCreated, rec.Code)
	}
}
