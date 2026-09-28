package customer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/Golang-Training-Team/pkg/common/middleware"
	"github.com/gin-gonic/gin"
)

const validCreateCustomerJSON = `{"full_name":"Nguyen Van A","phone_number":"+84901234567","national_id":"012345678901","date_of_birth":"1995-01-01","monthly_income":15000000}`

type stubProfileCreator struct {
	input         CreateProfileInput
	profile       Profile
	err           error
	getErr        error
	calls         int
	getCalls      int
	getCustomerID string
	updateStatus  ProfileStatus
	reviewedBy    string
	updateErr     error
	updateCalls   int
}

func (creator *stubProfileCreator) UpdateProfileStatus(
	_ context.Context, customerID string, status ProfileStatus, reviewedBy string,
) (Profile, error) {
	creator.updateCalls++
	creator.getCustomerID = customerID
	creator.updateStatus = status
	creator.reviewedBy = reviewedBy
	return creator.profile, creator.updateErr
}

func (creator *stubProfileCreator) CreateProfile(_ context.Context, input CreateProfileInput) (Profile, error) {
	creator.calls++
	creator.input = input
	return creator.profile, creator.err
}

func (creator *stubProfileCreator) GetProfile(_ context.Context, customerID string) (Profile, error) {
	creator.getCalls++
	creator.getCustomerID = customerID
	return creator.profile, creator.getErr
}

func TestHandlerCreateSuccess(t *testing.T) {
	creator := &stubProfileCreator{profile: Profile{
		CustomerID: "authenticated-customer", FullName: "Nguyen Van A", NationalID: "012345678901",
		Status:    ProfileStatusPending,
		CreatedAt: time.Date(2026, time.August, 17, 8, 0, 0, 987, time.UTC),
	}}
	recorder := performCreateRequest(NewHandler(creator), validCreateCustomerJSON, "authenticated-customer")

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, http.StatusCreated, recorder.Body.String())
	}
	wantInput := validCreateProfileInput()
	wantInput.CustomerID = "authenticated-customer"
	if creator.calls != 1 || creator.input != wantInput {
		t.Fatalf("creator received %#v in %d calls, want %#v in one call", creator.input, creator.calls, wantInput)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(response) != 5 || response["customer_id"] != "authenticated-customer" || response["full_name"] != "Nguyen Van A" ||
		response["national_id"] != "012345678901" || response["status"] != "PENDING" ||
		response["created_at"] != "2026-08-17T08:00:00Z" {
		t.Fatalf("unexpected response: %#v", response)
	}
}

func TestHandlerCreateValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "missing full name", body: `{"phone_number":"+84901234567","national_id":"012345678901","date_of_birth":"1995-01-01","monthly_income":1}`},
		{name: "short full name", body: strings.Replace(validCreateCustomerJSON, "Nguyen Van A", "A", 1)},
		{name: "long full name", body: strings.Replace(validCreateCustomerJSON, "Nguyen Van A", strings.Repeat("A", 101), 1)},
		{name: "missing phone", body: `{"full_name":"Nguyen Van A","national_id":"012345678901","date_of_birth":"1995-01-01","monthly_income":1}`},
		{name: "invalid phone", body: strings.Replace(validCreateCustomerJSON, "+84901234567", "0901234567", 1)},
		{name: "missing national id", body: `{"full_name":"Nguyen Van A","phone_number":"+84901234567","date_of_birth":"1995-01-01","monthly_income":1}`},
		{name: "short national id", body: strings.Replace(validCreateCustomerJSON, "012345678901", "01234567890", 1)},
		{name: "long national id", body: strings.Replace(validCreateCustomerJSON, "012345678901", "0123456789012", 1)},
		{name: "non-digit national id", body: strings.Replace(validCreateCustomerJSON, "012345678901", "01234567890A", 1)},
		{name: "missing dob", body: `{"full_name":"Nguyen Van A","phone_number":"+84901234567","national_id":"012345678901","monthly_income":1}`},
		{name: "invalid dob format", body: strings.Replace(validCreateCustomerJSON, "1995-01-01", "01-01-1995", 1)},
		{name: "impossible dob", body: strings.Replace(validCreateCustomerJSON, "1995-01-01", "1995-02-30", 1)},
		{name: "missing income", body: `{"full_name":"Nguyen Van A","phone_number":"+84901234567","national_id":"012345678901","date_of_birth":"1995-01-01"}`},
		{name: "zero income", body: strings.Replace(validCreateCustomerJSON, "15000000", "0", 1)},
		{name: "negative income", body: strings.Replace(validCreateCustomerJSON, "15000000", "-1", 1)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			creator := &stubProfileCreator{}
			recorder := performCreateRequest(NewHandler(creator), test.body, "customer-1")
			assertHTTPAPIError(t, recorder, http.StatusBadRequest, string(apperrors.ErrValidation))
			if creator.calls != 0 {
				t.Fatalf("creator calls = %d, want 0", creator.calls)
			}
		})
	}
}

