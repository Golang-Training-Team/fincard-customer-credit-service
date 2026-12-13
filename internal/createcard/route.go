package createcard

import (
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes mounts the create card application route.
func RegisterRoutes(v1 *gin.RouterGroup, handler *Handler) {
	customerGroup := v1.Group("", middleware.RequireRoles(middleware.RoleCustomer))
	customerGroup.POST("/card-applications", handler.CreateCardApplication)
}
