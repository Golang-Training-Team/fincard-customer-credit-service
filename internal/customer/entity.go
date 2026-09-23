package customer

import "time"

// Status represents the verification status of a customer profile.
type Status string

// Constants for customer profile Status.
const (
	StatusPending  Status = "PENDING"
	StatusApproved Status = "APPROVED"
	StatusRejected Status = "REJECTED"
)

// Profile contains a customer's KYC and financial profile.
type Profile struct {
	CustomerID    string
	FullName      string
	PhoneNumber   string
	NationalID    string
	DateOfBirth   string
	MonthlyIncome int64
	Status        Status
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
