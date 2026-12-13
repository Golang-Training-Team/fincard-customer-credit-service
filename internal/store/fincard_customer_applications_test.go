package store

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/transformer"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

const (
	storeTestTableName       = "customer-profiles-test"
	storeTestOutboxTableName = "customer-outbox-test"
)

func TestInMemoryCustomerProfileStoreContract(t *testing.T) {
	testCustomerProfileStoreContract(t, func() CustomerProfileStore {
		return &inMemoryCustomerProfileStore{profiles: make(map[string]model.Profile)}
	})
}

func testCustomerProfileStoreContract(t *testing.T, newStore func() CustomerProfileStore) {
	t.Helper()

	t.Run("create and get profile", func(t *testing.T) {
		s := newStore()
		profile := storeTestProfile("customer-1")

		if err := s.CreateCustomerProfile(context.Background(), profile); err != nil {
			t.Fatalf("CreateCustomerProfile() unexpected error: %v", err)
		}

		got, err := s.GetProfileByCustomerID(context.Background(), profile.CustomerID)
		if err != nil {
			t.Fatalf("GetProfileByCustomerID() unexpected error: %v", err)
		}
		if !reflect.DeepEqual(got, profile) {
			t.Fatalf("GetProfileByCustomerID() = %#v, want %#v", got, profile)
		}
	})

	t.Run("duplicate ID", func(t *testing.T) {
		s := newStore()
		profile := storeTestProfile("duplicate-customer")
		if err := s.CreateCustomerProfile(context.Background(), profile); err != nil {
			t.Fatalf("first CreateCustomerProfile() unexpected error: %v", err)
		}

		err := s.CreateCustomerProfile(context.Background(), profile)
		assertAPIError(t, err, apperrors.Conflict("Customer profile already exists"))
	})

	t.Run("missing ID", func(t *testing.T) {
		s := newStore()

		_, err := s.GetProfileByCustomerID(context.Background(), "missing-customer")
		assertAPIError(t, err, apperrors.NotFound("Customer profile not found"))
	})
}

type inMemoryCustomerProfileStore struct {
	profiles map[string]model.Profile
}

func (s *inMemoryCustomerProfileStore) CreateCustomerProfile(_ context.Context, profile model.Profile) error {
	if _, exists := s.profiles[profile.CustomerID]; exists {
		return apperrors.Conflict("Customer profile already exists")
	}
	s.profiles[profile.CustomerID] = profile
	return nil
}

func (s *inMemoryCustomerProfileStore) GetProfileByCustomerID(_ context.Context, customerID string) (model.Profile, error) {
	profile, exists := s.profiles[customerID]
	if !exists {
		return model.Profile{}, apperrors.NotFound("Customer profile not found")
	}
	return profile, nil
}

func (s *inMemoryCustomerProfileStore) UpdateProfileStatus(
	_ context.Context, customerID string, status model.ProfileStatus, updatedAt time.Time, _ *event.OutboxEvent,
) error {
	profile, exists := s.profiles[customerID]
	if !exists {
		return apperrors.NotFound("Customer profile not found")
	}
	if profile.Status != model.ProfileStatusPending {
		return apperrors.Conflict("Customer profile has already been reviewed")
	}
	profile.Status = status
	profile.UpdatedAt = updatedAt
	s.profiles[customerID] = profile
	return nil
}

func storeTestProfile(customerID string) model.Profile {
	return model.Profile{
		CustomerID:    customerID,
		FullName:      "Nguyễn Văn An",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		Status:        model.ProfileStatusPending,
		CreatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
	}
}

type mockCustomerProfileDBClient struct {
	putItem            func(context.Context, *dynamodb.PutItemInput) (*dynamodb.PutItemOutput, error)
	getItem            func(context.Context, *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error)
	updateItem         func(context.Context, *dynamodb.UpdateItemInput) (*dynamodb.UpdateItemOutput, error)
	transactWriteItems func(context.Context, *dynamodb.TransactWriteItemsInput) (*dynamodb.TransactWriteItemsOutput, error)
}

