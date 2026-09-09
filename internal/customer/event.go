package customer

import (
	"context"
	"time"
)

const (
	customerEventBusName         = "default"
	customerEventSource          = "fincard-customer-credit-service"
	customerRegisteredDetailType = "CustomerRegistered"
	customerRegisteredVersion    = "1.0"
)

// RegisteredEvent describes a successfully registered customer profile.
type RegisteredEvent struct {
	Metadata RegisteredMetadata
	Data     RegisteredData
}

// RegisteredMetadata contains identifiers used to trace and version the event.
type RegisteredMetadata struct {
	EventID       string
	CorrelationID string
	Timestamp     time.Time
	Version       string
	SourceService string
}

// RegisteredData contains the profile and authenticated identity data carried by the event.
type RegisteredData struct {
	CustomerID    string
	FullName      string
	PhoneNumber   string
	NationalID    string
	DateOfBirth   string
	MonthlyIncome int64
	Email         string
	CreatedAt     time.Time
}

// EventPublisher publishes customer domain events.
type EventPublisher interface {
	PublishCustomerRegistered(ctx context.Context, event RegisteredEvent) error
}
