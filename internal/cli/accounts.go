package cli

import (
	"fmt"
	"strings"

	ynab "github.com/kevinburke/ynab-go"
	"github.com/spf13/cobra"

	"github.com/linell/ynab-cli/internal/client"
	"github.com/linell/ynab-cli/internal/output"
)

var flagAccountsAll bool

var accountsCmd = &cobra.Command{
	Use:     "accounts [account-id|name]",
	Aliases: []string{"account", "acct"},
	Short:   "List accounts, or show one account's detail",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}
		resp, err := a.Plan().Accounts(client.Context(), nil)
		if err != nil {
			return err
		}
		accounts := resp.Data.Accounts

		// Detail view for a single account.
		if len(args) == 1 {
			acct, err := matchAccount(accounts, args[0])
			if err != nil {
				return err
			}
			dto := newAccountDTO(acct)
			if a.Render.Format == output.FormatJSON {
				return a.Render.JSON(dto)
			}
			return a.Render.Table(
				[]string{"FIELD", "VALUE"},
				[][]string{
					{"Name", dto.Name},
					{"ID", dto.ID},
					{"Type", accountTypeLabel(dto.Type)},
					{"On budget", fmt.Sprintf("%t", dto.OnBudget)},
					{"Closed", fmt.Sprintf("%t", dto.Closed)},
					{"Balance", output.FormatMoney(dto.Balance)},
					{"Cleared", output.FormatMoney(dto.ClearedBalance)},
					{"Uncleared", output.FormatMoney(dto.UnclearedBalance)},
				},
			)
		}

		// List view.
		dtos := []accountDTO{}
		for _, acct := range accounts {
			if acct.Deleted || (acct.Closed && !flagAccountsAll) {
				continue
			}
			dtos = append(dtos, newAccountDTO(acct))
		}

		if a.Render.Format == output.FormatJSON {
			return a.Render.JSON(dtos)
		}
		rows := make([][]string, len(dtos))
		for i, d := range dtos {
			rows[i] = []string{d.Name, accountTypeLabel(d.Type), d.BalanceDisplay, d.ID}
		}
		return a.Render.Table(
			[]string{"NAME", "TYPE", "BALANCE", "ID"}, rows,
			output.AlignLeft, output.AlignLeft, output.AlignRight, output.AlignLeft,
		)
	},
}

// matchAccount resolves an account by exact id, then exact name, then unique
// case-insensitive name prefix. Ambiguous matches return an error listing
// candidates.
func matchAccount(accounts []*ynab.Account, want string) (*ynab.Account, error) {
	return matchByName(accounts, want, "account",
		func(a *ynab.Account) string { return a.ID },
		func(a *ynab.Account) string { return a.Name })
}

// matchByName resolves want against items by exact id, then exact name, then a
// unique case-insensitive name prefix. kind names the entity in error messages.
func matchByName[T any](items []T, want, kind string, id, name func(T) string) (T, error) {
	var zero T
	for _, it := range items {
		if id(it) == want || name(it) == want {
			return it, nil
		}
	}
	var matches []T
	lw := strings.ToLower(want)
	for _, it := range items {
		if strings.HasPrefix(strings.ToLower(name(it)), lw) {
			matches = append(matches, it)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return zero, fmt.Errorf("no %s matching %q", kind, want)
	default:
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = name(m)
		}
		return zero, fmt.Errorf("%q is ambiguous: %s", want, strings.Join(names, ", "))
	}
}

func init() {
	accountsCmd.Flags().BoolVar(&flagAccountsAll, "all", false, "include closed accounts")
	rootCmd.AddCommand(accountsCmd)
}
