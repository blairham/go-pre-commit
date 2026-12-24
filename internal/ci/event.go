// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

// Package ci is pre-commit-ci: it runs a repository's hooks on a change the
// way a local commit would see it, and fails when they fail.
//
// A CI checkout is a clean tree whose HEAD is the change itself, which is not
// what pre-commit's hooks expect: they expect the change staged on top of
// HEAD. Asked through `--from-ref`/`--to-ref` instead, a hook such as
// golangci-lint (`--new-from-rev HEAD`) compares the tree with an identical
// HEAD and reports nothing. So this package moves HEAD to the commit the
// change starts from, leaving the change staged, and runs the hooks exactly
// as a commit would. It never fixes anything: a hook that would change a file
// fails the run, and the diff it would have made is shown.
package ci

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// zeroSHA is the `before` GitHub sends for a push that created the branch.
const zeroSHA = "0000000000000000000000000000000000000000"

// Base is one candidate for the commit a change starts from: a ref, and what
// it is, for the log and the summary.
type Base struct {
	Ref string
	Why string
}

// payload is the part of a GitHub Actions event payload that names where a
// change starts.
type payload struct {
	Before      string `json:"before"`
	PullRequest *struct {
		Base struct {
			SHA string `json:"sha"`
			Ref string `json:"ref"`
		} `json:"base"`
	} `json:"pull_request"`
	MergeGroup *struct {
		BaseSHA string `json:"base_sha"`
	} `json:"merge_group"`
	Repository struct {
		DefaultBranch string `json:"default_branch"`
	} `json:"repository"`
}

// EventBases is the candidates, most specific first, for the commit the
// change of the GitHub event name, with its payload at path, starts from. No
// name and no path (a run outside Actions) gives none.
//
// A payload that cannot be read is an error, not an empty list: falling back
// quietly is how a ranged run ends up checking nothing.
func EventBases(name, path string) ([]Base, error) {
	if path == "" {
		if name != "" {
			return nil, fmt.Errorf("GITHUB_EVENT_NAME is %q but GITHUB_EVENT_PATH is not set", name)
		}
		return nil, nil
	}
	data, err := os.ReadFile(path) // #nosec G304 -- the payload GitHub Actions names
	if err != nil {
		return nil, fmt.Errorf("reading the event payload: %w", err)
	}
	var p payload
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parsing the event payload %s: %w", path, err)
	}
	return p.bases(name), nil
}

// bases is the candidates in p for the change of the event name, most
// specific first, ending with the repository's default branch.
func (p *payload) bases(name string) []Base {
	var bases []Base
	switch name {
	case "pull_request", "pull_request_target":
		if p.PullRequest != nil {
			if sha := p.PullRequest.Base.SHA; sha != "" {
				bases = append(bases, Base{sha, "the pull request's base"})
			}
			if ref := p.PullRequest.Base.Ref; ref != "" {
				bases = append(bases, Base{"origin/" + ref, "origin/" + ref})
			}
		}
	case "merge_group":
		if p.MergeGroup != nil && p.MergeGroup.BaseSHA != "" {
			bases = append(bases, Base{p.MergeGroup.BaseSHA, "the merge group's base"})
		}
	case "push":
		// A branch create or a force push sends all zeros, or a commit this
		// clone does not have; the default branch below then stands in.
		if b := strings.TrimSpace(p.Before); b != "" && b != zeroSHA {
			bases = append(bases, Base{b, "the commit before the push"})
		}
	}
	if db := p.Repository.DefaultBranch; db != "" {
		bases = append(bases, Base{"origin/" + db, "origin/" + db})
	}
	return bases
}