func TestHandlerCreateBadRequests(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty body", body: ""},
		{name: "malformed json", body: `{"full_name":`},
		{name: "trailing json", body: validCreateCustomerJSON + `{}`},
		{name: "wrong type", body: strings.Replace(validCreateCustomerJSON, `"monthly_income":15000000`, `"monthly_income":"15000000"`, 1)},
		{name: "fractional income", body: strings.Replace(validCreateCustomerJSON, "15000000", "1.5", 1)},
		{name: "overflowing income", body: strings.Replace(validCreateCustomerJSON, "15000000", "9223372036854775808", 1)},
		{name: "body customer id", body: strings.TrimSuffix(validCreateCustomerJSON, "}") + `,"customer_id":"attacker"}`},
		{name: "unknown property", body: strings.TrimSuffix(validCreateCustomerJSON, "}") + `,"extra":true}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			creator := &stubProfileCreator{}
			recorder := performCreateRequest(NewHandler(creator), test.body, "customer-1")
			assertHTTPAPIError(t, recorder, http.StatusBadRequest, string(apperrors.ErrBadRequest))
			if creator.calls != 0 {
				t.Fatalf("creator calls = %d, want 0", creator.calls)
			}
		})
	}
}

func TestHandlerCreateValidationUsesJSONFieldNames(t *testing.T) {
	body := `{"phone_number":"+84901234567","national_id":"012345678901","date_of_birth":"1995-01-01","monthly_income":1}`
	recorder := performCreateRequest(NewHandler(&stubProfileCreator{}), body, "customer-1")

	var response struct {
		Details map[string]string `json:"details"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal validation response: %v", err)
	}
	if _, ok := response.Details["full_name"]; !ok {
		t.Fatalf("validation details = %#v, want JSON field full_name", response.Details)
	}
}

