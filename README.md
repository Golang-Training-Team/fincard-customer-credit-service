# Fincard Customer Credit Service

A RESTful HTTP service written in Go (Go 1.25+) for managing customer credit profiles within the Fincard ecosystem. The service features configuration loading, HTTP routing, a customer profile domain model with DynamoDB persistence and EventBridge event publication, containerized deployment with Docker, CloudFormation templates for AWS infrastructure, and Buildkite CI/CD pipelines.

Inbound middleware (recovery, tracing, request logging) is provided by the shared [`pkg`](../pkg) module. Only the outbound HTTP tracing transport remains service-local.

The canonical HTTP contract is [`swagger.yaml`](swagger.yaml). Every registered Gin route must have a matching path and method in that specification.

---

## Structure

The codebase follows standard Go project conventions with clear separation of concerns between domain entities, repositories, services, handlers, configuration, and infrastructure definitions.

```
fincard-customer-credit-service/
├── .buildkite/
│   └── pipeline.yaml          # Buildkite CI/CD pipeline definition
├── cloudformation/
│   ├── dynamodb.yaml          # AWS CloudFormation stack for DynamoDB single-table schema
│   ├── ecr.yaml               # AWS CloudFormation stack for ECR repository
│   └── service.yaml           # AWS CloudFormation stack for ECS Fargate service & task definition
├── config/
│   ├── dev/
│   │   └── settings.cfg       # Development environment configuration
│   ├── prod/
│   │   └── settings.cfg       # Production environment configuration
│   └── settings.cfg           # Default / base environment configuration
├── internal/
│   ├── config/
│   │   ├── appconfig.go       # Application config loader (APP_NAME, APP_ADDR)
│   │   └── envconfig.go       # Environment variable loader (ENV, AWS_REGION, etc.)
│   ├── customer/
│   │   ├── entity.go          # Customer profile domain entity
│   │   ├── mapping.go         # DynamoDB item and key mapping
│   │   ├── mapping_test.go    # Customer profile mapping unit tests
│   │   └── repository.go      # Customer profile repository contract and DynamoDB adapter
│   ├── handler/
│   │   ├── health_handler.go  # Health check handler (liveness & readiness)
│   │   └── health_handler_test.go
│   ├── httpclient/
│   │   └── client.go          # Shared HTTP client with tracing transport
│   ├── middleware/
│   │   ├── transport.go       # Outbound HTTP tracing transport
│   │   └── transport_test.go
│   ├── store/
│   │   └── client.go          # DynamoDB client setup
│   ├── internal.go            # Router setup and health check handler
│   └── internal_test.go
├── .golangci.yaml             # Go linter configuration
├── Dockerfile                 # Multi-stage Docker build definition
├── Makefile                   # Build, test, lint, containerize, and deploy commands
├── VERSION                    # Service semantic version
├── swagger.yaml               # Canonical OpenAPI contract
├── go.mod                     # Go module definition
├── main.go                    # Application entry point
```

---

## API Endpoints

| HTTP Method | Endpoint  | Description                                    | Request Body | Success Response                         | Error Responses                           |
| :---------- | :-------- | :--------------------------------------------- | :----------- | :--------------------------------------- | :---------------------------------------- |
| `GET`       | `/health` | Liveness probe — returns `200` unconditionally | N/A          | `200 {"status":"UP"}`                    | N/A                                       |
| `GET`       | `/ready`  | Readiness probe — pings DynamoDB (3 s timeout) | N/A          | `200 {"status":"READY","database":"UP"}` | `503 {"status":"DOWN","database":"DOWN"}` |
| `POST`      | `/v1/customers` | Register the authenticated customer's KYC profile | Customer KYC JSON | `201` customer creation response | `400`, `401`, `403`, `409`, `500` |
| `GET`       | `/v1/customers/me` | Retrieve the authenticated customer's KYC profile | N/A | `200` customer profile response | `401`, `403`, `404`, `500` |

---

## Run Locally

### Prerequisites

- **Go**: Version 1.25 or higher
- **Docker**: Optional, required for containerized builds and Makefile execution
- **Make**: Command-line build tool

### 1. Running directly with Go

```bash
# Clone repository and enter directory
cd fincard-customer-credit-service

# Run with default configuration (config/settings.cfg)
go run main.go

# Run with custom config file path
APP_CONFIG_PATH=config/dev/settings.cfg go run main.go
```

The service will start on port `8080` by default (`http://localhost:8080`).

### 2. Using Makefile Commands

Run `make help` to list all available targets.

The `Makefile` uses Docker to ensure consistent build and test environments.

```bash
# Run code linting via golangci-lint
make lint

# Run unit tests and generate coverage report (saved to dist/coverage.out)
make test

# Build Linux binary (saved to dist/app)
make build
```

