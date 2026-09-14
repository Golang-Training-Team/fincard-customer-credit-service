package cardrule

import (
	"context"
	"errors"
	"testing"
)

type mockRepository struct {
	rule CardRule
	err  error
}

func (m *mockRepository) GetCardRule(_ context.Context) (CardRule, error) {
	return m.rule, m.err
}

func TestService_GetCardRule(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		expectedRule := CardRule{
			AutoApproveScore:  650,
			ManualReviewScore: 500,
			MinIncome:         5000000,
			MinAge:            18,
		}
		repo := &mockRepository{rule: expectedRule}
		service := NewService(repo)

		rule, err := service.GetCardRule(context.Background())
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if rule != expectedRule {
			t.Errorf("Expected rule %v, got %v", expectedRule, rule)
		}
	})

	t.Run("error", func(t *testing.T) {
		expectedErr := errors.New("db error")
		repo := &mockRepository{err: expectedErr}
		service := NewService(repo)

		_, err := service.GetCardRule(context.Background())
		if !errors.Is(err, expectedErr) {
			t.Errorf("Expected error %v, got %v", expectedErr, err)
		}
	})
}
