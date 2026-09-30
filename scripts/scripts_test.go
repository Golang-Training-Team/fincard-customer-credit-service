// Package scripts holds offline assertions over the LocalStack bootstrap scripts.
//
// These tests cannot run the scripts (no aws CLI / LocalStack on this host), so they
// validate the scripts' content instead: the scripts must provision the resources that
// fincard-infra v0.2.0 provisions in the cloud, and they must be safe to re-run.
package scripts

import (
	"os"
	"strings"
	"testing"
)

const (
	sqsScript        = "init-local-sqs.sh"
	eventbusScript   = "init-local-eventbridge.sh"
	eventBusName     = "fincard-event-bus-local"
	dlqName          = "fincard-event-bus-dlq-local"
	defaultBusName   = `"default"`
	eventBusVariable = `EVENT_BUS_NAME="` + eventBusName + `"`
	// eventSource is the standardized domain source every event this service publishes
	// carries, so the local rule must match it or no local event reaches the queue.
	eventSource = "fincard.customer-credit"
	ruleName    = "card-application-approved-rule"
)

// readScript loads a bootstrap script from this directory.
func readScript(t *testing.T, name string) string {
	t.Helper()

	contents, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(contents)
}

// TestSQSScriptProvisionsEventBusDLQ asserts the local SQS bootstrap creates the DLQ
// that fincard-infra/cloudformation/messaging.yaml provisions as EventBusDLQ.
func TestSQSScriptProvisionsEventBusDLQ(t *testing.T) {
	script := readScript(t, sqsScript)

	if !strings.Contains(script, dlqName) {
		t.Errorf("%s must create the DLQ %q", sqsScript, dlqName)
	}
	if !strings.Contains(script, `DLQ_NAME="`+dlqName+`"`) {
		t.Errorf("%s must assign %q to a DLQ_NAME variable so it is not duplicated as a literal",
			sqsScript, dlqName)
	}
	if !strings.Contains(script, "sqs create-queue --queue-name \"$DLQ_NAME\"") {
		t.Errorf("%s must create the DLQ via 'sqs create-queue --queue-name \"$DLQ_NAME\"'", sqsScript)
	}
	// awscli's shorthand parser splits --attributes on commas, so a JSON value containing a
	// comma must be passed as a file or it is truncated mid-value (ParamValidation error).
	if !strings.Contains(script, `--attributes "file://`) {
		t.Errorf("%s must pass the RedrivePolicy JSON to set-queue-attributes via file://, "+
			"not as an inline --attributes string", sqsScript)
	}
}

// TestEventBridgeScriptUsesCustomEventBus asserts the local EventBridge bootstrap binds
// the bus, rules and targets to the custom bus instead of the default bus.
func TestEventBridgeScriptUsesCustomEventBus(t *testing.T) {
	script := readScript(t, eventbusScript)

	if !strings.Contains(script, eventBusVariable) {
		t.Errorf("%s must define %s", eventbusScript, eventBusVariable)
	}
	if !strings.Contains(script, "events create-event-bus --name \"$EVENT_BUS_NAME\"") {
		t.Errorf("%s must create the custom bus via 'events create-event-bus'", eventbusScript)
	}

	// The bus name must actually be wired into the rule and its targets, not merely declared.
	if count := strings.Count(script, `--event-bus-name "$EVENT_BUS_NAME"`); count < 2 {
		t.Errorf("%s must pass --event-bus-name \"$EVENT_BUS_NAME\" to put-rule and put-targets, found %d",
			eventbusScript, count)
	}

	if strings.Contains(script, `--event-bus-name `+defaultBusName) {
		t.Errorf("%s must not target the default event bus", eventbusScript)
	}
}

