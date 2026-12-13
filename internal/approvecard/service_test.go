package approvecard

import (
	"context"
	"errors"
	"testing"
	"time"


	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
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


func TestService_ApproveApplication(t *testing.T) {
	defaultProfile := model.Profile{
		MonthlyIncome: 10_000,
	}
	mockTime := time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC)

	t.Run("success", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: &model.CardApplication{
				ID:                   "app-1",
				CustomerID:           "cust-1",
				Status:               model.CardApplicationStatusUnderReview,
				RequestedCreditLimit: 20_000,
				Score:                650,
			},
		}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, custService)
		service.now = func() time.Time { return mockTime }

		ctx := logger.WithCorrelationID(context.Background(), "corr-manual-456")
		app, err := service.ApproveApplication(ctx, "app-1", model.ApproveApplicationRequest{
			CustomerID:          "cust-1",
			CreditLimitApproved: 10_000,
			Reason:              "Looks good",
		}, "officer-1")

		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if app.Status != model.CardApplicationStatusApproved {
			t.Fatalf("expected model.CardApplicationStatusApproved, got %s", app.Status)
		}
		if app.ApprovedCreditLimit != 10_000 {
			t.Fatalf("expected ApprovedCreditLimit 10000, got %d", app.ApprovedCreditLimit)
		}
		if app.Score != 650 {
			t.Fatalf("expected Score 650, got %d", app.Score)
		}
		if app.DecisionType != model.DecisionTypeManual {
			t.Fatalf("expected model.DecisionTypeManual, got %s", app.DecisionType)
		}
		if app.DecisionBy != "officer-1" {
			t.Fatalf("expected DecisionBy officer-1, got %s", app.DecisionBy)
		}
		if app.DecisionReason != "Looks good" {
			t.Fatalf("expected DecisionReason 'Looks good', got %s", app.DecisionReason)
		}
		if app.DecisionAt == nil || !app.DecisionAt.Equal(mockTime) {
			t.Fatalf("expected DecisionAt %v, got %v", mockTime, app.DecisionAt)
		}
		if !repo.approvedAt.Equal(mockTime) {
			t.Fatalf("expected repo approvedAt %v, got %v", mockTime, repo.approvedAt)
		}
	})

	t.Run("exceeds requested limit", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: &model.CardApplication{
				ID:                   "app-1",
				CustomerID:           "cust-1",
				Status:               model.CardApplicationStatusUnderReview,
				RequestedCreditLimit: 15_000,
			},
		}
		service := NewService(repo, &mockProfileService{})

		_, err := service.ApproveApplication(context.Background(), "app-1", model.ApproveApplicationRequest{
			CustomerID:          "cust-1",
			CreditLimitApproved: 20_000, // Exceeds 15k
			Reason:              "Looks good",
		}, "officer-1")

		if err == nil {
			t.Fatal("Expected error due to exceeding requested limit")
		}
	})

	t.Run("exceeds 3x monthly income", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: &model.CardApplication{
				ID:                   "app-1",
				CustomerID:           "cust-1",
				Status:               model.CardApplicationStatusUnderReview,
				RequestedCreditLimit: 50_000,
			},
		}
		custService := &mockProfileService{profile: defaultProfile} // Income is 10k -> max is 30k
		service := NewService(repo, custService)

		_, err := service.ApproveApplication(context.Background(), "app-1", model.ApproveApplicationRequest{
			CustomerID:          "cust-1",
			CreditLimitApproved: 40_000, // Exceeds 30k
			Reason:              "Looks good",
		}, "officer-1")

		if err == nil {
			t.Fatal("Expected error due to exceeding 3x monthly income")
		}
	})

	t.Run("not under review", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: &model.CardApplication{
				ID:         "app-1",
				CustomerID: "cust-1",
				Status:     model.CardApplicationStatusApproved,
			},
		}
		service := NewService(repo, &mockProfileService{})

		_, err := service.ApproveApplication(context.Background(), "app-1", model.ApproveApplicationRequest{
			CustomerID:          "cust-1",
			CreditLimitApproved: 10_000,
			Reason:              "Looks good",
		}, "officer-1")

		if err == nil {
			t.Fatal("Expected error due to wrong status")
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: nil,
		}
		service := NewService(repo, &mockProfileService{})

		_, err := service.ApproveApplication(context.Background(), "app-1", model.ApproveApplicationRequest{
			CustomerID:          "cust-1",
			CreditLimitApproved: 10_000,
			Reason:              "Looks good",
		}, "officer-1")

		if err == nil {
			t.Fatal("Expected error when application not found")
		}
	})
}