func (client *mockCustomerProfileDBClient) TransactWriteItems(
	ctx context.Context,
	input *dynamodb.TransactWriteItemsInput,
	_ ...func(*dynamodb.Options),
) (*dynamodb.TransactWriteItemsOutput, error) {
	if client.transactWriteItems == nil {
		return &dynamodb.TransactWriteItemsOutput{}, nil
	}
	return client.transactWriteItems(ctx, input)
}

func (client *mockCustomerProfileDBClient) UpdateItem(
	ctx context.Context,
	input *dynamodb.UpdateItemInput,
	_ ...func(*dynamodb.Options),
) (*dynamodb.UpdateItemOutput, error) {
	if client.updateItem == nil {
		return &dynamodb.UpdateItemOutput{}, nil
	}
	return client.updateItem(ctx, input)
}

func (client *mockCustomerProfileDBClient) PutItem(
	ctx context.Context,
	input *dynamodb.PutItemInput,
	_ ...func(*dynamodb.Options),
) (*dynamodb.PutItemOutput, error) {
	if client.putItem == nil {
		return &dynamodb.PutItemOutput{}, nil
	}
	return client.putItem(ctx, input)
}

func (client *mockCustomerProfileDBClient) GetItem(
	ctx context.Context,
	input *dynamodb.GetItemInput,
	_ ...func(*dynamodb.Options),
) (*dynamodb.GetItemOutput, error) {
	if client.getItem == nil {
		return &dynamodb.GetItemOutput{}, nil
	}
	return client.getItem(ctx, input)
}

func TestDynamoDBCustomerProfileStoreCreate(t *testing.T) {
	type contextKey string
	const requestKey contextKey = "request"

	profile := storeTestProfile("customer-1")
	ctx := context.WithValue(context.Background(), requestKey, "request-1")
	var capturedInput *dynamodb.PutItemInput
	client := &mockCustomerProfileDBClient{
		putItem: func(gotCtx context.Context, input *dynamodb.PutItemInput) (*dynamodb.PutItemOutput, error) {
			if got := gotCtx.Value(requestKey); got != "request-1" {
				t.Errorf("PutItem context value = %v, want request-1", got)
			}
			capturedInput = input
			return &dynamodb.PutItemOutput{}, nil
		},
	}

	s := NewCustomerProfileStore(client, storeTestTableName, storeTestOutboxTableName)
	if err := s.CreateCustomerProfile(ctx, profile); err != nil {
		t.Fatalf("CreateCustomerProfile() unexpected error: %v", err)
	}

	if capturedInput == nil {
		t.Fatal("Create() did not call PutItem")
	}
	if got := aws.ToString(capturedInput.TableName); got != storeTestTableName {
		t.Errorf("PutItem table name = %q, want %q", got, storeTestTableName)
	}
	if got := aws.ToString(capturedInput.ConditionExpression); got != "attribute_not_exists(PK)" {
		t.Errorf("PutItem condition = %q, want attribute_not_exists(PK)", got)
	}

	assertStoredProfileItem(t, capturedInput.Item, profile)
}

func TestDynamoDBCustomerProfileStoreCreateTranslatesConditionalFailure(t *testing.T) {
	client := &mockCustomerProfileDBClient{
		putItem: func(context.Context, *dynamodb.PutItemInput) (*dynamodb.PutItemOutput, error) {
			return nil, fmt.Errorf("wrapped SDK error: %w", &dynamodbtypes.ConditionalCheckFailedException{})
		},
	}

	err := NewCustomerProfileStore(client, storeTestTableName, storeTestOutboxTableName).
		CreateCustomerProfile(context.Background(), storeTestProfile("duplicate-customer"))

	assertAPIError(t, err, apperrors.Conflict("Customer profile already exists"))
}

func TestDynamoDBCustomerProfileStoreCreateTranslatesPersistenceFailure(t *testing.T) {
	upstreamErr := errors.New("DynamoDB unavailable")
	client := &mockCustomerProfileDBClient{
		putItem: func(context.Context, *dynamodb.PutItemInput) (*dynamodb.PutItemOutput, error) {
			return nil, upstreamErr
		},
	}

	err := NewCustomerProfileStore(client, storeTestTableName, storeTestOutboxTableName).
		CreateCustomerProfile(context.Background(), storeTestProfile("customer-1"))

	assertWrappedPersistenceError(t, err, upstreamErr)
}

