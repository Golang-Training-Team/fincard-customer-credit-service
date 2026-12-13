package getcustomerprofile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/gin-gonic/gin"
)

type stubProfileCreator struct {
	profile       model.Profile
	getErr        error
	getCalls      int
	getCustomerID string
}

func (creator *stubProfileCreator) GetProfile(_ context.Context, customerID string) (model.Profile, error) {
	creator.getCalls++
	creator.getCustomerID = customerID
	return creator.profile, creator.getErr
}

func TestHandlerGetCustomerProfileSuccess(t *testing.T) {
	service := &stubProfileCreator{profile: model.Profile{
		CustomerID:    "usr_abc123xyz",
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		Status:        model.ProfileStatusPending,
		CreatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, time.August, 18, 8, 0, 0, 0, time.UTC),
	}}
	recorder := performGetRequest(NewHandler(service), "usr_abc123xyz")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	if service.getCalls != 1 || service.getCustomerID != "usr_abc123xyz" {
		t.Fatalf("service received customer ID %q in %d calls, want usr_abc123xyz in one call",
			service.getCustomerID, service.getCalls)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	want := map[string]any{
		"customer_id":    "usr_abc123xyz",
		"full_name":      "Nguyen Van A",
		"phone_number":   "+84901234567",
		"national_id":    "012345678901",
		"date_of_birth":  "1995-01-01",
		"monthly_income": float64(15_000_000),
		"status":         "PENDING",
	}
	if !reflect.DeepEqual(response, want) {
		t.Fatalf("response = %#v, want %#v", response, want)
	}
}

func TestHandlerGetCustomerProfileFailures(t *testing.T) {
	t.Run("missing context identity", func(t *testing.T) {
		service := &stubProfileCreator{}
		recorder := performGetRequest(NewHandler(service), "")

		assertHTTPAPIError(t, recorder, http.StatusUnauthorized, string(apperrors.ErrUnauthorized))
		if service.getCalls != 0 {
			t.Fatalf("service calls = %d, want 0", service.getCalls)
		}
	})

	t.Run("not found", func(t *testing.T) {
		service := &stubProfileCreator{getErr: apperrors.NotFound("Customer profile not found")}
		recorder := performGetRequest(NewHandler(service), "missing-customer")

		assertHTTPAPIError(t, recorder, http.StatusNotFound, string(apperrors.ErrNotFound))
		if !strings.Contains(recorder.Body.String(), "Customer profile not found") {
			t.Fatalf("not-found response = %s", recorder.Body.String())
		}
	})

	t.Run("persistence failure", func(t *testing.T) {
		service := &stubProfileCreator{getErr: errors.New("dynamodb endpoint secret")}
		recorder := performGetRequest(NewHandler(service), "customer-1")

		assertHTTPAPIError(t, recorder, http.StatusInternalServerError, string(apperrors.ErrInternal))
		if strings.Contains(recorder.Body.String(), "dynamodb") || strings.Contains(recorder.Body.String(), "secret") {
			t.Fatalf("response leaked persistence detail: %s", recorder.Body.String())
		}
	})
}

func performGetRequest(handler *Handler, customerID string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/v1/customers/me", nil)
	if customerID != "" {
		request = request.WithContext(logger.WithUserID(request.Context(), customerID))
	}
	context, _ := gin.CreateTestContext(recorder)
	context.Request = request
	handler.GetCustomerProfile(context)
	return recorder
}

func assertHTTPAPIError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, status, recorder.Body.String())
	}
	var response struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal error response: %v", err)
	}
	if response.Code != code {
		t.Fatalf("code = %q, want %q; body=%s", response.Code, code, recorder.Body.String())
	}
}
