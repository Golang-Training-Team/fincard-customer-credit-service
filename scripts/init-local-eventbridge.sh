#!/bin/bash
set -eo pipefail

export CONFIG="${CONFIG:-local}"
source "config/settings.cfg"
[ -f "config/local/settings.cfg" ] && source "config/local/settings.cfg"

AWS_CMD="aws --endpoint-url ${AWS_ENDPOINT:-http://localhost:4566} --region ${AWS_REGION:-ap-southeast-1}"
QUEUE_NAME="card-application-events-queue"
# Mirrors fincard-infra cloudformation/messaging.yaml: fincard-event-bus-${EnvironmentName}
EVENT_BUS_NAME="fincard-event-bus-local"
# Mirrors fincard-infra cloudformation/messaging.yaml: fincard-event-bus-dlq-${EnvironmentName}
DLQ_NAME="fincard-event-bus-dlq-local"
RULE_NAME="card-application-approved-rule"

echo "=== Initializing EventBridge in LocalStack ==="

# Idempotency guard: only create the custom bus when it is missing.
if $AWS_CMD events describe-event-bus --name "$EVENT_BUS_NAME" >/dev/null 2>&1; then
    echo "Event bus '$EVENT_BUS_NAME' already exists. Skipping creation."
else
    echo "Creating custom event bus '$EVENT_BUS_NAME'..."
    $AWS_CMD events create-event-bus --name "$EVENT_BUS_NAME" >/dev/null
    echo "Event bus '$EVENT_BUS_NAME' created successfully."
fi

echo "Retrieving SQS queue ARN for '$QUEUE_NAME'..."
QUEUE_URL=$($AWS_CMD sqs get-queue-url --queue-name "$QUEUE_NAME" --query 'QueueUrl' --output text | tr -d '\r')
QUEUE_ARN=$($AWS_CMD sqs get-queue-attributes --queue-url "$QUEUE_URL" --attribute-names QueueArn --query 'Attributes.QueueArn' --output text | tr -d '\r')
echo "Queue ARN is: $QUEUE_ARN"

# FINCARD-75: the DLQ must also catch EventBridge delivery failures, not only consumer
# failures. The queue's redrive policy covers consumers; the target's DeadLetterConfig
# covers EventBridge itself, so a failed delivery lands in the DLQ instead of being dropped.
DLQ_URL=$($AWS_CMD sqs get-queue-url --queue-name "$DLQ_NAME" --query 'QueueUrl' --output text | tr -d '\r')
DLQ_ARN=$($AWS_CMD sqs get-queue-attributes --queue-url "$DLQ_URL" --attribute-names QueueArn --query 'Attributes.QueueArn' --output text | tr -d '\r')
echo "DLQ ARN is: $DLQ_ARN"

# Idempotency guard: put-rule is declarative, but log the existing state for a clear run trace.
if $AWS_CMD events describe-rule --name "$RULE_NAME" --event-bus-name "$EVENT_BUS_NAME" >/dev/null 2>&1; then
    echo "Rule '$RULE_NAME' already exists on bus '$EVENT_BUS_NAME'. Skipping creation."
else
    echo "Creating EventBridge rule '$RULE_NAME' on bus '$EVENT_BUS_NAME'..."
    $AWS_CMD events put-rule \
        --name "$RULE_NAME" \
        --event-pattern "{\"source\":[\"fincard-customer-credit-service\"],\"detail-type\":[\"CardApplicationApproved\"]}" \
        --state ENABLED \
        --event-bus-name "$EVENT_BUS_NAME" >/dev/null
    echo "Rule '$RULE_NAME' created successfully."
fi

# put-targets is idempotent for a given target Id, so it is safe to re-apply on every run.
# The target JSON is passed via a file: awscli's shorthand parser splits --targets on
# commas, which would truncate DeadLetterConfig/RetryPolicy mid-value.
TARGETS_FILE=".tmp-eventbridge-targets.json"
trap 'rm -f "$TARGETS_FILE"' EXIT
cat > "$TARGETS_FILE" <<EOF
[
  {
    "Id": "1",
    "Arn": "$QUEUE_ARN",
    "DeadLetterConfig": {"Arn": "$DLQ_ARN"},
    "RetryPolicy": {"MaximumRetryAttempts": 3, "MaximumEventAgeInSeconds": 86400}
  }
]
EOF

echo "Adding SQS queue as target to EventBridge rule..."
$AWS_CMD events put-targets \
    --rule "$RULE_NAME" \
    --event-bus-name "$EVENT_BUS_NAME" \
    --targets "file://$TARGETS_FILE" >/dev/null
echo "Target bound to rule '$RULE_NAME' (deadLetterConfig -> $DLQ_NAME)."

echo "=== Initializing Outbox Pipe in LocalStack ==="
echo "Retrieving DynamoDB Stream ARN for '$DYNAMODB_OUTBOX_TABLE'..."
STREAM_ARN=$($AWS_CMD dynamodbstreams list-streams --table-name "$DYNAMODB_OUTBOX_TABLE" --query 'Streams[0].StreamArn' --output text | tr -d '\r')

if [ "$STREAM_ARN" != "None" ] && [ -n "$STREAM_ARN" ]; then
    echo "Stream ARN is: $STREAM_ARN"
    echo "Creating EventBridge Pipe for Outbox..."
    ROLE_ARN="arn:aws:iam::000000000000:role/outbox-pipe-role"
    
    # Check if pipe exists
    if $AWS_CMD pipes get-pipe --name "outbox-pipe" >/dev/null 2>&1; then
        echo "Pipe 'outbox-pipe' already exists. Skipping creation."
    else
        # NOTE: On LocalStack, the Pipe target points directly to SQS because LocalStack
        # has a known bug with InputTemplate and dynamic EventBridgeEventBusParameters.
        # On production (AWS), the target is the EventBridge Bus (see cloudformation/pipe.yaml),
        # and the EventBridge Rule routes events from the bus to SQS.
        $AWS_CMD pipes create-pipe \
            --name "outbox-pipe" \
            --role-arn "$ROLE_ARN" \
            --source "$STREAM_ARN" \
            --target "$QUEUE_ARN" \
            --source-parameters '{"DynamoDBStreamParameters":{"StartingPosition":"TRIM_HORIZON","BatchSize":10}}' >/dev/null
        echo "Pipe created successfully."
    fi
else
    echo "Warning: Stream ARN not found for $DYNAMODB_OUTBOX_TABLE. Pipe creation skipped."
fi

echo "EventBridge initialized successfully."