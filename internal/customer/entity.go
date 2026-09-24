package customer

import "time"

// ProfileStatus represents the review state of a customer profile.
type ProfileStatus string

// Customer profile review statuses.
const (
	ProfileStatusPending  ProfileStatus = "PENDING"
	ProfileStatusApproved ProfileStatus = "APPROVED"
	ProfileStatusRejected ProfileStatus = "REJECTED"
)

// isReviewDecision reports whether the status represents a final credit-officer decision.
//
//nolint:unused // domain helper reserved for upcoming profile update-status validation.
func (status ProfileStatus) isReviewDecision() bool {
	return status == ProfileStatusApproved || status == ProfileStatusRejected
}

// isValid reports whether the status is a recognised ProfileStatus value.
//
//nolint:unused // domain helper reserved for upcoming profile update-status validation.
func (status ProfileStatus) isValid() bool {
	return status == ProfileStatusPending || status.isReviewDecision()
}

// Profile contains a customer's KYC and financial profile.
type Profile struct {
	CustomerID    string
	FullName      string
	PhoneNumber   string
	NationalID    string
	DateOfBirth   string
	MonthlyIncome int64
	Status        ProfileStatus
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
