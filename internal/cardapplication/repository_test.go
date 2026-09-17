package cardapplication

import (
	"context"
	"encoding/base64"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// mockDynamoDBClient is a mock for dynamodb client.
type mockDynamoDBClient struct {
	putItemErr    error
	getItemOutput *dynamodb.GetItemOutput
	getItemErr    error
	updateItemErr error
	queryOutput   *dynamodb.QueryOutput
	queryErr      error
	queryParams   *dynamodb.QueryInput
	transactErr   error
}

func (m *mockDynamoDBClient) PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	return &dynamodb.PutItemOutput{}, m.putItemErr
}
func (m *mockDynamoDBClient) GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	return m.getItemOutput, m.getItemErr
}
func (m *mockDynamoDBClient) Query(ctx context.Context, params *dynamodb.QueryInput, optFns ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error) {
	m.queryParams = params
	return m.queryOutput, m.queryErr
}
func (m *mockDynamoDBClient) UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	return &dynamodb.UpdateItemOutput{}, m.updateItemErr
}
func (m *mockDynamoDBClient) TransactWriteItems(ctx context.Context, params *dynamodb.TransactWriteItemsInput, optFns ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
	if m.transactErr != nil {
		return nil, m.transactErr
	}
	return &dynamodb.TransactWriteItemsOutput{}, nil
}

func TestRepository_CreateCardApplication(t *testing.T) {
	app := &CardApplication{
		ID:         "app-1",
		CustomerID: "cust-1",
		Status:     StatusUnderReview,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	t.Run("success", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{}
		repo := NewRepository(mockClient, "test-table", "outbox-table")
		err := repo.CreateCardApplication(context.Background(), app, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("conditional check failed", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			transactErr: &dynamodbtypes.TransactionCanceledException{
				CancellationReasons: []dynamodbtypes.CancellationReason{
					{Code: aws.String("ConditionalCheckFailed")},
				},
			},
		}
		repo := NewRepository(mockClient, "test-table", "outbox-table")
		err := repo.CreateCardApplication(context.Background(), app, nil)
		if err == nil {
			t.Fatalf("Expected conflict error")
		}
	})
}

func TestRepository_GetCardApplicationByID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		nowStr := time.Now().UTC().Format(time.RFC3339)
		mockClient := &mockDynamoDBClient{
			getItemOutput: &dynamodb.GetItemOutput{
				Item: map[string]dynamodbtypes.AttributeValue{
					"PK":         &dynamodbtypes.AttributeValueMemberS{Value: "CUSTOMER#cust-1"},
					"SK":         &dynamodbtypes.AttributeValueMemberS{Value: "APPLICATION#app-1"},
					"ID":         &dynamodbtypes.AttributeValueMemberS{Value: "app-1"},
					"CustomerID": &dynamodbtypes.AttributeValueMemberS{Value: "cust-1"},
					"Status":     &dynamodbtypes.AttributeValueMemberS{Value: "UNDER_REVIEW"},
					"CreatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
					"UpdatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
				},
			},
		}
		repo := NewRepository(mockClient, "test-table", "outbox-table")

		app, err := repo.GetCardApplicationByID(context.Background(), "app-1", "cust-1")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if app.ID != "app-1" {
			t.Errorf("Expected app-1, got %v", app.ID)
		}
	})

	t.Run("not found", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			getItemOutput: &dynamodb.GetItemOutput{
				Item: map[string]dynamodbtypes.AttributeValue{}, // empty map
			},
		}
		repo := NewRepository(mockClient, "test-table", "outbox-table")

		_, err := repo.GetCardApplicationByID(context.Background(), "app-1", "cust-1")
		if err == nil {
			t.Fatalf("Expected not found error")
		}
	})
}

