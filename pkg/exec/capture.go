package exec

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/rumstead/kubectl-safe/pkg/cmd/safe"
)

const captureTimeout = 15 * time.Second

// Capture runs kubectl and returns its stdout.
func Capture(args ...string) (string, error) {
	path, err := exec.LookPath("kubectl")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), captureTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); msg != "" {
			return "", fmt.Errorf("%s", strings.TrimPrefix(msg, "error: "))
		}
		return "", err
	}
	return stdout.String(), nil
}

const targetTemplate = `{.contexts[0].name}{"\n"}{.clusters[0].cluster.server}{"\n"}{.contexts[0].context.namespace}{"\n"}`

// ResolveTarget reads the context, server and namespace the invocation
// selects from the kubeconfig.
func ResolveTarget(inv safe.Invocation) (safe.Target, error) {
	var args []string
	if inv.Kubeconfig != "" {
		args = append(args, "--kubeconfig", inv.Kubeconfig)
	}
	if inv.Context != "" {
		args = append(args, "--context", inv.Context)
	}
	args = append(args, "config", "view", "--minify", "-o", "jsonpath="+targetTemplate)
	out, err := Capture(args...)
	if err != nil {
		return safe.Target{Context: inv.Context, Server: inv.Server}, err
	}
	lines := strings.Split(out, "\n")
	for len(lines) < 3 {
		lines = append(lines, "")
	}
	target := safe.Target{Context: lines[0], Server: lines[1], Namespace: lines[2]}
	if inv.Server != "" {
		target.Server = inv.Server
	}
	return target, nil
}

// PreviewDelete lists the objects a delete would remove, using a server dry run.
func PreviewDelete(inv safe.Invocation) ([]string, error) {
	args := append(append([]string{}, inv.Args...), "--dry-run=server", "-o", "name")
	out, err := Capture(args...)
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}