// TestEventBridgeScriptWiresTargetDLQ asserts FINCARD-75 coverage: the rule target must
// redrive EventBridge delivery failures to the bus DLQ instead of dropping them. The
// queue's own redrive policy only covers consumer failures.
func TestEventBridgeScriptWiresTargetDLQ(t *testing.T) {
	script := readScript(t, eventbusScript)

	// The DLQ ARN must be resolved dynamically, not hardcoded.
	if !strings.Contains(script, `DLQ_NAME="`+dlqName+`"`) {
		t.Errorf("%s must define DLQ_NAME=%q so the DLQ is referenced by name", eventbusScript, dlqName)
	}
	if !strings.Contains(script, "sqs get-queue-url --queue-name \"$DLQ_NAME\"") {
		t.Errorf("%s must resolve the DLQ URL via 'sqs get-queue-url --queue-name \"$DLQ_NAME\"'",
			eventbusScript)
	}
	if !strings.Contains(script, "DLQ_ARN=") {
		t.Errorf("%s must retrieve DLQ_ARN via sqs get-queue-attributes", eventbusScript)
	}

	// DeadLetterConfig must point at that DLQ ARN.
	if !strings.Contains(script, `"DeadLetterConfig": {"Arn": "$DLQ_ARN"}`) {
		t.Errorf("%s must configure DeadLetterConfig with the DLQ ARN on the rule target",
			eventbusScript)
	}

	// RetryPolicy must bound both retries and the maximum event age.
	if !strings.Contains(script, `"RetryPolicy": {"MaximumRetryAttempts": 3, "MaximumEventAgeInSeconds": 86400}`) {
		t.Errorf("%s must configure RetryPolicy with MaximumRetryAttempts and MaximumEventAgeInSeconds",
			eventbusScript)
	}

	// awscli's shorthand parser splits --targets on commas, so the JSON must be passed as a file
	// or DeadLetterConfig/RetryPolicy are truncated mid-value (ParamValidation error).
	if !strings.Contains(script, `--targets "file://`) {
		t.Errorf("%s must pass the target JSON to put-targets via file://, not as an inline "+
			"--targets shorthand string", eventbusScript)
	}
}

// TestEventBridgeScriptMatchesStandardizedEventSource asserts the approved-application rule
// matches the domain source the service actually publishes. The script builds the pattern
// dynamically inside create_rule from its second argument, so the assertion targets the call
// site rather than a literal --event-pattern string that only the pre-refactor script had.
func TestEventBridgeScriptMatchesStandardizedEventSource(t *testing.T) {
	script := readScript(t, eventbusScript)

	// The helper must interpolate both the source and the detail-type into the pattern.
	if !strings.Contains(script, `--event-pattern "{\"source\":[\"$event_source\"],\"detail-type\":[\"$detail_type\"]}"`) {
		t.Errorf("%s create_rule must build --event-pattern from its source and detail-type arguments",
			eventbusScript)
	}

	// The approved rule must be created with the standardized source, not the service name.
	want := `create_rule "` + ruleName + `" "` + eventSource + `" "CardApplicationApproved"`
	if !strings.Contains(script, want) {
		t.Errorf("%s must create rule %q with the standardized source:\n%s", eventbusScript, ruleName, want)
	}

	if strings.Contains(script, `create_rule "`+ruleName+`" "fincard-customer-credit-service"`) {
		t.Errorf("%s must not keep matching the service-name source %q: that source publishes no "+
			"events any more, so the rule would match nothing", eventbusScript,
			"fincard-customer-credit-service")
	}
}

// TestScriptsAreIdempotent asserts every resource creation is guarded by an existence
// check so repeated runs exit 0 instead of failing.
func TestScriptsAreIdempotent(t *testing.T) {
	tests := []struct {
		name   string
		script string
		guards []string
	}{
		{
			name:   sqsScript,
			script: readScript(t, sqsScript),
			guards: []string{"sqs get-queue-url --queue-name"},
		},
		{
			name:   eventbusScript,
			script: readScript(t, eventbusScript),
			guards: []string{"events describe-event-bus", "events describe-rule"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, guard := range tt.guards {
				if !strings.Contains(tt.script, guard) {
					t.Errorf("%s must guard creation with an existence check: %q", tt.name, guard)
				}
			}
			// Guards only make creation conditional if they are the condition of an if.
			if count := strings.Count(tt.script, "if "); count < len(tt.guards) {
				t.Errorf("%s has %d guard command(s) but only %d conditional branch(es)",
					tt.name, len(tt.guards), count)
			}
		})
	}
}
