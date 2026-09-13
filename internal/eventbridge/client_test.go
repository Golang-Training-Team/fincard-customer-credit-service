package eventbridge

import (
	"context"
	"testing"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
)

func TestNewClientUsesConfiguredRegionAndEndpoint(t *testing.T) {
	client, err := NewClient(context.Background(), config.EnvConfig{
		AwsRegion:   "ap-southeast-1",
		AwsEndpoint: "http://localhost:4566",
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	options := client.Options()
	if options.Region != "ap-southeast-1" {
		t.Errorf("region = %q, want ap-southeast-1", options.Region)
	}
	if aws.ToString(options.BaseEndpoint) != "http://localhost:4566" {
		t.Errorf("base endpoint = %q, want http://localhost:4566", aws.ToString(options.BaseEndpoint))
	}
}