func TestDynamoDBCustomerProfileStoreGetProfileByCustomerID(t *testing.T) {
	profile := storeTestProfile("customer-1")
	item, err := attributevalue.MarshalMap(transformer.CustomerProfileToItem(profile))
	if err != nil {
		t.Fatalf("MarshalMap() unexpected error: %v", err)
	}

	var capturedInput *dynamodb.GetItemInput
	client := &mockCustomerProfileDBClient{
		getItem: func(_ context.Context, input *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
			capturedInput = input
			return &dynamodb.GetItemOutput{Item: item}, nil
		},
	}

	got, err := NewCustomerProfileStore(client, storeTestTableName, storeTestOutboxTableName).
		GetProfileByCustomerID(context.Background(), profile.CustomerID)
	if err != nil {
		t.Fatalf("GetProfileByCustomerID() unexpected error: %v", err)
	}
	if !reflect.DeepEqual(got, profile) {
		t.Fatalf("GetProfileByCustomerID() = %#v, want %#v", got, profile)
	}

	assertGetItemInput(t, capturedInput, profile.CustomerID)
}

func TestDynamoDBCustomerProfileStoreGetProfileByCustomerIDNotFound(t *testing.T) {
	client := &mockCustomerProfileDBClient{
		getItem: func(context.Context, *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
			return &dynamodb.GetItemOutput{}, nil
		},
	}

	got, err := NewCustomerProfileStore(client, storeTestTableName, storeTestOutboxTableName).
		GetProfileByCustomerID(context.Background(), "missing-customer")

	assertAPIError(t, err, apperrors.NotFound("Customer profile not found"))
	if got != (model.Profile{}) {
		t.Fatalf("GetProfileByCustomerID() profile = %#v, want zero value", got)
	}
}

func TestDynamoDBCustomerProfileStoreGetProfileByCustomerIDTranslatesClientFailure(t *testing.T) {
	upstreamErr := errors.New("DynamoDB unavailable")
	client := &mockCustomerProfileDBClient{
		getItem: func(context.Context, *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
			return nil, upstreamErr
		},
	}

	got, err := NewCustomerProfileStore(client, storeTestTableName, storeTestOutboxTableName).
		GetProfileByCustomerID(context.Background(), "customer-1")

	assertWrappedPersistenceError(t, err, upstreamErr)
	if got != (model.Profile{}) {
		t.Fatalf("GetProfileByCustomerID() profile = %#v, want zero value", got)
	}
}

func TestDynamoDBCustomerProfileStoreGetProfileByCustomerIDRejectsInvalidAttributeType(t *testing.T) {
	item := marshalStoreTestItem(t, validCustomerProfileItem())
	item["MonthlyIncome"] = &dynamodbtypes.AttributeValueMemberS{Value: "not-a-number"}
	client := &mockCustomerProfileDBClient{
		getItem: func(context.Context, *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
			return &dynamodb.GetItemOutput{Item: item}, nil
		},
	}

	got, err := NewCustomerProfileStore(client, storeTestTableName, storeTestOutboxTableName).
		GetProfileByCustomerID(context.Background(), "usr_abc123xyz")

	assertUnexpectedPersistenceError(t, err)
	if got != (model.Profile{}) {
		t.Fatalf("GetProfileByCustomerID() profile = %#v, want zero value", got)
	}
}

func TestDynamoDBCustomerProfileStoreGetProfileByCustomerIDRejectsMalformedItem(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*model.CustomerProfileItem)
	}{
		{name: "partition key mismatch", mutate: func(item *model.CustomerProfileItem) {
			item.PK = "CUSTOMER#another-customer"
		}},
		{name: "invalid timestamp", mutate: func(item *model.CustomerProfileItem) {
			item.CreatedAt = "not-a-timestamp"
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := validCustomerProfileItem()
			tt.mutate(&item)
			client := &mockCustomerProfileDBClient{
				getItem: func(context.Context, *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
					return &dynamodb.GetItemOutput{Item: marshalStoreTestItem(t, item)}, nil
				},
			}

			got, err := NewCustomerProfileStore(client, storeTestTableName, storeTestOutboxTableName).
				GetProfileByCustomerID(context.Background(), "usr_abc123xyz")

			assertUnexpectedPersistenceError(t, err)
			if got != (model.Profile{}) {
				t.Fatalf("GetProfileByCustomerID() profile = %#v, want zero value", got)
			}
		})
	}
}

