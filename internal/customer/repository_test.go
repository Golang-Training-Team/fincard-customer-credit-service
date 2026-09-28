package customer

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/outbox"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

const repositoryTestTableName = "customer-profiles-test"
const repositoryTestOutboxTableName = "customer-outbox-test"

func TestInMemoryProfileRepositoryContract(t *testing.T) {
	testProfileRepositoryContract(t, func() ProfileRepository {
		return &inMemoryProfileRepository{profiles: make(map[string]Profile)}
	})
}

func testProfileRepositoryContract(t *testing.T, newRepository func() ProfileRepository) {
	t.Helper()

	t.Run("create and get profile", func(t *testing.T) {
		repository := newRepository()
		profile := repositoryTestProfile("customer-1")

		if err := repository.CreateCustomerProfile(context.Background(), profile); err != nil {
			t.Fatalf("CreateCustomerProfile() unexpected error: %v", err)
		}

		got, err := repository.GetProfileByCustomerID(context.Background(), profile.CustomerID)
		if err != nil {
			t.Fatalf("GetProfileByCustomerID() unexpected error: %v", err)
		}
		if !reflect.DeepEqual(got, profile) {
			t.Fatalf("GetProfileByCustomerID() = %#v, want %#v", got, profile)
		}
	})

	t.Run("duplicate ID", func(t *testing.T) {
		repository := newRepository()
		profile := repositoryTestProfile("duplicate-customer")
		if err := repository.CreateCustomerProfile(context.Background(), profile); err != nil {
			t.Fatalf("first CreateCustomerProfile() unexpected error: %v", err)
		}

		err := repository.CreateCustomerProfile(context.Background(), profile)
		assertAPIError(t, err, apperrors.Conflict("Customer profile already exists"))
	})

	t.Run("missing ID", func(t *testing.T) {
		repository := newRepository()

		_, err := repository.GetProfileByCustomerID(context.Background(), "missing-customer")
		assertAPIError(t, err, apperrors.NotFound("Customer profile not found"))
	})
}

type inMemoryProfileRepository struct {
	profiles map[string]Profile
}

func (repository *inMemoryProfileRepository) CreateCustomerProfile(_ context.Context, profile Profile) error {
	if _, exists := repository.profiles[profile.CustomerID]; exists {
		return apperrors.Conflict("Customer profile already exists")
	}
	repository.profiles[profile.CustomerID] = profile
	return nil
}

func (repository *inMemoryProfileRepository) GetProfileByCustomerID(_ context.Context, customerID string) (Profile, error) {
	profile, exists := repository.profiles[customerID]
	if !exists {
		return Profile{}, apperrors.NotFound("Customer profile not found")
	}
	return profile, nil
}

func (repository *inMemoryProfileRepository) UpdateProfileStatus(
	_ context.Context, customerID string, status ProfileStatus, updatedAt time.Time, _ *outbox.Event,
) error {
	profile, exists := repository.profiles[customerID]
	if !exists {
		return apperrors.NotFound("Customer profile not found")
	}
	if profile.Status != ProfileStatusPending {
		return apperrors.Conflict("Customer profile has already been reviewed")
	}
	profile.Status = status
	profile.UpdatedAt = updatedAt
	repository.profiles[customerID] = profile
	return nil
}

func repositoryTestProfile(customerID string) Profile {
	return Profile{
		CustomerID:    customerID,
		FullName:      "Nguyễn Văn An",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		Status:        ProfileStatusPending,
		CreatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
	}
}

type mockDynamoDBClient struct {
	putItem            func(context.Context, *dynamodb.PutItemInput) (*dynamodb.PutItemOutput, error)
	getItem            func(context.Context, *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error)
	updateItem         func(context.Context, *dynamodb.UpdateItemInput) (*dynamodb.UpdateItemOutput, error)
	transactWriteItems func(context.Context, *dynamodb.TransactWriteItemsInput) (*dynamodb.TransactWriteItemsOutput, error)
}

