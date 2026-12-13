.PHONY: lint test validate-cfn verify build deploy deploy-ecr build-image push-image deploy-infra local-up local-down local-init local-db-init local-sqs-init local-eventbridge-init local-reset help

CONFIG ?= dev
CI_IMAGE ?= fincard-ci-runner:1.25

# Shared Docker execution wrapper with SSH, Git config, and host-level Go caches
DOCKER_RUN = docker run --rm \
 --user $(shell id -u):$(shell id -g) \
 -e HOME=$(HOME) \
 -v "$(PWD):/app" \
 -v "$(HOME)/.ssh:$(HOME)/.ssh:ro" \
 -v "$(HOME)/.gitconfig:$(HOME)/.gitconfig:ro" \
 -v "$(HOME)/go/pkg/mod:/go/pkg/mod" \
 -v "$(HOME)/.cache/go-build:$(HOME)/.cache/go-build" \
 -v "$(HOME)/.cache/golangci-lint:$(HOME)/.cache/golangci-lint" \
 -w /app

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

# ==================== LOCAL DEV ====================
local-up local-init local-db-init local-sqs-init local-eventbridge-init: CONFIG = local

local-up: ## Start LocalStack container in background
	@docker compose up -d --wait

local-down: ## Stop and remove LocalStack container along with volumes and state
	@docker compose down -v --remove-orphans
	@rm -rf .localstack /tmp/localstack

local-db-init: ## Initialize DynamoDB table in LocalStack
	@sed -i 's/\r$$//' scripts/init-local-db.sh 2>/dev/null || true
	@chmod +x scripts/init-local-db.sh
	@./scripts/init-local-db.sh

local-sqs-init: ## Initialize SQS queue in LocalStack
	@sed -i 's/\r$$//' scripts/init-local-sqs.sh 2>/dev/null || true
	@chmod +x scripts/init-local-sqs.sh
	@./scripts/init-local-sqs.sh

local-eventbridge-init: ## Initialize EventBridge in LocalStack
	@sed -i 's/\r$$//' scripts/init-local-eventbridge.sh 2>/dev/null || true
	@chmod +x scripts/init-local-eventbridge.sh
	@./scripts/init-local-eventbridge.sh

local-init: local-db-init local-sqs-init local-eventbridge-init ## Initialize all LocalStack resources

local-reset: local-down local-up local-init ## Tear down, restart, and re-initialize LocalStack

# ==================== CI / APP ====================
lint: ## Run Linter
	@echo "=== Running Linter ==="
	@$(DOCKER_RUN) $(CI_IMAGE) golangci-lint run -c .golangci.yaml ./...

test: ## Run Unit Tests
	@echo "=== Running Unit Tests ==="
	@mkdir -p dist
	@$(DOCKER_RUN) $(CI_IMAGE) go test -v ./... -coverprofile=dist/coverage.out

validate-cfn: ## Validate all CloudFormation templates
	@echo "=== Validating CloudFormation Templates ==="
	@aws cloudformation validate-template --region "$(AWS_REGION)" --template-body file://cloudformation/dynamodb.yaml
	@aws cloudformation validate-template --region "$(AWS_REGION)" --template-body file://cloudformation/ecr.yaml
	@aws cloudformation validate-template --region "$(AWS_REGION)" --template-body file://cloudformation/pipe.yaml
	@aws cloudformation validate-template --region "$(AWS_REGION)" --template-body file://cloudformation/shared-data-dynamodb.yaml
	@aws cloudformation validate-template --region "$(AWS_REGION)" --template-body file://cloudformation/service.yaml

verify: lint test validate-cfn ## Run all local and infrastructure validation

build: ## Build Application
	@echo "=== Building Application ==="
	@mkdir -p dist
	@$(DOCKER_RUN) $(CI_IMAGE) go build -ldflags="-s -w" -buildvcs=false -o dist/app .
	@chmod +x dist/app 2>/dev/null || true

# ==================== DEPLOYMENT ====================
# A helper to load configs into make variables
include config/settings.cfg
-include config/$(CONFIG)/settings.cfg