### 3. Local Development with LocalStack

LocalStack provides a local AWS environment (DynamoDB, Events, S3) for development.

```bash
# Start LocalStack container in the background
make local-up

# Initialize DynamoDB tables (requires LocalStack to be running)
make local-db-init

# Stop and remove the LocalStack container
make local-down

# Tear down, restart, and re-initialize DynamoDB tables in one step
make local-db-reset
```

Once LocalStack is running, the DynamoDB and EventBridge clients connect through `AWS_ENDPOINT` configured in `config/local/settings.cfg`.

---

## Example Requests

Protected routes receive identity from API Gateway through `X-User-Id` and `X-User-Roles`. Customer registration also requires the Cognito email propagated as `X-User-Email`. Identity fields are never accepted from the request body.

### Register a Customer Profile

```bash
curl -X POST http://localhost:8080/v1/customers \
  -H "Content-Type: application/json" \
  -H "X-User-Id: usr_abc123xyz" \
  -H "X-User-Email: user@example.com" \
  -H "X-User-Roles: customer" \
  -d '{"full_name":"Nguyen Van A","phone_number":"+84901234567","national_id":"012345678901","date_of_birth":"1995-01-01","monthly_income":15000000}'
```

**Response (`201 Created`):**

```json
{
  "customer_id": "usr_abc123xyz",
  "full_name": "Nguyen Van A",
  "national_id": "012345678901",
  "created_at": "2026-08-17T08:00:00Z"
}
```

After DynamoDB creates the profile, the service publishes one `CustomerRegistered` event to the default EventBridge bus with source `fincard-customer-credit-service`, detail type `CustomerRegistered`, and schema version `1.0`. The event preserves the request correlation ID and includes a distinct UUIDv4 event ID.

Direct DynamoDB and EventBridge publication is not atomic. If publication fails after persistence, the API returns `500 Internal Server Error` without deleting the saved profile or running an application-level retry. Transactional outbox and retry infrastructure are outside FINCARD-38.

### Retrieve the Authenticated Customer Profile

```bash
curl -X GET http://localhost:8080/v1/customers/me \
  -H "X-User-Id: usr_abc123xyz" \
  -H "X-User-Roles: customer"
```

**Response (`200 OK`):**

```json
{
  "customer_id": "usr_abc123xyz",
  "full_name": "Nguyen Van A",
  "phone_number": "+84901234567",
  "national_id": "012345678901",
  "date_of_birth": "1995-01-01",
  "monthly_income": 15000000
}
```

### 1. Health Check (Liveness)

```bash
curl -X GET http://localhost:8080/health
```

**Response (`200 OK`):**

```json
{
  "status": "UP"
}
```

### 2. Readiness Probe

```bash
curl -X GET http://localhost:8080/ready
```

**Response — DynamoDB reachable (`200 OK`):**

```json
{
  "status": "READY",
  "database": "UP"
}
```

**Response — DynamoDB unreachable (`503 Service Unavailable`):**

```json
{
  "status": "DOWN",
  "database": "DOWN"
}
```

---

## DynamoDB — Customer Applications Table

### Ownership

The table `fincard-customer-applications-<env>` is **exclusively owned** by `fincard-customer-credit-service`. No cross-service table sharing.

### Infrastructure

| Property        | Value                          |
| --------------- | ------------------------------ |
| Design          | Single-Table Design            |
| Billing         | `PAY_PER_REQUEST`              |
| PITR            | Enabled on AWS                 |
| CloudFormation  | `cloudformation/dynamodb.yaml` |
| LocalStack init | `make local-db-init`           |

#### Local commands

```bash
make local-db-init    # Create table in LocalStack (idempotent)
make local-db-reset   # Tear down, restart LocalStack, and re-initialise
```

#### AWS deployment

```bash
make deploy-infra CONFIG=dev    # Deploys DynamoDB stack then ECS service stack for dev
make deploy-infra CONFIG=prod   # Deploys DynamoDB stack then ECS service stack for prod
```

CloudFormation stack names:

- `fincard-customer-credit-service-dynamodb-dev` → table `fincard-customer-applications-dev`
- `fincard-customer-credit-service-dynamodb-prod` → table `fincard-customer-applications-prod`

### Primary Key Schema

| Entity           | PK                       | SK                     |
| ---------------- | ------------------------ | ---------------------- |
| Customer Profile | `CUSTOMER#<customer_id>` | `PROFILE`              |
| Card Application | `CUSTOMER#<customer_id>` | `APPLICATION#<app_id>` |

### GSI1 — Credit-Officer Queue

