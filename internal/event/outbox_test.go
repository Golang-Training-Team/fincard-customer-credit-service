package event

import (
	"encoding/json"
	"strings"
	"testing"

	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// TestDefaultEventSource pins the standardized domain source used by every outbox record.
func TestDefaultEventSource(t *testing.T) {
	if DefaultEventSource != "fincard.customer-credit" {
		t.Errorf("DefaultEventSource = %q, want %q", DefaultEventSource, "fincard.customer-credit")
	}
}

// TestNewOutboxEventWritesStandardizedEnvelope asserts the record attributes the pipe reads are
// serialized as plain strings under Source and DetailType.
func TestNewOutboxEventWritesStandardizedEnvelope(t *testing.T) {
	evt, err := NewOutboxEvent(DefaultEventSource, "CardApplicationApproved", map[string]string{"application_id": "app-1"})
	if err != nil {
		t.Fatalf("NewOutboxEvent: %v", err)
	}
	if evt.Source != "fincard.customer-credit" {
		t.Errorf("Source = %q, want %q", evt.Source, "fincard.customer-credit")
	}
	if evt.DetailType != "CardApplicationApproved" {
		t.Errorf("DetailType = %q, want %q", evt.DetailType, "CardApplicationApproved")
	}
	if !strings.HasPrefix(evt.ID, "EVENT#") || evt.SK != evt.ID {
		t.Errorf("key = %q / SK %q, want both to be the same EVENT#<uuid>", evt.ID, evt.SK)
	}

	item, err := evt.ToTransactWriteItem("fincard-outbox-dev")
	if err != nil {
		t.Fatalf("ToTransactWriteItem: %v", err)
	}
	if item.Put == nil || *item.Put.TableName != "fincard-outbox-dev" {
		t.Fatalf("expected a Put against the requested table, got %+v", item.Put)
	}
	for _, want := range []struct{ attribute, value string }{
		{"Source", "fincard.customer-credit"},
		{"DetailType", "CardApplicationApproved"},
	} {
		got, ok := item.Put.Item[want.attribute].(*dynamodbtypes.AttributeValueMemberS)
		if !ok {
			t.Fatalf("record %s = %T, want a string attribute", want.attribute, item.Put.Item[want.attribute])
		}
		if got.Value != want.value {
			t.Errorf("record %s = %q, want %q", want.attribute, got.Value, want.value)
		}
	}

	payload, ok := item.Put.Item["Payload"].(*dynamodbtypes.AttributeValueMemberS)
	if !ok {
		t.Fatalf("record Payload = %T, want a string attribute", item.Put.Item["Payload"])
	}
	var decoded map[string]string
	if err := json.Unmarshal([]byte(payload.Value), &decoded); err != nil {
		t.Fatalf("payload is not valid JSON: %v", err)
	}
	if decoded["application_id"] != "app-1" {
		t.Errorf("payload = %s, want the original event payload", payload.Value)
	}
}
