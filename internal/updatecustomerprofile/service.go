// Package updatecustomerprofile implements reviewing and updating a customer's profile status.
package updatecustomerprofile

import (
	"context"
	"fmt"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/store"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/google/uuid"
)

// Service handles customer profile status review use cases.
type Service interface {
	UpdateProfileStatus(
		ctx context.Context, customerID string, status model.ProfileStatus, reviewedBy string,
	) (model.Profile, error)
}

type service struct {
	store          store.CustomerProfileStore
	now            func() time.Time
	newEventID     func() string
	newOutboxEvent func(source, detailType string, payload any) (event.OutboxEvent, error)
}

var _ Service = (*service)(nil)

// NewService creates a customer profile status update service.
//
//nolint:revive
func NewService(profileStore store.CustomerProfileStore) *service {
	return &service{
		store:          profileStore,
		now:            time.Now,
		newEventID:     uuid.NewString,
		newOutboxEvent: event.NewOutboxEvent,
	}
}

// UpdateProfileStatus reviews a pending customer profile.
func (s *service) UpdateProfileStatus(
	ctx context.Context, customerID string, status model.ProfileStatus, reviewedBy string,
) (model.Profile, error) {
	if !status.IsReviewDecision() {
		return model.Profile{}, apperrors.BadRequest("Status must be APPROVED or REJECTED")
	}

	profile, err := s.store.GetProfileByCustomerID(ctx, customerID)
	if err != nil {
		return model.Profile{}, err
	}
	if profile.Status != model.ProfileStatusPending {
		return model.Profile{}, apperrors.Conflict("Customer profile has already been reviewed")
	}

	reviewedAt := s.now().UTC()
	outboxEvent, err := s.newProfileReviewedOutboxEvent(
		ctx, customerID, status, reviewedBy, reviewedAt,
	)
	if err != nil {
		return model.Profile{}, err
	}

	if err := s.store.UpdateProfileStatus(ctx, customerID, status, reviewedAt, outboxEvent); err != nil {
		return model.Profile{}, err
	}

	profile.Status = status
	profile.UpdatedAt = reviewedAt
	return profile, nil
}

func (s *service) newProfileReviewedOutboxEvent(
	ctx context.Context,
	customerID string,
	status model.ProfileStatus,
	reviewedBy string,
	reviewedAt time.Time,
) (*event.OutboxEvent, error) {
	correlationID, ok := logger.CorrelationIDFromContext(ctx)
	if !ok || correlationID == "" {
		correlationID = s.newEventID()
	}

	reviewedEvent := event.CustomerProfileReviewedEvent{
		Metadata: event.CustomerProfileReviewedMetadata{
			EventID:       s.newEventID(),
			CorrelationID: correlationID,
			Timestamp:     reviewedAt,
			Version:       event.CustomerProfileReviewedVersion,
			SourceService: event.DefaultEventSource,
		},
		Data: event.CustomerProfileReviewedData{
			CustomerID: customerID,
			Status:     status,
			ReviewedBy: reviewedBy,
			ReviewedAt: reviewedAt,
		},
	}

	outboxEvent, err := s.newOutboxEvent(
		event.DefaultEventSource, event.CustomerProfileReviewedDetailType, reviewedEvent,
	)
	if err != nil {
		return nil, fmt.Errorf("create outbox event for customer profile reviewed: %w", err)
	}
	return &outboxEvent, nil
}
