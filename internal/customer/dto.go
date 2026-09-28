package customer

// CreateCustomerRequest is the HTTP payload for customer KYC registration.
type CreateCustomerRequest struct {
	FullName      string `json:"full_name" binding:"required,min=2,max=100"`
	PhoneNumber   string `json:"phone_number" binding:"required,e164"`
	NationalID    string `json:"national_id" binding:"required,len=12,numeric"`
	DateOfBirth   string `json:"date_of_birth" binding:"required,datetime=2006-01-02"`
	MonthlyIncome int64  `json:"monthly_income" binding:"required,gt=0"`
}

// CreateCustomerResponse is returned after a customer profile is registered.
type CreateCustomerResponse struct {
	CustomerID string `json:"customer_id"`
	FullName   string `json:"full_name"`
	NationalID string `json:"national_id"`
	Status     string `json:"status"`
	CreatedAt  string `json:"created_at"`
}

// GetCustomerProfileResponse is returned for the authenticated customer's profile.
type GetCustomerProfileResponse struct {
	CustomerID    string `json:"customer_id"`
	FullName      string `json:"full_name"`
	PhoneNumber   string `json:"phone_number"`
	NationalID    string `json:"national_id"`
	DateOfBirth   string `json:"date_of_birth"`
	MonthlyIncome int64  `json:"monthly_income"`
	Status        string `json:"status"`
}

// UpdateProfileStatusRequest is the HTTP payload for reviewing a customer profile.
type UpdateProfileStatusRequest struct {
	Status ProfileStatus `json:"status" binding:"required,oneof=APPROVED REJECTED"`
}
