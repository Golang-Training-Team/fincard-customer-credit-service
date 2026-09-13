// Package eventbridge provides AWS EventBridge client initialization.
package eventbridge

import (
	"context"
	"fmt"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge"
)

// NewClient creates an AWS SDK v2 EventBridge client at application startup.
func NewClient(ctx context.Context, cfg config.EnvConfig) (*eventbridge.Client, error) {
	loadOptions := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(cfg.AwsRegion)}
	clientOptions := []func(*eventbridge.Options){}
	if cfg.AwsEndpoint != "" {
		loadOptions = append(loadOptions, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider("test", "test", ""),
		))
		clientOptions = append(clientOptions, func(options *eventbridge.Options) {
			options.BaseEndpoint = aws.String(cfg.AwsEndpoint)
		})
	}

	awsConfig, err := awsconfig.LoadDefaultConfig(ctx, loadOptions...)
	if err != nil {
		return nil, fmt.Errorf("load AWS config for EventBridge: %w", err)
	}
	return eventbridge.NewFromConfig(awsConfig, clientOptions...), nil
}
