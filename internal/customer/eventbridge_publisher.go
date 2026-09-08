package customer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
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
	client EventBridgeClient
}

var _ EventPublisher = (*EventBridgePublisher)(nil)

// NewEventBridgeClient creates an AWS SDK v2 EventBridge client at application startup.
func NewEventBridgeClient(ctx context.Context, cfg config.EnvConfig) (*eventbridge.Client, error) {
	loadOptions := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(cfg.AwsRegion)}
	clientOptions := []func(*eventbridge.Options){}
	if cfg.AwsEndpoint != "" {
		loadOptions = append(loadOptions, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider("test", "test", ""),
		))
		clientOptions = append(clientOptions, func(options *eventbridge.Options) {
			options.BaseEndpoint = aws.String(cfg.AwsEndpoint)
		})
	}

	awsConfig, err := awsconfig.LoadDefaultConfig(ctx, loadOptions...)
	if err != nil {
		return nil, fmt.Errorf("load AWS config for EventBridge: %w", err)
	}
	return eventbridge.NewFromConfig(awsConfig, clientOptions...), nil
}

// NewEventBridgePublisher creates a CustomerRegistered EventBridge publisher.
func NewEventBridgePublisher(client EventBridgeClient) *EventBridgePublisher {
	return &EventBridgePublisher{client: client}
}

// PublishCustomerRegistered publishes one CustomerRegistered event.
func (publisher *EventBridgePublisher) PublishCustomerRegistered(
	ctx context.Context, event RegisteredEvent,
) error {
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
			EventBusName: aws.String(customerEventBusName),
			Source:       aws.String(customerEventSource),
			DetailType:   aws.String(customerRegisteredDetailType),
			Detail:       aws.String(string(detail)),
		}},
	})
	if err != nil {
		return publicationError(fmt.Errorf("put events: %w", err))
	}
	if output == nil {
		return publicationError(fmt.Errorf("put events returned nil output"))
	}
	if output.FailedEntryCount > 0 {
		return publicationError(failedEntryError(output.Entries))
	}
	for _, entry := range output.Entries {
		if aws.ToString(entry.ErrorCode) != "" || aws.ToString(entry.ErrorMessage) != "" {
			return publicationError(failedEntryError(output.Entries))
		}
	}
	return nil
}

func failedEntryError(entries []eventbridgetypes.PutEventsResultEntry) error {
	for _, entry := range entries {
		if code, message := aws.ToString(entry.ErrorCode), aws.ToString(entry.ErrorMessage); code != "" || message != "" {
			return fmt.Errorf("put events entry failed: error_code=%q error_message=%q", code, message)
		}
	}
	return fmt.Errorf("put events reported failed entries")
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
