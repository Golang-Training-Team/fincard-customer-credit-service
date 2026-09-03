package cardapplication

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Golang-Training-Team/pkg/common/helper"
	"github.com/gin-gonic/gin"
)

// mockSubmitter implements ApplicationSubmitter for testing.
type mockSubmitter struct {
	result CardApplication
	err    error
}

func (m *mockSubmitter) SubmitApplication(_ context.Context, customerID string, request SubmitApplicationRequest) (CardApplication, error) {
	if m.err != nil {
		return CardApplication{}, m.err
	}
	m.result.CustomerID = customerID
	m.result.RequestedCreditLimit = request.CreditLimitRequested
	return m.result, nil
}

func TestSubmitCardApplication(t *testing.T) {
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
			ctx := helper.WithUserID(c.Request.Context(), "mock-customer-id")
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		r.POST("/card-applications", handler.SubmitCardApplication)

		bodyBytes, _ := json.Marshal(SubmitApplicationRequest{CreditLimitRequested: 50_000_000, MockScore: 700})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusCreated {
			t.Errorf("Expected 201, got %d: %s", w.Code, w.Body.String())
		}

		var resp SubmitApplicationResponse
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
		r.POST("/card-applications", handler.SubmitCardApplication)

		bodyBytes, _ := json.Marshal(SubmitApplicationRequest{CreditLimitRequested: 50_000_000, MockScore: 700})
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
		r.POST("/card-applications", handler.SubmitCardApplication)

		bodyBytes, _ := json.Marshal(SubmitApplicationRequest{CreditLimitRequested: -100, MockScore: 700})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected 400, got %d", w.Code)
		}
	})
}
