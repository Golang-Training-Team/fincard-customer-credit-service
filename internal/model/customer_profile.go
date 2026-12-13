// Package model defines domain entities, persistence items, and HTTP payloads.
package model

import "time"

// ProfileStatus represents the review state of a customer profile.
type ProfileStatus string

// Customer profile review statuses.
const (
	ProfileStatusPending  ProfileStatus = "PENDING"
	ProfileStatusApproved ProfileStatus = "APPROVED"
	ProfileStatusRejected ProfileStatus = "REJECTED"
)

// IsReviewDecision reports whether the status is a terminal review decision.
func (status ProfileStatus) IsReviewDecision() bool {
	return status == ProfileStatusApproved || status == ProfileStatusRejected
}

// IsValid reports whether the status is a recognized customer profile status.
func (status ProfileStatus) IsValid() bool {
	return status == ProfileStatusPending || status.IsReviewDecision()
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

// CreateProfileInput contains validated values needed to create a customer profile.
type CreateProfileInput struct {
	CustomerID    string
	FullName      string
	PhoneNumber   string
	NationalID    string
	DateOfBirth   string
	MonthlyIncome int64
	Email         string
	CorrelationID string
}

// CustomerProfileItem represents a customer profile as stored in DynamoDB.
type CustomerProfileItem struct {
	PK            string `dynamodbav:"PK"`
	SK            string `dynamodbav:"SK"`
	CustomerID    string `dynamodbav:"CustomerID"`
	FullName      string `dynamodbav:"FullName"`
	PhoneNumber   string `dynamodbav:"PhoneNumber"`
	NationalID    string `dynamodbav:"NationalID"`
	DateOfBirth   string `dynamodbav:"DateOfBirth"`
	MonthlyIncome int64  `dynamodbav:"MonthlyIncome"`
	Status        string `dynamodbav:"Status"`
	CreatedAt     string `dynamodbav:"CreatedAt"`
	UpdatedAt     string `dynamodbav:"UpdatedAt"`
}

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
