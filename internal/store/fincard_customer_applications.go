// Package store provides DynamoDB persistence for fincard tables.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/transformer"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/expression"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// CustomerProfileStore stores and retrieves customer profiles.
type CustomerProfileStore interface {
	CreateCustomerProfile(ctx context.Context, profile model.Profile) error
	GetProfileByCustomerID(ctx context.Context, customerID string) (model.Profile, error)
	UpdateProfileStatus(
		ctx context.Context,
		customerID string,
		status model.ProfileStatus,
		updatedAt time.Time,
		outboxEvent *event.OutboxEvent,
	) error
}

// CustomerProfileDBClient contains the DynamoDB operations required by the customer profile store.
type CustomerProfileDBClient interface {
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

// DynamoDBCustomerProfileStore stores customer profiles in a DynamoDB single table.
type DynamoDBCustomerProfileStore struct {
	client          CustomerProfileDBClient
	tableName       string
	outboxTableName string
}

var _ CustomerProfileStore = (*DynamoDBCustomerProfileStore)(nil)

// NewCustomerProfileStore creates a DynamoDB-backed customer profile store.
func NewCustomerProfileStore(
	client CustomerProfileDBClient, tableName string, outboxTableName string,
) *DynamoDBCustomerProfileStore {
	return &DynamoDBCustomerProfileStore{
		client:          client,
		tableName:       tableName,
		outboxTableName: outboxTableName,
	}
}

// CreateCustomerProfile inserts a customer profile without overwriting an existing profile item.
func (s *DynamoDBCustomerProfileStore) CreateCustomerProfile(ctx context.Context, profile model.Profile) error {
	item, err := attributevalue.MarshalMap(transformer.CustomerProfileToItem(profile))
	if err != nil {
		return profilePersistenceError("create", profile.CustomerID, "marshal item", err)
	}

	_, err = s.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(s.tableName),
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
func (s *DynamoDBCustomerProfileStore) GetProfileByCustomerID(
	ctx context.Context, customerID string,
) (model.Profile, error) {
	output, err := s.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(s.tableName),
		Key: map[string]dynamodbtypes.AttributeValue{
			"PK": &dynamodbtypes.AttributeValueMemberS{Value: transformer.CustomerProfilePartitionKey(customerID)},
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: transformer.CustomerProfileSortKey},
		},
	})
	if err != nil {
		return model.Profile{}, profilePersistenceError("get", customerID, "get item", err)
	}
	if len(output.Item) == 0 {
		return model.Profile{}, apperrors.NotFound("Customer profile not found")
	}

	var item model.CustomerProfileItem
	if err := attributevalue.UnmarshalMap(output.Item, &item); err != nil {
		return model.Profile{}, profilePersistenceError("get", customerID, "unmarshal item", err)
	}

	profile, err := transformer.ItemToCustomerProfile(item)
	if err != nil {
		return model.Profile{}, profilePersistenceError("get", customerID, "map item", err)
	}

	return profile, nil
}

// UpdateProfileStatus atomically transitions a pending or legacy profile to a reviewed status.
func (s *DynamoDBCustomerProfileStore) UpdateProfileStatus(
	ctx context.Context,
	customerID string,
	status model.ProfileStatus,
	updatedAt time.Time,
	outboxEvent *event.OutboxEvent,
) error {
	statusCondition := expression.Name("Status").Equal(expression.Value(string(model.ProfileStatusPending))).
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
	outboxPut, err := outboxEvent.ToTransactWriteItem(s.outboxTableName)
	if err != nil {
		return profilePersistenceError("update status", customerID, "marshal outbox event", err)
	}

	updateProfile := dynamodbtypes.TransactWriteItem{
		Update: &dynamodbtypes.Update{
			TableName: aws.String(s.tableName),
			Key: map[string]dynamodbtypes.AttributeValue{
				"PK": &dynamodbtypes.AttributeValueMemberS{Value: transformer.CustomerProfilePartitionKey(customerID)},
				"SK": &dynamodbtypes.AttributeValueMemberS{Value: transformer.CustomerProfileSortKey},
			},
			ConditionExpression:       expr.Condition(),
			UpdateExpression:          expr.Update(),
			ExpressionAttributeNames:  expr.Names(),
			ExpressionAttributeValues: expr.Values(),
		},
	}

	_, err = s.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []dynamodbtypes.TransactWriteItem{updateProfile, outboxPut},
	})
	if err != nil {
		if isTransactionConditionalCheckFailed(err) {
			return apperrors.Conflict("Customer profile has already been reviewed")
		}
		return profilePersistenceError("update status", customerID, "transact write", err)
	}
	return nil
}

