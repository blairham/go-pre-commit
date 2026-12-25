# pre-commit-ci

`pre-commit-ci` runs a repository's pre-commit hooks on the change a CI job
checked out, the way a local commit would see that change, and fails when they
fail. It fixes nothing.

It is a second binary, outside the `pre-commit` CLI, so nothing in the
[frozen contract](stability.md#what-is-frozen) changes. It is **experimental**:
it ships in every release archive beside `pre-commit` (not in the Homebrew
formula) and as a GitHub Action at `blairham/go-pre-commit/ci`, and its flags
and the action's inputs may change until blairham/.github's shared CI adopts
it.

## Why it exists

A CI checkout is a clean tree whose HEAD is the change. pre-commit's hooks
expect something else: the change staged on top of HEAD. Asked through
`--from-ref`/`--to-ref` instead, the files are right but some hooks are not:
golangci-lint's upstream hook runs `--new-from-rev HEAD`, which compares the
tree with an identical HEAD and reports nothing, and exits 0. Working around
that took a range-resolution step, a skipped hook, a second hook declared under
an alias with CI-only arguments, and a second run of the action. Each one is a
place where a mistake gives a green check over code nobody checked.

## What it does

1. **Finds where the change starts**: the merge base of HEAD with, in order,
   `--base`, or the GitHub event's pull request base, merge group base, or the
   commit before a push, then the default branch, then `origin/HEAD`. Every
   ref is verified. A shallow clone has its history fetched first. When nothing
   resolves the run fails and lists what it tried. It never falls back to an
   empty range.
2. **Stages the change**: `git reset --soft <merge base>`. HEAD (and the
   branch, if one is checked out) moves to the merge base, and the whole change
   is now staged.
3. **Runs the hooks** with `pre-commit run --show-diff-on-failure`, in the
   ordinary staged-files mode. golangci-lint's `--new-from-rev HEAD` now
   compares against the merge base. No range flags, no `SKIP`, no alias.
4. **Fails** if any hook fails *or changes a file*. pre-commit diffs the whole
   tree around each hook, so a `pass_filenames: false` hook that fixes and
   exits 0 is caught as well. The diff the fixers would have made is printed.
   Nothing is committed or pushed.
5. **Puts HEAD and the index back** at the change's commit. The working tree is
   left as the hooks left it.
6. **Writes a job summary** (`$GITHUB_STEP_SUMMARY`) with the range and how
   many files it held. A run over no files passes too, and only the count tells
   the two apart.

## Usage

```
pre-commit-ci [--base REF] [-- RUN-ARGS...]
```

`RUN-ARGS` go to `pre-commit run`: a hook id, `--hook-stage`, `--verbose`.
Arguments that pick files themselves (`--all-files`, `--files`, `--from-ref`,
`--to-ref`) are refused.

## GitHub Action

`ci/action.yml` installs the release's `pre-commit-ci`, caches hook
environments, and runs it:

```yaml
jobs:
  pre-commit:
    runs-on: ubuntu-latest
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@…
        with:
          fetch-depth: 0 # optional: a shallow clone is deepened, but costs a fetch
      - uses: actions/setup-go@… # only if your hooks build Go
        with:
          go-version-file: go.mod
      - uses: blairham/go-pre-commit/ci@… # pin a commit SHA
```

| Input | Default | Meaning |
|---|---|---|
| `version` | `latest` | go-pre-commit release to install; `pre-commit-ci` ships from `v4.7.3` |
| `cache` | `true` | Cache `~/.cache/pre-commit` between runs |
| `base` | (event) | Ref to measure the change from; empty takes the PR base, the commit before a push, or the default branch |
| `args` | | `RUN-ARGS`, split on whitespace: a hook id, `--hook-stage manual`, `--verbose` |
| `working-directory` | `.` | The repository to check |

Output: `cache-key`, the key hook environments are cached under.

It replaces the whole range-based setup: no step that resolves base and head,
no `SKIP: golangci-lint`, no CI-only alias of the golangci-lint hook, and one
run instead of two. The stock upstream hooks work as they do locally.

GitHub's Marketplace lists only the repository's root action
(`blairham/go-pre-commit`); this one is used by path and is not listed.

## Outside Actions

It also runs outside Actions: `pre-commit-ci --base origin/main` checks your
branch's change as one commit. It refuses to run when the index already has
staged changes, since putting HEAD back resets the index.

Tracking issue: [#332](https://github.com/blairham/go-pre-commit/issues/332).
