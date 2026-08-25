package customer

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

var (
	ErrProfileAlreadyExists = errors.New("customer profile already exists")
	ErrProfileNotFound      = errors.New("customer profile not found")
	ErrProfilePersistence   = errors.New("customer profile persistence failure")
)

// ProfileRepository stores and retrieves customer profiles.
type ProfileRepository interface {
	Create(ctx context.Context, profile Profile) error
	GetByCustomerID(ctx context.Context, customerID string) (Profile, error)
}

// DynamoDBClient contains the DynamoDB operations required by the profile repository.
type DynamoDBClient interface {
	PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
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

// Create inserts a customer profile without overwriting an existing profile item.
func (repository *DynamoDBProfileRepository) Create(ctx context.Context, profile Profile) error {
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
		return fmt.Errorf("create profile %q: %w", profile.CustomerID, ErrProfileAlreadyExists)
	}

	return profilePersistenceError("create", profile.CustomerID, "put item", err)
}

// GetByCustomerID retrieves a customer profile by its customer ID.
func (repository *DynamoDBProfileRepository) GetByCustomerID(ctx context.Context, customerID string) (Profile, error) {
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
	if output == nil {
		return Profile{}, fmt.Errorf("get profile %q: %w: DynamoDB returned nil output", customerID, ErrProfilePersistence)
	}
	if len(output.Item) == 0 {
		return Profile{}, fmt.Errorf("get profile %q: %w", customerID, ErrProfileNotFound)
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
	return fmt.Errorf("%s profile %q: %s: %w: %w", operation, customerID, action, ErrProfilePersistence, err)
}