func validCustomerProfileItem() model.CustomerProfileItem {
	return model.CustomerProfileItem{
		PK:            "CUSTOMER#usr_abc123xyz",
		SK:            "PROFILE",
		CustomerID:    "usr_abc123xyz",
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		Status:        string(model.ProfileStatusPending),
		CreatedAt:     "2026-08-17T08:00:00.123456789Z",
		UpdatedAt:     "2026-08-18T08:30:00+07:00",
	}
}

func assertStoredProfileItem(t *testing.T, got map[string]dynamodbtypes.AttributeValue, profile model.Profile) {
	t.Helper()

	want, err := attributevalue.MarshalMap(transformer.CustomerProfileToItem(profile))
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

	assertStringAttribute(t, got, "PK", transformer.CustomerProfilePartitionKey(profile.CustomerID))
	assertStringAttribute(t, got, "SK", transformer.CustomerProfileSortKey)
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
	if got := aws.ToString(input.TableName); got != storeTestTableName {
		t.Errorf("GetItem table name = %q, want %q", got, storeTestTableName)
	}
	if len(input.Key) != 2 {
		t.Errorf("GetItem key has %d attributes, want exactly 2", len(input.Key))
	}
	assertStringAttribute(t, input.Key, "PK", transformer.CustomerProfilePartitionKey(customerID))
	assertStringAttribute(t, input.Key, "SK", transformer.CustomerProfileSortKey)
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

func marshalStoreTestItem(t *testing.T, item model.CustomerProfileItem) map[string]dynamodbtypes.AttributeValue {
	t.Helper()
	result, err := attributevalue.MarshalMap(item)
	if err != nil {
		t.Fatalf("MarshalMap() unexpected error: %v", err)
	}
	return result
}


func TestDynamoDBCustomerProfileStoreUpdateProfileStatusTransaction(t *testing.T) {
	updatedAt := time.Date(2026, time.September, 23, 10, 0, 0, 0, time.UTC)
	evt := profileReviewedStoreTestEvent()
	var captured *dynamodb.TransactWriteItemsInput
	client := &mockCustomerProfileDBClient{
		transactWriteItems: func(
			_ context.Context, input *dynamodb.TransactWriteItemsInput,
		) (*dynamodb.TransactWriteItemsOutput, error) {
			captured = input
			return &dynamodb.TransactWriteItemsOutput{}, nil
		},
	}

	err := NewCustomerProfileStore(
		client, storeTestTableName, storeTestOutboxTableName,
	).UpdateProfileStatus(
		context.Background(), "customer-1", model.ProfileStatusApproved, updatedAt, &evt,
	)
	if err != nil {
		t.Fatalf("UpdateProfileStatus() error = %v", err)
	}
	if captured == nil || len(captured.TransactItems) != 2 {
		t.Fatalf("transaction = %#v, want profile update and outbox put", captured)
	}

	update := captured.TransactItems[0].Update
	if update == nil || aws.ToString(update.TableName) != storeTestTableName {
		t.Fatalf("profile update = %#v", update)
	}
	assertStringAttribute(t, update.Key, "PK", transformer.CustomerProfilePartitionKey("customer-1"))
	assertStringAttribute(t, update.Key, "SK", transformer.CustomerProfileSortKey)
	conditionExpression := aws.ToString(update.ConditionExpression)
	if conditionExpression == "" || aws.ToString(update.UpdateExpression) == "" {
		t.Fatalf("profile update must include condition and update expressions: %#v", update)
	}
	if !strings.Contains(conditionExpression, "attribute_not_exists") {
		t.Fatalf("condition %q must accept a legacy missing status", conditionExpression)
	}
	wantValues := map[string]bool{
		string(model.ProfileStatusPending):  false,
		string(model.ProfileStatusApproved): false,
		updatedAt.Format(time.RFC3339Nano):  false,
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
	if put == nil || aws.ToString(put.TableName) != storeTestOutboxTableName {
		t.Fatalf("outbox put = %#v", put)
	}
	assertStringAttribute(t, put.Item, "PK", evt.ID)
	assertStringAttribute(t, put.Item, "SK", evt.SK)
	assertStringAttribute(t, put.Item, "Source", evt.Source)
	assertStringAttribute(t, put.Item, "DetailType", evt.DetailType)
	assertStringAttribute(t, put.Item, "Payload", evt.Payload)
}

func TestDynamoDBCustomerProfileStoreUpdateProfileStatusErrors(t *testing.T) {
	evt := profileReviewedStoreTestEvent()

	t.Run("conditional transaction failure", func(t *testing.T) {
		client := &mockCustomerProfileDBClient{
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
		err := NewCustomerProfileStore(
			client, storeTestTableName, storeTestOutboxTableName,
		).UpdateProfileStatus(
			context.Background(), "customer-1", model.ProfileStatusRejected, time.Now(), &evt,
		)
		assertAPIError(t, err, apperrors.Conflict("Customer profile has already been reviewed"))
	})

	t.Run("persistence failure", func(t *testing.T) {
		upstreamErr := errors.New("DynamoDB unavailable")
		client := &mockCustomerProfileDBClient{
			transactWriteItems: func(
				context.Context, *dynamodb.TransactWriteItemsInput,
			) (*dynamodb.TransactWriteItemsOutput, error) {
				return nil, upstreamErr
			},
		}
		err := NewCustomerProfileStore(
			client, storeTestTableName, storeTestOutboxTableName,
		).UpdateProfileStatus(
			context.Background(), "customer-1", model.ProfileStatusRejected, time.Now(), &evt,
		)
		assertWrappedPersistenceError(t, err, upstreamErr)
	})

	t.Run("missing outbox event", func(t *testing.T) {
		client := &mockCustomerProfileDBClient{}
		err := NewCustomerProfileStore(
			client, storeTestTableName, storeTestOutboxTableName,
		).UpdateProfileStatus(
			context.Background(), "customer-1", model.ProfileStatusApproved, time.Now(), nil,
		)
		if err == nil {
			t.Fatal("UpdateProfileStatus() error = nil, want required outbox event error")
		}
	})
}

func profileReviewedStoreTestEvent() event.OutboxEvent {
	return event.OutboxEvent{
		ID:         "EVENT#review-1",
		SK:         "EVENT#review-1",
		Source:     event.DefaultEventSource,
		DetailType: event.CustomerProfileReviewedDetailType,
		Payload:    `{"metadata":{"event_id":"review-1"},"data":{"customer_id":"customer-1"}}`,
		CreatedAt:  "2026-09-23T10:00:00Z",
	}
}

type mockCardApplicationDBClient struct {
	putItemErr    error
	getItemOutput *dynamodb.GetItemOutput
	getItemErr    error
	updateItemErr error
	queryOutput   *dynamodb.QueryOutput
	queryErr      error
	queryParams   *dynamodb.QueryInput
	transactErr   error
}

func (m *mockCardApplicationDBClient) PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	return &dynamodb.PutItemOutput{}, m.putItemErr
}
func (m *mockCardApplicationDBClient) GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	return m.getItemOutput, m.getItemErr
}
func (m *mockCardApplicationDBClient) Query(ctx context.Context, params *dynamodb.QueryInput, optFns ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error) {
	m.queryParams = params
	return m.queryOutput, m.queryErr
}
func (m *mockCardApplicationDBClient) UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	return &dynamodb.UpdateItemOutput{}, m.updateItemErr
}
func (m *mockCardApplicationDBClient) TransactWriteItems(ctx context.Context, params *dynamodb.TransactWriteItemsInput, optFns ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
	if m.transactErr != nil {
		return nil, m.transactErr
	}
	return &dynamodb.TransactWriteItemsOutput{}, nil
}

