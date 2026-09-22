package customer

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge"
	eventbridgetypes "github.com/aws/aws-sdk-go-v2/service/eventbridge/types"
)

type stubEventBridgeClient struct {
	input *eventbridge.PutEventsInput
	out   *eventbridge.PutEventsOutput
	err   error
	calls int
}

func (client *stubEventBridgeClient) PutEvents(
	_ context.Context, input *eventbridge.PutEventsInput, _ ...func(*eventbridge.Options),
) (*eventbridge.PutEventsOutput, error) {
	client.calls++
	client.input = input
	return client.out, client.err
}

const testEventBusName = "fincard-event-bus-test"

func TestEventBridgePublisherPublishesCustomerRegisteredEnvelopeAndDetail(t *testing.T) {
	client := &stubEventBridgeClient{out: &eventbridge.PutEventsOutput{}}
	publisher := NewEventBridgePublisher(client, testEventBusName)
	event := publisherTestEvent()

	if err := publisher.PublishCustomerRegistered(context.Background(), event); err != nil {
		t.Fatalf("PublishCustomerRegistered() error = %v", err)
	}
	if client.calls != 1 {
		t.Fatalf("PutEvents calls = %d, want 1", client.calls)
	}
	if client.input == nil || len(client.input.Entries) != 1 {
		t.Fatalf("PutEvents input = %#v, want one entry", client.input)
	}
	entry := client.input.Entries[0]
	if aws.ToString(entry.EventBusName) != testEventBusName {
		t.Fatalf("EventBusName = %q, want %q", aws.ToString(entry.EventBusName), testEventBusName)
	}
	if aws.ToString(entry.Source) != customerEventSource {
		t.Fatalf("Source = %q, want %q", aws.ToString(entry.Source), customerEventSource)
	}
	if aws.ToString(entry.Source) != "fincard.customer-credit" {
		t.Fatalf("Source = %q, want the standardized domain value %q",
			aws.ToString(entry.Source), "fincard.customer-credit")
	}
	if aws.ToString(entry.DetailType) != customerRegisteredDetailType {
		t.Fatalf("DetailType = %q, want %q", aws.ToString(entry.DetailType), customerRegisteredDetailType)
	}

	var detail map[string]any
	if err := json.Unmarshal([]byte(aws.ToString(entry.Detail)), &detail); err != nil {
		t.Fatalf("unmarshal Detail: %v", err)
	}
	want := map[string]any{
		"metadata": map[string]any{
			"event_id": event.Metadata.EventID, "correlation_id": event.Metadata.CorrelationID,
			"timestamp": "2026-09-03T02:30:00Z", "version": "1.0",
			"source_service": "fincard.customer-credit",
		},
		"data": map[string]any{
			"customer_id": event.Data.CustomerID, "full_name": event.Data.FullName,
			"phone_number": event.Data.PhoneNumber, "national_id": event.Data.NationalID,
			"date_of_birth": event.Data.DateOfBirth, "monthly_income": float64(event.Data.MonthlyIncome),
			"email": event.Data.Email, "created_at": "2026-09-03T02:29:59Z",
		},
	}
	if !reflect.DeepEqual(detail, want) {
		t.Fatalf("Detail = %#v, want %#v", detail, want)
	}
}

func TestEventBridgePublisherHandlesPublicationFailures(t *testing.T) {
	sdkErr := errors.New("sdk failure")
	tests := []struct {
		name string
		out  *eventbridge.PutEventsOutput
		err  error
	}{
		{name: "SDK error", err: sdkErr},
		{name: "nil output"},
		{name: "failed entry count", out: &eventbridge.PutEventsOutput{FailedEntryCount: 1}},
		{name: "entry error", out: &eventbridge.PutEventsOutput{Entries: []eventbridgetypes.PutEventsResultEntry{{
			ErrorCode: aws.String("InternalFailure"), ErrorMessage: aws.String("service unavailable"),
		}}}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &stubEventBridgeClient{out: test.out, err: test.err}
			publisher := NewEventBridgePublisher(client, testEventBusName)
			err := publisher.PublishCustomerRegistered(context.Background(), publisherTestEvent())
			if err == nil {
				t.Fatal("PublishCustomerRegistered() error = nil, want publication failure")
			}
			if test.err != nil && !errors.Is(err, test.err) {
				t.Fatalf("PublishCustomerRegistered() error = %v, want wrapped %v", err, test.err)
			}
			if client.calls != 1 {
				t.Fatalf("PutEvents calls = %d, want 1", client.calls)
			}
			if busName := aws.ToString(client.input.Entries[0].EventBusName); busName != testEventBusName {
				t.Fatalf("EventBusName = %q, want %q even on failure", busName, testEventBusName)
			}
		})
	}
}

func TestEventBridgePublisherFailureErrorExcludesSensitiveEventData(t *testing.T) {
	client := &stubEventBridgeClient{err: errors.New("service unavailable")}
	event := publisherTestEvent()
	err := NewEventBridgePublisher(client, testEventBusName).PublishCustomerRegistered(context.Background(), event)
	if err == nil {
		t.Fatal("PublishCustomerRegistered() error = nil, want publication failure")
	}

	errorText := err.Error()
	for _, safeValue := range []string{customerRegisteredDetailType} {
		if !strings.Contains(errorText, safeValue) {
			t.Errorf("error missing safe operational value %q: %s", safeValue, errorText)
		}
	}
	for _, sensitiveValue := range []string{
		event.Data.FullName, event.Data.PhoneNumber, event.Data.NationalID, event.Data.DateOfBirth,
		event.Data.Email, "25000000",
	} {
		if strings.Contains(errorText, sensitiveValue) {
			t.Errorf("error contains sensitive value %q: %s", sensitiveValue, errorText)
		}
	}
}

func TestEventBridgePublisherRejectsEmptyEventBusName(t *testing.T) {
	client := &stubEventBridgeClient{out: &eventbridge.PutEventsOutput{}}
	publisher := NewEventBridgePublisher(client, "")

	err := publisher.PublishCustomerRegistered(context.Background(), publisherTestEvent())
	if err == nil {
		t.Fatal("PublishCustomerRegistered() error = nil, want failure for empty bus name")
	}
	if client.calls != 0 {
		t.Fatalf("PutEvents calls = %d, want 0 because the bus name must be rejected first",
			client.calls)
	}
}

func publisherTestEvent() RegisteredEvent {
	return RegisteredEvent{
		Metadata: RegisteredMetadata{
			EventID: "c4b8e21a-9f4a-4a8b-821b-6f8a3c202609", CorrelationID: "correlation-1",
			Timestamp: time.Date(2026, time.September, 3, 9, 30, 0, 123, time.FixedZone("ICT", 7*60*60)),
			Version:   customerRegisteredVersion, SourceService: customerEventSource,
		},
		Data: RegisteredData{
			CustomerID: "cust_01HX98Z2Y", FullName: "Nguyen Van A", PhoneNumber: "+84901234567",
			NationalID: "079199001234", DateOfBirth: "1995-05-20", MonthlyIncome: 25_000_000,
			Email:     "user@example.com",
			CreatedAt: time.Date(2026, time.September, 3, 9, 29, 59, 456, time.FixedZone("ICT", 7*60*60)),
		},
	}
}
