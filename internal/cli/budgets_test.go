package cli

import (
	"testing"

	ynab "github.com/kevinburke/ynab-go"
)

func TestSortedPlans(t *testing.T) {
	in := []*ynab.Plan{
		{ID: "old", LastModifiedOn: "2026-01-01T00:00:00Z"},
		{ID: "new", LastModifiedOn: "2026-06-01T00:00:00Z"},
		{ID: "mid", LastModifiedOn: "2026-03-01T00:00:00Z"},
	}
	got := sortedPlans(in)

	wantOrder := []string{"new", "mid", "old"}
	for i, want := range wantOrder {
		if got[i].ID != want {
			t.Errorf("sortedPlans()[%d] = %q, want %q", i, got[i].ID, want)
		}
	}

	// The input slice must not be reordered (sortedPlans copies before sorting).
	if in[0].ID != "old" {
		t.Errorf("sortedPlans mutated its input: in[0] = %q, want %q", in[0].ID, "old")
	}
}
