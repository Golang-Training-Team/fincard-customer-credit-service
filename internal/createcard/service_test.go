package createcard

import (
	"context"
	"errors"
	"testing"
	"time"


	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type mockServiceRepository struct {
	createErr  error
	app        *model.CardApplication
	listApps   []model.CardApplication
	listErr    error
	nextKey    map[string]dynamodbtypes.AttributeValue
	listFn     func(ctx context.Context, customerID string, limit int32, cursor map[string]dynamodbtypes.AttributeValue) ([]model.CardApplication, map[string]dynamodbtypes.AttributeValue, error)
	approvedAt time.Time
	rejectedAt time.Time
}

func (m *mockServiceRepository) CreateCardApplication(_ context.Context, application *model.CardApplication, outboxEvent *event.OutboxEvent) error {
	m.app = application
	return m.createErr
}

// Dummy implementations for Repository interface
func (m *mockServiceRepository) GetCardApplicationByID(_ context.Context, _ string, _ string) (*model.CardApplication, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	if m.app == nil {
		return nil, errors.New("not found")
	}
	return m.app, nil
}
func (m *mockServiceRepository) ListCardApplicationsByCustomer(ctx context.Context, customerID string, limit int32, cursor map[string]dynamodbtypes.AttributeValue) ([]model.CardApplication, map[string]dynamodbtypes.AttributeValue, error) {
	if m.listFn != nil {
		return m.listFn(ctx, customerID, limit, cursor)
	}
	return m.listApps, m.nextKey, m.listErr
}
func (m *mockServiceRepository) ListCardApplicationsByStatus(_ context.Context, _ model.CardApplicationStatus, _ int32, _ map[string]dynamodbtypes.AttributeValue) ([]model.CardApplication, map[string]dynamodbtypes.AttributeValue, error) {
	return nil, nil, nil
}
func (m *mockServiceRepository) ApproveCardApplication(_ context.Context, _ string, _ string, _ int64, _ string, _ string, decisionAt time.Time, _ *event.OutboxEvent) error {
	m.approvedAt = decisionAt
	return nil
}
func (m *mockServiceRepository) RejectCardApplication(_ context.Context, _ string, _ string, _ string, _ string, decisionAt time.Time) error {
	m.rejectedAt = decisionAt
	return nil
}

type mockRuleService struct {
	rule model.CardRule
	err  error
}

func (m *mockRuleService) GetCardRule(_ context.Context) (model.CardRule, error) {
	return m.rule, m.err
}

type mockProfileService struct {
	profile model.Profile
	err     error
}

func (m *mockProfileService) CreateProfile(ctx context.Context, input model.CreateProfileInput) (model.Profile, error) {
	return model.Profile{}, nil
}

func (m *mockProfileService) GetProfile(_ context.Context, _ string) (model.Profile, error) {
	return m.profile, m.err
}

func (m *mockProfileService) UpdateProfileStatus(
	_ context.Context, _ string, _ model.ProfileStatus, _ string,
) (model.Profile, error) {
	return model.Profile{}, nil
}


func TestService_CreateCardApplication(t *testing.T) {
	mockTime := time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC)

	defaultRule := model.CardRule{
		AutoApproveScore:  500, // default score is 650, so this allows auto approve
		ManualReviewScore: 400,
		MinAge:            21,        // mockAge is 21
		MinIncome:         4_000_000, // mockIncome is 4_000_000
	}

	defaultProfile := model.Profile{
		DateOfBirth:   "2005-08-28", // age 21 at 2026-08-28
		MonthlyIncome: 4_000_000,
		Status:        model.ProfileStatusApproved,
	}

	t.Run("auto approved", func(t *testing.T) {
		repo := &mockServiceRepository{}
		ruleService := &mockRuleService{rule: defaultRule}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		input := model.CardApplicationRequest{
			CreditLimitRequested: 50_000_000,
		}

		ctx := logger.WithCorrelationID(context.Background(), "corr-auto-123")
		app, err := service.CreateCardApplication(ctx, "cust-1", input)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if app.Status != model.CardApplicationStatusApproved {
			t.Errorf("Expected APPROVED, got %v", app.Status)
		}
		if app.ApprovedCreditLimit != 12_000_000 {
			t.Errorf("Expected 12m limit (min 12m or 50m), got %v", app.ApprovedCreditLimit)
		}
		if app.DecisionType != model.DecisionTypeAuto {
			t.Errorf("Expected DecisionType AUTO, got %v", app.DecisionType)
		}

		if repo.app == nil {
			t.Fatal("Expected application to be persisted")
		}
		if repo.app.CustomerID != "cust-1" {
			t.Errorf("Expected customer ID cust-1 in repo, got %v", repo.app.CustomerID)
		}

	})

	t.Run("auto approved without correlation ID generates uuid", func(t *testing.T) {
		repo := &mockServiceRepository{}
		ruleService := &mockRuleService{rule: defaultRule}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		input := model.CardApplicationRequest{
			CreditLimitRequested: 50_000_000,
		}

		_, err := service.CreateCardApplication(context.Background(), "cust-1", input)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

	})

	t.Run("under review due to low score", func(t *testing.T) {
		repo := &mockServiceRepository{}
		reviewRule := model.CardRule{
			AutoApproveScore:  700, // default score is 650, so it misses auto approve
			ManualReviewScore: 600, // default score is 650, so it hits manual review
			MinAge:            21,
			MinIncome:         4_000_000,
		}
		ruleService := &mockRuleService{rule: reviewRule}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		app, err := service.CreateCardApplication(context.Background(), "cust-1", model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if app.Status != model.CardApplicationStatusUnderReview {
			t.Errorf("Expected UNDER_REVIEW, got %v", app.Status)
		}
	})

	t.Run("dynamic mock score from context overrides default", func(t *testing.T) {
		repo := &mockServiceRepository{}
		reviewRule := model.CardRule{
			AutoApproveScore:  700,
			ManualReviewScore: 600,
			MinAge:            21,
			MinIncome:         4_000_000,
		}
		ruleService := &mockRuleService{rule: reviewRule}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		ctx := WithMockScore(context.Background(), 750)
		app, err := service.CreateCardApplication(ctx, "cust-1", model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if app.Status != model.CardApplicationStatusApproved {
			t.Errorf("Expected APPROVED due to mock score 750 >= 700, got %v", app.Status)
		}
		if app.Score != 750 {
			t.Errorf("Expected score 750, got %d", app.Score)
		}
	})

	t.Run("rejected due to age", func(t *testing.T) {
		repo := &mockServiceRepository{}
		// mockAge in service is 21, so MinAge=22 will cause rejection
		strictRule := model.CardRule{
			AutoApproveScore:  500,
			ManualReviewScore: 400,
			MinAge:            22,
			MinIncome:         4_000_000,
		}
		ruleService := &mockRuleService{rule: strictRule}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		app, err := service.CreateCardApplication(context.Background(), "cust-2", model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if app.Status != model.CardApplicationStatusRejected {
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

		_, err := service.CreateCardApplication(context.Background(), "cust-1", model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if !errors.Is(err, expectedErr) {
			t.Errorf("Expected error %v, got %v", expectedErr, err)
		}
	})

	t.Run("fails when customer profile is not approved", func(t *testing.T) {
		repo := &mockServiceRepository{}
		ruleService := &mockRuleService{rule: defaultRule}
		unapprovedProfile := model.Profile{
			DateOfBirth:   "2005-08-28",
			MonthlyIncome: 4_000_000,
			Status:        model.ProfileStatusPending,
		}
		custService := &mockProfileService{profile: unapprovedProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		_, err := service.CreateCardApplication(context.Background(), "cust-1", model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if err == nil {
			t.Fatal("Expected error when customer profile is not approved, got nil")
		}
		var apiErr *apperrors.ErrorResponse
		if !errors.As(err, &apiErr) || apiErr.HTTPStatus != 409 || apiErr.Message != "Customer KYC verification is not approved" {
			t.Errorf("Expected 409 Conflict error with KYC message, got %v", err)
		}
	})

	t.Run("fails when customer profile status is empty", func(t *testing.T) {
		repo := &mockServiceRepository{}
		ruleService := &mockRuleService{rule: defaultRule}
		emptyStatusProfile := model.Profile{
			DateOfBirth:   "2005-08-28",
			MonthlyIncome: 4_000_000,
			Status:        "",
		}
		custService := &mockProfileService{profile: emptyStatusProfile}
		service := NewService(repo, ruleService, custService)
		service.now = func() time.Time { return mockTime }

		_, err := service.CreateCardApplication(context.Background(), "cust-1", model.CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if err == nil {
			t.Fatal("Expected error when customer profile status is empty, got nil")
		}
		var apiErr *apperrors.ErrorResponse
		if !errors.As(err, &apiErr) || apiErr.HTTPStatus != 409 {
			t.Errorf("Expected 409 Conflict error, got %v", err)
		}
	})
}

