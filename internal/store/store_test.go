package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	types "github.com/kevinburke/go-types"
	ynab "github.com/kevinburke/ynab-go"
)

func i64(v int64) *int64 { return &v }
func i32(v int32) *int32 { return &v }
func boolp(v bool) *bool { return &v }

// samplePlan returns a budget export exercising the cases Replace must handle:
// deleted entities (excluded), categories with and without goals (NULL vs
// value), a transfer transaction (no payee/category), and a month with its own
// per-category amounts.
func samplePlan() *ynab.PlanDetail {
	return &ynab.PlanDetail{
		ID:   "budget-1",
		Name: "Test Budget",
		Accounts: []*ynab.Account{
			{ID: "acc-1", Name: "Checking", Type: "checking", OnBudget: true, Balance: 150000},
			{ID: "acc-2", Name: "Old", Type: "savings", Deleted: true},
		},
		CategoryGroups: []*ynab.CategoryGroup{
			{ID: "grp-1", Name: "Monthly Bills"},
			{ID: "grp-2", Name: "Gone", Deleted: true},
		},
		Categories: []*ynab.Category{
			{
				ID: "cat-1", CategoryGroupID: "grp-1", Name: "Rent", Budgeted: 100000, Activity: -100000, Balance: 0,
				GoalType:               types.NullString{Valid: true, String: "TB"},
				GoalTarget:             i64(100000),
				GoalPercentageComplete: i32(100),
				GoalUnderFunded:        i64(0), // on track: a meaningful 0, must be kept
				GoalCadence:            i32(1),
				GoalNeedsWholeAmount:   boolp(true),
			},
			// No goal, but YNAB echoes farcical zeros: the gate must NULL them all.
			{ID: "cat-2", CategoryGroupID: "grp-1", Name: "Fun", Budgeted: 5000, Activity: -2000, Balance: 3000,
				GoalTarget: i64(0), GoalUnderFunded: i64(0), GoalCadence: i32(0)},
			{ID: "cat-3", CategoryGroupID: "grp-1", Name: "Deleted", Deleted: true},
		},
		Payees: []*ynab.Payee{
			{ID: "pay-1", Name: "Landlord"},
			{ID: "pay-2", Name: "Closed", Deleted: true},
		},
		Transactions: []*ynab.Transaction{
			// Names are intentionally left blank, mirroring the full budget export
			// (which sends only ids); Replace must backfill them from the maps.
			{
				ID: "tx-1", Date: ynab.Date(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)),
				AccountID:  "acc-1",
				PayeeID:    types.NullString{Valid: true, String: "pay-1"},
				CategoryID: types.NullString{Valid: true, String: "cat-1"},
				Amount:     -100000, Cleared: ynab.ClearedStatusCleared, Approved: true,
			},
			// Transfer-style: no payee id, no category id -> NULLs.
			{
				ID: "tx-2", Date: ynab.Date(time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)),
				AccountID: "acc-1", Amount: -2000,
				Cleared: ynab.ClearedStatusUncleared,
			},
			{ID: "tx-3", AccountID: "acc-1", Deleted: true},
		},
		Months: []*ynab.MonthDetail{
			{
				Month: "2026-06-01", Income: 200000, Budgeted: 105000, Activity: -102000, ToBeBudget: 95000, AgeOfMoney: 30,
				Categories: []*ynab.Category{
					{ID: "cat-1", Budgeted: 100000, Activity: -100000, Balance: 0},
					{ID: "cat-2", Budgeted: 5000, Activity: -2000, Balance: 3000},
					{ID: "cat-x", Deleted: true},
				},
			},
			{Month: "2026-05-01", Deleted: true},
		},
	}
}