| Property        | Value                                                                     |
| --------------- | ------------------------------------------------------------------------- |
| Index name      | `GSI1`                                                                    |
| GSI1PK          | `STATUS#<status>`                                                         |
| GSI1SK          | `CREATED_AT#<RFC3339_timestamp>`                                          |
| ProjectionType  | `ALL`                                                                     |
| Sparse indexing | Customer Profile items omit GSI1PK/GSI1SK and are excluded from the index |

### Item Attributes

> These are DynamoDB item attributes stored on each item. They are **not** declared in CloudFormation `AttributeDefinitions` — DynamoDB is schemaless for non-key attributes. Only `PK`, `SK`, `GSI1PK`, and `GSI1SK` appear in `AttributeDefinitions` because they participate in index keys.

#### Customer Profile

| Attribute     | Type             |
| ------------- | ---------------- |
| CustomerID    | String           |
| FullName      | String           |
| PhoneNumber   | String           |
| NationalID    | String           |
| DateOfBirth   | String           |
| MonthlyIncome | Number           |
| CreatedAt     | String (RFC3339) |
| UpdatedAt     | String (RFC3339) |

#### Card Application

| Attribute            | Type             |
| -------------------- | ---------------- |
| ApplicationID        | String           |
| CustomerID           | String           |
| Status               | String           |
| CreditLimitRequested | Number           |
| CreditLimitApproved  | Number           |
| BureauScore          | Number           |
| RejectionReason      | String           |
| OfficerID            | String           |
| ReviewedAt           | String (RFC3339) |
| CreatedAt            | String (RFC3339) |
| UpdatedAt            | String (RFC3339) |

### Access Patterns

| ID    | Operation                                                      | Key condition                                                                                   |
| ----- | -------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| AP-01 | `GetItem` — fetch customer profile                             | PK = `CUSTOMER#<id>`, SK = `PROFILE`                                                            |
| AP-02 | `PutItem` — create/update customer profile                     | PK = `CUSTOMER#<id>`, SK = `PROFILE`                                                            |
| AP-03 | `GetItem` — fetch single card application                      | PK = `CUSTOMER#<id>`, SK = `APPLICATION#<app_id>`                                               |
| AP-04 | `Query` — list all applications for a customer                 | PK = `CUSTOMER#<id>`, `begins_with(SK, "APPLICATION#")`                                         |
| AP-05 | `Query GSI1` — credit-officer queue by status, chronological   | GSI1PK = `STATUS#UNDER_REVIEW`, `ScanIndexForward = true`                                       |
| AP-06 | `UpdateItem` — approve/reject application with optimistic lock | PK = `CUSTOMER#<id>`, SK = `APPLICATION#<app_id>`, `ConditionExpression: Status = UNDER_REVIEW` |

---

## CI/CD

Continuous Integration and Continuous Deployment are configured using **Buildkite** (`.buildkite/pipeline.yaml`).

### Pipeline Stages

```
[Verify (Lint & Test)] ──> [Build] ──> [Deploy DEV (feature/*)] ──> [Release Gate (main)] ──> [Deploy PROD (main)]
```

1. **Verify Phase**:
   - **Lint**: Executes `make lint` using `golangci-lint` to check code formatting and static analysis on `main` and `feature/*` branches.
   - **Test**: Executes `make test` to run unit tests and collect code coverage.
2. **Build Phase**:
   - Executes `make build` to compile the standalone binary into `dist/app`.
3. **Deploy DEV (`Deploy DEV`)**:
   - Automatically triggered on `feature/*` branches.
   - Executes `make deploy-ecr CONFIG=dev` (deploys CloudFormation stack for ECR repository).
   - Executes `make build-image CONFIG=dev` (builds Docker image with caching support).
   - Executes `make push-image CONFIG=dev` (logs into ECR and pushes Docker image tagged `dev-latest`).
   - Executes `make deploy-infra CONFIG=dev` (deploys DynamoDB & ECS service CloudFormation stacks).
4. **Release Gate (`Release to PROD?`)**:
   - A manual confirmation block step for deployment to `main` branch.
5. **Deploy PROD (`Deploy PROD`)**:
   - Executed on `main` branch after manual approval.
   - Performs ECR preparation, Docker build & push, and CloudFormation infrastructure deployment targeting `CONFIG=prod`.

### AWS Infrastructure (CloudFormation)

- **DynamoDB Table** (`cloudformation/dynamodb.yaml`): Provisions the `fincard-customer-applications-<env>` single-table with GSI1, PAY_PER_REQUEST, and PITR.
- **ECR Repository** (`cloudformation/ecr.yaml`): Provisions container image repository.
- **ECS Service** (`cloudformation/service.yaml`): Provisions ECS Task Definition, Fargate Service, IAM roles, and CloudWatch Log Group.
