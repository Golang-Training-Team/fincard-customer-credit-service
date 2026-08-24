package customer

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCustomerProfilePartitionKey(t *testing.T) {
	tests := []struct {
		name       string
		customerID string
		want       string
	}{
		{name: "standard ID", customerID: "usr_abc123xyz", want: "CUSTOMER#usr_abc123xyz"},
		{name: "empty ID is not validated by mapping", customerID: "", want: "CUSTOMER#"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := customerProfilePartitionKey(tt.customerID); got != tt.want {
				t.Fatalf("customerProfilePartitionKey(%q) = %q, want %q", tt.customerID, got, tt.want)
			}
		})
	}
}

func TestProfileToItem(t *testing.T) {
	createdAt := time.Date(2026, time.August, 17, 15, 0, 0, 123456789, time.FixedZone("ICT", 7*60*60))
	updatedAt := createdAt.Add(90 * time.Minute)
	profile := Profile{
		CustomerID:    "usr_abc123xyz",
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 9_000_000_000_000_000,
		CreatedAt:     createdAt,
		UpdatedAt:     updatedAt,
	}

	want := customerProfileItem{
		PK:            "CUSTOMER#usr_abc123xyz",
		SK:            "PROFILE",
		CustomerID:    "usr_abc123xyz",
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 9_000_000_000_000_000,
		CreatedAt:     "2026-08-17T08:00:00.123456789Z",
		UpdatedAt:     "2026-08-17T09:30:00.123456789Z",
	}

	if got := profileToItem(profile); !reflect.DeepEqual(got, want) {
		t.Fatalf("profileToItem() = %#v, want %#v", got, want)
	}
}

func TestCustomerProfileItemSchema(t *testing.T) {
	itemType := reflect.TypeOf(customerProfileItem{})
	wantTags := []string{
		"PK",
		"SK",
		"CustomerID",
		"FullName",
		"PhoneNumber",
		"NationalID",
		"DateOfBirth",
		"MonthlyIncome",
		"CreatedAt",
		"UpdatedAt",
	}

	if itemType.NumField() != len(wantTags) {
		t.Fatalf("customerProfileItem has %d fields, want exactly %d", itemType.NumField(), len(wantTags))
	}

	for i, wantTag := range wantTags {
		field := itemType.Field(i)
		if got := field.Tag.Get("dynamodbav"); got != wantTag {
			t.Errorf("field %s has dynamodbav tag %q, want %q", field.Name, got, wantTag)
		}
		if field.Name == "GSI1PK" || field.Name == "GSI1SK" {
			t.Errorf("customer profile item must not contain field %s", field.Name)
		}
	}

	monthlyIncomeField, ok := itemType.FieldByName("MonthlyIncome")
	if !ok {
		t.Fatal("customerProfileItem is missing MonthlyIncome")
	}
	if monthlyIncomeField.Type.Kind() != reflect.Int64 {
		t.Fatalf("MonthlyIncome kind = %s, want int64", monthlyIncomeField.Type.Kind())
	}
}

func TestItemToProfile(t *testing.T) {
	item := validCustomerProfileItem()

	got, err := itemToProfile(item)
	if err != nil {
		t.Fatalf("itemToProfile() unexpected error: %v", err)
	}

	want := Profile{
		CustomerID:    item.CustomerID,
		FullName:      item.FullName,
		PhoneNumber:   item.PhoneNumber,
		NationalID:    item.NationalID,
		DateOfBirth:   item.DateOfBirth,
		MonthlyIncome: item.MonthlyIncome,
		CreatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 123456789, time.UTC),
		UpdatedAt:     time.Date(2026, time.August, 18, 1, 30, 0, 0, time.UTC),
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("itemToProfile() = %#v, want %#v", got, want)
	}
}

func TestItemToProfileRejectsInvalidPersistenceData(t *testing.T) {
	tests := []struct {
		name        string
		mutate      func(*customerProfileItem)
		wantErrPart string
	}{
		{
			name: "wrong sort key",
			mutate: func(item *customerProfileItem) {
				item.SK = "APPLICATION#app-1"
			},
			wantErrPart: "unexpected sort key",
		},
		{
			name: "partition key mismatch",
			mutate: func(item *customerProfileItem) {
				item.PK = "CUSTOMER#another-customer"
			},
			wantErrPart: "does not match customer ID",
		},
		{
			name: "invalid created timestamp",
			mutate: func(item *customerProfileItem) {
				item.CreatedAt = "not-a-timestamp"
			},
			wantErrPart: "parse CreatedAt",
		},
		{
			name: "invalid updated timestamp",
			mutate: func(item *customerProfileItem) {
				item.UpdatedAt = "2026-99-99"
			},
			wantErrPart: "parse UpdatedAt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := validCustomerProfileItem()
			tt.mutate(&item)

			_, err := itemToProfile(item)
			if err == nil {
				t.Fatal("itemToProfile() error = nil, want an error")
			}
			if !strings.Contains(err.Error(), tt.wantErrPart) {
				t.Fatalf("itemToProfile() error = %q, want it to contain %q", err, tt.wantErrPart)
			}
		})
	}
}

func validCustomerProfileItem() customerProfileItem {
	return customerProfileItem{
		PK:            "CUSTOMER#usr_abc123xyz",
		SK:            "PROFILE",
		CustomerID:    "usr_abc123xyz",
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		CreatedAt:     "2026-08-17T08:00:00.123456789Z",
		UpdatedAt:     "2026-08-18T08:30:00+07:00",
	}
}
