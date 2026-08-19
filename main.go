package main

import (
	"log"
	"net/http"
	"os"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/config"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/httpclient"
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

	httpClient := httpclient.NewHTTPClient(appConfig.AppName)
	_ = httpClient

	log.Printf("starting %s on %s in %s environment", appConfig.AppName, appConfig.AppAddr, envConfig.Env)

	if err := http.ListenAndServe(appConfig.AppAddr, internal.NewRouter()); err != nil {
		log.Fatal(err)
	}
}
