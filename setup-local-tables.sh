#!/usr/bin/env bash
# setup-local-tables.sh — Initialize DynamoDB Single-Table Schema in LocalStack
set -euo pipefail

# Ensure user-installed AWS CLI binary is in PATH
export PATH="$PATH:$HOME/.local/bin"

# Configuration variables
ENDPOINT_URL="${AWS_ENDPOINT_URL:-http://localhost:4566}"
REGION="${AWS_DEFAULT_REGION:-ap-southeast-1}"
APP_NAME="${APP_NAME:-fincard-customer-credit-service}"
ENV="${ENV:-dev}"
TABLE_NAME="${TABLE_NAME:-${APP_NAME}-single-table-${ENV}}"

# AWS CLI dummy credentials for LocalStack
export AWS_ACCESS_KEY_ID="test"
export AWS_SECRET_ACCESS_KEY="test"
export AWS_DEFAULT_REGION="${REGION}"

echo "=================================================="
echo "Initializing DynamoDB Single-Table Schema"
echo "Endpoint : ${ENDPOINT_URL}"
echo "Region   : ${REGION}"
echo "Table    : ${TABLE_NAME}"
echo "=================================================="

# Check connection to LocalStack DynamoDB
echo "Checking LocalStack DynamoDB connection..."
aws --endpoint-url="${ENDPOINT_URL}" --region="${REGION}" dynamodb list-tables --no-cli-pager

# Check if table exists before creating
if aws --endpoint-url="${ENDPOINT_URL}" --region="${REGION}" dynamodb describe-table --table-name "${TABLE_NAME}" --no-cli-pager >/dev/null 2>&1; then
  echo "Table '${TABLE_NAME}' already exists — skipping creation."
else
  echo "Creating Single-Table '${TABLE_NAME}'..."
  aws --endpoint-url="${ENDPOINT_URL}" --region="${REGION}" dynamodb create-table \
    --table-name "${TABLE_NAME}" \
    --attribute-definitions \
      AttributeName=PK,AttributeType=S \
      AttributeName=SK,AttributeType=S \
      AttributeName=GSI1PK,AttributeType=S \
      AttributeName=GSI1SK,AttributeType=S \
    --key-schema \
      AttributeName=PK,KeyType=HASH \
      AttributeName=SK,KeyType=RANGE \
    --global-secondary-indexes \
      "[
        {
          \"IndexName\": \"GSI1\",
          \"KeySchema\": [
            {\"AttributeName\": \"GSI1PK\", \"KeyType\": \"HASH\"},
            {\"AttributeName\": \"GSI1SK\", \"KeyType\": \"RANGE\"}
          ],
          \"Projection\": {
            \"ProjectionType\": \"ALL\"
          }
        }
      ]" \
    --billing-mode PAY_PER_REQUEST \
    --no-cli-pager

  echo "Table '${TABLE_NAME}' created successfully."
fi

# Verify existing tables in LocalStack
echo "=================================================="
echo "Verifying local DynamoDB tables:"
aws --endpoint-url="${ENDPOINT_URL}" --region="${REGION}" dynamodb list-tables --output table --no-cli-pager
echo "=================================================="