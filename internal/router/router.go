package router

import (
	"github.com/gin-gonic/gin"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/handler"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/middleware"
)

// New creates a Gin engine with global middleware and probe routes.
func New(healthHandler *handler.HealthHandler) *gin.Engine {
	r := gin.New()

	r.Use(gin.Recovery())
	r.Use(middleware.CorrelationID())
	r.Use(middleware.StructuredLogger())

	r.GET("/health", healthHandler.Liveness)
	r.GET("/ready", healthHandler.Readiness)

	return r
}
