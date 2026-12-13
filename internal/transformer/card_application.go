package transformer

import (
	"fmt"
	"strings"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
)

const (
	applicationSortKeyPrefix    = "APPLICATION#"
	statusGSIPartitionKeyPrefix = "STATUS#"
	createdAtGSISortKeyPrefix   = "CREATED_AT#"
)

// BuildCustomerPartitionKey builds the partition key for a customer.
func BuildCustomerPartitionKey(customerID string) string {
	return customerPartitionKeyPrefix + customerID
}

// BuildApplicationSortKey builds the sort key for an application.
func BuildApplicationSortKey(id string) string {
	return applicationSortKeyPrefix + id
}

// BuildStatusGSIPartitionKey builds the partition key for the status GSI.
func BuildStatusGSIPartitionKey(status model.CardApplicationStatus) string {
	return statusGSIPartitionKeyPrefix + string(status)
}

// BuildCreatedAtGSISortKey builds the sort key for the created at GSI.
func BuildCreatedAtGSISortKey(createdAt time.Time) string {
	return createdAtGSISortKeyPrefix + createdAt.UTC().Format(time.RFC3339)
}

// CardApplicationToItem converts CardApplication to CardApplicationItem.
func CardApplicationToItem(app model.CardApplication) model.CardApplicationItem {
	decisionAt := ""
	if app.DecisionAt != nil {
		decisionAt = app.DecisionAt.UTC().Format(time.RFC3339)
	}

	return model.CardApplicationItem{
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

		CreatedAt: app.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: app.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// ItemToCardApplication converts CardApplicationItem to CardApplication.
func ItemToCardApplication(item model.CardApplicationItem) (model.CardApplication, error) {
	if !strings.HasPrefix(item.SK, applicationSortKeyPrefix) {
		return model.CardApplication{}, fmt.Errorf("map card application item: unexpected sort key %q", item.SK)
	}

	expectedPK := BuildCustomerPartitionKey(item.CustomerID)
	if item.PK != expectedPK {
		return model.CardApplication{}, fmt.Errorf(
			"map card application item: partition key %q does not match customer ID", item.PK)
	}

	createdAt, err := time.Parse(time.RFC3339, item.CreatedAt)
	if err != nil {
		return model.CardApplication{}, fmt.Errorf("map card application item: parse CreatedAt: %w", err)
	}

	updatedAt, err := time.Parse(time.RFC3339, item.UpdatedAt)
	if err != nil {
		return model.CardApplication{}, fmt.Errorf("map card application item: parse UpdatedAt: %w", err)
	}

	var decisionAt *time.Time
	if item.DecisionAt != "" {
		t, err := time.Parse(time.RFC3339, item.DecisionAt)
		if err != nil {
			return model.CardApplication{}, fmt.Errorf("map card application item: parse DecisionAt: %w", err)
		}
		t = t.UTC()
		decisionAt = &t
	}

	return model.CardApplication{
		ID:         item.ID,
		CustomerID: item.CustomerID,
		Status:     model.CardApplicationStatus(item.Status),

		RequestedCreditLimit: item.RequestedCreditLimit,
		MonthlyIncome:        item.MonthlyIncome,

		Score: item.Score,

		ApprovedCreditLimit: item.ApprovedCreditLimit,
		DecisionType:        model.DecisionType(item.DecisionType),
		DecisionBy:          item.DecisionBy,
		DecisionReason:      item.DecisionReason,
		DecisionAt:          decisionAt,

		CreatedAt: createdAt.UTC(),
		UpdatedAt: updatedAt.UTC(),
	}, nil
}

// CardApplicationToResponse converts a domain CardApplication to a CardApplicationResponse.
func CardApplicationToResponse(application model.CardApplication) model.CardApplicationResponse {
	return model.CardApplicationResponse{
		ID:                   application.ID,
		CustomerID:           application.CustomerID,
		Status:               string(application.Status),
		RequestedCreditLimit: application.RequestedCreditLimit,
		ApprovedCreditLimit:  application.ApprovedCreditLimit,
		Score:                application.Score,
		DecisionType:         string(application.DecisionType),
		DecisionBy:           application.DecisionBy,
		DecisionReason:       application.DecisionReason,
		DecisionAt:           application.DecisionAt,
		CreatedAt:            application.CreatedAt.Format(time.RFC3339),
	}
}
