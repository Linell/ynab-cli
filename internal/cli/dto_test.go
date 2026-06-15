package cli

import (
	"testing"

	ynab "github.com/kevinburke/ynab-go"
)

func TestMonthLabel(t *testing.T) {
	cases := map[string]string{
		"2026-02-01": "2026-02",  // trims the day component
		"current":    "current",  // no dash at index 7: passed through
		"2026-2-1":   "2026-2-1", // last dash not at index 7: unchanged
		"":           "",
	}
	for in, want := range cases {
		if got := monthLabel(in); got != want {
			t.Errorf("monthLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewMonthSummaryDTOAgeOfMoney(t *testing.T) {
	// A nil AgeOfMoney (the API omits it for early months) becomes 0.
	if dto := newMonthSummaryDTO(&ynab.MonthSummary{}); dto.AgeOfMoney != 0 {
		t.Errorf("nil AgeOfMoney = %d, want 0", dto.AgeOfMoney)
	}
	age := 42
	if dto := newMonthSummaryDTO(&ynab.MonthSummary{AgeOfMoney: &age}); dto.AgeOfMoney != 42 {
		t.Errorf("AgeOfMoney = %d, want 42", dto.AgeOfMoney)
	}
}