ECR_REGISTRY = $(AWS_ACCOUNT_ID).dkr.ecr.$(AWS_REGION).amazonaws.com
IMAGE_TAG = $(CONFIG)-$(if $(BUILDKITE_COMMIT),$(BUILDKITE_COMMIT),latest)
IMAGE_URL = $(ECR_REGISTRY)/$(APP_NAME):$(IMAGE_TAG)
LATEST_IMAGE = $(ECR_REGISTRY)/$(APP_NAME):$(CONFIG)-latest

SWAGGER_BUCKET_NAME = fincard-swagger-bucket-$(CONFIG)
SWAGGER_SPEC_URL = https://$(SWAGGER_BUCKET_NAME).s3.$(AWS_REGION).amazonaws.com/$(APP_NAME)/swagger.yaml
SWAGGER_SSM_PARAM = /fincard/$(CONFIG)/swagger/urls

deploy-ecr: ## Deploy CloudFormation Stack: ECR Repository
	aws cloudformation deploy --template-file cloudformation/ecr.yaml --stack-name "$(APP_NAME)-ecr" \
		--no-fail-on-empty-changeset --parameter-overrides AppName="$(APP_NAME)"

build-image: ## Build Docker Image
	@chmod +x dist/app 2>/dev/null || true
	@docker build -t $(IMAGE_URL) -t $(LATEST_IMAGE) .

push-image: ## Push Docker Image to ECR
	docker push $(IMAGE_URL)
	docker push $(LATEST_IMAGE)

deploy-infra: ## Deploy DynamoDB and ECS Service
	aws cloudformation deploy --template-file cloudformation/dynamodb.yaml --stack-name "$(APP_NAME)-dynamodb-$(CONFIG)" \
		--no-fail-on-empty-changeset --parameter-overrides AppName="$(APP_NAME)" EnvironmentName="$(CONFIG)"

	aws cloudformation deploy --template-file cloudformation/shared-data-dynamodb.yaml --stack-name "fincard-shared-data-dynamodb-$(CONFIG)" \
		--no-fail-on-empty-changeset --parameter-overrides EnvironmentName="$(CONFIG)"

	aws cloudformation deploy --template-file cloudformation/pipe.yaml --stack-name "$(APP_NAME)-pipe-$(CONFIG)" \
		--capabilities CAPABILITY_NAMED_IAM --no-fail-on-empty-changeset \
		--parameter-overrides AppName="$(APP_NAME)" EnvironmentName="$(CONFIG)"

	aws cloudformation deploy --template-file cloudformation/service.yaml --stack-name "$(APP_NAME)-api-$(CONFIG)" \
		--capabilities CAPABILITY_NAMED_IAM --no-fail-on-empty-changeset \
		--parameter-overrides AppName="$(APP_NAME)" EnvironmentName="$(CONFIG)" ImageUrl="$(IMAGE_URL)" \
		AppConfigPath="config/$(CONFIG)/settings.cfg"

deploy: build-image push-image deploy-ecr deploy-infra

deploy-swagger-spec: ## Upload Swagger spec to S3 and update SSM
	@echo "=== Deploying Swagger Spec to S3 ($(CONFIG)) ==="
	sed "s|url: /|url: $(API_GATEWAY_URL)|" swagger.yaml > /tmp/swagger-deploy.yaml
	aws s3 cp /tmp/swagger-deploy.yaml s3://$(SWAGGER_BUCKET_NAME)/$(APP_NAME)/swagger.yaml
	@CURRENT=$$(aws ssm get-parameter --name "$(SWAGGER_SSM_PARAM)" --query "Parameter.Value" --output text 2>/dev/null || echo "[]"); \
	[ -z "$$CURRENT" ] && CURRENT="[]"; \
	UPDATED=$$(echo "$$CURRENT" | jq -c 'map(select(.name != "$(APP_NAME)")) + [{"url": "$(SWAGGER_SPEC_URL)", "name": "$(APP_NAME)"}]'); \
	aws ssm put-parameter --name "$(SWAGGER_SSM_PARAM)" --value "$$UPDATED" --type String --overwrite
