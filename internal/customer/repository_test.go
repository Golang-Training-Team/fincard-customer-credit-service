package customer

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestInMemoryProfileRepositoryContract(t *testing.T) {
	testProfileRepositoryContract(t, func() ProfileRepository {
		return &inMemoryProfileRepository{profiles: make(map[string]Profile)}
	})
}

func testProfileRepositoryContract(t *testing.T, newRepository func() ProfileRepository) {
	t.Helper()

	t.Run("create and get profile", func(t *testing.T) {
		repository := newRepository()
		profile := repositoryTestProfile("customer-1")

		if err := repository.Create(context.Background(), profile); err != nil {
			t.Fatalf("Create() unexpected error: %v", err)
		}

		got, err := repository.GetByCustomerID(context.Background(), profile.CustomerID)
		if err != nil {
			t.Fatalf("GetByCustomerID() unexpected error: %v", err)
		}
		if !reflect.DeepEqual(got, profile) {
			t.Fatalf("GetByCustomerID() = %#v, want %#v", got, profile)
		}
	})

	t.Run("duplicate ID", func(t *testing.T) {
		repository := newRepository()
		profile := repositoryTestProfile("duplicate-customer")
		if err := repository.Create(context.Background(), profile); err != nil {
			t.Fatalf("first Create() unexpected error: %v", err)
		}

		err := repository.Create(context.Background(), profile)
		if !errors.Is(err, ErrProfileAlreadyExists) {
			t.Fatalf("second Create() error = %v, want errors.Is(..., ErrProfileAlreadyExists)", err)
		}
	})

	t.Run("missing ID", func(t *testing.T) {
		repository := newRepository()

		_, err := repository.GetByCustomerID(context.Background(), "missing-customer")
		if !errors.Is(err, ErrProfileNotFound) {
			t.Fatalf("GetByCustomerID() error = %v, want errors.Is(..., ErrProfileNotFound)", err)
		}
	})
}

type inMemoryProfileRepository struct {
	profiles map[string]Profile
}

func (repository *inMemoryProfileRepository) Create(_ context.Context, profile Profile) error {
	if _, exists := repository.profiles[profile.CustomerID]; exists {
		return fmt.Errorf("create profile %q: %w", profile.CustomerID, ErrProfileAlreadyExists)
	}
	repository.profiles[profile.CustomerID] = profile
	return nil
}

func (repository *inMemoryProfileRepository) GetByCustomerID(_ context.Context, customerID string) (Profile, error) {
	profile, exists := repository.profiles[customerID]
	if !exists {
		return Profile{}, fmt.Errorf("get profile %q: %w", customerID, ErrProfileNotFound)
	}
	return profile, nil
}

func repositoryTestProfile(customerID string) Profile {
	return Profile{
		CustomerID:    customerID,
		FullName:      "Nguyễn Văn An",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		CreatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
	}
}
