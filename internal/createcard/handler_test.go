package createcard

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
)

// mockSubmitter implements Service for testing.
type mockSubmitter struct {
	result         model.CardApplication
	err            error
	listResult     []model.CardApplication
	listNextCursor string
	listErr        error
	lastLimit      int32
	lastCursor     string
	lastCtx        context.Context
}

func (m *mockSubmitter) ApproveApplication(_ context.Context, _ string, _ model.ApproveApplicationRequest, _ string) (model.CardApplication, error) {
	if m.err != nil {
		return model.CardApplication{}, m.err
	}
	return m.result, nil
}

func (m *mockSubmitter) RejectApplication(_ context.Context, _ string, _ model.RejectApplicationRequest, _ string) (model.CardApplication, error) {
	if m.err != nil {
		return model.CardApplication{}, m.err
	}
	return m.result, nil
}

func (m *mockSubmitter) CreateCardApplication(ctx context.Context, customerID string, request model.CardApplicationRequest) (model.CardApplication, error) {
	if m.err != nil {
		return model.CardApplication{}, m.err
	}
	m.lastCtx = ctx
	m.result.CustomerID = customerID
	m.result.RequestedCreditLimit = request.CreditLimitRequested
	return m.result, nil
}

func (m *mockSubmitter) ListApplicationsByCustomer(
	_ context.Context,
	_ string,
	limit int32,
	cursor string,
) ([]model.CardApplication, string, error) {
	m.lastLimit = limit
	m.lastCursor = cursor
	if m.listErr != nil {
		return nil, "", m.listErr
	}
	return m.listResult, m.listNextCursor, nil
}


func TestCreateCardApplication(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("success_auto_approved", func(t *testing.T) {
		submitter := &mockSubmitter{
			result: model.CardApplication{
				ID:                   "test-id",
				Status:               model.CardApplicationStatusApproved,
				RequestedCreditLimit: 50_000_000,
				ApprovedCreditLimit:  50_000_000,
				DecisionType:         model.DecisionTypeAuto,
				DecisionBy:           "system",
				DecisionReason:       "Automated rules passed",
			},
		}
		handler := NewHandler(submitter)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.POST("/card-applications", handler.CreateCardApplication)

		bodyBytes, _ := json.Marshal(model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusCreated {
			t.Errorf("Expected 201, got %d: %s", w.Code, w.Body.String())
		}

		var resp model.CardApplicationResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to unmarshal response: %v", err)
		}
		if resp.CustomerID != "mock-customer-id" {
			t.Errorf("Expected customer_id mock-customer-id, got %s", resp.CustomerID)
		}
		if resp.Status != string(model.CardApplicationStatusApproved) {
			t.Errorf("Expected status APPROVED, got %s", resp.Status)
		}
	})

	t.Run("unauthorized", func(t *testing.T) {
		handler := NewHandler(&mockSubmitter{})
		r := gin.New()
		r.POST("/card-applications", handler.CreateCardApplication)

		bodyBytes, _ := json.Marshal(model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("Expected 401, got %d", w.Code)
		}
	})

	t.Run("invalid_payload_negative_limit", func(t *testing.T) {
		handler := NewHandler(&mockSubmitter{})
		r := gin.New()
		r.POST("/card-applications", handler.CreateCardApplication)

		bodyBytes, _ := json.Marshal(model.CardApplicationRequest{CreditLimitRequested: -100})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected 400, got %d", w.Code)
		}
	})

	t.Run("valid_mock_score_header", func(t *testing.T) {
		submitter := &mockSubmitter{
			result: model.CardApplication{
				ID:     "test-id",
				Status: model.CardApplicationStatusApproved,
			},
		}
		handler := NewHandler(submitter)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.POST("/card-applications", handler.CreateCardApplication)

		bodyBytes, _ := json.Marshal(model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Mock-Credit-Score", "750")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusCreated {
			t.Fatalf("Expected 201, got %d: %s", w.Code, w.Body.String())
		}
		score, ok := MockScoreFromContext(submitter.lastCtx)
		if !ok || score != 750 {
			t.Errorf("Expected score 750 in context, got %d (ok=%v)", score, ok)
		}
	})

	t.Run("invalid_mock_score_header_non_integer", func(t *testing.T) {
		handler := NewHandler(&mockSubmitter{})
		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.POST("/card-applications", handler.CreateCardApplication)

		bodyBytes, _ := json.Marshal(model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Mock-Credit-Score", "invalid-number")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected 400, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("invalid_mock_score_header_out_of_range", func(t *testing.T) {
		handler := NewHandler(&mockSubmitter{})
		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.POST("/card-applications", handler.CreateCardApplication)

		bodyBytes, _ := json.Marshal(model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Mock-Credit-Score", "999")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected 400, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("customer_profile_not_approved", func(t *testing.T) {
		handler := NewHandler(&mockSubmitter{
			err: apperrors.Conflict("Customer KYC verification is not approved"),
		})
		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.POST("/card-applications", handler.CreateCardApplication)

		bodyBytes, _ := json.Marshal(model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusConflict {
			t.Errorf("Expected 409, got %d: %s", w.Code, w.Body.String())
		}
		var errResp apperrors.ErrorResponse
		if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
			t.Fatalf("Failed to unmarshal error response: %v", err)
		}
		if errResp.Message != "Customer KYC verification is not approved" {
			t.Errorf("Expected message 'Customer KYC verification is not approved', got %q", errResp.Message)
		}
	})
}

