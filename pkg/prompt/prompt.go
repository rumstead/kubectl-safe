package prompt

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/rumstead/kubectl-safe/pkg/cmd/safe"
)

const previewLimit = 5

// Request is what the operator is asked to confirm.
type Request struct {
	Invocation safe.Invocation
	Verdict    safe.Verdict
	Target     safe.Target
	// Preview holds the objects a delete would remove. PreviewErr is set
	// when the dry run failed.
	Preview    []string
	HasPreview bool
	PreviewErr error
}

// Confirm writes the request to out and reads the answer from in.
func Confirm(in io.Reader, out io.Writer, req Request) bool {
	fmt.Fprint(out, render(req)) //nolint:errcheck
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil {
		return false
	}
	answer = strings.TrimSpace(answer)
	if req.Verdict.Tier == safe.TierStrict {
		return answer == strictAnswer(req.Target)
	}
	return strings.EqualFold(answer, "y")
}

// strictAnswer is what the operator types on the strict tier.
func strictAnswer(target safe.Target) string {
	if target.Context == "" {
		return "yes"
	}
	return target.Context
}

func render(req Request) string {
	var b strings.Builder
	row := func(label, value string) {
		fmt.Fprintf(&b, "  %-11s %s\n", label+":", value)
	}

	context := req.Target.Context
	if context == "" {
		context = "<unknown>"
	}
	if req.Target.Server != "" {
		context += " (" + req.Target.Server + ")"
	}
	row("context", context)
	if req.Invocation.Cluster != "" {
		row("cluster", req.Invocation.Cluster+" (from --cluster)")
	}
	row("namespace", namespace(req))
	row("command", "kubectl "+quote(req.Invocation.Args))
	if len(req.Verdict.Reasons) > 0 {
		row("warning", strings.Join(req.Verdict.Reasons, ", "))
	}
	switch {
	case req.PreviewErr != nil:
		row("preview", "failed: "+req.PreviewErr.Error())
	case req.HasPreview:
		row("preview", preview(req.Preview))
	}

	b.WriteString("\n")
	if req.Verdict.Tier == safe.TierStrict {
		fmt.Fprintf(&b, "Type %q to continue: ", strictAnswer(req.Target))
	} else {
		b.WriteString("Continue? [y/N] ")
	}
	return b.String()
}

func namespace(req Request) string {
	switch {
	case req.Invocation.AllNamespaces:
		return "all namespaces"
	case req.Invocation.Namespace != "":
		return req.Invocation.Namespace
	case req.Target.Namespace != "":
		return req.Target.Namespace + " (kubeconfig default)"
	}
	return "default"
}

func preview(names []string) string {
	if len(names) == 0 {
		return "matches no objects"
	}
	shown := names
	if len(shown) > previewLimit {
		shown = shown[:previewLimit]
	}
	out := fmt.Sprintf("would delete %d: %s", len(names), strings.Join(shown, ", "))
	if more := len(names) - len(shown); more > 0 {
		out += fmt.Sprintf(" (%d more)", more)
	}
	return out
}

func quote(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\n\"'") {
			a = strconv.Quote(a)
		}
		quoted[i] = a
	}
	return strings.Join(quoted, " ")
}
