# Fincard Customer Credit Service

A RESTful HTTP service written in Go (Go 1.25+) for managing customer credit profiles within the Fincard ecosystem. The service features configuration loading, HTTP routing, a customer profile domain model with a DynamoDB repository adapter, containerized deployment with Docker, CloudFormation templates for AWS infrastructure, and Buildkite CI/CD pipelines.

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
| `POST`      | `/v1/customers/:id/update-status` | Approve or reject a pending customer profile as a credit officer | Status JSON | `200` updated customer profile | `400`, `401`, `403`, `404`, `409`, `500` |
| `POST`      | `/v1/card-applications` | Submit a card application and evaluate auto scoring | Card application JSON | `201` card application response | `400`, `401`, `403`, `500` |
| `GET`       | `/v1/card-applications/me` | List submitted card applications for authenticated customer | N/A | `200` array of card applications | `401`, `403`, `500` |

---

## Shared API Gateway integration

The service stack consumes the environment-scoped resources owned by `fincard-infra`:

- `fincard-vpc-id-${EnvironmentName}`
- `fincard-subnet1-id-${EnvironmentName}` and `fincard-subnet2-id-${EnvironmentName}`
- `fincard-service-discovery-namespace-id-${EnvironmentName}`
- `fincard-vpc-link-security-group-id-${EnvironmentName}`
- `fincard-vpc-link-id-${EnvironmentName}`
- `fincard-http-api-id-${EnvironmentName}`
- `fincard-cognito-authorizer-id-${EnvironmentName}`

Deploy the FINCARD-71 VPC stack and API Gateway stack before deploying this service. The service creates one SRV-based Cloud Map service, registers its ECS tasks on port `8080`, and permits inbound traffic only from the shared VPC Link security group.

The shared HTTP API exposes authenticated `ANY` routes for `/v1/customers`, `/v1/customers/{proxy+}`, `/v1/card-applications`, and `/v1/card-applications/{proxy+}`. Before forwarding requests, API Gateway overwrites `X-Request-Source`, `X-User-Id`, `X-User-Roles`, and `X-User-Email`; caller-supplied identity values are not appended or trusted.

The identity provider must emit a colon-free `groups` JWT claim containing the same role values as Cognito groups. HTTP API parameter mappings cannot directly address the colon-bearing `cognito:groups` claim. The shared middleware accepts either comma-separated roles or a JSON string array. Missing roles result in `403` on role-protected endpoints, while email remains optional.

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

Once LocalStack is running, the service connects to it via `AWS_ENDPOINT` configured in `config/dev/settings.cfg`.

---

## Example Requests

Protected routes receive identity from API Gateway through `X-User-Id` and `X-User-Roles`. The customer ID is never accepted from a request body.

### Register a Customer Profile

```bash
curl -X POST http://localhost:8080/v1/customers \
  -H "Content-Type: application/json" \
  -H "X-User-Id: usr_abc123xyz" \
  -H "X-User-Roles: customer" \
  -d '{"full_name":"Nguyen Van A","phone_number":"+84901234567","national_id":"012345678901","date_of_birth":"1995-01-01","monthly_income":15000000}'
```

**Response (`201 Created`):**

```json
{
  "customer_id": "usr_abc123xyz",
  "full_name": "Nguyen Van A",
  "national_id": "012345678901",
  "status": "PENDING",
  "created_at": "2026-08-17T08:00:00Z"
}
```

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
  "monthly_income": 15000000,
  "status": "PENDING"
}
```

### Review a Customer Profile

```bash
curl -X POST http://localhost:8080/v1/customers/usr_abc123xyz/update-status \
  -H "Content-Type: application/json" \
  -H "X-User-Id: officer-1" \
  -H "X-User-Roles: credit_officer" \
  -d '{"status":"APPROVED"}'
```

Only a pending profile can be reviewed. A repeated or concurrent review returns `409 Conflict`.

Successful approval and rejection writes a `CustomerProfileReviewed` event to the transactional outbox in the same DynamoDB transaction as the profile status change. The event is delivered at least once, so consumers should deduplicate using `metadata.event_id`.

```json
{
  "metadata": {
    "event_id": "c4b8e21a-9f4a-4a8b-821b-6f8a3c202609",
    "correlation_id": "772d6ea8-9bf9-4e9c-afd8-0724414b530b",
    "timestamp": "2026-09-23T10:00:00Z",
    "version": "1.0",
    "source_service": "fincard-customer-credit-service"
  },
  "data": {
    "customer_id": "usr_abc123xyz",
    "status": "APPROVED",
    "reviewed_by": "officer-1",
    "reviewed_at": "2026-09-23T10:00:00Z"
  }
}
```

For local development, `customer-profile-reviewed-outbox-pipe` sends these events to `customer-profile-events-queue`. Card approval events continue to use `card-application-events-queue`.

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
