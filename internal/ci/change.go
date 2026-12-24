// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package ci

import (
	"errors"
	"fmt"
	"strings"

	"github.com/blairham/go-pre-commit/v4/internal/git"
)

// remoteDefault is the last candidate for where a change starts: the
// remote's default branch, as `git clone` (and actions/checkout) records it.
var remoteDefault = Base{"origin/HEAD", "origin/HEAD"}

// Change is the commits a run checks: everything between Base, the merge base
// of Head with the branch the change is going into, and Head.
type Change struct {
	Base string
	Head string
	// Why names the ref Base was measured against.
	Why string
}

// ResolveChange finds the change checked out in dir: the merge base of HEAD
// with the first of bases that resolves, then origin/HEAD.
//
// A shallow clone is deepened first, since its merge base is a guess: the
// history that would find the real one is missing. Every ref is verified,
// and when no candidate gives a merge base the error names each one tried and
// why it failed. An unresolvable ref must never turn into an empty range,
// which checks nothing and passes.
func ResolveChange(dir string, bases []Base) (Change, error) {
	if err := unshallow(dir); err != nil {
		return Change{}, err
	}
	head, err := git.CmdOutputInDir(dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return Change{}, fmt.Errorf("HEAD does not name a commit: %w", err)
	}

	var tried []string
	for _, b := range append(bases, remoteDefault) {
		if _, err := git.CmdOutputInDir(dir, "rev-parse", "--verify", "--quiet", b.Ref+"^{commit}"); err != nil {
			tried = append(tried, fmt.Sprintf("%s (%s): not in this clone", b.Ref, b.Why))
			continue
		}
		mb, err := git.CmdOutputInDir(dir, "merge-base", head, b.Ref)
		if err != nil || mb == "" {
			tried = append(tried, fmt.Sprintf("%s (%s): no common history with HEAD", b.Ref, b.Why))
			continue
		}
		return Change{Base: mb, Head: head, Why: b.Why}, nil
	}
	return Change{}, fmt.Errorf("could not find the commit this change starts from; tried:\n  %s",
		strings.Join(tried, "\n  "))
}

// unshallow fetches the rest of the history into a shallow clone in dir.
func unshallow(dir string) error {
	out, err := git.CmdOutputInDir(dir, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return err
	}
	if out != "true" {
		return nil
	}
	fmt.Println("pre-commit-ci: the clone is shallow; fetching its history to find the merge base")
	if _, err := git.CmdOutputInDir(dir, "fetch", "--quiet", "--no-tags", "--unshallow", "origin"); err != nil {
		return fmt.Errorf("the clone is shallow and its history could not be fetched "+
			"(check out with `fetch-depth: 0`): %w", err)
	}
	return nil
}

// errStagedChanges is returned by Stage when the index already differs from
// HEAD: putting HEAD back afterwards would unstage that work.
var errStagedChanges = errors.New("the index has staged changes; commit or unstage them first")

// Stage makes c the staged change in dir: HEAD, and the branch it is on,
// moves to c.Base, while the index and the working tree keep c.Head's
// content. The function it returns puts HEAD and the index back at c.Head and
// leaves the working tree as the hooks left it.
func Stage(dir string, c Change) (restore func() error, err error) {
	if !gitSucceeds(dir, "diff", "--cached", "--quiet") {
		return nil, errStagedChanges
	}
	if _, err := git.CmdOutputInDir(dir, "reset", "--quiet", "--soft", c.Base); err != nil {
		return nil, err
	}
	return func() error {
		_, err := git.CmdOutputInDir(dir, "reset", "--quiet", c.Head)
		return err
	}, nil
}

// gitSucceeds reports whether git, run with args in dir, exits 0.
func gitSucceeds(dir string, args ...string) bool {
	cmd := git.Command(args...)
	cmd.Dir = dir
	cmd.Env = git.NoGitEnv()
	return cmd.Run() == nil
}
