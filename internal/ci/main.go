// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package ci

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/blairham/go-pre-commit/v4/internal/cli"
	"github.com/blairham/go-pre-commit/v4/internal/config"
	"github.com/blairham/go-pre-commit/v4/internal/git"
)

const usage = `usage: pre-commit-ci [--base REF] [-- RUN-ARGS...]

Runs the repository's pre-commit hooks on the change checked out, the way a
local commit would see it, and fails when they fail. Nothing is fixed: a hook
that would change a file fails the run, and the diff it would have made is
shown.

The change starts at the merge base of HEAD with --base, or, in GitHub
Actions, with the pull request's base, the commit before the push, or the
default branch. RUN-ARGS go to ` + "`pre-commit run`" + ` (a hook id,
--hook-stage, --verbose, ...).

options:
  --base REF   measure the change from the merge base with REF
  --version    print the version and exit
`

// rangeArgs are the run arguments that choose files themselves, which would
// undo what pre-commit-ci is for.
var rangeArgs = []string{"-a", "--all-files", "--files", "--from-ref", "--to-ref", "-s", "--source", "-o", "--origin"}

// Main is pre-commit-ci with args, reading GitHub Actions' variables through
// getenv, and returns its exit status: pre-commit run's, or 1 when the change
// cannot be found.
func Main(args []string, getenv func(string) string, build cli.BuildInfo) int {
	fs := flag.NewFlagSet("pre-commit-ci", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	base := fs.String("base", "", "")
	version := fs.Bool("version", false, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	if *version {
		fmt.Println("pre-commit-ci " + config.Version)
		return 0
	}
	runArgs := fs.Args()
	if err := checkRunArgs(runArgs); err != nil {
		return fail(getenv, err)
	}

	root, err := git.GetRoot()
	if err != nil {
		return fail(getenv, err)
	}
	bases := []Base{{*base, "--base"}}
	if *base == "" {
		if bases, err = EventBases(getenv("GITHUB_EVENT_NAME"), getenv("GITHUB_EVENT_PATH")); err != nil {
			return fail(getenv, err)
		}
	}
	change, err := ResolveChange(root, bases)
	if err != nil {
		return fail(getenv, err)
	}

	restore, err := Stage(root, change)
	if err != nil {
		return fail(getenv, err)
	}
	defer func() {
		if rerr := restore(); rerr != nil {
			fmt.Fprintf(os.Stderr, "pre-commit-ci: could not put HEAD back at %s: %v\n", change.Head, rerr)
		}
	}()

	files, err := git.GetStagedFiles()
	if err != nil {
		return fail(getenv, err)
	}
	fmt.Printf("pre-commit-ci: checking %d %s changed between %s (merge base with %s) and %s\n",
		len(files), plural(len(files), "file", "files"), short(change.Base), change.Why, short(change.Head))

	code := cli.Run(append([]string{"run", "--show-diff-on-failure"}, withColor(runArgs)...), build)

	if path := getenv("GITHUB_STEP_SUMMARY"); path != "" {
		if err := appendFile(path, Summary(change, files, code)); err != nil {
			fmt.Fprintf(os.Stderr, "pre-commit-ci: writing the job summary: %v\n", err)
		}
	}
	return code
}

// checkRunArgs refuses run arguments that pick the files themselves.
func checkRunArgs(args []string) error {
	for _, a := range args {
		name, _, _ := strings.Cut(a, "=")
		for _, r := range rangeArgs {
			if name == r {
				return fmt.Errorf("%s chooses the files itself; pre-commit-ci checks the change it resolves", r)
			}
		}
	}
	return nil
}

// withColor is args with --color=always added unless they choose a color:
// the Actions log renders it, as the composite action's run line assumes.
func withColor(args []string) []string {
	for _, a := range args {
		if a == "--color" || strings.HasPrefix(a, "--color=") {
			return args
		}
	}
	return append([]string{"--color=always"}, args...)
}

// fail reports err, as a workflow error annotation under GitHub Actions, and
// returns 1.
func fail(getenv func(string) string, err error) int {
	msg := "pre-commit-ci: " + err.Error()
	if getenv("GITHUB_ACTIONS") == "true" {
		// An annotation is one line; %0A is its escaped newline.
		msg = "::error title=pre-commit-ci::" + strings.ReplaceAll(err.Error(), "\n", "%0A")
	}
	fmt.Fprintln(os.Stderr, msg)
	return 1
}

// appendFile appends s to the file at path, creating it if need be.
func appendFile(path, s string) error {
	// #nosec G304 -- the summary file GitHub Actions names
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(s); err != nil {
		return errors.Join(err, f.Close())
	}
	return f.Close()
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
