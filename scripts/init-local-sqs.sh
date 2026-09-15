#!/bin/bash
set -eo pipefail

export CONFIG="${CONFIG:-local}"
source "config/settings.cfg"
[ -f "config/local/settings.cfg" ] && source "config/local/settings.cfg"

AWS_CMD="aws --endpoint-url ${AWS_ENDPOINT:-http://localhost:4566} --region ${AWS_REGION:-ap-southeast-1}"
QUEUE_NAME="card-application-events-queue"

echo "=== Initializing SQS in LocalStack ==="

echo "Creating SQS queue '$QUEUE_NAME'..."
QUEUE_URL=$($AWS_CMD sqs create-queue --queue-name "$QUEUE_NAME" --query 'QueueUrl' --output text)
echo "Queue created at: $QUEUE_URL"

QUEUE_ARN=$($AWS_CMD sqs get-queue-attributes --queue-url "$QUEUE_URL" --attribute-names QueueArn --query 'Attributes.QueueArn' --output text)
echo "Queue ARN is: $QUEUE_ARN"

echo "SQS initialized successfully."
