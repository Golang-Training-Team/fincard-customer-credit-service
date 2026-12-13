package transformer

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Golang-Training-Team/fincard-customer-credit-service/internal/model"
)

func TestCustomerProfilePartitionKey(t *testing.T) {
	tests := []struct {
		name       string
		customerID string
		want       string
	}{
		{name: "standard ID", customerID: "usr_abc123xyz", want: "CUSTOMER#usr_abc123xyz"},
		{name: "UUID", customerID: "550e8400-e29b-41d4-a716-446655440000", want: "CUSTOMER#550e8400-e29b-41d4-a716-446655440000"},
		{name: "empty ID is not validated by mapping", customerID: "", want: "CUSTOMER#"},
		{name: "special characters", customerID: "customer/vi:123?#%", want: "CUSTOMER#customer/vi:123?#%"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CustomerProfilePartitionKey(tt.customerID); got != tt.want {
				t.Fatalf("CustomerProfilePartitionKey(%q) = %q, want %q", tt.customerID, got, tt.want)
			}
		})
	}
}

func TestCustomerProfileToItem(t *testing.T) {
	createdAt := time.Date(2026, time.August, 17, 15, 0, 0, 123456789, time.FixedZone("ICT", 7*60*60))
	updatedAt := createdAt.Add(90 * time.Minute)
	profile := model.Profile{
		CustomerID:    "usr_abc123xyz",
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 9_000_000_000_000_000,
		Status:        model.ProfileStatusPending,
		CreatedAt:     createdAt,
		UpdatedAt:     updatedAt,
	}

	want := model.CustomerProfileItem{
		PK:            "CUSTOMER#usr_abc123xyz",
		SK:            "PROFILE",
		CustomerID:    "usr_abc123xyz",
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 9_000_000_000_000_000,
		Status:        string(model.ProfileStatusPending),
		CreatedAt:     "2026-08-17T08:00:00.123456789Z",
		UpdatedAt:     "2026-08-17T09:30:00.123456789Z",
	}

	if got := CustomerProfileToItem(profile); !reflect.DeepEqual(got, want) {
		t.Fatalf("CustomerProfileToItem() = %#v, want %#v", got, want)
	}
}

func TestCustomerProfileItemSchema(t *testing.T) {
	itemType := reflect.TypeOf(model.CustomerProfileItem{})
	wantTags := map[string]string{
		"PK":            "PK",
		"SK":            "SK",
		"CustomerID":    "CustomerID",
		"FullName":      "FullName",
		"PhoneNumber":   "PhoneNumber",
		"NationalID":    "NationalID",
		"DateOfBirth":   "DateOfBirth",
		"MonthlyIncome": "MonthlyIncome",
		"Status":        "Status",
		"CreatedAt":     "CreatedAt",
		"UpdatedAt":     "UpdatedAt",
	}

	if itemType.NumField() != len(wantTags) {
		t.Fatalf("CustomerProfileItem has %d fields, want exactly %d", itemType.NumField(), len(wantTags))
	}

	for i := 0; i < itemType.NumField(); i++ {
		field := itemType.Field(i)
		wantTag, ok := wantTags[field.Name]
		if !ok {
			t.Errorf("CustomerProfileItem has unexpected field %s", field.Name)
			continue
		}
		if got := field.Tag.Get("dynamodbav"); got != wantTag {
			t.Errorf("field %s has dynamodbav tag %q, want %q", field.Name, got, wantTag)
		}
	}

	for _, fieldName := range []string{"GSI1PK", "GSI1SK"} {
		if _, ok := itemType.FieldByName(fieldName); ok {
			t.Errorf("CustomerProfileItem must not contain field %s", fieldName)
		}
	}

	monthlyIncomeField, ok := itemType.FieldByName("MonthlyIncome")
	if !ok {
		t.Fatal("CustomerProfileItem is missing MonthlyIncome")
	}
	if monthlyIncomeField.Type.Kind() != reflect.Int64 {
		t.Fatalf("MonthlyIncome kind = %s, want int64", monthlyIncomeField.Type.Kind())
	}
}

func TestCustomerProfileToItemConvertsTimestampsToUTC(t *testing.T) {
	tests := []struct {
		name     string
		local    time.Time
		wantTime string
	}{
		{
			name:     "ICT",
			local:    time.Date(2026, time.August, 17, 15, 0, 0, 123456789, time.FixedZone("ICT", 7*60*60)),
			wantTime: "2026-08-17T08:00:00.123456789Z",
		},
		{
			name:     "EST",
			local:    time.Date(2026, time.January, 17, 3, 4, 5, 600, time.FixedZone("EST", -5*60*60)),
			wantTime: "2026-01-17T08:04:05.0000006Z",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			profile := model.Profile{CreatedAt: tt.local, UpdatedAt: tt.local}
			item := CustomerProfileToItem(profile)

			if item.CreatedAt != tt.wantTime {
				t.Errorf("CreatedAt = %q, want %q", item.CreatedAt, tt.wantTime)
			}
			if item.UpdatedAt != tt.wantTime {
				t.Errorf("UpdatedAt = %q, want %q", item.UpdatedAt, tt.wantTime)
			}
			if want := tt.local.UTC().Format(time.RFC3339Nano); item.CreatedAt != want {
				t.Errorf("CreatedAt = %q, want UTC RFC3339Nano value %q", item.CreatedAt, want)
			}
		})
	}
}

