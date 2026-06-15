// Package client wires together configuration, the ynab-go API client, and the
// output renderer into a single App value that commands operate on.
package client

import (
	"context"
	"io"

	ynab "github.com/kevinburke/ynab-go"

	"github.com/linell/ynab-cli/internal/config"
	"github.com/linell/ynab-cli/internal/output"
)

// App holds the resolved dependencies a command needs: the API client, the
// selected budget, and a renderer for output.
type App struct {
	API      *ynab.Client
	Config   *config.Config
	BudgetID string
	Render   *output.Renderer
}

// Plan returns the per-budget service bound to the resolved budget id.
func (a *App) Plan() *ynab.PlanService {
	return a.API.Plans(a.BudgetID)
}

// Options configure App construction from parsed global flags.
type Options struct {
	BudgetFlag string
	Format     output.Format
	Out        io.Writer
}

// New builds an App: it loads config, resolves the token and budget, and
// constructs the API client.
func New(opts Options) (*App, error) {
	tok, err := config.Token()
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	format := opts.Format
	if format == "" {
		format, _ = output.ParseFormat(cfg.Output)
	}

	return &App{
		API:      ynab.NewClient(tok),
		Config:   cfg,
		BudgetID: cfg.BudgetID(opts.BudgetFlag),
		Render:   &output.Renderer{W: opts.Out, Format: format},
	}, nil
}

// Context returns a base context for API calls. It exists as a single seam so
// we can later add timeouts or cancellation without touching every command.
func Context() context.Context {
	return context.Background()
}
