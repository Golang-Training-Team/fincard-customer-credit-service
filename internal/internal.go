package internal

import (
	"net/http"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/handler"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/middleware"
	"github.com/Golang-Training-Team/pkg/common/constant"
	shareMiddleware "github.com/Golang-Training-Team/pkg/common/middleware"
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
		customerRoutes := v1.Group("", shareMiddleware.RequireRoles(constant.RoleCustomer))
		{
			// When API is implemented, will change to handle method
			customerRoutes.GET("/customers", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
			customerRoutes.POST("/card-applications", func(c *gin.Context) { c.JSON(http.StatusCreated, gin.H{"status": "created"}) })
		}

		officerRoutes := v1.Group("/card-applications/:id", shareMiddleware.RequireRoles(constant.RoleCreditOfficer))
		{
			// When API is implemented, will change to handle method
			officerRoutes.POST("/approve", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
			officerRoutes.POST("/reject", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
		}
	}

	return r
}
