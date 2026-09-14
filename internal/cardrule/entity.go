// Package cardrule defines the entity and rules logic for card applications.
package cardrule

// CardRule defines the thresholds for auto-approving a card application.
type CardRule struct {
	AutoApproveScore  int
	ManualReviewScore int
	MinIncome         int64
	MinAge            int
}

// CardRuleItem represents the DynamoDB item for CardRule.
//
//nolint:revive
type CardRuleItem struct {
	PK                string `dynamodbav:"PK"`
	SK                string `dynamodbav:"SK"`
	GSI1PK            string `dynamodbav:"GSI1PK"`
	GSI1SK            string `dynamodbav:"GSI1SK"`
	AutoApproveScore  int    `dynamodbav:"autoApproveScore"`
	ManualReviewScore int    `dynamodbav:"manualReviewScore"`
	MinIncome         int64  `dynamodbav:"minIncome"`
	MinAge            int    `dynamodbav:"minAge"`
}
