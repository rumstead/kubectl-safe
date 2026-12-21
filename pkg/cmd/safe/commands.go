package safe

import (
	"bufio"
	"os"
	"strings"
)

const (
	// KubectlSafeCommands is a csv of commands or a path to a file containing a set of safe commands
	KubectlSafeCommands = "KUBECTL_SAFE_COMMANDS"
	// KubectlUnsafeCommands is a csv of commands or a path to a file containing a set of unsafe commands
	KubectlUnsafeCommands = "KUBECTL_UNSAFE_COMMANDS"
)

var defaultSafeCommands = []string{
	"get", "describe", "explain", "cluster-info", "top", "config", "logs",
	"diff", "completion", "alpha", "api-resources", "api-versions", "plugin",
	"version", "krew", "help", "options", "events", "wait", "kustomize",
	"port-forward",
}

// Read-only subcommands of verbs that otherwise prompt.
var safeSubcommands = map[string][]string{
	"rollout": {"status", "history"},
	"auth":    {"can-i", "whoami"},
	"apply":   {"view-last-applied"},
}

type commandSet map[string]bool

func newCommandSet(cmds ...string) commandSet {
	set := commandSet{}
	for _, c := range cmds {
		if c = strings.TrimSpace(c); c != "" {
			set[c] = true
		}
	}
	return set
}

// isCommandSafe reports whether the verb runs without a prompt.
func isCommandSafe(inv Invocation, lists CommandLists) (bool, error) {
	unsafeEnv, err := parseCommands(KubectlUnsafeCommands)
	if err != nil {
		return false, err
	}
	if len(unsafeEnv) > 0 {
		return !unsafeEnv[inv.Verb], nil
	}
	safeEnv, err := parseCommands(KubectlSafeCommands)
	if err != nil {
		return false, err
	}
	if len(safeEnv) > 0 {
		return safeEnv[inv.Verb], nil
	}

	if newCommandSet(lists.Unsafe...)[inv.Verb] {
		return false, nil
	}
	if newCommandSet(defaultSafeCommands...)[inv.Verb] || newCommandSet(lists.Safe...)[inv.Verb] {
		return true, nil
	}
	return newCommandSet(safeSubcommands[inv.Verb]...)[inv.Subcommand], nil
}

// parseCommands reads env as a path to a file of commands, one per line, or a csv.
func parseCommands(env string) (commandSet, error) {
	value := os.Getenv(env)
	if value == "" {
		return nil, nil
	}
	if info, err := os.Stat(value); err == nil && info.Mode().IsRegular() {
		return getCommandsFromFile(value)
	}
	return newCommandSet(strings.Split(value, ",")...), nil
}

func getCommandsFromFile(name string) (commandSet, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close() //nolint:errcheck

	var cmds []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); !strings.HasPrefix(line, "#") {
			cmds = append(cmds, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return newCommandSet(cmds...), nil
}
