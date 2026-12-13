// Package getcardrule provides business logic for retrieving card rules.
package getcardrule

import (
	"context"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/store"
)

// Service provides card rules.
type Service interface {
	GetCardRule(ctx context.Context) (model.CardRule, error)
}

type service struct {
	store store.CardRuleStore
}

// NewService creates a new card rule service.
func NewService(ruleStore store.CardRuleStore) Service {
	return &service{
		store: ruleStore,
	}
}

// GetCardRule retrieves the current card rule from the store.
func (s *service) GetCardRule(ctx context.Context) (model.CardRule, error) {
	return s.store.GetCardRule(ctx)
}
