# Fincard Customer Credit Service

A RESTful HTTP service written in Go (Go 1.25+) for managing customer credit profiles within the Fincard ecosystem. The service features configuration loading, HTTP routing, in-memory customer repository (ready for DynamoDB integration), containerized deployment with Docker, CloudFormation templates for AWS infrastructure, and Buildkite CI/CD pipelines.

---

## Structure

The codebase follows standard Go project conventions with clear separation of concerns between domain entities, repositories, services, handlers, configuration, and infrastructure definitions.

```
fincard-customer-credit-service/
├── .buildkite/
│   └── pipeline.yaml          # Buildkite CI/CD pipeline definition
├── cloudformation/
│   ├── dynamodb.yaml          # AWS CloudFormation stack for DynamoDB table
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
│   │   ├── error.go           # Domain error definitions (ErrCustomerNotFound)
│   │   ├── handler.go         # HTTP handlers for customer endpoints
│   │   ├── handler_test.go    # Unit tests for customer HTTP handlers
│   │   ├── repository.go      # Repository interface & in-memory implementation
│   │   ├── route.go           # Route definitions for customer endpoints
│   │   └── service.go         # Business logic layer for customer management
│   ├── entity/
│   │   └── customer.go        # Domain models (Customer, CustomerRegisterInput)
│   └── internal.go            # Router setup and health check handler
├── .golangci.yaml             # Go linter configuration
├── Dockerfile                 # Multi-stage Docker build definition
├── Makefile                   # Build, test, lint, containerize, and deploy commands
├── VERSION                    # Service semantic version
├── go.mod                     # Go module definition
├── main.go                    # Application entry point
└── swagger.yaml               # OpenAPI 2.0 / Swagger API specification
```

---

## API Endpoints

The service exposes the following HTTP endpoints (defined in `swagger.yaml`):

| HTTP Method | Endpoint          | Description                       | Request Body            | Success Response | Error Responses             |
| :---------- | :---------------- | :-------------------------------- | :---------------------- | :--------------- | :-------------------------- |
| `GET`       | `/healthz`        | Health check endpoint             | N/A                     | `200 OK`         | N/A                         |
| `GET`       | `/customers`      | Retrieve a list of all customers  | N/A                     | `200 OK`         | `500 Internal Server Error` |
| `POST`      | `/customers`      | Register / create a new customer  | `CustomerRegisterInput` | `201 Created`    | `400 Bad Request`           |
| `GET`       | `/customers/{id}` | Get customer details by unique ID | N/A                     | `200 OK`         | `404 Not Found`             |

### Schemas

#### `CustomerRegisterInput` (JSON)

```json
{
  "name": "Jane Doe",
  "phone_number": "+1234567890",
  "email": "jane.doe@example.com"
}
```

#### `Customer` (JSON)

```json
{
  "id": "1770871200000",
  "name": "Jane Doe",
  "phone_number": "+1234567890",
  "email": "jane.doe@example.com",
  "cognito_sub": "123",
  "is_active": true,
  "role": "",
  "dob": ""
}
```

#### `ErrorResponse` (JSON)

```json
{
  "error": "customer not found"
}
```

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

The `Makefile` uses Docker to ensure consistent build and test environments.

```bash
# Run code linting via golangci-lint
make lint

# Run unit tests and generate coverage report (saved to dist/coverage.out)
make test

# Build Linux binary (saved to dist/app)
make build
```

---

## Example Requests

### 1. Health Check

```bash
curl -X GET http://localhost:8080/healthz
```

**Response (`200 OK`):**

```json
{
  "status": "ok"
}
```

### 2. Create / Register Customer

```bash
curl -X POST http://localhost:8080/customers \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Jane Doe",
    "phone_number": "+1234567890",
    "email": "jane.doe@example.com"
  }'
```

**Response (`201 Created`):**

```json
{
  "id": "1770871200000",
  "name": "Jane Doe",
  "phone_number": "+1234567890",
  "email": "jane.doe@example.com",
  "cognito_sub": "123",
  "is_active": true,
  "role": "",
  "dob": ""
}
```

### 3. List All Customers

```bash
curl -X GET http://localhost:8080/customers
```

**Response (`200 OK`):**

```json
[
  {
    "id": "1770871200000",
    "name": "Jane Doe",
    "phone_number": "+1234567890",
    "email": "jane.doe@example.com",
    "cognito_sub": "123",
    "is_active": true,
    "role": "",
    "dob": ""
  }
]
```

### 4. Get Customer by ID

```bash
curl -X GET http://localhost:8080/customers/1770871200000
```

**Response (`200 OK`):**

```json
{
  "id": "1770871200000",
  "name": "Jane Doe",
  "phone_number": "+1234567890",
  "email": "jane.doe@example.com",
  "cognito_sub": "123",
  "is_active": true,
  "role": "",
  "dob": ""
}
```

**Response (`404 Not Found`):**

```json
{
  "error": "customer not found"
}
```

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

- **ECR Repository** (`cloudformation/ecr.yaml`): Provisions container image repository.
- **DynamoDB Table** (`cloudformation/dynamodb.yaml`): Provisions DynamoDB table for customer storage.
- **ECS Service** (`cloudformation/service.yaml`): Provisions ECS Task Definition, Fargate Service, IAM roles, and CloudWatch Log Group.