func (client *mockDynamoDBClient) TransactWriteItems(
	ctx context.Context,
	input *dynamodb.TransactWriteItemsInput,
	_ ...func(*dynamodb.Options),
) (*dynamodb.TransactWriteItemsOutput, error) {
	if client.transactWriteItems == nil {
		return &dynamodb.TransactWriteItemsOutput{}, nil
	}
	return client.transactWriteItems(ctx, input)
}

func (client *mockDynamoDBClient) UpdateItem(
	ctx context.Context,
	input *dynamodb.UpdateItemInput,
	_ ...func(*dynamodb.Options),
) (*dynamodb.UpdateItemOutput, error) {
	if client.updateItem == nil {
		return &dynamodb.UpdateItemOutput{}, nil
	}
	return client.updateItem(ctx, input)
}

func (client *mockDynamoDBClient) PutItem(
	ctx context.Context,
	input *dynamodb.PutItemInput,
	_ ...func(*dynamodb.Options),
) (*dynamodb.PutItemOutput, error) {
	if client.putItem == nil {
		return &dynamodb.PutItemOutput{}, nil
	}
	return client.putItem(ctx, input)
}

func (client *mockDynamoDBClient) GetItem(
	ctx context.Context,
	input *dynamodb.GetItemInput,
	_ ...func(*dynamodb.Options),
) (*dynamodb.GetItemOutput, error) {
	if client.getItem == nil {
		return &dynamodb.GetItemOutput{}, nil
	}
	return client.getItem(ctx, input)
}

func TestDynamoDBProfileRepositoryCreate(t *testing.T) {
	type contextKey string
	const requestKey contextKey = "request"

	profile := repositoryTestProfile("customer-1")
	ctx := context.WithValue(context.Background(), requestKey, "request-1")
	var capturedInput *dynamodb.PutItemInput
	client := &mockDynamoDBClient{
		putItem: func(gotCtx context.Context, input *dynamodb.PutItemInput) (*dynamodb.PutItemOutput, error) {
			if got := gotCtx.Value(requestKey); got != "request-1" {
				t.Errorf("PutItem context value = %v, want request-1", got)
			}
			capturedInput = input
			return &dynamodb.PutItemOutput{}, nil
		},
	}

	repository := NewDynamoDBProfileRepository(client, repositoryTestTableName, repositoryTestOutboxTableName)
	if err := repository.CreateCustomerProfile(ctx, profile); err != nil {
		t.Fatalf("CreateCustomerProfile() unexpected error: %v", err)
	}

	if capturedInput == nil {
		t.Fatal("Create() did not call PutItem")
	}
	if got := aws.ToString(capturedInput.TableName); got != repositoryTestTableName {
		t.Errorf("PutItem table name = %q, want %q", got, repositoryTestTableName)
	}
	if got := aws.ToString(capturedInput.ConditionExpression); got != "attribute_not_exists(PK)" {
		t.Errorf("PutItem condition = %q, want attribute_not_exists(PK)", got)
	}

	assertStoredProfileItem(t, capturedInput.Item, profile)
}

func TestDynamoDBProfileRepositoryCreateTranslatesConditionalFailure(t *testing.T) {
	client := &mockDynamoDBClient{
		putItem: func(context.Context, *dynamodb.PutItemInput) (*dynamodb.PutItemOutput, error) {
			return nil, fmt.Errorf("wrapped SDK error: %w", &dynamodbtypes.ConditionalCheckFailedException{})
		},
	}

	err := NewDynamoDBProfileRepository(client, repositoryTestTableName, repositoryTestOutboxTableName).
		CreateCustomerProfile(context.Background(), repositoryTestProfile("duplicate-customer"))

	assertAPIError(t, err, apperrors.Conflict("Customer profile already exists"))
}

func TestDynamoDBProfileRepositoryCreateTranslatesPersistenceFailure(t *testing.T) {
	upstreamErr := errors.New("DynamoDB unavailable")
	client := &mockDynamoDBClient{
		putItem: func(context.Context, *dynamodb.PutItemInput) (*dynamodb.PutItemOutput, error) {
			return nil, upstreamErr
		},
	}

	err := NewDynamoDBProfileRepository(client, repositoryTestTableName, repositoryTestOutboxTableName).
		CreateCustomerProfile(context.Background(), repositoryTestProfile("customer-1"))

	assertWrappedPersistenceError(t, err, upstreamErr)
}

