// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package ci

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/blairham/go-pre-commit/v4/internal/cli"
	"github.com/blairham/go-pre-commit/v4/internal/gittest"
)

func TestMain(m *testing.M) { os.Exit(gittest.Main(m)) }

// gitIn runs git in dir and returns its trimmed stdout, failing the test on
// an error.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// newRepo is an empty repository on main with an identity of its own.
func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.name", "test")
	gitIn(t, dir, "config", "user.email", "test@example.invalid")
	gitIn(t, dir, "config", "commit.gpgsign", "false")
	return dir
}

// commit writes files (name → content) in dir, commits them and returns the
// commit.
func commit(t *testing.T, dir, msg string, files map[string]string) string {
	t.Helper()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", msg)
	return gitIn(t, dir, "rev-parse", "HEAD")
}

// forkedRepo is main with commits root → mainTip, and the branch feature
// forked at root with one commit, checked out.
func forkedRepo(t *testing.T) (dir, root, mainTip, featureTip string) {
	t.Helper()
	dir = newRepo(t)
	root = commit(t, dir, "root", map[string]string{"a.txt": "a\n"})
	mainTip = commit(t, dir, "main moves on", map[string]string{"m.txt": "m\n"})
	gitIn(t, dir, "checkout", "-q", "-b", "feature", root)
	featureTip = commit(t, dir, "feature", map[string]string{"f.txt": "f\n"})
	return dir, root, mainTip, featureTip
}

