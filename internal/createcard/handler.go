// Package createcard implements submitting and auto-scoring a credit card application.
package createcard

import (
	stderrors "errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/transformer"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/util"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

const (
	// MockScoreHeader is an optional HTTP header to test score rules during development.
	// NOTE: This header and its evaluation will be removed once KYC and credit bureau scoring are implemented.
	MockScoreHeader = "X-Mock-Credit-Score" //nolint:gosec
	minMockScore    = 300
	maxMockScore    = 850
)

// Handler serves create card application HTTP requests.
type Handler struct {
	service Service
}

// NewHandler creates a create card application handler.
func NewHandler(s Service) *Handler {
	return &Handler{service: s}
}

// CreateCardApplication handles the submission of a new card application.
func (h *Handler) CreateCardApplication(c *gin.Context) {
	var request model.CardApplicationRequest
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

	customerID, ok := middleware.UserIDFromContext(c.Request.Context())
	if !ok {
		apiErr := apperrors.Unauthorized("User is not authenticated")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	ctx := c.Request.Context()
	if rawScore := c.GetHeader(MockScoreHeader); rawScore != "" {
		score, err := strconv.Atoi(rawScore)
		if err != nil || score < minMockScore || score > maxMockScore {
			apiErr := apperrors.BadRequest(
				fmt.Sprintf("%s must be an integer between %d and %d", MockScoreHeader, minMockScore, maxMockScore),
			)
			c.JSON(apiErr.StatusCode(), apiErr)
			return
		}
		ctx = WithMockScore(ctx, score)
	}

	application, err := h.service.CreateCardApplication(ctx, customerID, request)
	if err != nil {
		var apiErr *apperrors.ErrorResponse
		if stderrors.As(err, &apiErr) {
			switch apiErr.Code {
			case string(apperrors.ErrNotFound), string(apperrors.ErrConflict), string(apperrors.ErrValidation):
				c.JSON(apiErr.StatusCode(), apiErr)
				return
			}
		}

		logger.ErrorContext(c.Request.Context(), "failed to create card application", "customer_id", customerID, "error", err)
		internalErr := apperrors.InternalServerError()
		c.JSON(internalErr.StatusCode(), internalErr)
		return
	}

	c.JSON(http.StatusCreated, transformer.CardApplicationToResponse(application))
}
