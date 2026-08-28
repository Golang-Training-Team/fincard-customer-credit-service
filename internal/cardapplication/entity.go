package cardapplication

import (
	"fmt"
	"strings"
	"time"

	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// DecisionType indicates whether the credit decision was made automatically or by a credit officer.
type DecisionType string

// Constants for DecisionType.
const (
	DecisionTypeAuto   DecisionType = "AUTO"
	DecisionTypeManual DecisionType = "MANUAL"
)

// Status represents the lifecycle state of a card application.
type Status string

// Constants for Status.
const (
	StatusUnderReview Status = "UNDER_REVIEW"
	StatusApproved    Status = "APPROVED"
	StatusRejected    Status = "REJECTED"
)

const (
	customerPartitionKeyPrefix  = "CUSTOMER#"
	applicationSortKeyPrefix    = "APPLICATION#"
	statusGSIPartitionKeyPrefix = "STATUS#"
	createdAtGSISortKeyPrefix   = "CREATED_AT#"
)

// CardApplication represents a customer's application for a credit card.
type CardApplication struct {
	ID                   string
	CustomerID           string
	Status               Status
	RequestedCreditLimit int64
	MonthlyIncome        int64
	Score                int
	ApprovedCreditLimit  int64
	DecisionType         DecisionType
	DecisionBy           string
	DecisionReason       string
	DecisionAt           *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// CardApplicationItem represents a card application as stored in DynamoDB.
//
//nolint:revive // keep existing name
type CardApplicationItem struct {
	PK                   string `dynamodbav:"PK"`
	SK                   string `dynamodbav:"SK"`
	GSI1PK               string `dynamodbav:"GSI1PK"`
	GSI1SK               string `dynamodbav:"GSI1SK"`
	ID                   string `dynamodbav:"ID"`
	CustomerID           string `dynamodbav:"CustomerID"`
	Status               string `dynamodbav:"Status"`
	RequestedCreditLimit int64  `dynamodbav:"RequestedCreditLimit"`
	MonthlyIncome        int64  `dynamodbav:"MonthlyIncome"`
	Score                int    `dynamodbav:"Score"`
	ApprovedCreditLimit  int64  `dynamodbav:"ApprovedCreditLimit"`
	DecisionType         string `dynamodbav:"DecisionType"`
	DecisionBy           string `dynamodbav:"DecisionBy"`
	DecisionReason       string `dynamodbav:"DecisionReason"`
	DecisionAt           string `dynamodbav:"DecisionAt"`
	CreatedAt            string `dynamodbav:"CreatedAt"`
	UpdatedAt            string `dynamodbav:"UpdatedAt"`
}

// BuildCustomerPartitionKey builds the partition key for a customer.
func BuildCustomerPartitionKey(customerID string) string {
	return customerPartitionKeyPrefix + customerID
}

// BuildApplicationSortKey builds the sort key for an application.
func BuildApplicationSortKey(id string) string {
	return applicationSortKeyPrefix + id
}

// BuildStatusGSIPartitionKey builds the partition key for the status GSI.
func BuildStatusGSIPartitionKey(status Status) string {
	return statusGSIPartitionKeyPrefix + string(status)
}

// BuildCreatedAtGSISortKey builds the sort key for the created at GSI.
func BuildCreatedAtGSISortKey(createdAt time.Time) string {
	return createdAtGSISortKeyPrefix + createdAt.UTC().Format(time.RFC3339Nano)
}

// CardApplicationToCardItem converts CardApplication to CardApplicationItem.
//
//nolint:revive // keep existing name
// GetCardApplicationByIDInput holds the keys needed to fetch a single card application.
type GetCardApplicationByIDInput struct {
	CustomerID    string
	ApplicationID string
}

// ListCardApplicationsInput holds the filters and pagination parameters for listing applications.
type ListCardApplicationsInput struct {
	Status Status
	Limit  int
	Cursor map[string]dynamodbtypes.AttributeValue
}

// ApproveCardApplicationInput holds the data required to approve a card application.
type ApproveCardApplicationInput struct {
	CustomerID          string
	ApplicationID       string
	ApprovedCreditLimit int64
	DecisionBy          string
	DecisionReason      string
}

// RejectCardApplicationInput holds the data required to reject a card application.
type RejectCardApplicationInput struct {
	CustomerID     string
	ApplicationID  string
	DecisionBy     string
	DecisionReason string
}

func CardApplicationToCardItem(app CardApplication) CardApplicationItem {
	decisionAt := ""
	if app.DecisionAt != nil {
		decisionAt = app.DecisionAt.UTC().Format(time.RFC3339Nano)
	}

	return CardApplicationItem{
		PK:     BuildCustomerPartitionKey(app.CustomerID),
		SK:     BuildApplicationSortKey(app.ID),
		GSI1PK: BuildStatusGSIPartitionKey(app.Status),
		GSI1SK: BuildCreatedAtGSISortKey(app.CreatedAt),

		ID:         app.ID,
		CustomerID: app.CustomerID,
		Status:     string(app.Status),

		RequestedCreditLimit: app.RequestedCreditLimit,
		MonthlyIncome:        app.MonthlyIncome,

		Score: app.Score,

		ApprovedCreditLimit: app.ApprovedCreditLimit,
		DecisionType:        string(app.DecisionType),
		DecisionBy:          app.DecisionBy,
		DecisionReason:      app.DecisionReason,
		DecisionAt:          decisionAt,

		CreatedAt: app.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt: app.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

// CardItemToCardApplication converts CardApplicationItem to CardApplication.
//
//nolint:revive // keep existing name
func CardItemToCardApplication(item CardApplicationItem) (CardApplication, error) {
	if !strings.HasPrefix(item.SK, applicationSortKeyPrefix) {
		return CardApplication{}, fmt.Errorf("map card application item: unexpected sort key %q", item.SK)
	}

	expectedPK := BuildCustomerPartitionKey(item.CustomerID)
	if item.PK != expectedPK {
		return CardApplication{}, fmt.Errorf(
			"map card application item: partition key %q does not match customer ID", item.PK)
	}

	createdAt, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
	if err != nil {
		return CardApplication{}, fmt.Errorf("map card application item: parse CreatedAt: %w", err)
	}

	updatedAt, err := time.Parse(time.RFC3339Nano, item.UpdatedAt)
	if err != nil {
		return CardApplication{}, fmt.Errorf("map card application item: parse UpdatedAt: %w", err)
	}

	var decisionAt *time.Time
	if item.DecisionAt != "" {
		t, err := time.Parse(time.RFC3339Nano, item.DecisionAt)
		if err != nil {
			return CardApplication{}, fmt.Errorf("map card application item: parse DecisionAt: %w", err)
		}
		t = t.UTC()
		decisionAt = &t
	}

	return CardApplication{
		ID:         item.ID,
		CustomerID: item.CustomerID,
		Status:     Status(item.Status),

		RequestedCreditLimit: item.RequestedCreditLimit,
		MonthlyIncome:        item.MonthlyIncome,

		Score: item.Score,

		ApprovedCreditLimit: item.ApprovedCreditLimit,
		DecisionType:        DecisionType(item.DecisionType),
		DecisionBy:          item.DecisionBy,
		DecisionReason:      item.DecisionReason,
		DecisionAt:          decisionAt,

		CreatedAt: createdAt.UTC(),
		UpdatedAt: updatedAt.UTC(),
	}, nil
}
