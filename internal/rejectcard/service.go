package rejectcard

import (
	"context"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/store"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
)

// Service rejects card applications after manual review.
type Service interface {
	RejectApplication(
		ctx context.Context,
		id string,
		req model.RejectApplicationRequest,
		decisionBy string,
	) (model.CardApplication, error)
}

type service struct {
	store store.CardApplicationStore
	now   func() time.Time
}

// NewService creates a reject card application service.
//
//nolint:revive
func NewService(appStore store.CardApplicationStore) *service {
	return &service{
		store: appStore,
		now:   time.Now,
	}
}

// RejectApplication rejects a card application after manual review.
func (s *service) RejectApplication(
	ctx context.Context,
	id string,
	req model.RejectApplicationRequest,
	decisionBy string,
) (model.CardApplication, error) {
	app, err := s.store.GetCardApplicationByID(ctx, id, req.CustomerID)
	if err != nil {
		return model.CardApplication{}, err
	}

	if app.Status != model.CardApplicationStatusUnderReview {
		return model.CardApplication{}, apperrors.Conflict("Card application is not in UNDER REVIEW status")
	}

	now := s.now().UTC()
	if err := s.store.RejectCardApplication(
		ctx,
		req.CustomerID,
		id,
		decisionBy,
		req.Reason,
		now,
	); err != nil {
		return model.CardApplication{}, err
	}

	app.Status = model.CardApplicationStatusRejected
	app.DecisionType = model.DecisionTypeManual
	app.DecisionBy = decisionBy
	app.DecisionReason = req.Reason
	app.DecisionAt = &now
	app.UpdatedAt = now

	return *app, nil
}
