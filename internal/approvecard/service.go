package approvecard

import (
	"context"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/getcustomerprofile"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/store"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
)

// Service approves card applications after manual review.
type Service interface {
	ApproveApplication(
		ctx context.Context,
		id string,
		req model.ApproveApplicationRequest,
		decisionBy string,
	) (model.CardApplication, error)
}

type service struct {
	store           store.CardApplicationStore
	customerService getcustomerprofile.Service
	now             func() time.Time
}

// NewService creates an approve card application service.
//
//nolint:revive
func NewService(
	appStore store.CardApplicationStore,
	customerService getcustomerprofile.Service,
) *service {
	return &service{
		store:           appStore,
		customerService: customerService,
		now:             time.Now,
	}
}

// ApproveApplication approves a card application after manual review.
//
//nolint:funlen
func (s *service) ApproveApplication(
	ctx context.Context,
	id string,
	req model.ApproveApplicationRequest,
	decisionBy string,
) (model.CardApplication, error) {
	app, err := s.store.GetCardApplicationByID(ctx, id, req.CustomerID)
	if err != nil {
		return model.CardApplication{}, err
	}

	if app.Status != model.CardApplicationStatusUnderReview {
		return model.CardApplication{}, apperrors.Conflict("Card application is not in UNDER REVIEW status")
	}

	if req.CreditLimitApproved > app.RequestedCreditLimit {
		return model.CardApplication{}, apperrors.BadRequest("Approved credit limit cannot exceed requested credit limit")
	}

	profile, err := s.customerService.GetProfile(ctx, req.CustomerID)
	if err != nil {
		return model.CardApplication{}, err
	}

	maxAllowed := 3 * profile.MonthlyIncome
	if req.CreditLimitApproved > maxAllowed {
		return model.CardApplication{}, apperrors.BadRequest("Approved credit limit cannot exceed maximum allowed")
	}

	now := s.now().UTC()
	outboxEvt, err := event.NewCardApplicationApprovedOutboxEvent(
		ctx,
		req.CustomerID,
		id,
		req.CreditLimitApproved,
		app.MonthlyIncome,
		app.Score,
		now,
		now,
	)
	if err != nil {
		return model.CardApplication{}, err
	}

	if err := s.store.ApproveCardApplication(
		ctx,
		req.CustomerID,
		id,
		req.CreditLimitApproved,
		decisionBy,
		req.Reason,
		now,
		outboxEvt,
	); err != nil {
		return model.CardApplication{}, err
	}

	app.Status = model.CardApplicationStatusApproved
	app.ApprovedCreditLimit = req.CreditLimitApproved
	app.DecisionType = model.DecisionTypeManual
	app.DecisionBy = decisionBy
	app.DecisionReason = req.Reason
	app.DecisionAt = &now
	app.UpdatedAt = now

	return *app, nil
}
