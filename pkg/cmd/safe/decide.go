package safe

import (
	"fmt"
	"os"
	"strings"
)

// Target is the cluster a command would run against.
type Target struct {
	Context   string
	Server    string
	Namespace string
}

type Verdict struct {
	Tier Tier
	// Reasons say why the tier was picked.
	Reasons []string
}

// Resolver looks up the target from the kubeconfig.
type Resolver func(Invocation) (Target, error)

// Kinds whose deletion takes everything under them along.
var wideKinds = map[string]string{
	"namespace": "namespace", "namespaces": "namespace", "ns": "namespace",
	"node": "node", "nodes": "node", "no": "node",
	"customresourcedefinition": "CRD", "customresourcedefinitions": "CRD", "crd": "CRD", "crds": "CRD",
	"persistentvolume": "persistent volume", "persistentvolumes": "persistent volume", "pv": "persistent volume",
}

// Decide picks the tier for an invocation. It only calls resolve when the
// command would otherwise prompt.
func Decide(inv Invocation, cfg Config, resolve Resolver) (Verdict, Target, error) {
	switch {
	case inv.Verb == "":
		return Verdict{TierNone, []string{"no command"}}, Target{}, nil
	case inv.Help:
		return Verdict{TierNone, []string{"help"}}, Target{}, nil
	case inv.DryRun == "client" || inv.DryRun == "server":
		return Verdict{TierNone, []string{"dry run"}}, Target{}, nil
	}
	isSafe, err := isCommandSafe(inv, cfg.Commands)
	if err != nil {
		return Verdict{}, Target{}, err
	}
	if isSafe {
		return Verdict{TierNone, []string{"safe command"}}, Target{}, nil
	}

	target, err := resolve(inv)
	if err != nil {
		return Verdict{TierStrict, []string{fmt.Sprintf("could not resolve the context: %v", err)}}, target, nil
	}
	tier, why := cfg.tierFor(target.Context)
	verdict := Verdict{Tier: tier}
	if why != "" {
		verdict.Reasons = append(verdict.Reasons, why)
	}
	if tier == TierNone {
		return verdict, target, nil
	}
	if risks := risks(inv); len(risks) > 0 {
		verdict.Tier = TierStrict
		verdict.Reasons = append(verdict.Reasons, risks...)
	}
	return verdict, target, nil
}

// risks lists what makes an invocation touch more than one named object.
func risks(inv Invocation) []string {
	var out []string
	if inv.All {
		out = append(out, "--all")
	}
	if inv.AllNamespaces {
		out = append(out, "all namespaces")
	}
	if inv.Selector != "" {
		out = append(out, "selector "+inv.Selector)
	}
	if inv.Force {
		out = append(out, "--force")
	}
	if inv.GraceZero {
		out = append(out, "--grace-period=0")
	}
	for _, f := range inv.Files {
		if info, err := os.Stat(f); err == nil && info.IsDir() {
			out = append(out, f+" is a directory")
		}
	}
	if inv.Kustomize != "" {
		out = append(out, "kustomization "+inv.Kustomize)
	}
	if inv.Verb == "delete" && len(inv.Positionals) > 0 {
		seen := map[string]bool{}
		for _, kind := range strings.Split(inv.Positionals[0], ",") {
			kind, _, _ = strings.Cut(kind, "/")
			kind, _, _ = strings.Cut(kind, ".")
			if wide := wideKinds[strings.ToLower(kind)]; wide != "" && !seen[wide] {
				seen[wide] = true
				out = append(out, "deletes a "+wide)
			}
		}
	}
	return out
}
