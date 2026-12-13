// Package getcustomerprofile implements retrieving an authenticated customer's profile.
package getcustomerprofile

import (
	"context"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/store"
)

// Service retrieves customer profiles.
type Service interface {
	GetProfile(ctx context.Context, customerID string) (model.Profile, error)
}

type service struct {
	store store.CustomerProfileStore
}

var _ Service = (*service)(nil)

// NewService creates a customer profile query service.
func NewService(profileStore store.CustomerProfileStore) Service {
	return &service{store: profileStore}
}

// GetProfile retrieves a customer profile by its authenticated customer ID.
func (s *service) GetProfile(ctx context.Context, customerID string) (model.Profile, error) {
	return s.store.GetProfileByCustomerID(ctx, customerID)
}
