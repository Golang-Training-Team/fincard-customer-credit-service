package card

import "net/http"

/*
RegisterRoutes registers all routes for the card package.
*/
func RegisterRoutes(mux *http.ServeMux, service *Service) {
	h := NewHandler(service)
	mux.HandleFunc("GET /cards", h.List)
	mux.HandleFunc("POST /cards", h.Create)
	mux.HandleFunc("GET /cards/{id}", h.GetByID)
}
