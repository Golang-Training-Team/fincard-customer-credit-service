// Package main is the entrypoint for the service.
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardapplication"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardrule"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/config"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/customer"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/docs"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/eventbridge"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/health"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/httpclient"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/store"
	"github.com/Golang-Training-Team/pkg/common/logger"
)

//go:embed swagger.yaml
var swaggerSpec []byte

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

//nolint:funlen
func run() error {
	configPath := resolveConfigPath()
	appConfig, err := config.LoadAppConfig(configPath)
	if err != nil {
		logger.ErrorContext(context.Background(), "failed to load app config", "error", err, "path", configPath)
		return err
	}
	envConfig := config.LoadEnvConfig(appConfig.RawSettings())

	if err := initLogger(); err != nil {
		logger.ErrorContext(context.Background(), "failed to initialize logger", "error", err)
		return err
	}
	if err := envConfig.Validate(); err != nil {
		logger.ErrorContext(context.Background(), "invalid environment config", "error", err)
		return err
	}

	httpClient := httpclient.NewHTTPClient(appConfig.AppName)
	_ = httpClient

	// 3. Initialize DynamoDB client for readiness probe.
	dbClient, err := store.NewClient(context.Background(), envConfig)
	if err != nil {
		logger.ErrorContext(context.Background(), "failed to create DynamoDB client", "error", err)
		return err
	}

	// 4. Initialize EventBridge client.
	eventBridgeClient, err := eventbridge.NewClient(context.Background(), envConfig)
	if err != nil {
		logger.ErrorContext(context.Background(), "failed to create EventBridge client", "error", err)
		return err
	}

	// 5. Build application dependencies and router.
	healthHandler := health.NewHandler(dbClient)
	// Fail fast before wiring the publisher: an empty bus name would silently target the
	// default bus, which fincard-infra does not provision.
	if envConfig.EventBusName == "" {
		logger.ErrorContext(context.Background(), "EVENT_BUS_NAME is required to initialize the EventBridge publisher")
		return fmt.Errorf("EVENT_BUS_NAME is required")
	}
	profileRepository := customer.NewDynamoDBProfileRepository(
		dbClient, envConfig.DynamoDBTable, envConfig.DynamoDBOutboxTable,
	)
	eventPublisher := customer.NewEventBridgePublisher(eventBridgeClient, envConfig.EventBusName)
	profileService := customer.NewService(profileRepository, eventPublisher)
	customerHandler := customer.NewHandler(profileService)

	cardRuleRepository := cardrule.NewRepository(dbClient, envConfig.DynamoDBSharedDataTable)
	cardRuleService := cardrule.NewService(cardRuleRepository)

	cardAppRepository := cardapplication.NewRepository(dbClient, envConfig.DynamoDBTable, envConfig.DynamoDBOutboxTable)
	cardAppService := cardapplication.NewService(cardAppRepository, cardRuleService, profileService)
	cardAppHandler := cardapplication.NewHandler(cardAppService)
	docsHandler := docs.NewHandler(swaggerSpec)

	router := internal.NewRouter(healthHandler, customerHandler, cardAppHandler, docsHandler)

	// 6. Start HTTP server with slowloris protection.
	srv := &http.Server{
		Addr:              appConfig.AppAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.InfoContext(
		context.Background(), "starting service", "app", appConfig.AppName,
		"addr", appConfig.AppAddr, "env", envConfig.Env,
	)

	if err := srv.ListenAndServe(); err != nil {
		logger.ErrorContext(context.Background(), "failed to start server", "error", err)
		return err
	}
	return nil
}

func resolveConfigPath() string {
	if configPath := os.Getenv("APP_CONFIG_PATH"); configPath != "" {
		return configPath
	}

	env := os.Getenv("ENV")
	if env == "" {
		env = "local"
	}
	return fmt.Sprintf("config/%s/settings.cfg", env)
}

func initLogger() error {
	commonLogger, err := logger.New(logger.Config{
		Level:  slog.LevelDebug,
		Output: os.Stdout,
	})
	if err != nil {
		return err
	}
	logger.SetDefault(commonLogger)
	return nil
}
