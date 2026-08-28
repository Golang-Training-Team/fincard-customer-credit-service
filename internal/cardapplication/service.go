package cardapplication

import (
	"context"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardrule"
	"github.com/google/uuid"
)

// ApplicationSubmitter submits card applications.
type Service interface {
	SubmitApplication(ctx context.Context, customerID string, request SubmitApplicationRequest) (CardApplication, error)
}

// Service implements card application use cases.
type service struct {
	repository  Repository
	ruleService cardrule.Service
	now         func() time.Time
}

// NewService creates a card application service.
func NewService(repository Repository, ruleService cardrule.Service) *service {
	return &service{
		repository:  repository,
		ruleService: ruleService,
		now:         time.Now,
	}
}

// SubmitApplication runs auto-scoring and persists a new card application.
func (s *service) SubmitApplication(ctx context.Context, customerID string, request SubmitApplicationRequest) (CardApplication, error) {
	now := s.now().UTC()

	rule, err := s.ruleService.GetCardRule(ctx)
	if err != nil {
		return CardApplication{}, err
	}

	// TODO: Replace with customer service to load profile when available.
	mockScore := 660
	mockAge := 21
	mockMonthlyIncome := int64(4_000_000)

	var status Status
	var approvedLimit int64
	var decisionReason string
	var decisionBy string
	var decisionType DecisionType

	switch {
	case mockAge < rule.MinAge || mockMonthlyIncome < rule.MinIncome:
		status = StatusRejected
		decisionReason = "Age or income below minimum requirements"
		decisionBy = "SYSTEM"
		decisionType = DecisionTypeAuto

	case mockScore >= rule.AutoApproveScore:
		status = StatusApproved
		approvedLimit = min(3*mockMonthlyIncome, request.CreditLimitRequested)
		decisionReason = "Automated rules passed"
		decisionBy = "SYSTEM"
		decisionType = DecisionTypeAuto

	case mockScore >= rule.ManualReviewScore:
		status = StatusUnderReview

	default:
		status = StatusRejected
		decisionReason = "Automated rules failed"
		decisionBy = "SYSTEM"
		decisionType = DecisionTypeAuto
	}

	application := CardApplication{
		ID:                   uuid.NewString(),
		CustomerID:           customerID,
		Status:               status,
		RequestedCreditLimit: request.CreditLimitRequested,
		MonthlyIncome:        mockMonthlyIncome,
		Score:                mockScore,
		ApprovedCreditLimit:  approvedLimit,
		DecisionType:         decisionType,
		DecisionBy:           decisionBy,
		DecisionReason:       decisionReason,
		DecisionAt:           &now,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	if err := s.repository.CreateCardApplication(ctx, &application); err != nil {
		return CardApplication{}, err
	}

	return application, nil
}
