.PHONY: lint test build deploy deploy-ecr build-image push-image deploy-infra local-up local-down local-db-init local-db-reset help

CONFIG ?= dev
GOLANGCI_LINT_VERSION ?= latest
GO_IMAGE ?= golang:1.25.12
LINT_IMAGE ?= golangci/golangci-lint:$(GOLANGCI_LINT_VERSION)
DOCKER_RUN = docker run --rm \
	-v "$(PWD):/app" \
	-v "$(HOME)/.ssh:/root/.ssh:ro" \
	-v "$(HOME)/.gitconfig:/root/.gitconfig:ro" \
	-v "$(PWD)/.go-cache:/go/pkg/mod" \
	-v "$(PWD)/.go-cache-build:/root/.cache/go-build" \
	-e GOPRIVATE=github.com/Golang-Training-Team/* \
	-w /app

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

local-up local-db-init: CONFIG = local

local-up: ## Start LocalStack container in background
	@echo "=== Starting LocalStack ==="
	@docker compose up -d --wait

local-down: ## Stop and remove LocalStack container
	@echo "=== Stopping LocalStack ==="
	@docker compose down

local-db-init: ## Initialize DynamoDB table in LocalStack
	@echo "=== Initializing DynamoDB table in LocalStack ==="
	@bash -c '$(load_env); \
		ENDPOINT="$$AWS_ENDPOINT"; \
		TABLE_NAME="$$DYNAMODB_TABLE"; \
		REGION="$$AWS_REGION"; \
		if aws dynamodb describe-table --table-name "$$TABLE_NAME" --endpoint-url "$$ENDPOINT" --region "$$REGION" >/dev/null 2>&1; then \
			echo "Table '\''$$TABLE_NAME'\'' already exists. Skipping creation."; \
		else \
			echo "Creating table '\''$$TABLE_NAME'\'' on LocalStack ($$ENDPOINT)..."; \
			aws dynamodb create-table \
				--table-name "$$TABLE_NAME" \
				--attribute-definitions \
					AttributeName=PK,AttributeType=S \
					AttributeName=SK,AttributeType=S \
					AttributeName=GSI1PK,AttributeType=S \
					AttributeName=GSI1SK,AttributeType=S \
				--key-schema \
					AttributeName=PK,KeyType=HASH \
					AttributeName=SK,KeyType=RANGE \
				--global-secondary-indexes '\''[{"IndexName":"GSI1","KeySchema":[{"AttributeName":"GSI1PK","KeyType":"HASH"},{"AttributeName":"GSI1SK","KeyType":"RANGE"}],"Projection":{"ProjectionType":"ALL"}}]'\'' \
				--billing-mode PAY_PER_REQUEST \
				--endpoint-url "$$ENDPOINT" \
				--region "$$REGION" >/dev/null; \
			echo "Table '\''$$TABLE_NAME'\'' created successfully."; \
		fi'

local-db-reset: local-down local-up local-db-init ## Tear down, restart, and re-initialize LocalStack DynamoDB

lint:
	@echo "=== Running Linter ==="
	@mkdir -p .go-cache .go-cache-build
	@$(DOCKER_RUN) $(LINT_IMAGE) golangci-lint run -c .golangci.yaml ./...

test:
	@echo "=== Running Unit Tests ==="
	@mkdir -p dist .go-cache .go-cache-build
	@$(DOCKER_RUN) $(GO_IMAGE) go test -v ./... -coverprofile=dist/coverage.out

build:
	@echo "=== Building Application ==="
	@mkdir -p dist .go-cache .go-cache-build
	@$(DOCKER_RUN) -e CGO_ENABLED=0 -e GOOS=linux -e GOARCH=amd64 $(GO_IMAGE) go build -ldflags="-s -w" -buildvcs=false -o dist/app .

define load_env
	set -euo pipefail; \
	export CONFIG="$(CONFIG)"; \
	set -a; \
	source "config/settings.cfg"; \
	if [ -f "config/$(CONFIG)/settings.cfg" ]; then \
		source "config/$(CONFIG)/settings.cfg"; \
	fi; \
	set +a; \
	export ECR_REGISTRY="$${AWS_ACCOUNT_ID}.dkr.ecr.$${AWS_REGION}.amazonaws.com"; \
	export IMAGE_URL="$${ECR_REGISTRY}/$${APP_NAME}:$(CONFIG)-$${BUILDKITE_COMMIT:-latest}"
endef

deploy-ecr:
	@echo "=== Deploying CloudFormation Stack: ECR Repository ==="
	@bash -c '$(load_env); \
		aws cloudformation deploy \
			--template-file cloudformation/ecr.yaml \
			--stack-name "$${APP_NAME}-ecr" \
			--no-fail-on-empty-changeset \
			--parameter-overrides AppName="$${APP_NAME}"'

build-image:
	@echo "=== Building Docker Image ==="
	@bash -c '$(load_env); \
		echo "=== Logging in to Amazon ECR for cache pulling ==="; \
		aws ecr get-login-password --region "$${AWS_REGION}" | docker login --username AWS --password-stdin "$${ECR_REGISTRY}"; \
		echo "=== Optimizing Docker Build: pulling previous image as cache source ==="; \
		LATEST_IMAGE="$${ECR_REGISTRY}/$${APP_NAME}:$(CONFIG)-latest"; \
		docker pull "$$LATEST_IMAGE" || true; \
		echo "=== Building Docker Image with cache support ==="; \
		docker build \
			--cache-from "$$LATEST_IMAGE" \
			-t "$${IMAGE_URL}" \
			-t "$$LATEST_IMAGE" . || { \
			echo "=== Cache build failed; retrying without cache ==="; \
			docker build \
				--no-cache \
				-t "$${IMAGE_URL}" \
				-t "$$LATEST_IMAGE" .; \
		}'

push-image:
	@echo "=== Pushing Docker Image to ECR ==="
	@bash -c '$(load_env); \
		echo "=== Logging in to Amazon ECR ==="; \
		aws ecr get-login-password --region "$${AWS_REGION}" | docker login --username AWS --password-stdin "$${ECR_REGISTRY}"; \
		echo "=== Pushing Docker Image ==="; \
		docker push "$${IMAGE_URL}"; \
		LATEST_IMAGE="$${ECR_REGISTRY}/$${APP_NAME}:$(CONFIG)-latest"; \
		docker push "$$LATEST_IMAGE"'

deploy-infra:
	@echo "=== Deploying CloudFormation Stack: DynamoDB ==="
	@bash -c '$(load_env); \
		aws cloudformation deploy \
			--template-file cloudformation/dynamodb.yaml \
			--stack-name "$${APP_NAME}-dynamodb-$(CONFIG)" \
			--no-fail-on-empty-changeset \
			--parameter-overrides \
				AppName="$${APP_NAME}" \
				EnvironmentName="$(CONFIG)"'
	@echo "=== Deploying CloudFormation Stack: ECS Service ==="
	@bash -c '$(load_env); \
		aws cloudformation deploy \
			--template-file cloudformation/service.yaml \
			--stack-name "$${APP_NAME}-api-$(CONFIG)" \
			--capabilities CAPABILITY_NAMED_IAM \
			--no-fail-on-empty-changeset \
			--parameter-overrides \
				AppName="$${APP_NAME}" \
				EnvironmentName="$(CONFIG)" \
				ImageUrl="$${IMAGE_URL}" \
				AppConfigPath="config/$(CONFIG)/settings.cfg" \
				VpcName="$${VPC_NAME}" \
				PublicSubnet1="$${PUBLIC_SUBNET1}" \
				PublicSubnet2="$${PUBLIC_SUBNET2}"'
	@echo "=== Deployment to $(CONFIG) completed successfully! ==="

deploy: build-image push-image deploy-ecr deploy-infra
