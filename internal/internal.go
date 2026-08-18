package internal

import (
	"net/http"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/middleware"
	"github.com/gin-gonic/gin"
)

func NewRouter() http.Handler {
	r := gin.New()

	r.Use(middleware.Correlation(), middleware.RequestSource(), middleware.RequestLogger())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	return r
}