// A database left at an older schema version (e.g. one written before the goal
// columns existed) must be rebuilt on Open, not left with a stale table that
// would fail inserts. We simulate the old DB with a minimal categories table
// and user_version 0, then assert Open replaces it with the current schema.
func TestOpenRebuildsStaleSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")

	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := old.Exec(`CREATE TABLE categories (id TEXT PRIMARY KEY, name TEXT);
		INSERT INTO categories (id, name) VALUES ('stale', 'Old Row');`); err != nil {
		t.Fatalf("seed old schema: %v", err)
	}
	// user_version defaults to 0, i.e. older than schemaVersion.
	old.Close()

	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	// The new goal columns must exist (insert would fail otherwise)...
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('categories') WHERE name = 'goal_under_funded'`).Scan(&n); err != nil {
		t.Fatalf("table_info: %v", err)
	}
	if n != 1 {
		t.Errorf("goal_under_funded column present = %d, want 1 (schema not rebuilt)", n)
	}
	// ...and the stale row must be gone.
	if err := db.QueryRow(`SELECT COUNT(*) FROM categories`).Scan(&n); err != nil {
		t.Fatalf("count categories: %v", err)
	}
	if n != 0 {
		t.Errorf("stale rows after rebuild = %d, want 0", n)
	}

	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if version != schemaVersion {
		t.Errorf("user_version = %d, want %d", version, schemaVersion)
	}
}

func openTemp(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestReplaceCounts(t *testing.T) {
	db := openTemp(t)
	got, err := Replace(context.Background(), db, samplePlan(), 42, time.Now())
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
	want := Counts{Accounts: 1, CategoryGroups: 1, Categories: 2, Payees: 1, Transactions: 2, Months: 1, MonthCategories: 2}
	if got != want {
		t.Errorf("counts = %+v, want %+v", got, want)
	}
}

func TestReplaceGoalsAndNulls(t *testing.T) {
	db := openTemp(t)
	if _, err := Replace(context.Background(), db, samplePlan(), 42, time.Now()); err != nil {
		t.Fatalf("Replace: %v", err)
	}

	// A category with a goal stores its values, keeping a meaningful 0
	// (under_funded = on track) while echoed-but-absent fields stay NULL.
	var goalType sql.NullString
	var goalTarget, goalPct, underFunded, cadence, needsWhole sql.NullInt64
	if err := db.QueryRow(
		`SELECT goal_type, goal_target, goal_percentage_complete, goal_under_funded, goal_cadence, goal_needs_whole_amount
		 FROM categories WHERE id = 'cat-1'`).
		Scan(&goalType, &goalTarget, &goalPct, &underFunded, &cadence, &needsWhole); err != nil {
		t.Fatalf("query cat-1: %v", err)
	}
	if !goalType.Valid || goalType.String != "TB" || goalTarget.Int64 != 100000 || goalPct.Int64 != 100 {
		t.Errorf("cat-1 goals = (%v, %v, %v), want TB/100000/100", goalType, goalTarget, goalPct)
	}
	if !underFunded.Valid || underFunded.Int64 != 0 {
		t.Errorf("cat-1 goal_under_funded = %v, want a kept 0", underFunded)
	}
	if !cadence.Valid || cadence.Int64 != 1 || !needsWhole.Valid || needsWhole.Int64 != 1 {
		t.Errorf("cat-1 cadence/needs_whole = (%v, %v), want 1/1", cadence, needsWhole)
	}

	// cat-2 has no goal_type but YNAB echoed zeros for target/under_funded/
	// cadence; the gate must store every goal_* column as NULL.
	var t2, uf2, cad2 sql.NullInt64
	if err := db.QueryRow(
		`SELECT goal_type, goal_target, goal_under_funded, goal_cadence FROM categories WHERE id = 'cat-2'`).
		Scan(&goalType, &t2, &uf2, &cad2); err != nil {
		t.Fatalf("query cat-2: %v", err)
	}
	if goalType.Valid || t2.Valid || uf2.Valid || cad2.Valid {
		t.Errorf("cat-2 goal cols = (type %v, target %v, under_funded %v, cadence %v), want all NULL", goalType, t2, uf2, cad2)
	}

	// A transfer-style transaction with no payee/category stores NULLs.
	var payee, category sql.NullString
	if err := db.QueryRow(`SELECT payee_id, category_id FROM transactions WHERE id = 'tx-2'`).
		Scan(&payee, &category); err != nil {
		t.Fatalf("query tx-2: %v", err)
	}
	if payee.Valid || category.Valid {
		t.Errorf("tx-2 payee/category = (%v, %v), want both NULL", payee, category)
	}
}

// The full export sends only ids on transactions, so Replace backfills the
// account/payee/category names from the other tables. A transaction with no
// category (tx-2) leaves category_name NULL while still naming its account.
func TestReplaceBackfillsTransactionNames(t *testing.T) {
	db := openTemp(t)
	if _, err := Replace(context.Background(), db, samplePlan(), 0, time.Now()); err != nil {
		t.Fatalf("Replace: %v", err)
	}

	var account, payee string
	var category sql.NullString
	if err := db.QueryRow(`SELECT account_name, payee_name, category_name FROM transactions WHERE id = 'tx-1'`).
		Scan(&account, &payee, &category); err != nil {
		t.Fatalf("query tx-1: %v", err)
	}
	if account != "Checking" || payee != "Landlord" || !category.Valid || category.String != "Rent" {
		t.Errorf("tx-1 names = (%q, %q, %v), want Checking/Landlord/Rent", account, payee, category)
	}

	if err := db.QueryRow(`SELECT account_name, payee_name, category_name FROM transactions WHERE id = 'tx-2'`).
		Scan(&account, &payee, &category); err != nil {
		t.Fatalf("query tx-2: %v", err)
	}
	if account != "Checking" || payee != "" || category.Valid {
		t.Errorf("tx-2 names = (%q, %q, %v), want Checking/empty/NULL", account, payee, category)
	}
}

// A category with a goal but a 0 (or absent) target stores NULL, not 0, so an
// agent never reads a meaningless "$0 goal" — while goal_type is preserved so
// it still knows a goal of some kind exists. This mirrors YNAB returning
// goal_target: 0 for cadence-based NEED goals and for unset targets.
func TestReplaceZeroGoalTargetIsNull(t *testing.T) {
	plan := &ynab.PlanDetail{
		ID: "b", Name: "b",
		Categories: []*ynab.Category{
			{ID: "need-0", Name: "Cellphone", GoalType: types.NullString{Valid: true, String: "NEED"}, GoalTarget: i64(0)},
			{ID: "no-target", Name: "Misc"}, // GoalTarget nil
			{ID: "real", Name: "SoFi", GoalType: types.NullString{Valid: true, String: "NEED"}, GoalTarget: i64(1292000)},
		},
	}
	db := openTemp(t)
	if _, err := Replace(context.Background(), db, plan, 0, time.Now()); err != nil {
		t.Fatalf("Replace: %v", err)
	}

	var goalType sql.NullString
	var target sql.NullInt64
	if err := db.QueryRow(`SELECT goal_type, goal_target FROM categories WHERE id = 'need-0'`).Scan(&goalType, &target); err != nil {
		t.Fatalf("query need-0: %v", err)
	}
	if !goalType.Valid || goalType.String != "NEED" {
		t.Errorf("need-0 goal_type = %v, want NEED preserved", goalType)
	}
	if target.Valid {
		t.Errorf("need-0 goal_target = %d, want NULL", target.Int64)
	}

	if err := db.QueryRow(`SELECT goal_target FROM categories WHERE id = 'no-target'`).Scan(&target); err != nil {
		t.Fatalf("query no-target: %v", err)
	}
	if target.Valid {
		t.Errorf("no-target goal_target = %d, want NULL", target.Int64)
	}

	if err := db.QueryRow(`SELECT goal_target FROM categories WHERE id = 'real'`).Scan(&target); err != nil {
		t.Fatalf("query real: %v", err)
	}
	if !target.Valid || target.Int64 != 1292000 {
		t.Errorf("real goal_target = %v, want 1292000", target)
	}
}

func TestReplaceMeta(t *testing.T) {
	db := openTemp(t)
	syncedAt := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	if _, err := Replace(context.Background(), db, samplePlan(), 42, syncedAt); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	var id, name, last string
	var knowledge int64
	if err := db.QueryRow(`SELECT budget_id, budget_name, last_synced_at, server_knowledge FROM sync_meta`).
		Scan(&id, &name, &last, &knowledge); err != nil {
		t.Fatalf("query sync_meta: %v", err)
	}
	if id != "budget-1" || name != "Test Budget" || knowledge != 42 || last != "2026-06-15T12:00:00Z" {
		t.Errorf("sync_meta = (%q, %q, %q, %d), unexpected", id, name, last, knowledge)
	}
}

// Replacing twice must yield the same state, not duplicate rows or stale meta.
func TestReplaceIsIdempotent(t *testing.T) {
	db := openTemp(t)
	ctx := context.Background()
	if _, err := Replace(ctx, db, samplePlan(), 1, time.Now()); err != nil {
		t.Fatalf("first Replace: %v", err)
	}
	if _, err := Replace(ctx, db, samplePlan(), 2, time.Now()); err != nil {
		t.Fatalf("second Replace: %v", err)
	}
	for _, tbl := range []struct {
		name string
		want int
	}{
		{"transactions", 2}, {"categories", 2}, {"sync_meta", 1}, {"month_categories", 2},
	} {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + tbl.name).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", tbl.name, err)
		}
		if n != tbl.want {
			t.Errorf("%s rows = %d, want %d", tbl.name, n, tbl.want)
		}
	}
}
