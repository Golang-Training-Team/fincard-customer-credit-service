package event

import (
	"time"
)

const (
	// CustomerRegisteredDetailType is the EventBridge detail-type for customer registration.
	CustomerRegisteredDetailType = "CustomerRegistered"
	// CustomerRegisteredVersion is the schema version for CustomerRegistered events.
	CustomerRegisteredVersion = "1.0"
)

// CustomerRegisteredEvent describes a successfully registered customer profile.
type CustomerRegisteredEvent struct {
	Metadata CustomerRegisteredMetadata
	Data     CustomerRegisteredData
}

// CustomerRegisteredMetadata contains identifiers used to trace and version the event.
type CustomerRegisteredMetadata struct {
	EventID       string
	CorrelationID string
	Timestamp     time.Time
	Version       string
	SourceService string
}

// CustomerRegisteredData contains the profile and authenticated identity data carried by the event.
type CustomerRegisteredData struct {
	CustomerID    string
	FullName      string
	PhoneNumber   string
	NationalID    string
	DateOfBirth   string
	MonthlyIncome int64
	Email         string
	CreatedAt     time.Time
}
