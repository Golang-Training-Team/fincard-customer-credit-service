package getcardrule

import (
	"context"
	"errors"
	"testing"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
)

type mockStore struct {
	rule  model.CardRule
	err   error
	calls int
	ctx   context.Context
}

func (m *mockStore) GetCardRule(ctx context.Context) (model.CardRule, error) {
	m.calls++
	m.ctx = ctx
	return m.rule, m.err
}

func TestService_GetCardRule(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		type contextKey string
		const traceKey contextKey = "trace"
		ctx := context.WithValue(context.Background(), traceKey, "trace-123")

		expectedRule := model.CardRule{
			AutoApproveScore:  650,
			ManualReviewScore: 500,
			MinIncome:         5000000,
			MinAge:            18,
		}
		s := &mockStore{rule: expectedRule}
		svc := NewService(s)

		rule, err := svc.GetCardRule(ctx)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if s.calls != 1 {
			t.Fatalf("store calls = %d, want 1", s.calls)
		}
		if s.ctx.Value(traceKey) != "trace-123" {
			t.Errorf("context value = %v, want trace-123", s.ctx.Value(traceKey))
		}
		if rule != expectedRule {
			t.Errorf("Expected rule %v, got %v", expectedRule, rule)
		}
	})

	t.Run("error", func(t *testing.T) {
		expectedErr := errors.New("db error")
		s := &mockStore{err: expectedErr}
		svc := NewService(s)

		rule, err := svc.GetCardRule(context.Background())
		if !errors.Is(err, expectedErr) {
			t.Errorf("Expected error %v, got %v", expectedErr, err)
		}
		if s.calls != 1 {
			t.Fatalf("store calls = %d, want 1", s.calls)
		}
		if rule != (model.CardRule{}) {
			t.Errorf("Expected zero CardRule on error, got %+v", rule)
		}
	})
}
