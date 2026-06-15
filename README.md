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

## Configuration

Non-secret preferences (default budget and output format) are stored in your
user config directory, for example `~/.config/ynab/config.json` on Linux or
`~/Library/Application Support/ynab/config.json` on macOS. The directory is
created on first write. The access token is never stored here.

## Development

```sh
go build ./...
go vet ./...
go test ./...
gofmt -l .
```

## License

Released under the MIT License.
