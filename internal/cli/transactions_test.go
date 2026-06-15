package cli

import (
	"testing"
	"time"

	types "github.com/kevinburke/go-types"
	ynab "github.com/kevinburke/ynab-go"
)

func TestParseCleared(t *testing.T) {
	for _, in := range []string{"cleared", "uncleared", "reconciled"} {
		got, err := parseCleared(in)
		if err != nil {
			t.Errorf("parseCleared(%q) error: %v", in, err)
			continue
		}
		if string(got) != in {
			t.Errorf("parseCleared(%q) = %q, want %q", in, got, in)
		}
	}
	for _, bad := range []string{"", "Cleared", "pending", "yes"} {
		if _, err := parseCleared(bad); err == nil {
			t.Errorf("parseCleared(%q) expected error, got nil", bad)
		}
	}
}

func TestParseDateWithin(t *testing.T) {
	now := time.Date(2026, 6, 15, 9, 30, 0, 0, time.UTC)

	// Empty defaults to today (date-only, no clock component).
	got, err := parseDateWithin("", now)
	if err != nil {
		t.Fatalf("parseDateWithin(\"\") error: %v", err)
	}
	if got.String() != "2026-06-15" {
		t.Errorf("parseDateWithin(\"\") = %q, want today 2026-06-15", got.String())
	}

	// An explicit past date is accepted verbatim.
	got, err = parseDateWithin("2026-01-02", now)
	if err != nil {
		t.Fatalf("parseDateWithin past error: %v", err)
	}
	if got.String() != "2026-01-02" {
		t.Errorf("parseDateWithin(\"2026-01-02\") = %q, want 2026-01-02", got.String())
	}

	// Today itself is allowed (boundary).
	if _, err := parseDateWithin("2026-06-15", now); err != nil {
		t.Errorf("parseDateWithin(today) error: %v", err)
	}

	// Future dates are rejected.
	if _, err := parseDateWithin("2026-06-16", now); err == nil {
		t.Error("parseDateWithin(future) expected error, got nil")
	}

	// Malformed input is rejected.
	for _, bad := range []string{"06/15/2026", "2026-13-01", "nope"} {
		if _, err := parseDateWithin(bad, now); err == nil {
			t.Errorf("parseDateWithin(%q) expected error, got nil", bad)
		}
	}
}

func TestResolveSince(t *testing.T) {
	now := time.Date(2026, 6, 15, 9, 30, 0, 0, time.UTC)

	// Neither flag set -> no filter.
	if got, err := resolveSince("", 0, now); err != nil || got != "" {
		t.Errorf("resolveSince(\"\", 0) = %q, %v; want \"\", nil", got, err)
	}

	// --days N -> N days before today.
	if got, err := resolveSince("", 7, now); err != nil || got != "2026-06-08" {
		t.Errorf("resolveSince(7 days) = %q, %v; want 2026-06-08", got, err)
	}
	if got, err := resolveSince("", 1, now); err != nil || got != "2026-06-14" {
		t.Errorf("resolveSince(1 day) = %q, %v; want 2026-06-14", got, err)
	}

	// --since passes through after validation.
	if got, err := resolveSince("2026-05-01", 0, now); err != nil || got != "2026-05-01" {
		t.Errorf("resolveSince(since) = %q, %v; want 2026-05-01", got, err)
	}

	// Both set is an error.
	if _, err := resolveSince("2026-05-01", 7, now); err == nil {
		t.Error("resolveSince with both --since and --days expected error, got nil")
	}

	// Negative days is an error.
	if _, err := resolveSince("", -1, now); err == nil {
		t.Error("resolveSince with negative days expected error, got nil")
	}

	// A bad --since value surfaces the parse error.
	if _, err := resolveSince("nope", 0, now); err == nil {
		t.Error("resolveSince with malformed --since expected error, got nil")
	}
}

