package cardapplication

import (
	"time"
)

const (
	// cardApplicationEventSource is the standardized domain event source shared by every
	// event this service publishes, including the outbox records drained by the pipe.
	cardApplicationEventSource        = "fincard.customer-credit"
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
