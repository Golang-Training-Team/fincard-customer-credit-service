package transformer

import (
	"reflect"
	"testing"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
)

func TestItemToCardRule(t *testing.T) {
	item := model.CardRuleItem{
		PK:                "CUSTOMER-CREDIT-SERVICE#CARD_RULE",
		SK:                "CURRENT",
		AutoApproveScore:  650,
		ManualReviewScore: 500,
		MinIncome:         5_000_000,
		MinAge:            18,
	}

	want := model.CardRule{
		AutoApproveScore:  650,
		ManualReviewScore: 500,
		MinIncome:         5_000_000,
		MinAge:            18,
	}

	got := ItemToCardRule(item)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ItemToCardRule() = %#v, want %#v", got, want)
	}
}