func TestParseSort(t *testing.T) {
	cases := []struct {
		in        string
		wantField string
		wantDesc  bool
	}{
		{"", "date", true}, // default: newest first
		{"date", "date", false},
		{"-date", "date", true},
		{"amount", "amount", false},
		{"-amount", "amount", true},
		{"+amount", "amount", false},
		{"payee", "payee", false},
		{"-payee", "payee", true},
	}
	for _, c := range cases {
		field, desc, err := parseSort(c.in)
		if err != nil {
			t.Errorf("parseSort(%q) error: %v", c.in, err)
			continue
		}
		if field != c.wantField || desc != c.wantDesc {
			t.Errorf("parseSort(%q) = (%q, %t), want (%q, %t)", c.in, field, desc, c.wantField, c.wantDesc)
		}
	}
	for _, bad := range []string{"name", "-", "category", "Date"} {
		if _, _, err := parseSort(bad); err == nil {
			t.Errorf("parseSort(%q) expected error, got nil", bad)
		}
	}
}

func TestNewTransactionDTO(t *testing.T) {
	txn := &ynab.Transaction{
		ID:          "txn-1",
		Date:        ynab.Date(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)),
		AccountID:   "acct-1",
		AccountName: "Checking",
		PayeeName:   "Coffee Shop",
		Memo:        "latte",
		Amount:      -4500,
		Cleared:     ynab.ClearedStatusCleared,
		Approved:    true,
	}
	txn.CategoryID = types.NullString{Valid: true, String: "cat-1"}
	txn.CategoryName = types.NullString{Valid: true, String: "Dining Out"}

	dto := newTransactionDTO(txn)

	if dto.ID != "txn-1" || dto.Date != "2026-06-01" {
		t.Errorf("id/date mismatch: %+v", dto)
	}
	if dto.Amount != -4500 || dto.AmountDisplay != "-$4.50" {
		t.Errorf("amount mismatch: got %d / %q", dto.Amount, dto.AmountDisplay)
	}
	if dto.CategoryID != "cat-1" || dto.CategoryName != "Dining Out" {
		t.Errorf("category mismatch: %+v", dto)
	}
	if dto.Cleared != "cleared" || !dto.Approved {
		t.Errorf("cleared/approved mismatch: %+v", dto)
	}

	// An unset (invalid) category leaves the DTO fields empty so they omit from JSON.
	bare := &ynab.Transaction{ID: "txn-2", Date: ynab.Date(time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC))}
	bdto := newTransactionDTO(bare)
	if bdto.CategoryID != "" || bdto.CategoryName != "" || bdto.TransferAccountID != "" {
		t.Errorf("expected empty optional fields, got %+v", bdto)
	}
}

func TestMatchCategory(t *testing.T) {
	cats := []*ynab.Category{
		{ID: "g1", Name: "Groceries"},
		{ID: "g2", Name: "Gas"},
		{ID: "d1", Name: "Dining Out"},
	}

	// Exact id and exact name.
	if c, err := matchCategory(cats, "d1"); err != nil || c.ID != "d1" {
		t.Errorf("match by id: got %+v err %v", c, err)
	}
	if c, err := matchCategory(cats, "Dining Out"); err != nil || c.ID != "d1" {
		t.Errorf("match by name: got %+v err %v", c, err)
	}

	// Unique case-insensitive prefix.
	if c, err := matchCategory(cats, "din"); err != nil || c.ID != "d1" {
		t.Errorf("match by prefix: got %+v err %v", c, err)
	}

	// Ambiguous prefix.
	if _, err := matchCategory(cats, "g"); err == nil {
		t.Error("expected ambiguity error for prefix \"g\"")
	}

	// No match.
	if _, err := matchCategory(cats, "rent"); err == nil {
		t.Error("expected no-match error for \"rent\"")
	}
}

func TestIsYes(t *testing.T) {
	for _, s := range []string{"y", "Y", "yes", "YES", " yes "} {
		if !isYes(s) {
			t.Errorf("isYes(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"", "n", "no", "maybe"} {
		if isYes(s) {
			t.Errorf("isYes(%q) = true, want false", s)
		}
	}
}
