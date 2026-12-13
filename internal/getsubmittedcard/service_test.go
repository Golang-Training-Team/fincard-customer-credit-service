package getsubmittedcard

import (
	"context"
	"errors"
	"testing"
	"time"

	"encoding/base64"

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


func TestService_ListApplicationsByCustomer(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		expected := []model.CardApplication{
			{ID: "app-1", CustomerID: "cust-1", Status: model.CardApplicationStatusApproved},
			{ID: "app-2", CustomerID: "cust-1", Status: model.CardApplicationStatusUnderReview},
		}
		repo := &mockServiceRepository{listApps: expected}
		service := NewService(repo)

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
		service := NewService(repo)

		_, _, err := service.ListApplicationsByCustomer(context.Background(), "cust-1", 10, "")
		if !errors.Is(err, expectedErr) {
			t.Errorf("Expected error %v, got %v", expectedErr, err)
		}
	})

	t.Run("invalid cursor returns bad request", func(t *testing.T) {
		repo := &mockServiceRepository{}
		service := NewService(repo)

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
			listFn: func(ctx context.Context, customerID string, limit int32, cursor map[string]dynamodbtypes.AttributeValue) ([]model.CardApplication, map[string]dynamodbtypes.AttributeValue, error) {
				if cursor == nil {
					return []model.CardApplication{{ID: "app-1", CustomerID: customerID}}, nextKey, nil
				}
				// Verify cursor received
				sk, ok := cursor["SK"].(*dynamodbtypes.AttributeValueMemberS)
				if !ok || sk.Value != "APPLICATION#app-1" {
					t.Errorf("Expected cursor with APPLICATION#app-1, got %v", cursor)
				}
				return []model.CardApplication{{ID: "app-2", CustomerID: customerID}}, nil, nil
			},
		}
		service := NewService(repo)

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


func TestEncodeDecodeCursor(t *testing.T) {
	t.Run("empty cursor roundtrip", func(t *testing.T) {
		encoded, err := EncodeCursor(nil)
		if err != nil {
			t.Fatalf("Unexpected error encoding nil: %v", err)
		}
		if encoded != "" {
			t.Errorf("Expected empty string, got %q", encoded)
		}

		decoded, err := DecodeCursor("")
		if err != nil {
			t.Fatalf("Unexpected error decoding empty string: %v", err)
		}
		if decoded != nil {
			t.Errorf("Expected nil decoded cursor, got %v", decoded)
		}
	})

	t.Run("valid cursor roundtrip", func(t *testing.T) {
		original := map[string]dynamodbtypes.AttributeValue{
			"PK": &dynamodbtypes.AttributeValueMemberS{Value: "CUSTOMER#cust-123"},
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: "APPLICATION#app-456"},
		}

		encoded, err := EncodeCursor(original)
		if err != nil {
			t.Fatalf("Unexpected encode error: %v", err)
		}
		if encoded == "" {
			t.Fatal("Expected non-empty encoded string")
		}

		decoded, err := DecodeCursor(encoded)
		if err != nil {
			t.Fatalf("Unexpected decode error: %v", err)
		}
		if decoded == nil {
			t.Fatal("Expected non-nil decoded cursor")
		}

		pk, ok := decoded["PK"].(*dynamodbtypes.AttributeValueMemberS)
		if !ok || pk.Value != "CUSTOMER#cust-123" {
			t.Errorf("Unexpected PK: %v", decoded["PK"])
		}
		sk, ok := decoded["SK"].(*dynamodbtypes.AttributeValueMemberS)
		if !ok || sk.Value != "APPLICATION#app-456" {
			t.Errorf("Unexpected SK: %v", decoded["SK"])
		}
	})

	t.Run("invalid base64 decode error", func(t *testing.T) {
		_, err := DecodeCursor("not-valid-base64!@#$")
		if err == nil {
			t.Fatal("Expected error for invalid base64")
		}
	})

	t.Run("invalid json decode error", func(t *testing.T) {
		invalidJSON := base64.RawURLEncoding.EncodeToString([]byte("not json"))
		_, err := DecodeCursor(invalidJSON)
		if err == nil {
			t.Fatal("Expected error for invalid json cursor")
		}
	})
}
