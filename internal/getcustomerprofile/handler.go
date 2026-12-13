package getcustomerprofile

import (
	stderrors "errors"
	"net/http"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/transformer"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// Handler serves get customer profile HTTP requests.
type Handler struct {
	service Service
}

// NewHandler creates a get customer profile handler.
func NewHandler(s Service) *Handler {
	return &Handler{service: s}
}

// GetCustomerProfile returns the authenticated customer's KYC profile.
func (handler *Handler) GetCustomerProfile(c *gin.Context) {
	ctx := c.Request.Context()
	customerID, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		apiErr := apperrors.Unauthorized("User is not authenticated")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	profile, err := handler.service.GetProfile(ctx, customerID)
	if err != nil {
		var apiErr *apperrors.ErrorResponse
		if stderrors.As(err, &apiErr) && apiErr.Code == string(apperrors.ErrNotFound) {
			c.JSON(apiErr.StatusCode(), apiErr)
			return
		}

		logger.ErrorContext(ctx, "failed to get customer profile", "customer_id", customerID, "error", err)
		internalErr := apperrors.InternalServerError()
		c.JSON(internalErr.StatusCode(), internalErr)
		return
	}

	c.JSON(http.StatusOK, transformer.CustomerProfileToResponse(profile))
}
