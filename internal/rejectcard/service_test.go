package rejectcard

import (
	"context"
	"errors"
	"testing"
	"time"


	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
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


func TestService_RejectApplication(t *testing.T) {
	mockTime := time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC)

	t.Run("success", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: &model.CardApplication{
				ID:         "app-1",
				CustomerID: "cust-1",
				Status:     model.CardApplicationStatusUnderReview,
				Score:      450,
			},
		}
		service := NewService(repo)
		service.now = func() time.Time { return mockTime }

		app, err := service.RejectApplication(context.Background(), "app-1", model.RejectApplicationRequest{
			CustomerID: "cust-1",
			Reason:     "DTI high",
		}, "officer-1")

		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if app.Status != model.CardApplicationStatusRejected {
			t.Fatalf("expected model.CardApplicationStatusRejected, got %s", app.Status)
		}
		if app.Score != 450 {
			t.Fatalf("expected Score 450, got %d", app.Score)
		}
		if app.DecisionType != model.DecisionTypeManual {
			t.Fatalf("expected model.DecisionTypeManual, got %s", app.DecisionType)
		}
		if app.DecisionBy != "officer-1" {
			t.Fatalf("expected DecisionBy officer-1, got %s", app.DecisionBy)
		}
		if app.DecisionReason != "DTI high" {
			t.Fatalf("expected DecisionReason 'DTI high', got %s", app.DecisionReason)
		}
		if app.DecisionAt == nil || !app.DecisionAt.Equal(mockTime) {
			t.Fatalf("expected DecisionAt %v, got %v", mockTime, app.DecisionAt)
		}
		if !repo.rejectedAt.Equal(mockTime) {
			t.Fatalf("expected repo rejectedAt %v, got %v", mockTime, repo.rejectedAt)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: nil,
		}
		service := NewService(repo)

		_, err := service.RejectApplication(context.Background(), "app-1", model.RejectApplicationRequest{
			CustomerID: "cust-1",
			Reason:     "DTI high",
		}, "officer-1")

		if err == nil {
			t.Fatal("Expected error when application not found")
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
		service := NewService(repo)

		_, err := service.RejectApplication(context.Background(), "app-1", model.RejectApplicationRequest{
			CustomerID: "cust-1",
			Reason:     "DTI high",
		}, "officer-1")

		if err == nil {
			t.Fatal("Expected error when application not under review")
		}
	})
}


