package cardrule

import (
	"context"
)

// Service provides card rules.
type Service interface {
	GetCardRule(ctx context.Context) (CardRule, error)
}

type service struct {
	repository Repository
}

// NewService creates a new card rule service.
func NewService(repository Repository) Service {
	return &service{
		repository: repository,
	}
}

// GetCardRule retrieves the current card rule from the repository.
func (s *service) GetCardRule(ctx context.Context) (CardRule, error) {
	return s.repository.GetCardRule(ctx)
}
