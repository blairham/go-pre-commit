// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package ci

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blairham/go-pre-commit/v4/internal/git"
)

// stagedFor resolves the change in dir against bases, stages it, and returns
// the files a run would check (git.GetStagedFiles, as Main uses) along with
// the change. HEAD is put back when the test ends.
func stagedFor(t *testing.T, dir string, bases []Base) ([]string, Change) {
	t.Helper()
	c, err := ResolveChange(dir, bases)
	if err != nil {
		t.Fatal(err)
	}
	restore, err := Stage(dir, c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if rerr := restore(); rerr != nil {
			t.Error(rerr)
		}
	})
	t.Chdir(dir)
	files, err := git.GetStagedFiles()
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	return files, c
}

// A branch that merged main in partway through: main's commits came in by the
// merge, so they are not the branch's change. The merge base with main's tip
// is that tip, and only the branch's own files are checked.
func TestChangeWithAMergeFromMain(t *testing.T) {
	dir, _, mainTip, _ := forkedRepo(t) // feature has f.txt; main moved on with m.txt
	gitIn(t, dir, "merge", "-q", "--no-edit", "main")
	commit(t, dir, "more feature", map[string]string{"g.txt": "g\n"})

	files, c := stagedFor(t, dir, []Base{{mainTip, "the pull request's base"}})
	if c.Base != mainTip {
		t.Errorf("base %s, want main's tip %s (merged into the branch)", c.Base, mainTip)
	}
	if want := []string{"f.txt", "g.txt"}; !slices.Equal(files, want) {
		t.Errorf("checked %v, want %v: main's m.txt came in by the merge", files, want)
	}
}

// actions/checkout's default for a pull request is GitHub's merge commit
// (refs/pull/N/merge): the branch merged into the base, detached, with the
// base's tip as first parent. Measured against the event's base sha, the
// change is the branch's files and none of main's.
func TestChangeOnGitHubsMergeCommit(t *testing.T) {
	dir, _, mainTip, _ := forkedRepo(t)
	gitIn(t, dir, "checkout", "-q", "--detach", "main")
	gitIn(t, dir, "merge", "-q", "--no-ff", "--no-edit", "feature")
	if parent := gitIn(t, dir, "rev-parse", "HEAD^1"); parent != mainTip {
		t.Fatalf("fixture: merge commit's first parent is %s, want main %s", parent, mainTip)
	}

	files, c := stagedFor(t, dir, []Base{{mainTip, "the pull request's base"}})
	if c.Base != mainTip {
		t.Errorf("base %s, want %s", c.Base, mainTip)
	}
	if want := []string{"f.txt"}; !slices.Equal(files, want) {
		t.Errorf("checked %v, want %v", files, want)
	}
}

// A rename checks the file under its new name; a deletion leaves nothing to
// check and must not trip the run.
func TestChangeWithARenameAndADeletion(t *testing.T) {
	dir := newRepo(t)
	root := commit(t, dir, "root", map[string]string{
		"keep.txt":  "a file long enough that git sees the rename as one\n",
		"gone.txt":  "deleted on the branch\n",
		"other.txt": "untouched\n",
	})
	gitIn(t, dir, "checkout", "-q", "-b", "feature")
	gitIn(t, dir, "mv", "keep.txt", "renamed.txt")
	gitIn(t, dir, "rm", "-q", "gone.txt")
	gitIn(t, dir, "commit", "-q", "-m", "rename and delete")

	files, _ := stagedFor(t, dir, []Base{{root, "--base"}})
	if want := []string{"renamed.txt"}; !slices.Equal(files, want) {
		t.Errorf("checked %v, want %v", files, want)
	}
	if out := gitIn(
		t,
		dir,
		"diff",
		"--staged",
		"--name-status",
	); !slices.Contains(
		strings.Split(out, "\n"),
		"R100\tkeep.txt\trenamed.txt",
	) ||
		!slices.Contains(strings.Split(out, "\n"), "D\tgone.txt") {
		t.Errorf("fixture: staged change is not a rename and a deletion:\n%s", out)
	}
}

// End to end on GitHub's merge commit: main's backlog is not reported, the
// branch's finding is. The pass and the fail differ only in new.txt.
func TestMainOnGitHubsMergeCommit(t *testing.T) {
	for _, tt := range []struct {
		content string
		want    int
	}{{"fine\n", 0}, {"BAD\n", 1}} {
		t.Run(tt.content[:len(tt.content)-1], func(t *testing.T) {
			dir, _, _ := ciRepo(t, tt.content, "")
			mainSHA := gitIn(t, dir, "rev-parse", "main")
			gitIn(t, dir, "checkout", "-q", "--detach", "main")
			gitIn(t, dir, "merge", "-q", "--no-ff", "--no-edit", "feature")

			event := filepath.Join(t.TempDir(), "event.json")
			payload := `{"pull_request":{"base":{"sha":"` + mainSHA + `","ref":"main"}}}`
			if err := os.WriteFile(event, []byte(payload), 0o644); err != nil {
				t.Fatal(err)
			}
			env := map[string]string{"GITHUB_EVENT_NAME": "pull_request", "GITHUB_EVENT_PATH": event}
			if code := mainIn(t, env); code != tt.want {
				t.Errorf("exit %d, want %d", code, tt.want)
			}
		})
	}
}
