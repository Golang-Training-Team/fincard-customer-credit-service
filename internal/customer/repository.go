package customer

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// ProfileRepository stores and retrieves customer profiles.
type ProfileRepository interface {
	CreateCustomerProfile(ctx context.Context, profile Profile) error
	GetProfileByCustomerID(ctx context.Context, customerID string) (Profile, error)
}

// DynamoDBClient contains the DynamoDB operations required by the profile repository.
type DynamoDBClient interface {
	PutItem(
		ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options),
	) (*dynamodb.PutItemOutput, error)
	GetItem(
		ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options),
	) (*dynamodb.GetItemOutput, error)
}

// DynamoDBProfileRepository stores customer profiles in a DynamoDB single table.
type DynamoDBProfileRepository struct {
	client    DynamoDBClient
	tableName string
}

var _ ProfileRepository = (*DynamoDBProfileRepository)(nil)

// NewDynamoDBProfileRepository creates a DynamoDB-backed customer profile repository.
func NewDynamoDBProfileRepository(client DynamoDBClient, tableName string) *DynamoDBProfileRepository {
	return &DynamoDBProfileRepository{
		client:    client,
		tableName: tableName,
	}
}

// CreateCustomerProfile inserts a customer profile without overwriting an existing profile item.
func (repository *DynamoDBProfileRepository) CreateCustomerProfile(ctx context.Context, profile Profile) error {
	item, err := attributevalue.MarshalMap(profileToItem(profile))
	if err != nil {
		return profilePersistenceError("create", profile.CustomerID, "marshal item", err)
	}

	_, err = repository.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(repository.tableName),
		Item:                item,
		ConditionExpression: aws.String("attribute_not_exists(PK)"),
	})
	if err == nil {
		return nil
	}

	var conditionalCheckFailed *dynamodbtypes.ConditionalCheckFailedException
	if errors.As(err, &conditionalCheckFailed) {
		return apperrors.Conflict("Customer profile already exists")
	}

	return profilePersistenceError("create", profile.CustomerID, "put item", err)
}

// GetProfileByCustomerID retrieves a customer profile by its customer ID.
func (repository *DynamoDBProfileRepository) GetProfileByCustomerID(
	ctx context.Context, customerID string) (Profile, error) {
	output, err := repository.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(repository.tableName),
		Key: map[string]dynamodbtypes.AttributeValue{
			"PK": &dynamodbtypes.AttributeValueMemberS{Value: customerProfilePartitionKey(customerID)},
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: customerProfileSortKey},
		},
	})
	if err != nil {
		return Profile{}, profilePersistenceError("get", customerID, "get item", err)
	}
	if len(output.Item) == 0 {
		return Profile{}, apperrors.NotFound("Customer profile not found")
	}

	var item customerProfileItem
	if err := attributevalue.UnmarshalMap(output.Item, &item); err != nil {
		return Profile{}, profilePersistenceError("get", customerID, "unmarshal item", err)
	}

	profile, err := itemToProfile(item)
	if err != nil {
		return Profile{}, profilePersistenceError("get", customerID, "map item", err)
	}

	return profile, nil
}

func profilePersistenceError(operation, customerID, action string, err error) error {
	return fmt.Errorf("%s profile %q: %s: %w", operation, customerID, action, err)
}
