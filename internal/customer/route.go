package customer

import "net/http"

/*
RegisterRoutes registers all routes for the customer package.
*/
func RegisterRoutes(mux *http.ServeMux, service *Service) {
	h := NewHandler(service)
	mux.HandleFunc("GET /customers", h.List)
	mux.HandleFunc("POST /customers", h.Create)
	mux.HandleFunc("GET /customers/{id}", h.GetByID)
}
