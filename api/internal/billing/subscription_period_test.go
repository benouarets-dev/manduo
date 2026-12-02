package billing

import (
	"testing"
	"time"
)

func TestSubscriptionPeriod(t *testing.T) {
	for _, tc := range []struct {
		start, interval, next string
		days                  int64
	}{
		{"2028-02-29", "monthly", "2028-03-01", 29},
		{"2026-12-31", "monthly", "2027-01-01", 31},
		{"2028-01-01", "yearly", "2029-01-01", 366},
		{"2028-02-15", "yearly", "2029-01-01", 366},
		{"2028-02-29", "yearly", "2029-01-01", 366},
		{"2028-12-31", "yearly", "2029-01-01", 366},
		{"2026-01-01", "yearly", "2027-01-01", 365},
		{"2026-12-01", "yearly", "2027-01-01", 365},
		{"2026-12-31", "yearly", "2027-01-01", 365},
		{"2026-04-01", "quarterly", "2026-07-01", 91},
	} {
		start, err := time.Parse(time.DateOnly, tc.start)
		if err != nil {
			t.Fatal(err)
		}
		next, days := subscriptionPeriod(start, tc.interval)
		if next.Format(time.DateOnly) != tc.next || days != tc.days {
			t.Errorf("%s %s: got %s (%d days)", tc.start, tc.interval, next.Format(time.DateOnly), days)
		}
	}
}
