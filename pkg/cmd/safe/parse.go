package safe

import "strings"

// Invocation is a kubectl command line broken into the parts a decision needs.
type Invocation struct {
	Verb       string
	Subcommand string
	// Positionals are the non-flag arguments after the verb.
	Positionals []string

	Context    string
	Kubeconfig string
	Cluster    string
	Server     string
	Namespace  string

	AllNamespaces bool
	All           bool
	Selector      string
	Force         bool
	GraceZero     bool
	Files         []string
	Kustomize     string
	DryRun        string
	Help          bool
	Yes           bool

	// Args is what gets passed to kubectl: the input without --yes and -y.
	Args []string
}

// kubectl global flags that take a value, from `kubectl options`.
var globalValueFlags = map[string]bool{
	"--as": true, "--as-group": true, "--as-uid": true, "--as-user-extra": true,
	"--cache-dir": true, "--certificate-authority": true, "--client-certificate": true,
	"--client-key": true, "--cluster": true, "--context": true, "--kubeconfig": true,
	"--kuberc": true, "--log-flush-frequency": true, "--namespace": true, "-n": true,
	"--password": true, "--profile": true, "--profile-output": true, "--proxy-url": true,
	"--request-timeout": true, "--server": true, "-s": true, "--tls-server-name": true,
	"--token": true, "--user": true, "--username": true, "--v": true, "-v": true,
	"--vmodule": true,
}

var globalBoolFlags = map[string]bool{
	"--disable-compression": true, "--insecure-skip-tls-verify": true,
	"--match-server-version": true, "--warnings-as-errors": true,
	"--help": true, "-h": true,
}

// Command flags that take a value and that Parse reads.
var localValueFlags = map[string]bool{
	"--selector": true, "-l": true, "--filename": true, "-f": true,
	"--kustomize": true, "-k": true, "--grace-period": true,
	"--output": true, "-o": true,
}

// Short flags with no value that can be bundled, like -it or -Aw.
const boolShorts = "AhitwRq"

// Parse reads kubectl arguments. It stops interpreting at "--".
func Parse(args []string) Invocation {
	inv := Invocation{Args: make([]string, 0, len(args))}
	// false once a flag sits between the verb and the subcommand, because
	// kubectl may read the next argument as that flag's value.
	subKnown := true

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			inv.Args = append(inv.Args, args[i:]...)
			if inv.Verb == "" && i+1 < len(args) {
				inv.Verb = args[i+1]
			}
			break
		}
		if arg == "--yes" || arg == "-y" {
			inv.Yes = true
			continue
		}
		inv.Args = append(inv.Args, arg)

		if !strings.HasPrefix(arg, "-") || arg == "-" {
			if inv.Verb == "" {
				inv.Verb = arg
				continue
			}
			if len(inv.Positionals) == 0 && subKnown {
				inv.Subcommand = arg
			}
			inv.Positionals = append(inv.Positionals, arg)
			continue
		}

		name, value, hasValue := splitFlag(arg)
		takesValue := globalValueFlags[name] || localValueFlags[name]
		if inv.Verb == "" && !hasValue && !globalBoolFlags[name] && isSingleFlag(arg) {
			// kubectl gives an unknown flag before the verb the next argument.
			takesValue = true
		}
		if takesValue && !hasValue && i+1 < len(args) {
			i++
			value, hasValue = args[i], true
			inv.Args = append(inv.Args, value)
		}
		if inv.Verb != "" && len(inv.Positionals) == 0 &&
			!globalValueFlags[name] && !globalBoolFlags[name] {
			subKnown = false
		}
		inv.setFlag(name, value, hasValue)
	}
	return inv
}

func (inv *Invocation) setFlag(name, value string, hasValue bool) {
	on := !hasValue || value != "false"
	switch name {
	case "--context":
		inv.Context = value
	case "--kubeconfig":
		inv.Kubeconfig = value
	case "--cluster":
		inv.Cluster = value
	case "--server", "-s":
		inv.Server = value
	case "--namespace", "-n":
		inv.Namespace = value
	case "--all-namespaces":
		inv.AllNamespaces = on
	case "--all":
		inv.All = on
	case "--selector", "-l":
		inv.Selector = value
	case "--force":
		inv.Force = on
	case "--grace-period":
		inv.GraceZero = value == "0"
	case "--filename", "-f":
		inv.Files = append(inv.Files, strings.Split(value, ",")...)
	case "--kustomize", "-k":
		inv.Kustomize = value
	case "--dry-run":
		inv.DryRun = "client"
		if hasValue {
			inv.DryRun = value
		}
	case "--help":
		inv.Help = on
	default:
		if isShortBundle(name) {
			inv.AllNamespaces = inv.AllNamespaces || strings.Contains(name, "A")
			inv.Help = inv.Help || strings.Contains(name, "h")
		}
	}
}

// splitFlag separates --name=value, -n=value and -nvalue.
func splitFlag(arg string) (name, value string, hasValue bool) {
	if strings.HasPrefix(arg, "--") {
		name, value, hasValue = strings.Cut(arg, "=")
		return name, value, hasValue
	}
	if len(arg) == 2 || isShortBundle(arg) {
		return arg, "", false
	}
	return arg[:2], strings.TrimPrefix(arg[2:], "="), true
}

func isShortBundle(arg string) bool {
	if len(arg) < 2 || arg[0] != '-' || arg[1] == '-' {
		return false
	}
	for _, c := range arg[1:] {
		if !strings.ContainsRune(boolShorts, c) {
			return false
		}
	}
	return true
}

// isSingleFlag reports whether arg is --name or a lone short flag like -o.
func isSingleFlag(arg string) bool {
	return strings.HasPrefix(arg, "--") || len(arg) == 2
}
