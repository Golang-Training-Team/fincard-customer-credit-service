package cardrule

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

type mockDynamoDBClient struct {
	getItemOutput *dynamodb.GetItemOutput
	getItemErr    error
}

func (m *mockDynamoDBClient) GetItem(_ context.Context, _ *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	return m.getItemOutput, m.getItemErr
}

func TestRepository_GetCardRule(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		item, _ := attributevalue.MarshalMap(CardRuleItem{
			PK:                "CUSTOMER-CREDIT-SERVICE#CARD_RULE",
			SK:                "CURRENT",
			AutoApproveScore:  650,
			ManualReviewScore: 500,
			MinIncome:         5000000,
			MinAge:            18,
		})

		client := &mockDynamoDBClient{
			getItemOutput: &dynamodb.GetItemOutput{Item: item},
		}
		repo := NewRepository(client, "test-table")

		rule, err := repo.GetCardRule(context.Background())
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if rule.AutoApproveScore != 650 {
			t.Errorf("Expected auto approve score 650, got %d", rule.AutoApproveScore)
		}
		if rule.ManualReviewScore != 500 {
			t.Errorf("Expected manual review score 500, got %d", rule.ManualReviewScore)
		}
		if rule.MinIncome != 5000000 {
			t.Errorf("Expected min income 5000000, got %d", rule.MinIncome)
		}
		if rule.MinAge != 18 {
			t.Errorf("Expected min age 18, got %d", rule.MinAge)
		}
	})

	t.Run("not found", func(t *testing.T) {
		client := &mockDynamoDBClient{
			getItemOutput: &dynamodb.GetItemOutput{Item: nil}, // simulate item not found
		}
		repo := NewRepository(client, "test-table")

		_, err := repo.GetCardRule(context.Background())
		if err == nil {
			t.Fatal("Expected error, got nil")
		}
	})

	t.Run("db error", func(t *testing.T) {
		expectedErr := errors.New("db error")
		client := &mockDynamoDBClient{
			getItemErr: expectedErr,
		}
		repo := NewRepository(client, "test-table")

		_, err := repo.GetCardRule(context.Background())
		if !errors.Is(err, expectedErr) {
			t.Errorf("Expected error %v, got %v", expectedErr, err)
		}
	})
}
