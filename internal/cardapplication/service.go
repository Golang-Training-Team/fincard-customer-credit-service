package cardapplication

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/cardrule"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/customer"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/outbox"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/Golang-Training-Team/pkg/common/logger"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/google/uuid"
)

// Service submits and manages card applications.
type Service interface {
	CreateCardApplication(ctx context.Context, customerID string, request CardApplicationRequest) (CardApplication, error)
	ListApplicationsByCustomer(
		ctx context.Context,
		customerID string,
		limit int32,
		cursor string,
	) ([]CardApplication, string, error)
	ApproveApplication(
		ctx context.Context,
		id string,
		req ApproveApplicationRequest,
		decisionBy string,
	) (CardApplication, error)
	RejectApplication(
		ctx context.Context,
		id string,
		req RejectApplicationRequest,
		decisionBy string,
	) (CardApplication, error)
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
func NewService(
	repository Repository,
	ruleService cardrule.Service,
	customerService customer.ProfileService,
) *service {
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
func (s *service) CreateCardApplication(
	ctx context.Context, customerID string, request CardApplicationRequest,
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

	if profile.Status != customer.ProfileStatusApproved {
		return CardApplication{}, apperrors.Conflict("Customer KYC verification is not approved")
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

	// NOTE: Mock score fallback and context override are temporary for testing rule scores
	// and will be removed once KYC verification and credit bureau scoring are implemented.
	const defaultScore = 650
	score := defaultScore
	if mockScore, ok := MockScoreFromContext(ctx); ok && mockScore > 0 {
		score = mockScore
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

	case score >= rule.AutoApproveScore:
		status = StatusApproved
		approvedLimit = min(3*profile.MonthlyIncome, request.CreditLimitRequested)
		decisionReason = "Automated rules passed"
		decisionBy = system
		decisionType = DecisionTypeAuto

	case score >= rule.ManualReviewScore:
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
		Score:                score,
		ApprovedCreditLimit:  approvedLimit,
		DecisionType:         decisionType,
		DecisionBy:           decisionBy,
		DecisionReason:       decisionReason,
		DecisionAt:           decisionAt,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	var outboxEvent *outbox.Event
	if application.Status == StatusApproved && application.DecisionType == DecisionTypeAuto {
		event, err := s.buildApprovedOutboxEvent(
			ctx,
			application.CustomerID,
			application.ID,
			application.ApprovedCreditLimit,
			application.MonthlyIncome,
			application.Score,
			*application.DecisionAt,
		)
		if err != nil {
			return CardApplication{}, err
		}
		outboxEvent = event
	}

	if err := s.repository.CreateCardApplication(ctx, &application, outboxEvent); err != nil {
		return CardApplication{}, err
	}

	return application, nil
}

// ListApplicationsByCustomer retrieves a page of card applications submitted by a customer.
func (s *service) ListApplicationsByCustomer(
	ctx context.Context,
	customerID string,
	limit int32,
	cursor string,
) ([]CardApplication, string, error) {
	dbCursor, err := DecodeCursor(cursor)
	if err != nil {
		return nil, "", apperrors.BadRequest("Invalid pagination cursor")
	}

	apps, nextKey, err := s.repository.ListCardApplicationsByCustomer(ctx, customerID, limit, dbCursor)
	if err != nil {
		return nil, "", err
	}

	nextCursor, err := EncodeCursor(nextKey)
	if err != nil {
		return nil, "", fmt.Errorf("encode next cursor: %w", err)
	}

	return apps, nextCursor, nil
}

// ApproveApplication approves a card application after manual review.
//
//nolint:funlen
func (s *service) ApproveApplication(
	ctx context.Context,
	id string,
	req ApproveApplicationRequest,
	decisionBy string,
) (CardApplication, error) {
	app, err := s.repository.GetCardApplicationByID(ctx, id, req.CustomerID)
	if err != nil {
		return CardApplication{}, err
	}

	if app.Status != StatusUnderReview {
		return CardApplication{}, apperrors.Conflict("Card application is not in UNDER REVIEW status")
	}

	if req.CreditLimitApproved > app.RequestedCreditLimit {
		return CardApplication{}, apperrors.BadRequest("Approved credit limit cannot exceed requested credit limit")
	}

	profile, err := s.customerService.GetProfile(ctx, req.CustomerID)
	if err != nil {
		return CardApplication{}, err
	}

	maxAllowed := 3 * profile.MonthlyIncome
	if req.CreditLimitApproved > maxAllowed {
		return CardApplication{}, apperrors.BadRequest("Approved credit limit cannot exceed maximum allowed")
	}

	now := s.now().UTC()
	event, err := s.buildApprovedOutboxEvent(
		ctx,
		req.CustomerID,
		id,
		req.CreditLimitApproved,
		app.MonthlyIncome,
		app.Score,
		now,
	)
	if err != nil {
		return CardApplication{}, err
	}

	if err := s.repository.ApproveCardApplication(
		ctx,
		req.CustomerID,
		id,
		req.CreditLimitApproved,
		decisionBy,
		req.Reason,
		now,
		event,
	); err != nil {
		return CardApplication{}, err
	}

	app.Status = StatusApproved
	app.ApprovedCreditLimit = req.CreditLimitApproved
	app.DecisionType = DecisionTypeManual
	app.DecisionBy = decisionBy
	app.DecisionReason = req.Reason
	app.DecisionAt = &now
	app.UpdatedAt = now

	return *app, nil
}

// RejectApplication rejects a card application after manual review.
func (s *service) RejectApplication(
	ctx context.Context,
	id string,
	req RejectApplicationRequest,
	decisionBy string,
) (CardApplication, error) {
	app, err := s.repository.GetCardApplicationByID(ctx, id, req.CustomerID)
	if err != nil {
		return CardApplication{}, err
	}

	if app.Status != StatusUnderReview {
		return CardApplication{}, apperrors.Conflict("Card application is not in UNDER REVIEW status")
	}

	now := s.now().UTC()
	if err := s.repository.RejectCardApplication(
		ctx,
		req.CustomerID,
		id,
		decisionBy,
		req.Reason,
		now,
	); err != nil {
		return CardApplication{}, err
	}

	app.Status = StatusRejected
	app.DecisionType = DecisionTypeManual
	app.DecisionBy = decisionBy
	app.DecisionReason = req.Reason
	app.DecisionAt = &now
	app.UpdatedAt = now

	return *app, nil
}

// EncodeCursor serializes a DynamoDB LastEvaluatedKey map into a URL-safe base64 string.
// Returns an empty string if the cursor map is empty.
func EncodeCursor(cursor map[string]dynamodbtypes.AttributeValue) (string, error) {
	if len(cursor) == 0 {
		return "", nil
	}

	var raw map[string]any
	if err := attributevalue.UnmarshalMap(cursor, &raw); err != nil {
		return "", fmt.Errorf("unmarshal cursor: %w", err)
	}

	bytes, err := json.Marshal(raw)
	if err != nil {
		return "", fmt.Errorf("marshal cursor json: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

// DecodeCursor deserializes a URL-safe base64 string back into a DynamoDB AttributeValue map.
// Returns nil if the cursor string is empty.
func DecodeCursor(cursorStr string) (map[string]dynamodbtypes.AttributeValue, error) {
	if cursorStr == "" {
		return nil, nil
	}

	bytes, err := base64.RawURLEncoding.DecodeString(cursorStr)
	if err != nil {
		return nil, fmt.Errorf("decode base64 cursor: %w", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(bytes, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal cursor json: %w", err)
	}

	cursor, err := attributevalue.MarshalMap(raw)
	if err != nil {
		return nil, fmt.Errorf("marshal cursor attribute values: %w", err)
	}

	return cursor, nil
}

func (s *service) buildApprovedOutboxEvent(
	ctx context.Context,
	customerID, applicationID string,
	approvedCreditLimit, monthlyIncome int64,
	score int,
	decisionAt time.Time,
) (*outbox.Event, error) {
	correlationID, ok := logger.CorrelationIDFromContext(ctx)
	if !ok || correlationID == "" {
		correlationID = uuid.NewString()
	}

	event := CardApplicationApprovedEvent{
		Metadata: CardApplicationApprovedMetadata{
			EventID:       uuid.NewString(),
			CorrelationID: correlationID,
			Timestamp:     s.now().UTC(),
			Version:       cardApplicationApprovedVersion,
			SourceService: cardApplicationEventSource,
		},
		Data: CardApplicationApprovedData{
			CustomerID:          customerID,
			ApplicationID:       applicationID,
			ApprovedCreditLimit: approvedCreditLimit,
			MonthlyIncome:       monthlyIncome,
			Score:               score,
			DecisionAt:          decisionAt,
		},
	}

	outboxEvt, err := outbox.NewEvent(cardApplicationEventSource, cardApplicationApprovedDetailType, event)
	if err != nil {
		return nil, fmt.Errorf("create outbox event for card application approved: %w", err)
	}

	return &outboxEvt, nil
}

// NOTE: mockScoreContextKey, WithMockScore, and MockScoreFromContext are temporary helpers
// for rule testing and will be removed once KYC verification and credit bureau scoring are implemented.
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
