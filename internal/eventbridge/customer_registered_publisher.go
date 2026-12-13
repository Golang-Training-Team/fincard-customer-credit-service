package eventbridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge"
	eventbridgetypes "github.com/aws/aws-sdk-go-v2/service/eventbridge/types"
)

// Client contains the EventBridge operation required by publishers.
type Client interface {
	PutEvents(
		ctx context.Context, params *eventbridge.PutEventsInput, optFns ...func(*eventbridge.Options),
	) (*eventbridge.PutEventsOutput, error)
}

// CustomerRegisteredPublisher publishes CustomerRegistered events through Amazon EventBridge.
type CustomerRegisteredPublisher struct {
	client  Client
	busName string
}

// NewCustomerRegisteredPublisher creates a CustomerRegistered EventBridge publisher on the
// named event bus.
func NewCustomerRegisteredPublisher(client Client, busName string) *CustomerRegisteredPublisher {
	return &CustomerRegisteredPublisher{client: client, busName: busName}
}

// PublishCustomerRegistered publishes one CustomerRegistered event.
func (publisher *CustomerRegisteredPublisher) PublishCustomerRegistered(
	ctx context.Context, evt event.CustomerRegisteredEvent,
) error {
	// An empty bus name would silently target the default bus, which fincard-infra does not
	// provision; fail here rather than publish to a bus no consumer or audit rule is attached to.
	if publisher.busName == "" {
		return publicationError(errors.New("event bus name is not configured"))
	}

	detail, err := json.Marshal(customerRegisteredDetail{
		Metadata: customerRegisteredDetailMetadata{
			EventID: evt.Metadata.EventID, CorrelationID: evt.Metadata.CorrelationID,
			Timestamp: evt.Metadata.Timestamp.UTC().Format(time.RFC3339), Version: evt.Metadata.Version,
			SourceService: evt.Metadata.SourceService,
		},
		Data: customerRegisteredDetailData{
			CustomerID: evt.Data.CustomerID, FullName: evt.Data.FullName, PhoneNumber: evt.Data.PhoneNumber,
			NationalID: evt.Data.NationalID, DateOfBirth: evt.Data.DateOfBirth,
			MonthlyIncome: evt.Data.MonthlyIncome, Email: evt.Data.Email,
			CreatedAt: evt.Data.CreatedAt.UTC().Format(time.RFC3339),
		},
	})
	if err != nil {
		return publicationError(fmt.Errorf("marshal event detail: %w", err))
	}

	output, err := publisher.client.PutEvents(ctx, &eventbridge.PutEventsInput{
		Entries: []eventbridgetypes.PutEventsRequestEntry{{
			EventBusName: aws.String(publisher.busName),
			Source:       aws.String(event.DefaultEventSource),
			DetailType:   aws.String(event.CustomerRegisteredDetailType),
			Detail:       aws.String(string(detail)),
		}},
	})
	if err != nil {
		return publicationError(fmt.Errorf("put events: %w", err))
	}
	if err := CheckPutEventsOutput(output); err != nil {
		return publicationError(err)
	}
	return nil
}

func publicationError(err error) error {
	return fmt.Errorf("publish %s: %w", event.CustomerRegisteredDetailType, err)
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
