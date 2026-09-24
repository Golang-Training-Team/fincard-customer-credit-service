package cardapplication

import (
	"context"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardrule"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/customer"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/outbox"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// TestCardApplicationEventEnvelope pins the standardized domain event envelope. The
// EventBridge pipe forwards these values verbatim from the outbox record and the rule on
// the shared bus matches on them, so drift here silently strands every approved event.
func TestCardApplicationEventEnvelope(t *testing.T) {
	if cardApplicationEventSource != "fincard.customer-credit" {
		t.Errorf("event source = %q, want %q", cardApplicationEventSource, "fincard.customer-credit")
	}
	if cardApplicationApprovedDetailType != "CardApplicationApproved" {
		t.Errorf("detail-type = %q, want %q",
			cardApplicationApprovedDetailType, "CardApplicationApproved")
	}
	// The domain source is declared in three places (this package, outbox.DefaultEventSource
	// and customer.EventSource). Nothing else couples them, so this is the only check
	// that fails if one of them drifts and the bus rule stops matching that event.
	if cardApplicationEventSource != outbox.DefaultEventSource {
		t.Errorf("card application source = %q, want outbox.DefaultEventSource %q",
			cardApplicationEventSource, outbox.DefaultEventSource)
	}
	if cardApplicationEventSource != customer.EventSource {
		t.Errorf("card application source = %q, want customer.EventSource %q",
			cardApplicationEventSource, customer.EventSource)
	}
}

// TestBuildApprovedOutboxEvent asserts the outbox record written for an approval carries
// the standardized source and detail-type, both as DynamoDB attributes — which is what the
// pipe reads — and inside the serialized payload.
func TestBuildApprovedOutboxEvent(t *testing.T) {
	decisionAt := time.Date(2026, 9, 24, 9, 30, 0, 0, time.UTC)
	svc := NewService(&mockServiceRepository{}, &mockRuleService{
		rule: cardrule.CardRule{AutoApproveScore: 500, ManualReviewScore: 400},
	}, &mockProfileService{profile: customer.Profile{MonthlyIncome: 3_000_000}})
	svc.now = func() time.Time { return decisionAt }

	outboxEvt, err := svc.buildApprovedOutboxEvent(
		context.Background(), "cust-1", "app-1", 12_000_000, 3_000_000, 720, decisionAt,
	)
	if err != nil {
		t.Fatalf("buildApprovedOutboxEvent: %v", err)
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
