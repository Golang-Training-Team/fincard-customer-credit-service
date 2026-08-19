package main

import (
	"context"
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
	configPath := os.Getenv("APP_CONFIG_PATH")
	if configPath == "" {
		configPath = "config/settings.cfg"
	}

	appConfig, err := config.LoadAppConfig(configPath)
	if err != nil {
		log.Fatal(err)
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
