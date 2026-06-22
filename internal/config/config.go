// Package config resolves the YNAB access token and the default budget used
// by the CLI. The token is read from the environment only and is never written
// to disk; the on-disk config holds non-secret preferences such as the default
// budget id.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// TokenEnv is the environment variable holding the YNAB personal access token.
const TokenEnv = "YNAB_TOKEN"

// LastUsed is the special budget identifier understood by the YNAB API. It
// selects whichever budget the user most recently opened, which is almost
// always the one they want — so it is our default when nothing else is set.
const LastUsed = "last-used"

// Config is the persisted, non-secret configuration.
type Config struct {
	// DefaultBudget is the budget id (or "last-used"/"default") used when no
	// --budget flag is given. Empty means fall back to LastUsed.
	DefaultBudget string `json:"default_budget,omitempty"`
	// Output is the default output format ("table" or "json").
	Output string `json:"output,omitempty"`
}

// Token returns the YNAB access token from the environment, or an error
// instructing the user how to set it.
func Token() (string, error) {
	tok := os.Getenv(TokenEnv)
	if tok == "" {
		return "", fmt.Errorf("no YNAB token found: set %s (create one at https://app.ynab.com/settings/developer)", TokenEnv)
	}
	return tok, nil
}

// Dir returns the configuration directory, using os.UserConfigDir as the base
// (~/.config on Linux, ~/Library/Application Support on macOS).
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ynab"), nil
}

func path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// CachePath returns the path to the local SQLite cache populated by "ynab sync".
// It lives alongside the config file so a single directory holds all of the
// CLI's on-disk state.
func CachePath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "cache.db"), nil
}

// Load reads the config file. A missing file is not an error; it yields a zero
// Config so first-run usage works without any setup.
func Load() (*Config, error) {
	p, err := path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", p, err)
	}
	return &c, nil
}

// Save writes the config file, creating the directory if needed.
func (c *Config) Save() error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(dir, "config.json")
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(p, data, 0o600)
}

// BudgetID resolves the budget to use given an optional --budget override.
// Precedence: flag → config default → "last-used".
func (c *Config) BudgetID(flag string) string {
	if flag != "" {
		return flag
	}
	if c.DefaultBudget != "" {
		return c.DefaultBudget
	}
	return LastUsed
}
