package safe

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecide(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Contexts = []ContextRule{
		{Match: "kind-*", Tier: TierNone},
		{Match: "*prod*", Tier: TierStrict},
	}
	dir := t.TempDir()

	tests := []struct {
		name       string
		args       string
		context    string
		resolveErr error
		want       Tier
		wantReason string
	}{
		{name: "SafeVerb", args: "get pods -A", context: "prod", want: TierNone},
		{name: "NoVerb", args: "--help", context: "prod", want: TierNone},
		{name: "HelpFlag", args: "delete --help", context: "prod", want: TierNone},
		{name: "DryRunClient", args: "delete pod x --dry-run=client", context: "prod", want: TierNone},
		{name: "DryRunServer", args: "delete pod x --dry-run=server", context: "prod", want: TierNone},
		{name: "DryRunNone", args: "delete pod x --dry-run=none", context: "dev", want: TierConfirm},
		{name: "DryRunInRemoteCommand", args: "exec pod -- rm -rf /data --dry-run", context: "dev", want: TierConfirm},
		{name: "DefaultTier", args: "delete pod x", context: "dev", want: TierConfirm},
		{name: "LocalContext", args: "delete pod x", context: "kind-dev", want: TierNone},
		{name: "LocalContextIsNeverRaised", args: "delete ns x --all --force", context: "kind-dev", want: TierNone},
		{name: "ProdContext", args: "delete pod x", context: "us-prod-1", want: TierStrict, wantReason: `context matches "*prod*"`},
		{name: "All", args: "delete pods --all", context: "dev", want: TierStrict, wantReason: "--all"},
		{name: "AllNamespaces", args: "delete pods -A --field-selector status.phase=Failed", context: "dev", want: TierStrict, wantReason: "all namespaces"},
		{name: "Selector", args: "delete pods -l app=api", context: "dev", want: TierStrict, wantReason: "selector app=api"},
		{name: "Force", args: "delete pod x --force", context: "dev", want: TierStrict, wantReason: "--force"},
		{name: "GraceZero", args: "delete pod x --grace-period=0", context: "dev", want: TierStrict, wantReason: "--grace-period=0"},
		{name: "Directory", args: "apply -f " + dir, context: "dev", want: TierStrict, wantReason: dir + " is a directory"},
		{name: "SingleFile", args: "apply -f " + filepath.Join(dir, "pod.yaml"), context: "dev", want: TierConfirm},
		{name: "Kustomize", args: "apply -k overlays/prod", context: "dev", want: TierStrict, wantReason: "kustomization overlays/prod"},
		{name: "DeleteNamespace", args: "delete ns payments", context: "dev", want: TierStrict, wantReason: "deletes a namespace"},
		{name: "DeleteNamespaceSlash", args: "delete namespace/payments", context: "dev", want: TierStrict, wantReason: "deletes a namespace"},
		{name: "DeleteCRDQualified", args: "delete customresourcedefinitions.apiextensions.k8s.io x", context: "dev", want: TierStrict, wantReason: "deletes a CRD"},
		{name: "DeleteKindList", args: "delete pods,nodes x", context: "dev", want: TierStrict, wantReason: "deletes a node"},
		{name: "GetNamespaceIsNotWide", args: "label ns payments team=a", context: "dev", want: TierConfirm},
		{name: "UnresolvedContext", args: "delete pod x", resolveErr: errors.New("cannot locate context nope"), want: TierStrict, wantReason: "could not resolve the context: cannot locate context nope"},
	}
	if err := os.WriteFile(filepath.Join(dir, "pod.yaml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(KubectlSafeCommands, "")
			t.Setenv(KubectlUnsafeCommands, "")
			resolved := false
			resolve := func(Invocation) (Target, error) {
				resolved = true
				return Target{Context: tt.context}, tt.resolveErr
			}
			got, _, err := Decide(Parse(strings.Fields(tt.args)), cfg, resolve)
			if err != nil {
				t.Fatalf("Decide() error = %v", err)
			}
			if got.Tier != tt.want {
				t.Errorf("Decide(%q) tier = %q, want %q (reasons %v)", tt.args, got.Tier, tt.want, got.Reasons)
			}
			if tt.wantReason != "" && !contains(got.Reasons, tt.wantReason) {
				t.Errorf("Decide(%q) reasons = %q, want %q", tt.args, got.Reasons, tt.wantReason)
			}
			if safeCommand := contains(got.Reasons, "safe command"); safeCommand && resolved {
				t.Errorf("Decide(%q) resolved the target for a safe command", tt.args)
			}
		})
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
