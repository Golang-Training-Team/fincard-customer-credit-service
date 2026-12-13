package approvecard

import (
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes mounts the approve card application route.
func RegisterRoutes(v1 *gin.RouterGroup, handler *Handler) {
	officerGroup := v1.Group("/card-applications/:id", middleware.RequireRoles(middleware.RoleCreditOfficer))
	officerGroup.POST("/approve", handler.ApproveCardApplication)
}
