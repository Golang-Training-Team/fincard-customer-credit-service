package customer

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/outbox"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func TestDynamoDBProfileRepositoryUpdateProfileStatusTransaction(t *testing.T) {
	updatedAt := time.Date(2026, time.September, 23, 10, 0, 0, 0, time.UTC)
	event := profileReviewedRepositoryTestEvent()
	var captured *dynamodb.TransactWriteItemsInput
	client := &mockDynamoDBClient{
		transactWriteItems: func(
			_ context.Context, input *dynamodb.TransactWriteItemsInput,
		) (*dynamodb.TransactWriteItemsOutput, error) {
			captured = input
			return &dynamodb.TransactWriteItemsOutput{}, nil
		},
	}

	err := NewDynamoDBProfileRepository(
		client, repositoryTestTableName, repositoryTestOutboxTableName,
	).UpdateProfileStatus(
		context.Background(), "customer-1", ProfileStatusApproved, updatedAt, &event,
	)
	if err != nil {
		t.Fatalf("UpdateProfileStatus() error = %v", err)
	}
	if captured == nil || len(captured.TransactItems) != 2 {
		t.Fatalf("transaction = %#v, want profile update and outbox put", captured)
	}

	update := captured.TransactItems[0].Update
	if update == nil || aws.ToString(update.TableName) != repositoryTestTableName {
		t.Fatalf("profile update = %#v", update)
	}
	assertStringAttribute(t, update.Key, "PK", customerProfilePartitionKey("customer-1"))
	assertStringAttribute(t, update.Key, "SK", customerProfileSortKey)
	conditionExpression := aws.ToString(update.ConditionExpression)
	if conditionExpression == "" || aws.ToString(update.UpdateExpression) == "" {
		t.Fatalf("profile update must include condition and update expressions: %#v", update)
	}
	if !strings.Contains(conditionExpression, "attribute_not_exists") {
		t.Fatalf("condition %q must accept a legacy missing status", conditionExpression)
	}
	wantValues := map[string]bool{
		string(ProfileStatusPending):       false,
		string(ProfileStatusApproved):      false,
		updatedAt.Format(time.RFC3339Nano): false,
	}
	for _, value := range update.ExpressionAttributeValues {
		if stringValue, ok := value.(*dynamodbtypes.AttributeValueMemberS); ok {
			if _, wanted := wantValues[stringValue.Value]; wanted {
				wantValues[stringValue.Value] = true
			}
		}
	}
	for value, found := range wantValues {
		if !found {
			t.Errorf("profile update expression is missing value %q", value)
		}
	}

	put := captured.TransactItems[1].Put
	if put == nil || aws.ToString(put.TableName) != repositoryTestOutboxTableName {
		t.Fatalf("outbox put = %#v", put)
	}
	assertStringAttribute(t, put.Item, "PK", event.ID)
	assertStringAttribute(t, put.Item, "SK", event.SK)
	assertStringAttribute(t, put.Item, "Source", event.Source)
	assertStringAttribute(t, put.Item, "DetailType", event.DetailType)
	assertStringAttribute(t, put.Item, "Payload", event.Payload)
}

func TestDynamoDBProfileRepositoryUpdateProfileStatusErrors(t *testing.T) {
	event := profileReviewedRepositoryTestEvent()

	t.Run("conditional transaction failure", func(t *testing.T) {
		client := &mockDynamoDBClient{
			transactWriteItems: func(
				context.Context, *dynamodb.TransactWriteItemsInput,
			) (*dynamodb.TransactWriteItemsOutput, error) {
				return nil, &dynamodbtypes.TransactionCanceledException{
					CancellationReasons: []dynamodbtypes.CancellationReason{{
						Code: aws.String("ConditionalCheckFailed"),
					}},
				}
			},
		}
		err := NewDynamoDBProfileRepository(
			client, repositoryTestTableName, repositoryTestOutboxTableName,
		).UpdateProfileStatus(
			context.Background(), "customer-1", ProfileStatusRejected, time.Now(), &event,
		)
		assertAPIError(t, err, apperrors.Conflict("Customer profile has already been reviewed"))
	})

	t.Run("persistence failure", func(t *testing.T) {
		upstreamErr := errors.New("DynamoDB unavailable")
		client := &mockDynamoDBClient{
			transactWriteItems: func(
				context.Context, *dynamodb.TransactWriteItemsInput,
			) (*dynamodb.TransactWriteItemsOutput, error) {
				return nil, upstreamErr
			},
		}
		err := NewDynamoDBProfileRepository(
			client, repositoryTestTableName, repositoryTestOutboxTableName,
		).UpdateProfileStatus(
			context.Background(), "customer-1", ProfileStatusRejected, time.Now(), &event,
		)
		assertWrappedPersistenceError(t, err, upstreamErr)
	})

	t.Run("missing outbox event", func(t *testing.T) {
		client := &mockDynamoDBClient{}
		err := NewDynamoDBProfileRepository(
			client, repositoryTestTableName, repositoryTestOutboxTableName,
		).UpdateProfileStatus(
			context.Background(), "customer-1", ProfileStatusApproved, time.Now(), nil,
		)
		if err == nil {
			t.Fatal("UpdateProfileStatus() error = nil, want required outbox event error")
		}
	})
}

func profileReviewedRepositoryTestEvent() outbox.Event {
	return outbox.Event{
		ID:         "EVENT#review-1",
		SK:         "EVENT#review-1",
		Source:     customerEventSource,
		DetailType: customerProfileReviewedDetailType,
		Payload:    `{"metadata":{"event_id":"review-1"},"data":{"customer_id":"customer-1"}}`,
		CreatedAt:  "2026-09-23T10:00:00Z",
	}
}
