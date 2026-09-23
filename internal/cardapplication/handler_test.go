package cardapplication

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
)

// mockSubmitter implements Service for testing.
type mockSubmitter struct {
	result         CardApplication
	err            error
	listResult     []CardApplication
	listNextCursor string
	listErr        error
	lastLimit      int32
	lastCursor     string
	lastCtx        context.Context
}

func (m *mockSubmitter) ApproveApplication(_ context.Context, _ string, _ ApproveApplicationRequest, _ string) (CardApplication, error) {
	if m.err != nil {
		return CardApplication{}, m.err
	}
	return m.result, nil
}

func (m *mockSubmitter) RejectApplication(_ context.Context, _ string, _ RejectApplicationRequest, _ string) (CardApplication, error) {
	if m.err != nil {
		return CardApplication{}, m.err
	}
	return m.result, nil
}

func (m *mockSubmitter) CreateCardApplication(ctx context.Context, customerID string, request CardApplicationRequest) (CardApplication, error) {
	if m.err != nil {
		return CardApplication{}, m.err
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
) ([]CardApplication, string, error) {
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
			result: CardApplication{
				ID:                   "test-id",
				Status:               StatusApproved,
				RequestedCreditLimit: 50_000_000,
				ApprovedCreditLimit:  50_000_000,
				DecisionType:         DecisionTypeAuto,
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

		bodyBytes, _ := json.Marshal(CardApplicationRequest{CreditLimitRequested: 50_000_000})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusCreated {
			t.Errorf("Expected 201, got %d: %s", w.Code, w.Body.String())
		}

		var resp CardApplicationResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to unmarshal response: %v", err)
		}
		if resp.CustomerID != "mock-customer-id" {
			t.Errorf("Expected customer_id mock-customer-id, got %s", resp.CustomerID)
		}
		if resp.Status != string(StatusApproved) {
			t.Errorf("Expected status APPROVED, got %s", resp.Status)
		}
	})

	t.Run("unauthorized", func(t *testing.T) {
		handler := NewHandler(&mockSubmitter{})
		r := gin.New()
		r.POST("/card-applications", handler.CreateCardApplication)

		bodyBytes, _ := json.Marshal(CardApplicationRequest{CreditLimitRequested: 50_000_000})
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

		bodyBytes, _ := json.Marshal(CardApplicationRequest{CreditLimitRequested: -100})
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
			result: CardApplication{
				ID:     "test-id",
				Status: StatusApproved,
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

		bodyBytes, _ := json.Marshal(CardApplicationRequest{CreditLimitRequested: 50_000_000})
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

		bodyBytes, _ := json.Marshal(CardApplicationRequest{CreditLimitRequested: 50_000_000})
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

		bodyBytes, _ := json.Marshal(CardApplicationRequest{CreditLimitRequested: 50_000_000})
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

		bodyBytes, _ := json.Marshal(CardApplicationRequest{CreditLimitRequested: 50_000_000})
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

func TestListSubmittedCardApplications(t *testing.T) {
	gin.SetMode(gin.TestMode)

	now := time.Now().UTC()
	t.Run("success_with_applications", func(t *testing.T) {
		mockService := &mockSubmitter{
			listResult: []CardApplication{
				{
					ID:                   "app-1",
					CustomerID:           "mock-customer-id",
					Status:               StatusApproved,
					RequestedCreditLimit: 50_000_000,
					ApprovedCreditLimit:  30_000_000,
					DecisionType:         DecisionTypeAuto,
					DecisionBy:           "system",
					DecisionReason:       "Automated rules passed",
					DecisionAt:           &now,
					CreatedAt:            now,
				},
			},
			listNextCursor: "encoded-cursor-token",
		}
		handler := NewHandler(mockService)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.GET("/card-applications/me", handler.ListSubmittedCardApplications)

		req, _ := http.NewRequest(http.MethodGet, "/card-applications/me", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
		}

		var resp ListCardApplicationsResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to unmarshal response: %v", err)
		}
		if len(resp.Items) != 1 {
			t.Fatalf("Expected 1 application, got %d", len(resp.Items))
		}
		if resp.Items[0].ID != "app-1" || resp.Items[0].CustomerID != "mock-customer-id" {
			t.Errorf("Unexpected application details: %+v", resp.Items[0])
		}
		if resp.Items[0].Status != string(StatusApproved) {
			t.Errorf("Expected status APPROVED, got %s", resp.Items[0].Status)
		}
		if resp.NextCursor != "encoded-cursor-token" {
			t.Errorf("Expected next_cursor %q, got %q", "encoded-cursor-token", resp.NextCursor)
		}
	})

	t.Run("success_with_query_params", func(t *testing.T) {
		mockService := &mockSubmitter{
			listResult:     nil,
			listNextCursor: "",
		}
		handler := NewHandler(mockService)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.GET("/card-applications/me", handler.ListSubmittedCardApplications)

		req, _ := http.NewRequest(http.MethodGet, "/card-applications/me?limit=15&cursor=some-cursor", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
		}
		if mockService.lastLimit != 15 {
			t.Errorf("Expected limit 15, got %d", mockService.lastLimit)
		}
		if mockService.lastCursor != "some-cursor" {
			t.Errorf("Expected cursor 'some-cursor', got %q", mockService.lastCursor)
		}
	})

	t.Run("invalid_query_params", func(t *testing.T) {
		handler := NewHandler(&mockSubmitter{})

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.GET("/card-applications/me", handler.ListSubmittedCardApplications)

		// limit < 1 fails min=1 binding
		req, _ := http.NewRequest(http.MethodGet, "/card-applications/me?limit=-1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected 400 Bad Request, got %d", w.Code)
		}
	})

	t.Run("success_empty_list", func(t *testing.T) {
		mockService := &mockSubmitter{
			listResult: nil,
		}
		handler := NewHandler(mockService)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.GET("/card-applications/me", handler.ListSubmittedCardApplications)

		req, _ := http.NewRequest(http.MethodGet, "/card-applications/me", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
		}

		var resp ListCardApplicationsResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to unmarshal response: %v", err)
		}
		if len(resp.Items) != 0 {
			t.Errorf("Expected 0 items, got %d", len(resp.Items))
		}
	})

	t.Run("unauthorized", func(t *testing.T) {
		handler := NewHandler(&mockSubmitter{})
		r := gin.New()
		r.GET("/card-applications/me", handler.ListSubmittedCardApplications)

		req, _ := http.NewRequest(http.MethodGet, "/card-applications/me", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("Expected 401, got %d", w.Code)
		}
	})

	t.Run("customer_not_found", func(t *testing.T) {
		mockService := &mockSubmitter{
			listErr: apperrors.NotFound("Customer profile not found"),
		}
		handler := NewHandler(mockService)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.GET("/card-applications/me", handler.ListSubmittedCardApplications)

		req, _ := http.NewRequest(http.MethodGet, "/card-applications/me", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected 404, got %d", w.Code)
		}
	})

	t.Run("service_internal_error", func(t *testing.T) {
		mockService := &mockSubmitter{
			listErr: errors.New("database connection failure"),
		}
		handler := NewHandler(mockService)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.GET("/card-applications/me", handler.ListSubmittedCardApplications)

		req, _ := http.NewRequest(http.MethodGet, "/card-applications/me", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("Expected 500, got %d", w.Code)
		}
	})
}