func profilePersistenceError(operation, customerID, action string, err error) error {
	return fmt.Errorf("%s profile %q: %s: %w", operation, customerID, action, err)
}

// CardApplicationStore stores and retrieves card applications.
type CardApplicationStore interface {
	CreateCardApplication(ctx context.Context, application *model.CardApplication, outboxEvent *event.OutboxEvent) error

	GetCardApplicationByID(
		ctx context.Context,
		applicationID string,
		customerID string,
	) (*model.CardApplication, error)

	ListCardApplicationsByCustomer(
		ctx context.Context,
		customerID string,
		limit int32,
		cursor map[string]dynamodbtypes.AttributeValue,
	) ([]model.CardApplication, map[string]dynamodbtypes.AttributeValue, error)

	ListCardApplicationsByStatus(
		ctx context.Context,
		status model.CardApplicationStatus,
		limit int32,
		cursor map[string]dynamodbtypes.AttributeValue,
	) ([]model.CardApplication, map[string]dynamodbtypes.AttributeValue, error)

	ApproveCardApplication(
		ctx context.Context,
		customerID string,
		applicationID string,
		approvedCreditLimit int64,
		decisionBy string,
		decisionReason string,
		decisionAt time.Time,
		outboxEvent *event.OutboxEvent,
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

// CardApplicationDBClient contains the DynamoDB operations required by the card application store.
//
//nolint:lll
type CardApplicationDBClient interface {
	PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	Query(ctx context.Context, params *dynamodb.QueryInput, optFns ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error)
	UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
	TransactWriteItems(ctx context.Context, params *dynamodb.TransactWriteItemsInput, optFns ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error)
}

const (
	defaultPaginationLimit int32 = 10
	maxPaginationLimit     int32 = 20
	applicationSKPrefix          = "APPLICATION#"
)

type cardApplicationStore struct {
	client          CardApplicationDBClient
	tableName       string
	outboxTableName string
}

// NewCardApplicationStore creates a DynamoDB-backed card application store.
func NewCardApplicationStore(
	client CardApplicationDBClient,
	tableName string,
	outboxTableName string,
) CardApplicationStore {
	return &cardApplicationStore{
		client:          client,
		tableName:       tableName,
		outboxTableName: outboxTableName,
	}
}

// CreateCardApplication inserts a new card application without overwriting an existing item.
func (s *cardApplicationStore) CreateCardApplication(
	ctx context.Context,
	application *model.CardApplication,
	outboxEvent *event.OutboxEvent,
) error {
	item, err := attributevalue.MarshalMap(transformer.CardApplicationToItem(*application))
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
			TableName:                 aws.String(s.tableName),
			Item:                      item,
			ConditionExpression:       expr.Condition(),
			ExpressionAttributeNames:  expr.Names(),
			ExpressionAttributeValues: expr.Values(),
		},
	}

	items := []dynamodbtypes.TransactWriteItem{putApplication}

	if outboxEvent != nil {
		outboxPut, err := outboxEvent.ToTransactWriteItem(s.outboxTableName)
		if err != nil {
			return fmt.Errorf("create application %q: %w", application.ID, err)
		}
		items = append(items, outboxPut)
	}

	_, err = s.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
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
func (s *cardApplicationStore) GetCardApplicationByID(
	ctx context.Context,
	applicationID string,
	customerID string,
) (*model.CardApplication, error) {
	output, err := s.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(s.tableName),
		Key: map[string]dynamodbtypes.AttributeValue{
			"PK": &dynamodbtypes.AttributeValueMemberS{Value: transformer.BuildCustomerPartitionKey(customerID)},
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: transformer.BuildApplicationSortKey(applicationID)},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("get application %q: get item: %w", applicationID, err)
	}
	if len(output.Item) == 0 {
		return nil, apperrors.NotFound("Card application not found")
	}

	var item model.CardApplicationItem
	if err := attributevalue.UnmarshalMap(output.Item, &item); err != nil {
		return nil, fmt.Errorf("get application %q: unmarshal item: %w", applicationID, err)
	}

	app, err := transformer.ItemToCardApplication(item)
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
func (s *cardApplicationStore) ListCardApplicationsByCustomer(
	ctx context.Context,
	customerID string,
	limit int32,
	cursor map[string]dynamodbtypes.AttributeValue,
) ([]model.CardApplication, map[string]dynamodbtypes.AttributeValue, error) {
	pkCond := expression.Key("PK").Equal(expression.Value(transformer.BuildCustomerPartitionKey(customerID)))
	skCond := expression.Key("SK").BeginsWith(applicationSKPrefix)
	keyCond := pkCond.And(skCond)
	expr, err := expression.NewBuilder().WithKeyCondition(keyCond).Build()
	if err != nil {
		return nil, nil, fmt.Errorf("list application for customer %q: build expression: %w", customerID, err)
	}

	queryInput := &dynamodb.QueryInput{
		TableName:                 aws.String(s.tableName),
		KeyConditionExpression:    expr.KeyCondition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
		ExclusiveStartKey:         cursor,
		ScanIndexForward:          aws.Bool(false),
		Limit:                     getPaginationLimit(limit),
	}

	output, err := s.client.Query(ctx, queryInput)
	if err != nil {
		return nil, nil, fmt.Errorf("list application for customer %q: query: %w", customerID, err)
	}

	applications := make([]model.CardApplication, 0, len(output.Items))
	for _, rawItem := range output.Items {
		var item model.CardApplicationItem
		if err := attributevalue.UnmarshalMap(rawItem, &item); err != nil {
			return nil, nil, fmt.Errorf("list application for customer %q: unmarshal item: %w", customerID, err)
		}

		app, err := transformer.ItemToCardApplication(item)
		if err != nil {
			return nil, nil, fmt.Errorf("list application for customer %q: map item: %w", customerID, err)
		}

		applications = append(applications, app)
	}
	return applications, output.LastEvaluatedKey, nil
}

// ListCardApplicationsByStatus queries card applications by status using GSI1, returning a page of results.
func (s *cardApplicationStore) ListCardApplicationsByStatus(
	ctx context.Context,
	status model.CardApplicationStatus,
	limit int32,
	cursor map[string]dynamodbtypes.AttributeValue,
) ([]model.CardApplication, map[string]dynamodbtypes.AttributeValue, error) {
	keyCond := expression.Key("GSI1PK").Equal(expression.Value(transformer.BuildStatusGSIPartitionKey(status)))
	expr, err := expression.NewBuilder().WithKeyCondition(keyCond).Build()
	if err != nil {
		return nil, nil, fmt.Errorf("list application by status %q: build expression: %w", string(status), err)
	}

	queryInput := &dynamodb.QueryInput{
		TableName:                 aws.String(s.tableName),
		IndexName:                 aws.String("GSI1"),
		KeyConditionExpression:    expr.KeyCondition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
		ScanIndexForward:          aws.Bool(false),
		ExclusiveStartKey:         cursor,
		Limit:                     getPaginationLimit(limit),
	}

	output, err := s.client.Query(ctx, queryInput)
	if err != nil {
		return nil, nil, fmt.Errorf("list application by status %q: query GSI1: %w", string(status), err)
	}

	applications := make([]model.CardApplication, 0, len(output.Items))
	for _, rawItem := range output.Items {
		var item model.CardApplicationItem
		if err := attributevalue.UnmarshalMap(rawItem, &item); err != nil {
			return nil, nil, fmt.Errorf("list application by status %q: unmarshal item: %w", string(status), err)
		}

		app, err := transformer.ItemToCardApplication(item)
		if err != nil {
			return nil, nil, fmt.Errorf("list application by status %q: map item: %w", string(status), err)
		}

		applications = append(applications, app)
	}

	return applications, output.LastEvaluatedKey, nil
}

// ApproveCardApplication transitions an UNDER_REVIEW application to APPROVED, setting decision fields.
func (s *cardApplicationStore) ApproveCardApplication(
	ctx context.Context,
	customerID string,
	applicationID string,
	approvedCreditLimit int64,
	decisionBy string,
	decisionReason string,
	decisionAt time.Time,
	outboxEvent *event.OutboxEvent,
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
			TableName: aws.String(s.tableName),
			Key: map[string]dynamodbtypes.AttributeValue{
				"PK": &dynamodbtypes.AttributeValueMemberS{Value: transformer.BuildCustomerPartitionKey(customerID)},
				"SK": &dynamodbtypes.AttributeValueMemberS{Value: transformer.BuildApplicationSortKey(applicationID)},
			},
			ConditionExpression:       expr.Condition(),
			UpdateExpression:          expr.Update(),
			ExpressionAttributeNames:  expr.Names(),
			ExpressionAttributeValues: expr.Values(),
		},
	}

	items := []dynamodbtypes.TransactWriteItem{updateApp}

	if outboxEvent != nil {
		outboxPut, err := outboxEvent.ToTransactWriteItem(s.outboxTableName)
		if err != nil {
			return fmt.Errorf("approve application %q: %w", applicationID, err)
		}
		items = append(items, outboxPut)
	}

	_, err = s.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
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
func (s *cardApplicationStore) RejectCardApplication(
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

	_, err = s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.tableName),
		Key: map[string]dynamodbtypes.AttributeValue{
			"PK": &dynamodbtypes.AttributeValueMemberS{Value: transformer.BuildCustomerPartitionKey(customerID)},
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: transformer.BuildApplicationSortKey(applicationID)},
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

