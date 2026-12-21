package safe

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
		check   func(Config) bool
	}{
		{name: "Empty", yaml: "", check: func(c Config) bool { return c.DefaultTier == TierConfirm && c.Preview == PreviewStrict }},
		{name: "Full", yaml: `
defaultTier: strict
contexts:
  - match: "kind-*"
    tier: none
commands:
  safe: [scale]
  unsafe: [get]
preview: always
`, check: func(c Config) bool {
			tier, _ := c.tierFor("kind-dev")
			other, _ := c.tierFor("dev")
			return tier == TierNone && other == TierStrict && c.Preview == PreviewAlways &&
				c.Commands.Safe[0] == "scale" && c.Commands.Unsafe[0] == "get"
		}},
		{name: "FirstMatchWins", yaml: `
contexts:
  - {match: "prod-sandbox", tier: none}
  - {match: "prod-*", tier: strict}
`, check: func(c Config) bool {
			sandbox, _ := c.tierFor("prod-sandbox")
			prod, _ := c.tierFor("prod-us")
			return sandbox == TierNone && prod == TierStrict
		}},
		{name: "UnknownField", yaml: "defaultTeir: none", wantErr: "defaultTeir"},
		{name: "BadTier", yaml: "defaultTier: low", wantErr: `defaultTier "low"`},
		{name: "BadContextTier", yaml: "contexts: [{match: a}]", wantErr: `context "a": tier ""`},
		{name: "BadGlob", yaml: `contexts: [{match: "[", tier: none}]`, wantErr: "syntax error in pattern"},
		{name: "BadPreview", yaml: "preview: sometimes", wantErr: `preview "sometimes"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "safe.yaml")
			if err := os.WriteFile(file, []byte(tt.yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv(KubectlSafeConfig, file)
			cfg, err := LoadConfig()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("LoadConfig() error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadConfig() error = %v", err)
			}
			if !tt.check(cfg) {
				t.Errorf("LoadConfig() = %+v", cfg)
			}
		})
	}
}

func TestLoadConfigMissingFile(t *testing.T) {
	t.Setenv(KubectlSafeConfig, filepath.Join(t.TempDir(), "nope.yaml"))
	if _, err := LoadConfig(); err == nil {
		t.Error("LoadConfig() with a missing $KUBECTL_SAFE_CONFIG file returned no error")
	}

	t.Setenv(KubectlSafeConfig, "")
	t.Setenv("HOME", t.TempDir())
	cfg, err := LoadConfig()
	if err != nil || cfg.DefaultTier != TierConfirm {
		t.Errorf("LoadConfig() with no default file = %+v, %v", cfg, err)
	}
}
