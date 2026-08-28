package cardapplication

import (
	"context"
	"errors"
	"fmt"
	"time"

	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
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

	ListCardApplications(
		ctx context.Context,
		limit int,
		cursor map[string]dynamodbtypes.AttributeValue,
	) ([]CardApplication, map[string]dynamodbtypes.AttributeValue, error)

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
		approvedCreditLimit int64,
		decisionBy string,
		decisionReason string,
	) error
}

// Repository stores card applications in a DynamoDB single table.
type repository struct {
	client    *dynamodb.Client
	tableName string
}

// NewRepository creates a DynamoDB-backed card application repository.
func NewRepository(
	client *dynamodb.Client,
	tableName string,
) *repository {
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

	_, err = r.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(r.tableName),
		Item:                item,
		ConditionExpression: aws.String("attribute_not_exists(PK) AND attribute_not_exists(SK)"),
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

// ListCardApplications queries card applications by status using GSI1, returning a page of results.
// cursor is the exclusive start key from the previous page; pass nil for the first page.
// Returns the next cursor (nil when there are no more pages).
func (r *repository) ListCardApplications(
	ctx context.Context,
	status Status,
	limit int,
	cursor map[string]dynamodbtypes.AttributeValue,
) ([]CardApplication, map[string]dynamodbtypes.AttributeValue, error) {
	queryInput := &dynamodb.QueryInput{
		TableName:              aws.String(r.tableName),
		IndexName:              aws.String("GSI1"),
		KeyConditionExpression: aws.String("GSI1PK = :gsi1pk"),
		ExpressionAttributeValues: map[string]dynamodbtypes.AttributeValue{
			":gsi1pk": &dynamodbtypes.AttributeValueMemberS{
				Value: BuildStatusGSIPartitionKey(status),
			},
		},
		Limit:             aws.Int32(int32(limit)),
		ExclusiveStartKey: cursor,
		ScanIndexForward:  aws.Bool(false), // newest first
	}

	output, err := r.client.Query(ctx, queryInput)
	if err != nil {
		return nil, nil, fmt.Errorf("list application %q: query GSI1: %w", string(status), err)
	}

	applications := make([]CardApplication, 0, len(output.Items))
	for _, rawItem := range output.Items {
		var item CardApplicationItem
		if err := attributevalue.UnmarshalMap(rawItem, &item); err != nil {
			return nil, nil, fmt.Errorf("list application %q: unmarshal item: %w", string(status), err)
		}

		app, err := CardItemToCardApplication(item)
		if err != nil {
			return nil, nil, fmt.Errorf("list application %q: map item: %w", string(status), err)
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
) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)

	approvedCreditLimitAV, err := attributevalue.Marshal(approvedCreditLimit)
	if err != nil {
		return fmt.Errorf("approve application %q: marshal approved credit limit: %w", applicationID, err)
	}

	_, err = r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]dynamodbtypes.AttributeValue{
			"PK": &dynamodbtypes.AttributeValueMemberS{Value: BuildCustomerPartitionKey(customerID)},
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: BuildApplicationSortKey(applicationID)},
		},
		ConditionExpression: aws.String("attribute_exists(PK) AND #status = :under_review"),
		UpdateExpression: aws.String(
			"SET #status = :approved, " +
				"GSI1PK = :gsi1pk, " +
				"ApprovedCreditLimit = :approvedCreditLimit, " +
				"DecisionType = :decisionType, " +
				"DecisionBy = :decisionBy, " +
				"DecisionReason = :decisionReason, " +
				"DecisionAt = :decisionAt, " +
				"UpdatedAt = :updatedAt",
		),
		ExpressionAttributeNames: map[string]string{
			"#status": "Status",
		},
		ExpressionAttributeValues: map[string]dynamodbtypes.AttributeValue{
			":under_review":        &dynamodbtypes.AttributeValueMemberS{Value: string(StatusUnderReview)},
			":approved":            &dynamodbtypes.AttributeValueMemberS{Value: string(StatusApproved)},
			":gsi1pk":              &dynamodbtypes.AttributeValueMemberS{Value: BuildStatusGSIPartitionKey(StatusApproved)},
			":approvedCreditLimit": approvedCreditLimitAV,
			":decisionType":        &dynamodbtypes.AttributeValueMemberS{Value: string(DecisionTypeManual)},
			":decisionBy":          &dynamodbtypes.AttributeValueMemberS{Value: decisionBy},
			":decisionReason":      &dynamodbtypes.AttributeValueMemberS{Value: decisionReason},
			":decisionAt":          &dynamodbtypes.AttributeValueMemberS{Value: now},
			":updatedAt":           &dynamodbtypes.AttributeValueMemberS{Value: now},
		},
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
	approvedCreditLimit int64,
	decisionBy string,
	decisionReason string,
) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)

	_, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]dynamodbtypes.AttributeValue{
			"PK": &dynamodbtypes.AttributeValueMemberS{Value: BuildCustomerPartitionKey(customerID)},
			"SK": &dynamodbtypes.AttributeValueMemberS{Value: BuildApplicationSortKey(applicationID)},
		},
		ConditionExpression: aws.String("attribute_exists(PK) AND #status = :under_review"),
		UpdateExpression: aws.String(
			"SET #status = :rejected, " +
				"GSI1PK = :gsi1pk, " +
				"DecisionType = :decisionType, " +
				"DecisionBy = :decisionBy, " +
				"DecisionReason = :decisionReason, " +
				"DecisionAt = :decisionAt, " +
				"UpdatedAt = :updatedAt",
		),
		ExpressionAttributeNames: map[string]string{
			"#status": "Status",
		},
		ExpressionAttributeValues: map[string]dynamodbtypes.AttributeValue{
			":under_review":   &dynamodbtypes.AttributeValueMemberS{Value: string(StatusUnderReview)},
			":rejected":       &dynamodbtypes.AttributeValueMemberS{Value: string(StatusRejected)},
			":gsi1pk":         &dynamodbtypes.AttributeValueMemberS{Value: BuildStatusGSIPartitionKey(StatusRejected)},
			":decisionType":   &dynamodbtypes.AttributeValueMemberS{Value: string(DecisionTypeManual)},
			":decisionBy":     &dynamodbtypes.AttributeValueMemberS{Value: decisionBy},
			":decisionReason": &dynamodbtypes.AttributeValueMemberS{Value: decisionReason},
			":decisionAt":     &dynamodbtypes.AttributeValueMemberS{Value: now},
			":updatedAt":      &dynamodbtypes.AttributeValueMemberS{Value: now},
		},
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
