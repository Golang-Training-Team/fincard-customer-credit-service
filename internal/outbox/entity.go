// Package outbox provides standardized event definitions for the transactional outbox pattern.
package outbox

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/google/uuid"
)

// DefaultEventSource is the standardized domain event source for every outbox record this
// service writes. The EventBridge pipe forwards Source.S verbatim, so a record written with
// anything else would not match the "fincard.customer-credit" rule on the custom bus.
const DefaultEventSource = "fincard.customer-credit"

// Event represents an event to be published via the outbox pattern.
type Event struct {
	ID         string `dynamodbav:"PK"`
	SK         string `dynamodbav:"SK"`
	Source     string `dynamodbav:"Source"`
	DetailType string `dynamodbav:"DetailType"`
	Payload    string `dynamodbav:"Payload"`
	CreatedAt  string `dynamodbav:"CreatedAt"`
}

// NewEvent creates a new outbox event from a generic payload.
func NewEvent(source, detailType string, payload any) (Event, error) {
	bytes, err := json.Marshal(payload)
	if err != nil {
		return Event{}, fmt.Errorf("marshal outbox payload: %w", err)
	}

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)

	return Event{
		ID:         "EVENT#" + id,
		SK:         "EVENT#" + id,
		Source:     source,
		DetailType: detailType,
		Payload:    string(bytes),
		CreatedAt:  now,
	}, nil
}

// ToTransactWriteItem converts the event into a DynamoDB TransactWriteItem for Put.
func (e Event) ToTransactWriteItem(tableName string) (dynamodbtypes.TransactWriteItem, error) {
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
