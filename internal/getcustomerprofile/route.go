package getcustomerprofile

import (
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes mounts the get customer profile route.
func RegisterRoutes(v1 *gin.RouterGroup, handler *Handler) {
	g := v1.Group("", middleware.RequireRoles(middleware.RoleCustomer))
	g.GET("/customers/me", handler.GetCustomerProfile)
}
