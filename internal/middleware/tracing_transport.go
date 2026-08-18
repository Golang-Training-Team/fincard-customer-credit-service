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

	req = req.Clone(req.Context())

	// Current service becomes the caller of the downstream service.
	req.Header.Set(RequestSourceHeader, t.ServiceName)

	// Propagate correlation ID from the active context.
	correlationID := GetCorrelationID(req.Context())
	if correlationID != "" {
		req.Header.Set(CorrelationIDHeader, correlationID)
	}

	return base.RoundTrip(req)
}
