package getcustomerprofile

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
)

type stubProfileRepository struct {
	created       model.Profile
	profile       model.Profile
	err           error
	getErr        error
	calls         int
	getCalls      int
	gotCustomerID string
	updatedStatus model.ProfileStatus
	updatedAt     time.Time
	updateErr     error
	updateCalls   int
	operations    *[]string
	outboxEvent   *event.OutboxEvent
}

func (repository *stubProfileRepository) UpdateProfileStatus(
	_ context.Context, customerID string, status model.ProfileStatus, updatedAt time.Time, outboxEvent *event.OutboxEvent,
) error {
	repository.updateCalls++
	repository.gotCustomerID = customerID
	repository.updatedStatus = status
	repository.updatedAt = updatedAt
	repository.outboxEvent = outboxEvent
	if repository.updateErr != nil {
		return repository.updateErr
	}
	return nil
}

func (repository *stubProfileRepository) CreateCustomerProfile(_ context.Context, profile model.Profile) error {
	repository.calls++
	repository.created = profile
	if repository.operations != nil {
		*repository.operations = append(*repository.operations, "repository")
	}
	return repository.err
}

func (repository *stubProfileRepository) GetProfileByCustomerID(_ context.Context, customerID string) (model.Profile, error) {
	repository.getCalls++
	repository.gotCustomerID = customerID
	return repository.profile, repository.getErr
}


func TestServiceGetProfile(t *testing.T) {
	want := model.Profile{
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
			if got != (model.Profile{}) {
				t.Fatalf("GetProfile() = %#v, want zero profile", got)
			}
			if repository.getCalls != 1 {
				t.Fatalf("repository calls = %d, want 1", repository.getCalls)
			}
		})
	}
}
