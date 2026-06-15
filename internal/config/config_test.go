package config

import "testing"

func TestBudgetID(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		flag string
		want string
	}{
		{"flag wins", Config{DefaultBudget: "cfg"}, "flag", "flag"},
		{"config default", Config{DefaultBudget: "cfg"}, "", "cfg"},
		{"fallback to last-used", Config{}, "", LastUsed},
		{"flag over empty config", Config{}, "flag", "flag"},
	}
	for _, c := range cases {
		if got := c.cfg.BudgetID(c.flag); got != c.want {
			t.Errorf("%s: BudgetID(%q) = %q, want %q", c.name, c.flag, got, c.want)
		}
	}
}

func TestToken(t *testing.T) {
	t.Setenv(TokenEnv, "secret-token")
	if got, err := Token(); err != nil || got != "secret-token" {
		t.Errorf("Token() = %q, %v; want %q, nil", got, err, "secret-token")
	}

	t.Setenv(TokenEnv, "")
	if _, err := Token(); err == nil {
		t.Error("Token() with unset env expected error, got nil")
	}
}

// TestLoadSaveRoundTrip covers the two real behaviors: a missing file yields a
// zero Config (so first-run works), and Save then Load returns what was written.
func TestLoadSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	// os.UserConfigDir reads HOME on darwin and XDG_CONFIG_HOME on linux; set
	// both so the config lands under the temp dir on either platform.
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)

	// Missing file is not an error.
	c, err := Load()
	if err != nil {
		t.Fatalf("Load() on missing file error: %v", err)
	}
	if *c != (Config{}) {
		t.Errorf("Load() on missing file = %+v, want zero Config", *c)
	}

	want := &Config{DefaultBudget: "budget-1", Output: "json"}
	if err := want.Save(); err != nil {
		t.Fatalf("Save() error: %v", err)
	}
	got, err := Load()
	if err != nil {
		t.Fatalf("Load() after Save error: %v", err)
	}
	if *got != *want {
		t.Errorf("round trip = %+v, want %+v", *got, *want)
	}
}
