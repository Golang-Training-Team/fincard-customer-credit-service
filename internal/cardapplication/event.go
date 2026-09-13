package cardapplication

import (
	"context"
	"time"
)

const (
	cardApplicationEventBusName       = "default"
	cardApplicationEventSource        = "fincard-customer-credit-service"
	cardApplicationApprovedDetailType = "CardApplicationApproved"
	cardApplicationApprovedVersion    = "1.0"
)

// CardApplicationApprovedEvent describes an application that was automatically approved.
//
//nolint:revive // user prefers explicit naming despite stuttering
type CardApplicationApprovedEvent struct {
	Metadata CardApplicationApprovedMetadata
	Data     CardApplicationApprovedData
}

// CardApplicationApprovedMetadata contains identifiers used to trace and version the event.
//
//nolint:revive // user prefers explicit naming despite stuttering
type CardApplicationApprovedMetadata struct {
	EventID       string
	CorrelationID string
	Timestamp     time.Time
	Version       string
	SourceService string
}

// CardApplicationApprovedData contains the approved application data carried by the event.
//
//nolint:revive // user prefers explicit naming despite stuttering
type CardApplicationApprovedData struct {
	CustomerID          string
	ApplicationID       string
	ApprovedCreditLimit int64
	MonthlyIncome       int64
	Score               int
	DecisionAt          time.Time
}

// EventPublisher publishes card application domain events.
type EventPublisher interface {
	PublishCardApplicationApproved(ctx context.Context, event CardApplicationApprovedEvent) error
}