func TestApproveCardApplication(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("success", func(t *testing.T) {
		mockService := &mockSubmitter{
			result: CardApplication{
				ID:                   "app-1",
				CustomerID:           "cust-1",
				Status:               StatusApproved,
				RequestedCreditLimit: 50_000_000,
				ApprovedCreditLimit:  50_000_000,
				Score:                720,
				DecisionType:         DecisionTypeManual,
				DecisionBy:           "officer-1",
				DecisionReason:       "Verified income",
				CreatedAt:            time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC),
			},
		}
		handler := NewHandler(mockService)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "officer-1")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.POST("/card-applications/:id/approve", handler.ApproveCardApplication)

		bodyBytes, _ := json.Marshal(ApproveApplicationRequest{CustomerID: "cust-1", CreditLimitApproved: 50_000_000, Reason: "Verified income"})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications/app-1/approve", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
		}

		var resp CardApplicationResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to unmarshal response: %v", err)
		}
		if resp.ID != "app-1" || resp.Status != "APPROVED" || resp.Score != 720 || resp.ApprovedCreditLimit != 50_000_000 {
			t.Fatalf("Unexpected response fields: %+v", resp)
		}
	})

	t.Run("unauthorized", func(t *testing.T) {
		mockService := &mockSubmitter{}
		handler := NewHandler(mockService)

		r := gin.New()
		r.POST("/card-applications/:id/approve", handler.ApproveCardApplication)

		bodyBytes, _ := json.Marshal(ApproveApplicationRequest{CustomerID: "cust-1", CreditLimitApproved: 50_000_000, Reason: "Verified income"})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications/app-1/approve", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("Expected 401, got %d", w.Code)
		}
	})

	t.Run("invalid_payload", func(t *testing.T) {
		mockService := &mockSubmitter{}
		handler := NewHandler(mockService)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "officer-1")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.POST("/card-applications/:id/approve", handler.ApproveCardApplication)

		bodyBytes, _ := json.Marshal(ApproveApplicationRequest{CustomerID: "cust-1", CreditLimitApproved: 0, Reason: ""})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications/app-1/approve", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("Expected 400, got %d", w.Code)
		}
	})
}

func TestRejectCardApplication(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("success", func(t *testing.T) {
		mockService := &mockSubmitter{
			result: CardApplication{
				ID:                   "app-1",
				CustomerID:           "cust-1",
				Status:               StatusRejected,
				RequestedCreditLimit: 50_000_000,
				Score:                450,
				DecisionType:         DecisionTypeManual,
				DecisionBy:           "officer-1",
				DecisionReason:       "DTI too high",
				CreatedAt:            time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC),
			},
		}
		handler := NewHandler(mockService)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "officer-1")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.POST("/card-applications/:id/reject", handler.RejectCardApplication)

		bodyBytes, _ := json.Marshal(RejectApplicationRequest{CustomerID: "cust-1", Reason: "DTI too high"})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications/app-1/reject", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
		}

		var resp CardApplicationResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to unmarshal response: %v", err)
		}
		if resp.ID != "app-1" || resp.Status != "REJECTED" || resp.Score != 450 {
			t.Fatalf("Unexpected response fields: %+v", resp)
		}
	})

	t.Run("invalid_payload", func(t *testing.T) {
		mockService := &mockSubmitter{}
		handler := NewHandler(mockService)

		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := logger.WithUserID(c.Request.Context(), "officer-1")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.POST("/card-applications/:id/reject", handler.RejectCardApplication)

		bodyBytes, _ := json.Marshal(RejectApplicationRequest{})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications/app-1/reject", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("Expected 400, got %d", w.Code)
		}
	})
}
