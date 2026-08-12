package customer

import (
	"context"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/entity"
)

/*
Temporary Repository for Customer. Will be replaced with a more
detail when docs ready.
*/

type Repository interface {
	List(ctx context.Context) ([]entity.Customer, error)
	GetByID(ctx context.Context, id string) (entity.Customer, error)
	Create(ctx context.Context, customer entity.Customer) (entity.Customer, error)
}

type repository struct {
	customers []entity.Customer
}

func NewRepository() Repository {
	return &repository{
		customers: []entity.Customer{},
	}
}

func (r *repository) List(ctx context.Context) ([]entity.Customer, error) {
	return r.customers, nil
}

func (r *repository) GetByID(ctx context.Context, id string) (entity.Customer, error) {
	for _, c := range r.customers {
		if c.ID == id {
			return c, nil
		}
	}
	return entity.Customer{}, ErrCustomerNotFound
}

func (r *repository) Create(ctx context.Context, customer entity.Customer) (entity.Customer, error) {
	r.customers = append(r.customers, customer)
	return customer, nil
}
