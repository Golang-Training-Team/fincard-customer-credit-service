package cardapplication

import (
	"time"
)

// CardApplicationRequest is the HTTP payload for submitting a card application.
//
//nolint:revive
type CardApplicationRequest struct {
	CreditLimitRequested int64 `json:"credit_limit_requested" binding:"required,gt=0"`
	MockScore            int   `json:"mock_score" binding:"required,gte=403,lte=706"`
}

// CardApplicationResponse is returned after a card application.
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
