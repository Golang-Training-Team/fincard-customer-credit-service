#!/bin/bash
set -euo pipefail

# Variables with repo-aligned naming and backward-compatibility fallbacks
ENDPOINT="${AWS_ENDPOINT:-${AWS_LOCAL_ENDPOINT:-${ENDPOINT_URL:-http://localhost:4566}}}"
TABLE_NAME="${DYNAMODB_TABLE:-${TABLE_NAME:-fincard-customer-applications-dev}}"
REGION="${AWS_REGION:-${AWS_DEFAULT_REGION:-ap-southeast-1}}"

# Check if table already exists
if aws dynamodb describe-table \
  --table-name "$TABLE_NAME" \
  --endpoint-url "$ENDPOINT" \
  --region "$REGION" > /dev/null 2>&1; then
  echo "Table '$TABLE_NAME' already exists. Skipping creation."
  exit 0
fi

echo "Creating table '$TABLE_NAME' on LocalStack ($ENDPOINT) in region '$REGION'..."
aws dynamodb create-table \
  --table-name "$TABLE_NAME" \
  --attribute-definitions \
    AttributeName=PK,AttributeType=S \
    AttributeName=SK,AttributeType=S \
    AttributeName=GSI1PK,AttributeType=S \
    AttributeName=GSI1SK,AttributeType=S \
  --key-schema \
    AttributeName=PK,KeyType=HASH \
    AttributeName=SK,KeyType=RANGE \
  --global-secondary-indexes '[
    {
      "IndexName": "GSI1",
      "KeySchema": [
        { "AttributeName": "GSI1PK", "KeyType": "HASH" },
        { "AttributeName": "GSI1SK", "KeyType": "RANGE" }
      ],
      "Projection": { "ProjectionType": "ALL" }
    }
  ]' \
  --billing-mode PAY_PER_REQUEST \
  --endpoint-url "$ENDPOINT" \
  --region "$REGION"

echo "Table '$TABLE_NAME' created successfully."