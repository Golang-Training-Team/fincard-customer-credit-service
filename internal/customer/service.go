package customer

import (
	"context"
	"time"
)

// CreateProfileInput contains validated values needed to create a customer profile.
type CreateProfileInput struct {
	CustomerID    string
	FullName      string
	PhoneNumber   string
	NationalID    string
	DateOfBirth   string
	MonthlyIncome int64
}

// ProfileCreator creates customer profiles.
type ProfileCreator interface {
	CreateProfile(ctx context.Context, input CreateProfileInput) (Profile, error)
}

// Service implements customer profile use cases.
type Service struct {
	repository ProfileRepository
	now        func() time.Time
}

var _ ProfileCreator = (*Service)(nil)

// NewService creates a customer profile service.
func NewService(repository ProfileRepository) *Service {
	return &Service{
		repository: repository,
		now:        time.Now,
	}
}

// CreateProfile creates and persists a new customer profile.
func (service *Service) CreateProfile(ctx context.Context, input CreateProfileInput) (Profile, error) {
	now := service.now().UTC()
	profile := Profile{
		CustomerID:    input.CustomerID,
		FullName:      input.FullName,
		PhoneNumber:   input.PhoneNumber,
		NationalID:    input.NationalID,
		DateOfBirth:   input.DateOfBirth,
		MonthlyIncome: input.MonthlyIncome,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := service.repository.CreateCustomerProfile(ctx, profile); err != nil {
		return Profile{}, err
	}

	return profile, nil
}
