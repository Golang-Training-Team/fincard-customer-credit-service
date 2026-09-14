package cardapplication

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardrule"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/customer"
	"github.com/Golang-Training-Team/pkg/common/logger"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type mockServiceRepository struct {
	createErr error
	app       *CardApplication
	listApps  []CardApplication
	listErr   error
	nextKey   map[string]dynamodbtypes.AttributeValue
	listFn    func(ctx context.Context, customerID string, limit int32, cursor map[string]dynamodbtypes.AttributeValue) ([]CardApplication, map[string]dynamodbtypes.AttributeValue, error)
}

func (m *mockServiceRepository) CreateCardApplication(ctx context.Context, app *CardApplication) error {
	m.app = app
	return m.createErr
}

// Dummy implementations for Repository interface
func (m *mockServiceRepository) GetCardApplicationByID(_ context.Context, _ string, _ string) (*CardApplication, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	if m.app == nil {
		return nil, errors.New("not found")
	}
	return m.app, nil
}
func (m *mockServiceRepository) ListCardApplicationsByCustomer(ctx context.Context, customerID string, limit int32, cursor map[string]dynamodbtypes.AttributeValue) ([]CardApplication, map[string]dynamodbtypes.AttributeValue, error) {
	if m.listFn != nil {
		return m.listFn(ctx, customerID, limit, cursor)
	}
	return m.listApps, m.nextKey, m.listErr
}
func (m *mockServiceRepository) ListCardApplicationsByStatus(_ context.Context, _ Status, _ int32, _ map[string]dynamodbtypes.AttributeValue) ([]CardApplication, map[string]dynamodbtypes.AttributeValue, error) {
	return nil, nil, nil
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

type mockEventPublisher struct {
	events []CardApplicationApprovedEvent
	err    error
}

func (m *mockEventPublisher) PublishCardApplicationApproved(_ context.Context, event CardApplicationApprovedEvent) error {
	m.events = append(m.events, event)
	return m.err
}

func TestService_CreateCardApplication(t *testing.T) {
	mockTime := time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC)

	defaultRule := cardrule.CardRule{
		AutoApproveScore:  500, // default score is 650, so this allows auto approve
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
		publisher := &mockEventPublisher{}
		service := NewService(repo, ruleService, custService, publisher)
		service.now = func() time.Time { return mockTime }

		input := CardApplicationRequest{
			CreditLimitRequested: 50_000_000,
		}

		ctx := logger.WithCorrelationID(context.Background(), "corr-auto-123")
		app, err := service.CreateCardApplication(ctx, "cust-1", input)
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

		if len(publisher.events) != 1 {
			t.Fatalf("Expected 1 event published, got %d", len(publisher.events))
		}
		if publisher.events[0].Data.CustomerID != "cust-1" {
			t.Errorf("Expected event CustomerID cust-1, got %v", publisher.events[0].Data.CustomerID)
		}
		if publisher.events[0].Metadata.CorrelationID != "corr-auto-123" {
			t.Errorf("Expected event CorrelationID corr-auto-123, got %v", publisher.events[0].Metadata.CorrelationID)
		}
		if !publisher.events[0].Data.DecisionAt.Equal(mockTime) {
			t.Errorf("Expected event DecisionAt %v, got %v", mockTime, publisher.events[0].Data.DecisionAt)
		}
		if !publisher.events[0].Metadata.Timestamp.Equal(mockTime) {
			t.Errorf("Expected event Timestamp %v, got %v", mockTime, publisher.events[0].Metadata.Timestamp)
		}
	})

	t.Run("auto approved without correlation ID generates uuid", func(t *testing.T) {
		repo := &mockServiceRepository{}
		ruleService := &mockRuleService{rule: defaultRule}
		custService := &mockProfileService{profile: defaultProfile}
		publisher := &mockEventPublisher{}
		service := NewService(repo, ruleService, custService, publisher)
		service.now = func() time.Time { return mockTime }

		input := CardApplicationRequest{
			CreditLimitRequested: 50_000_000,
		}

		_, err := service.CreateCardApplication(context.Background(), "cust-1", input)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if len(publisher.events) != 1 {
			t.Fatalf("Expected 1 event published, got %d", len(publisher.events))
		}
		if publisher.events[0].Metadata.CorrelationID == "" || publisher.events[0].Metadata.CorrelationID == "cust-1" {
			t.Errorf("Expected generated UUID correlation ID, got %q", publisher.events[0].Metadata.CorrelationID)
		}
	})

	t.Run("under review due to low score", func(t *testing.T) {
		repo := &mockServiceRepository{}
		reviewRule := cardrule.CardRule{
			AutoApproveScore:  700, // default score is 650, so it misses auto approve
			ManualReviewScore: 600, // default score is 650, so it hits manual review
			MinAge:            21,
			MinIncome:         4_000_000,
		}
		ruleService := &mockRuleService{rule: reviewRule}
		custService := &mockProfileService{profile: defaultProfile}
		service := NewService(repo, ruleService, custService, &mockEventPublisher{})
		service.now = func() time.Time { return mockTime }

		app, err := service.CreateCardApplication(context.Background(), "cust-1", CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if app.Status != StatusUnderReview {
			t.Errorf("Expected UNDER_REVIEW, got %v", app.Status)
		}
	})

	t.Run("dynamic mock score from context overrides default", func(t *testing.T) {
		repo := &mockServiceRepository{}
		reviewRule := cardrule.CardRule{
			AutoApproveScore:  700,
			ManualReviewScore: 600,
			MinAge:            21,
			MinIncome:         4_000_000,
		}
		ruleService := &mockRuleService{rule: reviewRule}
		custService := &mockProfileService{profile: defaultProfile}
		publisher := &mockEventPublisher{}
		service := NewService(repo, ruleService, custService, publisher)
		service.now = func() time.Time { return mockTime }

		ctx := WithMockScore(context.Background(), 750)
		app, err := service.CreateCardApplication(ctx, "cust-1", CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if app.Status != StatusApproved {
			t.Errorf("Expected APPROVED due to mock score 750 >= 700, got %v", app.Status)
		}
		if app.Score != 750 {
			t.Errorf("Expected score 750, got %d", app.Score)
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
		service := NewService(repo, ruleService, custService, &mockEventPublisher{})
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
		service := NewService(repo, ruleService, custService, &mockEventPublisher{})
		service.now = func() time.Time { return mockTime }

		_, err := service.CreateCardApplication(context.Background(), "cust-1", CardApplicationRequest{CreditLimitRequested: 50_000_000})
		if !errors.Is(err, expectedErr) {
			t.Errorf("Expected error %v, got %v", expectedErr, err)
		}
	})
}

func TestService_ListApplicationsByCustomer(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		expected := []CardApplication{
			{ID: "app-1", CustomerID: "cust-1", Status: StatusApproved},
			{ID: "app-2", CustomerID: "cust-1", Status: StatusUnderReview},
		}
		repo := &mockServiceRepository{listApps: expected}
		service := NewService(repo, &mockRuleService{}, &mockProfileService{}, &mockEventPublisher{})

		apps, nextCursor, err := service.ListApplicationsByCustomer(context.Background(), "cust-1", 10, "")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps) != 2 {
			t.Fatalf("Expected 2 apps, got %d", len(apps))
		}
		if apps[0].ID != "app-1" || apps[1].ID != "app-2" {
			t.Errorf("Unexpected applications returned: %+v", apps)
		}
		if nextCursor != "" {
			t.Errorf("Expected empty nextCursor, got %q", nextCursor)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		expectedErr := errors.New("db query error")
		repo := &mockServiceRepository{listErr: expectedErr}
		service := NewService(repo, &mockRuleService{}, &mockProfileService{}, &mockEventPublisher{})

		_, _, err := service.ListApplicationsByCustomer(context.Background(), "cust-1", 10, "")
		if !errors.Is(err, expectedErr) {
			t.Errorf("Expected error %v, got %v", expectedErr, err)
		}
	})

	t.Run("invalid cursor returns bad request", func(t *testing.T) {
		repo := &mockServiceRepository{}
		service := NewService(repo, &mockRuleService{}, &mockProfileService{}, &mockEventPublisher{})

		_, _, err := service.ListApplicationsByCustomer(context.Background(), "cust-1", 10, "invalid-cursor-value!@#$")
		if err == nil {
			t.Fatal("Expected error for invalid cursor string")
		}
	})

	t.Run("pagination with cursor roundtrip", func(t *testing.T) {
		nextKey := map[string]dynamodbtypes.AttributeValue{
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: "APPLICATION#app-1"},
		}
		repo := &mockServiceRepository{
			listFn: func(ctx context.Context, customerID string, limit int32, cursor map[string]dynamodbtypes.AttributeValue) ([]CardApplication, map[string]dynamodbtypes.AttributeValue, error) {
				if cursor == nil {
					return []CardApplication{{ID: "app-1", CustomerID: customerID}}, nextKey, nil
				}
				// Verify cursor received
				sk, ok := cursor["SK"].(*dynamodbtypes.AttributeValueMemberS)
				if !ok || sk.Value != "APPLICATION#app-1" {
					t.Errorf("Expected cursor with APPLICATION#app-1, got %v", cursor)
				}
				return []CardApplication{{ID: "app-2", CustomerID: customerID}}, nil, nil
			},
		}
		service := NewService(repo, &mockRuleService{}, &mockProfileService{}, &mockEventPublisher{})

		// Page 1
		apps1, nextCursor1, err := service.ListApplicationsByCustomer(context.Background(), "cust-1", 1, "")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps1) != 1 || apps1[0].ID != "app-1" {
			t.Fatalf("Expected app-1 on page 1, got %+v", apps1)
		}
		if nextCursor1 == "" {
			t.Fatal("Expected nextCursor1 to be non-empty")
		}

		// Page 2
		apps2, nextCursor2, err := service.ListApplicationsByCustomer(context.Background(), "cust-1", 1, nextCursor1)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps2) != 1 || apps2[0].ID != "app-2" {
			t.Fatalf("Expected app-2 on page 2, got %+v", apps2)
		}
		if nextCursor2 != "" {
			t.Errorf("Expected empty nextCursor2 on final page, got %q", nextCursor2)
		}
	})
}