func TestCardApplicationStore_CreateCardApplication(t *testing.T) {
	app := &model.CardApplication{
		ID:         "app-1",
		CustomerID: "cust-1",
		Status:     model.CardApplicationStatusUnderReview,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	t.Run("success", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")
		err := s.CreateCardApplication(context.Background(), app, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("conditional check failed", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{
			transactErr: &dynamodbtypes.TransactionCanceledException{
				CancellationReasons: []dynamodbtypes.CancellationReason{
					{Code: aws.String("ConditionalCheckFailed")},
				},
			},
		}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")
		err := s.CreateCardApplication(context.Background(), app, nil)
		if err == nil {
			t.Fatalf("Expected conflict error")
		}
	})
}

func TestCardApplicationStore_GetCardApplicationByID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		nowStr := time.Now().UTC().Format(time.RFC3339)
		mockClient := &mockCardApplicationDBClient{
			getItemOutput: &dynamodb.GetItemOutput{
				Item: map[string]dynamodbtypes.AttributeValue{
					"PK":         &dynamodbtypes.AttributeValueMemberS{Value: "CUSTOMER#cust-1"},
					"SK":         &dynamodbtypes.AttributeValueMemberS{Value: "APPLICATION#app-1"},
					"ID":         &dynamodbtypes.AttributeValueMemberS{Value: "app-1"},
					"CustomerID": &dynamodbtypes.AttributeValueMemberS{Value: "cust-1"},
					"Status":     &dynamodbtypes.AttributeValueMemberS{Value: "UNDER_REVIEW"},
					"CreatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
					"UpdatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
				},
			},
		}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")

		app, err := s.GetCardApplicationByID(context.Background(), "app-1", "cust-1")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if app.ID != "app-1" {
			t.Errorf("Expected app-1, got %v", app.ID)
		}
	})

	t.Run("not found", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{
			getItemOutput: &dynamodb.GetItemOutput{
				Item: map[string]dynamodbtypes.AttributeValue{},
			},
		}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")

		_, err := s.GetCardApplicationByID(context.Background(), "app-1", "cust-1")
		if err == nil {
			t.Fatalf("Expected not found error")
		}
	})
}

