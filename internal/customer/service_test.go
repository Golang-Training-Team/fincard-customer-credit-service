package customer

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/google/uuid"
)

type stubProfileRepository struct {
	created       Profile
	profile       Profile
	err           error
	getErr        error
	calls         int
	getCalls      int
	gotCustomerID string
	operations    *[]string
}

func (repository *stubProfileRepository) CreateCustomerProfile(_ context.Context, profile Profile) error {
	repository.calls++
	repository.created = profile
	if repository.operations != nil {
		*repository.operations = append(*repository.operations, "repository")
	}
	return repository.err
}

func (repository *stubProfileRepository) GetProfileByCustomerID(_ context.Context, customerID string) (Profile, error) {
	repository.getCalls++
	repository.gotCustomerID = customerID
	return repository.profile, repository.getErr
}

type stubCustomerEventPublisher struct {
	event      RegisteredEvent
	err        error
	calls      int
	operations *[]string
}

func (publisher *stubCustomerEventPublisher) PublishCustomerRegistered(
	_ context.Context, event RegisteredEvent,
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
	wantEvent := RegisteredEvent{
		Metadata: RegisteredMetadata{
			EventID: "c4b8e21a-9f4a-4a8b-821b-6f8a3c202609", CorrelationID: input.CorrelationID,
			Timestamp: wantTime.UTC(), Version: customerRegisteredVersion, SourceService: customerEventSource,
		},
		Data: RegisteredData{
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
	if profile != (Profile{}) {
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

	got, err := NewService(repository, &stubCustomerEventPublisher{}).GetProfile(context.Background(), want.CustomerID)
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

			got, err := NewService(repository, &stubCustomerEventPublisher{}).GetProfile(context.Background(), "usr_abc123xyz")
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
		Email: "user@example.com", CorrelationID: "772d6ea8-9bf9-4e9c-afd8-0724414b530b",
	}
}
