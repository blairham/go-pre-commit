#!/usr/bin/env bash
# Spike for #332: does running hooks on a PR as a staged change (HEAD = merge
# base, index = PR head) make the stock hooks ask the right question?
#
# Throwaway measurement, not product code. Every expectation is asserted, and
# each "nothing reported" claim has a positive control beside it that shows
# the same instrument reporting something.
set -uo pipefail

export GIT_AUTHOR_NAME=spike GIT_AUTHOR_EMAIL=spike@example.invalid
export GIT_COMMITTER_NAME=spike GIT_COMMITTER_EMAIL=spike@example.invalid
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

fail=0
check() { # check <description> <command...>
  local desc="$1"; shift
  if "$@"; then echo "PASS: $desc"; else echo "FAIL: $desc"; fail=1; fi
}
has() { grep -qF -- "$2" "$1"; }
lacks() { ! grep -qF -- "$2" "$1"; }
section() { echo; echo "================ $* ================"; }

fx="${RUNNER_TEMP:-$(mktemp -d)}/fixture"
logs="${RUNNER_TEMP:-$(mktemp -d)}/logs"
rm -rf "$fx" "$logs"; mkdir -p "$fx" "$logs"
cd "$fx" || exit 2
git init -q -b main .

# --- root: tooling only -----------------------------------------------------
go mod init example.com/fixture >/dev/null 2>&1
cat > .golangci.yml <<'EOF'
version: "2"
linters:
  default: none
  enable: [errcheck]
formatters:
  enable: [gofmt]
EOF
cat > .pre-commit-config.yaml <<'EOF'
repos:
  - repo: https://github.com/pre-commit/pre-commit-hooks
    rev: v6.0.0
    hooks:
      - id: end-of-file-fixer
  - repo: https://github.com/golangci/golangci-lint
    rev: v2.14.0
    hooks:
      - id: golangci-lint
EOF
git add -A && git commit -qm root
root=$(git rev-parse HEAD)

# --- base: the backlog already on main --------------------------------------
cat > old.go <<'EOF'
package fixture

import "os"

func Old() { os.Remove("old") }
EOF
git add -A && git commit -qm base
base=$(git rev-parse HEAD)

# --- pr: one unfixable finding, one fixable format issue, one EOF issue -----
git checkout -qb pr
cat > new_err.go <<'EOF'
package fixture

import "os"

func New() { os.Remove("new") }
EOF
printf 'package fixture\n\nfunc  Fmt()   {\n}\n' > new_fmt.go
printf 'no trailing newline' > notes.txt
git add -A && git commit -qm pr
pr=$(git rev-parse HEAD)
echo "root=$root base=$base pr=$pr"

# Install hook environments once so the per-experiment logs are about runs.
pre-commit install-hooks > "$logs/install.log" 2>&1 || { cat "$logs/install.log"; exit 2; }

reset_to() { git checkout -qf pr && git reset -q --hard "$pr" && git clean -qfdx -e .cache && git reset -q --soft "$1"; }

# --- A: today's CI shape (control: reproduces the known hole) ---------------
section "A: clean PR checkout, ranged run (today's CI)"
git checkout -qf pr && git reset -q --hard "$pr"
pre-commit run golangci-lint --from-ref "$base" --to-ref "$pr" > "$logs/A.log" 2>&1; echo "exit=$?" >> "$logs/A.log"
cat "$logs/A.log"
check "A: golangci-lint does not see the PR's new finding (the hole)" lacks "$logs/A.log" "new_err.go"

# --- D: positive control — the instrument can see old.go --------------------
section "D: staged against root (old.go is part of the change)"
reset_to "$root"
git diff --staged --name-only | sort > "$logs/D.staged"
pre-commit run golangci-lint > "$logs/D.log" 2>&1; echo "exit=$?" >> "$logs/D.log"
cat "$logs/D.staged" "$logs/D.log"
check "D: golangci-lint reports old.go when it is in the change" has "$logs/D.log" "old.go"
check "D: and new_err.go" has "$logs/D.log" "new_err.go"

# --- B: the proposal — staged against the merge base ------------------------
section "B: soft reset to merge base, normal run"
reset_to "$(git merge-base main "$pr")"
git diff --staged --name-only | sort > "$logs/B.staged"
printf 'new_err.go\nnew_fmt.go\nnotes.txt\n' > "$logs/B.expected"
pre-commit run > "$logs/B.log" 2>&1; echo "exit=$?" >> "$logs/B.log"
git diff --name-only | sort > "$logs/B.fixed"
cat "$logs/B.staged" "$logs/B.log"; echo "-- fixed (worktree vs index):"; cat "$logs/B.fixed"
check "B: staged files are exactly the PR's files" cmp -s "$logs/B.staged" "$logs/B.expected"
check "B: the run fails" lacks "$logs/B.log" "exit=0"
check "B: golangci-lint reports the PR's new finding" has "$logs/B.log" "new_err.go"
check "B: golangci-lint does not replay the backlog (old.go)" lacks "$logs/B.log" "old.go"
check "B: the format fix is visible in git status" has "$logs/B.fixed" "new_fmt.go"
check "B: the EOF fix is visible in git status" has "$logs/B.fixed" "notes.txt"
check "B: new_fmt.go is gofmt-clean after the run" test -z "$(gofmt -l new_fmt.go)"
grep -n "files were modified" "$logs/B.log" || echo "(no 'files were modified' lines)"

# --- C: second pass on the fixed tree converges -----------------------------
section "C: stage the fixes, run again"
git add -A
pre-commit run > "$logs/C.log" 2>&1; echo "exit=$?" >> "$logs/C.log"
git diff --name-only > "$logs/C.fixed"
cat "$logs/C.log"; echo "-- fixed:"; cat "$logs/C.fixed"
check "C: second pass modifies nothing (fixers converged)" test ! -s "$logs/C.fixed"
check "C: the unfixable finding still fails the run" has "$logs/C.log" "new_err.go"
check "C: still no backlog" lacks "$logs/C.log" "old.go"

# --- E: the fix becomes a commit on top of the real PR head -----------------
section "E: move HEAD back to the PR head and commit the fixes"
git reset -q --soft "$pr"
git diff --staged --stat > "$logs/E.stat"
cat "$logs/E.stat"
check "E: the fix commit touches only the fixed files" test "$(git diff --staged --name-only | sort | tr '\n' ' ')" = "new_fmt.go notes.txt "

echo
if [ "$fail" -eq 0 ]; then echo "SPIKE: all checks passed"; else echo "SPIKE: some checks failed"; fi
exit "$fail"