func TestCardApplicationStore_ListCardApplicationsByCustomer(t *testing.T) {
	nowStr := time.Now().UTC().Format(time.RFC3339)
	nextKey := map[string]dynamodbtypes.AttributeValue{
		"PK": &dynamodbtypes.AttributeValueMemberS{Value: "CUSTOMER#cust-1"},
		"SK": &dynamodbtypes.AttributeValueMemberS{Value: "APPLICATION#app-1"},
	}

	t.Run("success without cursor", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{
			queryOutput: &dynamodb.QueryOutput{
				Items: []map[string]dynamodbtypes.AttributeValue{
					{
						"PK":         &dynamodbtypes.AttributeValueMemberS{Value: "CUSTOMER#cust-1"},
						"SK":         &dynamodbtypes.AttributeValueMemberS{Value: "APPLICATION#app-1"},
						"ID":         &dynamodbtypes.AttributeValueMemberS{Value: "app-1"},
						"CustomerID": &dynamodbtypes.AttributeValueMemberS{Value: "cust-1"},
						"Status":     &dynamodbtypes.AttributeValueMemberS{Value: "UNDER_REVIEW"},
						"CreatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
						"UpdatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
					},
				},
				LastEvaluatedKey: nextKey,
			},
		}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")

		apps, cursor, err := s.ListCardApplicationsByCustomer(context.Background(), "cust-1", 10, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps) != 1 {
			t.Fatalf("Expected 1 app, got %v", len(apps))
		}
		if cursor == nil || cursor["SK"].(*dynamodbtypes.AttributeValueMemberS).Value != "APPLICATION#app-1" {
			t.Errorf("Expected next cursor, got %v", cursor)
		}
		if mockClient.queryParams == nil || mockClient.queryParams.Limit == nil || *mockClient.queryParams.Limit != 10 {
			t.Errorf("Expected query Limit 10, got %v", mockClient.queryParams.Limit)
		}
	})

	t.Run("success with cursor and default limit", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{
			queryOutput: &dynamodb.QueryOutput{
				Items:            nil,
				LastEvaluatedKey: nil,
			},
		}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")

		apps, cursor, err := s.ListCardApplicationsByCustomer(context.Background(), "cust-1", 0, nextKey)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps) != 0 {
			t.Fatalf("Expected 0 apps, got %v", len(apps))
		}
		if cursor != nil {
			t.Errorf("Expected nil cursor, got %v", cursor)
		}
		if mockClient.queryParams.ExclusiveStartKey == nil {
			t.Errorf("Expected ExclusiveStartKey to be set")
		}
		if *mockClient.queryParams.Limit != int32(10) {
			t.Errorf("Expected default limit %d, got %v", int32(10), mockClient.queryParams.Limit)
		}
	})

	t.Run("success with limit exceeding max capped to 20", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{
			queryOutput: &dynamodb.QueryOutput{
				Items:            nil,
				LastEvaluatedKey: nil,
			},
		}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")

		_, _, err := s.ListCardApplicationsByCustomer(context.Background(), "cust-1", 100, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if mockClient.queryParams == nil || mockClient.queryParams.Limit == nil || *mockClient.queryParams.Limit != int32(20) {
			t.Errorf("Expected query Limit %d, got %v", int32(20), mockClient.queryParams.Limit)
		}
	})
}

