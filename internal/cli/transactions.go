package cli

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	types "github.com/kevinburke/go-types"
	ynab "github.com/kevinburke/ynab-go"
	"github.com/spf13/cobra"

	"github.com/linell/ynab-cli/internal/client"
	"github.com/linell/ynab-cli/internal/output"
)

var txCmd = &cobra.Command{
	Use:     "tx",
	Aliases: []string{"transactions", "transaction", "txn"},
	Short:   "List, add, edit, remove, and transfer transactions",
}

// --- tx list -----------------------------------------------------------------

var (
	flagTxListAccount    string
	flagTxListSince      string
	flagTxListDays       int
	flagTxListCategory   string
	flagTxListPayee      string
	flagTxListLimit      int
	flagTxListUnapproved bool
	flagTxListApproved   bool
	flagTxListSort       string
)

var txListCmd = &cobra.Command{
	Use:   "list",
	Short: "List transactions, newest first",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}
		if flagTxListApproved && flagTxListUnapproved {
			return fmt.Errorf("use either --approved or --unapproved, not both")
		}
		sortField, sortDesc, err := parseSort(flagTxListSort)
		if err != nil {
			return err
		}

		data := url.Values{}
		since, err := resolveSince(flagTxListSince, flagTxListDays, time.Now())
		if err != nil {
			return err
		}
		if since != "" {
			data.Set("since_date", since)
		}

		// When filtering by account we ask the API for just that account's
		// transactions; the category filter is applied client-side so we keep a
		// single, consistent Transaction shape (the category endpoint returns
		// hybrid/split rows).
		var txns []*ynab.Transaction
		if flagTxListAccount != "" {
			acct, err := resolveAccount(a, flagTxListAccount)
			if err != nil {
				return err
			}
			resp, err := a.Plan().AccountTransactions(client.Context(), acct.ID, data)
			if err != nil {
				return err
			}
			txns = resp.Data.Transactions
		} else {
			resp, err := a.Plan().Transactions(client.Context(), data)
			if err != nil {
				return err
			}
			txns = resp.Data.Transactions
		}

		var categoryID string
		if flagTxListCategory != "" {
			cat, err := resolveCategory(a, flagTxListCategory)
			if err != nil {
				return err
			}
			categoryID = cat.ID
		}

		payeeFilter := strings.ToLower(flagTxListPayee)
		dtos := []transactionDTO{}
		for _, t := range txns {
			if t.Deleted {
				continue
			}
			if flagTxListUnapproved && t.Approved {
				continue
			}
			if flagTxListApproved && !t.Approved {
				continue
			}
			if payeeFilter != "" && !strings.Contains(strings.ToLower(t.PayeeName), payeeFilter) {
				continue
			}
			if categoryID != "" && !(t.CategoryID.Valid && t.CategoryID.String == categoryID) {
				continue
			}
			dtos = append(dtos, newTransactionDTO(t))
		}

		// Sort per --sort (default newest first). Swapping the operands for
		// descending keeps the comparison a strict less, so equal keys retain
		// the API's order under the stable sort.
		sort.SliceStable(dtos, func(i, j int) bool {
			x, y := dtos[i], dtos[j]
			if sortDesc {
				x, y = y, x
			}
			switch sortField {
			case "amount":
				return x.Amount < y.Amount
			case "payee":
				return strings.ToLower(x.PayeeName) < strings.ToLower(y.PayeeName)
			default: // date
				return x.Date < y.Date
			}
		})
		if flagTxListLimit > 0 && len(dtos) > flagTxListLimit {
			dtos = dtos[:flagTxListLimit]
		}

		if a.Render.Format == output.FormatJSON {
			return a.Render.JSON(dtos)
		}
		rows := make([][]string, len(dtos))
		for i, d := range dtos {
			rows[i] = []string{d.Date, d.AccountName, d.PayeeName, d.CategoryName, d.AmountDisplay, d.ID}
		}
		return a.Render.Table(
			[]string{"DATE", "ACCOUNT", "PAYEE", "CATEGORY", "AMOUNT", "ID"}, rows,
			output.AlignLeft, output.AlignLeft, output.AlignLeft, output.AlignLeft, output.AlignRight, output.AlignLeft,
		)
	},
}

// --- tx add ------------------------------------------------------------------

