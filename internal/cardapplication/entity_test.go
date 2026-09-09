package cardapplication

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBuildKeys(t *testing.T) {
	t.Run("BuildCustomerPartitionKey", func(t *testing.T) {
		got := BuildCustomerPartitionKey("123")
		want := "CUSTOMER#123"
		if got != want {
			t.Errorf("BuildCustomerPartitionKey() = %v, want %v", got, want)
		}
	})

	t.Run("BuildApplicationSortKey", func(t *testing.T) {
		got := BuildApplicationSortKey("456")
		want := "APPLICATION#456"
		if got != want {
			t.Errorf("BuildApplicationSortKey() = %v, want %v", got, want)
		}
	})

	t.Run("BuildStatusGSIPartitionKey", func(t *testing.T) {
		got := BuildStatusGSIPartitionKey(StatusApproved)
		want := "STATUS#APPROVED"
		if got != want {
			t.Errorf("BuildStatusGSIPartitionKey() = %v, want %v", got, want)
		}
	})

	t.Run("BuildCreatedAtGSISortKey", func(t *testing.T) {
		createdAt := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
		got := BuildCreatedAtGSISortKey(createdAt)
		want := "CREATED_AT#2023-01-01T12:00:00Z"
		if got != want {
			t.Errorf("BuildCreatedAtGSISortKey() = %v, want %v", got, want)
		}
	})
}

func TestCardApplicationConversion(t *testing.T) {
	now := time.Now().UTC()
	decisionTime := now.Add(time.Hour).UTC()

	app := CardApplication{
		ID:                   "app-1",
		CustomerID:           "cust-1",
		Status:               StatusApproved,
		RequestedCreditLimit: 10000,
		MonthlyIncome:        5000,
		Score:                800,
		ApprovedCreditLimit:  10000,
		DecisionType:         DecisionTypeAuto,
		DecisionBy:           "system",
		DecisionReason:       "score high",
		DecisionAt:           &decisionTime,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	t.Run("CardApplicationToCardItem", func(t *testing.T) {
		item := CardApplicationToCardItem(app)

		if item.PK != "CUSTOMER#cust-1" {
			t.Errorf("PK = %v, want CUSTOMER#cust-1", item.PK)
		}
		if item.SK != "APPLICATION#app-1" {
			t.Errorf("SK = %v, want APPLICATION#app-1", item.SK)
		}
		if item.GSI1PK != "STATUS#APPROVED" {
			t.Errorf("GSI1PK = %v, want STATUS#APPROVED", item.GSI1PK)
		}
		wantGSI1SK := "CREATED_AT#" + now.Format(time.RFC3339)
		if item.GSI1SK != wantGSI1SK {
			t.Errorf("GSI1SK = %v, want %v", item.GSI1SK, wantGSI1SK)
		}

		if item.ID != app.ID {
			t.Errorf("ID = %v, want %v", item.ID, app.ID)
		}
		if item.CustomerID != app.CustomerID {
			t.Errorf("CustomerID = %v, want %v", item.CustomerID, app.CustomerID)
		}
		if item.Status != string(app.Status) {
			t.Errorf("Status = %v, want %v", item.Status, app.Status)
		}
		if item.RequestedCreditLimit != app.RequestedCreditLimit {
			t.Errorf("RequestedCreditLimit = %v, want %v", item.RequestedCreditLimit, app.RequestedCreditLimit)
		}
		if item.MonthlyIncome != app.MonthlyIncome {
			t.Errorf("MonthlyIncome = %v, want %v", item.MonthlyIncome, app.MonthlyIncome)
		}
		if item.Score != app.Score {
			t.Errorf("Score = %v, want %v", item.Score, app.Score)
		}
		if item.ApprovedCreditLimit != app.ApprovedCreditLimit {
			t.Errorf("ApprovedCreditLimit = %v, want %v", item.ApprovedCreditLimit, app.ApprovedCreditLimit)
		}
		if item.DecisionType != string(app.DecisionType) {
			t.Errorf("DecisionType = %v, want %v", item.DecisionType, app.DecisionType)
		}
		if item.DecisionBy != app.DecisionBy {
			t.Errorf("DecisionBy = %v, want %v", item.DecisionBy, app.DecisionBy)
		}
		if item.DecisionReason != app.DecisionReason {
			t.Errorf("DecisionReason = %v, want %v", item.DecisionReason, app.DecisionReason)
		}
		wantDecisionAt := decisionTime.Format(time.RFC3339Nano)
		if item.DecisionAt != wantDecisionAt {
			t.Errorf("DecisionAt = %v, want %v", item.DecisionAt, wantDecisionAt)
		}
		wantCreatedAt := now.Format(time.RFC3339Nano)
		if item.CreatedAt != wantCreatedAt {
			t.Errorf("CreatedAt = %v, want %v", item.CreatedAt, wantCreatedAt)
		}
		wantUpdatedAt := now.Format(time.RFC3339Nano)
		if item.UpdatedAt != wantUpdatedAt {
			t.Errorf("UpdatedAt = %v, want %v", item.UpdatedAt, wantUpdatedAt)
		}
	})

	t.Run("CardItemToCardApplication - Success", func(t *testing.T) {
		item := CardApplicationToCardItem(app)
		parsedApp, err := CardItemToCardApplication(item)

		if err != nil {
			t.Fatalf("CardItemToCardApplication() error = %v", err)
		}
		if !reflect.DeepEqual(app, parsedApp) {
			t.Errorf("parsedApp = %+v, want %+v", parsedApp, app)
		}
	})

	t.Run("CardItemToCardApplication - Nil DecisionAt", func(t *testing.T) {
		appNilDecision := app
		appNilDecision.DecisionAt = nil
		item := CardApplicationToCardItem(appNilDecision)
		parsedApp, err := CardItemToCardApplication(item)

		if err != nil {
			t.Fatalf("CardItemToCardApplication() error = %v", err)
		}
		if !reflect.DeepEqual(appNilDecision, parsedApp) {
			t.Errorf("parsedApp = %+v, want %+v", parsedApp, appNilDecision)
		}
	})

	t.Run("CardItemToCardApplication - Errors", func(t *testing.T) {
		validItem := CardApplicationToCardItem(app)

		tests := []struct {
			name        string
			mutate      func(*CardApplicationItem)
			errContains string
		}{
			{
				name: "invalid SK prefix",
				mutate: func(i *CardApplicationItem) {
					i.SK = "INVALID#app-1"
				},
				errContains: "unexpected sort key",
			},
			{
				name: "invalid PK prefix",
				mutate: func(i *CardApplicationItem) {
					i.PK = "INVALID#cust-1"
				},
				errContains: "partition key",
			},
			{
				name: "invalid CreatedAt",
				mutate: func(i *CardApplicationItem) {
					i.CreatedAt = "invalid-date"
				},
				errContains: "parse CreatedAt",
			},
			{
				name: "invalid UpdatedAt",
				mutate: func(i *CardApplicationItem) {
					i.UpdatedAt = "invalid-date"
				},
				errContains: "parse UpdatedAt",
			},
			{
				name: "invalid DecisionAt",
				mutate: func(i *CardApplicationItem) {
					i.DecisionAt = "invalid-date"
				},
				errContains: "parse DecisionAt",
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				item := validItem
				tc.mutate(&item)
				_, err := CardItemToCardApplication(item)
				if err == nil {
					t.Fatalf("CardItemToCardApplication() expected error, got nil")
				}
				if !strings.Contains(err.Error(), tc.errContains) {
					t.Errorf("error = %v, want to contain %v", err, tc.errContains)
				}
			})
		}
	})
}
