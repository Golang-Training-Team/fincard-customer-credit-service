package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/gin-gonic/gin"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/approvecard"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/createcard"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/createcustomerprofile"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/docs"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/getcustomerprofile"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/getsubmittedcard"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/health"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/rejectcard"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/updatecustomerprofile"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/Golang-Training-Team/pkg/common/middleware"
)

type mockCardAppService struct {
	listCalls int
}

func (m *mockCardAppService) CreateCardApplication(_ context.Context, _ string, _ model.CardApplicationRequest) (model.CardApplication, error) {
	return model.CardApplication{ID: "mock-id"}, nil
}

func (m *mockCardAppService) ListApplicationsByCustomer(_ context.Context, _ string, _ int32, _ string) ([]model.CardApplication, string, error) {
	m.listCalls++
	return []model.CardApplication{{ID: "mock-id"}}, "", nil
}

func (m *mockCardAppService) ApproveApplication(_ context.Context, _ string, _ model.ApproveApplicationRequest, _ string) (model.CardApplication, error) {
	return model.CardApplication{ID: "mock-id"}, nil
}

func (m *mockCardAppService) RejectApplication(_ context.Context, _ string, _ model.RejectApplicationRequest, _ string) (model.CardApplication, error) {
	return model.CardApplication{ID: "mock-id"}, nil
}

// mockDB implements health.DynamoDBPinger for router-level tests.
type mockDB struct {
	err error
}

type mockProfileCreator struct {
	calls       int
	getCalls    int
	updateCalls int
	input       model.CreateProfileInput
}

func (creator *mockProfileCreator) CreateProfile(_ context.Context, input model.CreateProfileInput) (model.Profile, error) {
	creator.calls++
	creator.input = input
	return model.Profile{
		CustomerID: input.CustomerID,
		FullName:   input.FullName,
		NationalID: input.NationalID,
		Status:     model.ProfileStatusPending,
		CreatedAt:  time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
	}, nil
}

func (creator *mockProfileCreator) GetProfile(_ context.Context, customerID string) (model.Profile, error) {
	creator.getCalls++
	return model.Profile{
		CustomerID:    customerID,
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		Status:        model.ProfileStatusPending,
	}, nil
}

func (creator *mockProfileCreator) UpdateProfileStatus(
	_ context.Context, customerID string, status model.ProfileStatus, _ string,
) (model.Profile, error) {
	creator.updateCalls++
	return model.Profile{
		CustomerID: customerID, FullName: "Nguyen Van A", PhoneNumber: "+84901234567",
		NationalID: "012345678901", DateOfBirth: "1995-01-01", MonthlyIncome: 15_000_000,
		Status: status,
	}, nil
}

func (m *mockDB) ListTables(_ context.Context, _ *dynamodb.ListTablesInput, _ ...func(*dynamodb.Options)) (*dynamodb.ListTablesOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &dynamodb.ListTablesOutput{}, nil
}

func newTestRouter(db health.DynamoDBPinger) http.Handler {
	gin.SetMode(gin.TestMode)
	return internal.NewRouter(
		health.NewHandler(db),
		createcustomerprofile.NewHandler(&mockProfileCreator{}),
		getcustomerprofile.NewHandler(&mockProfileCreator{}),
		updatecustomerprofile.NewHandler(&mockProfileCreator{}),
		createcard.NewHandler(&mockCardAppService{}),
		getsubmittedcard.NewHandler(&mockCardAppService{}),
		approvecard.NewHandler(&mockCardAppService{}),
		rejectcard.NewHandler(&mockCardAppService{}),
		docs.NewHandler([]byte("openapi: 3.0.0")),
	)
}

func TestRouter_HealthRegistered(t *testing.T) {
	r := newTestRouter(&mockDB{})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body["status"] != "UP" {
		t.Fatalf("expected status UP, got %s", body["status"])
	}
}

func TestRouter_ReadyRegistered(t *testing.T) {
	r := newTestRouter(&mockDB{})

	req := httptest.NewRequest(http.MethodGet, "/ready", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body["status"] != "READY" || body["database"] != "UP" {
		t.Fatalf("expected READY/UP, got %s/%s", body["status"], body["database"])
	}
}

func TestRouter_MiddlewareExecutesOnProbes(t *testing.T) {
	r := newTestRouter(&mockDB{})

	t.Run("correlation middleware sets header on /health", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		corrID := rec.Header().Get(logger.CorrelationIDHeader)
		if corrID == "" {
			t.Fatalf("expected %s response header to be set by middleware", logger.CorrelationIDHeader)
		}
	})

	t.Run("correlation middleware echoes provided ID on /ready", func(t *testing.T) {
		const want = "test-corr-id-42"

		req := httptest.NewRequest(http.MethodGet, "/ready", nil)
		req.Header.Set(logger.CorrelationIDHeader, want)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		got := rec.Header().Get(logger.CorrelationIDHeader)
		if got != want {
			t.Fatalf("expected echoed correlation ID %q, got %q", want, got)
		}
	})

	t.Run("request source middleware defaults to unknown", func(t *testing.T) {
		// We can't directly observe RequestSource from the response,
		// but we can verify the middleware doesn't panic and the
		// request completes successfully through the full chain.
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 through full middleware chain, got %d", rec.Code)
		}
	})
}

