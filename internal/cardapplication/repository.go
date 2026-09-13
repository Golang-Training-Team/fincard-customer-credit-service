package cardapplication

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/expression"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Repository stores and retrieves card applications.
type Repository interface {
	CreateCardApplication(ctx context.Context, application *CardApplication) error

	GetCardApplicationByID(
		ctx context.Context,
		applicationID string,
		customerID string,
	) (*CardApplication, error)

	ListCardApplicationsByCustomer(
		ctx context.Context,
		customerID string,
	) ([]CardApplication, error)

	ListCardApplicationsByStatus(
		ctx context.Context,
		status Status,
	) ([]CardApplication, error)

	ApproveCardApplication(
		ctx context.Context,
		customerID string,
		applicationID string,
		approvedCreditLimit int64,
		decisionBy string,
		decisionReason string,
	) error

	RejectCardApplication(
		ctx context.Context,
		customerID string,
		applicationID string,
		decisionBy string,
		decisionReason string,
	) error
}

// DynamoDBClient contains the DynamoDB operations required by the repository.
//
//nolint:lll
type DynamoDBClient interface {
	PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	Query(ctx context.Context, params *dynamodb.QueryInput, optFns ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error)
	UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
}

// Repository stores card applications in a DynamoDB single table.
type repository struct {
	client    DynamoDBClient
	tableName string
}

// NewRepository creates a DynamoDB-backed card application repository.
func NewRepository(
	client DynamoDBClient,
	tableName string,
) Repository {
	return &repository{
		client:    client,
		tableName: tableName,
	}
}

// CreateCardApplication inserts a new card application without overwriting an existing item.
func (r *repository) CreateCardApplication(ctx context.Context, application *CardApplication) error {
	item, err := attributevalue.MarshalMap(CardApplicationToCardItem(*application))
	if err != nil {
		return fmt.Errorf("create application %q: marshal item: %w", application.ID, err)
	}

	cond := expression.AttributeNotExists(expression.Name("PK")).
		And(expression.AttributeNotExists(expression.Name("SK")))
	expr, err := expression.NewBuilder().WithCondition(cond).Build()
	if err != nil {
		return fmt.Errorf("create application %q: build expression: %w", application.ID, err)
	}

	_, err = r.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:                 aws.String(r.tableName),
		Item:                      item,
		ConditionExpression:       expr.Condition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
	})
	if err == nil {
		return nil
	}

	var conditionalCheckFailed *dynamodbtypes.ConditionalCheckFailedException
	if errors.As(err, &conditionalCheckFailed) {
		return apperrors.Conflict("Card application already exists")
	}

	return fmt.Errorf("create application %q: put item: %w", application.ID, err)
}

// GetCardApplicationByID retrieves a card application by customer ID and application ID.
func (r *repository) GetCardApplicationByID(
	ctx context.Context,
	applicationID string,
	customerID string,
) (*CardApplication, error) {
	output, err := r.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]dynamodbtypes.AttributeValue{
			"PK": &dynamodbtypes.AttributeValueMemberS{Value: BuildCustomerPartitionKey(customerID)},
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: BuildApplicationSortKey(applicationID)},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("get application %q: get item: %w", applicationID, err)
	}
	if len(output.Item) == 0 {
		return nil, apperrors.NotFound("Card application not found")
	}

	var item CardApplicationItem
	if err := attributevalue.UnmarshalMap(output.Item, &item); err != nil {
		return nil, fmt.Errorf("get application %q: unmarshal item: %w", applicationID, err)
	}

	app, err := CardItemToCardApplication(item)
	if err != nil {
		return nil, fmt.Errorf("get application %q: map item: %w", applicationID, err)
	}

	return &app, nil
}

// ListCardApplicationsByCustomer queries all card applications for a customer.
// The results are sorted by CreatedAt in descending order (newest first).
func (r *repository) ListCardApplicationsByCustomer(
	ctx context.Context,
	customerID string,
) ([]CardApplication, error) {
	keyCond := expression.Key("PK").Equal(expression.Value(BuildCustomerPartitionKey(customerID))).
		And(expression.Key("SK").BeginsWith(applicationSortKeyPrefix))
	expr, err := expression.NewBuilder().WithKeyCondition(keyCond).Build()
	if err != nil {
		return nil, fmt.Errorf("list application for customer %q: build expression: %w", customerID, err)
	}

	queryInput := &dynamodb.QueryInput{
		TableName:                 aws.String(r.tableName),
		KeyConditionExpression:    expr.KeyCondition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
	}

	var applications []CardApplication

	for {
		output, err := r.client.Query(ctx, queryInput)
		if err != nil {
			return nil, fmt.Errorf("list application for customer %q: query: %w", customerID, err)
		}

		for _, rawItem := range output.Items {
			var item CardApplicationItem
			if err := attributevalue.UnmarshalMap(rawItem, &item); err != nil {
				return nil, fmt.Errorf("list application for customer %q: unmarshal item: %w", customerID, err)
			}

			app, err := CardItemToCardApplication(item)
			if err != nil {
				return nil, fmt.Errorf("list application for customer %q: map item: %w", customerID, err)
			}

			applications = append(applications, app)
		}

		if len(output.LastEvaluatedKey) == 0 {
			break
		}
		queryInput.ExclusiveStartKey = output.LastEvaluatedKey
	}

	sort.Slice(applications, func(i, j int) bool {
		return applications[i].CreatedAt.After(applications[j].CreatedAt)
	})

	return applications, nil
}

