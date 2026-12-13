// Package internal provides the internal router for the application.
package internal

import (
	"net/http"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/approvecard"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/createcard"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/createcustomerprofile"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/docs"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/getcustomerprofile"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/getsubmittedcard"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/health"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/rejectcard"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/updatecustomerprofile"
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// NewRouter builds the Gin engine with global middleware and mounted routes.
// healthHandler is injected so the readiness probe can use the real DynamoDB client.
func NewRouter(
	healthHandler *health.Handler,
	onboardHandler *createcustomerprofile.Handler,
	getProfileHandler *getcustomerprofile.Handler,
	updateProfileHandler *updatecustomerprofile.Handler,
	createCardHandler *createcard.Handler,
	getSubmittedCardHandler *getsubmittedcard.Handler,
	approveCardHandler *approvecard.Handler,
	rejectCardHandler *rejectcard.Handler,
	docsHandler *docs.Handler,
) http.Handler {
	r := gin.New()

	r.Use(middleware.Recovery())
	r.Use(middleware.Tracing())
	r.Use(middleware.RequestLogger())

	r.GET("/health", healthHandler.Liveness)
	r.GET("/ready", healthHandler.Readiness)
	r.GET("/swagger", docsHandler.UI)
	r.GET("/swagger.yaml", docsHandler.Spec)

	v1 := r.Group("/v1")
	{
		createcustomerprofile.RegisterRoutes(v1, onboardHandler)
		getcustomerprofile.RegisterRoutes(v1, getProfileHandler)
		updatecustomerprofile.RegisterRoutes(v1, updateProfileHandler)
		createcard.RegisterRoutes(v1, createCardHandler)
		getsubmittedcard.RegisterRoutes(v1, getSubmittedCardHandler)
		approvecard.RegisterRoutes(v1, approveCardHandler)
		rejectcard.RegisterRoutes(v1, rejectCardHandler)
	}

	return r
}
