package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const pipeTemplate = "pipe.yaml"

// loadPipeTemplate parses cloudformation/pipe.yaml into a YAML node tree.
//
// CFN short tags are loaded as custom-tagged nodes: "!If" and "!Equals" become
// SequenceNodes carrying the tag, so the helpers below walk them positionally.
func loadPipeTemplate(t *testing.T) *yaml.Node {
	t.Helper()

	contents, err := os.ReadFile(filepath.Join("..", "cloudformation", pipeTemplate))
	if err != nil {
		t.Fatalf("read %s: %v", pipeTemplate, err)
	}

	var document yaml.Node
	if err := yaml.Unmarshal(contents, &document); err != nil {
		t.Fatalf("parse %s: %v. Remember that nested short tags such as %q do not parse in "+
			"yaml.v3; use the long form %q.", pipeTemplate, err, "!ImportValue !Sub \"...\"",
			"Fn::ImportValue: !Sub \"...\"")
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		t.Fatalf("%s must contain one YAML document with a mapping root", pipeTemplate)
	}

	return document.Content[0]
}

// requireIfBranch returns the three arms of a `!If [Cond, Then, Else]` sequence node.
func requireIfBranch(t *testing.T, node *yaml.Node, wantCondition string) (then, elseValue *yaml.Node) {
	t.Helper()

	if node == nil || node.Kind != yaml.SequenceNode || node.Tag != "!If" {
		t.Fatalf("expected a !If sequence, got kind %v tag %q", node.Kind, node.Tag)
	}
	if len(node.Content) != 3 {
		t.Fatalf("!If arms = %d, want 3", len(node.Content))
	}
	if condition := node.Content[0]; condition.Kind != yaml.ScalarNode || condition.Value != wantCondition {
		t.Fatalf("!If condition = %v, want %q", condition, wantCondition)
	}
	return node.Content[1], node.Content[2]
}

// assertNoValue asserts a node is the `!Ref AWS::NoValue` placeholder.
func assertNoValue(t *testing.T, node *yaml.Node, what string) {
	t.Helper()
	if node == nil || node.Kind != yaml.ScalarNode || node.Tag != "!Ref" || node.Value != "AWS::NoValue" {
		t.Errorf("%s = %v (tag %q), want !Ref AWS::NoValue", what, node, node.Tag)
	}
}

// findStatement returns the statement carrying the wanted Action, or nil. Conditional
// statements are !If sequences, so their "then" arm is inspected as well.
func findStatement(t *testing.T, statements []*yaml.Node, action string) *yaml.Node {
	t.Helper()

	for _, statement := range statements {
		candidate := statement
		if statement.Tag == "!If" {
			then, _ := requireIfBranch(t, statement, "HasDLQ")
			candidate = then
		}
		if got := mappingValue(candidate, "Action"); got != nil && got.Value == action {
			return candidate
		}
	}
	return nil
}

func TestPipeEnvironmentContract(t *testing.T) {
	root := loadPipeTemplate(t)
	environment := requireMappingValue(t, requireMappingValue(t, root, "Parameters"), "EnvironmentName")
	allowed := requireSequence(t, requireMappingValue(t, environment, "AllowedValues"), 2)
	if allowed[0].Value != "dev" || allowed[1].Value != "prod" {
		t.Errorf("EnvironmentName AllowedValues = [%s %s], want [dev prod]",
			allowed[0].Value, allowed[1].Value)
	}
}

// TestPipeDeclaresEnableDLQParameter asserts the DLQ is opt-in: fincard-infra deploys the
// bus unconditionally but the DLQ lives in the optional sqs.yaml stack, so importing its
// export unconditionally would break deployments that skipped that stack.
func TestPipeDeclaresEnableDLQParameter(t *testing.T) {
	root := loadPipeTemplate(t)

	param := requireMappingValue(t, requireMappingValue(t, root, "Parameters"), "EnableDLQ")
	assertScalar(t, requireMappingValue(t, param, "Type"), "!!str", "String")
	assertScalar(t, requireMappingValue(t, param, "Default"), "!!str", "false")
	allowed := requireSequence(t, requireMappingValue(t, param, "AllowedValues"), 2)
	if allowed[0].Value != "true" || allowed[1].Value != "false" {
		t.Errorf("EnableDLQ AllowedValues = [%s %s], want [true false]",
			allowed[0].Value, allowed[1].Value)
	}
	if mappingValue(param, "Description") == nil {
		t.Error("EnableDLQ must carry a Description")
	}

	condition := requireMappingValue(t, requireMappingValue(t, root, "Conditions"), "HasDLQ")
	if condition.Kind != yaml.SequenceNode || condition.Tag != "!Equals" {
		t.Fatalf("HasDLQ must be a !Equals condition, got %v", condition)
	}
	if len(condition.Content) != 2 {
		t.Fatalf("HasDLQ arms = %d, want 2", len(condition.Content))
	}
	assertScalar(t, condition.Content[0], "!Ref", "EnableDLQ")
	assertScalar(t, condition.Content[1], "!!str", "true")
}

