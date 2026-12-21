package safe

import (
	"os/exec"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		args  string
		check func(Invocation) bool
	}{
		{"SimpleVerb", "get pods", func(i Invocation) bool { return i.Verb == "get" }},
		{"ContextEquals", "--context=prod delete pod foo", func(i Invocation) bool { return i.Verb == "delete" && i.Context == "prod" }},
		{"ContextSpace", "--context prod delete pod foo", func(i Invocation) bool { return i.Verb == "delete" && i.Context == "prod" }},
		{"GlobalValueFlag", "--request-timeout 5s delete pod x", func(i Invocation) bool { return i.Verb == "delete" }},
		{"GlobalValueFlagNamedLikeVerb", "--cache-dir get delete pod x", func(i Invocation) bool { return i.Verb == "delete" }},
		{"UnknownFlagBeforeVerbTakesValue", "-o json get pods", func(i Invocation) bool { return i.Verb == "get" }},
		{"GlobalBoolFlag", "--insecure-skip-tls-verify delete pod x", func(i Invocation) bool { return i.Verb == "delete" }},
		{"Verbosity", "-v 5 --v=5 -v5 get pods", func(i Invocation) bool { return i.Verb == "get" }},
		{"NoArgs", "", func(i Invocation) bool { return i.Verb == "" }},
		{"OnlyHelp", "--help", func(i Invocation) bool { return i.Verb == "" && i.Help }},
		{"HelpAfterVerb", "delete -h", func(i Invocation) bool { return i.Help }},
		{"NamespaceForms", "delete pod x -n a", func(i Invocation) bool { return i.Namespace == "a" }},
		{"NamespaceAttached", "delete pod x -na", func(i Invocation) bool { return i.Namespace == "a" }},
		{"NamespaceShortEquals", "delete pod x -n=a", func(i Invocation) bool { return i.Namespace == "a" }},
		{"NamespaceLong", "delete pod x --namespace=a", func(i Invocation) bool { return i.Namespace == "a" }},
		{"AllNamespaces", "delete pods --all -A", func(i Invocation) bool { return i.All && i.AllNamespaces }},
		{"AllNamespacesBundled", "get pods -Aw", func(i Invocation) bool { return i.AllNamespaces }},
		{"OutputValueIsNotABundle", "get pods -oAh", func(i Invocation) bool { return !i.AllNamespaces && !i.Help }},
		{"Selector", "delete pods -l app=api", func(i Invocation) bool { return i.Selector == "app=api" }},
		{"SelectorAttached", "delete pods -lapp=api", func(i Invocation) bool { return i.Selector == "app=api" }},
		{"ForceGrace", "delete pod x --force --grace-period=0", func(i Invocation) bool { return i.Force && i.GraceZero }},
		{"GraceSpace", "delete pod x --grace-period 0", func(i Invocation) bool { return i.GraceZero }},
		{"Files", "apply -f a.yaml,b.yaml --filename=c", func(i Invocation) bool {
			return reflect.DeepEqual(i.Files, []string{"a.yaml", "b.yaml", "c"})
		}},
		{"Stdin", "apply -f -", func(i Invocation) bool { return reflect.DeepEqual(i.Files, []string{"-"}) }},
		{"DryRunBare", "delete pod x --dry-run", func(i Invocation) bool { return i.DryRun == "client" }},
		{"DryRunNone", "delete pod x --dry-run=none", func(i Invocation) bool { return i.DryRun == "none" }},
		{"DryRunAfterDashDash", "exec pod -- rm -rf /data --dry-run", func(i Invocation) bool { return i.DryRun == "" }},
		{"Subcommand", "rollout status deploy/x", func(i Invocation) bool { return i.Subcommand == "status" }},
		{"SubcommandAfterGlobalFlag", "rollout -n a status deploy/x", func(i Invocation) bool { return i.Subcommand == "status" }},
		{"SubcommandHiddenByFlag", "rollout --field-manager status restart deploy/x", func(i Invocation) bool { return i.Subcommand == "" }},
		{"VerbAfterDashDash", "-- delete pod", func(i Invocation) bool { return i.Verb == "delete" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if inv := Parse(strings.Fields(tt.args)); !tt.check(inv) {
				t.Errorf("Parse(%q) = %+v", tt.args, inv)
			}
		})
	}
}

func TestParseYes(t *testing.T) {
	tests := []struct {
		name     string
		args     string
		wantArgs string
		wantYes  bool
	}{
		{"NoYesFlag", "delete pod foo", "delete pod foo", false},
		{"YesLong", "--yes delete pod foo", "delete pod foo", true},
		{"YesShort", "delete pod foo -y", "delete pod foo", true},
		{"BothYesFlags", "--yes delete -y pod", "delete pod", true},
		{"YesAfterDashDash", "exec pod -- apt-get install -y curl", "exec pod -- apt-get install -y curl", false},
		{"FlagValuesKept", "-n a delete pod x --grace-period 0", "-n a delete pod x --grace-period 0", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := Parse(strings.Fields(tt.args))
			if got := strings.Join(inv.Args, " "); got != tt.wantArgs || inv.Yes != tt.wantYes {
				t.Errorf("Parse(%q) args = %q yes = %v, want %q %v", tt.args, got, inv.Yes, tt.wantArgs, tt.wantYes)
			}
		})
	}
}

// The global flag tables match what the installed kubectl reports.
func TestGlobalFlagsMatchKubectl(t *testing.T) {
	out, err := exec.Command("kubectl", "options").CombinedOutput()
	if err != nil {
		t.Skipf("kubectl options: %v", err)
	}
	// "    -n, --namespace='':" or "    --match-server-version=false:"
	line := regexp.MustCompile(`(?m)^\s+(?:(-\w), )?(--[\w-]+)=(.*):$`)
	for _, m := range line.FindAllStringSubmatch(string(out), -1) {
		short, long, def := m[1], m[2], m[3]
		isBool := def == "false" || def == "true"
		for _, name := range []string{short, long} {
			if name == "" {
				continue
			}
			if isBool && !globalBoolFlags[name] {
				t.Errorf("%s is missing from globalBoolFlags", name)
			}
			if !isBool && !globalValueFlags[name] {
				t.Errorf("%s is missing from globalValueFlags", name)
			}
		}
	}
}
