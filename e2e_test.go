//go:build !windows

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/creack/pty"
)

const fakeKubectl = `#!/bin/sh
case " $* " in
*" config view "*)
	[ -n "$FAKE_RESOLVE_FAIL" ] && { echo "error: cannot locate context" >&2; exit 1; }
	ctx=${FAKE_CONTEXT:-dev}
	prev=
	for a in "$@"; do
		[ "$prev" = "--context" ] && ctx=$a
		prev=$a
	done
	printf '%s\nhttps://%s:6443\n%s\n' "$ctx" "$ctx" "$FAKE_NAMESPACE"
	exit 0;;
*" --dry-run=server -o name "*)
	printf 'pod/a\npod/b\n'
	exit 0;;
esac
echo "RAN: $*"
[ -n "$FAKE_READ_STDIN" ] && echo "STDIN: $(cat)"
exit ${FAKE_EXIT:-0}
`

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "kubectl-safe-e2e")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "kubectl-safe")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(fakeKubectl), 0o755); err != nil {
		panic(err)
	}
	os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")) //nolint:errcheck
	code := m.Run()
	os.RemoveAll(dir) //nolint:errcheck
	os.Exit(code)
}

type result struct {
	stdout, stderr string
	code           int
}

type runOpts struct {
	// typed is what the operator types on the terminal. noTTY runs without one.
	typed  string
	noTTY  bool
	stdin  string
	config string
	env    []string
}

func run(t *testing.T, opts runOpts, args ...string) result {
	t.Helper()
	config := filepath.Join(t.TempDir(), "safe.yaml")
	if err := os.WriteFile(config, []byte(opts.config), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(binary, args...)
	cmd.Stdin = strings.NewReader(opts.stdin)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.Env = append(os.Environ(), "KUBECTL_SAFE_CONFIG="+config, "KUBECTL_SAFE_COMMANDS=", "KUBECTL_UNSAFE_COMMANDS=")
	cmd.Env = append(cmd.Env, opts.env...)
	// a new session, so /dev/tty is the pty below or nothing at all
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if !opts.noTTY {
		ptmx, tty, err := pty.Open()
		if err != nil {
			t.Skipf("no pty: %v", err)
		}
		defer ptmx.Close() //nolint:errcheck
		defer tty.Close()  //nolint:errcheck
		cmd.ExtraFiles = []*os.File{tty}
		cmd.SysProcAttr.Setctty = true
		cmd.SysProcAttr.Ctty = 3
		if _, err := ptmx.WriteString(opts.typed); err != nil {
			t.Fatal(err)
		}
	}
	err := cmd.Run()
	res := result{stdout: stdout.String(), stderr: stderr.String()}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return res
}

func (r result) ran() bool { return strings.Contains(r.stdout, "RAN: ") }

const tiers = `
contexts:
  - {match: "kind-*", tier: none}
  - {match: "*prod*", tier: strict}
`

func TestPrompt(t *testing.T) {
	tests := []struct {
		name       string
		opts       runOpts
		args       string
		wantRan    bool
		wantCode   int
		wantStdout string
		wantStderr []string
	}{
		{name: "SafeVerbRuns", opts: runOpts{noTTY: true}, args: "get pods", wantRan: true},
		{name: "HelpRuns", opts: runOpts{noTTY: true}, args: "delete --help", wantRan: true},
		{name: "DryRunRuns", opts: runOpts{noTTY: true}, args: "delete pod x --dry-run=server", wantRan: true},
		{name: "ReadOnlySubcommandRuns", opts: runOpts{noTTY: true}, args: "rollout status deploy/x", wantRan: true},
		{name: "Confirmed", opts: runOpts{typed: "y\n"}, args: "delete pod x", wantRan: true,
			wantStdout: "RAN: delete pod x\n", wantStderr: []string{"context:    dev (https://dev:6443)", "Continue? [y/N]"}},
		{name: "Declined", opts: runOpts{typed: "n\n"}, args: "delete pod x", wantCode: 1, wantStderr: []string{"Not running command."}},
		{name: "ContextFlagIsShown", opts: runOpts{typed: "n\n"}, args: "--context staging delete pod x", wantCode: 1,
			wantStderr: []string{"context:    staging (https://staging:6443)"}},
		{name: "KubeconfigNamespaceIsShown", opts: runOpts{typed: "n\n", env: []string{"FAKE_NAMESPACE=payments"}}, args: "delete pod x", wantCode: 1,
			wantStderr: []string{"namespace:  payments (kubeconfig default)"}},
		{name: "DryRunNonePrompts", opts: runOpts{typed: "n\n"}, args: "delete pod x --dry-run=none", wantCode: 1},
		{name: "RemoteDryRunPrompts", opts: runOpts{typed: "n\n"}, args: "exec pod -- rm -rf /data --dry-run", wantCode: 1},
		{name: "RemoteYesPromptsAndIsKept", opts: runOpts{typed: "y\n"}, args: "exec pod -- apt-get install -y curl", wantRan: true,
			wantStdout: "RAN: exec pod -- apt-get install -y curl\n"},
		{name: "ValueFlagBeforeVerbInDenylistMode", opts: runOpts{typed: "n\n", env: []string{"KUBECTL_UNSAFE_COMMANDS=delete"}},
			args: "--request-timeout 5s delete pod x", wantCode: 1},
		{name: "YesSkipsPrompt", opts: runOpts{noTTY: true}, args: "delete pod x --yes", wantRan: true, wantStdout: "RAN: delete pod x\n"},
		{name: "NoTerminalRefuses", opts: runOpts{noTTY: true, stdin: "y\n"}, args: "delete pod x", wantCode: 1,
			wantStderr: []string{"no terminal to ask on"}},
		{name: "PipedYesIsNotAnAnswer", opts: runOpts{typed: "n\n", stdin: "y\ny\ny\n"}, args: "delete ns payments", wantCode: 1},
		{name: "PipedManifestReachesKubectl", opts: runOpts{typed: "y\n", stdin: "kind: Pod\n", env: []string{"FAKE_READ_STDIN=1"}},
			args: "apply -f -", wantRan: true, wantStdout: "RAN: apply -f -\nSTDIN: kind: Pod\n"},
		{name: "LocalContextRuns", opts: runOpts{noTTY: true, config: tiers, env: []string{"FAKE_CONTEXT=kind-dev"}}, args: "delete pods --all", wantRan: true},
		{name: "ProdNeedsContextName", opts: runOpts{typed: "y\n", config: tiers, env: []string{"FAKE_CONTEXT=us-prod"}}, args: "delete pod x", wantCode: 1,
			wantStderr: []string{`Type "us-prod" to continue:`}},
		{name: "ProdContextNameTyped", opts: runOpts{typed: "us-prod\n", config: tiers, env: []string{"FAKE_CONTEXT=us-prod"}}, args: "delete pod x", wantRan: true},
		{name: "WideDeleteIsStrictWithPreview", opts: runOpts{typed: "dev\n"}, args: "delete pods --all", wantRan: true,
			wantStdout: "RAN: delete pods --all\n",
			wantStderr: []string{"warning:    --all", "preview:    would delete 2: pod/a, pod/b", `Type "dev" to continue:`}},
		{name: "PreviewOff", opts: runOpts{typed: "dev\n", config: "preview: none"}, args: "delete pods --all", wantRan: true},
		{name: "UnresolvedContextIsStrict", opts: runOpts{typed: "yes\n", env: []string{"FAKE_RESOLVE_FAIL=1"}}, args: "delete pod x", wantRan: true,
			wantStderr: []string{"context:    <unknown>", "could not resolve the context: cannot locate context"}},
		{name: "BadConfigRefuses", opts: runOpts{noTTY: true, config: "defaultTeir: none"}, args: "delete pod x --yes", wantCode: 1,
			wantStderr: []string{"defaultTeir"}},
		{name: "KubectlExitCode", opts: runOpts{noTTY: true, env: []string{"FAKE_EXIT=3"}}, args: "get pods", wantRan: true, wantCode: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := run(t, tt.opts, strings.Fields(tt.args)...)
			if res.ran() != tt.wantRan || res.code != tt.wantCode {
				t.Errorf("ran = %v code = %d, want %v %d\nstdout: %s\nstderr: %s", res.ran(), res.code, tt.wantRan, tt.wantCode, res.stdout, res.stderr)
			}
			if tt.wantStdout != "" && res.stdout != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", res.stdout, tt.wantStdout)
			}
			if !tt.wantRan && res.stdout != "" {
				t.Errorf("stdout = %q, want it empty", res.stdout)
			}
			for _, want := range tt.wantStderr {
				if !strings.Contains(res.stderr, want) {
					t.Errorf("stderr is missing %q in:\n%s", want, res.stderr)
				}
			}
		})
	}
}

