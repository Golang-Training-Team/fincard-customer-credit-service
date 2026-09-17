package cardapplication

import (
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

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

// Handler serves card application HTTP requests.
type Handler struct {
	service Service
}

// NewHandler creates a card application handler.
func NewHandler(s Service) *Handler {
	return &Handler{service: s}
}

// CreateCardApplication handles the submission of a new card application.
func (h *Handler) CreateCardApplication(c *gin.Context) {
	var request CardApplicationRequest
	if err := decodeStrictJSON(c, &request); err != nil {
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
	// NOTE: Mock score extraction via header is temporary for testing rule scores and will be removed
	// once KYC verification and credit bureau scoring are implemented.
	if headerVal := c.GetHeader(MockScoreHeader); headerVal != "" {
		parsed, err := strconv.Atoi(headerVal)
		if err != nil || parsed < minMockScore || parsed > maxMockScore {
			apiErr := apperrors.BadRequest(fmt.Sprintf(
				"Invalid %s header: score must be an integer between %d and %d",
				MockScoreHeader, minMockScore, maxMockScore,
			))
			c.JSON(apiErr.StatusCode(), apiErr)
			return
		}
		ctx = WithMockScore(ctx, parsed)
	}

	application, err := h.service.CreateCardApplication(ctx, customerID, request)
	if err != nil {
		var apiErr *apperrors.ErrorResponse
		if stderrors.As(err, &apiErr) {
			c.JSON(apiErr.StatusCode(), apiErr)
			return
		}

		logger.ErrorContext(c.Request.Context(), "failed to submit card application", "customer_id", customerID, "error", err)
		internalErr := apperrors.InternalServerError()
		c.JSON(internalErr.StatusCode(), internalErr)
		return
	}

	c.JSON(http.StatusCreated, toCardApplicationResponse(application))
}

// ListSubmittedCardApplications returns card applications submitted by the authenticated customer.
func (h *Handler) ListSubmittedCardApplications(c *gin.Context) {
	customerID, ok := middleware.UserIDFromContext(c.Request.Context())
	if !ok {
		apiErr := apperrors.Unauthorized("User is not authenticated")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	var query ListCardApplicationsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		apiErr := apperrors.BadRequest("Invalid query parameters")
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

	items := make([]CardApplicationResponse, 0, len(applications))
	for _, app := range applications {
		items = append(items, toCardApplicationResponse(app))
	}

	c.JSON(http.StatusOK, ListCardApplicationsResponse{
		Items:      items,
		NextCursor: nextCursor,
	})
}

func toCardApplicationResponse(application CardApplication) CardApplicationResponse {
	return CardApplicationResponse{
		ID:                   application.ID,
		CustomerID:           application.CustomerID,
		Status:               string(application.Status),
		RequestedCreditLimit: application.RequestedCreditLimit,
		ApprovedCreditLimit:  application.ApprovedCreditLimit,
		Score:                application.Score,
		DecisionType:         string(application.DecisionType),
		DecisionBy:           application.DecisionBy,
		DecisionReason:       application.DecisionReason,
		DecisionAt:           application.DecisionAt,
		CreatedAt:            application.CreatedAt.Format(time.RFC3339),
	}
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

// ApproveCardApplication handles the manual approval of a card application.
func (h *Handler) ApproveCardApplication(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		apiErr := apperrors.BadRequest("Application ID is required")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	var request ApproveApplicationRequest
	if err := decodeStrictJSON(c, &request); err != nil {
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

	application, err := h.service.ApproveApplication(c.Request.Context(), id, request, officerID)
	if err != nil {
		var apiErr *apperrors.ErrorResponse
		if stderrors.As(err, &apiErr) {
			c.JSON(apiErr.StatusCode(), apiErr)
			return
		}

		logger.ErrorContext(c.Request.Context(), "failed to approve card application", "application_id", id, "error", err)
		internalErr := apperrors.InternalServerError()
		c.JSON(internalErr.StatusCode(), internalErr)
		return
	}

	c.JSON(http.StatusOK, toCardApplicationResponse(application))
}

// RejectCardApplication handles the manual rejection of a card application.
func (h *Handler) RejectCardApplication(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		apiErr := apperrors.BadRequest("Application ID is required")
		c.JSON(apiErr.StatusCode(), apiErr)
		return
	}

	var request RejectApplicationRequest
	if err := decodeStrictJSON(c, &request); err != nil {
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

	c.JSON(http.StatusOK, toCardApplicationResponse(application))
}
