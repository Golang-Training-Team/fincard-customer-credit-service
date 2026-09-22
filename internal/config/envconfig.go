package config

import (
	"fmt"
	"os"
)

// EnvConfig represents the environment configuration.
type EnvConfig struct {
	Env                     string
	AwsRegion               string
	AwsEndpoint             string // Unified LocalStack/AWS endpoint for all service clients
	DynamoDBEndpoint        string // Service-specific override; falls back to AwsEndpoint
	DynamoDBTable           string
	DynamoDBSharedDataTable string
	DynamoDBOutboxTable     string
	EventBusName            string
}

// Validate checks that all required environment configuration values are set.
func (c EnvConfig) Validate() error {
	if c.DynamoDBTable == "" {
		return fmt.Errorf("DYNAMODB_TABLE is required")
	}
	if c.DynamoDBSharedDataTable == "" {
		return fmt.Errorf("DYNAMODB_SHARED_DATA_TABLE is required")
	}
	if c.DynamoDBOutboxTable == "" {
		return fmt.Errorf("DYNAMODB_OUTBOX_TABLE is required")
	}
	if c.EventBusName == "" {
		return fmt.Errorf("EVENT_BUS_NAME is required")
	}
	return nil
}

// LoadEnvConfig loads the EnvConfig from the provided map.
func LoadEnvConfig(cfg map[string]string) EnvConfig {
	env := getEnv("ENV", cfg["CONFIG"])
	if env == "" {
		env = "dev"
	}

	region := getEnv("AWS_REGION", cfg["AWS_REGION"])
	if region == "" {
		region = "ap-southeast-1"
	}

	// Unified AWS endpoint resolution (LocalStack uses a single edge port for all services):
	//   1. AWS_ENDPOINT_URL env var       (highest priority — AWS SDK v2 convention)
	//   2. AWS_ENDPOINT env var           (legacy / docker-compose convention)
	//   3. AWS_ENDPOINT from settings.cfg (dev override file)
	awsEndpoint := getEnv3("AWS_ENDPOINT_URL", "AWS_ENDPOINT", cfg["AWS_ENDPOINT"])

	// DynamoDB-specific override: only use if explicitly set, otherwise inherit the unified endpoint.
	dynamoEndpoint := getEnv("DYNAMODB_ENDPOINT", awsEndpoint)
	dynamoTable := getEnv("DYNAMODB_TABLE", cfg["DYNAMODB_TABLE"])
	dynamoSharedDataTable := getEnv("DYNAMODB_SHARED_DATA_TABLE", cfg["DYNAMODB_SHARED_DATA_TABLE"])
	dynamoOutboxTable := getEnv("DYNAMODB_OUTBOX_TABLE", cfg["DYNAMODB_OUTBOX_TABLE"])
	eventBusName := getEnv("EVENT_BUS_NAME", cfg["EVENT_BUS_NAME"])

	return EnvConfig{
		Env:                     env,
		AwsRegion:               region,
		AwsEndpoint:             awsEndpoint,
		DynamoDBEndpoint:        dynamoEndpoint,
		DynamoDBTable:           dynamoTable,
		DynamoDBSharedDataTable: dynamoSharedDataTable,
		DynamoDBOutboxTable:     dynamoOutboxTable,
		EventBusName:            eventBusName,
	}
}

// getEnv3 returns the first non-empty value from three env-var keys.
func getEnv3(key1, key2, fallback string) string {
	if v := os.Getenv(key1); v != "" {
		return v
	}
	if v := os.Getenv(key2); v != "" {
		return v
	}
	return fallback
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
