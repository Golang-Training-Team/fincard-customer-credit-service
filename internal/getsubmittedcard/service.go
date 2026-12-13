package getsubmittedcard

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/store"
	apperrors "github.com/Golang-Training-Team/pkg/common/errors"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Service lists submitted card applications for a customer.
type Service interface {
	ListApplicationsByCustomer(
		ctx context.Context,
		customerID string,
		limit int32,
		cursor string,
	) ([]model.CardApplication, string, error)
}

type service struct {
	store store.CardApplicationStore
}

// NewService creates a get submitted card applications service.
func NewService(appStore store.CardApplicationStore) Service {
	return &service{store: appStore}
}

// ListApplicationsByCustomer retrieves a page of card applications submitted by a customer.
func (s *service) ListApplicationsByCustomer(
	ctx context.Context,
	customerID string,
	limit int32,
	cursor string,
) ([]model.CardApplication, string, error) {
	dbCursor, err := DecodeCursor(cursor)
	if err != nil {
		return nil, "", apperrors.BadRequest("Invalid pagination cursor")
	}

	apps, nextKey, err := s.store.ListCardApplicationsByCustomer(ctx, customerID, limit, dbCursor)
	if err != nil {
		return nil, "", err
	}

	nextCursor, err := EncodeCursor(nextKey)
	if err != nil {
		return nil, "", fmt.Errorf("encode next cursor: %w", err)
	}

	return apps, nextCursor, nil
}

// EncodeCursor serializes a DynamoDB LastEvaluatedKey map into a URL-safe base64 string.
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
