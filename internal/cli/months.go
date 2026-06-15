package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/linell/ynab-cli/internal/client"
	"github.com/linell/ynab-cli/internal/output"
)

var monthsCmd = &cobra.Command{
	Use:   "months [YYYY-MM|current]",
	Short: "List month summaries, or show one month's detail",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app()
		if err != nil {
			return err
		}

		if len(args) == 1 {
			return showMonth(a, args[0])
		}

		resp, err := a.Plan().Months(client.Context(), nil)
		if err != nil {
			return err
		}
		dtos := []monthDTO{}
		for _, m := range resp.Data.Months {
			if m.Deleted {
				continue
			}
			dtos = append(dtos, newMonthSummaryDTO(m))
		}
		if a.Render.Format == output.FormatJSON {
			return a.Render.JSON(dtos)
		}
		rows := make([][]string, len(dtos))
		for i, d := range dtos {
			rows[i] = []string{
				monthLabel(d.Month),
				d.IncomeDisplay,
				d.BudgetedDisplay,
				d.ActivityDisplay,
				d.ToBeBudgetedDisplay,
			}
		}
		return a.Render.Table(
			[]string{"MONTH", "INCOME", "BUDGETED", "ACTIVITY", "TO BE BUDGETED"}, rows,
			output.AlignLeft, output.AlignRight, output.AlignRight, output.AlignRight, output.AlignRight,
		)
	},
}

// showMonth renders a single month's detail. The YNAB API accepts the literal
// "current" as well as an ISO month, so we pass the argument through directly.
func showMonth(a *client.App, month string) error {
	resp, err := a.Plan().GetMonth(client.Context(), month)
	if err != nil {
		return err
	}
	dto := newMonthDetailDTO(resp.Data.Month)
	if a.Render.Format == output.FormatJSON {
		return a.Render.JSON(dto)
	}
	age := ""
	if dto.AgeOfMoney != 0 {
		age = fmt.Sprintf("%d days", dto.AgeOfMoney)
	}
	return a.Render.Table(
		[]string{"FIELD", "VALUE"},
		[][]string{
			{"Month", monthLabel(dto.Month)},
			{"Income", dto.IncomeDisplay},
			{"Budgeted", dto.BudgetedDisplay},
			{"Activity", dto.ActivityDisplay},
			{"To be budgeted", dto.ToBeBudgetedDisplay},
			{"Age of money", age},
		},
	)
}

func init() {
	rootCmd.AddCommand(monthsCmd)
}
