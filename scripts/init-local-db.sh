#!/bin/bash
set -eo pipefail

export CONFIG="${CONFIG:-local}"
source "config/settings.cfg"
[ -f "config/local/settings.cfg" ] && source "config/local/settings.cfg"

echo "=== Initializing DynamoDB table in LocalStack ==="
if aws dynamodb describe-table --table-name "$DYNAMODB_TABLE" --endpoint-url "$AWS_ENDPOINT" --region "$AWS_REGION" >/dev/null 2>&1; then
    echo "Table '$DYNAMODB_TABLE' already exists. Skipping creation."
else
    echo "Creating table '$DYNAMODB_TABLE' on LocalStack ($AWS_ENDPOINT)..."
    aws dynamodb create-table \
        --table-name "$DYNAMODB_TABLE" \
        --attribute-definitions \
            AttributeName=PK,AttributeType=S \
            AttributeName=SK,AttributeType=S \
            AttributeName=GSI1PK,AttributeType=S \
            AttributeName=GSI1SK,AttributeType=S \
        --key-schema \
            AttributeName=PK,KeyType=HASH \
            AttributeName=SK,KeyType=RANGE \
        --global-secondary-indexes '[{"IndexName":"GSI1","KeySchema":[{"AttributeName":"GSI1PK","KeyType":"HASH"},{"AttributeName":"GSI1SK","KeyType":"RANGE"}],"Projection":{"ProjectionType":"ALL"}}]' \
        --billing-mode PAY_PER_REQUEST \
        --endpoint-url "$AWS_ENDPOINT" \
        --region "$AWS_REGION" >/dev/null
    echo "Table '$DYNAMODB_TABLE' created successfully."
fi

echo "=== Initializing Shared Data DynamoDB table in LocalStack ==="
if aws dynamodb describe-table --table-name "$DYNAMODB_SHARED_DATA_TABLE" --endpoint-url "$AWS_ENDPOINT" --region "$AWS_REGION" >/dev/null 2>&1; then
    echo "Table '$DYNAMODB_SHARED_DATA_TABLE' already exists. Skipping creation."
else
    echo "Creating table '$DYNAMODB_SHARED_DATA_TABLE' on LocalStack ($AWS_ENDPOINT)..."
    aws dynamodb create-table \
        --table-name "$DYNAMODB_SHARED_DATA_TABLE" \
        --attribute-definitions \
            AttributeName=PK,AttributeType=S \
            AttributeName=SK,AttributeType=S \
            AttributeName=GSI1PK,AttributeType=S \
            AttributeName=GSI1SK,AttributeType=S \
        --key-schema \
            AttributeName=PK,KeyType=HASH \
            AttributeName=SK,KeyType=RANGE \
        --global-secondary-indexes '[{"IndexName":"GSI1","KeySchema":[{"AttributeName":"GSI1PK","KeyType":"HASH"},{"AttributeName":"GSI1SK","KeyType":"RANGE"}],"Projection":{"ProjectionType":"ALL"}}]' \
        --billing-mode PAY_PER_REQUEST \
        --endpoint-url "$AWS_ENDPOINT" \
        --region "$AWS_REGION" >/dev/null
    echo "Table '$DYNAMODB_SHARED_DATA_TABLE' created successfully."
fi

echo "=== Initializing Outbox DynamoDB table in LocalStack ==="
if aws dynamodb describe-table --table-name "$DYNAMODB_OUTBOX_TABLE" --endpoint-url "$AWS_ENDPOINT" --region "$AWS_REGION" >/dev/null 2>&1; then
    echo "Table '$DYNAMODB_OUTBOX_TABLE' already exists. Skipping creation."
else
    echo "Creating table '$DYNAMODB_OUTBOX_TABLE' on LocalStack ($AWS_ENDPOINT)..."
    aws dynamodb create-table \
        --table-name "$DYNAMODB_OUTBOX_TABLE" \
        --attribute-definitions \
            AttributeName=PK,AttributeType=S \
            AttributeName=SK,AttributeType=S \
        --key-schema \
            AttributeName=PK,KeyType=HASH \
            AttributeName=SK,KeyType=RANGE \
        --billing-mode PAY_PER_REQUEST \
        --stream-specification StreamEnabled=true,StreamViewType=NEW_IMAGE \
        --endpoint-url "$AWS_ENDPOINT" \
        --region "$AWS_REGION" >/dev/null
    echo "Table '$DYNAMODB_OUTBOX_TABLE' created successfully."
fi