func TestCustomerProfileToItemPreservesBoundaryValuesAndUnicode(t *testing.T) {
	tests := []struct {
		name          string
		monthlyIncome int64
		fullName      string
	}{
		{name: "zero income", monthlyIncome: 0, fullName: "Nguyễn Thị Ánh"},
		{name: "maximum income", monthlyIncome: math.MaxInt64, fullName: "Trần Đức Việt"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := CustomerProfileToItem(model.Profile{MonthlyIncome: tt.monthlyIncome, FullName: tt.fullName})
			if item.MonthlyIncome != tt.monthlyIncome {
				t.Errorf("MonthlyIncome = %d, want %d", item.MonthlyIncome, tt.monthlyIncome)
			}
			if item.FullName != tt.fullName {
				t.Errorf("FullName = %q, want %q", item.FullName, tt.fullName)
			}
		})
	}
}

func TestItemToCustomerProfile(t *testing.T) {
	item := validCustomerProfileItem()

	got, err := ItemToCustomerProfile(item)
	if err != nil {
		t.Fatalf("ItemToCustomerProfile() unexpected error: %v", err)
	}

	want := model.Profile{
		CustomerID:    item.CustomerID,
		FullName:      item.FullName,
		PhoneNumber:   item.PhoneNumber,
		NationalID:    item.NationalID,
		DateOfBirth:   item.DateOfBirth,
		MonthlyIncome: item.MonthlyIncome,
		Status:        model.ProfileStatusPending,
		CreatedAt:     time.Date(2026, time.August, 17, 8, 0, 0, 123456789, time.UTC),
		UpdatedAt:     time.Date(2026, time.August, 18, 1, 30, 0, 0, time.UTC),
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ItemToCustomerProfile() = %#v, want %#v", got, want)
	}
}

func TestItemToCustomerProfileDefaultsMissingStatusToPending(t *testing.T) {
	item := validCustomerProfileItem()
	item.Status = ""

	profile, err := ItemToCustomerProfile(item)
	if err != nil {
		t.Fatalf("ItemToCustomerProfile() unexpected error: %v", err)
	}
	if profile.Status != model.ProfileStatusPending {
		t.Fatalf("Status = %q, want %q", profile.Status, model.ProfileStatusPending)
	}
}

func TestProfileStatusRoundTrips(t *testing.T) {
	for _, status := range []model.ProfileStatus{
		model.ProfileStatusPending,
		model.ProfileStatusApproved,
		model.ProfileStatusRejected,
	} {
		t.Run(string(status), func(t *testing.T) {
			now := time.Date(2026, time.August, 17, 8, 0, 0, 0, time.UTC)
			profile := model.Profile{
				CustomerID:    "customer-1",
				FullName:      "Nguyen Van A",
				PhoneNumber:   "+84901234567",
				NationalID:    "012345678901",
				DateOfBirth:   "1995-01-01",
				MonthlyIncome: 15_000_000,
				Status:        status,
				CreatedAt:     now,
				UpdatedAt:     now,
			}

			got, err := ItemToCustomerProfile(CustomerProfileToItem(profile))
			if err != nil {
				t.Fatalf("ItemToCustomerProfile() error = %v", err)
			}
			if got.Status != status {
				t.Fatalf("Status = %q, want %q", got.Status, status)
			}
		})
	}
}

func TestItemToCustomerProfileRejectsInvalidPersistenceData(t *testing.T) {
	tests := []struct {
		name        string
		mutate      func(*model.CustomerProfileItem)
		wantErrPart string
	}{
		{
			name: "wrong sort key",
			mutate: func(item *model.CustomerProfileItem) {
				item.SK = "APPLICATION#app-1"
			},
			wantErrPart: "unexpected sort key",
		},
		{
			name: "partition key mismatch",
			mutate: func(item *model.CustomerProfileItem) {
				item.PK = "CUSTOMER#another-customer"
			},
			wantErrPart: "does not match customer ID",
		},
		{
			name: "invalid created timestamp",
			mutate: func(item *model.CustomerProfileItem) {
				item.CreatedAt = "not-a-timestamp"
			},
			wantErrPart: "parse CreatedAt",
		},
		{
			name: "invalid updated timestamp",
			mutate: func(item *model.CustomerProfileItem) {
				item.UpdatedAt = "2026-99-99"
			},
			wantErrPart: "parse UpdatedAt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := validCustomerProfileItem()
			tt.mutate(&item)

			_, err := ItemToCustomerProfile(item)
			if err == nil {
				t.Fatal("ItemToCustomerProfile() error = nil, want an error")
			}
			if !strings.Contains(err.Error(), tt.wantErrPart) {
				t.Fatalf("ItemToCustomerProfile() error = %q, want it to contain %q", err, tt.wantErrPart)
			}
		})
	}
}

func validCustomerProfileItem() model.CustomerProfileItem {
	return model.CustomerProfileItem{
		PK:            "CUSTOMER#usr_abc123xyz",
		SK:            "PROFILE",
		CustomerID:    "usr_abc123xyz",
		FullName:      "Nguyen Van A",
		PhoneNumber:   "+84901234567",
		NationalID:    "012345678901",
		DateOfBirth:   "1995-01-01",
		MonthlyIncome: 15_000_000,
		Status:        string(model.ProfileStatusPending),
		CreatedAt:     "2026-08-17T08:00:00.123456789Z",
		UpdatedAt:     "2026-08-18T08:30:00+07:00",
	}
}