func TestDynamoDBProfileRepositoryGetProfileByCustomerID(t *testing.T) {
	profile := repositoryTestProfile("customer-1")
	item, err := attributevalue.MarshalMap(profileToItem(profile))
	if err != nil {
		t.Fatalf("MarshalMap() unexpected error: %v", err)
	}

	var capturedInput *dynamodb.GetItemInput
	client := &mockDynamoDBClient{
		getItem: func(_ context.Context, input *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
			capturedInput = input
			return &dynamodb.GetItemOutput{Item: item}, nil
		},
	}

	got, err := NewDynamoDBProfileRepository(client, repositoryTestTableName, repositoryTestOutboxTableName).
		GetProfileByCustomerID(context.Background(), profile.CustomerID)
	if err != nil {
		t.Fatalf("GetProfileByCustomerID() unexpected error: %v", err)
	}
	if !reflect.DeepEqual(got, profile) {
		t.Fatalf("GetProfileByCustomerID() = %#v, want %#v", got, profile)
	}

	assertGetItemInput(t, capturedInput, profile.CustomerID)
}

func TestDynamoDBProfileRepositoryGetProfileByCustomerIDNotFound(t *testing.T) {
	client := &mockDynamoDBClient{
		getItem: func(context.Context, *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
			return &dynamodb.GetItemOutput{}, nil
		},
	}

	got, err := NewDynamoDBProfileRepository(client, repositoryTestTableName, repositoryTestOutboxTableName).
		GetProfileByCustomerID(context.Background(), "missing-customer")

	assertAPIError(t, err, apperrors.NotFound("Customer profile not found"))
	if got != (Profile{}) {
		t.Fatalf("GetProfileByCustomerID() profile = %#v, want zero value", got)
	}
}

func TestDynamoDBProfileRepositoryGetProfileByCustomerIDTranslatesClientFailure(t *testing.T) {
	upstreamErr := errors.New("DynamoDB unavailable")
	client := &mockDynamoDBClient{
		getItem: func(context.Context, *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
			return nil, upstreamErr
		},
	}

	got, err := NewDynamoDBProfileRepository(client, repositoryTestTableName, repositoryTestOutboxTableName).
		GetProfileByCustomerID(context.Background(), "customer-1")

	assertWrappedPersistenceError(t, err, upstreamErr)
	if got != (Profile{}) {
		t.Fatalf("GetProfileByCustomerID() profile = %#v, want zero value", got)
	}
}

func TestDynamoDBProfileRepositoryGetProfileByCustomerIDRejectsInvalidAttributeType(t *testing.T) {
	item := marshalRepositoryTestItem(t, validCustomerProfileItem())
	item["MonthlyIncome"] = &dynamodbtypes.AttributeValueMemberS{Value: "not-a-number"}
	client := &mockDynamoDBClient{
		getItem: func(context.Context, *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
			return &dynamodb.GetItemOutput{Item: item}, nil
		},
	}

	got, err := NewDynamoDBProfileRepository(client, repositoryTestTableName, repositoryTestOutboxTableName).
		GetProfileByCustomerID(context.Background(), "usr_abc123xyz")

	assertUnexpectedPersistenceError(t, err)
	if got != (Profile{}) {
		t.Fatalf("GetProfileByCustomerID() profile = %#v, want zero value", got)
	}
}

func TestDynamoDBProfileRepositoryGetProfileByCustomerIDRejectsMalformedItem(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*customerProfileItem)
	}{
		{name: "partition key mismatch", mutate: func(item *customerProfileItem) {
			item.PK = "CUSTOMER#another-customer"
		}},
		{name: "invalid timestamp", mutate: func(item *customerProfileItem) {
			item.CreatedAt = "not-a-timestamp"
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := validCustomerProfileItem()
			tt.mutate(&item)
			client := &mockDynamoDBClient{
				getItem: func(context.Context, *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
					return &dynamodb.GetItemOutput{Item: marshalRepositoryTestItem(t, item)}, nil
				},
			}

			got, err := NewDynamoDBProfileRepository(client, repositoryTestTableName, repositoryTestOutboxTableName).
				GetProfileByCustomerID(context.Background(), "usr_abc123xyz")

			assertUnexpectedPersistenceError(t, err)
			if got != (Profile{}) {
				t.Fatalf("GetProfileByCustomerID() profile = %#v, want zero value", got)
			}
		})
	}
}

