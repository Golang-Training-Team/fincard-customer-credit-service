#!/bin/bash
set -eo pipefail

export CONFIG="${CONFIG:-local}"
source "config/settings.cfg"
[ -f "config/local/settings.cfg" ] && source "config/local/settings.cfg"

AWS_CMD="aws --endpoint-url ${AWS_ENDPOINT:-http://localhost:4566} --region ${AWS_REGION:-ap-southeast-1}"

echo "=== Initializing SQS in LocalStack ==="

create_queue() {
    local queue_name="$1"
    echo "Creating SQS queue '$queue_name' if needed..."
    local queue_url
    queue_url=$($AWS_CMD sqs create-queue --queue-name "$queue_name" --query 'QueueUrl' --output text)
    echo "Queue is available at: $queue_url"
}

create_queue "card-application-events-queue"
create_queue "customer-profile-events-queue"

echo "SQS initialized successfully."
