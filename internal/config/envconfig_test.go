package config

import "testing"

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
