// Package cardapplication provides route handlers for card applications.
package cardapplication

import (
	shareMiddleware "github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers the card application routes.
func RegisterRoutes(v1 *gin.RouterGroup, handler *Handler) {
	customerGroup := v1.Group("", shareMiddleware.RequireRoles(shareMiddleware.RoleCustomer))

	customerGroup.POST("/card-applications", handler.CreateCardApplication)
	customerGroup.GET("/card-applications/me", handler.ListSubmittedCardApplications)

	officerGroup := v1.Group("/card-applications/:id", shareMiddleware.RequireRoles(shareMiddleware.RoleCreditOfficer))

	officerGroup.POST("/approve", handler.ApproveCardApplication)
	officerGroup.POST("/reject", handler.RejectCardApplication)
}
