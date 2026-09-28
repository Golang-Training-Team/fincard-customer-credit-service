#!/bin/bash
set -eo pipefail

export CONFIG="${CONFIG:-local}"
source "config/settings.cfg"
[ -f "config/local/settings.cfg" ] && source "config/local/settings.cfg"

AWS_CMD="aws --endpoint-url ${AWS_ENDPOINT:-http://localhost:4566} --region ${AWS_REGION:-ap-southeast-1}"
CARD_QUEUE_NAME="card-application-events-queue"
PROFILE_QUEUE_NAME="customer-profile-events-queue"
# Mirrors fincard-infra cloudformation/messaging.yaml: fincard-event-bus-${EnvironmentName}
EVENT_BUS_NAME="fincard-event-bus-local"
# Mirrors fincard-infra cloudformation/messaging.yaml: fincard-event-bus-dlq-${EnvironmentName}
DLQ_NAME="fincard-event-bus-dlq-local"
TARGETS_FILE=".tmp-eventbridge-targets.json"
trap 'rm -f "$TARGETS_FILE"' EXIT

queue_details() {
    local queue_name="$1"
    local queue_url
    queue_url=$($AWS_CMD sqs get-queue-url --queue-name "$queue_name" --query 'QueueUrl' --output text | tr -d '\r')
    local queue_arn
    queue_arn=$($AWS_CMD sqs get-queue-attributes \
        --queue-url "$queue_url" \
        --attribute-names QueueArn \
        --query 'Attributes.QueueArn' \
        --output text | tr -d '\r')
    printf '%s|%s' "$queue_url" "$queue_arn"
}

create_rule() {
    local rule_name="$1"
    local event_source="$2"
    local detail_type="$3"
    local queue_arn="$4"

    if $AWS_CMD events describe-rule --name "$rule_name" --event-bus-name "$EVENT_BUS_NAME" >/dev/null 2>&1; then
        echo "Rule '$rule_name' already exists on bus '$EVENT_BUS_NAME'. Skipping creation."
    else
        echo "Creating EventBridge rule '$rule_name' on bus '$EVENT_BUS_NAME'..."
        $AWS_CMD events put-rule \
            --name "$rule_name" \
            --event-pattern "{\"source\":[\"$event_source\"],\"detail-type\":[\"$detail_type\"]}" \
            --state ENABLED \
            --event-bus-name "$EVENT_BUS_NAME" >/dev/null
        echo "Rule '$rule_name' created successfully."
    fi

    # EventBridge delivery failures use the shared DLQ. The JSON is passed via a
    # file because awscli shorthand parsing splits nested JSON on commas.
    cat > "$TARGETS_FILE" <<EOF
[
  {
    "Id": "1",
    "Arn": "$queue_arn",
    "DeadLetterConfig": {"Arn": "$DLQ_ARN"},
    "RetryPolicy": {"MaximumRetryAttempts": 3, "MaximumEventAgeInSeconds": 86400}
  }
]
EOF

    $AWS_CMD events put-targets \
        --rule "$rule_name" \
        --event-bus-name "$EVENT_BUS_NAME" \
        --targets "file://$TARGETS_FILE" >/dev/null
    echo "Target bound to rule '$rule_name' (dead-letter queue -> $DLQ_NAME)."
}

create_local_outbox_pipe() {
    local pipe_name="$1"
    local detail_type="$2"
    local queue_arn="$3"
    local stream_arn="$4"
    local role_arn="arn:aws:iam::000000000000:role/outbox-pipe-role"
    local source_parameters
    source_parameters=$(printf '{"DynamoDBStreamParameters":{"StartingPosition":"TRIM_HORIZON","BatchSize":10},"FilterCriteria":{"Filters":[{"Pattern":"{\\"eventName\\":[\\"INSERT\\"],\\"dynamodb\\":{\\"NewImage\\":{\\"DetailType\\":{\\"S\\":[\\"%s\\"]}}}}"}]}}' "$detail_type")

    if $AWS_CMD pipes get-pipe --name "$pipe_name" >/dev/null 2>&1; then
        echo "Pipe '$pipe_name' already exists. Skipping creation."
        return
    fi

    echo "Creating LocalStack outbox pipe '$pipe_name'..."
    $AWS_CMD pipes create-pipe \
        --name "$pipe_name" \
        --role-arn "$role_arn" \
        --source "$stream_arn" \
        --target "$queue_arn" \
        --source-parameters "$source_parameters" \
        --target-parameters '{"InputTemplate":"<$.dynamodb.NewImage.Payload.S>"}' >/dev/null
}

