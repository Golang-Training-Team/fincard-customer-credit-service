package updatecustomerprofile

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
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


func TestServiceUpdateProfileStatus(t *testing.T) {
	now := time.Date(2026, time.September, 23, 10, 0, 0, 0, time.UTC)
	for _, status := range []model.ProfileStatus{model.ProfileStatusApproved, model.ProfileStatusRejected} {
		t.Run(string(status), func(t *testing.T) {
			profile := serviceTestProfile("customer-1")
			repository := &stubProfileRepository{profile: profile}
			service := NewService(repository)
			service.now = func() time.Time { return now }
			service.newEventID = func() string { return "review-event-id" }
			ctx := logger.WithCorrelationID(context.Background(), "correlation-1")

			got, err := service.UpdateProfileStatus(ctx, profile.CustomerID, status, "officer-1")
			if err != nil {
				t.Fatalf("UpdateProfileStatus() error = %v", err)
			}
			if got.Status != status || got.UpdatedAt != now {
				t.Fatalf("UpdateProfileStatus() = %#v", got)
			}
			if repository.getCalls != 1 || repository.updateCalls != 1 || repository.updatedStatus != status {
				t.Fatalf("repository calls: get=%d update=%d status=%q", repository.getCalls, repository.updateCalls, repository.updatedStatus)
			}
			if repository.outboxEvent == nil || repository.outboxEvent.Source != event.DefaultEventSource ||
				repository.outboxEvent.DetailType != event.CustomerProfileReviewedDetailType {
				t.Fatalf("outbox event = %#v", repository.outboxEvent)
			}

			var reviewedEvt event.CustomerProfileReviewedEvent
			if err := json.Unmarshal([]byte(repository.outboxEvent.Payload), &reviewedEvt); err != nil {
				t.Fatalf("unmarshal outbox payload: %v", err)
			}
			wantEvent := event.CustomerProfileReviewedEvent{
				Metadata: event.CustomerProfileReviewedMetadata{
					EventID: "review-event-id", CorrelationID: "correlation-1", Timestamp: now,
					Version: event.CustomerProfileReviewedVersion, SourceService: event.DefaultEventSource,
				},
				Data: event.CustomerProfileReviewedData{
					CustomerID: profile.CustomerID, Status: status, ReviewedBy: "officer-1", ReviewedAt: now,
				},
			}
			if !reflect.DeepEqual(reviewedEvt, wantEvent) {
				t.Fatalf("review event = %#v, want %#v", reviewedEvt, wantEvent)
			}
			for _, sensitive := range []string{profile.FullName, profile.NationalID, profile.PhoneNumber} {
				if strings.Contains(repository.outboxEvent.Payload, sensitive) {
					t.Fatalf("outbox payload contains sensitive profile value %q", sensitive)
				}
			}
			for _, key := range []string{
				`"metadata"`, `"event_id"`, `"correlation_id"`, `"timestamp"`, `"version"`,
				`"source_service"`, `"data"`, `"customer_id"`, `"status"`, `"reviewed_by"`, `"reviewed_at"`,
			} {
				if !strings.Contains(repository.outboxEvent.Payload, key) {
					t.Fatalf("outbox payload %s does not contain contract key %s", repository.outboxEvent.Payload, key)
				}
			}
			for _, key := range []string{
				`"full_name"`, `"phone_number"`, `"national_id"`, `"date_of_birth"`, `"monthly_income"`, `"email"`,
			} {
				if strings.Contains(repository.outboxEvent.Payload, key) {
					t.Fatalf("outbox payload contains sensitive field %s", key)
				}
			}
		})
	}
}

func TestServiceUpdateProfileStatusGeneratesMissingCorrelationID(t *testing.T) {
	repository := &stubProfileRepository{profile: serviceTestProfile("customer-1")}
	service := NewService(repository)

	_, err := service.UpdateProfileStatus(
		context.Background(), "customer-1", model.ProfileStatusApproved, "officer-1",
	)
	if err != nil {
		t.Fatalf("UpdateProfileStatus() error = %v", err)
	}

	var reviewedEvt event.CustomerProfileReviewedEvent
	if err := json.Unmarshal([]byte(repository.outboxEvent.Payload), &reviewedEvt); err != nil {
		t.Fatalf("unmarshal outbox payload: %v", err)
	}
	for name, id := range map[string]string{
		"correlation ID": reviewedEvt.Metadata.CorrelationID,
		"event ID":       reviewedEvt.Metadata.EventID,
	} {
		if _, err := uuid.Parse(id); err != nil {
			t.Fatalf("%s %q is not a UUID: %v", name, id, err)
		}
	}
	if reviewedEvt.Metadata.CorrelationID == reviewedEvt.Metadata.EventID {
		t.Fatal("generated correlation ID and event ID must be distinct")
	}
}

