package cardapplication

import (
	"context"
	"fmt"
	"time"

	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/google/uuid"
)

// CreateApplicationInput contains input parameters for creating a new card application.
type CreateApplicationInput struct {
	CustomerID           string
	RequestedCreditLimit int64
	MonthlyIncome        int64
	Score                int
}

// ApproveApplicationInput contains input parameters for approving a card application.
type ApproveApplicationInput struct {
	CustomerID          string
	ApplicationID       string
	ApprovedCreditLimit int64
	DecisionBy          string
	DecisionReason      string
}

// RejectApplicationInput contains input parameters for rejecting a card application.
type RejectApplicationInput struct {
	CustomerID     string
	ApplicationID  string
	DecisionBy     string
	DecisionReason string
}

// Service defines use cases for card applications.
type Service interface {
	CreateApplication(ctx context.Context, input CreateApplicationInput) (*CardApplication, error)
	GetApplicationByID(ctx context.Context, applicationID string, customerID string) (*CardApplication, error)
	ListApplicationsByCustomer(ctx context.Context, customerID string) ([]CardApplication, error)
	ListApplicationsByStatus(ctx context.Context, status Status) ([]CardApplication, error)
	ApproveApplication(ctx context.Context, input ApproveApplicationInput) error
	RejectApplication(ctx context.Context, input RejectApplicationInput) error
}

type service struct {
	repository Repository
	now        func() time.Time
	newID      func() string
}

var _ Service = (*service)(nil)

// NewService creates a new card application service.
func NewService(repository Repository) Service {
	return &service{
		repository: repository,
		now:        time.Now,
		newID:      uuid.NewString,
	}
}

// CreateApplication validates input, generates application ID and timestamps, and persists a new card application.
func (s *service) CreateApplication(ctx context.Context, input CreateApplicationInput) (*CardApplication, error) {
	fieldErrors := make(map[string]string)
	if input.CustomerID == "" {
		fieldErrors["customer_id"] = "customer_id is required"
	}
	if input.RequestedCreditLimit <= 0 {
		fieldErrors["requested_credit_limit"] = "requested_credit_limit must be greater than 0"
	}
	if input.MonthlyIncome <= 0 {
		fieldErrors["monthly_income"] = "monthly_income must be greater than 0"
	}
	if len(fieldErrors) > 0 {
		return nil, apperrors.ValidationError(fieldErrors)
	}

	now := s.now().UTC()
	app := &CardApplication{
		ID:                   s.newID(),
		CustomerID:           input.CustomerID,
		Status:               StatusUnderReview,
		RequestedCreditLimit: input.RequestedCreditLimit,
		MonthlyIncome:        input.MonthlyIncome,
		Score:                input.Score,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	if err := s.repository.CreateCardApplication(ctx, app); err != nil {
		return nil, err
	}

	return app, nil
}

// GetApplicationByID validates query parameters and retrieves a card application by ID and customer ID.
func (s *service) GetApplicationByID(
	ctx context.Context,
	applicationID string,
	customerID string,
) (*CardApplication, error) {
	fieldErrors := make(map[string]string)
	if applicationID == "" {
		fieldErrors["application_id"] = "application_id is required"
	}
	if customerID == "" {
		fieldErrors["customer_id"] = "customer_id is required"
	}
	if len(fieldErrors) > 0 {
		return nil, apperrors.ValidationError(fieldErrors)
	}

	return s.repository.GetCardApplicationByID(ctx, applicationID, customerID)
}

// ListApplicationsByCustomer validates customer ID and retrieves all card applications for that customer.
func (s *service) ListApplicationsByCustomer(ctx context.Context, customerID string) ([]CardApplication, error) {
	if customerID == "" {
		return nil, apperrors.ValidationError(map[string]string{
			"customer_id": "customer_id is required",
		})
	}

	return s.repository.ListCardApplicationsByCustomer(ctx, customerID)
}

// ListApplicationsByStatus validates status and retrieves all card applications with that status.
func (s *service) ListApplicationsByStatus(ctx context.Context, status Status) ([]CardApplication, error) {
	switch status {
	case StatusUnderReview, StatusApproved, StatusRejected:
	default:
		return nil, apperrors.ValidationError(map[string]string{
			"status": fmt.Sprintf("invalid status %q", status),
		})
	}

	return s.repository.ListCardApplicationsByStatus(ctx, status)
}

// ApproveApplication validates approval inputs and marks the card application as APPROVED.
func (s *service) ApproveApplication(ctx context.Context, input ApproveApplicationInput) error {
	fieldErrors := make(map[string]string)
	if input.CustomerID == "" {
		fieldErrors["customer_id"] = "customer_id is required"
	}
	if input.ApplicationID == "" {
		fieldErrors["application_id"] = "application_id is required"
	}
	if input.ApprovedCreditLimit <= 0 {
		fieldErrors["approved_credit_limit"] = "approved_credit_limit must be greater than 0"
	}
	if input.DecisionBy == "" {
		fieldErrors["decision_by"] = "decision_by is required"
	}
	if len(fieldErrors) > 0 {
		return apperrors.ValidationError(fieldErrors)
	}

	return s.repository.ApproveCardApplication(
		ctx,
		input.CustomerID,
		input.ApplicationID,
		input.ApprovedCreditLimit,
		input.DecisionBy,
		input.DecisionReason,
	)
}

// RejectApplication validates rejection inputs and marks the card application as REJECTED.
func (s *service) RejectApplication(ctx context.Context, input RejectApplicationInput) error {
	fieldErrors := make(map[string]string)
	if input.CustomerID == "" {
		fieldErrors["customer_id"] = "customer_id is required"
	}
	if input.ApplicationID == "" {
		fieldErrors["application_id"] = "application_id is required"
	}
	if input.DecisionBy == "" {
		fieldErrors["decision_by"] = "decision_by is required"
	}
	if len(fieldErrors) > 0 {
		return apperrors.ValidationError(fieldErrors)
	}

	return s.repository.RejectCardApplication(
		ctx,
		input.CustomerID,
		input.ApplicationID,
		input.DecisionBy,
		input.DecisionReason,
	)
}
