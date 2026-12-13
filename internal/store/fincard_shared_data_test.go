package store

import (
	"context"
	"errors"
	"testing"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

type mockCardRuleDBClient struct {
	getItemOutput *dynamodb.GetItemOutput
	getItemErr    error
}

func (m *mockCardRuleDBClient) GetItem(_ context.Context, _ *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	return m.getItemOutput, m.getItemErr
}

func TestCardRuleStore_GetCardRule(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		item, _ := attributevalue.MarshalMap(model.CardRuleItem{
			PK:                "CUSTOMER-CREDIT-SERVICE#CARD_RULE",
			SK:                "CURRENT",
			AutoApproveScore:  650,
			ManualReviewScore: 500,
			MinIncome:         5000000,
			MinAge:            18,
		})

		client := &mockCardRuleDBClient{
			getItemOutput: &dynamodb.GetItemOutput{Item: item},
		}
		s := NewCardRuleStore(client, "test-table")

		rule, err := s.GetCardRule(context.Background())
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
		client := &mockCardRuleDBClient{
			getItemOutput: &dynamodb.GetItemOutput{Item: nil},
		}
		s := NewCardRuleStore(client, "test-table")

		_, err := s.GetCardRule(context.Background())
		if err == nil {
			t.Fatal("Expected error, got nil")
		}
	})

	t.Run("db error", func(t *testing.T) {
		expectedErr := errors.New("db error")
		client := &mockCardRuleDBClient{
			getItemErr: expectedErr,
		}
		s := NewCardRuleStore(client, "test-table")

		_, err := s.GetCardRule(context.Background())
		if !errors.Is(err, expectedErr) {
			t.Errorf("Expected error %v, got %v", expectedErr, err)
		}
	})
}
