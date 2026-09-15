package config

import (
	"strings"
	"testing"
)

func TestEnvConfigValidate(t *testing.T) {
	if err := (EnvConfig{DynamoDBTable: "customers-table", DynamoDBSharedDataTable: "shared-table", DynamoDBOutboxTable: "outbox-table"}).Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	err := (EnvConfig{}).Validate()
	if err == nil || !strings.Contains(err.Error(), "DYNAMODB_TABLE") {
		t.Fatalf("Validate() error = %v, want missing DYNAMODB_TABLE error", err)
	}

	err2 := (EnvConfig{DynamoDBTable: "customers-table"}).Validate()
	if err2 == nil || !strings.Contains(err2.Error(), "DYNAMODB_SHARED_DATA_TABLE") {
		t.Fatalf("Validate() error = %v, want missing DYNAMODB_SHARED_DATA_TABLE error", err2)
	}

	err3 := (EnvConfig{DynamoDBTable: "customers-table", DynamoDBSharedDataTable: "shared"}).Validate()
	if err3 == nil || !strings.Contains(err3.Error(), "DYNAMODB_OUTBOX_TABLE") {
		t.Fatalf("Validate() error = %v, want missing DYNAMODB_OUTBOX_TABLE error", err3)
	}
}

func TestLoadEnvConfigDynamoDBTable(t *testing.T) {
	t.Run("settings fallback", func(t *testing.T) {
		t.Setenv("DYNAMODB_TABLE", "")
		config := LoadEnvConfig(map[string]string{"DYNAMODB_TABLE": "settings-table"})
		if config.DynamoDBTable != "settings-table" {
			t.Fatalf("DynamoDBTable = %q, want settings-table", config.DynamoDBTable)
		}
	})

	t.Run("environment override", func(t *testing.T) {
		t.Setenv("DYNAMODB_TABLE", "environment-table")
		config := LoadEnvConfig(map[string]string{"DYNAMODB_TABLE": "settings-table"})
		if config.DynamoDBTable != "environment-table" {
			t.Fatalf("DynamoDBTable = %q, want environment-table", config.DynamoDBTable)
		}
	})

	t.Run("missing", func(t *testing.T) {
		t.Setenv("DYNAMODB_TABLE", "")
		config := LoadEnvConfig(nil)
		if config.DynamoDBTable != "" {
			t.Fatalf("DynamoDBTable = %q, want empty", config.DynamoDBTable)
		}
	})
}
