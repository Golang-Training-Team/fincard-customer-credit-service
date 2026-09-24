#!/bin/bash
set -eo pipefail

export CONFIG="${CONFIG:-local}"
source "config/settings.cfg"
[ -f "config/local/settings.cfg" ] && source "config/local/settings.cfg"

AWS_CMD="aws --endpoint-url ${AWS_ENDPOINT:-http://localhost:4566} --region ${AWS_REGION:-ap-southeast-1}"
CARD_QUEUE_NAME="card-application-events-queue"
PROFILE_QUEUE_NAME="customer-profile-events-queue"

queue_details() {
    local queue_name="$1"
    local queue_url
    queue_url=$($AWS_CMD sqs get-queue-url --queue-name "$queue_name" --query 'QueueUrl' --output text)
    local queue_arn
    queue_arn=$($AWS_CMD sqs get-queue-attributes \
        --queue-url "$queue_url" \
        --attribute-names QueueArn \
        --query 'Attributes.QueueArn' \
        --output text)
    printf '%s|%s' "$queue_url" "$queue_arn"
}

create_rule() {
    local rule_name="$1"
    local detail_type="$2"
    local queue_arn="$3"

    echo "Creating EventBridge rule '$rule_name'..."
    $AWS_CMD events put-rule \
        --name "$rule_name" \
        --event-pattern "{\"source\":[\"fincard-customer-credit-service\"],\"detail-type\":[\"$detail_type\"]}" \
        --state ENABLED \
        --event-bus-name "default" >/dev/null

    $AWS_CMD events put-targets \
        --rule "$rule_name" \
        --event-bus-name "default" \
        --targets "Id"="1","Arn"="$queue_arn" >/dev/null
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

IFS='|' read -r CARD_QUEUE_URL CARD_QUEUE_ARN <<< "$(queue_details "$CARD_QUEUE_NAME")"
IFS='|' read -r PROFILE_QUEUE_URL PROFILE_QUEUE_ARN <<< "$(queue_details "$PROFILE_QUEUE_NAME")"
echo "Card application queue: $CARD_QUEUE_URL"
echo "Customer profile queue: $PROFILE_QUEUE_URL"

create_rule "card-application-approved-rule" "CardApplicationApproved" "$CARD_QUEUE_ARN"
create_rule "customer-profile-reviewed-rule" "CustomerProfileReviewed" "$PROFILE_QUEUE_ARN"

echo "=== Initializing Outbox Pipes in LocalStack ==="
STREAM_ARN=$($AWS_CMD dynamodbstreams list-streams \
    --table-name "$DYNAMODB_OUTBOX_TABLE" \
    --query 'Streams[0].StreamArn' \
    --output text)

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
        PIPE_STATE=$($AWS_CMD pipes get-pipe --name "outbox-pipe" --query 'CurrentState' --output text)
        if [ "$PIPE_STATE" = "STOPPED" ]; then
            break
        fi
        sleep 1
    done
    $AWS_CMD pipes delete-pipe --name "outbox-pipe" >/dev/null
fi

# LocalStack pipes target SQS directly because its EventBridge bus target does not
# reliably support a dynamic detail type and input template. Production continues
# to use cloudformation/pipe.yaml to route the same outbox stream to EventBridge.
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