func TestPreviewOffSkipsDryRun(t *testing.T) {
	res := run(t, runOpts{typed: "dev\n", config: "preview: none"}, "delete", "pods", "--all")
	if strings.Contains(res.stderr, "preview:") {
		t.Errorf("stderr has a preview with preview: none:\n%s", res.stderr)
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name       string
		opts       runOpts
		args       string
		wantCode   int
		wantStdout string
	}{
		{name: "Safe", args: "check -- get pods", wantStdout: "none: get (safe command)\n"},
		{name: "Confirm", args: "check -- delete pod x", wantCode: 10, wantStdout: "confirm: delete on dev\n"},
		{name: "Strict", args: "check -- delete pods --all -n payments", wantCode: 11, wantStdout: "strict: delete on dev (--all)\n"},
		{name: "YesDoesNotChangeTheVerdict", args: "check -- delete pod x --yes", wantCode: 10, wantStdout: "confirm: delete on dev\n"},
		{name: "JSON", opts: runOpts{config: tiers}, args: "check -o json -- --context us-prod delete pods --all -n payments", wantCode: 11,
			wantStdout: `{"tier":"strict","verb":"delete","context":"us-prod","server":"https://us-prod:6443","namespace":"payments","reasons":["context matches \"*prod*\"","--all"]}` + "\n"},
		{name: "LocalContext", opts: runOpts{config: tiers, env: []string{"FAKE_CONTEXT=kind-dev"}}, args: "check -- delete pod x",
			wantStdout: `none: delete on kind-dev (context matches "kind-*")` + "\n"},
		{name: "BadConfig", opts: runOpts{config: "defaultTeir: none"}, args: "check -- get pods", wantCode: 1},
		{name: "BadFormat", args: "check -o yaml -- get pods", wantCode: 1},
		{name: "CheckPluginIsProxied", args: "check pods", wantCode: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.opts.noTTY = true
			res := run(t, tt.opts, strings.Fields(tt.args)...)
			if res.code != tt.wantCode {
				t.Errorf("code = %d, want %d\nstderr: %s", res.code, tt.wantCode, res.stderr)
			}
			if tt.wantStdout != "" && res.stdout != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", res.stdout, tt.wantStdout)
			}
			if strings.Contains(res.stdout, "RAN: ") && tt.name != "CheckPluginIsProxied" {
				t.Errorf("check ran the command: %s", res.stdout)
			}
		})
	}
}
