package customer

import (
	"context"
	"time"

	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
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

// ProfileGetter retrieves customer profiles.
type ProfileGetter interface {
	GetProfile(ctx context.Context, customerID string) (Profile, error)
}

// ProfileService contains the customer profile use cases required by the HTTP handler.
type ProfileService interface {
	ProfileCreator
	ProfileGetter
}

// Service implements customer profile use cases.
type Service struct {
	repository ProfileRepository
	now        func() time.Time
}

var _ ProfileService = (*Service)(nil)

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
	dateOfBirth, err := time.Parse(time.DateOnly, input.DateOfBirth)
	if err != nil {
		return Profile{}, apperrors.ValidationError(map[string]string{
			"date_of_birth": "date_of_birth must use YYYY-MM-DD format",
		})
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if dateOfBirth.After(today.AddDate(-18, 0, 0)) {
		return Profile{}, apperrors.ValidationError(map[string]string{
			"date_of_birth": "customer must be at least 18 years old",
		})
	}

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

// GetProfile retrieves a customer profile by its authenticated customer ID.
func (service *Service) GetProfile(ctx context.Context, customerID string) (Profile, error) {
	return service.repository.GetProfileByCustomerID(ctx, customerID)
}
