package main

import (
	"strings"
	"testing"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/config"
)

func TestValidateEnvConfigRequiresDynamoDBTable(t *testing.T) {
	if err := validateEnvConfig(config.EnvConfig{DynamoDBTable: "customers-table"}); err != nil {
		t.Fatalf("validateEnvConfig() error = %v", err)
	}

	err := validateEnvConfig(config.EnvConfig{})
	if err == nil || !strings.Contains(err.Error(), "DYNAMODB_TABLE") {
		t.Fatalf("validateEnvConfig() error = %v, want missing DYNAMODB_TABLE error", err)
	}
}
