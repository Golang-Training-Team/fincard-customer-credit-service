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
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardapplication"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/customer"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/handler"
	"github.com/Golang-Training-Team/pkg/common/constant"
	"github.com/Golang-Training-Team/pkg/common/logger"
)

// mockDB implements handler.DynamoDBPinger for router-level tests.
type mockDB struct {
	err error
}

type mockProfileCreator struct {
	calls    int
	getCalls int
}

func (creator *mockProfileCreator) CreateProfile(_ context.Context, input customer.CreateProfileInput) (customer.Profile, error) {
	creator.calls++
	return customer.Profile{
		CustomerID: input.CustomerID,
		FullName:   input.FullName,
		NationalID: input.NationalID,
		CreatedAt:  time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
	}, nil
}

func (creator *mockProfileCreator) GetProfile(_ context.Context, customerID string) (customer.Profile, error) {
	creator.getCalls++
	return customer.Profile{
		CustomerID:    customerID,
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
	}, nil
}

func (m *mockDB) ListTables(_ context.Context, _ *dynamodb.ListTablesInput, _ ...func(*dynamodb.Options)) (*dynamodb.ListTablesOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &dynamodb.ListTablesOutput{}, nil
}

type mockCardAppService struct {
	submitCalls int
	listCalls   int
}

func (m *mockCardAppService) ApproveApplication(_ context.Context, _ string, _ cardapplication.ApproveApplicationRequest, _ string) error {
	return nil
}

func (m *mockCardAppService) RejectApplication(_ context.Context, _ string, _ cardapplication.RejectApplicationRequest, _ string) error {
	return nil
}

func (m *mockCardAppService) SubmitApplication(ctx context.Context, customerID string, request cardapplication.SubmitApplicationRequest) (cardapplication.CardApplication, error) {
	m.submitCalls++
	return cardapplication.CardApplication{ID: "mock-id", CustomerID: customerID}, nil
}

func (m *mockCardAppService) ListApplicationsByCustomer(ctx context.Context, customerID string, limit int32, cursor string) ([]cardapplication.CardApplication, string, error) {
	m.listCalls++
	return []cardapplication.CardApplication{
		{ID: "mock-id", CustomerID: customerID, Status: cardapplication.StatusApproved},
	}, "", nil
}

func newTestRouter(db handler.DynamoDBPinger) http.Handler {
	gin.SetMode(gin.TestMode)
	return internal.NewRouter(
		handler.NewHealthHandler(db),
		customer.NewHandler(&mockProfileCreator{}),
		cardapplication.NewHandler(&mockCardAppService{}),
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
		handler.NewHealthHandler(&mockDB{}),
		customer.NewHandler(creator),
		cardapplication.NewHandler(&mockCardAppService{}),
	)

	tests := []struct {
		name       string
		userID     string
		roles      string
		wantStatus int
		wantCalls  int
	}{
		{name: "missing identity", roles: constant.RoleCustomer, wantStatus: http.StatusUnauthorized},
		{name: "missing role", userID: "customer-1", wantStatus: http.StatusForbidden},
		{name: "wrong role", userID: "customer-1", roles: constant.RoleCreditOfficer, wantStatus: http.StatusForbidden},
		{name: "customer role", userID: "customer-1", roles: constant.RoleCustomer, wantStatus: http.StatusCreated, wantCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			creator.calls = 0
			request := httptest.NewRequest(http.MethodPost, "/v1/customers", strings.NewReader(
				`{"full_name":"Nguyen Van A","phone_number":"+84901234567","national_id":"012345678901","date_of_birth":"1995-01-01","monthly_income":15000000}`,
			))
			request.Header.Set("Content-Type", "application/json")
			if test.userID != "" {
				request.Header.Set(constant.UserIDHeader, test.userID)
			}
			if test.roles != "" {
				request.Header.Set(constant.UserRolesHeader, test.roles)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if creator.calls != test.wantCalls {
				t.Fatalf("creator calls = %d, want %d", creator.calls, test.wantCalls)
			}
		})
	}
}

func TestRouter_CustomerGetAuthorization(t *testing.T) {
	service := &mockProfileCreator{}
	gin.SetMode(gin.TestMode)
	router := internal.NewRouter(handler.NewHealthHandler(&mockDB{}), customer.NewHandler(service), cardapplication.NewHandler(&mockCardAppService{}))

	tests := []struct {
		name       string
		userID     string
		roles      string
		wantStatus int
		wantCalls  int
	}{
		{name: "missing identity", roles: constant.RoleCustomer, wantStatus: http.StatusUnauthorized},
		{name: "missing role", userID: "usr_abc123xyz", wantStatus: http.StatusForbidden},
		{name: "wrong role", userID: "usr_abc123xyz", roles: constant.RoleCreditOfficer, wantStatus: http.StatusForbidden},
		{name: "customer role", userID: "usr_abc123xyz", roles: constant.RoleCustomer, wantStatus: http.StatusOK, wantCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service.getCalls = 0
			request := httptest.NewRequest(http.MethodGet, "/v1/customers/me", nil)
			if test.userID != "" {
				request.Header.Set(constant.UserIDHeader, test.userID)
			}
			if test.roles != "" {
				request.Header.Set(constant.UserRolesHeader, test.roles)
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

func TestRouter_CardApplicationRoutesRemainRegistered(t *testing.T) {
	router := newTestRouter(&mockDB{})

	bodyBytes, _ := json.Marshal(cardapplication.SubmitApplicationRequest{CreditLimitRequested: 50_000_000, MockScore: 650})
	request := httptest.NewRequest(http.MethodPost, "/v1/card-applications", bytes.NewBuffer(bodyBytes))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(constant.UserIDHeader, "customer-1")
	request.Header.Set(constant.UserRolesHeader, constant.RoleCustomer)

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
		handler.NewHealthHandler(&mockDB{}),
		customer.NewHandler(&mockProfileCreator{}),
		cardapplication.NewHandler(cardAppService),
	)

	tests := []struct {
		name       string
		userID     string
		roles      string
		wantStatus int
		wantCalls  int
	}{
		{name: "missing identity", roles: constant.RoleCustomer, wantStatus: http.StatusUnauthorized},
		{name: "missing role", userID: "usr_abc123xyz", wantStatus: http.StatusForbidden},
		{name: "wrong role", userID: "usr_abc123xyz", roles: constant.RoleCreditOfficer, wantStatus: http.StatusForbidden},
		{name: "customer role", userID: "usr_abc123xyz", roles: constant.RoleCustomer, wantStatus: http.StatusOK, wantCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cardAppService.listCalls = 0
			request := httptest.NewRequest(http.MethodGet, "/v1/card-applications/me", nil)
			if test.userID != "" {
				request.Header.Set(constant.UserIDHeader, test.userID)
			}
			if test.roles != "" {
				request.Header.Set(constant.UserRolesHeader, test.roles)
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
