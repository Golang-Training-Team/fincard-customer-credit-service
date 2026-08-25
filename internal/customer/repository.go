package customer

import (
	"context"
	"errors"
)

var (
	ErrProfileAlreadyExists = errors.New("customer profile already exists")
	ErrProfileNotFound      = errors.New("customer profile not found")
)

// ProfileRepository stores and retrieves customer profiles.
type ProfileRepository interface {
	Create(ctx context.Context, profile Profile) error
	GetByCustomerID(ctx context.Context, customerID string) (Profile, error)
}
