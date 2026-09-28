package customer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	sharedeventbridge "github.com/Golang-Training-Team/fincard-customer-credit-service/internal/eventbridge"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge"
	eventbridgetypes "github.com/aws/aws-sdk-go-v2/service/eventbridge/types"
)

// EventBridgeClient contains the EventBridge operation required by the publisher.
type EventBridgeClient interface {
	PutEvents(
		ctx context.Context, params *eventbridge.PutEventsInput, optFns ...func(*eventbridge.Options),
	) (*eventbridge.PutEventsOutput, error)
}

// EventBridgePublisher publishes customer events through Amazon EventBridge.
type EventBridgePublisher struct {
	client  EventBridgeClient
	busName string
}

var _ EventPublisher = (*EventBridgePublisher)(nil)

// NewEventBridgePublisher creates a CustomerRegistered EventBridge publisher on the
// named event bus.
func NewEventBridgePublisher(client EventBridgeClient, busName string) *EventBridgePublisher {
	return &EventBridgePublisher{client: client, busName: busName}
}

// PublishCustomerRegistered publishes one CustomerRegistered event.
func (publisher *EventBridgePublisher) PublishCustomerRegistered(
	ctx context.Context, event RegisteredEvent,
) error {
	// An empty bus name would silently target the default bus, which fincard-infra does not
	// provision; fail here rather than publish to a bus no consumer or audit rule is attached to.
	if publisher.busName == "" {
		return publicationError(errors.New("event bus name is not configured"))
	}

	detail, err := json.Marshal(customerRegisteredDetail{
		Metadata: customerRegisteredDetailMetadata{
			EventID: event.Metadata.EventID, CorrelationID: event.Metadata.CorrelationID,
			Timestamp: event.Metadata.Timestamp.UTC().Format(time.RFC3339), Version: event.Metadata.Version,
			SourceService: event.Metadata.SourceService,
		},
		Data: customerRegisteredDetailData{
			CustomerID: event.Data.CustomerID, FullName: event.Data.FullName, PhoneNumber: event.Data.PhoneNumber,
			NationalID: event.Data.NationalID, DateOfBirth: event.Data.DateOfBirth,
			MonthlyIncome: event.Data.MonthlyIncome, Email: event.Data.Email,
			CreatedAt: event.Data.CreatedAt.UTC().Format(time.RFC3339),
		},
	})
	if err != nil {
		return publicationError(fmt.Errorf("marshal event detail: %w", err))
	}

	output, err := publisher.client.PutEvents(ctx, &eventbridge.PutEventsInput{
		Entries: []eventbridgetypes.PutEventsRequestEntry{{
			EventBusName: aws.String(publisher.busName),
			Source:       aws.String(customerEventSource),
			DetailType:   aws.String(customerRegisteredDetailType),
			Detail:       aws.String(string(detail)),
		}},
	})
	if err != nil {
		return publicationError(fmt.Errorf("put events: %w", err))
	}
	if err := sharedeventbridge.CheckPutEventsOutput(output); err != nil {
		return publicationError(err)
	}
	return nil
}

func publicationError(err error) error {
	return fmt.Errorf("publish %s: %w", customerRegisteredDetailType, err)
}

type customerRegisteredDetail struct {
	Metadata customerRegisteredDetailMetadata `json:"metadata"`
	Data     customerRegisteredDetailData     `json:"data"`
}

type customerRegisteredDetailMetadata struct {
	EventID       string `json:"event_id"`
	CorrelationID string `json:"correlation_id"`
	Timestamp     string `json:"timestamp"`
	Version       string `json:"version"`
	SourceService string `json:"source_service"`
}

type customerRegisteredDetailData struct {
	CustomerID    string `json:"customer_id"`
	FullName      string `json:"full_name"`
	PhoneNumber   string `json:"phone_number"`
	NationalID    string `json:"national_id"`
	DateOfBirth   string `json:"date_of_birth"`
	MonthlyIncome int64  `json:"monthly_income"`
	Email         string `json:"email"`
	CreatedAt     string `json:"created_at"`
}
