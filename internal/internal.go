// Package internal provides the internal router for the application.
package internal

import (
	"net/http"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardapplication"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/customer"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/docs"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/health"
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// NewRouter builds the Gin engine with global middleware and mounted routes.
// healthHandler is injected so the readiness probe can use the real DynamoDB client.
func NewRouter(
	healthHandler *health.Handler,
	customerHandler *customer.Handler,
	cardAppHandler *cardapplication.Handler,
	docsHandler *docs.Handler,
) http.Handler {
	r := gin.New()

	r.Use(middleware.Recovery())
	r.Use(middleware.Tracing())
	r.Use(middleware.RequestLogger())

	r.GET("/health", healthHandler.Liveness)
	r.GET("/ready", healthHandler.Readiness)
	r.GET("/swagger", docsHandler.UI)
	r.GET("/swagger.yaml", docsHandler.Spec)

	v1 := r.Group("/v1")
	{
		customer.RegisterRoutes(v1, customerHandler)
		cardapplication.RegisterRoutes(v1, cardAppHandler)
	}

	return r
}
