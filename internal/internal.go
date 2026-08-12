package internal

import (
	"encoding/json"
	"net/http"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/card"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/customer"
)

func NewRouter() http.Handler {
	cardRepo := card.NewRepository()
	cardService := card.NewService(cardRepo)

	customerRepo := customer.NewRepository()
	customerService := customer.NewService(customerRepo)

	mux := http.NewServeMux()

	card.RegisterRoutes(mux, cardService)
	customer.RegisterRoutes(mux, customerService)

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	return mux
}
