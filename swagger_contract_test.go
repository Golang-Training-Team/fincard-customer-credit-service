package main

import (
	"os"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

type openAPIContract struct {
	OpenAPI string `yaml:"openapi"`
	Info    struct {
		Version string `yaml:"version"`
	} `yaml:"info"`
	Paths      map[string]map[string]openAPIOperation `yaml:"paths"`
	Components struct {
		Schemas map[string]openAPISchema `yaml:"schemas"`
	} `yaml:"components"`
}

type openAPIOperation struct {
	Parameters  []any          `yaml:"parameters"`
	RequestBody map[string]any `yaml:"requestBody"`
	Responses   map[string]any `yaml:"responses"`
}

type openAPISchema struct {
	AdditionalProperties bool           `yaml:"additionalProperties"`
	Required             []string       `yaml:"required"`
	Properties           map[string]any `yaml:"properties"`
}

func TestSwaggerMatchesVersionAndRegisteredRoutes(t *testing.T) {
	document, err := os.ReadFile("swagger.yaml")
	if err != nil {
		t.Fatalf("read swagger.yaml: %v", err)
	}

	var contract openAPIContract
	if err := yaml.Unmarshal(document, &contract); err != nil {
		t.Fatalf("parse swagger.yaml: %v", err)
	}
	if contract.OpenAPI != "3.0.3" {
		t.Fatalf("openapi = %q, want 3.0.3", contract.OpenAPI)
	}

	version, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("read VERSION: %v", err)
	}
	if contract.Info.Version != strings.TrimSpace(string(version)) {
		t.Fatalf("info.version = %q, VERSION = %q", contract.Info.Version, strings.TrimSpace(string(version)))
	}

	wantRoutes := map[string][]string{
		"/health":                            {"get"},
		"/ready":                             {"get"},
		"/v1/customers":                      {"post"},
		"/v1/card-applications":              {"post"},
		"/v1/card-applications/{id}/approve": {"post"},
		"/v1/card-applications/{id}/reject":  {"post"},
	}
	if len(contract.Paths) != len(wantRoutes) {
		t.Fatalf("documented path count = %d, want %d", len(contract.Paths), len(wantRoutes))
	}
	for path, methods := range wantRoutes {
		pathItem, ok := contract.Paths[path]
		if !ok {
			t.Errorf("swagger is missing path %s", path)
			continue
		}
		for _, method := range methods {
			if _, ok := pathItem[method]; !ok {
				t.Errorf("swagger is missing %s %s", strings.ToUpper(method), path)
			}
		}
	}
	if _, ok := contract.Paths["/healthz"]; ok {
		t.Error("swagger must not document unregistered /healthz")
	}

	createOperation := contract.Paths["/v1/customers"]["post"]
	for _, status := range []string{"201", "400", "401", "403", "409", "500"} {
		if _, ok := createOperation.Responses[status]; !ok {
			t.Errorf("POST /v1/customers is missing response %s", status)
		}
	}
	if len(createOperation.Parameters) != 4 || createOperation.RequestBody == nil {
		t.Errorf("POST /v1/customers must document four gateway headers and a request body")
	}

	requestSchema := contract.Components.Schemas["CreateCustomerRequest"]
	if requestSchema.AdditionalProperties || len(requestSchema.Required) != 5 || len(requestSchema.Properties) != 5 {
		t.Errorf("CreateCustomerRequest must contain exactly five required properties and reject extras")
	}
	responseSchema := contract.Components.Schemas["CreateCustomerResponse"]
	if len(responseSchema.Required) != 4 || len(responseSchema.Properties) != 4 {
		t.Errorf("CreateCustomerResponse must contain exactly four required properties")
	}
}
