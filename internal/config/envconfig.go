package config

import (
	"os"
)

type EnvConfig struct {
	Env              string
	AwsRegion        string
	AwsLocalEndpoint string
}

func LoadEnvConfig(cfg map[string]string) EnvConfig {
	env := getEnv("ENV", cfg["CONFIG"])
	if env == "" {
		env = "dev"
	}

	region := getEnv("AWS_REGION", cfg["aws_region"])
	if region == "" {
		region = "ap-southeast-1"
	}

	return EnvConfig{
		Env:              env,
		AwsRegion:        region,
		AwsLocalEndpoint: getEnv("AWS_LOCAL_ENDPOINT", cfg["aws_endpoint"]),
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}
