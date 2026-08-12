package card

import (
	"context"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/entity"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) List(ctx context.Context) ([]entity.Card, error) {
	return s.repo.List(ctx)
}

func (s *Service) GetByID(ctx context.Context, id string) (entity.Card, error) {
	card, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return entity.Card{}, ErrCardNotFound
	}

	return card, nil
}

func (s *Service) Create(ctx context.Context, card entity.Card) (entity.Card, error) {
	return s.repo.Create(ctx, card)
}
