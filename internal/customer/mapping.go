//nolint:unused // FINCARD-44 will consume this SDK-independent persistence mapping.
package customer

import (
	"fmt"
	"time"
)

const (
	customerPartitionKeyPrefix = "CUSTOMER#"
	customerProfileSortKey     = "PROFILE"
)

type customerProfileItem struct {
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

func customerProfilePartitionKey(customerID string) string {
	return customerPartitionKeyPrefix + customerID
}

func profileToItem(profile Profile) customerProfileItem {
	return customerProfileItem{
		PK:            customerProfilePartitionKey(profile.CustomerID),
		SK:            customerProfileSortKey,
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

func itemToProfile(item customerProfileItem) (Profile, error) {
	if item.SK != customerProfileSortKey {
		return Profile{}, fmt.Errorf("map customer profile item: unexpected sort key %q", item.SK)
	}

	expectedPK := customerProfilePartitionKey(item.CustomerID)
	if item.PK != expectedPK {
		return Profile{}, fmt.Errorf("map customer profile item: partition key %q does not match customer ID", item.PK)
	}

	createdAt, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
	if err != nil {
		return Profile{}, fmt.Errorf("map customer profile item: parse CreatedAt: %w", err)
	}

	updatedAt, err := time.Parse(time.RFC3339Nano, item.UpdatedAt)
	if err != nil {
		return Profile{}, fmt.Errorf("map customer profile item: parse UpdatedAt: %w", err)
	}

	status := ProfileStatus(item.Status)
	if status == "" {
		status = ProfileStatusPending
	}
	if !status.isValid() {
		return Profile{}, fmt.Errorf("map customer profile item: unexpected status %q", item.Status)
	}

	return Profile{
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