var (
	flagTxAddAccount  string
	flagTxAddAmount   string
	flagTxAddPayee    string
	flagTxAddCategory string
	flagTxAddDate     string
	flagTxAddMemo     string
	flagTxAddCleared  string
	flagTxAddApprove  bool
)

var txAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Add a transaction",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}

		acct, err := resolveAccount(a, flagTxAddAccount)
		if err != nil {
			return err
		}
		amount, err := output.ParseMoney(flagTxAddAmount)
		if err != nil {
			return err
		}
		date, err := parseTxDate(flagTxAddDate)
		if err != nil {
			return err
		}
		cleared := ynab.ClearedStatusUncleared
		if flagTxAddCleared != "" {
			cleared, err = parseCleared(flagTxAddCleared)
			if err != nil {
				return err
			}
		}

		nt := &ynab.NewTransaction{
			AccountID: acct.ID,
			Date:      date,
			Amount:    amount,
			Memo:      optionalString(flagTxAddMemo),
			Cleared:   cleared,
			Approved:  flagTxAddApprove,
		}
		if flagTxAddPayee != "" {
			nt.PayeeName = optionalString(flagTxAddPayee)
		}
		if flagTxAddCategory != "" {
			cat, err := resolveCategory(a, flagTxAddCategory)
			if err != nil {
				return err
			}
			nt.CategoryID = types.NullString{Valid: true, String: cat.ID}
		}

		resp, err := a.Plan().CreateTransaction(client.Context(), &ynab.CreateTransactionRequest{Transaction: nt})
		if err != nil {
			return err
		}
		return renderTransaction(a, resp.Data.Transaction)
	},
}

// --- tx edit -----------------------------------------------------------------

var (
	flagTxEditAmount   string
	flagTxEditCategory string
	flagTxEditMemo     string
	flagTxEditCleared  string
	flagTxEditApprove  bool
)

var txEditCmd = &cobra.Command{
	Use:   "edit <id>",
	Short: "Edit fields of an existing transaction",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}

		// UpdateTransaction always sends Date and the NullString fields, so we
		// fetch the transaction first and echo back everything we are not
		// explicitly changing (see fetchForUpdate).
		_, upd, err := fetchForUpdate(a, args[0])
		if err != nil {
			return err
		}

		changed := false
		if cmd.Flags().Changed("amount") {
			amount, err := output.ParseMoney(flagTxEditAmount)
			if err != nil {
				return err
			}
			upd.Amount = &amount
			changed = true
		}
		if cmd.Flags().Changed("category") {
			cat, err := resolveCategory(a, flagTxEditCategory)
			if err != nil {
				return err
			}
			upd.CategoryID = types.NullString{Valid: true, String: cat.ID}
			changed = true
		}
		if cmd.Flags().Changed("memo") {
			upd.Memo = types.NullString{Valid: true, String: flagTxEditMemo}
			changed = true
		}
		if cmd.Flags().Changed("cleared") {
			cleared, err := parseCleared(flagTxEditCleared)
			if err != nil {
				return err
			}
			upd.Cleared = types.NullString{Valid: true, String: string(cleared)}
			changed = true
		}
		if cmd.Flags().Changed("approve") {
			upd.Approved = &flagTxEditApprove
			changed = true
		}
		if !changed {
			return fmt.Errorf("nothing to edit: pass at least one of --amount, --category, --memo, --cleared, --approve")
		}

		resp, err := a.Plan().UpdateTransaction(client.Context(), args[0], &ynab.UpdateTransactionRequest{Transaction: upd})
		if err != nil {
			return err
		}
		return renderTransaction(a, resp.Data.Transaction)
	},
}

// --- tx approve --------------------------------------------------------------

