package updatecustomerprofile

import (
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes mounts the customer profile status update route.
func RegisterRoutes(v1 *gin.RouterGroup, handler *Handler) {
	reviewerGroup := v1.Group("/customers/:id", middleware.RequireRoles(middleware.RoleCreditOfficer))
	reviewerGroup.POST("/update-status", handler.UpdateCustomerProfileStatus)
}
