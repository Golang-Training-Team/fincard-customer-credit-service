package customer

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/outbox"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/expression"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// ProfileRepository stores and retrieves customer profiles.
type ProfileRepository interface {
	CreateCustomerProfile(ctx context.Context, profile Profile) error
	GetProfileByCustomerID(ctx context.Context, customerID string) (Profile, error)
	UpdateProfileStatus(
		ctx context.Context, customerID string, status ProfileStatus, updatedAt time.Time, outboxEvent *outbox.Event,
	) error
}

// DynamoDBClient contains the DynamoDB operations required by the profile repository.
type DynamoDBClient interface {
	PutItem(
		ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options),
	) (*dynamodb.PutItemOutput, error)
	GetItem(
		ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options),
	) (*dynamodb.GetItemOutput, error)
	UpdateItem(
		ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options),
	) (*dynamodb.UpdateItemOutput, error)
	TransactWriteItems(
		ctx context.Context, params *dynamodb.TransactWriteItemsInput, optFns ...func(*dynamodb.Options),
	) (*dynamodb.TransactWriteItemsOutput, error)
}

// UpdateProfileStatus atomically transitions a pending or legacy profile to a reviewed status.
func (repository *DynamoDBProfileRepository) UpdateProfileStatus(
	ctx context.Context, customerID string, status ProfileStatus, updatedAt time.Time, outboxEvent *outbox.Event,
) error {
	statusCondition := expression.Name("Status").Equal(expression.Value(string(ProfileStatusPending))).
		Or(expression.AttributeNotExists(expression.Name("Status")))
	condition := expression.AttributeExists(expression.Name("PK")).And(statusCondition)
	update := expression.Set(expression.Name("Status"), expression.Value(string(status))).
		Set(expression.Name("UpdatedAt"), expression.Value(updatedAt.UTC().Format(time.RFC3339Nano)))
	expr, err := expression.NewBuilder().WithCondition(condition).WithUpdate(update).Build()
	if err != nil {
		return profilePersistenceError("update status", customerID, "build expression", err)
	}

	if outboxEvent == nil {
		return profilePersistenceError(
			"update status", customerID, "build transaction", errors.New("outbox event is required"),
		)
	}
	outboxPut, err := outboxEvent.ToTransactWriteItem(repository.outboxTableName)
	if err != nil {
		return profilePersistenceError("update status", customerID, "marshal outbox event", err)
	}

	updateProfile := dynamodbtypes.TransactWriteItem{
		Update: &dynamodbtypes.Update{
			TableName: aws.String(repository.tableName),
			Key: map[string]dynamodbtypes.AttributeValue{
				"PK": &dynamodbtypes.AttributeValueMemberS{Value: customerProfilePartitionKey(customerID)},
				"SK": &dynamodbtypes.AttributeValueMemberS{Value: customerProfileSortKey},
			},
			ConditionExpression:       expr.Condition(),
			UpdateExpression:          expr.Update(),
			ExpressionAttributeNames:  expr.Names(),
			ExpressionAttributeValues: expr.Values(),
		},
	}

	_, err = repository.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []dynamodbtypes.TransactWriteItem{updateProfile, outboxPut},
	})
	if err != nil {
		if isProfileStatusConflict(err) {
			return apperrors.Conflict("Customer profile has already been reviewed")
		}
		return profilePersistenceError("update status", customerID, "transact write", err)
	}
	return nil
}

func isProfileStatusConflict(err error) bool {
	var transactionCanceled *dynamodbtypes.TransactionCanceledException
	if !errors.As(err, &transactionCanceled) {
		return false
	}
	for _, reason := range transactionCanceled.CancellationReasons {
		if reason.Code != nil && *reason.Code == "ConditionalCheckFailed" {
			return true
		}
	}
	return false
}

// DynamoDBProfileRepository stores customer profiles in a DynamoDB single table.
type DynamoDBProfileRepository struct {
	client          DynamoDBClient
	tableName       string
	outboxTableName string
}

var _ ProfileRepository = (*DynamoDBProfileRepository)(nil)

// NewDynamoDBProfileRepository creates a DynamoDB-backed customer profile repository.
func NewDynamoDBProfileRepository(
	client DynamoDBClient, tableName string, outboxTableName string,
) *DynamoDBProfileRepository {
	return &DynamoDBProfileRepository{
		client:          client,
		tableName:       tableName,
		outboxTableName: outboxTableName,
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
