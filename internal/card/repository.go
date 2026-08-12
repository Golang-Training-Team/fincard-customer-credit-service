package card

import (
	"context"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/entity"
)

/*
Temporary Repository for Card. Will be replaced with a more
detail when docs ready.
*/

type Repository interface {
	List(ctx context.Context) ([]entity.Card, error)
	GetByID(ctx context.Context, id string) (entity.Card, error)
	Create(ctx context.Context, card entity.Card) (entity.Card, error)
}

type repository struct {
	cards []entity.Card
}

func NewRepository() Repository {
	return &repository{
		cards: []entity.Card{},
	}
}

func (r *repository) List(ctx context.Context) ([]entity.Card, error) {
	return r.cards, nil
}

func (r *repository) GetByID(ctx context.Context, id string) (entity.Card, error) {
	return entity.Card{}, nil
}

func (r *repository) Create(ctx context.Context, card entity.Card) (entity.Card, error) {
	return entity.Card{}, nil
}
