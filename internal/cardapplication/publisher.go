package cardapplication

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	sharedeventbridge "github.com/Golang-Training-Team/fincard-customer-credit-service/internal/eventbridge"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge"
	eventbridgetypes "github.com/aws/aws-sdk-go-v2/service/eventbridge/types"
)

type cardApplicationApprovedDetail struct {
	Metadata cardApplicationApprovedDetailMetadata `json:"metadata"`
	Data     cardApplicationApprovedDetailData     `json:"data"`
}

type cardApplicationApprovedDetailMetadata struct {
	EventID       string `json:"event_id"`
	CorrelationID string `json:"correlation_id"`
	Timestamp     string `json:"timestamp"`
	Version       string `json:"version"`
	SourceService string `json:"source_service"`
}

type cardApplicationApprovedDetailData struct {
	CustomerID          string `json:"customer_id"`
	ApplicationID       string `json:"application_id"`
	ApprovedCreditLimit int64  `json:"approved_credit_limit"`
	MonthlyIncome       int64  `json:"monthly_income"`
	Score               int    `json:"score"`
	DecisionAt          string `json:"decision_at"`
}

// EventBridgeClient contains the EventBridge operation required by the publisher.
type EventBridgeClient interface {
	PutEvents(
		ctx context.Context, params *eventbridge.PutEventsInput, optFns ...func(*eventbridge.Options),
	) (*eventbridge.PutEventsOutput, error)
}

// EventBridgePublisher publishes card application events through Amazon EventBridge.
type EventBridgePublisher struct {
	client EventBridgeClient
}

var _ EventPublisher = (*EventBridgePublisher)(nil)

// NewEventBridgePublisher creates a CardApplication EventBridge publisher.
func NewEventBridgePublisher(client EventBridgeClient) *EventBridgePublisher {
	return &EventBridgePublisher{client: client}
}

// PublishCardApplicationApproved publishes one CardApplicationApproved event.
func (publisher *EventBridgePublisher) PublishCardApplicationApproved(
	ctx context.Context, event CardApplicationApprovedEvent,
) error {
	detail, err := json.Marshal(cardApplicationApprovedDetail{
		Metadata: cardApplicationApprovedDetailMetadata{
			EventID: event.Metadata.EventID, CorrelationID: event.Metadata.CorrelationID,
			Timestamp: event.Metadata.Timestamp.UTC().Format(time.RFC3339), Version: event.Metadata.Version,
			SourceService: event.Metadata.SourceService,
		},
		Data: cardApplicationApprovedDetailData{
			CustomerID: event.Data.CustomerID, ApplicationID: event.Data.ApplicationID,
			ApprovedCreditLimit: event.Data.ApprovedCreditLimit, MonthlyIncome: event.Data.MonthlyIncome,
			Score: event.Data.Score, DecisionAt: event.Data.DecisionAt.UTC().Format(time.RFC3339),
		},
	})
	if err != nil {
		return wrapPublishError(fmt.Errorf("marshal event detail: %w", err))
	}

	output, err := publisher.client.PutEvents(ctx, &eventbridge.PutEventsInput{
		Entries: []eventbridgetypes.PutEventsRequestEntry{{
			EventBusName: aws.String(cardApplicationEventBusName),
			Source:       aws.String(cardApplicationEventSource),
			DetailType:   aws.String(cardApplicationApprovedDetailType),
			Detail:       aws.String(string(detail)),
		}},
	})
	if err != nil {
		return wrapPublishError(fmt.Errorf("put events: %w", err))
	}
	if err := sharedeventbridge.CheckPutEventsOutput(output); err != nil {
		return wrapPublishError(err)
	}
	return nil
}

func wrapPublishError(err error) error {
	return fmt.Errorf("error on publish %s: %w", cardApplicationApprovedDetailType, err)
}
