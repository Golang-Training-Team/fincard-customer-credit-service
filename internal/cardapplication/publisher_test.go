package cardapplication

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

func TestEventBridgePublisherPublishesCardApplicationApprovedEnvelopeAndDetail(t *testing.T) {
	client := &stubEventBridgeClient{out: &eventbridge.PutEventsOutput{}}
	publisher := NewEventBridgePublisher(client)
	event := publisherTestEvent()

	if err := publisher.PublishCardApplicationApproved(context.Background(), event); err != nil {
		t.Fatalf("PublishCardApplicationApproved() error = %v", err)
	}
	if client.calls != 1 {
		t.Fatalf("PutEvents calls = %d, want 1", client.calls)
	}
	if client.input == nil || len(client.input.Entries) != 1 {
		t.Fatalf("PutEvents input = %#v, want one entry", client.input)
	}
	entry := client.input.Entries[0]
	if aws.ToString(entry.EventBusName) != cardApplicationEventBusName ||
		aws.ToString(entry.Source) != cardApplicationEventSource ||
		aws.ToString(entry.DetailType) != cardApplicationApprovedDetailType {
		t.Fatalf("unexpected EventBridge envelope: %#v", entry)
	}

	var detail map[string]any
	if err := json.Unmarshal([]byte(aws.ToString(entry.Detail)), &detail); err != nil {
		t.Fatalf("unmarshal Detail: %v", err)
	}
	want := map[string]any{
		"metadata": map[string]any{
			"event_id": event.Metadata.EventID, "correlation_id": event.Metadata.CorrelationID,
			"timestamp": "2026-09-03T02:30:00Z", "version": "1.0",
			"source_service": "fincard-customer-credit-service",
		},
		"data": map[string]any{
			"customer_id": event.Data.CustomerID, "application_id": event.Data.ApplicationID,
			"approved_credit_limit": float64(event.Data.ApprovedCreditLimit), "monthly_income": float64(event.Data.MonthlyIncome),
			"score": float64(event.Data.Score), "decision_at": "2026-09-03T02:29:59Z",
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
			err := NewEventBridgePublisher(client).PublishCardApplicationApproved(context.Background(), publisherTestEvent())
			if err == nil {
				t.Fatal("PublishCardApplicationApproved() error = nil, want publication failure")
			}
			if test.err != nil && !errors.Is(err, test.err) {
				t.Fatalf("PublishCardApplicationApproved() error = %v, want wrapped %v", err, test.err)
			}
			if client.calls != 1 {
				t.Fatalf("PutEvents calls = %d, want 1", client.calls)
			}
		})
	}
}

func TestEventBridgePublisherFailureErrorExcludesSensitiveEventData(t *testing.T) {
	client := &stubEventBridgeClient{err: errors.New("service unavailable")}
	event := publisherTestEvent()
	err := NewEventBridgePublisher(client).PublishCardApplicationApproved(context.Background(), event)
	if err == nil {
		t.Fatal("PublishCardApplicationApproved() error = nil, want publication failure")
	}

	errorText := err.Error()
	for _, safeValue := range []string{cardApplicationApprovedDetailType} {
		if !strings.Contains(errorText, safeValue) {
			t.Errorf("error missing safe operational value %q: %s", safeValue, errorText)
		}
	}
	for _, sensitiveValue := range []string{
		event.Data.CustomerID, "15000000",
	} {
		if strings.Contains(errorText, sensitiveValue) {
			t.Errorf("error contains sensitive value %q: %s", sensitiveValue, errorText)
		}
	}
}

func publisherTestEvent() CardApplicationApprovedEvent {
	return CardApplicationApprovedEvent{
		Metadata: CardApplicationApprovedMetadata{
			EventID: "c4b8e21a-9f4a-4a8b-821b-6f8a3c202609", CorrelationID: "app-12345",
			Timestamp: time.Date(2026, time.September, 3, 9, 30, 0, 123, time.FixedZone("ICT", 7*60*60)),
			Version:   cardApplicationApprovedVersion, SourceService: cardApplicationEventSource,
		},
		Data: CardApplicationApprovedData{
			CustomerID: "cust_01HX98Z2Y", ApplicationID: "app-12345", ApprovedCreditLimit: 45_000_000,
			MonthlyIncome: 15_000_000, Score: 720,
			DecisionAt: time.Date(2026, time.September, 3, 9, 29, 59, 456, time.FixedZone("ICT", 7*60*60)),
		},
	}
}
