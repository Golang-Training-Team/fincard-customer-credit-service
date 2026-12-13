package createcard

import (
	"context"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/event"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/getcardrule"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/getcustomerprofile"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/store"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/google/uuid"
)

// Service submits and auto-scores card applications.
type Service interface {
	CreateCardApplication(
		ctx context.Context, customerID string, request model.CardApplicationRequest,
	) (model.CardApplication, error)
}

type service struct {
	store           store.CardApplicationStore
	ruleService     getcardrule.Service
	customerService getcustomerprofile.Service
	now             func() time.Time
}

// NewService creates a create card application service.
//
//nolint:revive
func NewService(
	appStore store.CardApplicationStore,
	ruleService getcardrule.Service,
	customerService getcustomerprofile.Service,
) *service {
	return &service{
		store:           appStore,
		ruleService:     ruleService,
		customerService: customerService,
		now:             time.Now,
	}
}

// CreateCardApplication runs auto-scoring and persists a new card application.
//
//nolint:funlen
func (s *service) CreateCardApplication(
	ctx context.Context, customerID string, request model.CardApplicationRequest,
) (model.CardApplication, error) {
	now := s.now().UTC()

	rule, err := s.ruleService.GetCardRule(ctx)
	if err != nil {
		return model.CardApplication{}, err
	}

	profile, err := s.customerService.GetProfile(ctx, customerID)
	if err != nil {
		return model.CardApplication{}, err
	}

	if profile.Status != model.ProfileStatusApproved {
		return model.CardApplication{}, apperrors.Conflict("Customer KYC verification is not approved")
	}

	dateOfBirth, err := time.Parse(time.DateOnly, profile.DateOfBirth)
	if err != nil {
		return model.CardApplication{}, err
	}

	age := now.Year() - dateOfBirth.Year()
	if now.Month() < dateOfBirth.Month() || (now.Month() == dateOfBirth.Month() && now.Day() < dateOfBirth.Day()) {
		age--
	}

	// NOTE: Mock score fallback and context override are temporary for testing rule scores
	// and will be removed once KYC verification and credit bureau scoring are implemented.
	const defaultScore = 650
	score := defaultScore
	if mockScore, ok := MockScoreFromContext(ctx); ok && mockScore > 0 {
		score = mockScore
	}

	var status model.CardApplicationStatus
	var approvedLimit int64
	var decisionReason string
	var decisionBy string
	var decisionType model.DecisionType

	const system = "SYSTEM"

	switch {
	case age < rule.MinAge || profile.MonthlyIncome < rule.MinIncome:
		status = model.CardApplicationStatusRejected
		decisionReason = "Age or income below minimum requirements"
		decisionBy = system
		decisionType = model.DecisionTypeAuto

	case score >= rule.AutoApproveScore:
		status = model.CardApplicationStatusApproved
		approvedLimit = min(3*profile.MonthlyIncome, request.CreditLimitRequested)
		decisionReason = "Automated rules passed"
		decisionBy = system
		decisionType = model.DecisionTypeAuto

	case score >= rule.ManualReviewScore:
		status = model.CardApplicationStatusUnderReview

	default:
		status = model.CardApplicationStatusRejected
		decisionReason = "Automated rules failed"
		decisionBy = system
		decisionType = model.DecisionTypeAuto
	}

	var decisionAt *time.Time
	if status != model.CardApplicationStatusUnderReview {
		decisionAt = &now
	}

	application := model.CardApplication{
		ID:                   uuid.NewString(),
		CustomerID:           customerID,
		Status:               status,
		RequestedCreditLimit: request.CreditLimitRequested,
		MonthlyIncome:        profile.MonthlyIncome,
		Score:                score,
		ApprovedCreditLimit:  approvedLimit,
		DecisionType:         decisionType,
		DecisionBy:           decisionBy,
		DecisionReason:       decisionReason,
		DecisionAt:           decisionAt,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	var outboxEvent *event.OutboxEvent
	if application.Status == model.CardApplicationStatusApproved && application.DecisionType == model.DecisionTypeAuto {
		outboxEvt, err := event.NewCardApplicationApprovedOutboxEvent(
			ctx,
			application.CustomerID,
			application.ID,
			application.ApprovedCreditLimit,
			application.MonthlyIncome,
			application.Score,
			*application.DecisionAt,
			now,
		)
		if err != nil {
			return model.CardApplication{}, err
		}
		outboxEvent = outboxEvt
	}

	if err := s.store.CreateCardApplication(ctx, &application, outboxEvent); err != nil {
		return model.CardApplication{}, err
	}

	return application, nil
}

type mockScoreContextKey struct{}

// WithMockScore returns a context carrying an override mock score for testing.
func WithMockScore(ctx context.Context, score int) context.Context {
	return context.WithValue(ctx, mockScoreContextKey{}, score)
}

// MockScoreFromContext retrieves an override mock score from the context if present.
func MockScoreFromContext(ctx context.Context) (int, bool) {
	if ctx == nil {
		return 0, false
	}
	score, ok := ctx.Value(mockScoreContextKey{}).(int)
	return score, ok
}