func buildApproveUpdateExpression(
	approvedCreditLimit int64,
	decisionBy string,
	decisionReason string,
	now string,
) (expression.ConditionBuilder, expression.UpdateBuilder) {
	cond := expression.AttributeExists(expression.Name("PK")).
		And(expression.Name("Status").Equal(expression.Value(string(model.CardApplicationStatusUnderReview))))

	update := expression.Set(expression.Name("Status"), expression.Value(string(model.CardApplicationStatusApproved))).
		Set(
			expression.Name("GSI1PK"),
			expression.Value(transformer.BuildStatusGSIPartitionKey(model.CardApplicationStatusApproved)),
		).
		Set(expression.Name("ApprovedCreditLimit"), expression.Value(approvedCreditLimit)).
		Set(expression.Name("DecisionType"), expression.Value(string(model.DecisionTypeManual))).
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
		And(expression.Name("Status").Equal(expression.Value(string(model.CardApplicationStatusUnderReview))))

	update := expression.Set(expression.Name("Status"), expression.Value(string(model.CardApplicationStatusRejected))).
		Set(
			expression.Name("GSI1PK"),
			expression.Value(transformer.BuildStatusGSIPartitionKey(model.CardApplicationStatusRejected)),
		).
		Set(expression.Name("DecisionType"), expression.Value(string(model.DecisionTypeManual))).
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
