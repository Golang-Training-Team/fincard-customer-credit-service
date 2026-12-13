package updatecustomerprofile

import (
	stderrors "errors"
	"net/http"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/transformer"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/util"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

// Handler serves customer profile status update HTTP requests.
type Handler struct {
	service Service
}

// NewHandler creates a customer profile status update handler.
func NewHandler(s Service) *Handler {
	return &Handler{service: s}
}

// UpdateCustomerProfileStatus reviews a pending customer profile.
func (handler *Handler) UpdateCustomerProfileStatus(c *gin.Context) {
	ctx := c.Request.Context()
	reviewedBy, ok := middleware.UserIDFromContext(ctx)
	if !ok || reviewedBy == "" {
		apiErr := apperrors.Unauthorized("User is not authenticated")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	customerID := c.Param("id")
	if customerID == "" {
		apiErr := apperrors.BadRequest("Customer ID is required")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	var request model.UpdateProfileStatusRequest
	if err := util.DecodeStrictJSON(c, &request); err != nil {
		apiErr := apperrors.BadRequest("Invalid request format")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}
	if err := binding.Validator.ValidateStruct(request); err != nil {
		apiErr := apperrors.FromGinValidation(err)
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	profile, err := handler.service.UpdateProfileStatus(ctx, customerID, request.Status, reviewedBy)
	if err != nil {
		var apiErr *apperrors.ErrorResponse
		if stderrors.As(err, &apiErr) {
			c.JSON(apiErr.StatusCode(), apiErr)
			return
		}
		logger.ErrorContext(
			ctx, "failed to update customer profile status", "customer_id", customerID, "error", err,
		)
		internalErr := apperrors.InternalServerError()
		c.JSON(internalErr.StatusCode(), internalErr)
		return
	}

	c.JSON(http.StatusOK, transformer.CustomerProfileToResponse(profile))
}
