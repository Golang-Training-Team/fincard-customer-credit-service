package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/config"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/httpclient"
	"github.com/Golang-Training-Team/pkg/common/logger"
)

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	// 1. Detect environment (default: dev).
	env := os.Getenv("ENV")
	if env == "" {
		env = "dev"
	}

	// 2. Resolve config path: explicit override > env-based fallback.
	configPath := os.Getenv("APP_CONFIG_PATH")
	if configPath == "" {
		configPath = fmt.Sprintf("config/%s/settings.cfg", env)
	}

	appConfig, err := config.LoadAppConfig(configPath)
	if err != nil {
		slog.Error("failed to load app config", "error", err, "path", configPath)
		return err
	}
	envConfig := config.LoadEnvConfig(appConfig.RawSettings())

	commonLogger, err := logger.New(logger.Config{
		Level:  slog.LevelDebug,
		Output: os.Stdout,
	})
	if err != nil {
		log.Fatal(err)
	}

	logger.SetDefault(commonLogger)

	httpClient := httpclient.NewHTTPClient(appConfig.AppName)
	_ = httpClient

	logger.InfoContext(context.Background(), "starting %s on %s in %s environment", appConfig.AppName, appConfig.AppAddr, envConfig.Env)

	if err := http.ListenAndServe(appConfig.AppAddr, internal.NewRouter()); err != nil {
		logger.ErrorContext(context.Background(), "failed to start server: %v", err)
	}
}
