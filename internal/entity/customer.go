package entity

/*
Temporary Customer struct for storing customer data. Will be replaced with a more
entity structure later when docs ready.
*/

type Customer struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PhoneNumber string `json:"phone_number"`
	Email       string `json:"email"`
	CognitoSub  string `json:"cognito_sub"`
	IsActive    bool   `json:"is_active"`
	Role        string `json:"role"`
	Dob         string `json:"dob"`
}

type CustomerRegisterInput struct {
	Name        string `json:"name" validate:"required,min=2,max=100"`
	PhoneNumber string `json:"phone_number" validate:"required,numeric,min=10,max=15"`
	Email       string `json:"email" validate:"required,email"`
}
