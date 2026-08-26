package customer

import (
	"net/http"

	"github.com/Golang-Training-Team/pkg/common/constant"
	shareMiddleware "github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers the customer routes.
// TODO: When ticket implement API is ready, will add the real handler in this method
func RegisterRoutes(v1 *gin.RouterGroup) {
	g := v1.Group("", shareMiddleware.RequireRoles(constant.RoleCustomer))

	g.GET("/customers", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
}
