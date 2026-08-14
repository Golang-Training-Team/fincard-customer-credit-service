.PHONY: lint test build local-up local-down local-db-init deploy deploy-ecr build-image push-image deploy-infra

CONFIG ?= dev
GOLANGCI_LINT_VERSION ?= latest
GO_IMAGE ?= golang:1.25.12
LINT_IMAGE ?= golangci/golangci-lint:$(GOLANGCI_LINT_VERSION)
DOCKER_RUN = docker run --rm -v "$(PWD):/app" -w /app

lint:
	@echo "=== Running Linter ==="
	@$(DOCKER_RUN) $(LINT_IMAGE) golangci-lint run -c .golangci.yaml ./...

test:
	@echo "=== Running Unit Tests ==="
	@mkdir -p dist
	@$(DOCKER_RUN) $(GO_IMAGE) go test ./... -coverprofile=dist/coverage.out

build:
	@echo "=== Building Application ==="
	@mkdir -p dist
	@$(DOCKER_RUN) -e CGO_ENABLED=0 -e GOOS=linux -e GOARCH=amd64 $(GO_IMAGE) go build -buildvcs=false -o dist/app .

local-up:
	@echo "=== Starting LocalStack ==="
	@docker compose up -d
	@echo "Waiting for LocalStack to become healthy..."
	@bash -c 'for i in $$(seq 1 30); do \
		curl -sf http://localhost:4566/_localstack/health >/dev/null 2>&1 && break; \
		echo "  waiting... ($$i/30)"; \
		sleep 2; \
	done'
	@echo "LocalStack is ready."

local-down:
	@echo "=== Stopping LocalStack ==="
	@docker compose down

local-db-init:
	@echo "=== Initializing DynamoDB tables in LocalStack ==="
	@bash setup-local-tables.sh

define load_env
	set -euo pipefail; \
	set -a; \
	source "config/settings.cfg"; \
	if [ -f "config/$(CONFIG)/settings.cfg" ]; then \
		source "config/$(CONFIG)/settings.cfg"; \
	fi; \
	set +a; \
	ECR_REGISTRY="$${AWS_ACCOUNT_ID}.dkr.ecr.$${AWS_REGION}.amazonaws.com"; \
	IMAGE_URL="$${ECR_REGISTRY}/$${APP_NAME}:$(CONFIG)-latest"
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
		echo "=== Optimizing Docker Build: pulling previous image as cache source ==="; \
		docker pull "$${IMAGE_URL}" || true; \
		echo "=== Building Docker Image with cache support ==="; \
		docker build --cache-from "$${IMAGE_URL}" -t "$${IMAGE_URL}" . || { \
			echo "=== Cache build failed; retrying without cache ==="; \
			docker build --no-cache -t "$${IMAGE_URL}" .; \
		}'

push-image:
	@echo "=== Pushing Docker Image to ECR ==="
	@bash -c '$(load_env); \
		echo "=== Logging in to Amazon ECR ==="; \
		aws ecr get-login-password --region "$${AWS_REGION}" | docker login --username AWS --password-stdin "$${ECR_REGISTRY}"; \
		echo "=== Pushing Docker Image ==="; \
		docker push "$${IMAGE_URL}"'

deploy-infra:
	@echo "=== Deploying CloudFormation Stack: DynamoDB ==="
	@bash -c '$(load_env); \
		aws cloudformation deploy \
			--template-file cloudformation/dynamodb.yaml \
			--stack-name "$${APP_NAME}-db-$(CONFIG)" \
			--capabilities CAPABILITY_IAM \
			--no-fail-on-empty-changeset \
			--parameter-overrides \
				AppName="$${APP_NAME}" \
				EnvironmentName="$(CONFIG)"; \
		echo "=== Deploying CloudFormation Stack: ECS Service ==="; \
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
				Subnet1Name="$${SUBNET1_NAME}" \
				Subnet2Name="$${SUBNET2_NAME}"; \
		echo "=== Deployment to $(CONFIG) completed successfully! ==="'

deploy:  build-image push-image deploy-ecr deploy-infra