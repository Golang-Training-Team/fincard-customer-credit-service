#!/bin/bash
set -eo pipefail

export CONFIG="${CONFIG:-local}"
source "config/settings.cfg"
[ -f "config/local/settings.cfg" ] && source "config/local/settings.cfg"

AWS_CMD="aws --endpoint-url ${AWS_ENDPOINT:-http://localhost:4566} --region ${AWS_REGION:-ap-southeast-1}"
QUEUE_NAME="card-application-events-queue"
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

# Idempotency guard: skip creation when the main queue already exists.
if $AWS_CMD sqs get-queue-url --queue-name "$QUEUE_NAME" >/dev/null 2>&1; then
    echo "Queue '$QUEUE_NAME' already exists. Skipping creation."
    QUEUE_URL=$($AWS_CMD sqs get-queue-url --queue-name "$QUEUE_NAME" --query 'QueueUrl' --output text | tr -d '\r')
else
    echo "Creating SQS queue '$QUEUE_NAME'..."
    QUEUE_URL=$($AWS_CMD sqs create-queue --queue-name "$QUEUE_NAME" --query 'QueueUrl' --output text | tr -d '\r')
    echo "Queue created at: $QUEUE_URL"
fi

QUEUE_ARN=$($AWS_CMD sqs get-queue-attributes --queue-url "$QUEUE_URL" --attribute-names QueueArn --query 'Attributes.QueueArn' --output text | tr -d '\r')
echo "Queue ARN is: $QUEUE_ARN"

# set-queue-attributes is declarative, so re-applying the redrive policy on every run.
# awscli shorthand parser splits --attributes on commas, so pass policy via file://
# Using a relative path in current workspace so both WSL and Windows aws.exe can access it.
REDRIVE_POLICY_FILE=".tmp-redrive-policy.json"
trap 'rm -f "$REDRIVE_POLICY_FILE"' EXIT

cat <<EOF > "$REDRIVE_POLICY_FILE"
{"RedrivePolicy": "{\"deadLetterTargetArn\":\"$DLQ_ARN\",\"maxReceiveCount\":\"3\"}"}
EOF

$AWS_CMD sqs set-queue-attributes \
    --queue-url "$QUEUE_URL" \
    --attributes "file://$REDRIVE_POLICY_FILE" >/dev/null

echo "Redrive policy on '$QUEUE_NAME' now targets '$DLQ_NAME'."

echo "SQS initialized successfully."