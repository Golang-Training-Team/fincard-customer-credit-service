package createcustomerprofile

import (
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes mounts customer onboarding routes.
func RegisterRoutes(v1 *gin.RouterGroup, handler *Handler) {
	g := v1.Group("", middleware.RequireRoles(middleware.RoleCustomer))
	g.POST("/customers", handler.CreateCustomerProfile)
}
