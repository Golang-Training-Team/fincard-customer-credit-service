// Package cardapplication provides route handlers for card applications.
package cardapplication

import (
	"net/http"

	"github.com/Golang-Training-Team/pkg/common/constant"
	shareMiddleware "github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers the card application routes.
// TODO: When ticket implement API is ready, will add the real handler in this method
func RegisterRoutes(v1 *gin.RouterGroup) {
	customerGroup := v1.Group("", shareMiddleware.RequireRoles(constant.RoleCustomer))

	customerGroup.POST("/card-applications", func(c *gin.Context) {
		c.JSON(http.StatusCreated, gin.H{"status": "created"})
	})

	officerGroup := v1.Group("/card-applications/:id", shareMiddleware.RequireRoles(constant.RoleCreditOfficer))

	officerGroup.POST("/approve", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	officerGroup.POST("/reject", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
}
