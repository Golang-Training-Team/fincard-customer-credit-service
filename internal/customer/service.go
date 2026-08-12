package customer

import (
	"context"
	"strconv"
	"time"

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

func (s *Service) List(ctx context.Context) ([]entity.Customer, error) {
	return s.repo.List(ctx)
}

func (s *Service) GetByID(ctx context.Context, id string) (entity.Customer, error) {
	customer, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return entity.Customer{}, ErrCustomerNotFound
	}

	return customer, nil
}

func (s *Service) Create(ctx context.Context, customer entity.CustomerRegisterInput) (entity.Customer, error) {
	newCustomer := entity.Customer{
		ID:          strconv.FormatInt(time.Now().UnixMilli(), 10),
		Name:        customer.Name,
		PhoneNumber: customer.PhoneNumber,
		CognitoSub:  "123",
		Email:       customer.Email,
		IsActive:    true,
	}
	return s.repo.Create(ctx, newCustomer)
}
