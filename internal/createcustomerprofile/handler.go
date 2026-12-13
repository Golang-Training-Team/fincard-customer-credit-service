package createcustomerprofile

import (
	"context"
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

// Handler serves customer onboarding HTTP requests.
type Handler struct {
	service Service
}

// NewHandler creates a customer onboarding handler.
func NewHandler(s Service) *Handler {
	return &Handler{service: s}
}

// CreateCustomerProfile registers the authenticated customer's KYC profile.
func (handler *Handler) CreateCustomerProfile(c *gin.Context) {
	var request model.CreateCustomerRequest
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

	customerID, userEmail, correlationID, identityErr := registrationIdentity(c.Request.Context())
	if identityErr != nil {
		c.JSON(identityErr.StatusCode(), identityErr)
		return
	}

	profile, err := handler.service.CreateProfile(c.Request.Context(), model.CreateProfileInput{
		CustomerID:    customerID,
		FullName:      request.FullName,
		PhoneNumber:   request.PhoneNumber,
		NationalID:    request.NationalID,
		DateOfBirth:   request.DateOfBirth,
		MonthlyIncome: request.MonthlyIncome,
		Email:         userEmail,
		CorrelationID: correlationID,
	})
	if err != nil {
		var apiErr *apperrors.ErrorResponse
		if stderrors.As(err, &apiErr) {
			switch apiErr.Code {
			case string(apperrors.ErrConflict), string(apperrors.ErrValidation):
				c.JSON(apiErr.StatusCode(), apiErr)
				return
			}
		}

		logger.ErrorContext(c.Request.Context(), "failed to create customer profile", "customer_id", customerID, "error", err)
		internalErr := apperrors.InternalServerError()
		c.JSON(internalErr.StatusCode(), internalErr)
		return
	}

	c.JSON(http.StatusCreated, transformer.CustomerProfileToCreateResponse(profile))
}

func registrationIdentity(ctx context.Context) (string, string, string, *apperrors.ErrorResponse) {
	customerID, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		return "", "", "", apperrors.Unauthorized("User is not authenticated")
	}
	userEmail, ok := middleware.UserEmailFromContext(ctx)
	if !ok {
		return "", "", "", apperrors.Unauthorized("Authenticated user email is missing")
	}
	correlationID, ok := logger.CorrelationIDFromContext(ctx)
	if !ok {
		logger.ErrorContext(ctx, "missing correlation ID for customer registration")
		return "", "", "", apperrors.InternalServerError()
	}
	return customerID, userEmail, correlationID, nil
}