func TestCardApplicationStore_ListCardApplicationsByStatus(t *testing.T) {
	nowStr := time.Now().UTC().Format(time.RFC3339)
	nextKey := map[string]dynamodbtypes.AttributeValue{
		"GSI1PK": &dynamodbtypes.AttributeValueMemberS{Value: "STATUS#UNDER_REVIEW"},
		"GSI1SK": &dynamodbtypes.AttributeValueMemberS{Value: "CREATED_AT#" + nowStr},
	}

	t.Run("success with limit exceeding max capped to 20", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{
			queryOutput: &dynamodb.QueryOutput{
				Items: []map[string]dynamodbtypes.AttributeValue{
					{
						"PK":         &dynamodbtypes.AttributeValueMemberS{Value: "CUSTOMER#cust-1"},
						"SK":         &dynamodbtypes.AttributeValueMemberS{Value: "APPLICATION#app-1"},
						"ID":         &dynamodbtypes.AttributeValueMemberS{Value: "app-1"},
						"CustomerID": &dynamodbtypes.AttributeValueMemberS{Value: "cust-1"},
						"Status":     &dynamodbtypes.AttributeValueMemberS{Value: "UNDER_REVIEW"},
						"CreatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
						"UpdatedAt":  &dynamodbtypes.AttributeValueMemberS{Value: nowStr},
					},
				},
				LastEvaluatedKey: nextKey,
			},
		}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")

		apps, cursor, err := s.ListCardApplicationsByStatus(context.Background(), model.CardApplicationStatusUnderReview, 25, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(apps) != 1 {
			t.Fatalf("Expected 1 app, got %v", len(apps))
		}
		if cursor == nil {
			t.Fatal("Expected cursor, got nil")
		}
		if mockClient.queryParams == nil || mockClient.queryParams.Limit == nil || *mockClient.queryParams.Limit != int32(20) {
			t.Errorf("Expected query Limit %d, got %v", int32(20), mockClient.queryParams.Limit)
		}
	})
}

func TestCardApplicationStore_ApproveRejectCardApplication(t *testing.T) {
	now := time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC)

	t.Run("approve success", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")

		err := s.ApproveCardApplication(context.Background(), "cust-1", "app-1", 50000000, "officer-1", "looks good", now, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("approve conflict", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{
			transactErr: &dynamodbtypes.TransactionCanceledException{
				CancellationReasons: []dynamodbtypes.CancellationReason{
					{Code: aws.String("ConditionalCheckFailed")},
				},
			},
		}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")

		err := s.ApproveCardApplication(context.Background(), "cust-1", "app-1", 50000000, "officer-1", "looks good", now, nil)
		if err == nil {
			t.Fatalf("Expected conflict error")
		}
	})

	t.Run("reject success", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")

		err := s.RejectCardApplication(context.Background(), "cust-1", "app-1", "officer-1", "poor credit", now)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
	})

	t.Run("reject conflict", func(t *testing.T) {
		mockClient := &mockCardApplicationDBClient{
			updateItemErr: &dynamodbtypes.ConditionalCheckFailedException{},
		}
		s := NewCardApplicationStore(mockClient, "test-table", "outbox-table")

		err := s.RejectCardApplication(context.Background(), "cust-1", "app-1", "officer-1", "poor credit", now)
		if err == nil {
			t.Fatalf("Expected conflict error")
		}
	})
}
