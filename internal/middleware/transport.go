// Package middleware provides HTTP middlewares and transports.
package middleware

import (
	"net/http"

	"github.com/Golang-Training-Team/pkg/common/logger"
)

// TracingTransport is an http.RoundTripper that adds tracing to requests.
type TracingTransport struct {
	ServiceName string
	Base        http.RoundTripper
}

// RoundTrip executes a single HTTP transaction.
func (t *TracingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	ctx := req.Context()
	req = req.Clone(ctx)

	req.Header.Set(logger.RequestSourceHeader, t.ServiceName)

	correlationID, ok := logger.CorrelationIDFromContext(ctx)
	if ok {
		req.Header.Set(logger.CorrelationIDHeader, correlationID)
	}

	return base.RoundTrip(req)
}
