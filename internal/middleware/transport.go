package middleware

import (
	"net/http"

	"github.com/Golang-Training-Team/pkg/common/logger"
)

type TracingTransport struct {
	ServiceName string
	Base        http.RoundTripper
}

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
