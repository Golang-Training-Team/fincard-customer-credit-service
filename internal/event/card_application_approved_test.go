package event

import (
	"context"
	"testing"
	"time"

	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func TestCardApplicationEventEnvelope(t *testing.T) {
	if DefaultEventSource != "fincard.customer-credit" {
		t.Errorf("event source = %q, want %q", DefaultEventSource, "fincard.customer-credit")
	}
	if CardApplicationApprovedDetailType != "CardApplicationApproved" {
		t.Errorf("detail-type = %q, want %q",
			CardApplicationApprovedDetailType, "CardApplicationApproved")
	}
}

func TestNewCardApplicationApprovedOutboxEvent(t *testing.T) {
	decisionAt := time.Date(2026, 9, 24, 9, 30, 0, 0, time.UTC)

	outboxEvt, err := NewCardApplicationApprovedOutboxEvent(
		context.Background(), "cust-1", "app-1", 12_000_000, 3_000_000, 720, decisionAt, decisionAt,
	)
	if err != nil {
		t.Fatalf("NewCardApplicationApprovedOutboxEvent: %v", err)
	}
	if outboxEvt.Source != "fincard.customer-credit" {
		t.Errorf("outbox Source = %q, want %q", outboxEvt.Source, "fincard.customer-credit")
	}
	if outboxEvt.DetailType != "CardApplicationApproved" {
		t.Errorf("outbox DetailType = %q, want %q", outboxEvt.DetailType, "CardApplicationApproved")
	}

	item, err := outboxEvt.ToTransactWriteItem("fincard-outbox-dev")
	if err != nil {
		t.Fatalf("ToTransactWriteItem: %v", err)
	}
	for _, want := range []struct{ attribute, value string }{
		{attribute: "Source", value: "fincard.customer-credit"},
		{attribute: "DetailType", value: "CardApplicationApproved"},
	} {
		got, ok := item.Put.Item[want.attribute].(*dynamodbtypes.AttributeValueMemberS)
		if !ok {
			t.Fatalf("record %s = %T, want a string attribute", want.attribute, item.Put.Item[want.attribute])
		}
		if got.Value != want.value {
			t.Errorf("record %s = %q, want %q", want.attribute, got.Value, want.value)
		}
	}
}
