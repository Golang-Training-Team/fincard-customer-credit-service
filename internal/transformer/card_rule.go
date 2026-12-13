package transformer

import "github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"

// ItemToCardRule converts a DynamoDB CardRuleItem to a domain CardRule.
func ItemToCardRule(item model.CardRuleItem) model.CardRule {
	return model.CardRule{
		AutoApproveScore:  item.AutoApproveScore,
		ManualReviewScore: item.ManualReviewScore,
		MinIncome:         item.MinIncome,
		MinAge:            item.MinAge,
	}
}
