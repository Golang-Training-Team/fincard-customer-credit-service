package rejectcard

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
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


func TestRejectCardApplication(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("success", func(t *testing.T) {
		mockService := &mockSubmitter{
			result: model.CardApplication{
				ID:                   "app-1",
				CustomerID:           "cust-1",
				Status:               model.CardApplicationStatusRejected,
				RequestedCreditLimit: 50_000_000,
				Score:                450,
				DecisionType:         model.DecisionTypeManual,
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

		bodyBytes, _ := json.Marshal(model.RejectApplicationRequest{CustomerID: "cust-1", Reason: "DTI too high"})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications/app-1/reject", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
		}

		var resp model.CardApplicationResponse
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

		bodyBytes, _ := json.Marshal(model.RejectApplicationRequest{})
		req, _ := http.NewRequest(http.MethodPost, "/card-applications/app-1/reject", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("Expected 400, got %d", w.Code)
		}
	})
}
