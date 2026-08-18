package middleware

import "net/http"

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

	req.Header.Set(RequestSourceHeader, t.ServiceName)

	// TODO: Replace code with the common package when available.
	correlationID := GetCorrelationID(ctx)
	if correlationID != "" {
		req.Header.Set(CorrelationIDHeader, correlationID)
	}

	return base.RoundTrip(req)
}
