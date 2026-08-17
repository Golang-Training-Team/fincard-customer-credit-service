.PHONY: help lint test build deploy deploy-ecr build-image push-image deploy-infra \
       local-up local-down local-db-init local-db-reset

## — Local Development ———————————————————————————————————————————————

help: ## Show this help message
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

local-up: ## Start LocalStack container in background
	docker compose up -d

local-down: ## Stop and remove LocalStack container
	docker compose down

local-db-init: ## Initialize DynamoDB tables on LocalStack
	scripts/setup-local-dynamodb.sh

local-db-reset: local-down local-up local-db-init ## Tear down, restart, and re-initialize DynamoDB tables

## — Build & Quality —————————————————————————————————————————————————

CONFIG ?= dev
GOLANGCI_LINT_VERSION ?= latest
GO_IMAGE ?= golang:1.25.12
LINT_IMAGE ?= golangci/golangci-lint:$(GOLANGCI_LINT_VERSION)
DOCKER_RUN = docker run --rm -v "$(PWD):/app" -w /app

lint: ## Run golangci-lint
	@echo "=== Running Linter ==="
	@$(DOCKER_RUN) $(LINT_IMAGE) golangci-lint run -c .golangci.yaml ./...

test: ## Run unit tests with coverage
	@echo "=== Running Unit Tests ==="
	@mkdir -p dist
	@$(DOCKER_RUN) $(GO_IMAGE) go test ./... -coverprofile=dist/coverage.out

build: ## Build Linux binary to dist/app
	@echo "=== Building Application ==="
	@mkdir -p dist
	@$(DOCKER_RUN) -e CGO_ENABLED=0 -e GOOS=linux -e GOARCH=amd64 $(GO_IMAGE) go build -buildvcs=false -o dist/app .

define load_env
	set -euo pipefail; \
	export CONFIG="$(CONFIG)"; \
	set -a; \
	source "config/settings.cfg"; \
	if [ -f "config/$(CONFIG)/settings.cfg" ]; then \
		source "config/$(CONFIG)/settings.cfg"; \
	fi; \
	set +a; \
	ECR_REGISTRY="$${AWS_ACCOUNT_ID}.dkr.ecr.$${AWS_REGION}.amazonaws.com"; \
	IMAGE_URL="$${ECR_REGISTRY}/$${APP_NAME}:$(CONFIG)-latest"
endef

## — Deploy ——————————————————————————————————————————————————————————————

deploy-ecr: ## Deploy ECR CloudFormation stack
	@echo "=== Deploying CloudFormation Stack: ECR Repository ==="
	@bash -c '$(load_env); \
		aws cloudformation deploy \
			--template-file cloudformation/ecr.yaml \
			--stack-name "$${APP_NAME}-ecr" \
			--no-fail-on-empty-changeset \
			--parameter-overrides AppName="$${APP_NAME}"'

build-image: ## Build Docker image with cache support
	@echo "=== Building Docker Image ==="
	@bash -c '$(load_env); \
		echo "=== Optimizing Docker Build: pulling previous image as cache source ==="; \
		docker pull "$${IMAGE_URL}" || true; \
		echo "=== Building Docker Image with cache support ==="; \
		docker build --cache-from "$${IMAGE_URL}" -t "$${IMAGE_URL}" . || { \
			echo "=== Cache build failed; retrying without cache ==="; \
			docker build --no-cache -t "$${IMAGE_URL}" .; \
		}'

push-image: ## Push Docker image to ECR
	@echo "=== Pushing Docker Image to ECR ==="
	@bash -c '$(load_env); \
		echo "=== Logging in to Amazon ECR ==="; \
		aws ecr get-login-password --region "$${AWS_REGION}" | docker login --username AWS --password-stdin "$${ECR_REGISTRY}"; \
		echo "=== Pushing Docker Image ==="; \
		docker push "$${IMAGE_URL}"'

deploy-infra: ## Deploy ECS service CloudFormation stack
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
				PublicSubnet2="$${PUBLIC_SUBNET2}"'; \
	echo "=== Deployment to $(CONFIG) completed successfully! ==="

deploy: build-image push-image deploy-ecr deploy-infra ## Full deploy pipeline (build, push, infra)