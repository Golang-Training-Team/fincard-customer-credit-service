package cardapplication

import (
	"testing"
	"time"
)

func TestCardApplicationToCardItem(t *testing.T) {
	now := time.Now().UTC()

	app := CardApplication{
		ID:                   "app-1",
		CustomerID:           "cust-1",
		Status:               StatusApproved,
		RequestedCreditLimit: 50_000_000,
		MonthlyIncome:        15_000_000,
		Score:                750,
		ApprovedCreditLimit:  50_000_000,
		DecisionType:         DecisionTypeAuto,
		DecisionBy:           "SYSTEM",
		DecisionReason:       "OK",
		DecisionAt:           &now,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	item := CardApplicationToCardItem(app)

	if item.PK != "CUSTOMER#cust-1" {
		t.Errorf("Expected PK CUSTOMER#cust-1, got %q", item.PK)
	}
	if item.SK != "APPLICATION#app-1" {
		t.Errorf("Expected SK APPLICATION#app-1, got %q", item.SK)
	}
	if item.GSI1PK != "STATUS#APPROVED" {
		t.Errorf("Expected GSI1PK STATUS#APPROVED, got %q", item.GSI1PK)
	}
	if item.GSI1SK != "CREATED_AT#"+now.Format(time.RFC3339Nano) {
		t.Errorf("Expected GSI1SK with formatted time, got %q", item.GSI1SK)
	}
	if item.DecisionAt != now.Format(time.RFC3339Nano) {
		t.Errorf("Expected DecisionAt with formatted time, got %q", item.DecisionAt)
	}
}

func TestCardItemToCardApplication_Success(t *testing.T) {
	now := time.Now().UTC()
	formattedNow := now.Format(time.RFC3339Nano)

	item := CardApplicationItem{
		PK:                   "CUSTOMER#cust-1",
		SK:                   "APPLICATION#app-1",
		ID:                   "app-1",
		CustomerID:           "cust-1",
		Status:               string(StatusUnderReview),
		RequestedCreditLimit: 50_000_000,
		MonthlyIncome:        15_000_000,
		Score:                0,
		ApprovedCreditLimit:  0,
		DecisionType:         "",
		DecisionBy:           "",
		DecisionReason:       "",
		DecisionAt:           "",
		CreatedAt:            formattedNow,
		UpdatedAt:            formattedNow,
	}

	app, err := CardItemToCardApplication(item)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if app.ID != "app-1" || app.CustomerID != "cust-1" || app.Status != StatusUnderReview {
		t.Errorf("Mapped basic fields incorrectly: %+v", app)
	}
	if app.CreatedAt.Format(time.RFC3339Nano) != formattedNow {
		t.Errorf("Mapped created at incorrectly: %v", app.CreatedAt)
	}
	if app.DecisionAt != nil {
		t.Errorf("Expected DecisionAt to be nil, got %v", app.DecisionAt)
	}
}

func TestCardItemToCardApplication_Errors(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339Nano)

	validItem := func() CardApplicationItem {
		return CardApplicationItem{
			PK:         "CUSTOMER#cust-1",
			SK:         "APPLICATION#app-1",
			CustomerID: "cust-1",
			CreatedAt:  now,
			UpdatedAt:  now,
		}
	}

	t.Run("unexpected SK", func(t *testing.T) {
		item := validItem()
		item.SK = "PROFILE" // Invalid SK
		_, err := CardItemToCardApplication(item)
		if err == nil {
			t.Error("Expected error for invalid SK")
		}
	})

	t.Run("partition key mismatch", func(t *testing.T) {
		item := validItem()
		item.PK = "CUSTOMER#other-cust" // Mismatch with CustomerID "cust-1"
		_, err := CardItemToCardApplication(item)
		if err == nil {
			t.Error("Expected error for PK mismatch")
		}
	})

	t.Run("invalid timestamp", func(t *testing.T) {
		item := validItem()
		item.CreatedAt = "invalid-date"
		_, err := CardItemToCardApplication(item)
		if err == nil {
			t.Error("Expected error for invalid CreatedAt")
		}
	})
}
