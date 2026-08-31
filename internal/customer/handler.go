package customer

import (
	"encoding/json"
	stderrors "errors"
	"io"
	"net/http"
	"time"

	"github.com/Golang-Training-Team/pkg/common/constant"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/helper"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

// Handler serves customer profile HTTP requests.
type Handler struct {
	service ProfileService
}

// NewHandler creates a customer profile handler.
func NewHandler(service ProfileService) *Handler {
	return &Handler{service: service}
}

// CreateCustomerProfile registers the authenticated customer's KYC profile.
func (handler *Handler) CreateCustomerProfile(c *gin.Context) {
	var request CreateCustomerRequest
	if err := decodeStrictJSON(c, &request); err != nil {
		apiErr := apperrors.BadRequest("Invalid request format")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	if err := binding.Validator.ValidateStruct(request); err != nil {
		apiErr := apperrors.FromGinValidation(err)
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	customerID, ok := helper.UserIDFromContext(c.Request.Context())
	if !ok {
		apiErr := apperrors.Unauthorized("User is not authenticated")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	profile, err := handler.service.CreateProfile(c.Request.Context(), CreateProfileInput{
		CustomerID:    customerID,
		FullName:      request.FullName,
		PhoneNumber:   request.PhoneNumber,
		NationalID:    request.NationalID,
		DateOfBirth:   request.DateOfBirth,
		MonthlyIncome: request.MonthlyIncome,
	})
	if err != nil {
		var apiErr *apperrors.ErrorResponse
		if stderrors.As(err, &apiErr) {
			switch apiErr.Code {
			case string(constant.Conflict), string(constant.ValidationError):
				c.JSON(apiErr.StatusCode(), apiErr)
				return
			}
		}

		logger.ErrorContext(c.Request.Context(), "failed to create customer profile", "customer_id", customerID, "error", err)
		internalErr := apperrors.InternalServerError()
		c.JSON(internalErr.StatusCode(), internalErr)
		return
	}

	c.JSON(http.StatusCreated, CreateCustomerResponse{
		CustomerID: profile.CustomerID,
		FullName:   profile.FullName,
		NationalID: profile.NationalID,
		CreatedAt:  profile.CreatedAt.UTC().Format(time.RFC3339),
	})
}

// GetCustomerProfile returns the authenticated customer's KYC profile.
func (handler *Handler) GetCustomerProfile(c *gin.Context) {
	ctx := c.Request.Context()
	customerID, ok := helper.UserIDFromContext(ctx)
	if !ok {
		apiErr := apperrors.Unauthorized("User is not authenticated")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	profile, err := handler.service.GetProfile(ctx, customerID)
	if err != nil {
		var apiErr *apperrors.ErrorResponse
		if stderrors.As(err, &apiErr) && apiErr.Code == string(constant.NotFound) {
			c.JSON(apiErr.StatusCode(), apiErr)
			return
		}

		logger.ErrorContext(ctx, "failed to get customer profile", "customer_id", customerID, "error", err)
		internalErr := apperrors.InternalServerError()
		c.JSON(internalErr.StatusCode(), internalErr)
		return
	}

	c.JSON(http.StatusOK, GetCustomerProfileResponse{
		CustomerID:    profile.CustomerID,
		FullName:      profile.FullName,
		PhoneNumber:   profile.PhoneNumber,
		NationalID:    profile.NationalID,
		DateOfBirth:   profile.DateOfBirth,
		MonthlyIncome: profile.MonthlyIncome,
	})
}

func decodeStrictJSON(c *gin.Context, destination any) error {
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}

	if err := decoder.Decode(&struct{}{}); !stderrors.Is(err, io.EOF) {
		if err == nil {
			return stderrors.New("request body must contain a single JSON object")
		}
		return err
	}

	return nil
}