func TestService_ApproveApplication(t *testing.T) {
	defaultProfile := customer.Profile{
		MonthlyIncome: 10_000,
	}
	mockTime := time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC)

	t.Run("success", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: &CardApplication{
				ID:                   "app-1",
				CustomerID:           "cust-1",
				Status:               StatusUnderReview,
				RequestedCreditLimit: 20_000,
			},
		}
		custService := &mockProfileService{profile: defaultProfile}
		publisher := &mockEventPublisher{}
		service := NewService(repo, &mockRuleService{}, custService, publisher)
		service.now = func() time.Time { return mockTime }

		ctx := logger.WithCorrelationID(context.Background(), "corr-manual-456")
		err := service.ApproveApplication(ctx, "app-1", ApproveApplicationRequest{
			CustomerID:          "cust-1",
			CreditLimitApproved: 10_000,
			Reason:              "Looks good",
		}, "officer-1")

		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if len(publisher.events) != 1 {
			t.Fatalf("Expected 1 event published, got %d", len(publisher.events))
		}
		if publisher.events[0].Metadata.CorrelationID != "corr-manual-456" {
			t.Errorf("Expected event CorrelationID corr-manual-456, got %v", publisher.events[0].Metadata.CorrelationID)
		}
		if !publisher.events[0].Data.DecisionAt.Equal(mockTime) {
			t.Errorf("Expected event DecisionAt %v, got %v", mockTime, publisher.events[0].Data.DecisionAt)
		}
		if !publisher.events[0].Metadata.Timestamp.Equal(mockTime) {
			t.Errorf("Expected event Timestamp %v, got %v", mockTime, publisher.events[0].Metadata.Timestamp)
		}
	})

	t.Run("exceeds requested limit", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: &CardApplication{
				ID:                   "app-1",
				CustomerID:           "cust-1",
				Status:               StatusUnderReview,
				RequestedCreditLimit: 15_000,
			},
		}
		service := NewService(repo, &mockRuleService{}, &mockProfileService{}, &mockEventPublisher{})

		err := service.ApproveApplication(context.Background(), "app-1", ApproveApplicationRequest{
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
			app: &CardApplication{
				ID:                   "app-1",
				CustomerID:           "cust-1",
				Status:               StatusUnderReview,
				RequestedCreditLimit: 50_000,
			},
		}
		custService := &mockProfileService{profile: defaultProfile} // Income is 10k -> max is 30k
		service := NewService(repo, &mockRuleService{}, custService, &mockEventPublisher{})

		err := service.ApproveApplication(context.Background(), "app-1", ApproveApplicationRequest{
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
			app: &CardApplication{
				ID:         "app-1",
				CustomerID: "cust-1",
				Status:     StatusApproved,
			},
		}
		service := NewService(repo, &mockRuleService{}, &mockProfileService{}, &mockEventPublisher{})

		err := service.ApproveApplication(context.Background(), "app-1", ApproveApplicationRequest{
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
		service := NewService(repo, &mockRuleService{}, &mockProfileService{}, &mockEventPublisher{})

		err := service.ApproveApplication(context.Background(), "app-1", ApproveApplicationRequest{
			CustomerID:          "cust-1",
			CreditLimitApproved: 10_000,
			Reason:              "Looks good",
		}, "officer-1")

		if err == nil {
			t.Fatal("Expected error when application not found")
		}
	})
}

func TestService_RejectApplication(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: &CardApplication{
				ID:         "app-1",
				CustomerID: "cust-1",
				Status:     StatusUnderReview,
			},
		}
		service := NewService(repo, &mockRuleService{}, &mockProfileService{}, &mockEventPublisher{})

		err := service.RejectApplication(context.Background(), "app-1", RejectApplicationRequest{
			CustomerID: "cust-1",
			Reason:     "DTI high",
		}, "officer-1")

		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: nil,
		}
		service := NewService(repo, &mockRuleService{}, &mockProfileService{}, &mockEventPublisher{})

		err := service.RejectApplication(context.Background(), "app-1", RejectApplicationRequest{
			CustomerID: "cust-1",
			Reason:     "DTI high",
		}, "officer-1")

		if err == nil {
			t.Fatal("Expected error when application not found")
		}
	})

	t.Run("not under review", func(t *testing.T) {
		repo := &mockServiceRepository{
			app: &CardApplication{
				ID:         "app-1",
				CustomerID: "cust-1",
				Status:     StatusApproved,
			},
		}
		service := NewService(repo, &mockRuleService{}, &mockProfileService{}, &mockEventPublisher{})

		err := service.RejectApplication(context.Background(), "app-1", RejectApplicationRequest{
			CustomerID: "cust-1",
			Reason:     "DTI high",
		}, "officer-1")

		if err == nil {
			t.Fatal("Expected error when application not under review")
		}
	})
}
