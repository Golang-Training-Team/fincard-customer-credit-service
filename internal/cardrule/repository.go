package cardrule

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// DynamoDBClient is an interface to allow mocking of the DynamoDB client.
//
//nolint:lll
type DynamoDBClient interface {
	GetItem(ctx context.Context, params *dynamodb.GetItemInput,
		optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
}

// Repository manages persistence for card rules.
type Repository interface {
	GetCardRule(ctx context.Context) (CardRule, error)
}

type repository struct {
	client    DynamoDBClient
	tableName string
}

// NewRepository creates a new card rule repository.
func NewRepository(client DynamoDBClient, tableName string) Repository {
	return &repository{
		client:    client,
		tableName: tableName,
	}
}

// GetCardRule fetches the current card rule from DynamoDB.
func (r *repository) GetCardRule(ctx context.Context) (CardRule, error) {
	key, err := attributevalue.MarshalMap(map[string]string{
		"PK": "CUSTOMER-CREDIT-SERVICE#CARD_RULE",
		"SK": "CURRENT",
	})
	if err != nil {
		return CardRule{}, err
	}

	input := &dynamodb.GetItemInput{
		TableName: aws.String(r.tableName),
		Key:       key,
	}

	result, err := r.client.GetItem(ctx, input)
	if err != nil {
		return CardRule{}, err
	}

	if result.Item == nil {
		return CardRule{}, &types.ResourceNotFoundException{Message: aws.String("Card rule configuration not found")}
	}

	var item CardRuleItem
	if err := attributevalue.UnmarshalMap(result.Item, &item); err != nil {
		return CardRule{}, err
	}

	return CardRule{
		AutoApproveScore:  item.AutoApproveScore,
		ManualReviewScore: item.ManualReviewScore,
		MinIncome:         item.MinIncome,
		MinAge:            item.MinAge,
	}, nil
}
