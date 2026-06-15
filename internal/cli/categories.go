package cli

import (
	"github.com/spf13/cobra"

	"github.com/linell/ynab-cli/internal/client"
	"github.com/linell/ynab-cli/internal/output"
)

var flagCategoriesHidden bool

var categoriesCmd = &cobra.Command{
	Use:     "categories",
	Aliases: []string{"category", "cat"},
	Short:   "List category groups with budgeted, activity, and available balances",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}
		resp, err := a.Plan().Categories(client.Context(), nil)
		if err != nil {
			return err
		}

		// Build filtered DTO groups. Note: the upstream library reports
		// Internal=true for every group, so it can't be used to filter; we
		// only honor Hidden and Deleted.
		groups := []categoryGroupDTO{}
		for _, g := range resp.Data.CategoryGroups {
			if g.Deleted || (g.Hidden && !flagCategoriesHidden) {
				continue
			}
			gd := categoryGroupDTO{ID: g.ID, Name: g.Name, Hidden: g.Hidden, Categories: []categoryDTO{}}
			for _, c := range g.Categories {
				if c.Deleted || (c.Hidden && !flagCategoriesHidden) {
					continue
				}
				gd.Categories = append(gd.Categories, newCategoryDTO(c))
			}
			groups = append(groups, gd)
		}

		if a.Render.Format == output.FormatJSON {
			return a.Render.JSON(groups)
		}

		var rows [][]string
		for _, g := range groups {
			// Group header row carries the rollup of its visible children.
			var budgeted, activity, balance int64
			for _, c := range g.Categories {
				budgeted += c.Budgeted
				activity += c.Activity
				balance += c.Balance
			}
			rows = append(rows, []string{
				g.Name,
				output.FormatMoney(budgeted),
				output.FormatMoney(activity),
				output.FormatMoney(balance),
			})
			for _, c := range g.Categories {
				rows = append(rows, []string{
					"  " + c.Name,
					c.BudgetedDisplay,
					c.ActivityDisplay,
					c.BalanceDisplay,
				})
			}
		}
		return a.Render.Table(
			[]string{"CATEGORY", "BUDGETED", "ACTIVITY", "AVAILABLE"}, rows,
			output.AlignLeft, output.AlignRight, output.AlignRight, output.AlignRight,
		)
	},
}

func init() {
	categoriesCmd.Flags().BoolVar(&flagCategoriesHidden, "hidden", false, "include hidden categories and groups")
	rootCmd.AddCommand(categoriesCmd)
}
