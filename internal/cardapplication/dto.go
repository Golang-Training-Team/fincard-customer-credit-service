package cardapplication

import (
	"time"
)

// SubmitApplicationRequest is the HTTP payload for submitting a card application.
type SubmitApplicationRequest struct {
	CreditLimitRequested int64 `json:"credit_limit_requested" binding:"required,gt=0"`
	MockScore            int   `json:"mock_score" binding:"required,gte=403,lte=706"`
}

// CardApplicationResponse is returned for card application queries and submissions.
//
//nolint:revive
type CardApplicationResponse struct {
	ID                   string     `json:"id"`
	CustomerID           string     `json:"customer_id"`
	Status               string     `json:"status"`
	RequestedCreditLimit int64      `json:"requested_credit_limit"`
	ApprovedCreditLimit  int64      `json:"approved_credit_limit,omitempty"`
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
