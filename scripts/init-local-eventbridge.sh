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

echo "=== Initializing Outbox Pipe in LocalStack ==="
echo "Retrieving DynamoDB Stream ARN for '$DYNAMODB_OUTBOX_TABLE'..."
STREAM_ARN=$($AWS_CMD dynamodbstreams list-streams --table-name "$DYNAMODB_OUTBOX_TABLE" --query 'Streams[0].StreamArn' --output text)

if [ "$STREAM_ARN" != "None" ] && [ -n "$STREAM_ARN" ]; then
    echo "Stream ARN is: $STREAM_ARN"
    echo "Creating EventBridge Pipe for Outbox..."
    ROLE_ARN="arn:aws:iam::000000000000:role/outbox-pipe-role"
    
    # Check if pipe exists
    if $AWS_CMD pipes get-pipe --name "outbox-pipe" >/dev/null 2>&1; then
        echo "Pipe 'outbox-pipe' already exists. Skipping creation."
    else
        $AWS_CMD pipes create-pipe \
            --name "outbox-pipe" \
            --role-arn "$ROLE_ARN" \
            --source "$STREAM_ARN" \
            # NOTE: On LocalStack, the Pipe target points directly to SQS because LocalStack
            # has a known bug with InputTemplate and dynamic EventBridgeEventBusParameters.
            # On production (AWS), the target is the EventBridge Bus (see cloudformation/pipe.yaml),
            # and the EventBridge Rule routes events from the bus to SQS.
            --target "$QUEUE_ARN" \
            --source-parameters '{"DynamoDBStreamParameters":{"StartingPosition":"TRIM_HORIZON","BatchSize":10}}' >/dev/null
        echo "Pipe created successfully."
    fi
else
    echo "Warning: Stream ARN not found for $DYNAMODB_OUTBOX_TABLE. Pipe creation skipped."
fi

echo "EventBridge initialized successfully."
