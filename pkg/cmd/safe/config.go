package safe

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"sigs.k8s.io/yaml"
)

// KubectlSafeConfig overrides the config file path.
const KubectlSafeConfig = "KUBECTL_SAFE_CONFIG"

type Tier string

const (
	// TierNone runs without prompting.
	TierNone Tier = "none"
	// TierConfirm asks for y.
	TierConfirm Tier = "confirm"
	// TierStrict asks for the context name.
	TierStrict Tier = "strict"
)

const (
	PreviewNone   = "none"
	PreviewStrict = "strict"
	PreviewAlways = "always"
)

type ContextRule struct {
	// Match is a glob on the context name.
	Match string `json:"match"`
	Tier  Tier   `json:"tier"`
}

type CommandLists struct {
	Safe   []string `json:"safe"`
	Unsafe []string `json:"unsafe"`
}

type Config struct {
	DefaultTier Tier          `json:"defaultTier"`
	Contexts    []ContextRule `json:"contexts"`
	Commands    CommandLists  `json:"commands"`
	Preview     string        `json:"preview"`
}

func DefaultConfig() Config {
	return Config{DefaultTier: TierConfirm, Preview: PreviewStrict}
}

// LoadConfig reads $KUBECTL_SAFE_CONFIG or ~/.kube/safe.yaml. A missing
// default file is not an error.
func LoadConfig() (Config, error) {
	file := os.Getenv(KubectlSafeConfig)
	explicit := file != ""
	if !explicit {
		home, err := os.UserHomeDir()
		if err != nil {
			return DefaultConfig(), nil
		}
		file = filepath.Join(home, ".kube", "safe.yaml")
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) && !explicit {
		return DefaultConfig(), nil
	}
	if err != nil {
		return Config{}, err
	}
	cfg := DefaultConfig()
	if err := yaml.UnmarshalStrict(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("%s: %w", file, err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("%s: %w", file, err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	if !validTier(c.DefaultTier) {
		return fmt.Errorf("defaultTier %q is not none, confirm or strict", c.DefaultTier)
	}
	for _, r := range c.Contexts {
		if !validTier(r.Tier) {
			return fmt.Errorf("context %q: tier %q is not none, confirm or strict", r.Match, r.Tier)
		}
		if _, err := path.Match(r.Match, ""); err != nil {
			return fmt.Errorf("context %q: %w", r.Match, err)
		}
	}
	switch c.Preview {
	case PreviewNone, PreviewStrict, PreviewAlways:
	default:
		return fmt.Errorf("preview %q is not none, strict or always", c.Preview)
	}
	return nil
}

func validTier(t Tier) bool {
	return t == TierNone || t == TierConfirm || t == TierStrict
}

// tierFor returns the tier of the first rule matching the context.
func (c Config) tierFor(context string) (Tier, string) {
	for _, r := range c.Contexts {
		if ok, _ := path.Match(r.Match, context); ok {
			return r.Tier, fmt.Sprintf("context matches %q", r.Match)
		}
	}
	return c.DefaultTier, ""
}
