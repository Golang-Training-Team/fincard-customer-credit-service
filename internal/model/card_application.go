package model

import "time"

// DecisionType indicates whether the credit decision was made automatically or by a credit officer.
type DecisionType string

// Constants for DecisionType.
const (
	DecisionTypeAuto   DecisionType = "AUTO"
	DecisionTypeManual DecisionType = "MANUAL"
)

// CardApplicationStatus represents the lifecycle state of a card application.
type CardApplicationStatus string

// Constants for CardApplicationStatus.
const (
	CardApplicationStatusUnderReview CardApplicationStatus = "UNDER_REVIEW"
	CardApplicationStatusApproved    CardApplicationStatus = "APPROVED"
	CardApplicationStatusRejected    CardApplicationStatus = "REJECTED"
)

// CardApplication represents a customer's application for a credit card.
type CardApplication struct {
	ID                   string
	CustomerID           string
	Status               CardApplicationStatus
	RequestedCreditLimit int64
	MonthlyIncome        int64
	Score                int
	ApprovedCreditLimit  int64
	DecisionType         DecisionType
	DecisionBy           string
	DecisionReason       string
	DecisionAt           *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// CardApplicationItem represents a card application as stored in DynamoDB.
type CardApplicationItem struct {
	PK                   string `dynamodbav:"PK"`
	SK                   string `dynamodbav:"SK"`
	GSI1PK               string `dynamodbav:"GSI1PK"`
	GSI1SK               string `dynamodbav:"GSI1SK"`
	ID                   string `dynamodbav:"ID"`
	CustomerID           string `dynamodbav:"CustomerID"`
	Status               string `dynamodbav:"Status"`
	RequestedCreditLimit int64  `dynamodbav:"RequestedCreditLimit"`
	MonthlyIncome        int64  `dynamodbav:"MonthlyIncome"`
	Score                int    `dynamodbav:"Score"`
	ApprovedCreditLimit  int64  `dynamodbav:"ApprovedCreditLimit"`
	DecisionType         string `dynamodbav:"DecisionType"`
	DecisionBy           string `dynamodbav:"DecisionBy"`
	DecisionReason       string `dynamodbav:"DecisionReason"`
	DecisionAt           string `dynamodbav:"DecisionAt"`
	CreatedAt            string `dynamodbav:"CreatedAt"`
	UpdatedAt            string `dynamodbav:"UpdatedAt"`
}

// CardApplicationRequest is the HTTP payload for submitting a card application.
type CardApplicationRequest struct {
	CreditLimitRequested int64 `json:"credit_limit_requested" binding:"required,gt=0"`
}

// CardApplicationResponse is returned after a card application.
type CardApplicationResponse struct {
	ID                   string     `json:"id"`
	CustomerID           string     `json:"customer_id"`
	Status               string     `json:"status"`
	RequestedCreditLimit int64      `json:"requested_credit_limit"`
	ApprovedCreditLimit  int64      `json:"approved_credit_limit,omitempty"`
	Score                int        `json:"score"`
	DecisionType         string     `json:"decision_type,omitempty"`
	DecisionBy           string     `json:"decision_by,omitempty"`
	DecisionReason       string     `json:"decision_reason,omitempty"`
	DecisionAt           *time.Time `json:"decision_at,omitempty"`
	CreatedAt            string     `json:"created_at"`
}

// ListCardApplicationsQuery represents query parameters for listing card applications.
type ListCardApplicationsQuery struct {
	Limit  int32  `form:"limit" binding:"omitempty,min=1"`
	Cursor string `form:"cursor"`
}

// ListCardApplicationsResponse is the paginated envelope returned to the client.
type ListCardApplicationsResponse struct {
	Items      []CardApplicationResponse `json:"items"`
	NextCursor string                    `json:"next_cursor,omitempty"`
}

// ApproveApplicationRequest is the HTTP payload for approving a card application.
type ApproveApplicationRequest struct {
	CustomerID          string `json:"customer_id" binding:"required"`
	CreditLimitApproved int64  `json:"credit_limit_approved" binding:"required,gt=0"`
	Reason              string `json:"reason" binding:"required"`
}

// RejectApplicationRequest is the HTTP payload for rejecting a card application.
type RejectApplicationRequest struct {
	CustomerID string `json:"customer_id" binding:"required"`
	Reason     string `json:"reason" binding:"required"`
}
