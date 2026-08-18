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

	// Current service becomes the caller of the downstream service.
	req.Header.Set(RequestSourceHeader, t.ServiceName)

	// Propagate correlation ID from the active context.
	correlationID := GetCorrelationID(ctx)
	if correlationID != "" {
		req.Header.Set(CorrelationIDHeader, correlationID)
	}

	return base.RoundTrip(req)
}
