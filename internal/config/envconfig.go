package config

import (
	"os"
)

type EnvConfig struct {
	Env              string
	AwsRegion        string
	AwsLocalEndpoint string
}

func LoadEnvConfig() EnvConfig {
	return EnvConfig{
		Env:              getEnv("ENV", "dev"),
		AwsRegion:        getEnv("AWS_REGION", "ap-southeast-1"),
		AwsLocalEndpoint: getEnv("AWS_LOCAL_ENDPOINT", ""),
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}
