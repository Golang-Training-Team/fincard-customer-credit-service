// Package rejectcard implements manual rejection of credit card applications.
package rejectcard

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

// Handler serves reject card application HTTP requests.
type Handler struct {
	service Service
}

// NewHandler creates a reject card application handler.
func NewHandler(s Service) *Handler {
	return &Handler{service: s}
}

// RejectCardApplication handles the manual rejection of a card application.
func (h *Handler) RejectCardApplication(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		apiErr := apperrors.BadRequest("Application ID is required")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	var request model.RejectApplicationRequest
	if err := util.DecodeStrictJSON(c, &request); err != nil {
		logger.ErrorContext(c.Request.Context(), "failed to decode request", "error", err)
		apiErr := apperrors.BadRequest("Invalid request format")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	if err := binding.Validator.ValidateStruct(request); err != nil {
		apiErr := apperrors.FromGinValidation(err)
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	officerID, ok := middleware.UserIDFromContext(c.Request.Context())
	if !ok {
		apiErr := apperrors.Unauthorized("User is not authenticated")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	application, err := h.service.RejectApplication(c.Request.Context(), id, request, officerID)
	if err != nil {
		var apiErr *apperrors.ErrorResponse
		if stderrors.As(err, &apiErr) {
			c.JSON(apiErr.StatusCode(), apiErr)
			return
		}

		logger.ErrorContext(c.Request.Context(), "failed to reject card application", "application_id", id, "error", err)
		internalErr := apperrors.InternalServerError()
		c.JSON(internalErr.StatusCode(), internalErr)
		return
	}

	c.JSON(http.StatusOK, transformer.CardApplicationToResponse(application))
}
