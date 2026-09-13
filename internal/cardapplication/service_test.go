package cardapplication

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
)

type mockRepository struct {
	createdApplication    *CardApplication
	createErr             error
	getApplication        *CardApplication
	getErr                error
	listByCustomerApps    []CardApplication
	listByCustomerErr     error
	listByStatusApps      []CardApplication
	listByStatusErr       error
	approveErr            error
	rejectErr             error
	approveCalls          int
	rejectCalls           int
	lastApproveCustomerID string
	lastApproveAppID      string
	lastApproveLimit      int64
	lastApproveBy         string
	lastApproveReason     string
	lastRejectCustomerID  string
	lastRejectAppID       string
	lastRejectBy          string
	lastRejectReason      string
}

func (m *mockRepository) CreateCardApplication(_ context.Context, application *CardApplication) error {
	m.createdApplication = application
	return m.createErr
}

func (m *mockRepository) GetCardApplicationByID(_ context.Context, applicationID, customerID string) (*CardApplication, error) {
	return m.getApplication, m.getErr
}

func (m *mockRepository) ListCardApplicationsByCustomer(_ context.Context, customerID string) ([]CardApplication, error) {
	return m.listByCustomerApps, m.listByCustomerErr
}

func (m *mockRepository) ListCardApplicationsByStatus(_ context.Context, status Status) ([]CardApplication, error) {
	return m.listByStatusApps, m.listByStatusErr
}

func (m *mockRepository) ApproveCardApplication(
	_ context.Context,
	customerID string,
	applicationID string,
	approvedCreditLimit int64,
	decisionBy string,
	decisionReason string,
) error {
	m.approveCalls++
	m.lastApproveCustomerID = customerID
	m.lastApproveAppID = applicationID
	m.lastApproveLimit = approvedCreditLimit
	m.lastApproveBy = decisionBy
	m.lastApproveReason = decisionReason
	return m.approveErr
}

func (m *mockRepository) RejectCardApplication(
	_ context.Context,
	customerID string,
	applicationID string,
	decisionBy string,
	decisionReason string,
) error {
	m.rejectCalls++
	m.lastRejectCustomerID = customerID
	m.lastRejectAppID = applicationID
	m.lastRejectBy = decisionBy
	m.lastRejectReason = decisionReason
	return m.rejectErr
}

func TestService_CreateApplication_Success(t *testing.T) {
	mockRepo := &mockRepository{}
	svc := NewService(mockRepo).(*service)

	fixedTime := time.Date(2026, time.September, 13, 10, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixedTime }
	svc.newID = func() string { return "test-app-id-123" }

	input := CreateApplicationInput{
		CustomerID:           "cust-456",
		RequestedCreditLimit: 50000000,
		MonthlyIncome:        25000000,
		Score:                720,
	}

	app, err := svc.CreateApplication(context.Background(), input)
	if err != nil {
		t.Fatalf("CreateApplication() unexpected error: %v", err)
	}

	want := &CardApplication{
		ID:                   "test-app-id-123",
		CustomerID:           "cust-456",
		Status:               StatusUnderReview,
		RequestedCreditLimit: 50000000,
		MonthlyIncome:        25000000,
		Score:                720,
		CreatedAt:            fixedTime,
		UpdatedAt:            fixedTime,
	}

	if !reflect.DeepEqual(app, want) {
		t.Errorf("CreateApplication() got = %#v, want %#v", app, want)
	}

	if !reflect.DeepEqual(mockRepo.createdApplication, want) {
		t.Errorf("repository received %#v, want %#v", mockRepo.createdApplication, want)
	}
}

func TestService_CreateApplication_ValidationErrors(t *testing.T) {
	svc := NewService(&mockRepository{})

	tests := []struct {
		name  string
		input CreateApplicationInput
		field string
	}{
		{
			name: "missing customer ID",
			input: CreateApplicationInput{
				CustomerID:           "",
				RequestedCreditLimit: 1000,
				MonthlyIncome:        1000,
			},
			field: "customer_id",
		},
		{
			name: "invalid requested credit limit",
			input: CreateApplicationInput{
				CustomerID:           "cust-1",
				RequestedCreditLimit: 0,
				MonthlyIncome:        1000,
			},
			field: "requested_credit_limit",
		},
		{
			name: "invalid monthly income",
			input: CreateApplicationInput{
				CustomerID:           "cust-1",
				RequestedCreditLimit: 1000,
				MonthlyIncome:        -500,
			},
			field: "monthly_income",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.CreateApplication(context.Background(), tc.input)
			if err == nil {
				t.Fatalf("expected validation error, got nil")
			}
			var appErr *apperrors.ErrorResponse
			if !errors.As(err, &appErr) || appErr.Code != string(apperrors.ErrValidation) {
				t.Fatalf("expected validation error, got %v", err)
			}
			details, ok := appErr.Details.(map[string]string)
			if !ok || details[tc.field] == "" {
				t.Errorf("expected field error for %q, got details: %#v", tc.field, appErr.Details)
			}
		})
	}
}