var txApproveCmd = &cobra.Command{
	Use:   "approve <id> [<id>...]",
	Short: "Mark one or more transactions as reviewed/approved",
	Long: `Mark transactions as approved.

Approving a transaction records that you've reviewed it — that its payee and
category are correct. New and imported transactions start unapproved; list the
ones awaiting review with "ynab tx list --unapproved".

Each id is updated independently, so a failure on one does not abort the rest.
Transactions that are already approved are left untouched.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}

		results := []transactionDTO{}
		var firstErr error
		for _, id := range args {
			cur, upd, err := fetchForUpdate(a, id)
			if err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "error: %s: %v\n", id, err)
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if cur.Approved {
				results = append(results, newTransactionDTO(cur))
				if a.Render.Format != output.FormatJSON {
					fmt.Fprintf(cmd.OutOrStdout(), "already approved %s\n", id)
				}
				continue
			}
			approved := true
			upd.Approved = &approved
			resp, err := a.Plan().UpdateTransaction(client.Context(), id, &ynab.UpdateTransactionRequest{Transaction: upd})
			if err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "error: %s: %v\n", id, err)
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			results = append(results, newTransactionDTO(resp.Data.Transaction))
			if a.Render.Format != output.FormatJSON {
				fmt.Fprintf(cmd.OutOrStdout(), "approved %s\n", id)
			}
		}

		if a.Render.Format == output.FormatJSON {
			if err := a.Render.JSON(results); err != nil {
				return err
			}
		}
		return firstErr
	},
}

// --- tx rm -------------------------------------------------------------------

var flagTxRmYes bool

var txRmCmd = &cobra.Command{
	Use:     "rm <id>",
	Aliases: []string{"delete", "del"},
	Short:   "Delete a transaction",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}
		id := args[0]

		if !flagTxRmYes && isInteractive() {
			fmt.Fprintf(cmd.OutOrStdout(), "Delete transaction %s? [y/N] ", id)
			scanner := bufio.NewScanner(cmd.InOrStdin())
			if !scanner.Scan() || !isYes(scanner.Text()) {
				fmt.Fprintln(cmd.OutOrStdout(), "aborted")
				return nil
			}
		}

		resp, err := a.Plan().DeleteTransaction(client.Context(), id)
		if err != nil {
			return err
		}
		if a.Render.Format == output.FormatJSON {
			return a.Render.JSON(newTransactionDTO(resp.Data.Transaction))
		}
		fmt.Fprintf(cmd.OutOrStdout(), "deleted transaction %s\n", id)
		return nil
	},
}

// --- tx transfer -------------------------------------------------------------

var (
	flagTxTransferFrom   string
	flagTxTransferTo     string
	flagTxTransferAmount string
	flagTxTransferDate   string
)

var txTransferCmd = &cobra.Command{
	Use:   "transfer",
	Short: "Transfer money between two accounts",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}

		from, err := resolveAccount(a, flagTxTransferFrom)
		if err != nil {
			return err
		}
		to, err := resolveAccount(a, flagTxTransferTo)
		if err != nil {
			return err
		}
		amount, err := output.ParseMoney(flagTxTransferAmount)
		if err != nil {
			return err
		}
		if amount < 0 {
			amount = -amount
		}
		date, err := parseTxDate(flagTxTransferDate)
		if err != nil {
			return err
		}

		// The transaction lives on the source ("from") account; a negative
		// amount moves money out of it into the target ("to") account.
		nt, err := ynab.NewTransferTransaction(from.ID, to, -amount, date)
		if err != nil {
			return err
		}
		resp, err := a.Plan().CreateTransaction(client.Context(), &ynab.CreateTransactionRequest{Transaction: nt})
		if err != nil {
			return err
		}
		return renderTransaction(a, resp.Data.Transaction)
	},
}

// --- helpers -----------------------------------------------------------------

// resolveAccount fetches the budget's accounts and resolves want via matchAccount.
func resolveAccount(a *client.App, want string) (*ynab.Account, error) {
	resp, err := a.Plan().Accounts(client.Context(), nil)
	if err != nil {
		return nil, err
	}
	return matchAccount(resp.Data.Accounts, want)
}

// resolveCategory fetches the budget's categories (flattened across groups) and
// resolves want via matchCategory.
func resolveCategory(a *client.App, want string) (*ynab.Category, error) {
	resp, err := a.Plan().Categories(client.Context(), nil)
	if err != nil {
		return nil, err
	}
	var cats []*ynab.Category
	for _, g := range resp.Data.CategoryGroups {
		if g.Deleted {
			continue
		}
		for _, c := range g.Categories {
			if c.Deleted {
				continue
			}
			cats = append(cats, c)
		}
	}
	return matchCategory(cats, want)
}

// matchCategory resolves a category by exact id, then exact name, then unique
// case-insensitive name prefix, mirroring matchAccount. Ambiguous matches
// return an error listing candidates.
func matchCategory(categories []*ynab.Category, want string) (*ynab.Category, error) {
	return matchByName(categories, want, "category",
		func(c *ynab.Category) string { return c.ID },
		func(c *ynab.Category) string { return c.Name })
}

// fetchForUpdate loads a transaction and returns it alongside an
// UpdateTransaction pre-populated to echo back every field the API would
// otherwise clear: Date is always sent, and Memo/Cleared/CategoryID/PayeeID/
// FlagColor have no omitempty. Callers overwrite only the fields they intend to
// change. Amount is left unset (its omitempty pointer) so the server keeps it.
func fetchForUpdate(a *client.App, id string) (*ynab.Transaction, *ynab.UpdateTransaction, error) {
	resp, err := a.Plan().GetTransaction(client.Context(), id)
	if err != nil {
		return nil, nil, err
	}
	cur := resp.Data.Transaction
	upd := &ynab.UpdateTransaction{
		Date:       cur.Date,
		PayeeID:    cur.PayeeID,
		CategoryID: cur.CategoryID,
		Memo:       types.NullString{Valid: true, String: cur.Memo},
		Cleared:    types.NullString{Valid: true, String: string(cur.Cleared)},
	}
	if cur.FlagColor != "" {
		upd.FlagColor = types.NullString{Valid: true, String: string(cur.FlagColor)}
	}
	return cur, upd, nil
}

// renderTransaction renders a single transaction as a detail table or JSON.
func renderTransaction(a *client.App, t *ynab.Transaction) error {
	dto := newTransactionDTO(t)
	if a.Render.Format == output.FormatJSON {
		return a.Render.JSON(dto)
	}
	return a.Render.Table(
		[]string{"FIELD", "VALUE"},
		[][]string{
			{"ID", dto.ID},
			{"Date", dto.Date},
			{"Account", dto.AccountName},
			{"Payee", dto.PayeeName},
			{"Category", dto.CategoryName},
			{"Memo", dto.Memo},
			{"Amount", dto.AmountDisplay},
			{"Cleared", dto.Cleared},
			{"Approved", fmt.Sprintf("%t", dto.Approved)},
		},
	)
}

// optionalString builds a NullString that is valid only when s is non-empty, so
// blank flags leave the field unset rather than sending an empty value.
func optionalString(s string) types.NullString {
	if s == "" {
		return types.NullString{}
	}
	return types.NullString{Valid: true, String: s}
}

// parseCleared validates a user-supplied cleared status.
func parseCleared(s string) (ynab.ClearedStatus, error) {
	switch ynab.ClearedStatus(s) {
	case ynab.ClearedStatusCleared, ynab.ClearedStatusUncleared, ynab.ClearedStatusReconciled:
		return ynab.ClearedStatus(s), nil
	default:
		return "", fmt.Errorf("invalid cleared status %q (want cleared, uncleared, or reconciled)", s)
	}
}

// parseTxDate parses a YYYY-MM-DD date, defaulting to today when empty. Future
// dates are rejected: the create endpoint does not accept them (those are
// scheduled transactions).
func parseTxDate(s string) (ynab.Date, error) {
	return parseDateWithin(s, time.Now())
}

func parseDateWithin(s string, now time.Time) (ynab.Date, error) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if strings.TrimSpace(s) == "" {
		return ynab.Date(today), nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, now.Location())
	if err != nil {
		return ynab.Date(time.Time{}), fmt.Errorf("invalid date %q (want YYYY-MM-DD)", s)
	}
	if t.After(today) {
		return ynab.Date(time.Time{}), fmt.Errorf("date %q is in the future", s)
	}
	return ynab.Date(t), nil
}

// resolveSince turns the --since and --days flags into a since_date query value
// (YYYY-MM-DD), or "" when neither is set. --days N means "the last N days",
// i.e. on or after N days before today. The two flags are mutually exclusive.
func resolveSince(since string, days int, now time.Time) (string, error) {
	if days < 0 {
		return "", fmt.Errorf("--days must be zero or positive")
	}
	if since != "" && days > 0 {
		return "", fmt.Errorf("use either --since or --days, not both")
	}
	if days > 0 {
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		return today.AddDate(0, 0, -days).Format("2006-01-02"), nil
	}
	if since != "" {
		d, err := parseDateWithin(since, now)
		if err != nil {
			return "", err
		}
		return d.String(), nil
	}
	return "", nil
}

// parseSort interprets a --sort spec into a field and direction. A leading "-"
// means descending (the common CLI convention). The empty spec defaults to
// newest first, i.e. date descending. Valid fields are date, amount, and payee.
func parseSort(s string) (field string, desc bool, err error) {
	if s == "" {
		return "date", true, nil
	}
	switch s[0] {
	case '-':
		desc = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	switch s {
	case "date", "amount", "payee":
		return s, desc, nil
	default:
		return "", false, fmt.Errorf("invalid --sort %q (want date, amount, or payee, optionally prefixed with - for descending)", s)
	}
}

// isInteractive reports whether stdin is a terminal, used to decide whether a
// destructive command should prompt for confirmation.
func isInteractive() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func isYes(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "y", "yes":
		return true
	default:
		return false
	}
}

func init() {
	txListCmd.Flags().StringVar(&flagTxListAccount, "account", "", "filter by account id or name")
	txListCmd.Flags().StringVar(&flagTxListSince, "since", "", "only transactions on or after this date (YYYY-MM-DD)")
	txListCmd.Flags().IntVar(&flagTxListDays, "days", 0, "only transactions from the last N days (alternative to --since)")
	txListCmd.Flags().StringVar(&flagTxListCategory, "category", "", "filter by category id or name")
	txListCmd.Flags().StringVar(&flagTxListPayee, "payee", "", "filter by payee name (case-insensitive substring)")
	txListCmd.Flags().IntVar(&flagTxListLimit, "limit", 0, "maximum number of transactions to show (0 = all)")
	txListCmd.Flags().BoolVar(&flagTxListUnapproved, "unapproved", false, "only transactions awaiting review (not yet approved)")
	txListCmd.Flags().BoolVar(&flagTxListApproved, "approved", false, "only approved transactions")
	txListCmd.Flags().StringVar(&flagTxListSort, "sort", "", "sort by date, amount, or payee; prefix with - for descending (default: newest first)")

	txAddCmd.Flags().StringVar(&flagTxAddAccount, "account", "", "account id or name (required)")
	txAddCmd.Flags().StringVar(&flagTxAddAmount, "amount", "", "amount, e.g. -25.00 (outflows negative) (required)")
	txAddCmd.Flags().StringVar(&flagTxAddPayee, "payee", "", "payee name")
	txAddCmd.Flags().StringVar(&flagTxAddCategory, "category", "", "category id or name")
	txAddCmd.Flags().StringVar(&flagTxAddDate, "date", "", "transaction date (YYYY-MM-DD), defaults to today")
	txAddCmd.Flags().StringVar(&flagTxAddMemo, "memo", "", "memo")
	txAddCmd.Flags().StringVar(&flagTxAddCleared, "cleared", "", "cleared status: cleared, uncleared, or reconciled")
	txAddCmd.Flags().BoolVar(&flagTxAddApprove, "approve", false, "mark the transaction approved")
	txAddCmd.MarkFlagRequired("account")
	txAddCmd.MarkFlagRequired("amount")

	txEditCmd.Flags().StringVar(&flagTxEditAmount, "amount", "", "new amount, e.g. -25.00")
	txEditCmd.Flags().StringVar(&flagTxEditCategory, "category", "", "new category id or name")
	txEditCmd.Flags().StringVar(&flagTxEditMemo, "memo", "", "new memo")
	txEditCmd.Flags().StringVar(&flagTxEditCleared, "cleared", "", "cleared status: cleared, uncleared, or reconciled")
	txEditCmd.Flags().BoolVar(&flagTxEditApprove, "approve", false, "set approved state")

	txRmCmd.Flags().BoolVar(&flagTxRmYes, "yes", false, "skip the confirmation prompt")

	txTransferCmd.Flags().StringVar(&flagTxTransferFrom, "from", "", "source account id or name (required)")
	txTransferCmd.Flags().StringVar(&flagTxTransferTo, "to", "", "destination account id or name (required)")
	txTransferCmd.Flags().StringVar(&flagTxTransferAmount, "amount", "", "amount to transfer, e.g. 100.00 (required)")
	txTransferCmd.Flags().StringVar(&flagTxTransferDate, "date", "", "transaction date (YYYY-MM-DD), defaults to today")
	txTransferCmd.MarkFlagRequired("from")
	txTransferCmd.MarkFlagRequired("to")
	txTransferCmd.MarkFlagRequired("amount")

	txCmd.AddCommand(txListCmd, txAddCmd, txEditCmd, txApproveCmd, txRmCmd, txTransferCmd)
	rootCmd.AddCommand(txCmd)
}
