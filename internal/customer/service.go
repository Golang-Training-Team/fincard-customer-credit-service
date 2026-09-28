package customer

import (
	"context"
	"fmt"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/outbox"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/google/uuid"
)

// CreateProfileInput contains validated values needed to create a customer profile.
type CreateProfileInput struct {
	CustomerID    string
	FullName      string
	PhoneNumber   string
	NationalID    string
	DateOfBirth   string
	MonthlyIncome int64
	Email         string
	CorrelationID string
}

// ProfileService contains the customer profile use cases required by the HTTP handler.
type ProfileService interface {
	CreateProfile(ctx context.Context, input CreateProfileInput) (Profile, error)
	GetProfile(ctx context.Context, customerID string) (Profile, error)
	UpdateProfileStatus(
		ctx context.Context, customerID string, status ProfileStatus, reviewedBy string,
	) (Profile, error)
}

// Service implements customer profile use cases.
type Service struct {
	repository     ProfileRepository
	publisher      EventPublisher
	now            func() time.Time
	newEventID     func() string
	newOutboxEvent func(source, detailType string, payload any) (outbox.Event, error)
}

var _ ProfileService = (*Service)(nil)

// NewService creates a customer profile service.
func NewService(repository ProfileRepository, publisher EventPublisher) *Service {
	return &Service{
		repository:     repository,
		publisher:      publisher,
		now:            time.Now,
		newEventID:     uuid.NewString,
		newOutboxEvent: outbox.NewEvent,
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
		Status:        ProfileStatusPending,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := service.repository.CreateCustomerProfile(ctx, profile); err != nil {
		return Profile{}, err
	}

	event := service.newRegisteredEvent(profile, input)
	if err := service.publisher.PublishCustomerRegistered(ctx, event); err != nil {
		return Profile{}, fmt.Errorf("publish customer registered event %q: %w", event.Metadata.EventID, err)
	}

	return profile, nil
}

func (service *Service) newRegisteredEvent(profile Profile, input CreateProfileInput) RegisteredEvent {
	return RegisteredEvent{
		Metadata: RegisteredMetadata{
			EventID:       service.newEventID(),
			CorrelationID: input.CorrelationID,
			Timestamp:     service.now().UTC(),
			Version:       customerRegisteredVersion,
			SourceService: customerEventSource,
		},
		Data: RegisteredData{
			CustomerID:    profile.CustomerID,
			FullName:      profile.FullName,
			PhoneNumber:   profile.PhoneNumber,
			NationalID:    profile.NationalID,
			DateOfBirth:   profile.DateOfBirth,
			MonthlyIncome: profile.MonthlyIncome,
			Email:         input.Email,
			CreatedAt:     profile.CreatedAt,
		},
	}
}

// GetProfile retrieves a customer profile by its authenticated customer ID.
func (service *Service) GetProfile(ctx context.Context, customerID string) (Profile, error) {
	return service.repository.GetProfileByCustomerID(ctx, customerID)
}

// UpdateProfileStatus reviews a pending customer profile.
func (service *Service) UpdateProfileStatus(
	ctx context.Context, customerID string, status ProfileStatus, reviewedBy string,
) (Profile, error) {
	if !status.isReviewDecision() {
		return Profile{}, apperrors.BadRequest("Status must be APPROVED or REJECTED")
	}

	profile, err := service.repository.GetProfileByCustomerID(ctx, customerID)
	if err != nil {
		return Profile{}, err
	}
	if profile.Status != ProfileStatusPending {
		return Profile{}, apperrors.Conflict("Customer profile has already been reviewed")
	}

	reviewedAt := service.now().UTC()
	outboxEvent, err := service.newProfileReviewedOutboxEvent(
		ctx, customerID, status, reviewedBy, reviewedAt,
	)
	if err != nil {
		return Profile{}, err
	}

	if err := service.repository.UpdateProfileStatus(ctx, customerID, status, reviewedAt, outboxEvent); err != nil {
		return Profile{}, err
	}

	profile.Status = status
	profile.UpdatedAt = reviewedAt
	return profile, nil
}

func (service *Service) newProfileReviewedOutboxEvent(
	ctx context.Context,
	customerID string,
	status ProfileStatus,
	reviewedBy string,
	reviewedAt time.Time,
) (*outbox.Event, error) {
	correlationID, ok := logger.CorrelationIDFromContext(ctx)
	if !ok || correlationID == "" {
		correlationID = service.newEventID()
	}

	event := profileReviewedEvent{
		Metadata: profileReviewedMetadata{
			EventID:       service.newEventID(),
			CorrelationID: correlationID,
			Timestamp:     reviewedAt,
			Version:       customerProfileReviewedVersion,
			SourceService: customerEventSource,
		},
		Data: profileReviewedData{
			CustomerID: customerID,
			Status:     status,
			ReviewedBy: reviewedBy,
			ReviewedAt: reviewedAt,
		},
	}

	outboxEvent, err := service.newOutboxEvent(
		customerEventSource, customerProfileReviewedDetailType, event,
	)
	if err != nil {
		return nil, fmt.Errorf("create outbox event for customer profile reviewed: %w", err)
	}
	return &outboxEvent, nil
}