func TestRepository_ListCardApplicationsByCustomer(t *testing.T) {
	nowStr := time.Now().UTC().Format(time.RFC3339)
	nextKey := map[string]dynamodbtypes.AttributeValue{
		"PK": &dynamodbtypes.AttributeValueMemberS{Value: "CUSTOMER#cust-1"},
		"SK": &dynamodbtypes.AttributeValueMemberS{Value: "APPLICATION#app-1"},
	}

	t.Run("success without cursor", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			queryOutput: &dynamodb.QueryOutput{
				Items: []map[string]dynamodbtypes.AttributeValue{
					{
						"PK":         &dynamodbtypes.AttributeValueMemberS{Value: "CUSTOMER#cust-1"},
						"SK":         &dynamodbtypes.AttributeValueMemberS{Value: "APPLICATION#app-1"},
						"ID":         &dynamodbtypes.AttributeValueMemberS{Value: "app-1"},
						"CustomerID": &dynamodbtypes.AttributeValueMemberS{Value: "cust-1"},
						"Status":     &dynamodbtypes.AttributeValueMemberS{Value: "UNDER_REVIEW"},
						"CreatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
						"UpdatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
					},
				},
				LastEvaluatedKey: nextKey,
			},
		}
		repo := NewRepository(mockClient, "test-table", "outbox-table")

		apps, cursor, err := repo.ListCardApplicationsByCustomer(context.Background(), "cust-1", 10, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps) != 1 {
			t.Fatalf("Expected 1 app, got %v", len(apps))
		}
		if cursor == nil || cursor["SK"].(*dynamodbtypes.AttributeValueMemberS).Value != "APPLICATION#app-1" {
			t.Errorf("Expected next cursor, got %v", cursor)
		}
		if mockClient.queryParams == nil || mockClient.queryParams.Limit == nil || *mockClient.queryParams.Limit != 10 {
			t.Errorf("Expected query Limit 10, got %v", mockClient.queryParams.Limit)
		}
	})

	t.Run("success with cursor and default limit", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			queryOutput: &dynamodb.QueryOutput{
				Items:            nil,
				LastEvaluatedKey: nil,
			},
		}
		repo := NewRepository(mockClient, "test-table", "outbox-table")

		apps, cursor, err := repo.ListCardApplicationsByCustomer(context.Background(), "cust-1", 0, nextKey)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps) != 0 {
			t.Fatalf("Expected 0 apps, got %v", len(apps))
		}
		if cursor != nil {
			t.Errorf("Expected nil cursor, got %v", cursor)
		}
		if mockClient.queryParams.ExclusiveStartKey == nil {
			t.Errorf("Expected ExclusiveStartKey to be set")
		}
		if *mockClient.queryParams.Limit != int32(10) {
			t.Errorf("Expected default limit %d, got %v", int32(10), mockClient.queryParams.Limit)
		}
	})

	t.Run("success with limit exceeding max capped to 20", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			queryOutput: &dynamodb.QueryOutput{
				Items:            nil,
				LastEvaluatedKey: nil,
			},
		}
		repo := NewRepository(mockClient, "test-table", "outbox-table")

		_, _, err := repo.ListCardApplicationsByCustomer(context.Background(), "cust-1", 100, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if mockClient.queryParams == nil || mockClient.queryParams.Limit == nil || *mockClient.queryParams.Limit != int32(20) {
			t.Errorf("Expected query Limit %d, got %v", int32(20), mockClient.queryParams.Limit)
		}
	})
}

func TestRepository_ListCardApplicationsByStatus(t *testing.T) {
	nowStr := time.Now().UTC().Format(time.RFC3339)
	nextKey := map[string]dynamodbtypes.AttributeValue{
		"GSI1PK": &dynamodbtypes.AttributeValueMemberS{Value: "STATUS#UNDER_REVIEW"},
		"GSI1SK": &dynamodbtypes.AttributeValueMemberS{Value: "CREATED_AT#" + nowStr},
	}

	t.Run("success with limit exceeding max capped to 20", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			queryOutput: &dynamodb.QueryOutput{
				Items: []map[string]dynamodbtypes.AttributeValue{
					{
						"PK":         &dynamodbtypes.AttributeValueMemberS{Value: "CUSTOMER#cust-1"},
						"SK":         &dynamodbtypes.AttributeValueMemberS{Value: "APPLICATION#app-1"},
						"ID":         &dynamodbtypes.AttributeValueMemberS{Value: "app-1"},
						"CustomerID": &dynamodbtypes.AttributeValueMemberS{Value: "cust-1"},
						"Status":     &dynamodbtypes.AttributeValueMemberS{Value: "UNDER_REVIEW"},
						"CreatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
						"UpdatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
					},
				},
				LastEvaluatedKey: nextKey,
			},
		}
		repo := NewRepository(mockClient, "test-table", "outbox-table")

		apps, cursor, err := repo.ListCardApplicationsByStatus(context.Background(), StatusUnderReview, 25, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps) != 1 {
			t.Fatalf("Expected 1 app, got %v", len(apps))
		}
		if cursor == nil {
			t.Fatal("Expected cursor, got nil")
		}
		if mockClient.queryParams == nil || mockClient.queryParams.Limit == nil || *mockClient.queryParams.Limit != int32(20) {
			t.Errorf("Expected query Limit %d, got %v", int32(20), mockClient.queryParams.Limit)
		}
	})
}

func TestRepository_ApproveRejectCardApplication(t *testing.T) {
	now := time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC)

	t.Run("approve success", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{}
		repo := NewRepository(mockClient, "test-table", "outbox-table")

		err := repo.ApproveCardApplication(context.Background(), "cust-1", "app-1", 50000000, "officer-1", "looks good", now, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("approve conflict", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			transactErr: &dynamodbtypes.TransactionCanceledException{
				CancellationReasons: []dynamodbtypes.CancellationReason{
					{Code: aws.String("ConditionalCheckFailed")},
				},
			},
		}
		repo := NewRepository(mockClient, "test-table", "outbox-table")

		err := repo.ApproveCardApplication(context.Background(), "cust-1", "app-1", 50000000, "officer-1", "looks good", now, nil)
		if err == nil {
			t.Fatalf("Expected conflict error")
		}
	})

	t.Run("reject success", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{}
		repo := NewRepository(mockClient, "test-table", "outbox-table")

		err := repo.RejectCardApplication(context.Background(), "cust-1", "app-1", "officer-1", "poor credit", now)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("reject conflict", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			updateItemErr: &dynamodbtypes.ConditionalCheckFailedException{},
		}
		repo := NewRepository(mockClient, "test-table", "outbox-table")

		err := repo.RejectCardApplication(context.Background(), "cust-1", "app-1", "officer-1", "poor credit", now)
		if err == nil {
			t.Fatalf("Expected conflict error")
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
