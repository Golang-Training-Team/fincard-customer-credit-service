#!/bin/bash
set -eo pipefail

export CONFIG="${CONFIG:-local}"
source "config/settings.cfg"
[ -f "config/local/settings.cfg" ] && source "config/local/settings.cfg"

AWS_CMD="aws --endpoint-url ${AWS_ENDPOINT:-http://localhost:4566} --region ${AWS_REGION:-ap-southeast-1}"
CARD_QUEUE_NAME="card-application-events-queue"
PROFILE_QUEUE_NAME="customer-profile-events-queue"
# Mirrors fincard-infra cloudformation/messaging.yaml: fincard-event-bus-dlq-${EnvironmentName}
DLQ_NAME="fincard-event-bus-dlq-local"

echo "=== Initializing SQS in LocalStack ==="

# Idempotency guard: skip creation when the DLQ already exists.
if $AWS_CMD sqs get-queue-url --queue-name "$DLQ_NAME" >/dev/null 2>&1; then
    echo "DLQ '$DLQ_NAME' already exists. Skipping creation."
    DLQ_URL=$($AWS_CMD sqs get-queue-url --queue-name "$DLQ_NAME" --query 'QueueUrl' --output text | tr -d '\r')
else
    echo "Creating SQS DLQ '$DLQ_NAME'..."
    DLQ_URL=$($AWS_CMD sqs create-queue --queue-name "$DLQ_NAME" --query 'QueueUrl' --output text | tr -d '\r')
    echo "DLQ created at: $DLQ_URL"
fi

DLQ_ARN=$($AWS_CMD sqs get-queue-attributes --queue-url "$DLQ_URL" --attribute-names QueueArn --query 'Attributes.QueueArn' --output text | tr -d '\r')
echo "DLQ ARN is: $DLQ_ARN"

REDRIVE_POLICY_FILE=".tmp-redrive-policy.json"
trap 'rm -f "$REDRIVE_POLICY_FILE"' EXIT

create_queue() {
    local queue_name="$1"
    local queue_url

    if $AWS_CMD sqs get-queue-url --queue-name "$queue_name" >/dev/null 2>&1; then
        echo "Queue '$queue_name' already exists. Skipping creation."
        queue_url=$($AWS_CMD sqs get-queue-url --queue-name "$queue_name" --query 'QueueUrl' --output text | tr -d '\r')
    else
        echo "Creating SQS queue '$queue_name'..."
        queue_url=$($AWS_CMD sqs create-queue --queue-name "$queue_name" --query 'QueueUrl' --output text | tr -d '\r')
        echo "Queue created at: $queue_url"
    fi

    # awscli shorthand parsing splits inline JSON on commas, so use a file.
    cat <<EOF > "$REDRIVE_POLICY_FILE"
{"RedrivePolicy": "{\"deadLetterTargetArn\":\"$DLQ_ARN\",\"maxReceiveCount\":\"5\"}"}
EOF

    $AWS_CMD sqs set-queue-attributes \
        --queue-url "$queue_url" \
        --attributes "file://$REDRIVE_POLICY_FILE" >/dev/null
    echo "Redrive policy on '$queue_name' now targets '$DLQ_NAME'."
}

create_queue "$CARD_QUEUE_NAME"
create_queue "$PROFILE_QUEUE_NAME"

rm -f "$REDRIVE_POLICY_FILE"
trap - EXIT

echo "SQS initialized successfully."
