package customer

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Golang-Training-Team/pkg/common/constant"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
)

type stubProfileRepository struct {
	created       Profile
	profile       Profile
	err           error
	getErr        error
	calls         int
	getCalls      int
	gotCustomerID string
}

func (repository *stubProfileRepository) CreateCustomerProfile(_ context.Context, profile Profile) error {
	repository.calls++
	repository.created = profile
	return repository.err
}

func (repository *stubProfileRepository) GetProfileByCustomerID(_ context.Context, customerID string) (Profile, error) {
	repository.getCalls++
	repository.gotCustomerID = customerID
	return repository.profile, repository.getErr
}

func TestServiceCreateProfile(t *testing.T) {
	repository := &stubProfileRepository{}
	service := NewService(repository)
	wantTime := time.Date(2026, time.August, 17, 8, 0, 0, 123, time.FixedZone("ICT", 7*60*60))
	service.now = func() time.Time { return wantTime }
	input := validCreateProfileInput()

	got, err := service.CreateProfile(context.Background(), input)
	if err != nil {
		t.Fatalf("CreateProfile() error = %v", err)
	}

	want := Profile{
		CustomerID: input.CustomerID, FullName: input.FullName, PhoneNumber: input.PhoneNumber,
		NationalID: input.NationalID, DateOfBirth: input.DateOfBirth, MonthlyIncome: input.MonthlyIncome,
		CreatedAt: wantTime.UTC(), UpdatedAt: wantTime.UTC(),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CreateProfile() = %#v, want %#v", got, want)
	}
	if repository.calls != 1 || !reflect.DeepEqual(repository.created, want) {
		t.Fatalf("repository received %#v in %d calls, want %#v in one call", repository.created, repository.calls, want)
	}
}

func TestServiceCreateProfilePropagatesRepositoryErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "duplicate", err: apperrors.Conflict("Customer profile already exists")},
		{name: "persistence", err: errors.New("dynamodb unavailable")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &stubProfileRepository{err: test.err}
			service := NewService(repository)

			_, err := service.CreateProfile(context.Background(), validCreateProfileInput())
			if !errors.Is(err, test.err) {
				t.Fatalf("CreateProfile() error = %v, want %v", err, test.err)
			}
			if repository.calls != 1 {
				t.Fatalf("repository calls = %d, want 1", repository.calls)
			}
		})
	}
}

func TestServiceCreateProfileValidatesDateOfBirth(t *testing.T) {
	tests := []struct {
		name        string
		dateOfBirth string
	}{
		{name: "one day under 18", dateOfBirth: "2008-08-18"},
		{name: "today", dateOfBirth: "2026-08-17"},
		{name: "future", dateOfBirth: "2026-08-18"},
		{name: "invalid format", dateOfBirth: "17-08-1995"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &stubProfileRepository{}
			service := NewService(repository)
			service.now = func() time.Time {
				return time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC)
			}
			input := validCreateProfileInput()
			input.DateOfBirth = test.dateOfBirth

			_, err := service.CreateProfile(context.Background(), input)
			var apiErr *apperrors.ErrorResponse
			if !errors.As(err, &apiErr) || apiErr.Code != string(constant.ValidationError) {
				t.Fatalf("CreateProfile() error = %v, want validation error", err)
			}
			if repository.calls != 0 {
				t.Fatalf("repository calls = %d, want 0", repository.calls)
			}
		})
	}
}

func TestServiceCreateProfileAcceptsEighteenthBirthday(t *testing.T) {
	repository := &stubProfileRepository{}
	service := NewService(repository)
	service.now = func() time.Time {
		return time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC)
	}
	input := validCreateProfileInput()
	input.DateOfBirth = "2008-08-17"

	if _, err := service.CreateProfile(context.Background(), input); err != nil {
		t.Fatalf("CreateProfile() error = %v, want nil", err)
	}
	if repository.calls != 1 {
		t.Fatalf("repository calls = %d, want 1", repository.calls)
	}
}

func TestServiceGetProfile(t *testing.T) {
	want := Profile{
		CustomerID:    "usr_abc123xyz",
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		CreatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, time.August, 18, 8, 0, 0, 0, time.UTC),
	}
	repository := &stubProfileRepository{profile: want}

	got, err := NewService(repository).GetProfile(context.Background(), want.CustomerID)
	if err != nil {
		t.Fatalf("GetProfile() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetProfile() = %#v, want %#v", got, want)
	}
	if repository.getCalls != 1 || repository.gotCustomerID != want.CustomerID {
		t.Fatalf("repository received customer ID %q in %d calls, want %q in one call",
			repository.gotCustomerID, repository.getCalls, want.CustomerID)
	}
}

func TestServiceGetProfilePropagatesRepositoryErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "not found", err: apperrors.NotFound("Customer profile not found")},
		{name: "persistence", err: errors.New("dynamodb unavailable")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &stubProfileRepository{getErr: test.err}

			got, err := NewService(repository).GetProfile(context.Background(), "usr_abc123xyz")
			if !errors.Is(err, test.err) {
				t.Fatalf("GetProfile() error = %v, want %v", err, test.err)
			}
			if got != (Profile{}) {
				t.Fatalf("GetProfile() = %#v, want zero profile", got)
			}
			if repository.getCalls != 1 {
				t.Fatalf("repository calls = %d, want 1", repository.getCalls)
			}
		})
	}
}

func validCreateProfileInput() CreateProfileInput {
	return CreateProfileInput{
		CustomerID: "usr_abc123xyz", FullName: "Nguyen Van A", PhoneNumber: "+84901234567",
		NationalID: "012345678901", DateOfBirth: "1995-01-01", MonthlyIncome: 15000000,
	}
}
