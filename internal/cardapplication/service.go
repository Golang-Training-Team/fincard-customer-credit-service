package cardapplication

import (
	"context"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardrule"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/customer"
	"github.com/google/uuid"
)

// Service submits card applications.
type Service interface {
	SubmitApplication(ctx context.Context, customerID string, request SubmitApplicationRequest) (CardApplication, error)
}

// Service implements card application use cases.
type service struct {
	repository      Repository
	ruleService     cardrule.Service
	customerService customer.ProfileService
	now             func() time.Time
}

// NewService creates a card application service.
//
//nolint:revive
func NewService(repository Repository, ruleService cardrule.Service, customerService customer.ProfileService) *service {
	return &service{
		repository:      repository,
		ruleService:     ruleService,
		customerService: customerService,
		now:             time.Now,
	}
}

// SubmitApplication runs auto-scoring and persists a new card application.
//
//nolint:funlen
func (s *service) SubmitApplication(
	ctx context.Context, customerID string, request SubmitApplicationRequest,
) (CardApplication, error) {
	now := s.now().UTC()

	rule, err := s.ruleService.GetCardRule(ctx)
	if err != nil {
		return CardApplication{}, err
	}

	profile, err := s.customerService.GetProfile(ctx, customerID)
	if err != nil {
		return CardApplication{}, err
	}

	dateOfBirth, err := time.Parse(time.DateOnly, profile.DateOfBirth)
	if err != nil {
		return CardApplication{}, err
	}

	age := now.Year() - dateOfBirth.Year()

	isMonthBeforeBirthday := now.Month() < dateOfBirth.Month()
	isSameMonthBeforeDay := now.Month() == dateOfBirth.Month() && now.Day() < dateOfBirth.Day()

	if isMonthBeforeBirthday || isSameMonthBeforeDay {
		age--
	}

	// TODO: Replace when score available
	mockScore := request.MockScore
	if mockScore == 0 {
		mockScore = 650
	}

	var status Status
	var approvedLimit int64
	var decisionReason string
	var decisionBy string
	var decisionType DecisionType

	system := "SYSTEM"

	switch {
	case age < rule.MinAge || profile.MonthlyIncome < rule.MinIncome:
		status = StatusRejected
		decisionReason = "Age or income below minimum requirements"
		decisionBy = system
		decisionType = DecisionTypeAuto

	case mockScore >= rule.AutoApproveScore:
		status = StatusApproved
		approvedLimit = min(3*profile.MonthlyIncome, request.CreditLimitRequested)
		decisionReason = "Automated rules passed"
		decisionBy = system
		decisionType = DecisionTypeAuto

	case mockScore >= rule.ManualReviewScore:
		status = StatusUnderReview

	default:
		status = StatusRejected
		decisionReason = "Automated rules failed"
		decisionBy = system
		decisionType = DecisionTypeAuto
	}

	var decisionAt *time.Time
	if status != StatusUnderReview {
		decisionAt = &now
	}

	application := CardApplication{
		ID:                   uuid.NewString(),
		CustomerID:           customerID,
		Status:               status,
		RequestedCreditLimit: request.CreditLimitRequested,
		MonthlyIncome:        profile.MonthlyIncome,
		Score:                mockScore,
		ApprovedCreditLimit:  approvedLimit,
		DecisionType:         decisionType,
		DecisionBy:           decisionBy,
		DecisionReason:       decisionReason,
		DecisionAt:           decisionAt,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	if err := s.repository.CreateCardApplication(ctx, &application); err != nil {
		return CardApplication{}, err
	}

	return application, nil
}
