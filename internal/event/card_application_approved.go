package event

import (
	"context"
	"fmt"
	"time"

	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/google/uuid"
)

const (
	// CardApplicationApprovedDetailType is the EventBridge detail-type for approved card applications.
	CardApplicationApprovedDetailType = "CardApplicationApproved"
	// CardApplicationApprovedVersion is the schema version for CardApplicationApproved events.
	CardApplicationApprovedVersion = "1.0"
)

// CardApplicationApprovedEvent describes an application that was approved.
type CardApplicationApprovedEvent struct {
	Metadata CardApplicationApprovedMetadata
	Data     CardApplicationApprovedData
}

// CardApplicationApprovedMetadata contains identifiers used to trace and version the event.
type CardApplicationApprovedMetadata struct {
	EventID       string
	CorrelationID string
	Timestamp     time.Time
	Version       string
	SourceService string
}

// CardApplicationApprovedData contains the approved application data carried by the event.
type CardApplicationApprovedData struct {
	CustomerID          string
	ApplicationID       string
	ApprovedCreditLimit int64
	MonthlyIncome       int64
	Score               int
	DecisionAt          time.Time
}

// NewCardApplicationApprovedOutboxEvent builds an OutboxEvent for an approved card application.
func NewCardApplicationApprovedOutboxEvent(
	ctx context.Context,
	customerID, applicationID string,
	approvedCreditLimit, monthlyIncome int64,
	score int,
	decisionAt, timestamp time.Time,
) (*OutboxEvent, error) {
	correlationID, ok := logger.CorrelationIDFromContext(ctx)
	if !ok || correlationID == "" {
		correlationID = uuid.NewString()
	}

	approvedEvent := CardApplicationApprovedEvent{
		Metadata: CardApplicationApprovedMetadata{
			EventID:       uuid.NewString(),
			CorrelationID: correlationID,
			Timestamp:     timestamp.UTC(),
			Version:       CardApplicationApprovedVersion,
			SourceService: DefaultEventSource,
		},
		Data: CardApplicationApprovedData{
			CustomerID:          customerID,
			ApplicationID:       applicationID,
			ApprovedCreditLimit: approvedCreditLimit,
			MonthlyIncome:       monthlyIncome,
			Score:               score,
			DecisionAt:          decisionAt,
		},
	}

	outboxEvt, err := NewOutboxEvent(DefaultEventSource, CardApplicationApprovedDetailType, approvedEvent)
	if err != nil {
		return nil, fmt.Errorf("create outbox event for card application approved: %w", err)
	}

	return &outboxEvt, nil
}
