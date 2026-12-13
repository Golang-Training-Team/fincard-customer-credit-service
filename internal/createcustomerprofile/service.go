// Package createcustomerprofile implements the customer KYC onboarding flow.
package createcustomerprofile

import (
	"context"
	"fmt"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/store"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/google/uuid"
)

// EventPublisher publishes customer onboarding domain events.
type EventPublisher interface {
	PublishCustomerRegistered(ctx context.Context, evt event.CustomerRegisteredEvent) error
}

// Service handles customer onboarding use cases.
type Service interface {
	CreateProfile(ctx context.Context, input model.CreateProfileInput) (model.Profile, error)
}

type service struct {
	store      store.CustomerProfileStore
	publisher  EventPublisher
	now        func() time.Time
	newEventID func() string
}

var _ Service = (*service)(nil)

// NewService creates a customer onboarding service.
//
//nolint:revive
func NewService(profileStore store.CustomerProfileStore, publisher EventPublisher) *service {
	return &service{
		store:      profileStore,
		publisher:  publisher,
		now:        time.Now,
		newEventID: uuid.NewString,
	}
}

// CreateProfile validates, persists, and publishes a new customer KYC profile.
func (s *service) CreateProfile(ctx context.Context, input model.CreateProfileInput) (model.Profile, error) {
	now := s.now().UTC()
	dateOfBirth, err := time.Parse(time.DateOnly, input.DateOfBirth)
	if err != nil {
		return model.Profile{}, apperrors.ValidationError(map[string]string{
			"date_of_birth": "date_of_birth must use YYYY-MM-DD format",
		})
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if dateOfBirth.After(today.AddDate(-18, 0, 0)) {
		return model.Profile{}, apperrors.ValidationError(map[string]string{
			"date_of_birth": "customer must be at least 18 years old",
		})
	}

	profile := model.Profile{
		CustomerID:    input.CustomerID,
		FullName:      input.FullName,
		PhoneNumber:   input.PhoneNumber,
		NationalID:    input.NationalID,
		DateOfBirth:   input.DateOfBirth,
		MonthlyIncome: input.MonthlyIncome,
		Status:        model.ProfileStatusPending,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := s.store.CreateCustomerProfile(ctx, profile); err != nil {
		return model.Profile{}, err
	}

	registeredEvent := s.newRegisteredEvent(profile, input)
	if err := s.publisher.PublishCustomerRegistered(ctx, registeredEvent); err != nil {
		return model.Profile{}, fmt.Errorf("publish customer registered event %q: %w", registeredEvent.Metadata.EventID, err)
	}

	return profile, nil
}

func (s *service) newRegisteredEvent(
	profile model.Profile, input model.CreateProfileInput,
) event.CustomerRegisteredEvent {
	return event.CustomerRegisteredEvent{
		Metadata: event.CustomerRegisteredMetadata{
			EventID:       s.newEventID(),
			CorrelationID: input.CorrelationID,
			Timestamp:     s.now().UTC(),
			Version:       event.CustomerRegisteredVersion,
			SourceService: event.DefaultEventSource,
		},
		Data: event.CustomerRegisteredData{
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
