package event

import (
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
)

const (
	// CustomerProfileReviewedDetailType is the EventBridge detail-type for customer profile reviews.
	CustomerProfileReviewedDetailType = "CustomerProfileReviewed"
	// CustomerProfileReviewedVersion is the schema version for CustomerProfileReviewed events.
	CustomerProfileReviewedVersion = "1.0"
)

// CustomerProfileReviewedEvent describes a reviewed customer profile.
type CustomerProfileReviewedEvent struct {
	Metadata CustomerProfileReviewedMetadata `json:"metadata"`
	Data     CustomerProfileReviewedData     `json:"data"`
}

// CustomerProfileReviewedMetadata contains identifiers used to trace and version the event.
type CustomerProfileReviewedMetadata struct {
	EventID       string    `json:"event_id"`
	CorrelationID string    `json:"correlation_id"`
	Timestamp     time.Time `json:"timestamp"`
	Version       string    `json:"version"`
	SourceService string    `json:"source_service"`
}

// CustomerProfileReviewedData contains the review decision carried by the event.
type CustomerProfileReviewedData struct {
	CustomerID string              `json:"customer_id"`
	Status     model.ProfileStatus `json:"status"`
	ReviewedBy string              `json:"reviewed_by"`
	ReviewedAt time.Time           `json:"reviewed_at"`
}
