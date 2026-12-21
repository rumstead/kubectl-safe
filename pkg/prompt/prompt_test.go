package prompt

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/rumstead/kubectl-safe/pkg/cmd/safe"
)

func TestConfirm(t *testing.T) {
	prod := safe.Target{Context: "prod"}
	tests := []struct {
		name   string
		tier   safe.Tier
		target safe.Target
		answer string
		want   bool
	}{
		{"ConfirmY", safe.TierConfirm, prod, "y\n", true},
		{"ConfirmUpperY", safe.TierConfirm, prod, " Y \n", true},
		{"ConfirmN", safe.TierConfirm, prod, "n\n", false},
		{"ConfirmEmpty", safe.TierConfirm, prod, "\n", false},
		{"ConfirmEOF", safe.TierConfirm, prod, "", false},
		{"ConfirmManifestLine", safe.TierConfirm, prod, "apiVersion: v1\n", false},
		{"StrictContextName", safe.TierStrict, prod, "prod\n", true},
		{"StrictY", safe.TierStrict, prod, "y\n", false},
		{"StrictWrongCase", safe.TierStrict, prod, "PROD\n", false},
		{"StrictUnknownContext", safe.TierStrict, safe.Target{}, "yes\n", true},
		{"StrictUnknownContextEmpty", safe.TierStrict, safe.Target{}, "\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := Request{Verdict: safe.Verdict{Tier: tt.tier}, Target: tt.target}
			var out bytes.Buffer
			if got := Confirm(strings.NewReader(tt.answer), &out, req); got != tt.want {
				t.Errorf("Confirm(%q) = %v, want %v", tt.answer, got, tt.want)
			}
		})
	}
}

func TestRender(t *testing.T) {
	names := []string{"pod/a", "pod/b", "pod/c", "pod/d", "pod/e", "pod/f", "pod/g"}
	tests := []struct {
		name string
		req  Request
		want []string
	}{
		{
			name: "Strict",
			req: Request{
				Invocation: safe.Parse([]string{"delete", "pods", "-l", "app=api server", "-n", "payments"}),
				Verdict:    safe.Verdict{Tier: safe.TierStrict, Reasons: []string{"selector app=api", "--force"}},
				Target:     safe.Target{Context: "prod", Server: "https://10.0.0.1:6443", Namespace: "other"},
				HasPreview: true, Preview: names,
			},
			want: []string{
				"context:    prod (https://10.0.0.1:6443)\n",
				"namespace:  payments\n",
				`command:    kubectl delete pods -l "app=api server" -n payments` + "\n",
				"warning:    selector app=api, --force\n",
				"preview:    would delete 7: pod/a, pod/b, pod/c, pod/d, pod/e (2 more)\n",
				`Type "prod" to continue: `,
			},
		},
		{
			name: "Confirm",
			req: Request{
				Invocation: safe.Parse([]string{"delete", "pod", "x"}),
				Verdict:    safe.Verdict{Tier: safe.TierConfirm},
				Target:     safe.Target{Context: "dev", Namespace: "team-a"},
			},
			want: []string{"context:    dev\n", "namespace:  team-a (kubeconfig default)\n", "Continue? [y/N] "},
		},
		{
			name: "UnknownContext",
			req:  Request{Invocation: safe.Parse([]string{"delete", "pods", "-A"}), Verdict: safe.Verdict{Tier: safe.TierStrict}},
			want: []string{"context:    <unknown>\n", "namespace:  all namespaces\n", `Type "yes" to continue: `},
		},
		{
			name: "ClusterOverride",
			req:  Request{Invocation: safe.Parse([]string{"--cluster", "other", "delete", "pod", "x"}), Verdict: safe.Verdict{Tier: safe.TierConfirm}},
			want: []string{"cluster:    other (from --cluster)\n", "namespace:  default\n"},
		},
		{
			name: "PreviewEmpty",
			req:  Request{Verdict: safe.Verdict{Tier: safe.TierStrict}, HasPreview: true},
			want: []string{"preview:    matches no objects\n"},
		},
		{
			name: "PreviewFailed",
			req:  Request{Verdict: safe.Verdict{Tier: safe.TierStrict}, HasPreview: true, PreviewErr: errors.New("forbidden")},
			want: []string{"preview:    failed: forbidden\n"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := render(tt.req)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("render() is missing %q in:\n%s", want, got)
				}
			}
		})
	}
	if got := render(tests[1].req); strings.Contains(got, "warning:") || strings.Contains(got, "preview:") {
		t.Errorf("render() shows empty rows:\n%s", got)
	}
}
