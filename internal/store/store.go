// Package store persists a YNAB budget export into a local SQLite database so
// that callers (notably LLM agents) can answer questions with SQL instead of
// re-deriving them from the API.
//
// The cache is rebuilt wholesale on every sync: Replace clears every table and
// re-inserts the current, non-deleted state of the budget inside a single
// transaction. This keeps the model trivially correct — the cache is always an
// atomic snapshot and can never drift — at the cost of re-downloading the full
// budget each time. Amounts are stored as integer milliunits (YNAB's canonical
// unit: 1000 = 1.00), so callers do exact integer math and format for display
// themselves.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	types "github.com/kevinburke/go-types"
	ynab "github.com/kevinburke/ynab-go"

	// Register the pure-Go SQLite driver under the name "sqlite". It is CGO-free
	// so the CLI keeps cross-compiling without a C toolchain.
	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS sync_meta (
	budget_id        TEXT NOT NULL,
	budget_name      TEXT NOT NULL,
	last_synced_at   TEXT NOT NULL,  -- RFC3339, UTC
	server_knowledge INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS accounts (
	id                TEXT PRIMARY KEY,
	name              TEXT NOT NULL,
	type              TEXT NOT NULL,
	on_budget         INTEGER NOT NULL,
	closed            INTEGER NOT NULL,
	balance           INTEGER NOT NULL,
	cleared_balance   INTEGER NOT NULL,
	uncleared_balance INTEGER NOT NULL,
	note              TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS category_groups (
	id     TEXT PRIMARY KEY,
	name   TEXT NOT NULL,
	hidden INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS categories (
	id                       TEXT PRIMARY KEY,
	category_group_id        TEXT NOT NULL,
	name                     TEXT NOT NULL,
	hidden                   INTEGER NOT NULL,
	budgeted                 INTEGER NOT NULL,
	activity                 INTEGER NOT NULL,
	balance                  INTEGER NOT NULL,
	note                     TEXT NOT NULL DEFAULT '',
	-- Goal fields. All are NULL unless the category actually has a goal
	-- (goal_type is set); YNAB echoes farcical zeros on goal-less categories,
	-- so goal_type gates the whole set. See the spec-derived rules in Replace.
	goal_type                TEXT,     -- TB, TBD, MF, NEED, DEBT, or NULL
	goal_target              INTEGER,  -- milliunits; NULL when unset (incl. echoed 0)
	goal_target_date         TEXT,     -- YYYY-MM-DD, or NULL
	goal_creation_month      TEXT,     -- YYYY-MM-DD, or NULL
	goal_snoozed_at          TEXT,     -- date-time, or NULL
	goal_percentage_complete INTEGER,  -- 0-100, or NULL
	goal_months_to_budget    INTEGER,  -- months left in the current goal period
	goal_under_funded        INTEGER,  -- milliunits still needed this month (0 = on track)
	goal_overall_funded      INTEGER,  -- milliunits funded toward the goal this period
	goal_overall_left        INTEGER,  -- milliunits still needed to complete the goal
	goal_needs_whole_amount  INTEGER,  -- NEED goals: 1=Set Aside, 0=Refill; else NULL
	goal_day                 INTEGER,  -- due-date day offset (cadence-dependent)
	goal_cadence             INTEGER,  -- 0-14; 0=None, 1=Monthly, 2=Weekly, 13=Yearly, ...
	goal_cadence_frequency   INTEGER   -- multiplier for cadence 0/1/2/13
);

CREATE TABLE IF NOT EXISTS payees (
	id                  TEXT PRIMARY KEY,
	name                TEXT NOT NULL,
	transfer_account_id TEXT
);

CREATE TABLE IF NOT EXISTS transactions (
	id                  TEXT PRIMARY KEY,
	date                TEXT NOT NULL,  -- YYYY-MM-DD
	account_id          TEXT NOT NULL,
	account_name        TEXT NOT NULL,
	payee_id            TEXT,
	payee_name          TEXT NOT NULL DEFAULT '',
	category_id         TEXT,
	category_name       TEXT,
	memo                TEXT NOT NULL DEFAULT '',
	amount              INTEGER NOT NULL,
	cleared             TEXT NOT NULL,
	approved            INTEGER NOT NULL,
	transfer_account_id TEXT
);
CREATE INDEX IF NOT EXISTS idx_transactions_date ON transactions(date);
CREATE INDEX IF NOT EXISTS idx_transactions_account ON transactions(account_id);
CREATE INDEX IF NOT EXISTS idx_transactions_category ON transactions(category_id);

CREATE TABLE IF NOT EXISTS months (
	month          TEXT PRIMARY KEY,  -- YYYY-MM-01
	income         INTEGER NOT NULL,
	budgeted       INTEGER NOT NULL,
	activity       INTEGER NOT NULL,
	to_be_budgeted INTEGER NOT NULL,
	age_of_money   INTEGER NOT NULL,
	note           TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS month_categories (
	month       TEXT NOT NULL,
	category_id TEXT NOT NULL,
	budgeted    INTEGER NOT NULL,
	activity    INTEGER NOT NULL,
	balance     INTEGER NOT NULL,
	PRIMARY KEY (month, category_id)
);
`

// schemaVersion is bumped whenever the schema (tables, columns, or any future
// views) changes. Open compares it against the database's PRAGMA user_version
// and rebuilds from scratch on a mismatch — see migrate.
const schemaVersion = 1

// tables lists every data table in dependency-free order; Replace clears them
// all before repopulating. sync_meta is included so a re-sync of a different
// budget never leaves a stale row behind. migrate also uses it to drop the old
// schema on a version change.
var tables = []string{
	"sync_meta",
	"accounts",
	"category_groups",
	"categories",
	"payees",
	"transactions",
	"months",
	"month_categories",
}

// Counts reports how many rows of each kind were written by a Replace.
type Counts struct {
	Accounts        int
	CategoryGroups  int
	Categories      int
	Payees          int
	Transactions    int
	Months          int
	MonthCategories int
}

// Open opens (creating if necessary) the SQLite cache at path, ensures its
// parent directory exists, applies the schema, and enables WAL so a reader can
// query while a sync writes. The returned *sql.DB is owned by the caller.
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// migrate brings the database to schemaVersion. Because the database is a
// disposable cache that the next sync fully repopulates, any version mismatch
// is handled by dropping every object and recreating the current schema rather
// than by incremental ALTERs. This sidesteps the two traps of an
// IF-NOT-EXISTS-only scheme: new columns never being added to an existing table
// (which would break inserts), and any future views fossilizing at their
// original definition. A brand-new database reports user_version 0 and takes
// the same path.
func migrate(db *sql.DB) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == schemaVersion {
		return nil
	}
	for _, t := range tables {
		if _, err := db.Exec("DROP TABLE IF EXISTS " + t); err != nil {
			return fmt.Errorf("dropping %s: %w", t, err)
		}
	}
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	// user_version takes a literal, not a bound parameter; schemaVersion is a
	// trusted in-process constant so formatting it in is safe.
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
		return err
	}
	return nil
}

// Replace atomically rebuilds the cache from a full budget export. It clears
// every table and inserts the current, non-deleted state, then records sync
// metadata. On any error the transaction rolls back, leaving the prior snapshot
// intact.
func Replace(ctx context.Context, db *sql.DB, p *ynab.PlanDetail, serverKnowledge int64, syncedAt time.Time) (Counts, error) {
	var c Counts
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return c, err
	}
	defer tx.Rollback() // no-op after a successful Commit

	for _, t := range tables {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+t); err != nil {
			return c, fmt.Errorf("clearing %s: %w", t, err)
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO sync_meta (budget_id, budget_name, last_synced_at, server_knowledge) VALUES (?, ?, ?, ?)`,
		p.ID, p.Name, syncedAt.UTC().Format(time.RFC3339), serverKnowledge,
	); err != nil {
		return c, fmt.Errorf("writing sync_meta: %w", err)
	}

	for _, a := range p.Accounts {
		if a.Deleted {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO accounts (id, name, type, on_budget, closed, balance, cleared_balance, uncleared_balance, note)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ID, a.Name, a.Type, b2i(a.OnBudget), b2i(a.Closed), a.Balance, a.ClearedBalance, a.UnclearedBalance, a.Note,
		); err != nil {
			return c, fmt.Errorf("account %s: %w", a.ID, err)
		}
		c.Accounts++
	}

	for _, g := range p.CategoryGroups {
		if g.Deleted {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO category_groups (id, name, hidden) VALUES (?, ?, ?)`,
			g.ID, g.Name, b2i(g.Hidden),
		); err != nil {
			return c, fmt.Errorf("category group %s: %w", g.ID, err)
		}
		c.CategoryGroups++
	}

	for _, cat := range p.Categories {
		if cat.Deleted {
			continue
		}
		g := goalColumns(cat)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO categories (
				id, category_group_id, name, hidden, budgeted, activity, balance, note,
				goal_type, goal_target, goal_target_date, goal_creation_month, goal_snoozed_at,
				goal_percentage_complete, goal_months_to_budget, goal_under_funded,
				goal_overall_funded, goal_overall_left, goal_needs_whole_amount,
				goal_day, goal_cadence, goal_cadence_frequency)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?,  ?, ?, ?, ?, ?,  ?, ?, ?,  ?, ?, ?,  ?, ?, ?)`,
			cat.ID, cat.CategoryGroupID, cat.Name, b2i(cat.Hidden), cat.Budgeted, cat.Activity, cat.Balance, cat.Note,
			g.gtype, g.target, g.targetDate, g.creationMonth, g.snoozedAt,
			g.pct, g.monthsToBudget, g.underFunded,
			g.overallFunded, g.overallLeft, g.needsWholeAmount,
			g.day, g.cadence, g.cadenceFreq,
		); err != nil {
			return c, fmt.Errorf("category %s: %w", cat.ID, err)
		}
		c.Categories++
	}

	for _, py := range p.Payees {
		if py.Deleted {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO payees (id, name, transfer_account_id) VALUES (?, ?, ?)`,
			py.ID, py.Name, nullStr(py.TransferAccountID),
		); err != nil {
			return c, fmt.Errorf("payee %s: %w", py.ID, err)
		}
		c.Payees++
	}

	// The full budget export carries only ids on transactions, leaving the
	// denormalized name fields blank (unlike the /transactions list endpoint).
	// Resolve them here from id->name maps so transactions.{account,payee,
	// category}_name are usable without a join. Deleted entities are included so
	// a transaction referencing a since-deleted payee or category still names it.
	accountName := make(map[string]string, len(p.Accounts))
	for _, a := range p.Accounts {
		accountName[a.ID] = a.Name
	}
	payeeName := make(map[string]string, len(p.Payees))
	for _, py := range p.Payees {
		payeeName[py.ID] = py.Name
	}
	categoryName := make(map[string]string, len(p.Categories))
	for _, cat := range p.Categories {
		categoryName[cat.ID] = cat.Name
	}

	for _, t := range p.Transactions {
		if t.Deleted {
			continue
		}
		pname := ""
		if t.PayeeID.Valid {
			pname = payeeName[t.PayeeID.String]
		}
		var cname any // NULL when the transaction has no category (e.g. transfers)
		if t.CategoryID.Valid {
			cname = categoryName[t.CategoryID.String]
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO transactions (id, date, account_id, account_name, payee_id, payee_name, category_id, category_name, memo, amount, cleared, approved, transfer_account_id)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			t.ID, t.Date.String(), t.AccountID, accountName[t.AccountID], nullStr(t.PayeeID), pname,
			nullStr(t.CategoryID), cname, t.Memo, t.Amount, string(t.Cleared), b2i(t.Approved), nullStr(t.TransferAccountID),
		); err != nil {
			return c, fmt.Errorf("transaction %s: %w", t.ID, err)
		}
		c.Transactions++
	}

	for _, m := range p.Months {
		if m.Deleted {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO months (month, income, budgeted, activity, to_be_budgeted, age_of_money, note)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			m.Month, m.Income, m.Budgeted, m.Activity, m.ToBeBudget, m.AgeOfMoney, m.Note,
		); err != nil {
			return c, fmt.Errorf("month %s: %w", m.Month, err)
		}
		c.Months++
		for _, mc := range m.Categories {
			if mc.Deleted {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO month_categories (month, category_id, budgeted, activity, balance)
				 VALUES (?, ?, ?, ?, ?)`,
				m.Month, mc.ID, mc.Budgeted, mc.Activity, mc.Balance,
			); err != nil {
				return c, fmt.Errorf("month %s category %s: %w", m.Month, mc.ID, err)
			}
			c.MonthCategories++
		}
	}

	if err := tx.Commit(); err != nil {
		return c, err
	}
	return c, nil
}

// b2i maps a bool to SQLite's 0/1 integer convention so callers can write
// natural predicates like "WHERE on_budget = 1".
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// nullStr yields the string for a valid NullString and nil otherwise, so absent
// values store as SQL NULL rather than an empty string.
func nullStr(ns types.NullString) any {
	if ns.Valid {
		return ns.String
	}
	return nil
}

// goalRow holds the goal_* column values for one category, already normalized
// to `any` so they bind as either a concrete value or SQL NULL.
type goalRow struct {
	gtype, target, targetDate, creationMonth, snoozedAt any
	pct, monthsToBudget, underFunded                    any
	overallFunded, overallLeft, needsWholeAmount        any
	day, cadence, cadenceFreq                           any
}

// goalColumns derives a category's goal_* values under the spec's rule that
// these fields only describe a goal that exists. When goal_type is null the
// category has no goal, so every column is forced to NULL rather than trusting
// the zeros YNAB echoes on goal-less categories. Within a goal, values are kept
// faithfully (a 0 under-funded means "on track"), except goal_target, where a
// 0 is never a real target and so is also nulled.
func goalColumns(cat *ynab.Category) goalRow {
	if !cat.GoalType.Valid {
		return goalRow{}
	}
	return goalRow{
		gtype:            cat.GoalType.String,
		target:           goalTarget(cat.GoalTarget),
		targetDate:       nullStr(cat.GoalTargetDate),
		creationMonth:    nullStr(cat.GoalCreationMonth),
		snoozedAt:        nullStr(cat.GoalSnoozedAt),
		pct:              nullI32(cat.GoalPercentageComplete),
		monthsToBudget:   nullI32(cat.GoalMonthsToBudget),
		underFunded:      nullI64(cat.GoalUnderFunded),
		overallFunded:    nullI64(cat.GoalOverallFunded),
		overallLeft:      nullI64(cat.GoalOverallLeft),
		needsWholeAmount: nullBool(cat.GoalNeedsWholeAmount),
		day:              nullI32(cat.GoalDay),
		cadence:          nullI32(cat.GoalCadence),
		cadenceFreq:      nullI32(cat.GoalCadenceFrequency),
	}
}

// goalTarget stores a category's goal target, treating both a missing value and
// a literal 0 as SQL NULL. YNAB returns goal_target: 0 for categories with no
// target set (and for some cadence-based NEED goals whose amount is carried in
// other goal_* fields), and a $0 target is never meaningful — so NULL keeps an
// agent from reading "a goal of zero was set" into the data.
func goalTarget(p *int64) any {
	if p == nil || *p == 0 {
		return nil
	}
	return *p
}

// nullI64 binds a *int64 faithfully: nil becomes SQL NULL, a present value
// (including 0, which is meaningful for funding amounts) is kept.
func nullI64(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// nullBool binds a *bool as SQLite's 0/1, or NULL when absent.
func nullBool(p *bool) any {
	if p == nil {
		return nil
	}
	return b2i(*p)
}

func nullI32(p *int32) any {
	if p == nil {
		return nil
	}
	return int64(*p)
}
