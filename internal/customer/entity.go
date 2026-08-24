package customer

import "time"

// Profile contains a customer's KYC and financial profile.
type Profile struct {
	CustomerID    string
	FullName      string
	PhoneNumber   string
	NationalID    string
	DateOfBirth   string
	MonthlyIncome int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
