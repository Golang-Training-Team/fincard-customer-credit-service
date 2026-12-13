package createcustomerprofile

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/google/uuid"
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

type stubCustomerEventPublisher struct {
	event      event.CustomerRegisteredEvent
	err        error
	calls      int
	operations *[]string
}

func (publisher *stubCustomerEventPublisher) PublishCustomerRegistered(
	_ context.Context, event event.CustomerRegisteredEvent,
) error {
	publisher.calls++
	publisher.event = event
	if publisher.operations != nil {
		*publisher.operations = append(*publisher.operations, "publisher")
	}
	return publisher.err
}

func TestServiceCreateProfile(t *testing.T) {
	operations := make([]string, 0, 2)
	repository := &stubProfileRepository{operations: &operations}
	publisher := &stubCustomerEventPublisher{operations: &operations}
	service := NewService(repository, publisher)
	wantTime := time.Date(2026, time.August, 17, 8, 0, 0, 123, time.FixedZone("ICT", 7*60*60))
	service.now = func() time.Time { return wantTime }
	service.newEventID = func() string { return "c4b8e21a-9f4a-4a8b-821b-6f8a3c202609" }
	input := validCreateProfileInput()

	got, err := service.CreateProfile(context.Background(), input)
	if err != nil {
		t.Fatalf("CreateProfile() error = %v", err)
	}

	want := model.Profile{
		CustomerID: input.CustomerID, FullName: input.FullName, PhoneNumber: input.PhoneNumber,
		NationalID: input.NationalID, DateOfBirth: input.DateOfBirth, MonthlyIncome: input.MonthlyIncome,
		Status:    model.ProfileStatusPending,
		CreatedAt: wantTime.UTC(), UpdatedAt: wantTime.UTC(),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CreateProfile() = %#v, want %#v", got, want)
	}
	if repository.calls != 1 || !reflect.DeepEqual(repository.created, want) {
		t.Fatalf("repository received %#v in %d calls, want %#v in one call", repository.created, repository.calls, want)
	}
	if publisher.calls != 1 {
		t.Fatalf("publisher calls = %d, want 1", publisher.calls)
	}
	eventID, err := uuid.Parse(publisher.event.Metadata.EventID)
	if err != nil {
		t.Fatalf("event ID %q is not a valid UUID: %v", publisher.event.Metadata.EventID, err)
	}
	if eventID.Version() != 4 {
		t.Fatalf("event ID version = %d, want UUIDv4", eventID.Version())
	}
	if !reflect.DeepEqual(operations, []string{"repository", "publisher"}) {
		t.Fatalf("operations = %v, want repository then publisher", operations)
	}
	wantEvent := event.CustomerRegisteredEvent{
		Metadata: event.CustomerRegisteredMetadata{
			EventID: "c4b8e21a-9f4a-4a8b-821b-6f8a3c202609", CorrelationID: input.CorrelationID,
			Timestamp: wantTime.UTC(), Version: event.CustomerRegisteredVersion, SourceService: event.DefaultEventSource,
		},
		Data: event.CustomerRegisteredData{
			CustomerID: want.CustomerID, FullName: want.FullName, PhoneNumber: want.PhoneNumber,
			NationalID: want.NationalID, DateOfBirth: want.DateOfBirth, MonthlyIncome: want.MonthlyIncome,
			Email: input.Email, CreatedAt: want.CreatedAt,
		},
	}
	if !reflect.DeepEqual(publisher.event, wantEvent) {
		t.Fatalf("published event = %#v, want %#v", publisher.event, wantEvent)
	}
	if publisher.event.Metadata.SourceService != "fincard.customer-credit" {
		t.Fatalf("published event source = %q, want the standardized domain value %q",
			publisher.event.Metadata.SourceService, "fincard.customer-credit")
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
			publisher := &stubCustomerEventPublisher{}
			service := NewService(repository, publisher)

			_, err := service.CreateProfile(context.Background(), validCreateProfileInput())
			if !errors.Is(err, test.err) {
				t.Fatalf("CreateProfile() error = %v, want %v", err, test.err)
			}
			if repository.calls != 1 {
				t.Fatalf("repository calls = %d, want 1", repository.calls)
			}
			if publisher.calls != 0 {
				t.Fatalf("publisher calls = %d, want 0", publisher.calls)
			}
		})
	}
}

func TestServiceCreateProfilePropagatesPublisherErrorAfterPersistence(t *testing.T) {
	publishErr := errors.New("eventbridge unavailable")
	repository := &stubProfileRepository{}
	publisher := &stubCustomerEventPublisher{err: publishErr}
	service := NewService(repository, publisher)

	profile, err := service.CreateProfile(context.Background(), validCreateProfileInput())
	if !errors.Is(err, publishErr) {
		t.Fatalf("CreateProfile() error = %v, want wrapped %v", err, publishErr)
	}
	if profile != (model.Profile{}) {
		t.Fatalf("CreateProfile() profile = %#v, want zero profile on publication failure", profile)
	}
	if repository.calls != 1 || publisher.calls != 1 {
		t.Fatalf("repository calls = %d, publisher calls = %d; want 1 each", repository.calls, publisher.calls)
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
			publisher := &stubCustomerEventPublisher{}
			service := NewService(repository, publisher)
			service.now = func() time.Time {
				return time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC)
			}
			input := validCreateProfileInput()
			input.DateOfBirth = test.dateOfBirth

			_, err := service.CreateProfile(context.Background(), input)
			var apiErr *apperrors.ErrorResponse
			if !errors.As(err, &apiErr) || apiErr.Code != string(apperrors.ErrValidation) {
				t.Fatalf("CreateProfile() error = %v, want validation error", err)
			}
			if repository.calls != 0 {
				t.Fatalf("repository calls = %d, want 0", repository.calls)
			}
			if publisher.calls != 0 {
				t.Fatalf("publisher calls = %d, want 0", publisher.calls)
			}
		})
	}
}

func TestServiceCreateProfileAcceptsEighteenthBirthday(t *testing.T) {
	repository := &stubProfileRepository{}
	publisher := &stubCustomerEventPublisher{}
	service := NewService(repository, publisher)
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
	if publisher.calls != 1 {
		t.Fatalf("publisher calls = %d, want 1", publisher.calls)
	}
}

func validCreateProfileInput() model.CreateProfileInput {
	return model.CreateProfileInput{
		CustomerID: "usr_abc123xyz", FullName: "Nguyen Van A", PhoneNumber: "+84901234567",
		NationalID: "012345678901", DateOfBirth: "1995-01-01", MonthlyIncome: 15000000,
		Email: "user@example.com", CorrelationID: "772d6ea8-9bf9-4e9c-afd8-0724414b530b",
	}
}
