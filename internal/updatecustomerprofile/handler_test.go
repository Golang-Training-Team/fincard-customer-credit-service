package updatecustomerprofile

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
)

type stubProfileUpdater struct {
	profile       model.Profile
	getCustomerID string
	updateStatus  model.ProfileStatus
	reviewedBy    string
	updateErr     error
	updateCalls   int
}

func (s *stubProfileUpdater) UpdateProfileStatus(
	_ context.Context, customerID string, status model.ProfileStatus, reviewedBy string,
) (model.Profile, error) {
	s.updateCalls++
	s.getCustomerID = customerID
	s.updateStatus = status
	s.reviewedBy = reviewedBy
	return s.profile, s.updateErr
}

func TestHandlerUpdateCustomerProfileStatusSuccess(t *testing.T) {
	for _, status := range []model.ProfileStatus{model.ProfileStatusApproved, model.ProfileStatusRejected} {
		t.Run(string(status), func(t *testing.T) {
			service := &stubProfileUpdater{profile: model.Profile{
				CustomerID: "customer-1", FullName: "Nguyen Van A", PhoneNumber: "+84901234567",
				NationalID: "012345678901", DateOfBirth: "1995-01-01", MonthlyIncome: 15_000_000,
				Status: status,
			}}
			recorder := performUpdateStatusRequest(NewHandler(service), "customer-1", `{"status":"`+string(status)+`"}`)

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
			}
			if service.updateCalls != 1 || service.getCustomerID != "customer-1" ||
				service.updateStatus != status || service.reviewedBy != "officer-1" {
				t.Fatalf(
					"service calls=%d customer=%q status=%q reviewer=%q",
					service.updateCalls, service.getCustomerID, service.updateStatus, service.reviewedBy,
				)
			}
			if !strings.Contains(recorder.Body.String(), `"status":"`+string(status)+`"`) {
				t.Fatalf("response = %s", recorder.Body.String())
			}
		})
	}
}

func TestHandlerUpdateCustomerProfileStatusRequiresReviewerIdentity(t *testing.T) {
	service := &stubProfileUpdater{}
	recorder := performUpdateStatusRequestWithoutIdentity(
		NewHandler(service), "customer-1", `{"status":"APPROVED"}`,
	)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body=%s", recorder.Code, recorder.Body.String())
	}
	if service.updateCalls != 0 {
		t.Fatalf("service calls = %d, want 0", service.updateCalls)
	}
}

func TestHandlerUpdateCustomerProfileStatusBadRequests(t *testing.T) {
	tests := []struct {
		name       string
		customerID string
		body       string
	}{
		{name: "missing customer ID", body: `{"status":"APPROVED"}`},
		{name: "missing status", customerID: "customer-1", body: `{}`},
		{name: "pending status", customerID: "customer-1", body: `{"status":"PENDING"}`},
		{name: "lowercase status", customerID: "customer-1", body: `{"status":"approved"}`},
		{name: "unknown status", customerID: "customer-1", body: `{"status":"UNKNOWN"}`},
		{name: "malformed JSON", customerID: "customer-1", body: `{"status":`},
		{name: "extra field", customerID: "customer-1", body: `{"status":"APPROVED","reason":"ok"}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &stubProfileUpdater{}
			recorder := performUpdateStatusRequest(NewHandler(service), test.customerID, test.body)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
			}
			if service.updateCalls != 0 {
				t.Fatalf("service calls = %d, want 0", service.updateCalls)
			}
		})
	}
}

func TestHandlerUpdateCustomerProfileStatusErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "not found", err: apperrors.NotFound("Customer profile not found"), wantStatus: http.StatusNotFound},
		{name: "conflict", err: apperrors.Conflict("Customer profile has already been reviewed"), wantStatus: http.StatusConflict},
		{name: "internal", err: errors.New("DynamoDB secret"), wantStatus: http.StatusInternalServerError},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &stubProfileUpdater{updateErr: test.err}
			recorder := performUpdateStatusRequest(NewHandler(service), "customer-1", `{"status":"APPROVED"}`)
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if strings.Contains(recorder.Body.String(), "DynamoDB") || strings.Contains(recorder.Body.String(), "secret") {
				t.Fatalf("response leaked internal details: %s", recorder.Body.String())
			}
		})
	}
}

func performUpdateStatusRequest(handler *Handler, customerID, body string) *httptest.ResponseRecorder {
	recorder, context := newUpdateStatusRequest(handler, customerID, body)
	context.Request = context.Request.WithContext(
		logger.WithUserID(context.Request.Context(), "officer-1"),
	)
	handler.UpdateCustomerProfileStatus(context)
	return recorder
}

func performUpdateStatusRequestWithoutIdentity(
	handler *Handler, customerID, body string,
) *httptest.ResponseRecorder {
	recorder, context := newUpdateStatusRequest(handler, customerID, body)
	handler.UpdateCustomerProfileStatus(context)
	return recorder
}

func newUpdateStatusRequest(
	_ *Handler, customerID, body string,
) (*httptest.ResponseRecorder, *gin.Context) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/customers/"+customerID+"/update-status", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	context, _ := gin.CreateTestContext(recorder)
	context.Request = request
	context.Params = gin.Params{{Key: "id", Value: customerID}}
	return recorder, context
}