// ListCardApplicationsByStatus queries card applications by status using GSI1.
func (r *repository) ListCardApplicationsByStatus(
	ctx context.Context,
	status Status,
) ([]CardApplication, error) {
	keyCond := expression.Key("GSI1PK").Equal(expression.Value(BuildStatusGSIPartitionKey(status)))
	expr, err := expression.NewBuilder().WithKeyCondition(keyCond).Build()
	if err != nil {
		return nil, fmt.Errorf("list application by status %q: build expression: %w", string(status), err)
	}

	queryInput := &dynamodb.QueryInput{
		TableName:                 aws.String(r.tableName),
		IndexName:                 aws.String("GSI1"),
		KeyConditionExpression:    expr.KeyCondition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
		ScanIndexForward:          aws.Bool(false), // newest first
	}

	var applications []CardApplication

	for {
		output, err := r.client.Query(ctx, queryInput)
		if err != nil {
			return nil, fmt.Errorf("list application by status %q: query GSI1: %w", string(status), err)
		}

		for _, rawItem := range output.Items {
			var item CardApplicationItem
			if err := attributevalue.UnmarshalMap(rawItem, &item); err != nil {
				return nil, fmt.Errorf("list application by status %q: unmarshal item: %w", string(status), err)
			}

			app, err := CardItemToCardApplication(item)
			if err != nil {
				return nil, fmt.Errorf("list application by status %q: map item: %w", string(status), err)
			}

			applications = append(applications, app)
		}

		if len(output.LastEvaluatedKey) == 0 {
			break
		}
		queryInput.ExclusiveStartKey = output.LastEvaluatedKey
	}

	return applications, nil
}

// ApproveCardApplication transitions an UNDER_REVIEW application to APPROVED, setting decision fields.
// Returns apperrors.Conflict if the application is not in UNDER_REVIEW status or does not exist.
func (r *repository) ApproveCardApplication(
	ctx context.Context,
	customerID string,
	applicationID string,
	approvedCreditLimit int64,
	decisionBy string,
	decisionReason string,
) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)

	cond := expression.AttributeExists(expression.Name("PK")).
		And(expression.Name("Status").Equal(expression.Value(string(StatusUnderReview))))

	update := expression.Set(expression.Name("Status"), expression.Value(string(StatusApproved))).
		Set(expression.Name("GSI1PK"), expression.Value(BuildStatusGSIPartitionKey(StatusApproved))).
		Set(expression.Name("ApprovedCreditLimit"), expression.Value(approvedCreditLimit)).
		Set(expression.Name("DecisionType"), expression.Value(string(DecisionTypeManual))).
		Set(expression.Name("DecisionBy"), expression.Value(decisionBy)).
		Set(expression.Name("DecisionReason"), expression.Value(decisionReason)).
		Set(expression.Name("DecisionAt"), expression.Value(now)).
		Set(expression.Name("UpdatedAt"), expression.Value(now))

	expr, err := expression.NewBuilder().WithCondition(cond).WithUpdate(update).Build()
	if err != nil {
		return fmt.Errorf("approve application %q: build expression: %w", applicationID, err)
	}

	_, err = r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]dynamodbtypes.AttributeValue{
			"PK": &dynamodbtypes.AttributeValueMemberS{Value: BuildCustomerPartitionKey(customerID)},
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: BuildApplicationSortKey(applicationID)},
		},
		ConditionExpression:       expr.Condition(),
		UpdateExpression:          expr.Update(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
	})
	if err == nil {
		return nil
	}

	var conditionalCheckFailed *dynamodbtypes.ConditionalCheckFailedException
	if errors.As(err, &conditionalCheckFailed) {
		return apperrors.Conflict("Card application is not in UNDER REVIEW status or does not exist")
	}

	return fmt.Errorf("approve application %q: update item: %w", applicationID, err)
}

// RejectCardApplication transitions an UNDER_REVIEW application to REJECTED.
// Returns apperrors.Conflict if the application is not in UNDER_REVIEW status or does not exist.
func (r *repository) RejectCardApplication(
	ctx context.Context,
	customerID string,
	applicationID string,
	decisionBy string,
	decisionReason string,
) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)

	cond := expression.AttributeExists(expression.Name("PK")).
		And(expression.Name("Status").Equal(expression.Value(string(StatusUnderReview))))

	update := expression.Set(expression.Name("Status"), expression.Value(string(StatusRejected))).
		Set(expression.Name("GSI1PK"), expression.Value(BuildStatusGSIPartitionKey(StatusRejected))).
		Set(expression.Name("DecisionType"), expression.Value(string(DecisionTypeManual))).
		Set(expression.Name("DecisionBy"), expression.Value(decisionBy)).
		Set(expression.Name("DecisionReason"), expression.Value(decisionReason)).
		Set(expression.Name("DecisionAt"), expression.Value(now)).
		Set(expression.Name("UpdatedAt"), expression.Value(now))

	expr, err := expression.NewBuilder().WithCondition(cond).WithUpdate(update).Build()
	if err != nil {
		return fmt.Errorf("reject application %q: build expression: %w", applicationID, err)
	}

	_, err = r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]dynamodbtypes.AttributeValue{
			"PK": &dynamodbtypes.AttributeValueMemberS{Value: BuildCustomerPartitionKey(customerID)},
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: BuildApplicationSortKey(applicationID)},
		},
		ConditionExpression:       expr.Condition(),
		UpdateExpression:          expr.Update(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
	})
	if err == nil {
		return nil
	}

	var conditionalCheckFailed *dynamodbtypes.ConditionalCheckFailedException
	if errors.As(err, &conditionalCheckFailed) {
		return apperrors.Conflict("Card application is not in UNDER REVIEW status or does not exist")
	}

	return fmt.Errorf("reject application %q: update item: %w", applicationID, err)
}
