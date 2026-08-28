package cardapplication

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ApplicationSubmitter submits card applications.
type Service interface {
	SubmitApplication(ctx context.Context, customerID string, request SubmitApplicationRequest) (CardApplication, error)
}

// Service implements card application use cases.
type service struct {
	repository Repository
	now        func() time.Time
}

// NewService creates a card application service.
func NewService(repository Repository) *service {
	return &service{
		repository: repository,
		now:        time.Now,
	}
}

// SubmitApplication runs auto-scoring and persists a new card application.
func (s *service) SubmitApplication(ctx context.Context, customerID string, request SubmitApplicationRequest) (CardApplication, error) {
	now := s.now().UTC()

	// TODO: Replace with real scoring service when available.
	mockScore := 750
	mockMonthlyIncome := int64(15_000_000)
	minScore := 600
	minIncome := int64(10_000_000)

	status := StatusRejected
	var approvedLimit int64
	decisionReason := "Automated rules failed (score or income insufficient)"

	if mockScore >= minScore && mockMonthlyIncome >= minIncome {
		status = StatusApproved
		approvedLimit = request.CreditLimitRequested
		decisionReason = "Automated rules passed"
	}

	application := CardApplication{
		ID:                   uuid.NewString(),
		CustomerID:           customerID,
		Status:               status,
		RequestedCreditLimit: request.CreditLimitRequested,
		MonthlyIncome:        mockMonthlyIncome,
		Score:                mockScore,
		ApprovedCreditLimit:  approvedLimit,
		DecisionType:         DecisionTypeAuto,
		DecisionBy:           "SYSTEM",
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
