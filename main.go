package main

import (
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/config"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/httpclient"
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

	httpClient := httpclient.NewHTTPClient(appConfig.AppName)
	_ = httpClient

	log.Printf("starting %s on %s in %s environment", appConfig.AppName, appConfig.AppAddr, envConfig.Env)

	if err := http.ListenAndServe(appConfig.AppAddr, internal.NewRouter()); err != nil {
		log.Fatal(err)
	}

	slog.Info("server exited cleanly")
}
