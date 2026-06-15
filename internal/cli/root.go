// Package cmd defines the ynab CLI command tree.
package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/linell/ynab-cli/internal/client"
	"github.com/linell/ynab-cli/internal/output"
)

var (
	flagBudget string
	flagOutput string
)

var rootCmd = &cobra.Command{
	Use:   "ynab",
	Short: "A fast command-line interface for You Need A Budget (YNAB)",
	Long: `ynab is a command-line interface for the YNAB API.

Authentication uses a personal access token from the YNAB_TOKEN environment
variable (create one at https://app.ynab.com/settings/developer).

Most commands operate on a single budget. If you don't pass --budget, the CLI
uses your default budget from config, or the budget you most recently used.`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute runs the root command and maps errors to a process exit code.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&flagBudget, "budget", "",
		`budget id, "last-used", or "default" (overrides config)`)
	rootCmd.PersistentFlags().StringVarP(&flagOutput, "output", "o", "",
		"output format: table or json")
}

// app builds the App from global flags. Commands call this in RunE so that
// flag-parsing errors and --help do not require a valid token.
func app() (*client.App, error) {
	format, err := output.ParseFormat(flagOutput)
	if err != nil {
		return nil, err
	}
	return client.New(client.Options{
		BudgetFlag: flagBudget,
		Format:     format,
		Out:        os.Stdout,
	})
}
