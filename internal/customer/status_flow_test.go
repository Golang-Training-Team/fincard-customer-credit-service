package customer

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func TestDynamoDBProfileRepositoryUpdateProfileStatus(t *testing.T) {
	want := repositoryTestProfile("customer-1")
	want.Status = ProfileStatusApproved
	want.UpdatedAt = time.Date(2026, time.September, 23, 10, 0, 0, 0, time.UTC)
	item, err := attributevalue.MarshalMap(profileToItem(want))
	if err != nil {
		t.Fatalf("MarshalMap() error = %v", err)
	}

	var captured *dynamodb.UpdateItemInput
	client := &mockDynamoDBClient{updateItem: func(_ context.Context, input *dynamodb.UpdateItemInput) (*dynamodb.UpdateItemOutput, error) {
		captured = input
		return &dynamodb.UpdateItemOutput{Attributes: item}, nil
	}}

	got, err := NewDynamoDBProfileRepository(client, repositoryTestTableName).UpdateProfileStatus(
		context.Background(), want.CustomerID, ProfileStatusApproved, want.UpdatedAt,
	)
	if err != nil {
		t.Fatalf("UpdateProfileStatus() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("UpdateProfileStatus() = %#v, want %#v", got, want)
	}
	if aws.ToString(captured.TableName) != repositoryTestTableName || captured.ReturnValues != dynamodbtypes.ReturnValueAllNew {
		t.Fatalf("UpdateItem input = %#v", captured)
	}
	assertStringAttribute(t, captured.Key, "PK", customerProfilePartitionKey(want.CustomerID))
	assertStringAttribute(t, captured.Key, "SK", customerProfileSortKey)
	if aws.ToString(captured.ConditionExpression) == "" || aws.ToString(captured.UpdateExpression) == "" {
		t.Fatalf("UpdateItem must include condition and update expressions: %#v", captured)
	}
}

func TestDynamoDBProfileRepositoryUpdateProfileStatusErrors(t *testing.T) {
	t.Run("conditional failure", func(t *testing.T) {
		client := &mockDynamoDBClient{updateItem: func(context.Context, *dynamodb.UpdateItemInput) (*dynamodb.UpdateItemOutput, error) {
			return nil, &dynamodbtypes.ConditionalCheckFailedException{}
		}}
		_, err := NewDynamoDBProfileRepository(client, repositoryTestTableName).UpdateProfileStatus(
			context.Background(), "customer-1", ProfileStatusRejected, time.Now(),
		)
		assertAPIError(t, err, apperrors.Conflict("Customer profile has already been reviewed"))
	})

	t.Run("persistence failure", func(t *testing.T) {
		upstreamErr := errors.New("DynamoDB unavailable")
		client := &mockDynamoDBClient{updateItem: func(context.Context, *dynamodb.UpdateItemInput) (*dynamodb.UpdateItemOutput, error) {
			return nil, upstreamErr
		}}
		_, err := NewDynamoDBProfileRepository(client, repositoryTestTableName).UpdateProfileStatus(
			context.Background(), "customer-1", ProfileStatusRejected, time.Now(),
		)
		assertWrappedPersistenceError(t, err, upstreamErr)
	})

	t.Run("malformed returned item", func(t *testing.T) {
		client := &mockDynamoDBClient{updateItem: func(context.Context, *dynamodb.UpdateItemInput) (*dynamodb.UpdateItemOutput, error) {
			return &dynamodb.UpdateItemOutput{Attributes: map[string]dynamodbtypes.AttributeValue{
				"MonthlyIncome": &dynamodbtypes.AttributeValueMemberS{Value: "invalid"},
			}}, nil
		}}
		_, err := NewDynamoDBProfileRepository(client, repositoryTestTableName).UpdateProfileStatus(
			context.Background(), "customer-1", ProfileStatusApproved, time.Now(),
		)
		assertUnexpectedPersistenceError(t, err)
	})
}
