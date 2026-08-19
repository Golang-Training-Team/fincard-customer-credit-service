package middleware

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/Golang-Training-Team/pkg/common/logger"
)

type mockRoundTripperFunc struct {
	roundTripFunc func(req *http.Request) (*http.Response, error)
}

func (m *mockRoundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return m.roundTripFunc(req)
}

func TestTransport(t *testing.T) {
	t.Run("propagates service name and correlation ID from context", func(t *testing.T) {
		const serviceName = "my-test-service"
		const correlationID = "test-correlation-id-123"

		var capturedHeader http.Header

		mockBase := &mockRoundTripperFunc{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				capturedHeader = req.Header
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       http.NoBody,
				}, nil
			},
		}

		transport := &TracingTransport{
			ServiceName: serviceName,
			Base:        mockBase,
		}

		// Create a request with context containing correlation ID
		ctx := context.WithValue(context.Background(), correlationIDKey, correlationID)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com", nil)
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}

		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatalf("unexpected error from RoundTrip: %v", err)
		}
		if resp.Body != nil {
			defer resp.Body.Close()
		}

		if resp.StatusCode != http.StatusOK {
			t.Errorf("expected status 200, got %d", resp.StatusCode)
		}
		resourceHeader := logger.RequestSourceHeader
		// Assert headers were correctly set on downstream request
		if got := capturedHeader.Get(resourceHeader); got != serviceName {
			t.Errorf("expected %s header to be %q, got %q", resourceHeader, serviceName, got)
		}

		if got := capturedHeader.Get(logger.CorrelationIDHeader); got != correlationID {
			t.Errorf("expected %s header to be %q, got %q", logger.CorrelationIDHeader, correlationID, got)
		}
	})

	t.Run("does not set correlation ID header if missing in context", func(t *testing.T) {
		const serviceName = "my-test-service"

		var capturedHeader http.Header

		mockBase := &mockRoundTripperFunc{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				capturedHeader = req.Header
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       http.NoBody,
				}, nil
			},
		}

		transport := &TracingTransport{
			ServiceName: serviceName,
			Base:        mockBase,
		}

		req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}

		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatalf("unexpected error from RoundTrip: %v", err)
		}
		if resp.Body != nil {
			defer resp.Body.Close()
		}
		resourceHeader := logger.RequestSourceHeader
		if got := capturedHeader.Get(resourceHeader); got != serviceName {
			t.Errorf("expected %s header to be %q, got %q", resourceHeader, serviceName, got)
		}

		if got := capturedHeader.Get(logger.CorrelationIDHeader); got != "" {
			t.Errorf("expected correlation ID header to be empty, got %q", got)
		}
	})

	t.Run("uses http.DefaultTransport if Base is nil", func(t *testing.T) {
		// Save original DefaultTransport and restore after test
		origDefaultTransport := http.DefaultTransport
		defer func() {
			http.DefaultTransport = origDefaultTransport
		}()

		var called bool
		mockDefault := &mockRoundTripperFunc{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				called = true
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       http.NoBody,
				}, nil
			},
		}

		// Override http.DefaultTransport
		http.DefaultTransport = mockDefault

		transport := &TracingTransport{
			ServiceName: "fallback-test",
			Base:        nil, // explicitly nil
		}

		req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}

		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatalf("unexpected error from RoundTrip: %v", err)
		}
		if resp.Body != nil {
			defer resp.Body.Close()
		}

		if !called {
			t.Error("expected http.DefaultTransport to be called but it was not")
		}
	})

	t.Run("returns error from base transport", func(t *testing.T) {
		expectedErr := errors.New("network error")
		mockBase := &mockRoundTripperFunc{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				return nil, expectedErr
			},
		}

		transport := &TracingTransport{
			ServiceName: "err-service",
			Base:        mockBase,
		}

		req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}

		_, err = transport.RoundTrip(req)
		if !errors.Is(err, expectedErr) {
			t.Errorf("expected error %v, got %v", expectedErr, err)
		}
	})
}
