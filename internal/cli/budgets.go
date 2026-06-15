package cli

import (
	"fmt"
	"sort"

	ynab "github.com/kevinburke/ynab-go"
	"github.com/spf13/cobra"

	"github.com/linell/ynab-cli/internal/client"
	"github.com/linell/ynab-cli/internal/output"
)

var budgetsCmd = &cobra.Command{
	Use:     "budgets",
	Aliases: []string{"budget"},
	Short:   "List budgets",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}
		resp, err := a.API.GetPlans(client.Context(), nil)
		if err != nil {
			return err
		}
		plans := sortedPlans(resp.Data.Plans)

		dtos := make([]budgetDTO, len(plans))
		for i, p := range plans {
			dtos[i] = newBudgetDTO(p)
		}
		if a.Render.Format == output.FormatJSON {
			return a.Render.JSON(dtos)
		}

		rows := make([][]string, len(dtos))
		for i, d := range dtos {
			rows[i] = []string{d.Name, d.LastModifiedOn, d.ID}
		}
		return a.Render.Table([]string{"NAME", "LAST MODIFIED", "ID"}, rows)
	},
}

// sortedPlans orders budgets by last-modified, most recent first, so the budget
// you're actively using (which "last-used" also resolves to) appears on top.
func sortedPlans(plans []*ynab.Plan) []*ynab.Plan {
	out := make([]*ynab.Plan, len(plans))
	copy(out, plans)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].LastModifiedOn > out[j].LastModifiedOn
	})
	return out
}

var budgetsUseCmd = &cobra.Command{
	Use:   "use <budget-id|name>",
	Short: "Set the default budget saved in config",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}
		// Resolve a name to an id so config always stores a stable id.
		want := args[0]
		resp, err := a.API.GetPlans(client.Context(), nil)
		if err != nil {
			return err
		}
		var matchID, matchName string
		for _, p := range resp.Data.Plans {
			if p.ID == want || p.Name == want {
				matchID, matchName = p.ID, p.Name
				break
			}
		}
		if matchID == "" {
			return fmt.Errorf("no budget matching %q", want)
		}
		a.Config.DefaultBudget = matchID
		if err := a.Config.Save(); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "default budget set to %s (%s)\n", matchName, matchID)
		return nil
	},
}

func init() {
	budgetsCmd.AddCommand(budgetsUseCmd)
	rootCmd.AddCommand(budgetsCmd)
}
