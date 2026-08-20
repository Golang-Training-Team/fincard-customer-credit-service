.PHONY: lint test build deploy deploy-ecr build-image push-image deploy-infra local-up local-down local-db-init local-db-reset help

CONFIG ?= dev

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

# ==================== LOCAL DEV ====================
local-up local-db-init: CONFIG = local

local-up: ## Start LocalStack container in background
	@docker compose up -d --wait

local-down: ## Stop and remove LocalStack container
	@docker compose down

local-db-init: ## Initialize DynamoDB table in LocalStack
	@./scripts/init-local-db.sh

local-db-reset: local-down local-up local-db-init ## Tear down, restart, and re-initialize LocalStack

# ==================== CI / APP ====================
lint: ## Run Linter
	golangci-lint run -c .golangci.yaml ./...

test: ## Run Unit Tests
	mkdir -p dist
	go test -v ./... -coverprofile=dist/coverage.out

build: ## Build Application
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -buildvcs=false -o dist/app .

# ==================== DEPLOYMENT ====================
# A helper to load configs into make variables
include config/settings.cfg
-include config/$(CONFIG)/settings.cfg

ECR_REGISTRY = $(AWS_ACCOUNT_ID).dkr.ecr.$(AWS_REGION).amazonaws.com
IMAGE_TAG = $(CONFIG)-$(if $(BUILDKITE_COMMIT),$(BUILDKITE_COMMIT),latest)
IMAGE_URL = $(ECR_REGISTRY)/$(APP_NAME):$(IMAGE_TAG)
LATEST_IMAGE = $(ECR_REGISTRY)/$(APP_NAME):$(CONFIG)-latest

deploy-ecr: ## Deploy CloudFormation Stack: ECR Repository
	aws cloudformation deploy --template-file cloudformation/ecr.yaml --stack-name "$(APP_NAME)-ecr" \
		--no-fail-on-empty-changeset --parameter-overrides AppName="$(APP_NAME)"

build-image: ## Build Docker Image with cache
	aws ecr get-login-password --region $(AWS_REGION) | docker login --username AWS --password-stdin $(ECR_REGISTRY)
	docker pull $(LATEST_IMAGE) || true
	docker build --cache-from $(LATEST_IMAGE) -t $(IMAGE_URL) -t $(LATEST_IMAGE) .

push-image: ## Push Docker Image to ECR
	docker push $(IMAGE_URL)
	docker push $(LATEST_IMAGE)

deploy-infra: ## Deploy DynamoDB and ECS Service
	aws cloudformation deploy --template-file cloudformation/dynamodb.yaml --stack-name "$(APP_NAME)-dynamodb-$(CONFIG)" \
		--no-fail-on-empty-changeset --parameter-overrides AppName="$(APP_NAME)" EnvironmentName="$(CONFIG)"
	aws cloudformation deploy --template-file cloudformation/service.yaml --stack-name "$(APP_NAME)-api-$(CONFIG)" \
		--capabilities CAPABILITY_NAMED_IAM --no-fail-on-empty-changeset \
		--parameter-overrides AppName="$(APP_NAME)" EnvironmentName="$(CONFIG)" ImageUrl="$(IMAGE_URL)" \
		AppConfigPath="config/$(CONFIG)/settings.cfg" VpcName="$(VPC_NAME)" PublicSubnet1="$(PUBLIC_SUBNET1)" PublicSubnet2="$(PUBLIC_SUBNET2)"

deploy: build-image push-image deploy-ecr deploy-infra