func assertStoredProfileItem(t *testing.T, got map[string]dynamodbtypes.AttributeValue, profile Profile) {
	t.Helper()

	want, err := attributevalue.MarshalMap(profileToItem(profile))
	if err != nil {
		t.Fatalf("MarshalMap() unexpected error: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("PutItem item = %#v, want %#v", got, want)
	}
	if len(got) != 11 {
		t.Errorf("PutItem wrote %d attributes, want exactly 11", len(got))
	}
	if _, exists := got["GSI1PK"]; exists {
		t.Error("PutItem item must not contain GSI1PK")
	}
	if _, exists := got["GSI1SK"]; exists {
		t.Error("PutItem item must not contain GSI1SK")
	}

	assertStringAttribute(t, got, "PK", customerProfilePartitionKey(profile.CustomerID))
	assertStringAttribute(t, got, "SK", customerProfileSortKey)
	assertStringAttribute(t, got, "Status", string(profile.Status))
	assertStringAttribute(t, got, "CreatedAt", profile.CreatedAt.UTC().Format(time.RFC3339Nano))
	assertStringAttribute(t, got, "UpdatedAt", profile.UpdatedAt.UTC().Format(time.RFC3339Nano))
	income, ok := got["MonthlyIncome"].(*dynamodbtypes.AttributeValueMemberN)
	if !ok || income.Value != "15000000" {
		t.Errorf("MonthlyIncome = %#v, want DynamoDB number 15000000", got["MonthlyIncome"])
	}
}

func assertStringAttribute(t *testing.T, item map[string]dynamodbtypes.AttributeValue, name, want string) {
	t.Helper()
	value, ok := item[name].(*dynamodbtypes.AttributeValueMemberS)
	if !ok || value.Value != want {
		t.Errorf("%s = %#v, want DynamoDB string %q", name, item[name], want)
	}
}

func assertGetItemInput(t *testing.T, input *dynamodb.GetItemInput, customerID string) {
	t.Helper()
	if input == nil {
		t.Fatal("GetProfileByCustomerID() did not call GetItem")
	}
	if got := aws.ToString(input.TableName); got != repositoryTestTableName {
		t.Errorf("GetItem table name = %q, want %q", got, repositoryTestTableName)
	}
	if len(input.Key) != 2 {
		t.Errorf("GetItem key has %d attributes, want exactly 2", len(input.Key))
	}
	assertStringAttribute(t, input.Key, "PK", customerProfilePartitionKey(customerID))
	assertStringAttribute(t, input.Key, "SK", customerProfileSortKey)
}

func assertWrappedPersistenceError(t *testing.T, err, cause error) {
	t.Helper()
	assertUnexpectedPersistenceError(t, err)
	if !errors.Is(err, cause) {
		t.Fatalf("error = %v, want preserved cause %v", err, cause)
	}
}

func assertUnexpectedPersistenceError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("error = nil, want unexpected persistence error")
	}

	var apiErr *apperrors.ErrorResponse
	if errors.As(err, &apiErr) {
		t.Fatalf("error = %v, unexpected API error %#v", err, apiErr)
	}
}

func assertAPIError(t *testing.T, err error, want *apperrors.ErrorResponse) {
	t.Helper()

	got, ok := err.(*apperrors.ErrorResponse)
	if !ok {
		t.Fatalf("error = %v, want *errors.ErrorResponse", err)
	}
	if got.HTTPStatus != want.HTTPStatus || got.Code != want.Code || got.Message != want.Message {
		t.Fatalf("API error = %#v, want %#v", got, want)
	}
}

func marshalRepositoryTestItem(t *testing.T, item customerProfileItem) map[string]dynamodbtypes.AttributeValue {
	t.Helper()
	result, err := attributevalue.MarshalMap(item)
	if err != nil {
		t.Fatalf("MarshalMap() unexpected error: %v", err)
	}
	return result
}
