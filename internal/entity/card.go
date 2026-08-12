package entity

/*
Temporary Card struct for storing card data. Will be replaced with a more
entity structure later when docs ready.
*/

type Card struct {
	ID         string `json:"id"`
	CustomerID string `json:"customer_id"`
	MaskedPan  string `json:"masked_pan"`
	ExpiryDate string `json:"expiry_date"`
	IsActive   bool   `json:"is_active"`
	IsBlock    bool   `json:"is_block"`
	Status     string `json:"status"`
}

type CardRegisterInput struct {
	CustomerID string `json:"customer_id" validate:"required"`
	MaskedPan  string `json:"masked_pan" validate:"required,numeric,min=16,max=16"`
}