func TestEventBases(t *testing.T) {
	tests := []struct {
		name, event, payload string
		want                 []Base
	}{
		{
			name:    "pull request: base sha, then base branch, then default branch",
			event:   "pull_request",
			payload: `{"pull_request":{"base":{"sha":"abc","ref":"release"}},"repository":{"default_branch":"main"}}`,
			want: []Base{
				{"abc", "the pull request's base"},
				{"origin/release", "origin/release"},
				{"origin/main", "origin/main"},
			},
		},
		{
			name:    "push: the commit before it",
			event:   "push",
			payload: `{"before":"def","repository":{"default_branch":"main"}}`,
			want:    []Base{{"def", "the commit before the push"}, {"origin/main", "origin/main"}},
		},
		{
			name:    "push that created the branch: all zeros is no base",
			event:   "push",
			payload: `{"before":"` + zeroSHA + `","repository":{"default_branch":"main"}}`,
			want:    []Base{{"origin/main", "origin/main"}},
		},
		{
			name:    "merge group",
			event:   "merge_group",
			payload: `{"merge_group":{"base_sha":"123"},"repository":{"default_branch":"main"}}`,
			want:    []Base{{"123", "the merge group's base"}, {"origin/main", "origin/main"}},
		},
		{
			name:    "any other event: the default branch",
			event:   "workflow_dispatch",
			payload: `{"repository":{"default_branch":"trunk"}}`,
			want:    []Base{{"origin/trunk", "origin/trunk"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "event.json")
			if err := os.WriteFile(path, []byte(tt.payload), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := EventBases(tt.event, path)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEventBasesOutsideActions(t *testing.T) {
	got, err := EventBases("", "")
	if err != nil || got != nil {
		t.Errorf("got %v, %v; want no bases and no error", got, err)
	}
}

// A payload that cannot be read must fail, never fall back quietly.
func TestEventBasesUnreadable(t *testing.T) {
	if _, err := EventBases("push", filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("missing payload: want an error")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EventBases("push", bad); err == nil {
		t.Error("invalid payload: want an error")
	}
	if _, err := EventBases("push", ""); err == nil {
		t.Error("event name without a payload path: want an error")
	}
}

// The change starts at the merge base, not at the base branch's tip: main's
// own later commits are not part of the feature's change.
func TestResolveChangeUsesMergeBase(t *testing.T) {
	dir, root, mainTip, featureTip := forkedRepo(t)
	c, err := ResolveChange(dir, []Base{{mainTip, "the pull request's base"}})
	if err != nil {
		t.Fatal(err)
	}
	if c.Base != root || c.Head != featureTip || c.Why != "the pull request's base" {
		t.Errorf("got %+v, want base %s head %s", c, root, featureTip)
	}
}

func TestResolveChangeFallsThrough(t *testing.T) {
	dir, root, _, _ := forkedRepo(t)
	c, err := ResolveChange(dir, []Base{
		{"0123456789012345678901234567890123456789", "the commit before the push"},
		{"main", "main"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Base != root || c.Why != "main" {
		t.Errorf("got %+v, want the merge base with main (%s)", c, root)
	}
}

// When nothing resolves the run fails and says what it tried, rather than
// checking an empty range.
func TestResolveChangeNothingResolves(t *testing.T) {
	dir, _, _, _ := forkedRepo(t)
	_, err := ResolveChange(dir, []Base{{"nope", "--base"}})
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{"nope (--base)", "origin/HEAD"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}

// A shallow clone's merge base is a guess, so its history is fetched first.
func TestResolveChangeUnshallows(t *testing.T) {
	up, root, _, _ := forkedRepo(t)
	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, t.TempDir(), "clone", "-q", "--depth", "1", "--no-single-branch", "--branch", "feature",
		"file://"+filepath.ToSlash(up), clone)
	if got := gitIn(t, clone, "rev-parse", "--is-shallow-repository"); got != "true" {
		t.Fatalf("fixture: the clone is not shallow (%s)", got)
	}

	c, err := ResolveChange(clone, []Base{{"origin/main", "origin/main"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := gitIn(t, clone, "rev-parse", "--is-shallow-repository"); got != "false" {
		t.Errorf("still shallow after resolving")
	}
	if c.Base != root {
		t.Errorf("base %s, want the fork point %s", c.Base, root)
	}
}

func TestStage(t *testing.T) {
	dir, root, _, featureTip := forkedRepo(t)
	c := Change{Base: root, Head: featureTip, Why: "main"}
	restore, err := Stage(dir, c)
	if err != nil {
		t.Fatal(err)
	}
	if got := gitIn(t, dir, "rev-parse", "HEAD"); got != root {
		t.Errorf("HEAD %s while staged, want the base %s", got, root)
	}
	if got := gitIn(t, dir, "diff", "--staged", "--name-only"); got != "f.txt" {
		t.Errorf("staged %q, want exactly the change's f.txt", got)
	}

	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if got := gitIn(t, dir, "rev-parse", "HEAD"); got != featureTip {
		t.Errorf("HEAD %s after restore, want %s", got, featureTip)
	}
	if got := gitIn(t, dir, "rev-parse", "feature"); got != featureTip {
		t.Errorf("branch feature at %s after restore, want %s", got, featureTip)
	}
	if got := gitIn(t, dir, "status", "--porcelain"); got != "" {
		t.Errorf("tree not clean after restore:\n%s", got)
	}
}

// Restoring HEAD resets the index, so work already staged would be lost.
func TestStageRefusesStagedChanges(t *testing.T) {
	dir, root, _, featureTip := forkedRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	if _, err := Stage(dir, Change{Base: root, Head: featureTip}); !errors.Is(err, errStagedChanges) {
		t.Errorf("got %v, want errStagedChanges", err)
	}
	if got := gitIn(t, dir, "rev-parse", "HEAD"); got != featureTip {
		t.Errorf("HEAD moved to %s", got)
	}
}

func TestCheckRunArgs(t *testing.T) {
	for _, ok := range [][]string{nil, {"no-bad"}, {"--hook-stage", "manual"}, {"--verbose"}} {
		if err := checkRunArgs(ok); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	for _, bad := range [][]string{{"--all-files"}, {"-a"}, {"--from-ref=x"}, {"--files", "a"}, {"--to-ref", "y"}} {
		if err := checkRunArgs(bad); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
}

func TestSummary(t *testing.T) {
	c := Change{Base: "0123456789abcdef", Head: "fedcba9876543210", Why: "origin/main"}
	pass := Summary(c, []string{"a.go"}, 0)
	for _, want := range []string{"✅", "**1 file**", "`0123456789ab`", "origin/main", "- `a.go`"} {
		if !strings.Contains(pass, want) {
			t.Errorf("passing summary lacks %q:\n%s", want, pass)
		}
	}
	if fail := Summary(c, nil, 1); !strings.Contains(fail, "❌") || !strings.Contains(fail, "**0 files**") {
		t.Errorf("failing summary over no files:\n%s", fail)
	}
}

// ciRepo is a repository whose config forbids the word BAD with a pygrep
// hook. Its main branch already holds a file with BAD in it (the backlog);
// the branch feature, checked out, adds new.txt with content newContent.
func ciRepo(t *testing.T, newContent, extraHook string) (dir, root, featureTip string) {
	t.Helper()
	for _, v := range []string{"HOME", "PRE_COMMIT_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(v, t.TempDir())
	}
	dir = newRepo(t)
	config := "repos:\n- repo: local\n  hooks:\n" +
		"  - id: no-bad\n    name: no BAD\n    entry: BAD\n    language: pygrep\n" + extraHook
	root = commit(t, dir, "root", map[string]string{".pre-commit-config.yaml": config})
	commit(t, dir, "backlog", map[string]string{"old.txt": "BAD\n"})
	gitIn(t, dir, "checkout", "-q", "-b", "feature")
	featureTip = commit(t, dir, "change", map[string]string{"new.txt": newContent})
	t.Chdir(dir)
	return dir, root, featureTip
}

// mainIn runs Main in the current directory with env as the whole of
// GitHub's variables, and returns its exit status.
func mainIn(t *testing.T, env map[string]string, args ...string) int {
	t.Helper()
	getenv := func(k string) string { return env[k] }
	return Main(append(args, "--", "--color=never"), getenv, cli.BuildInfo{})
}

// The backlog on main is not the change's: a clean change passes. The
// positive control beside it shows the same hook failing when the backlog is
// part of the change, so the pass is not a hook that checked nothing.
func TestMainChecksOnlyTheChange(t *testing.T) {
	dir, root, featureTip := ciRepo(t, "fine\n", "")
	summary := filepath.Join(t.TempDir(), "summary.md")

	if code := mainIn(t, map[string]string{"GITHUB_STEP_SUMMARY": summary}, "--base", "main"); code != 0 {
		t.Errorf("clean change against main: exit %d, want 0", code)
	}
	if got := gitIn(t, dir, "rev-parse", "HEAD"); got != featureTip {
		t.Errorf("HEAD %s after the run, want %s", got, featureTip)
	}
	data, err := os.ReadFile(summary)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "**1 file**") || !strings.Contains(string(data), "`new.txt`") {
		t.Errorf("summary does not show the one file checked:\n%s", data)
	}

	if code := mainIn(t, nil, "--base", root); code != 1 {
		t.Errorf("positive control, change including old.txt: exit %d, want 1", code)
	}
}

func TestMainFailsOnAFinding(t *testing.T) {
	ciRepo(t, "BAD\n", "")
	if code := mainIn(t, nil, "--base", "main"); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
}

// The base comes from the pull request's event payload when no --base is
// given.
func TestMainReadsThePullRequestEvent(t *testing.T) {
	dir, _, _ := ciRepo(t, "BAD\n", "")
	mainSHA := gitIn(t, dir, "rev-parse", "main")
	event := filepath.Join(t.TempDir(), "event.json")
	payload := `{"pull_request":{"base":{"sha":"` + mainSHA + `","ref":"main"}}}`
	if err := os.WriteFile(event, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"GITHUB_EVENT_NAME": "pull_request", "GITHUB_EVENT_PATH": event}
	if code := mainIn(t, env); code != 1 {
		t.Errorf("exit %d, want 1 (new.txt has BAD)", code)
	}
}

// A fixer that exits 0 but changes a file still fails the run: CI fixes
// nothing.
func TestMainFailsWhenAHookWouldFix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixer is a sh one-liner")
	}
	fixer := "  - id: append\n    name: append\n    entry: sh -c 'for f; do printf x >> \"$f\"; done' --\n" +
		"    language: system\n"
	ciRepo(t, "fine\n", fixer)
	if code := mainIn(t, nil, "--base", "main"); code != 1 {
		t.Errorf("exit %d, want 1 (the fixer modified new.txt)", code)
	}
}

func TestMainRefusesRangeArgs(t *testing.T) {
	if code := Main(
		[]string{"--", "--all-files"},
		func(string) string { return "" },
		cli.BuildInfo{},
	); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
}
