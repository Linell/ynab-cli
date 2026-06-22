package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/linell/ynab-cli/internal/client"
	"github.com/linell/ynab-cli/internal/config"
	"github.com/linell/ynab-cli/internal/output"
	"github.com/linell/ynab-cli/internal/store"
)

// syncResult is the JSON contract for "ynab sync -o json", letting an agent
// confirm freshness and scale programmatically.
type syncResult struct {
	BudgetID        string `json:"budget_id"`
	BudgetName      string `json:"budget_name"`
	Database        string `json:"database"`
	LastSyncedAt    string `json:"last_synced_at"`
	Accounts        int    `json:"accounts"`
	CategoryGroups  int    `json:"category_groups"`
	Categories      int    `json:"categories"`
	Payees          int    `json:"payees"`
	Transactions    int    `json:"transactions"`
	Months          int    `json:"months"`
	MonthCategories int    `json:"month_categories"`
}

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Download the full budget into a local SQLite database for querying",
	Long: `Download the entire budget and rebuild a local SQLite cache.

The cache is replaced wholesale on every run, so after a successful sync the
database is an exact, self-consistent snapshot of the budget — point any SQLite
tool at it and query with SQL instead of paginating the API.

The database lives next to your config (see the path printed on completion).
Amounts are stored as integer milliunits (1000 = 1.00). The sync_meta table
records last_synced_at (UTC) so you can tell how fresh the snapshot is.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}

		resp, err := a.Plan().GetPlan(client.Context())
		if err != nil {
			return err
		}
		plan := resp.Data.Plan

		path, err := config.CachePath()
		if err != nil {
			return err
		}
		db, err := store.Open(path)
		if err != nil {
			return err
		}
		defer db.Close()

		syncedAt := time.Now()
		counts, err := store.Replace(client.Context(), db, plan, resp.Data.ServerKnowledge, syncedAt)
		if err != nil {
			return err
		}

		res := syncResult{
			BudgetID:        plan.ID,
			BudgetName:      plan.Name,
			Database:        path,
			LastSyncedAt:    syncedAt.UTC().Format(time.RFC3339),
			Accounts:        counts.Accounts,
			CategoryGroups:  counts.CategoryGroups,
			Categories:      counts.Categories,
			Payees:          counts.Payees,
			Transactions:    counts.Transactions,
			Months:          counts.Months,
			MonthCategories: counts.MonthCategories,
		}
		if a.Render.Format == output.FormatJSON {
			return a.Render.JSON(res)
		}
		fmt.Fprintf(cmd.OutOrStdout(),
			"synced %q: %d accounts, %d categories, %d transactions, %d months\ndatabase: %s\n",
			res.BudgetName, res.Accounts, res.Categories, res.Transactions, res.Months, res.Database)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(syncCmd)
}
