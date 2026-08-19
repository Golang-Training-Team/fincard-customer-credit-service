package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/config"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/handler"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/platform/dynamodb"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/router"
)

func main() {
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
		os.Exit(1)
	}
	envConfig := config.LoadEnvConfig(appConfig.RawSettings())

	// JSON structured logging for production readiness.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	// Fail-fast: dev mode must never silently fall through to real AWS.
	if envConfig.Env == "dev" && envConfig.DynamoDBEndpoint == "" {
		slog.Error("AWS endpoint is empty in dev mode; set AWS_ENDPOINT_URL or AWS_ENDPOINT env var, or add AWS_ENDPOINT to config/dev/settings.cfg")
		os.Exit(1)
	}
	slog.Info("aws configuration loaded",
		"aws_endpoint", envConfig.AwsEndpoint,
		"dynamodb_endpoint", envConfig.DynamoDBEndpoint,
	)

	ctx := context.Background()
	dbClient, err := dynamodb.NewClient(ctx, envConfig)
	if err != nil {
		slog.Error("failed to initialize dynamodb client", "error", err)
		os.Exit(1)
	}

	healthHandler := handler.NewHealthHandler(dbClient)
	r := router.New(healthHandler)

	srv := &http.Server{
		Addr:         appConfig.AppAddr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown.
	go func() {
		slog.Info("starting server",
			"app", appConfig.AppName,
			"addr", appConfig.AppAddr,
			"env", envConfig.Env,
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server listen failed", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("received shutdown signal, shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		cancel()
		slog.Error("server forced to shutdown", "error", err)
		os.Exit(1)
	}

	slog.Info("server exited cleanly")
}
