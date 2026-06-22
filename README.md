# ynab

A fast, scriptable command-line interface for [You Need A Budget (YNAB)](https://www.ynab.com).

`ynab` lets you read budgets, accounts, categories, and months, and manage
transactions (list, add, edit, approve, delete, transfer) directly from your
terminal. Every command can emit JSON, so it works equally well for quick
manual checks and for driving from scripts or LLM agents.

## Features

- Read budgets, accounts, categories, and month summaries.
- Full transaction management: list, add, edit, approve, delete, and transfer.
- Rich `tx list` querying: filter by account, category, payee, date window, and
  approval state, then sort and limit the results.
- Name resolution for accounts and categories: pass an id, an exact name, or a
  unique name prefix.
- Human-friendly tables by default, clean JSON on demand (`--output json`).
- Amounts handled as YNAB milliunits with currency-aware formatting.
- `sync` the whole budget into a local SQLite database to query with plain SQL.

## Installation

Requires Go 1.25 or newer.

```sh
go install github.com/linell/ynab-cli/cmd/ynab@latest
```

This installs the `ynab` binary into `$(go env GOPATH)/bin`. Make sure that
directory is on your `PATH`.

To build from a local checkout:

```sh
git clone https://github.com/linell/ynab-cli
cd ynab-cli
go install ./cmd/ynab
```

## Authentication

`ynab` reads a personal access token from the `YNAB_TOKEN` environment variable.
Create a token at https://app.ynab.com/settings/developer, then export it:

```sh
export YNAB_TOKEN="your-token-here"
```

The token is read from the environment only and is never written to disk.

## Choosing a budget

Most commands operate on a single budget. The budget is resolved in this order:

1. The `--budget` flag (a budget id, `last-used`, or `default`).
2. The default budget saved in config.
3. `last-used`, the budget you most recently opened in YNAB.

List your budgets and set a persistent default:

```sh
ynab budgets
ynab budgets use "My Budget"
```

## Output formats

Commands render aligned tables by default. Pass `--output json` (or `-o json`)
for machine-readable output. Monetary values appear in JSON as integer
milliunits (1000 = 1.00) alongside a preformatted display string.

```sh
ynab accounts
ynab accounts -o json
```

## Usage

### Budgets, accounts, categories, months

```sh
ynab budgets                      # list budgets
ynab accounts                     # list accounts
ynab accounts "Checking"          # show one account (by id, name, or prefix)
ynab accounts --all               # include closed accounts
ynab categories                   # list category groups with balances
ynab categories --hidden          # include hidden categories
ynab months                       # list month summaries
ynab months current               # show the current month's detail
ynab months 2026-06               # show a specific month
```

### Listing transactions

```sh
ynab tx list                                  # newest first
ynab tx list --days 7                          # last 7 days
ynab tx list --since 2026-06-01                # on or after a date
ynab tx list --account "Checking"              # one account
ynab tx list --category "Eating Out"           # one category
ynab tx list --payee doordash                  # payee substring match
ynab tx list --unapproved                      # transactions awaiting review
ynab tx list --approved                        # reviewed transactions
ynab tx list --sort amount --limit 5           # five largest outflows
ynab tx list --sort -amount                    # largest inflows first
ynab tx list --days 30 --unapproved -o json    # review queue, as JSON
```

Filters combine. `--sort` accepts `date`, `amount`, or `payee`, with a leading
`-` for descending order (the default is newest first). `--since` and `--days`
are mutually exclusive, as are `--approved` and `--unapproved`.

### Adding a transaction

Amounts are entered as plain decimals; outflows are negative. The CLI accepts
forms like `-25.00`, `25`, and `$1,234.56`.

```sh
ynab tx add --account "Checking" --amount -25.00 --payee "Coffee Shop" \
  --category "Eating Out" --memo "latte" --cleared cleared --approve
```

`--account` and `--amount` are required. `--date` defaults to today and does not
accept future dates. `--cleared` accepts `cleared`, `uncleared`, or
`reconciled`.

### Editing a transaction

Pass only the fields you want to change; everything else is preserved.

```sh
ynab tx edit <id> --amount -30.00 --category "Groceries" --memo "weekly shop"
ynab tx edit <id> --approve=false          # unapprove
```

### Approving transactions

Approving records that you have reviewed a transaction and confirmed its payee
and category. New and imported transactions start unapproved.

```sh
ynab tx approve <id> [<id> ...]
```

Each id is updated independently, so a failure on one does not abort the rest.
Transactions that are already approved are left untouched.

### Deleting a transaction

```sh
ynab tx rm <id>          # prompts for confirmation
ynab tx rm <id> --yes    # skip the prompt
```

### Transferring between accounts

```sh
ynab tx transfer --from "Checking" --to "Savings" --amount 100.00
```

Money moves out of the `--from` account and into the `--to` account. `--date`
defaults to today.

## Scripting and agents

Every command supports `-o json` with a stable, snake_case schema, which makes
`ynab` convenient to drive programmatically. A typical review loop:

```sh
# See what needs review.
ynab tx list --unapproved --days 7 -o json

# Fix categorization where needed.
ynab tx edit <id> --category "Groceries"

# Approve the reviewed transactions.
ynab tx approve <id> <id> <id>
```

## Local database (`ynab sync`)

For analysis that is easier to express as a query than as a script, `ynab sync`
downloads the entire budget and writes it to a local SQLite database:

```sh
ynab sync                 # rebuild the local cache
ynab sync -o json         # same, with machine-readable counts and the db path
```

The database is **replaced wholesale on every sync**, so after a successful run
it is an exact, self-consistent snapshot of the budget — no incremental merge,
no drift. It lives next to your config (e.g. `~/.config/ynab/cache.db` on Linux,
`~/Library/Application Support/ynab/cache.db` on macOS); the path is printed on
completion.

Point any SQLite tool at it and query:

```sh
sqlite3 ~/.config/ynab/cache.db \
  "SELECT name, balance FROM accounts WHERE closed = 0 ORDER BY balance DESC"
```

All monetary columns are integer **milliunits** (1000 = 1.00), so aggregates are
exact integer math; divide by 1000 to display. The schema is intentionally flat:

| Table | Rows |
| --- | --- |
| `accounts` | id, name, type, on_budget, closed, balance, cleared_balance, uncleared_balance, note |
| `category_groups` | id, name, hidden |
| `categories` | id, category_group_id, name, hidden, budgeted, activity, balance, note, and the goal columns below |
| `payees` | id, name, transfer_account_id |
| `transactions` | id, date, account_id, account_name, payee_id, payee_name, category_id, category_name, memo, amount, cleared, approved, transfer_account_id |
| `months` | month, income, budgeted, activity, to_be_budgeted, age_of_money, note |
| `month_categories` | month, category_id, budgeted, activity, balance — per-month assigned/spent/available |
| `sync_meta` | budget_id, budget_name, last_synced_at (UTC, RFC3339), server_knowledge |

Booleans are stored as `0`/`1`. Deleted entities are omitted entirely. Read
`sync_meta.last_synced_at` to judge freshness and re-sync when the snapshot is
too old for the decision at hand.

### Goal columns on `categories`

The full goal set is captured: `goal_type`, `goal_target`, `goal_target_date`,
`goal_creation_month`, `goal_snoozed_at`, `goal_percentage_complete`,
`goal_months_to_budget`, `goal_under_funded`, `goal_overall_funded`,
`goal_overall_left`, `goal_needs_whole_amount`, `goal_day`, `goal_cadence`, and
`goal_cadence_frequency` (milliunit amounts as integers; see the YNAB API spec
for cadence/day codes).

`goal_type` is the authoritative "has a goal" indicator — filter on
`goal_type IS NOT NULL`. **When a category has no goal, every `goal_*` column is
`NULL`**, because YNAB echoes meaningless zeros on goal-less categories and a
stored `0` would read as a real value to an agent. Within a goal, values are
kept faithfully — including a meaningful `0` such as `goal_under_funded = 0`
("on track") — with one exception: `goal_target = 0` is normalized to `NULL`,
since a `$0` target is never real (YNAB reports it for some cadence-based NEED
goals whose amount is instead reflected in `goal_under_funded` /
`goal_overall_left`).

> The database is a cache, not a source of truth: it reflects the budget only as
> of the last `sync`, and writes (`tx add`, `tx edit`, …) do **not** update it.
> Run `sync` again to see their effect.

### Query cookbook

A few conventions make the difference between a correct query and a quietly wrong
one. Keep these in mind (they are deliberately *not* baked into views, so you stay
in control of every analytical choice):

- **`activity` is signed**: outflows are negative, inflows positive. Spending is
  `-activity`.
- **Filter `hidden = 0`** on `categories` to exclude archived categories from
  totals and averages.
- **The "current" month is partial, and future months may exist** (YNAB returns
  months you have already budgeted ahead into). The current month is the month of
  the last sync — `(SELECT strftime('%Y-%m-01', last_synced_at) FROM sync_meta)` —
  so exclude it (and anything later) when averaging completed months. Do **not**
  use `MAX(month)`; that can be a future month.
- Amounts are **milliunits**; divide by `1000.0` to display.

Spending by category in the most recent completed month:

```sql
SELECT c.name, -mc.activity / 1000.0 AS spent
FROM month_categories mc
JOIN categories c ON c.id = mc.category_id
WHERE c.hidden = 0
  AND mc.month = (
    SELECT MAX(month) FROM months
    WHERE month < (SELECT strftime('%Y-%m-01', last_synced_at) FROM sync_meta)
  )
  AND mc.activity <> 0
ORDER BY spent DESC;
```

Average monthly spend per category over completed months only (this is how the
YNAB app's "average" is derived — there is no API field for it):

```sql
SELECT c.name,
       COUNT(*)              AS months_counted,
       -AVG(mc.activity) / 1000.0 AS avg_spent
FROM month_categories mc
JOIN categories c ON c.id = mc.category_id
WHERE c.hidden = 0
  AND mc.month < (SELECT strftime('%Y-%m-01', last_synced_at) FROM sync_meta)
  AND mc.activity <> 0          -- drop months with no spending; omit to include them
GROUP BY mc.category_id
ORDER BY avg_spent DESC;
```

This month: assigned vs. spent vs. available, for active categories:

```sql
SELECT c.name,
       mc.budgeted / 1000.0  AS assigned,
       -mc.activity / 1000.0 AS spent,
       mc.balance / 1000.0   AS available
FROM month_categories mc
JOIN categories c ON c.id = mc.category_id
WHERE c.hidden = 0
  AND mc.month = (SELECT strftime('%Y-%m-01', last_synced_at) FROM sync_meta)
ORDER BY available;
```

Top payees by total outflow in the last 90 days. Transfers between your own
accounts are excluded (`transfer_account_id IS NULL`) so account-to-account moves
don't masquerade as spending:

```sql
SELECT payee_name, -SUM(amount) / 1000.0 AS outflow
FROM transactions
WHERE amount < 0
  AND transfer_account_id IS NULL
  AND date >= date((SELECT last_synced_at FROM sync_meta), '-90 days')
GROUP BY payee_name
ORDER BY outflow DESC
LIMIT 10;
```

`account_name`, `payee_name`, and `category_name` are populated on every
transaction (the sync resolves them from ids), so you can read or group by them
directly without joining `accounts`/`payees`/`categories`. `payee_name` and
`category_name` are empty/`NULL` only when the transaction genuinely has none
(e.g. transfers have no category).

## Configuration

Non-secret preferences (default budget and output format) are stored in your
user config directory, for example `~/.config/ynab/config.json` on Linux or
`~/Library/Application Support/ynab/config.json` on macOS. The directory is
created on first write. The access token is never stored here. The `ynab sync`
database (`cache.db`) lives in the same directory.

## Development

```sh
go build ./...
go vet ./...
go test ./...
gofmt -l .
```

## License

Released under the MIT License.