func TestRouter_CustomerCreateAuthorization(t *testing.T) {
	creator := &mockProfileCreator{}
	gin.SetMode(gin.TestMode)
	router := internal.NewRouter(
		health.NewHandler(&mockDB{}),
		createcustomerprofile.NewHandler(creator),
		getcustomerprofile.NewHandler(creator),
		updatecustomerprofile.NewHandler(creator),
		createcard.NewHandler(&mockCardAppService{}),
		getsubmittedcard.NewHandler(&mockCardAppService{}),
		approvecard.NewHandler(&mockCardAppService{}),
		rejectcard.NewHandler(&mockCardAppService{}),
		docs.NewHandler(nil),
	)

	tests := []struct {
		name       string
		userID     string
		email      string
		roles      string
		wantStatus int
		wantCalls  int
	}{
		{name: "missing identity", email: "user@example.com", roles: middleware.RoleCustomer, wantStatus: http.StatusUnauthorized},
		{name: "missing email", userID: "customer-1", roles: middleware.RoleCustomer, wantStatus: http.StatusUnauthorized},
		{name: "missing role", userID: "customer-1", email: "user@example.com", wantStatus: http.StatusForbidden},
		{name: "wrong role", userID: "customer-1", email: "user@example.com", roles: middleware.RoleCreditOfficer, wantStatus: http.StatusForbidden},
		{name: "customer role", userID: "customer-1", email: "user@example.com", roles: middleware.RoleCustomer, wantStatus: http.StatusCreated, wantCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			creator.calls = 0
			request := httptest.NewRequest(http.MethodPost, "/v1/customers", strings.NewReader(
				`{"full_name":"Nguyen Van A","phone_number":"+84901234567","national_id":"012345678901","date_of_birth":"1995-01-01","monthly_income":15000000}`,
			))
			request.Header.Set("Content-Type", "application/json")
			if test.userID != "" {
				request.Header.Set(middleware.UserIDHeader, test.userID)
			}
			if test.roles != "" {
				request.Header.Set(middleware.UserRolesHeader, test.roles)
			}
			if test.email != "" {
				request.Header.Set(middleware.UserEmailHeader, test.email)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if creator.calls != test.wantCalls {
				t.Fatalf("creator calls = %d, want %d", creator.calls, test.wantCalls)
			}
			if test.wantCalls == 1 && (creator.input.Email != test.email || creator.input.CorrelationID == "") {
				t.Fatalf("creator identity input = %#v, want email and generated correlation ID", creator.input)
			}
		})
	}
}

func TestRouter_CustomerGetAuthorization(t *testing.T) {
	service := &mockProfileCreator{}
	gin.SetMode(gin.TestMode)
	router := internal.NewRouter(
		health.NewHandler(&mockDB{}),
		createcustomerprofile.NewHandler(service),
		getcustomerprofile.NewHandler(service),
		updatecustomerprofile.NewHandler(service),
		createcard.NewHandler(&mockCardAppService{}),
		getsubmittedcard.NewHandler(&mockCardAppService{}),
		approvecard.NewHandler(&mockCardAppService{}),
		rejectcard.NewHandler(&mockCardAppService{}),
		docs.NewHandler(nil),
	)

	tests := []struct {
		name       string
		userID     string
		roles      string
		wantStatus int
		wantCalls  int
	}{
		{name: "missing identity", roles: middleware.RoleCustomer, wantStatus: http.StatusUnauthorized},
		{name: "missing role", userID: "usr_abc123xyz", wantStatus: http.StatusForbidden},
		{name: "wrong role", userID: "usr_abc123xyz", roles: middleware.RoleCreditOfficer, wantStatus: http.StatusForbidden},
		{name: "customer role", userID: "usr_abc123xyz", roles: middleware.RoleCustomer, wantStatus: http.StatusOK, wantCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service.getCalls = 0
			request := httptest.NewRequest(http.MethodGet, "/v1/customers/me", nil)
			if test.userID != "" {
				request.Header.Set(middleware.UserIDHeader, test.userID)
			}
			if test.roles != "" {
				request.Header.Set(middleware.UserRolesHeader, test.roles)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if service.getCalls != test.wantCalls {
				t.Fatalf("getter calls = %d, want %d", service.getCalls, test.wantCalls)
			}
		})
	}
}

