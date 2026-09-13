#!/bin/bash
set -eo pipefail

export CONFIG="${CONFIG:-local}"
source "config/settings.cfg"
[ -f "config/local/settings.cfg" ] && source "config/local/settings.cfg"

AWS_CMD="aws --endpoint-url ${AWS_ENDPOINT:-http://localhost:4566} --region ${AWS_REGION:-ap-southeast-1}"
QUEUE_NAME="card-application-events-queue"

echo "=== Initializing EventBridge in LocalStack ==="

echo "Retrieving SQS queue ARN for '$QUEUE_NAME'..."
QUEUE_URL=$($AWS_CMD sqs get-queue-url --queue-name "$QUEUE_NAME" --query 'QueueUrl' --output text)
QUEUE_ARN=$($AWS_CMD sqs get-queue-attributes --queue-url "$QUEUE_URL" --attribute-names QueueArn --query 'Attributes.QueueArn' --output text)
echo "Queue ARN is: $QUEUE_ARN"

echo "Creating EventBridge rule..."
$AWS_CMD events put-rule \
    --name "card-application-approved-rule" \
    --event-pattern "{\"source\":[\"fincard-customer-credit-service\"],\"detail-type\":[\"CardApplicationApproved\"]}" \
    --state ENABLED \
    --event-bus-name "default" >/dev/null

echo "Adding SQS queue as target to EventBridge rule..."
$AWS_CMD events put-targets \
    --rule "card-application-approved-rule" \
    --event-bus-name "default" \
    --targets "Id"="1","Arn"="$QUEUE_ARN" >/dev/null

echo "EventBridge initialized successfully."
