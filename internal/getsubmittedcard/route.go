package getsubmittedcard

import (
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes mounts the list submitted card applications route.
func RegisterRoutes(v1 *gin.RouterGroup, handler *Handler) {
	customerGroup := v1.Group("", middleware.RequireRoles(middleware.RoleCustomer))
	customerGroup.GET("/card-applications/me", handler.ListSubmittedCardApplications)
}
