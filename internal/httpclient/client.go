package httpclient

import (
	"net/http"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/middleware"
)

func NewHTTPClient(serviceName string) *http.Client {
	return &http.Client{
		Transport: &middleware.TracingTransport{
			ServiceName: serviceName,
			Base:        http.DefaultTransport,
		},
		Timeout: 15 * time.Second,
	}
}
