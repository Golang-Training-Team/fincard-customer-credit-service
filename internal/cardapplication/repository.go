package cardapplication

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

// Repository stores and retrieves card applications.
type Repository interface {
	CreateCardApplication(ctx context.Context, application *CardApplication, outboxEvent *outbox.Event) error

	GetCardApplicationByID(
		ctx context.Context,
		applicationID string,
		customerID string,
	) (*CardApplication, error)

	ListCardApplicationsByCustomer(
		ctx context.Context,
		customerID string,
		limit int32,
		cursor map[string]dynamodbtypes.AttributeValue,
	) ([]CardApplication, map[string]dynamodbtypes.AttributeValue, error)

	ListCardApplicationsByStatus(
		ctx context.Context,
		status Status,
		limit int32,
		cursor map[string]dynamodbtypes.AttributeValue,
	) ([]CardApplication, map[string]dynamodbtypes.AttributeValue, error)

	ApproveCardApplication(
		ctx context.Context,
		customerID string,
		applicationID string,
		approvedCreditLimit int64,
		decisionBy string,
		decisionReason string,
		decisionAt time.Time,
		outboxEvent *outbox.Event,
	) error

	RejectCardApplication(
		ctx context.Context,
		customerID string,
		applicationID string,
		decisionBy string,
		decisionReason string,
		decisionAt time.Time,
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
	TransactWriteItems(ctx context.Context, params *dynamodb.TransactWriteItemsInput, optFns ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error)
}

const (
	defaultPaginationLimit int32 = 10
	maxPaginationLimit     int32 = 20
)

// Repository stores card applications in a DynamoDB single table.
type repository struct {
	client          DynamoDBClient
	tableName       string
	outboxTableName string
}

// NewRepository creates a DynamoDB-backed card application repository.
func NewRepository(
	client DynamoDBClient,
	tableName string,
	outboxTableName string,
) Repository {
	return &repository{
		client:          client,
		tableName:       tableName,
		outboxTableName: outboxTableName,
	}
}

// CreateCardApplication inserts a new card application without overwriting an existing item.
func (r *repository) CreateCardApplication(
	ctx context.Context,
	application *CardApplication,
	outboxEvent *outbox.Event,
) error {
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

	putApplication := dynamodbtypes.TransactWriteItem{
		Put: &dynamodbtypes.Put{
			TableName:                 aws.String(r.tableName),
			Item:                      item,
			ConditionExpression:       expr.Condition(),
			ExpressionAttributeNames:  expr.Names(),
			ExpressionAttributeValues: expr.Values(),
		},
	}

	items := []dynamodbtypes.TransactWriteItem{putApplication}

	if outboxEvent != nil {
		outboxPut, err := outboxEvent.ToTransactWriteItem(r.outboxTableName)
		if err != nil {
			return fmt.Errorf("create application %q: %w", application.ID, err)
		}
		items = append(items, outboxPut)
	}

	_, err = r.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: items,
	})
	if err == nil {
		return nil
	}

	if isTransactionConditionalCheckFailed(err) {
		return apperrors.Conflict("Card application already exists")
	}

	return fmt.Errorf("create application %q: transact write: %w", application.ID, err)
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

func getPaginationLimit(limit int32) *int32 {
	switch {
	case limit <= 0:
		return aws.Int32(defaultPaginationLimit)
	case limit > maxPaginationLimit:
		return aws.Int32(maxPaginationLimit)
	default:
		return aws.Int32(limit)
	}
}

// ListCardApplicationsByCustomer queries card applications for a customer using pagination.
// cursor is the exclusive start key from the previous page; pass nil for the first page.
// Returns the next cursor (nil when there are no more pages).
func (r *repository) ListCardApplicationsByCustomer(
	ctx context.Context,
	customerID string,
	limit int32,
	cursor map[string]dynamodbtypes.AttributeValue,
) ([]CardApplication, map[string]dynamodbtypes.AttributeValue, error) {
	pkCond := expression.Key("PK").Equal(expression.Value(BuildCustomerPartitionKey(customerID)))
	skCond := expression.Key("SK").BeginsWith(applicationSortKeyPrefix)
	keyCond := pkCond.And(skCond)
	expr, err := expression.NewBuilder().WithKeyCondition(keyCond).Build()

	if err != nil {
		return nil, nil, fmt.Errorf("list application for customer %q: build expression: %w", customerID, err)
	}

	queryInput := &dynamodb.QueryInput{
		TableName:                 aws.String(r.tableName),
		KeyConditionExpression:    expr.KeyCondition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
		ExclusiveStartKey:         cursor,
		ScanIndexForward:          aws.Bool(false),
	}
	queryInput.Limit = getPaginationLimit(limit)

	output, err := r.client.Query(ctx, queryInput)
	if err != nil {
		return nil, nil, fmt.Errorf("list application for customer %q: query: %w", customerID, err)
	}

	applications := make([]CardApplication, 0, len(output.Items))
	for _, rawItem := range output.Items {
		var item CardApplicationItem
		if err := attributevalue.UnmarshalMap(rawItem, &item); err != nil {
			return nil, nil, fmt.Errorf("list application for customer %q: unmarshal item: %w", customerID, err)
		}

		app, err := CardItemToCardApplication(item)
		if err != nil {
			return nil, nil, fmt.Errorf("list application for customer %q: map item: %w", customerID, err)
		}

		applications = append(applications, app)
	}
	return applications, output.LastEvaluatedKey, nil
}