// TestPipeTargetsSharedEventBus asserts the pipe delivers to the bus exported by
// fincard-infra instead of the default bus, which carries no audit or routing rules.
func TestPipeTargetsSharedEventBus(t *testing.T) {
	root := loadPipeTemplate(t)
	props := properties(t, resource(t, root, "OutboxPipe"))

	target := requireMappingValue(t, props, "Target")
	assertImport(t, target, "fincard-event-bus-arn-${EnvironmentName}")

	// The outbox record's own Source/DetailType attributes must be forwarded untouched,
	// otherwise the "fincard.customer-credit" rule on the shared bus never matches.
	targetParams := requireMappingValue(t, props, "TargetParameters")
	eventBusParams := requireMappingValue(t, targetParams, "EventBridgeEventBusParameters")
	assertScalar(t, requireMappingValue(t, eventBusParams, "Source"), "!!str",
		"$.dynamodb.NewImage.Source.S")
	assertScalar(t, requireMappingValue(t, eventBusParams, "DetailType"), "!!str",
		"$.dynamodb.NewImage.DetailType.S")

	if raw, err := os.ReadFile(filepath.Join("..", "cloudformation", pipeTemplate)); err != nil {
		t.Fatalf("read pipe.yaml: %v", err)
	} else if strings.Contains(string(raw), "event-bus/default") {
		t.Error("pipe.yaml must not reference the default event bus")
	}
}

// TestPipeStreamReadsFromHorizon asserts a freshly deployed pipe replays the outbox from
// the start of the stream so no approved event is stranded before the pipe catches up.
func TestPipeStreamReadsFromHorizon(t *testing.T) {
	root := loadPipeTemplate(t)
	props := properties(t, resource(t, root, "OutboxPipe"))

	stream := requireMappingValue(t,
		requireMappingValue(t, props, "SourceParameters"), "DynamoDBStreamParameters")
	assertScalar(t, requireMappingValue(t, stream, "StartingPosition"), "!!str", "TRIM_HORIZON")
	assertScalar(t, requireMappingValue(t, stream, "BatchSize"), "!!int", "10")
	assertScalar(t, requireMappingValue(t, stream, "MaximumRetryAttempts"), "!!int", "3")
}

// TestPipeRolePublishesToSharedEventBus asserts the pipe role can put events onto the
// imported bus and, only when the DLQ is enabled, send to the imported DLQ.
func TestPipeRolePublishesToSharedEventBus(t *testing.T) {
	root := loadPipeTemplate(t)
	policies := requireSequence(t,
		requireMappingValue(t, properties(t, resource(t, root, "OutboxPipeRole")), "Policies"), 1)
	statements := requireSequence(t, requireMappingValue(t,
		requireMappingValue(t, policies[0], "PolicyDocument"), "Statement"), 3)

	publish := requireMappingValue(t, findStatement(t, statements, "events:PutEvents"), "Resource")
	assertImport(t, publish, "fincard-event-bus-arn-${EnvironmentName}")

	// The DLQ grant must be conditional: the export only exists when sqs.yaml was deployed.
	var dlqStatement *yaml.Node
	for _, statement := range statements {
		if statement.Tag == "!If" {
			dlqStatement = statement
			break
		}
	}
	if dlqStatement == nil {
		t.Fatal("the sqs:SendMessage statement must be wrapped in !If [HasDLQ, ...]")
	}
	then, elseValue := requireIfBranch(t, dlqStatement, "HasDLQ")
	assertScalar(t, requireMappingValue(t, then, "Action"), "!!str", "sqs:SendMessage")
	assertScalar(t, requireMappingValue(t, then, "Effect"), "!!str", "Allow")
	assertImport(t, requireMappingValue(t, then, "Resource"),
		"fincard-event-bus-dlq-arn-${EnvironmentName}")
	assertNoValue(t, elseValue, "the !If else arm of the sqs:SendMessage statement")
}

// TestPipeDeadLetterConfigIsConditional asserts the pipe target attaches the DLQ only when
// EnableDLQ is true, and still retries three times regardless.
func TestPipeDeadLetterConfigIsConditional(t *testing.T) {
	root := loadPipeTemplate(t)
	props := properties(t, resource(t, root, "OutboxPipe"))
	targetParams := requireMappingValue(t, props, "TargetParameters")

	dlq := requireMappingValue(t, targetParams, "DeadLetterConfig")
	then, elseValue := requireIfBranch(t, dlq, "HasDLQ")
	assertImport(t, requireMappingValue(t, then, "Arn"), "fincard-event-bus-dlq-arn-${EnvironmentName}")
	assertNoValue(t, elseValue, "the !If else arm of DeadLetterConfig")
}
