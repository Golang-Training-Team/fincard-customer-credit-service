// Package getsubmittedcard implements listing submitted credit card applications for a customer.
package getsubmittedcard

import (
	stderrors "errors"
	"net/http"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/transformer"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

// Handler serves list submitted card applications HTTP requests.
type Handler struct {
	service Service
}

// NewHandler creates a get submitted card applications handler.
func NewHandler(s Service) *Handler {
	return &Handler{service: s}
}

// ListSubmittedCardApplications handles listing submitted card applications for the authenticated customer.
func (h *Handler) ListSubmittedCardApplications(c *gin.Context) {
	customerID, ok := middleware.UserIDFromContext(c.Request.Context())
	if !ok {
		apiErr := apperrors.Unauthorized("User is not authenticated")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	var query model.ListCardApplicationsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		apiErr := apperrors.FromGinValidation(err)
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	applications, nextCursor, err := h.service.ListApplicationsByCustomer(
		c.Request.Context(),
		customerID,
		query.Limit,
		query.Cursor,
	)
	if err != nil {
		var apiErr *apperrors.ErrorResponse
		if stderrors.As(err, &apiErr) {
			c.JSON(apiErr.StatusCode(), apiErr)
			return
		}

		logger.ErrorContext(c.Request.Context(), "failed to list card applications", "customer_id", customerID, "error", err)
		internalErr := apperrors.InternalServerError()
		c.JSON(internalErr.StatusCode(), internalErr)
		return
	}

	items := make([]model.CardApplicationResponse, 0, len(applications))
	for _, app := range applications {
		items = append(items, transformer.CardApplicationToResponse(app))
	}

	c.JSON(http.StatusOK, model.ListCardApplicationsResponse{
		Items:      items,
		NextCursor: nextCursor,
	})
}
