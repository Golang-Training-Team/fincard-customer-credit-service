// Package transformer converts between domain models, persistence items, and HTTP payloads.
package transformer

import (
	"fmt"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
)

const (
	customerPartitionKeyPrefix = "CUSTOMER#"
	// CustomerProfileSortKey is the DynamoDB sort key for customer profile items.
	CustomerProfileSortKey = "PROFILE"
)

// CustomerProfilePartitionKey returns the DynamoDB partition key for a customer profile.
func CustomerProfilePartitionKey(customerID string) string {
	return customerPartitionKeyPrefix + customerID
}

// CustomerProfileToItem converts a domain Profile to a DynamoDB CustomerProfileItem.
func CustomerProfileToItem(profile model.Profile) model.CustomerProfileItem {
	return model.CustomerProfileItem{
		PK:            CustomerProfilePartitionKey(profile.CustomerID),
		SK:            CustomerProfileSortKey,
		CustomerID:    profile.CustomerID,
		FullName:      profile.FullName,
		PhoneNumber:   profile.PhoneNumber,
		NationalID:    profile.NationalID,
		DateOfBirth:   profile.DateOfBirth,
		MonthlyIncome: profile.MonthlyIncome,
		Status:        string(profile.Status),
		CreatedAt:     profile.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:     profile.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

// ItemToCustomerProfile converts a DynamoDB CustomerProfileItem to a domain Profile.
func ItemToCustomerProfile(item model.CustomerProfileItem) (model.Profile, error) {
	if item.SK != CustomerProfileSortKey {
		return model.Profile{}, fmt.Errorf("map customer profile item: unexpected sort key %q", item.SK)
	}

	expectedPK := CustomerProfilePartitionKey(item.CustomerID)
	if item.PK != expectedPK {
		return model.Profile{}, fmt.Errorf("map customer profile item: partition key %q does not match customer ID", item.PK)
	}

	createdAt, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
	if err != nil {
		return model.Profile{}, fmt.Errorf("map customer profile item: parse CreatedAt: %w", err)
	}

	updatedAt, err := time.Parse(time.RFC3339Nano, item.UpdatedAt)
	if err != nil {
		return model.Profile{}, fmt.Errorf("map customer profile item: parse UpdatedAt: %w", err)
	}

	status := model.ProfileStatus(item.Status)
	if status == "" {
		status = model.ProfileStatusPending
	}
	if !status.IsValid() {
		return model.Profile{}, fmt.Errorf("map customer profile item: unexpected status %q", item.Status)
	}

	return model.Profile{
		CustomerID:    item.CustomerID,
		FullName:      item.FullName,
		PhoneNumber:   item.PhoneNumber,
		NationalID:    item.NationalID,
		DateOfBirth:   item.DateOfBirth,
		MonthlyIncome: item.MonthlyIncome,
		Status:        status,
		CreatedAt:     createdAt.UTC(),
		UpdatedAt:     updatedAt.UTC(),
	}, nil
}

// CustomerProfileToResponse converts a domain Profile to a GetCustomerProfileResponse.
func CustomerProfileToResponse(profile model.Profile) model.GetCustomerProfileResponse {
	return model.GetCustomerProfileResponse{
		CustomerID:    profile.CustomerID,
		FullName:      profile.FullName,
		PhoneNumber:   profile.PhoneNumber,
		NationalID:    profile.NationalID,
		DateOfBirth:   profile.DateOfBirth,
		MonthlyIncome: profile.MonthlyIncome,
		Status:        string(profile.Status),
	}
}

// CustomerProfileToCreateResponse converts a domain Profile to a CreateCustomerResponse.
func CustomerProfileToCreateResponse(profile model.Profile) model.CreateCustomerResponse {
	return model.CreateCustomerResponse{
		CustomerID: profile.CustomerID,
		FullName:   profile.FullName,
		NationalID: profile.NationalID,
		Status:     string(profile.Status),
		CreatedAt:  profile.CreatedAt.UTC().Format(time.RFC3339),
	}
}
