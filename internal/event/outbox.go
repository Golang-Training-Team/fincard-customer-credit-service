// Package event provides domain event definitions, publishers, and transactional outbox helpers.
package event

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/google/uuid"
)

// DefaultEventSource is the standardized domain event source for every event and outbox record
// this service writes. The EventBridge pipe forwards Source.S verbatim, so a record written with
// anything else would not match the "fincard.customer-credit" rule on the custom bus.
const DefaultEventSource = "fincard.customer-credit"

// OutboxEvent represents an event to be published via the transactional outbox pattern.
type OutboxEvent struct {
	ID         string `dynamodbav:"PK"`
	SK         string `dynamodbav:"SK"`
	Source     string `dynamodbav:"Source"`
	DetailType string `dynamodbav:"DetailType"`
	Payload    string `dynamodbav:"Payload"`
	CreatedAt  string `dynamodbav:"CreatedAt"`
}

// NewOutboxEvent creates a new outbox event from a generic payload.
func NewOutboxEvent(source, detailType string, payload any) (OutboxEvent, error) {
	bytes, err := json.Marshal(payload)
	if err != nil {
		return OutboxEvent{}, fmt.Errorf("marshal outbox payload: %w", err)
	}

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)

	return OutboxEvent{
		ID:         "EVENT#" + id,
		SK:         "EVENT#" + id,
		Source:     source,
		DetailType: detailType,
		Payload:    string(bytes),
		CreatedAt:  now,
	}, nil
}

// ToTransactWriteItem converts the outbox event into a DynamoDB TransactWriteItem for Put.
func (e OutboxEvent) ToTransactWriteItem(tableName string) (dynamodbtypes.TransactWriteItem, error) {
	item, err := attributevalue.MarshalMap(e)
	if err != nil {
		return dynamodbtypes.TransactWriteItem{}, fmt.Errorf("marshal outbox event to dynamodb av: %w", err)
	}

	return dynamodbtypes.TransactWriteItem{
		Put: &dynamodbtypes.Put{
			TableName: aws.String(tableName),
			Item:      item,
		},
	}, nil
}
