package config

import (
	"strings"
	"testing"
)

func TestEnvConfigValidate(t *testing.T) {
	valid := EnvConfig{
		DynamoDBTable: "customers-table", DynamoDBSharedDataTable: "shared-table",
		DynamoDBOutboxTable: "outbox-table", EventBusName: "fincard-event-bus-dev",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	missing := []struct {
		name    string
		config  EnvConfig
		wantKey string
	}{
		{name: "all", config: EnvConfig{}, wantKey: "DYNAMODB_TABLE"},
		{name: "shared data table", config: EnvConfig{DynamoDBTable: "customers-table"}, wantKey: "DYNAMODB_SHARED_DATA_TABLE"},
		{name: "outbox table", config: EnvConfig{DynamoDBTable: "customers-table", DynamoDBSharedDataTable: "shared"}, wantKey: "DYNAMODB_OUTBOX_TABLE"},
		{name: "event bus", config: EnvConfig{
			DynamoDBTable: "customers-table", DynamoDBSharedDataTable: "shared", DynamoDBOutboxTable: "outbox",
		}, wantKey: "EVENT_BUS_NAME"},
	}

	for _, test := range missing {
		t.Run(test.name, func(t *testing.T) {
			err := test.config.Validate()
			if err == nil || !strings.Contains(err.Error(), test.wantKey) {
				t.Fatalf("Validate() error = %v, want missing %s error", err, test.wantKey)
			}
		})
	}
}

func TestLoadEnvConfigEventBusName(t *testing.T) {
	t.Run("settings fallback", func(t *testing.T) {
		t.Setenv("EVENT_BUS_NAME", "")
		config := LoadEnvConfig(map[string]string{"EVENT_BUS_NAME": "fincard-event-bus-dev"})
		if config.EventBusName != "fincard-event-bus-dev" {
			t.Fatalf("EventBusName = %q, want fincard-event-bus-dev", config.EventBusName)
		}
	})

	t.Run("environment override", func(t *testing.T) {
		t.Setenv("EVENT_BUS_NAME", "fincard-event-bus-prod")
		config := LoadEnvConfig(map[string]string{"EVENT_BUS_NAME": "fincard-event-bus-dev"})
		if config.EventBusName != "fincard-event-bus-prod" {
			t.Fatalf("EventBusName = %q, want fincard-event-bus-prod", config.EventBusName)
		}
	})

	t.Run("missing", func(t *testing.T) {
		t.Setenv("EVENT_BUS_NAME", "")
		config := LoadEnvConfig(nil)
		if config.EventBusName != "" {
			t.Fatalf("EventBusName = %q, want empty", config.EventBusName)
		}
	})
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