func TestRouter_CustomerStatusUpdateAuthorization(t *testing.T) {
	service := &mockProfileCreator{}
	gin.SetMode(gin.TestMode)
	router := internal.NewRouter(
		health.NewHandler(&mockDB{}),
		createcustomerprofile.NewHandler(service),
		getcustomerprofile.NewHandler(service),
		updatecustomerprofile.NewHandler(service),
		createcard.NewHandler(&mockCardAppService{}),
		getsubmittedcard.NewHandler(&mockCardAppService{}),
		approvecard.NewHandler(&mockCardAppService{}),
		rejectcard.NewHandler(&mockCardAppService{}),
		docs.NewHandler(nil),
	)

	tests := []struct {
		name       string
		userID     string
		roles      string
		wantStatus int
		wantCalls  int
	}{
		{name: "missing identity", roles: middleware.RoleCreditOfficer, wantStatus: http.StatusUnauthorized},
		{name: "missing role", userID: "officer-1", wantStatus: http.StatusForbidden},
		{name: "customer role", userID: "customer-1", roles: middleware.RoleCustomer, wantStatus: http.StatusForbidden},
		{name: "admin role", userID: "admin-1", roles: middleware.RoleAdmin, wantStatus: http.StatusForbidden},
		{name: "credit officer role", userID: "officer-1", roles: middleware.RoleCreditOfficer, wantStatus: http.StatusOK, wantCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service.updateCalls = 0
			request := httptest.NewRequest(http.MethodPost, "/v1/customers/customer-1/update-status", strings.NewReader(`{"status":"APPROVED"}`))
			request.Header.Set("Content-Type", "application/json")
			if test.userID != "" {
				request.Header.Set(middleware.UserIDHeader, test.userID)
			}
			if test.roles != "" {
				request.Header.Set(middleware.UserRolesHeader, test.roles)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if service.updateCalls != test.wantCalls {
				t.Fatalf("update calls = %d, want %d", service.updateCalls, test.wantCalls)
			}
		})
	}
}

func TestRouter_CardApplicationRoutesRemainRegistered(t *testing.T) {
	router := newTestRouter(&mockDB{})

	bodyBytes, _ := json.Marshal(model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
	request := httptest.NewRequest(http.MethodPost, "/v1/card-applications", bytes.NewBuffer(bodyBytes))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(middleware.UserIDHeader, "customer-1")
	request.Header.Set(middleware.UserRolesHeader, middleware.RoleCustomer)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, http.StatusCreated, recorder.Body.String())
	}
}

func TestRouter_CardApplicationListAuthorization(t *testing.T) {
	cardAppService := &mockCardAppService{}
	gin.SetMode(gin.TestMode)
	router := internal.NewRouter(
		health.NewHandler(&mockDB{}),
		createcustomerprofile.NewHandler(&mockProfileCreator{}),
		getcustomerprofile.NewHandler(&mockProfileCreator{}),
		updatecustomerprofile.NewHandler(&mockProfileCreator{}),
		createcard.NewHandler(cardAppService),
		getsubmittedcard.NewHandler(cardAppService),
		approvecard.NewHandler(cardAppService),
		rejectcard.NewHandler(cardAppService),
		docs.NewHandler(nil),
	)

	tests := []struct {
		name       string
		userID     string
		roles      string
		wantStatus int
		wantCalls  int
	}{
		{name: "missing identity", roles: middleware.RoleCustomer, wantStatus: http.StatusUnauthorized},
		{name: "missing role", userID: "usr_abc123xyz", wantStatus: http.StatusForbidden},
		{name: "wrong role", userID: "usr_abc123xyz", roles: middleware.RoleCreditOfficer, wantStatus: http.StatusForbidden},
		{name: "customer role", userID: "usr_abc123xyz", roles: middleware.RoleCustomer, wantStatus: http.StatusOK, wantCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cardAppService.listCalls = 0
			request := httptest.NewRequest(http.MethodGet, "/v1/card-applications/me", nil)
			if test.userID != "" {
				request.Header.Set(middleware.UserIDHeader, test.userID)
			}
			if test.roles != "" {
				request.Header.Set(middleware.UserRolesHeader, test.roles)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if cardAppService.listCalls != test.wantCalls {
				t.Fatalf("list calls = %d, want %d", cardAppService.listCalls, test.wantCalls)
			}
		})
	}
}

func TestRouter_SwaggerUIRegistered(t *testing.T) {
	r := newTestRouter(&mockDB{})

	req := httptest.NewRequest(http.MethodGet, "/swagger", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("expected Content-Type text/html, got %s", rec.Header().Get("Content-Type"))
	}
}

func TestRouter_SwaggerSpecRegistered(t *testing.T) {
	r := newTestRouter(&mockDB{})

	req := httptest.NewRequest(http.MethodGet, "/swagger.yaml", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "application/yaml") {
		t.Fatalf("expected Content-Type application/yaml, got %s", rec.Header().Get("Content-Type"))
	}
}
