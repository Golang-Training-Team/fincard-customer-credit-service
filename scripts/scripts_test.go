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

// TestScriptsUseSpacedRegionArgument asserts every AWS command line separates --region
// from its value with a space. A missing space makes awscli parse the flag and its value
// as one token, which fails with an argument-parsing error.
func TestScriptsUseSpacedRegionArgument(t *testing.T) {
	for _, name := range []string{"init-local-db.sh", "init-local-sqs.sh", "init-local-eventbridge.sh"} {
		script := readScript(t, name)

		if !strings.Contains(script, "--region ") {
			t.Errorf("%s must pass '--region <value>' with a separating space", name)
		}
		if strings.Contains(script, "--region${") || strings.Contains(script, "--region$") {
			t.Errorf("%s joins --region to its value without a space", name)
		}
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