func TestService_CreateApplication_RepoError(t *testing.T) {
	wantErr := errors.New("db error")
	mockRepo := &mockRepository{createErr: wantErr}
	svc := NewService(mockRepo)

	_, err := svc.CreateApplication(context.Background(), CreateApplicationInput{
		CustomerID:           "cust-1",
		RequestedCreditLimit: 1000,
		MonthlyIncome:        1000,
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("CreateApplication() error = %v, want %v", err, wantErr)
	}
}

func TestService_GetApplicationByID(t *testing.T) {
	mockRepo := &mockRepository{
		getApplication: &CardApplication{
			ID:         "app-1",
			CustomerID: "cust-1",
		},
	}
	svc := NewService(mockRepo)

	t.Run("success", func(t *testing.T) {
		app, err := svc.GetApplicationByID(context.Background(), "app-1", "cust-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if app.ID != "app-1" {
			t.Errorf("got ID %q, want %q", app.ID, "app-1")
		}
	})

	t.Run("validation error - missing application ID", func(t *testing.T) {
		_, err := svc.GetApplicationByID(context.Background(), "", "cust-1")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("validation error - missing customer ID", func(t *testing.T) {
		_, err := svc.GetApplicationByID(context.Background(), "app-1", "")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestService_ListApplicationsByCustomer(t *testing.T) {
	mockRepo := &mockRepository{
		listByCustomerApps: []CardApplication{{ID: "app-1"}, {ID: "app-2"}},
	}
	svc := NewService(mockRepo)

	t.Run("success", func(t *testing.T) {
		apps, err := svc.ListApplicationsByCustomer(context.Background(), "cust-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(apps) != 2 {
			t.Fatalf("got %d apps, want 2", len(apps))
		}
	})

	t.Run("validation error", func(t *testing.T) {
		_, err := svc.ListApplicationsByCustomer(context.Background(), "")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestService_ListApplicationsByStatus(t *testing.T) {
	mockRepo := &mockRepository{
		listByStatusApps: []CardApplication{{ID: "app-1", Status: StatusUnderReview}},
	}
	svc := NewService(mockRepo)

	t.Run("success", func(t *testing.T) {
		apps, err := svc.ListApplicationsByStatus(context.Background(), StatusUnderReview)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(apps) != 1 {
			t.Fatalf("got %d apps, want 1", len(apps))
		}
	})

	t.Run("validation error - invalid status", func(t *testing.T) {
		_, err := svc.ListApplicationsByStatus(context.Background(), Status("UNKNOWN"))
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestService_ApproveApplication(t *testing.T) {
	mockRepo := &mockRepository{}
	svc := NewService(mockRepo)

	t.Run("success", func(t *testing.T) {
		err := svc.ApproveApplication(context.Background(), ApproveApplicationInput{
			CustomerID:          "cust-1",
			ApplicationID:       "app-1",
			ApprovedCreditLimit: 10000000,
			DecisionBy:          "officer-1",
			DecisionReason:      "good credit profile",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if mockRepo.approveCalls != 1 {
			t.Fatalf("approveCalls = %d, want 1", mockRepo.approveCalls)
		}
		if mockRepo.lastApproveLimit != 10000000 {
			t.Errorf("limit = %d, want 10000000", mockRepo.lastApproveLimit)
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		err := svc.ApproveApplication(context.Background(), ApproveApplicationInput{})
		if err == nil {
			t.Fatal("expected validation error, got nil")
		}
	})
}

func TestService_RejectApplication(t *testing.T) {
	mockRepo := &mockRepository{}
	svc := NewService(mockRepo)

	t.Run("success", func(t *testing.T) {
		err := svc.RejectApplication(context.Background(), RejectApplicationInput{
			CustomerID:     "cust-1",
			ApplicationID:  "app-1",
			DecisionBy:     "officer-1",
			DecisionReason: "low income",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if mockRepo.rejectCalls != 1 {
			t.Fatalf("rejectCalls = %d, want 1", mockRepo.rejectCalls)
		}
		if mockRepo.lastRejectReason != "low income" {
			t.Errorf("reason = %q, want 'low income'", mockRepo.lastRejectReason)
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		err := svc.RejectApplication(context.Background(), RejectApplicationInput{})
		if err == nil {
			t.Fatal("expected validation error, got nil")
		}
	})
}
