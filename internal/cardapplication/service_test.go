package cardapplication

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardrule"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/customer"
)

type mockServiceRepository struct {
	createErr error
	app       *CardApplication
}

func (m *mockServiceRepository) CreateCardApplication(ctx context.Context, app *CardApplication) error {
	m.app = app
	return m.createErr
}

// Dummy implementations for Repository interface
func (m *mockServiceRepository) GetCardApplicationByID(_ context.Context, _ string, _ string) (*CardApplication, error) {
	return nil, nil
}
func (m *mockServiceRepository) ListCardApplicationsByCustomer(_ context.Context, _ string) ([]CardApplication, error) {
	return nil, nil
}
func (m *mockServiceRepository) ListCardApplicationsByStatus(_ context.Context, _ Status) ([]CardApplication, error) {
	return nil, nil
}
func (m *mockServiceRepository) ApproveCardApplication(_ context.Context, _ string, _ string, _ int64, _ string, _ string) error {
	return nil
}
func (m *mockServiceRepository) RejectCardApplication(_ context.Context, _ string, _ string, _ string, _ string) error {
	return nil
}

type mockRuleService struct {
	rule cardrule.CardRule
	err  error
}

func (m *mockRuleService) GetCardRule(_ context.Context) (cardrule.CardRule, error) {
	return m.rule, m.err
}

type mockProfileService struct {
	profile customer.Profile
	err     error
}

func (m *mockProfileService) CreateProfile(ctx context.Context, input customer.CreateProfileInput) (customer.Profile, error) {
	return customer.Profile{}, nil
}

func (m *mockProfileService) GetProfile(_ context.Context, _ string) (customer.Profile, error) {
	return m.profile, m.err
}

func TestService_CreateCardApplication(t *testing.T) {
	mockTime := time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC)

	defaultRule := cardrule.CardRule{
		AutoApproveScore:  500, // mockScore is 660, so this allows auto approve
		ManualReviewScore: 400,
		MinAge:            21,        // mockAge is 21
		MinIncome:         4_000_000, // mockIncome is 4_000_000
	}

	defaultProfile := customer.Profile{
		DateOfBirth:   "2005-08-28", // age 21 at 2026-08-28
		MonthlyIncome: 4_000_000,
	}

	t.Run("auto approved", func(t *testing.T) {
		repo := &mockServiceRepository{}
		ruleService := &mockRuleService{rule: defaultRule}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		input := CardApplicationRequest{
			CreditLimitRequested: 50_000_000,
		}

		app, err := service.CreateCardApplication(context.Background(), "cust-1", input)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if app.Status != StatusApproved {
			t.Errorf("Expected APPROVED, got %v", app.Status)
		}
		if app.ApprovedCreditLimit != 12_000_000 {
			t.Errorf("Expected 12m limit (min 12m or 50m), got %v", app.ApprovedCreditLimit)
		}
		if app.DecisionType != DecisionTypeAuto {
			t.Errorf("Expected DecisionType AUTO, got %v", app.DecisionType)
		}

		if repo.app == nil {
			t.Fatal("Expected application to be persisted")
		}
		if repo.app.CustomerID != "cust-1" {
			t.Errorf("Expected customer ID cust-1 in repo, got %v", repo.app.CustomerID)
		}
	})

	t.Run("under review due to low score", func(t *testing.T) {
		repo := &mockServiceRepository{}
		reviewRule := cardrule.CardRule{
			AutoApproveScore:  700, // mockScore is 660, so it misses auto approve
			ManualReviewScore: 600, // mockScore is 660, so it hits manual review
			MinAge:            21,
			MinIncome:         4_000_000,
		}
		ruleService := &mockRuleService{rule: reviewRule}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		app, err := service.CreateCardApplication(context.Background(), "cust-1", CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if app.Status != StatusUnderReview {
			t.Errorf("Expected UNDER_REVIEW, got %v", app.Status)
		}
	})

	t.Run("rejected due to age", func(t *testing.T) {
		repo := &mockServiceRepository{}
		// mockAge in service is 21, so MinAge=22 will cause rejection
		strictRule := cardrule.CardRule{
			AutoApproveScore:  500,
			ManualReviewScore: 400,
			MinAge:            22,
			MinIncome:         4_000_000,
		}
		ruleService := &mockRuleService{rule: strictRule}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		app, err := service.CreateCardApplication(context.Background(), "cust-2", CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if app.Status != StatusRejected {
			t.Errorf("Expected REJECTED, got %v", app.Status)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		expectedErr := errors.New("db error")
		repo := &mockServiceRepository{createErr: expectedErr}
		ruleService := &mockRuleService{rule: defaultRule}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		_, err := service.CreateCardApplication(context.Background(), "cust-1", CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if !errors.Is(err, expectedErr) {
			t.Errorf("Expected error %v, got %v", expectedErr, err)
		}
	})
}