func TestServiceUpdateProfileStatusFailures(t *testing.T) {
	t.Run("invalid status", func(t *testing.T) {
		repository := &stubProfileRepository{}
		_, err := NewService(repository).UpdateProfileStatus(
			context.Background(), "customer-1", model.ProfileStatusPending, "officer-1",
		)
		var apiErr *apperrors.ErrorResponse
		if !errors.As(err, &apiErr) || apiErr.StatusCode() != 400 || repository.getCalls != 0 {
			t.Fatalf("error = %v, get calls = %d", err, repository.getCalls)
		}
	})

	t.Run("unknown customer", func(t *testing.T) {
		notFound := apperrors.NotFound("Customer profile not found")
		repository := &stubProfileRepository{getErr: notFound}
		_, err := NewService(repository).UpdateProfileStatus(
			context.Background(), "missing", model.ProfileStatusApproved, "officer-1",
		)
		if !errors.Is(err, notFound) || repository.updateCalls != 0 {
			t.Fatalf("error = %v, update calls = %d", err, repository.updateCalls)
		}
	})

	for _, status := range []model.ProfileStatus{model.ProfileStatusApproved, model.ProfileStatusRejected} {
		t.Run("already "+string(status), func(t *testing.T) {
			profile := serviceTestProfile("customer-1")
			profile.Status = status
			repository := &stubProfileRepository{profile: profile}
			_, err := NewService(repository).UpdateProfileStatus(
				context.Background(), profile.CustomerID, model.ProfileStatusApproved, "officer-1",
			)
			assertAPIError(t, err, apperrors.Conflict("Customer profile has already been reviewed"))
			if repository.updateCalls != 0 {
				t.Fatalf("update calls = %d, want 0", repository.updateCalls)
			}
		})
	}

	t.Run("concurrent review", func(t *testing.T) {
		conflict := apperrors.Conflict("Customer profile has already been reviewed")
		repository := &stubProfileRepository{profile: serviceTestProfile("customer-1"), updateErr: conflict}
		_, err := NewService(repository).UpdateProfileStatus(
			context.Background(), "customer-1", model.ProfileStatusRejected, "officer-1",
		)
		if !errors.Is(err, conflict) {
			t.Fatalf("error = %v, want %v", err, conflict)
		}
	})

	t.Run("event construction", func(t *testing.T) {
		repository := &stubProfileRepository{profile: serviceTestProfile("customer-1")}
		service := NewService(repository)
		buildErr := errors.New("cannot serialize event")
		service.newOutboxEvent = func(string, string, any) (event.OutboxEvent, error) {
			return event.OutboxEvent{}, buildErr
		}

		profile, err := service.UpdateProfileStatus(
			context.Background(), "customer-1", model.ProfileStatusApproved, "officer-1",
		)
		if !errors.Is(err, buildErr) || profile != (model.Profile{}) || repository.updateCalls != 0 {
			t.Fatalf("profile=%#v error=%v update calls=%d", profile, err, repository.updateCalls)
		}
	})
}

func serviceTestProfile(customerID string) model.Profile {
	return model.Profile{
		CustomerID:    customerID,
		FullName:      "Nguyễn Văn An",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		Status:        model.ProfileStatusPending,
		CreatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC),
	}
}

func assertAPIError(t *testing.T, err error, want *apperrors.ErrorResponse) {
	t.Helper()

	got, ok := err.(*apperrors.ErrorResponse)
	if !ok {
		t.Fatalf("error = %v, want *errors.ErrorResponse", err)
	}
	if got.HTTPStatus != want.HTTPStatus || got.Code != want.Code || got.Message != want.Message {
		t.Fatalf("API error = %#v, want %#v", got, want)
	}
}
