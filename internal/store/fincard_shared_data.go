package store

import (
	"context"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/transformer"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// CardRuleDBClient is an interface to allow mocking of the DynamoDB client for card rules.
//
//nolint:lll
type CardRuleDBClient interface {
	GetItem(ctx context.Context, params *dynamodb.GetItemInput,
		optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
}

// CardRuleStore manages persistence for card rules.
type CardRuleStore interface {
	GetCardRule(ctx context.Context) (model.CardRule, error)
}

type cardRuleStore struct {
	client    CardRuleDBClient
	tableName string
}

// NewCardRuleStore creates a new card rule store.
func NewCardRuleStore(client CardRuleDBClient, tableName string) CardRuleStore {
	return &cardRuleStore{
		client:    client,
		tableName: tableName,
	}
}

// GetCardRule fetches the current card rule from DynamoDB.
func (s *cardRuleStore) GetCardRule(ctx context.Context) (model.CardRule, error) {
	key, err := attributevalue.MarshalMap(map[string]string{
		"PK": "CUSTOMER-CREDIT-SERVICE#CARD_RULE",
		"SK": "CURRENT",
	})
	if err != nil {
		return model.CardRule{}, err
	}

	input := &dynamodb.GetItemInput{
		TableName: aws.String(s.tableName),
		Key:       key,
	}

	result, err := s.client.GetItem(ctx, input)
	if err != nil {
		return model.CardRule{}, err
	}

	if result.Item == nil {
		return model.CardRule{}, &types.ResourceNotFoundException{Message: aws.String("Card rule configuration not found")}
	}

	var item model.CardRuleItem
	if err := attributevalue.UnmarshalMap(result.Item, &item); err != nil {
		return model.CardRule{}, err
	}

	return transformer.ItemToCardRule(item), nil
}