// ListCardApplicationsByStatus queries card applications by status using GSI1, returning a page of results.
// cursor is the exclusive start key from the previous page; pass nil for the first page.
// Returns the next cursor (nil when there are no more pages).
func (r *repository) ListCardApplicationsByStatus(
	ctx context.Context,
	status Status,
	limit int32,
	cursor map[string]dynamodbtypes.AttributeValue,
) ([]CardApplication, map[string]dynamodbtypes.AttributeValue, error) {

	keyCond := expression.Key("GSI1PK").Equal(expression.Value(BuildStatusGSIPartitionKey(status)))
	expr, err := expression.NewBuilder().WithKeyCondition(keyCond).Build()
	if err != nil {
		return nil, nil, fmt.Errorf("list application by status %q: build expression: %w", string(status), err)
	}

	queryInput := &dynamodb.QueryInput{
		TableName:                 aws.String(r.tableName),
		IndexName:                 aws.String("GSI1"),
		KeyConditionExpression:    expr.KeyCondition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
		ScanIndexForward:          aws.Bool(false), // newest first
		ExclusiveStartKey:         cursor,
	}

	queryInput.Limit = getPaginationLimit(limit)

	output, err := r.client.Query(ctx, queryInput)
	if err != nil {
		return nil, nil, fmt.Errorf("list application by status %q: query GSI1: %w", string(status), err)
	}

	applications := make([]CardApplication, 0, len(output.Items))
	for _, rawItem := range output.Items {
		var item CardApplicationItem
		if err := attributevalue.UnmarshalMap(rawItem, &item); err != nil {
			return nil, nil, fmt.Errorf("list application by status %q: unmarshal item: %w", string(status), err)
		}

		app, err := CardItemToCardApplication(item)
		if err != nil {
			return nil, nil, fmt.Errorf("list application by status %q: map item: %w", string(status), err)
		}

		applications = append(applications, app)
	}

	return applications, output.LastEvaluatedKey, nil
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
	decisionAt time.Time,
	outboxEvent *outbox.Event,
) error {
	if decisionAt.IsZero() {
		decisionAt = time.Now().UTC()
	}
	now := decisionAt.UTC().Format(time.RFC3339)
	cond, update := buildApproveUpdateExpression(approvedCreditLimit, decisionBy, decisionReason, now)

	expr, err := expression.NewBuilder().WithCondition(cond).WithUpdate(update).Build()
	if err != nil {
		return fmt.Errorf("approve application %q: build expression: %w", applicationID, err)
	}

	updateApp := dynamodbtypes.TransactWriteItem{
		Update: &dynamodbtypes.Update{
			TableName: aws.String(r.tableName),
			Key: map[string]dynamodbtypes.AttributeValue{
				"PK": &dynamodbtypes.AttributeValueMemberS{Value: BuildCustomerPartitionKey(customerID)},
				"SK": &dynamodbtypes.AttributeValueMemberS{Value: BuildApplicationSortKey(applicationID)},
			},
			ConditionExpression:       expr.Condition(),
			UpdateExpression:          expr.Update(),
			ExpressionAttributeNames:  expr.Names(),
			ExpressionAttributeValues: expr.Values(),
		},
	}

	items := []dynamodbtypes.TransactWriteItem{updateApp}

	if outboxEvent != nil {
		outboxPut, err := outboxEvent.ToTransactWriteItem(r.outboxTableName)
		if err != nil {
			return fmt.Errorf("approve application %q: %w", applicationID, err)
		}
		items = append(items, outboxPut)
	}

	_, err = r.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: items,
	})
	if err == nil {
		return nil
	}

	if isTransactionConditionalCheckFailed(err) {
		return apperrors.Conflict("Card application is not in UNDER REVIEW status or does not exist")
	}

	return fmt.Errorf("approve application %q: transact write: %w", applicationID, err)
}

// RejectCardApplication transitions an UNDER_REVIEW application to REJECTED.
// Returns apperrors.Conflict if the application is not in UNDER_REVIEW status or does not exist.
func (r *repository) RejectCardApplication(
	ctx context.Context,
	customerID string,
	applicationID string,
	decisionBy string,
	decisionReason string,
	decisionAt time.Time,
) error {
	if decisionAt.IsZero() {
		decisionAt = time.Now().UTC()
	}
	now := decisionAt.UTC().Format(time.RFC3339)

	cond, update := buildRejectUpdateExpression(decisionBy, decisionReason, now)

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

// Helper functions

func buildApproveUpdateExpression(
	approvedCreditLimit int64,
	decisionBy string,
	decisionReason string,
	now string,
) (expression.ConditionBuilder, expression.UpdateBuilder) {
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

	return cond, update
}

func buildRejectUpdateExpression(
	decisionBy string,
	decisionReason string,
	now string,
) (expression.ConditionBuilder, expression.UpdateBuilder) {
	cond := expression.AttributeExists(expression.Name("PK")).
		And(expression.Name("Status").Equal(expression.Value(string(StatusUnderReview))))

	update := expression.Set(expression.Name("Status"), expression.Value(string(StatusRejected))).
		Set(expression.Name("GSI1PK"), expression.Value(BuildStatusGSIPartitionKey(StatusRejected))).
		Set(expression.Name("DecisionType"), expression.Value(string(DecisionTypeManual))).
		Set(expression.Name("DecisionBy"), expression.Value(decisionBy)).
		Set(expression.Name("DecisionReason"), expression.Value(decisionReason)).
		Set(expression.Name("DecisionAt"), expression.Value(now)).
		Set(expression.Name("UpdatedAt"), expression.Value(now))

	return cond, update
}

func isTransactionConditionalCheckFailed(err error) bool {
	var transactionCanceled *dynamodbtypes.TransactionCanceledException
	if errors.As(err, &transactionCanceled) {
		for _, reason := range transactionCanceled.CancellationReasons {
			if reason.Code != nil && *reason.Code == "ConditionalCheckFailed" {
				return true
			}
		}
	}
	return false
}
