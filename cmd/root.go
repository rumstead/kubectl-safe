// Package cmd
/*
Copyright © 2022 Ryan Umstead rjumstead@gmail.com

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	osexec "os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/rumstead/kubectl-safe/pkg/cmd/safe"
	"github.com/rumstead/kubectl-safe/pkg/exec"
	"github.com/rumstead/kubectl-safe/pkg/prompt"
)

// ExitCode is an error that only carries the process exit code.
type ExitCode int

func (e ExitCode) Error() string { return fmt.Sprintf("exit code %d", int(e)) }

const (
	exitDeclined = ExitCode(1)
	// check mode exit codes for the confirm and strict tiers.
	exitConfirm = ExitCode(10)
	exitStrict  = ExitCode(11)
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:                "safe",
	Args:               cobra.ArbitraryArgs,
	DisableFlagParsing: true,
	SilenceUsage:       true,
	SilenceErrors:      true,
	Short:              "A kubectl plugin to prevent shooting yourself in the foot with edit commands",
	Long:               "A kubectl plugin to prevent shooting yourself in the foot with edit commands",
	RunE: func(cmd *cobra.Command, args []string) error {
		// Handle shell completion: proxy __complete to kubectl
		if len(args) > 0 && (args[0] == "__complete" || args[0] == "__completeNoDesc") {
			return exec.KubeCtl(args)
		}
		if format, checked, ok := checkArgs(args); ok {
			return check(os.Stdout, format, checked)
		}
		return run(args)
	},
}

func run(args []string) error {
	inv := safe.Parse(args)
	cfg, err := safe.LoadConfig()
	if err != nil {
		return err
	}
	verdict, target, err := safe.Decide(inv, cfg, exec.ResolveTarget)
	if err != nil {
		return err
	}
	if verdict.Tier != safe.TierNone && !inv.Yes {
		tty, err := exec.OpenTTY()
		if err != nil {
			return fmt.Errorf("%s needs confirmation and there is no terminal to ask on, pass --yes to run it anyway", inv.Verb)
		}
		req := prompt.Request{Invocation: inv, Verdict: verdict, Target: target}
		if wantsPreview(inv, cfg, verdict) {
			req.HasPreview = true
			req.Preview, req.PreviewErr = exec.PreviewDelete(inv)
		}
		confirmed := prompt.Confirm(tty, os.Stderr, req)
		_ = tty.Close()
		if !confirmed {
			fmt.Fprintln(os.Stderr, "Not running command.")
			return exitDeclined
		}
	}
	return passExitCode(exec.KubeCtl(inv.Args))
}

func wantsPreview(inv safe.Invocation, cfg safe.Config, verdict safe.Verdict) bool {
	if inv.Verb != "delete" || inv.DryRun != "" {
		return false
	}
	for _, f := range inv.Files {
		if f == "-" {
			// the dry run would drain the stdin the real run needs
			return false
		}
	}
	return cfg.Preview == safe.PreviewAlways ||
		(cfg.Preview == safe.PreviewStrict && verdict.Tier == safe.TierStrict)
}

// passExitCode keeps kubectl's exit code where KubeCtl runs it as a child.
func passExitCode(err error) error {
	var exitErr *osexec.ExitError
	if errors.As(err, &exitErr) {
		return ExitCode(exitErr.ExitCode())
	}
	return err
}

// checkArgs recognizes `check [-o json|text] -- <kubectl args>`.
func checkArgs(args []string) (format string, checked []string, ok bool) {
	if len(args) == 0 || args[0] != "check" {
		return "", nil, false
	}
	rest := args[1:]
	format = "text"
	switch {
	case len(rest) >= 2 && (rest[0] == "-o" || rest[0] == "--output"):
		format, rest = rest[1], rest[2:]
	case len(rest) >= 1 && strings.HasPrefix(rest[0], "-o="):
		format, rest = strings.TrimPrefix(rest[0], "-o="), rest[1:]
	case len(rest) >= 1 && strings.HasPrefix(rest[0], "--output="):
		format, rest = strings.TrimPrefix(rest[0], "--output="), rest[1:]
	}
	if len(rest) == 0 || rest[0] != "--" {
		return "", nil, false
	}
	return format, rest[1:], true
}

type checkResult struct {
	Tier      safe.Tier `json:"tier"`
	Verb      string    `json:"verb"`
	Context   string    `json:"context,omitempty"`
	Server    string    `json:"server,omitempty"`
	Namespace string    `json:"namespace,omitempty"`
	Reasons   []string  `json:"reasons"`
}

// check prints the verdict for args without running them.
func check(out io.Writer, format string, args []string) error {
	if format != "text" && format != "json" {
		return fmt.Errorf("check output %q is not text or json", format)
	}
	inv := safe.Parse(args)
	cfg, err := safe.LoadConfig()
	if err != nil {
		return err
	}
	verdict, target, err := safe.Decide(inv, cfg, exec.ResolveTarget)
	if err != nil {
		return err
	}
	namespace := inv.Namespace
	if namespace == "" {
		namespace = target.Namespace
	}
	result := checkResult{
		Tier: verdict.Tier, Verb: inv.Verb,
		Context: target.Context, Server: target.Server, Namespace: namespace,
		Reasons: append([]string{}, verdict.Reasons...),
	}
	if format == "json" {
		if err := json.NewEncoder(out).Encode(result); err != nil {
			return err
		}
	} else {
		line := fmt.Sprintf("%s: %s", result.Tier, inv.Verb)
		if result.Context != "" {
			line += " on " + result.Context
		}
		if len(result.Reasons) > 0 {
			line += " (" + strings.Join(result.Reasons, ", ") + ")"
		}
		fmt.Fprintln(out, line) //nolint:errcheck
	}
	switch verdict.Tier {
	case safe.TierConfirm:
		return exitConfirm
	case safe.TierStrict:
		return exitStrict
	}
	return nil
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() error {
	return rootCmd.Execute()
}
