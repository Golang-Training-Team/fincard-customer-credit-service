package cardapplication

import (
	"context"
	"testing"
	"time"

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
}

func (m *mockDynamoDBClient) PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	return &dynamodb.PutItemOutput{}, m.putItemErr
}
func (m *mockDynamoDBClient) GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	return m.getItemOutput, m.getItemErr
}
func (m *mockDynamoDBClient) Query(ctx context.Context, params *dynamodb.QueryInput, optFns ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error) {
	return m.queryOutput, m.queryErr
}
func (m *mockDynamoDBClient) UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	return &dynamodb.UpdateItemOutput{}, m.updateItemErr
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
		repo := NewRepository(mockClient, "test-table")
		err := repo.CreateCardApplication(context.Background(), app)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("conditional check failed", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			putItemErr: &dynamodbtypes.ConditionalCheckFailedException{},
		}
		repo := NewRepository(mockClient, "test-table")
		err := repo.CreateCardApplication(context.Background(), app)
		if err == nil {
			t.Fatalf("Expected conflict error")
		}
	})
}

func TestRepository_GetCardApplicationByID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		nowStr := time.Now().UTC().Format(time.RFC3339Nano)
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
		repo := NewRepository(mockClient, "test-table")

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
		repo := NewRepository(mockClient, "test-table")

		_, err := repo.GetCardApplicationByID(context.Background(), "app-1", "cust-1")
		if err == nil {
			t.Fatalf("Expected not found error")
		}
	})
}

func TestRepository_ListCardApplicationsByCustomer(t *testing.T) {
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	t.Run("success", func(t *testing.T) {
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
				LastEvaluatedKey: nil, // no more items
			},
		}
		repo := NewRepository(mockClient, "test-table")

		apps, err := repo.ListCardApplicationsByCustomer(context.Background(), "cust-1")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps) != 1 {
			t.Fatalf("Expected 1 app, got %v", len(apps))
		}
	})
}

func TestRepository_ListCardApplicationsByStatus(t *testing.T) {
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	t.Run("success", func(t *testing.T) {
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
				LastEvaluatedKey: nil,
			},
		}
		repo := NewRepository(mockClient, "test-table")

		apps, err := repo.ListCardApplicationsByStatus(context.Background(), StatusUnderReview)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps) != 1 {
			t.Fatalf("Expected 1 app, got %v", len(apps))
		}
	})
}

func TestRepository_ApproveRejectCardApplication(t *testing.T) {
	t.Run("approve success", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{}
		repo := NewRepository(mockClient, "test-table")

		err := repo.ApproveCardApplication(context.Background(), "cust-1", "app-1", 50000000, "officer-1", "looks good")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("approve conflict", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			updateItemErr: &dynamodbtypes.ConditionalCheckFailedException{},
		}
		repo := NewRepository(mockClient, "test-table")

		err := repo.ApproveCardApplication(context.Background(), "cust-1", "app-1", 50000000, "officer-1", "looks good")
		if err == nil {
			t.Fatalf("Expected conflict error")
		}
	})

	t.Run("reject success", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{}
		repo := NewRepository(mockClient, "test-table")

		err := repo.RejectCardApplication(context.Background(), "cust-1", "app-1", 0, "officer-1", "poor credit")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("reject conflict", func(t *testing.T) {
		mockClient := &mockDynamoDBClient{
			updateItemErr: &dynamodbtypes.ConditionalCheckFailedException{},
		}
		repo := NewRepository(mockClient, "test-table")

		err := repo.RejectCardApplication(context.Background(), "cust-1", "app-1", 0, "officer-1", "poor credit")
		if err == nil {
			t.Fatalf("Expected conflict error")
		}
	})
}
