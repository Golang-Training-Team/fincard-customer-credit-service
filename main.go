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

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/config"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/handler"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/httpclient"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/platform/dynamodb"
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

	// Fail-fast in dev when AWS endpoint is unresolved.
	if envConfig.Env == "dev" && envConfig.AwsEndpoint == "" {
		slog.Error("AWS_ENDPOINT is required in dev mode (LocalStack)")
		return fmt.Errorf("AWS_ENDPOINT is required in dev mode")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dbClient, err := dynamodb.NewClient(ctx, envConfig)
	if err != nil {
		slog.Error("failed to create DynamoDB client", "error", err)
		return err
	}

	healthHandler := handler.NewHealthHandler(dbClient)
	httpClient := httpclient.NewHTTPClient(appConfig.AppName)
	_ = httpClient

	srv := &http.Server{
		Addr:              appConfig.AppAddr,
		Handler:           internal.NewRouter(healthHandler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Graceful shutdown on SIGINT / SIGTERM.
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		slog.Info("shutting down gracefully")

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("server shutdown error", "error", err)
		}
	}()

	slog.Info("starting server", "app", appConfig.AppName, "addr", appConfig.AppAddr, "env", envConfig.Env)

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("server error", "error", err)
		return err
	}

	slog.Info("server exited cleanly")
	return nil
}
