# Contributing

Thanks for looking. This is a personal project with a single maintainer, so the
most useful thing you can do is usually smaller than you think.

## The most valuable contribution is a divergence report

This project has one job: behave like Python pre-commit. So the highest-value
bug report is not "this crashed" — it is **"upstream does X, this does Y"**.

That report is worth more than a patch, because it is the thing this project
cannot generate for itself. A good one is two commands and two outputs:

```console
$ pre-commit run trailing-whitespace --all-files   # this tool
...

$ python -m pre_commit run trailing-whitespace --all-files   # upstream 4.7.0
...
```

Include the versions of both, and the `.pre-commit-config.yaml` if the behavior
depends on it. See [docs/parity.md](docs/parity.md#reporting-a-divergence).

**Divergence is a bug, never a feature.** If you want behavior Python
pre-commit does not have, this is the wrong tracker — asking
[upstream](https://github.com/pre-commit/pre-commit) helps everyone, and if
they ship it, it arrives here as parity work. A PR that adds a flag upstream
does not have will be declined, however good the flag is.

## Before you open a pull request

Open an issue first for anything that is not a small, obvious fix. This is a
single-maintainer project and an unsolicited large PR is likely to sit, or to
be declined for a reason that a five-line issue would have surfaced first.

## Development

Go is pinned in `go.mod` and `.tool-versions` (both must match exactly), and
runtime versions are managed with [asdf](https://asdf-vm.com).

```bash
git clone https://github.com/blairham/go-pre-commit
cd go-pre-commit
asdf install          # optional, if you use asdf
pre-commit install    # or: go run . install

make build            # build/pre-commit
make test             # go test -race ./...
make check            # vet + test + build
```

**There is no `lint` target.** golangci-lint runs as a pre-commit hook on every
commit (reporting what that commit introduces), and CI runs it against the
whole change. `pre-commit install` once and the feedback finds you.

Formatting and linting are pinned as Go tools in `go.mod` — `go tool gofumpt`
and `go tool golangci-lint`, not separately installed binaries — so the version
the hook runs is the version CI runs.

### The parity harness

The claim on the front page is generated, not remembered. `docs/parity.md` is
written from a report produced by the differential suite, which runs this tool
and Python pre-commit against the same inputs and diffs them:

```bash
pip install --require-hashes -r .github/requirements/parity.txt
PARITY_REQUIRE=1 go test -tags=integration -timeout=600s ./test/integration/
```

It pins the upstream version it measures against and refuses any other, so the
number cannot quietly drift. If you change behavior, this suite is the thing
that decides whether you were right.

### Every change comes with a test

**New behavior and bug fixes come with tests in the same pull request.** A fix
adds a test that fails without it; a change that brings behavior in line with
upstream adds a check to the parity suite, which compares the two tools
directly. Say in the pull request how you know the test can fail — the parity
suite has passed over broken behavior before, because a check it needed did not
exist. Changes that cannot be tested this way (docs, CI) say so instead.

### Tests must not touch your real state

Hooks and caches are the whole subject matter here, which makes it very easy to
write a test that quietly eats a developer's `~/.cache/pre-commit` or their git
config. Redirect with `t.TempDir()` and `t.Setenv` — including `PRE_COMMIT_HOME`,
`XDG_CACHE_HOME` and `HOME` — and never assume the temp dir is a safe default.

## Commits and pull requests

- Work on a branch; do not commit to `main`.
- Commit messages explain **why**, not a restatement of the diff.
- Never bypass hooks with `--no-verify`.
- Put `Closes #N` in the PR body for the issues it resolves.
- No AI-attribution trailers in commit messages or PR bodies.
- Commits must be signed.
- Every `.go` file carries the two-line SPDX header (`Apache-2.0`); the
  pre-commit hook fails without it.
- **The pull request title is a [Conventional Commit](https://www.conventionalcommits.org/en/v1.0.0/)**,
  and it is the changelog entry and release-please's proposed version bump:
  the repository squash-merges with the title as the commit subject, and
  release-please reads the subjects. The required **PR title** check fails
  one that is not.

  | Title | Proposed bump | [`CHANGELOG.md`](CHANGELOG.md) |
  |---|---|---|
  | `feat!:` / `fix!:` (any type with `!`) | major | ⚠ Breaking Changes |
  | `feat:` | minor | Added |
  | `fix:` (a compatible security fix too) | patch | Fixed |
  | `perf:` / `revert:` | patch | Performance / Reverted |
  | `docs:` `ci:` `build:` `refactor:` `test:` `chore:` `style:` | none | hidden |

  The text after the colon is the entry, so write it for someone upgrading.
  A `BREAKING CHANGE: …` footer in the PR body also marks it breaking.
- **Releases are release-please's.** Every merge updates one standing pull
  request, `chore(main): release X.Y.Z`, with the next version and its
  `CHANGELOG.md` section. Merging it is the release: it tags `vX.Y.Z`, and
  `release-please.yml` calls `release.yml` to publish it and then move the
  `v4` alias tag. Never tag by hand. A title that went wrong after the merge
  is fixed on the merged
  pull request: add the messages it should have had between
  `BEGIN_COMMIT_OVERRIDE` and `END_COMMIT_OVERRIDE` in its body, **separated
  by blank lines** (one message per line reads as a single message with the
  rest as its body). release-please starts at the first
  `BEGIN_COMMIT_OVERRIDE` anywhere in the body, so never write that word
  elsewhere in a PR body, even in backticks, and the block replaces the
  subject even of a conventional commit. The PR title check on the release
  pull request reads each commit as release-please will and fails on any
  message that is not a Conventional Commit.
- **Versions track upstream parity, and release-please does not know that.**
  `v4.7.x` means parity with Python pre-commit 4.7, so a release's version is
  decided by what it brings to parity, not by commit types alone.
  release-please's proposal is right for the usual release, `fix:` changes
  inside the current parity line (4.7.2 → 4.7.3). When it is not — a `feat:`
  that is still 4.7 parity would propose 4.8.0, and moving to 4.8 parity is a
  deliberate step rather than a side effect of one `feat:` — give a merged
  pull request a commit-override block whose message carries a
  `Release-As: X.Y.Z` footer, after a blank line, in the same message:

  ```
  BEGIN_COMMIT_OVERRIDE
  feat(ci): the merged pull request's title

  Release-As: 4.7.3
  END_COMMIT_OVERRIDE
  ```

  release-please's pull request takes that version on its next run (re-run
  the last Release Please run rather than waiting for a merge). A bare
  `Release-As:` line in a PR body does **nothing**: squash merges here take
  the commits' messages, not the PR body, and release-please reads footers
  from the commit message or an override, never from the rest of the body.
  The blank line is safe because release-please splits an override into
  several messages only where a blank line is followed by a commit type
  (`feat:`, `fix(x):` ...), and `Release-As:` is not one.

## Adding a language backend

Ten of the 21 language backends are implemented but effectively unexercised —
see the [grading table](docs/parity.md#language-support-graded). Moving one of
those rows from "untested" to "proven" is genuinely wanted work, and it is
mostly test-writing rather than implementation. Start by adding it to the
differential suite and seeing what breaks.

## Scope

- **In scope:** parity with Python pre-commit, the platforms we publish
  binaries for, performance, and evidence that any of the above is true.
- **Out of scope:** features upstream does not have, changes to the config
  format, and anything that would make a `.pre-commit-config.yaml` written for
  this tool fail on the Python one.

## The Contributor License Agreement

Contributions require a signed CLA; the text is in [`CLA.md`](CLA.md).

**Why.** The project may need to offer different licensing terms in future.
That is only possible if one party can license the whole work, and copyright
in a contribution stays with its author unless licensed onward.

The CLA does **not** take your copyright. You keep it; you grant a license
broad enough to include sublicensing, and you affirm the work is your own —
including that no employer holds rights to it.

## License

The project is licensed under the [Apache License 2.0](LICENSE); contributions
come in under it and the CLA above.