echo "=== Initializing EventBridge in LocalStack ==="

if $AWS_CMD events describe-event-bus --name "$EVENT_BUS_NAME" >/dev/null 2>&1; then
    echo "Event bus '$EVENT_BUS_NAME' already exists. Skipping creation."
else
    echo "Creating custom event bus '$EVENT_BUS_NAME'..."
    $AWS_CMD events create-event-bus --name "$EVENT_BUS_NAME" >/dev/null
    echo "Event bus '$EVENT_BUS_NAME' created successfully."
fi

IFS='|' read -r CARD_QUEUE_URL CARD_QUEUE_ARN <<< "$(queue_details "$CARD_QUEUE_NAME")"
IFS='|' read -r PROFILE_QUEUE_URL PROFILE_QUEUE_ARN <<< "$(queue_details "$PROFILE_QUEUE_NAME")"
DLQ_URL=$($AWS_CMD sqs get-queue-url --queue-name "$DLQ_NAME" --query 'QueueUrl' --output text | tr -d '\r')
DLQ_ARN=$($AWS_CMD sqs get-queue-attributes --queue-url "$DLQ_URL" --attribute-names QueueArn --query 'Attributes.QueueArn' --output text | tr -d '\r')
echo "Card application queue: $CARD_QUEUE_URL"
echo "Customer profile queue: $PROFILE_QUEUE_URL"
echo "Event delivery DLQ ARN: $DLQ_ARN"

create_rule "card-application-approved-rule" "fincard-customer-credit-service" "CardApplicationApproved" "$CARD_QUEUE_ARN"
create_rule "customer-profile-reviewed-rule" "fincard.customer-credit" "CustomerProfileReviewed" "$PROFILE_QUEUE_ARN"

rm -f "$TARGETS_FILE"
trap - EXIT

echo "=== Initializing Outbox Pipes in LocalStack ==="
STREAM_ARN=$($AWS_CMD dynamodbstreams list-streams \
    --table-name "$DYNAMODB_OUTBOX_TABLE" \
    --query 'Streams[0].StreamArn' \
    --output text | tr -d '\r')

if [ "$STREAM_ARN" = "None" ] || [ -z "$STREAM_ARN" ]; then
    echo "Warning: Stream ARN not found for $DYNAMODB_OUTBOX_TABLE. Pipe creation skipped."
    exit 0
fi

echo "Outbox stream ARN: $STREAM_ARN"

# Remove the old unfiltered local pipe so it cannot duplicate or misroute events.
if $AWS_CMD pipes get-pipe --name "outbox-pipe" >/dev/null 2>&1; then
    echo "Removing legacy unfiltered pipe 'outbox-pipe'..."
    $AWS_CMD pipes stop-pipe --name "outbox-pipe" >/dev/null 2>&1 || true
    for _ in {1..30}; do
        PIPE_STATE=$($AWS_CMD pipes get-pipe --name "outbox-pipe" --query 'CurrentState' --output text | tr -d '\r')
        if [ "$PIPE_STATE" = "STOPPED" ]; then
            break
        fi
        sleep 1
    done
    $AWS_CMD pipes delete-pipe --name "outbox-pipe" >/dev/null
fi

# LocalStack pipes target SQS directly because its EventBridge bus target does not
# reliably support a dynamic detail type and input template. Production continues
# to route the outbox stream through EventBridge.
create_local_outbox_pipe \
    "card-application-approved-outbox-pipe" \
    "CardApplicationApproved" \
    "$CARD_QUEUE_ARN" \
    "$STREAM_ARN"
create_local_outbox_pipe \
    "customer-profile-reviewed-outbox-pipe" \
    "CustomerProfileReviewed" \
    "$PROFILE_QUEUE_ARN" \
    "$STREAM_ARN"

echo "EventBridge and outbox pipes initialized successfully."
