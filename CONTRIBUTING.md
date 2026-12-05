# Contributing

## Setup after cloning

Run `just init` once after cloning. This configures git to use the project's
`.githooks/` directory (`git config core.hooksPath .githooks`), which activates
a pre-commit hook that blocks accidental direct commits to `master` or `main`.
The recipe is idempotent — running it multiple times is safe.

`just test` and `just doctor` **fail** when `core.hooksPath` has drifted away
from `.githooks`. That drift deactivates every hook in `.githooks/` at once and,
because linked worktrees share one `.git/config`, does so in every worktree
simultaneously. CI cannot see local git config, so this is where drift surfaces.
Repair with `just init`, which is idempotent.

`just init` also installs `.githooks/hooks-drift-tripwire` into the repository's
default hooks directory (`$(git rev-parse --git-common-dir)/hooks`). That is the
directory git falls back to when `core.hooksPath` is unset or points at it —
the shape the drift has taken every time it has been observed — so in the
drifted state the tripwire is exactly what git runs. It **refuses the commit or
the push and writes `core.hooksPath` back to `.githooks`**, so running the same
command again goes through the real hooks (bd gqlc-ofsup). It repairs because the
writer's own restore does not happen when its process is killed inside the
window, and four drifts on record stood until someone noticed. It repairs only
the two observed shapes, and never from `post-checkout`, which fires inside the
spawn's own `git worktree add`. In the healthy state git never
looks in that directory and the tripwire is silent. That is what stops the drift
from depending on someone choosing to run a recipe: it reports at commit and
push time, which is when it matters.

It has to live outside the working tree. A check at the top of
`.githooks/pre-commit` cannot report that `.githooks/` is unwired, because a
dead hook does not run; and a checkout parked on a branch predating a fix has
every *tracked* file at that commit, which is how a detector shipped as a
tracked file came to be inert in the one repository it was written for. The
git common dir is shared by every linked worktree, so one `just init` anywhere
arms all of them, and it is the same directory whichever branch you are parked
on.

Nobody has to remember to run `just init` for it. `just check-hooks` — which
`just test` depends on, and `just test` is what `.githooks/pre-push` runs —
**installs the tripwire itself when it is absent**, and says so on stderr, in the
same spirit as the pinned linter being provisioned rather than demanded. Absence
is what it repairs, since an absent file is unambiguous. Two other states it
reports and leaves alone: a hook this repo did not write squatting one of the
five names, and a marker-bearing copy that fails the behavioural check below.
Installing over either would be overwriting somebody's file on a guess. And it
does *not* repair `core.hooksPath` itself. The tripwire does that, at the moment
git actually runs it, and says so on stderr; `check-hooks` reports the value.

That refusal comes *first*, which bounds the sentence above: in a fresh clone —
`core.hooksPath` unset, nothing installed yet — `check-hooks` exits 1 on the
value and never reaches the install arm, so it installs nothing (measured: rc=1,
0 of 5 installed, a drifted commit lands). `just init` is still the bootstrap.
What the self-heal buys is every *already-initialised* checkout, which is all of
them after this lands.

`check-hooks` holds the installed copy to its behaviour rather than to its bytes:
it runs the five and requires the three blocking arms to refuse and the two
`post-*` arms not to. A file carrying the marker line and nothing else would
otherwise certify itself as installed while gating nothing. Bytes are the wrong
test here because the install is shared while each worktree's copy of the source
sits at its own parked commit — an older copy that still refuses is a working
copy, and reinstalling over it on every push is what byte-equality would demand.

Four limits, stated rather than left to be found. A drift to some *third*
directory is not caught, because git then runs that directory's hooks and never
reaches the tripwire; `just check-hooks` compares the configured value and so
catches any spelling, but only when someone runs it, and the two are layered
deliberately. `git commit --no-verify` skips the tripwire exactly as it skips
the real hooks, so it is a report and a repair, not a lock. The self-heal does
not reach a fresh clone, for the reason given above.
And `check-hooks` runs the five with no arguments and without `GIT_INDEX_FILE`,
so an installed copy can tell the check apart from a real commit: one keying on
that variable refuses when the check runs it, permits when git runs it as
`pre-commit` or `commit-msg`, and leaves `just doctor` printing `ok` (measured).
That is one usable key among several rather than the only door — `$#`, stdin,
`GIT_EDITOR` and `GIT_AUTHOR_*` are equally usable, and `GIT_EXEC_PATH` and
`GIT_PREFIX` are set by git for all five names and do reach the recipe when it
runs from `pre-push`. Executing the hooks removes the accidental shapes — a
stub, a `cp` truncation — and raises the price of a deliberate one.

## Pull request titles drive releases

PRs are squash-merged with the PR title as the commit subject, so the title
must be a Conventional Commit header: `<type>[(scope)][!]: <subject>`, type one
of `feat`, `fix`, `docs`, `test`, `ci`, `chore`, `refactor`, `perf`, `build`,
`revert` — e.g. `fix(fuzz): bound the reference path`. CI's `tidy` job refuses
any other title (`just check-pr-title`), and editing the title re-runs it.
release-please reads these subjects to open the release PR and choose the next
version: while below 1.0, `feat` bumps the patch and a breaking `!` bumps the
minor; `fix`, `perf` and `revert` also release, the other types do not.

## Development

Everything runs through `just`, locally and in CI — same recipes, same pinned
tool versions (see the `justfile`). There is nothing else to install or keep
up to date: every lint/fmt recipe first verifies the pinned golangci-lint in
the gitignored `.bin/` and re-provisions it on any mismatch (~3s), so a
version bump in the justfile propagates to every machine automatically.

- `just test` — build + full suite (unit, golden snapshots, godog TCK)
- `just lint` / `just lint-new` — full static analysis / only the diff vs master
- `just fmt` / `just fmt-check` — gofumpt + gci, fix vs check
- `just tidy-check` — go.mod/go.sum drift
- `just vuln` — govulncheck, over both modules and the `codegen_live` battery

Write new tests in an **external** test package (`package foo_test`) wherever
the test does not need unexported access. govulncheck does not analyse the
in-package test variant, so a dependency only an in-package test imports is
outside its call graph and a *called* vulnerability there does not fail the
gate (ADR 0026). `just vuln` prints how much of the root module is currently in
that blind spot; bd gqlc-m5rc is shrinking it, and `just test-codegen-fence`
already holds the nested `test/data/codegen` module at zero.

The hooks split the same checks by budget: pre-commit blocks master commits and
gates formatting (sub-second); pre-push runs the suite and diff-scoped lint
(seconds); CI is the authoritative gate (`lint`, `test`, `tidy`, `actionlint`
and `govulncheck` are required to merge — the vulnerability job reports on
every PR but only scans when a go.mod/go.sum changed, in either module).