func TestHandlerCreateAuthorizationAndFailures(t *testing.T) {
	t.Run("missing context identity", func(t *testing.T) {
		recorder := performCreateRequest(NewHandler(&stubProfileCreator{}), validCreateCustomerJSON, "")
		assertHTTPAPIError(t, recorder, http.StatusUnauthorized, string(apperrors.ErrUnauthorized))
	})

	t.Run("missing authenticated email", func(t *testing.T) {
		creator := &stubProfileCreator{}
		recorder := performCreateRequestWithIdentity(
			NewHandler(creator), validCreateCustomerJSON, "customer-1", "", "correlation-1",
		)
		assertHTTPAPIError(t, recorder, http.StatusUnauthorized, string(apperrors.ErrUnauthorized))
		if creator.calls != 0 {
			t.Fatalf("creator calls = %d, want 0", creator.calls)
		}
	})

	t.Run("duplicate", func(t *testing.T) {
		creator := &stubProfileCreator{err: apperrors.Conflict("Customer profile already exists")}
		recorder := performCreateRequest(NewHandler(creator), validCreateCustomerJSON, "customer-1")
		assertHTTPAPIError(t, recorder, http.StatusConflict, string(apperrors.ErrConflict))
		if !strings.Contains(recorder.Body.String(), "Customer profile already exists") {
			t.Fatalf("duplicate response = %s", recorder.Body.String())
		}
	})

	t.Run("service validation", func(t *testing.T) {
		creator := &stubProfileCreator{err: apperrors.ValidationError(map[string]string{
			"date_of_birth": "customer must be at least 18 years old",
		})}
		recorder := performCreateRequest(NewHandler(creator), validCreateCustomerJSON, "customer-1")
		assertHTTPAPIError(t, recorder, http.StatusBadRequest, string(apperrors.ErrValidation))
	})

	t.Run("persistence failure", func(t *testing.T) {
		creator := &stubProfileCreator{err: errors.New("dynamodb endpoint secret")}
		recorder := performCreateRequest(NewHandler(creator), validCreateCustomerJSON, "customer-1")
		assertHTTPAPIError(t, recorder, http.StatusInternalServerError, string(apperrors.ErrInternal))
		if strings.Contains(recorder.Body.String(), "dynamodb") {
			t.Fatalf("response leaked persistence detail: %s", recorder.Body.String())
		}
	})

	t.Run("publisher failure after persistence", func(t *testing.T) {
		var logOutput bytes.Buffer
		testLogger, err := logger.New(logger.Config{Level: slog.LevelError, Output: &logOutput})
		if err != nil {
			t.Fatalf("create logger: %v", err)
		}
		originalLogger := logger.Default()
		logger.SetDefault(testLogger)
		defer logger.SetDefault(originalLogger)

		creator := &stubProfileCreator{err: errors.New("eventbridge internal failure")}
		recorder := performCreateRequest(NewHandler(creator), validCreateCustomerJSON, "customer-1")
		assertHTTPAPIError(t, recorder, http.StatusInternalServerError, string(apperrors.ErrInternal))
		if strings.Contains(recorder.Body.String(), "eventbridge") || strings.Contains(recorder.Body.String(), "internal failure") {
			t.Fatalf("response leaked publisher detail: %s", recorder.Body.String())
		}
		if count := strings.Count(logOutput.String(), "failed to create customer profile"); count != 1 {
			t.Fatalf("publication failure log count = %d, want 1; logs=%s", count, logOutput.String())
		}
		for _, sensitiveValue := range []string{"Nguyen Van A", "+84901234567", "012345678901", "1995-01-01", "15000000", "user@example.com"} {
			if strings.Contains(logOutput.String(), sensitiveValue) {
				t.Errorf("publication failure log contains sensitive value %q: %s", sensitiveValue, logOutput.String())
			}
		}
	})
}

func TestHandlerGetCustomerProfileSuccess(t *testing.T) {
	service := &stubProfileCreator{profile: Profile{
		CustomerID:    "usr_abc123xyz",
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		Status:        ProfileStatusPending,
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

func performCreateRequest(handler *Handler, body, customerID string) *httptest.ResponseRecorder {
	return performCreateRequestWithIdentity(
		handler, body, customerID, "user@example.com", "772d6ea8-9bf9-4e9c-afd8-0724414b530b",
	)
}

func performCreateRequestWithIdentity(
	handler *Handler, body, customerID, userEmail, correlationID string,
) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/customers", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if customerID != "" {
		ctx := logger.WithUserID(request.Context(), customerID)
		if userEmail != "" {
			ctx = middleware.WithUserEmail(ctx, userEmail)
		}
		if correlationID != "" {
			ctx = logger.WithCorrelationID(ctx, correlationID)
		}
		request = request.WithContext(ctx)
	}
	context, _ := gin.CreateTestContext(recorder)
	context.Request = request
	handler.CreateCustomerProfile(context)
	return recorder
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
