package internal

import (
	"net/http"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardapplication"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/customer"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/handler"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/middleware"
	"github.com/gin-gonic/gin"
)

// NewRouter builds the Gin engine with global middleware and mounted routes.
// health is injected so the readiness probe can use the real DynamoDB client.
func NewRouter(health *handler.HealthHandler) http.Handler {
	r := gin.New()

	r.Use(middleware.Correlation(), middleware.RequestSource(), middleware.RequestLogger())

	r.GET("/health", health.Liveness)
	r.GET("/ready", health.Readiness)

	v1 := r.Group("/v1")
	{
		customer.RegisterRoutes(v1)
		cardapplication.RegisterRoutes(v1)
	}

	return r
}
