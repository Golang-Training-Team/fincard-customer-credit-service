package customer

import (
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes mounts customer profile routes.
func RegisterRoutes(v1 *gin.RouterGroup, handler *Handler) {
	g := v1.Group("", middleware.RequireRoles(middleware.RoleCustomer))

	g.POST("/customers", handler.CreateCustomerProfile)
	g.GET("/customers/me", handler.GetCustomerProfile)

	reviewerGroup := v1.Group("/customers/:id", middleware.RequireRoles(middleware.RoleCreditOfficer))
	reviewerGroup.POST("/update-status", handler.UpdateCustomerProfileStatus)
}
