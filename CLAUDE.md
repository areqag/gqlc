# Project Instructions for AI Agents

This file provides instructions and context for AI coding agents working on this project.

<!-- BEGIN BEADS INTEGRATION v:1 profile:minimal hash:7510c1e2 -->
## Beads Issue Tracker

This project uses **bd (beads)** for issue tracking. Run `bd prime` to see full workflow context and commands.

### Quick Reference

```bash
bd ready              # Find available work
bd show <id>          # View issue details
bd update <id> --claim  # Claim work
bd close <id>         # Complete work
```

### Rules

- Use `bd` for ALL task tracking — do NOT use TodoWrite, TaskCreate, or markdown TODO lists
- Run `bd prime` for detailed command reference and session close protocol
- Use `bd remember` for persistent knowledge — do NOT use MEMORY.md files

**Architecture in one line:** issues live in a local Dolt DB; sync uses `refs/dolt/data` on your git remote; `.beads/issues.jsonl` is a passive export. See https://github.com/gastownhall/beads/blob/main/docs/SYNC_CONCEPTS.md for details and anti-patterns.

## Session Completion

**When ending a work session**, you MUST complete ALL steps below. Work is NOT complete until `git push` succeeds.

**MANDATORY WORKFLOW:**

1. **File issues for remaining work** - Create issues for anything that needs follow-up
2. **Run quality gates** (if code changed) - Tests, linters, builds
3. **Update issue status** - Close finished work, update in-progress items
4. **PUSH TO REMOTE** - This is MANDATORY:
   ```bash
   git pull --rebase
   git push
   git status  # MUST show "up to date with origin"
   ```
5. **Clean up** - Prune remote branches. Do NOT run `git stash clear`: every worktree of this repo shares ONE stash namespace, so it deletes other sessions' uncommitted work
6. **Verify** - All changes committed AND pushed
7. **Hand off** - Provide context for next session

**CRITICAL RULES:**
- Work is NOT complete until `git push` succeeds
- NEVER stop before pushing - that leaves work stranded locally
- NEVER say "ready to push when you are" - YOU must push
- If push fails, resolve and retry until it succeeds
<!-- END BEADS INTEGRATION -->

## Querying the bd ledger

`bd list` applies a **status filter** and a **row cap**, and they are two
separate defaults. `-n 0` (`--limit 0`) disables only the second. It reads as
the unfilter and is not one.

- **When you mean every bead, write `bd list --all --json -n 0`.** Measured
  2026-08-23: `bd list -n 0 --json` returned 261 rows and silently omitted 514
  closed ones. This flipped a real diagnosis — an audit reported that PR #1122
  had never had a review bead when it had had two, both closed, and *absent* and
  *closed* call for opposite repairs.
- **`--status open` means the literal status `open`,** not "not closed". It
  excludes `in_progress` and `blocked`.
- **State the status set and the row cap explicitly at every scripted call
  site.** The row cap is disclosed on **stderr** even under `--json`, and every
  scripted call site here redirects `2>/dev/null`, so a silent stderr is not
  evidence that nothing was capped. The status filter is not disclosed at all.
- `bd show <id> --json` returns an **array**; use `.[0]`. It does resolve closed
  beads, so it is a safe way to test whether an id exists.
- **`bd list --long --json` and `bd show --json` name the same dependency
  edge with different keys.** Measured 2026-09-10: a list edge is
  `{issue_id, depends_on_id, type, ...}` — the blocker is `.depends_on_id`,
  the kind `.type` — while a show edge is the blocker's full issue inlined,
  with `.id` and `.dependency_type`. Neither side's names exist on the other,
  so a filter written for one matches nothing against the other and returns a
  confident false zero (`select(.dependency_type=="blocks")` over list edges
  reads 0 against 232 real `blocks` edges). For "is anything blocked behind
  this bead", prefer `dependent_count > 0`, which needs no edge-walking.
  Otherwise build the positive control first: take one pair independently
  confirmed with `bd show` and assert your query finds it before trusting its
  zeros.

Full measurements, the deployed-bd contract, and an audit of this repository's
own call sites: [docs/bd-ledger-queries.md](docs/bd-ledger-queries.md).

## Writing to the bd ledger

- **`✓ Updated issue` means accepted, not changed.** An update that moves nothing
  prints the same line. Read the field back — for routability, with `bd ready`.
- **A refused `bd update` prints nothing on stdout.** It exits non-zero, puts the
  reason on stderr alone, and discards the *whole* command, so one bad flag takes
  the valid fields beside it. Drop stderr and ignore the exit status and a
  refusal is indistinguishable from a silent no-op. `-l` is the common trigger:
  labels on `update` are `--add-label` / `--set-labels`; `-l` is `bd create`'s.
- **Name one bead per `bd update` whose success you check by exit status.** Given
  several ids it is best-effort — it exits 0 having skipped the ones it could not
  resolve. `bd close` differs: it refuses the whole command and writes nothing.
- **The ~65535-byte record ceiling was retired from this ledger on 2026-09-14.**
  Until then, a bead whose serialised record passed ~65535 bytes stopped
  accepting `bd update` forever — every write first records the *whole previous
  bead* as JSON into a `TEXT` column, so the size of your write was irrelevant
  and shrinking the notes did not recover it. Both halves are `LONGTEXT` here
  now: `events.old_value`/`new_value`, and the eleven large-content columns on
  `issues`, `wisps` and `comments`. **So do not ration what you write into a
  bead** — that caution has already cost at least one agent's evidence, and the
  thing it was protecting against is gone.
- **A fresh clone does not inherit that fix, so ask rather than assume.** The
  deployed bd (commit `ce242a879678`, v1.0.4) does not carry upstream's `0048` /
  `0049` at all — they are post-1.0.4 SQL migrations, applied here by hand. Any
  column still reading `text` is still capped at 65535 bytes:

  ```sql
  SELECT TABLE_NAME, COLUMN_NAME FROM INFORMATION_SCHEMA.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND COLUMN_TYPE = 'text';
  ```

- **If you apply those migrations anywhere else, read the schema back —
  `rc=0` is not evidence a DDL applied.** On dolt 1.86.4, `0049` exits 0 with no
  error output and moves only 8 of its 11 columns, silently skipping its three
  single-column `PREPARE`/`EXECUTE` blocks (`issues.close_reason`,
  `wisps.close_reason`, `comments.text`). The guards are not the cause; they
  evaluate to 1 and the `ALTER` still does not happen. Nothing else reports it:
  no stderr, no non-zero exit, and bd keeps working half-migrated.

Measured 2026-08-24 against bd 1.0.4 and 1.2.2, the size ceiling on 2026-09-03,
the pre-image's shape and census on 2026-09-05, and the ceiling's removal and
`0049`'s under-application on 2026-09-14, with the falsifiers and this
repository's write call-site audit:
[docs/bd-ledger-writes.md](docs/bd-ledger-writes.md).

## Syncing the bd ledger

- **Do not run `bd dolt pull` / `bd dolt push` on this fleet.** The ledger
  runs in direct mode over one shared directory with no dolt remote
  configured, so both fail with `Error 1105: no remote` (bd `gqlc-pixa9`).
  The `Sync & Collaboration` lines in `bd prime` output are inapplicable
  boilerplate here, not a broken sync.
- The read-only probes that show this: `bd config get sync` is unset and
  `git ls-remote origin 'refs/dolt/*'` returns nothing (both confirmed
  2026-09-10). If both ever go non-empty, this section is stale — delete it
  and follow `bd prime` again.

## Working directory

**No session modifies files in the shared repo cwd** (`/home/antranig/Developer/gqlc/gqlc`). It is for read-only research work (grep, read, `bd show`, `git log`) — the moment intent shifts to modification (any `bd create/close/update`, any file write, any branch creation), you work somewhere else.

Make an ephemeral sibling worktree per session, at bead-claim time, before any modification:

```bash
git worktree add --no-track -b <branch-name> ../<repo>-<bead-slug> origin/master
cd ../<repo>-<bead-slug>
```

**`<branch-name>` must contain the bead id, in the form `<type>/<bead-id>-<slug>`** — for example `fix/gqlc-uz3c-prepush-bead-warning`. Not the bare suffix (`fix/sync-drift-x98l`): CI's reader is anchored on the `gqlc-` prefix and cannot see one without it.

That is not cosmetic, and it is the half of this recipe that was wrong until 2026-08-23 (bd `gqlc-uz3c`). CI's `tidy` job runs `.github/scripts/check-pr-closes.py`, which resolves the PR's bead from a `Bead:` / `Refs:` line in the body and falls back to a bead id in the **branch** name. The recipe above put the slug in the DIRECTORY and left the branch descriptive, so the fallback never fired: measured over the 60 most recently merged PRs on 2026-08-23, 57 head branches carried no `gqlc-` id. A body that then says `Closes #N` fails the gate, under a job whose name says nothing about bead ids — three PRs in one night each burned about an hour on it and one lane died before diagnosing it. (It was worse then: `tidy` still carried `needs:` children, so lint/test/codegen-fence reported `skipping` and the check table read like a run in progress. PR #1323 removed those edges the same night, so today it is one red cell.) `.githooks/pre-push` now warns when it publishes a branch whose name carries no id — advisory only, since it cannot see a PR body that does not exist yet.

If you are already on a branch without one, do not re-cut it: put a `Bead: <bead-id>` line in the PR body. Editing the body re-runs the gate with no new commit and no new push.

The first push publishes the branch and sets its upstream:

```bash
git push -u origin HEAD
```

**`--no-track` is load-bearing.** Without it, `git worktree add -b <branch> origin/master` sets the new branch's upstream to `origin/master`, so a bare `git push` there resolves to **master**, not to the branch. Measured 2026-08-19 in `../gqlc-agt0`: on `fix/vuln-unplaced-stdlib-assertions-covered`, `git rev-parse --abbrev-ref --symbolic-full-name '@{u}'` returned `origin/master`. A sweep of all 21 sibling worktrees later the same day found 4 in that state — agt0 by then not among them, a successful `git push -u` having moved its upstream to its own branch. What stopped the push was `push.default=simple` refusing a name mismatch — and its message does not mention master; it offers `git push origin HEAD:master` as the first remedy, which is the accident. `git branch --unset-upstream` repairs a worktree already in that state. bd `gqlc-tfh1`.

After the PR merges and beads are closed:

```bash
git worktree remove ../<repo>-<bead-slug>
```

**That removal is best-effort, and the leak it fails to prevent is expected.** It runs only if the session survives to run it, and sessions here are killed without warning by quota walls and stall watchdogs, so it is frequently never reached: 70 stale worktrees were removed by hand once, and a later sweep found 93 registered worktrees among 621 stale `/tmp` directories (bd `gqlc-osuz`). So do not read the line above as the mechanism that keeps the disk clean. `git worktree prune` clears the registrations; the abandoned `/tmp` directories are nobody's job since the reaping recipes were removed, so clean up your own — run the prune when you find yourself in the shared checkout, not only when you leaked one.

**Why a worktree at all:** two agent sessions sharing one cwd share one HEAD, one index, one working tree. Whichever ran `git checkout` last wins — the other session's `git status` / `git log --oneline master..HEAD` silently report the wrong branch. Staged files bleed across branches. `MERGE_HEAD` / `CHERRY_PICK_HEAD` state confuses hook logic. All observed 2026-07-18 (bd `gqlc-2fi`).

Nest sibling worktrees at a sibling path (`../<repo>-<slug>`), never nested inside the main cwd — nesting breaks Go tooling paths and creates stale LSP diagnostics.

## Scratch space

The worktree rule isolates the tree. It does not isolate `/tmp`, which every
session shares. Two rules, both mechanical:

**1. Every scratch path is unique per invocation.** Allocate it, never spell it:

```bash
scratch=$(mktemp -d)                    # a directory
orig=$(mktemp)                          # a single file
```

Never a fixed path — no `/tmp/script.orig`, no `/tmp/probe.jsonl`, no
`/tmp/verdict.md`. A chosen name is not yours: many sessions doing the same kind
of work pick the same obvious name, and the loser of the race reads the winner's
bytes.

Measured 2026-08-22 (bd `gqlc-b8gd`): two sessions ran the same mutation ritual
over one shell script — copy aside to a fixed `/tmp` path, mutate, copy back. The
second write landed on the first, and the restore copied one session's
uncommitted work into the other's worktree. Both branches shared a base, so it
applied cleanly with no conflict to raise an alarm; `git diff` was the only thing
between that and a commit containing another session's work. It also falsified a
mutation battery: a row read KILLED because the feature under test had been
overwritten out of the tree, not because the mutation killed it. A no-op mutation
reporting KILLED is a row vouching for a guard nobody tested.

**2. Delete it when you are done**, on the failure path too:

```bash
scratch=$(mktemp -d); trap 'rm -rf "$scratch"' EXIT
```

`/tmp` here is a 16 GiB tmpfs capped at 1048576 inodes. On 2026-08-22 it hit 99%
of that cap and began refusing writes host-wide with ENOSPC while `df -h` still
showed 5.9 G free — a third of the inode budget was held by abandoned agent
scratch directories nobody ever reaped (bd `gqlc-vze6`). If you ever see ENOSPC
with free space, run `df -i` before anything else: the filesystem is exhausted in
inodes, not in bytes, and only one of the two currencies is on `df -h`. Nothing
reaps `/tmp` here, so rule 2 is the whole defence.

Both rules still hold the older one they replace: scratch goes outside the tree
you are working on or judging, never a transient file dropped into it.

## The shared stash namespace

The worktree rule isolates the tree, and the section above says `/tmp` is not
isolated either. Neither is the stash. It lives in the common git dir, so it is
ONE namespace shared by the main checkout and every linked worktree at once.

- `git stash list` in your worktree lists **every** worktree's stashes. It is a
  read and it is safe; read it freely.
- `git stash clear` from any worktree deletes **all** of them, with no
  confirmation and nothing to recover from.

So: **do not stash.** Commit to your own branch instead — there is nothing the
shared stash namespace does for you that a commit does not do more safely. If
you must drop an entry, read its subject first and drop it by index only once
the branch it names carries your own bead id. A bare `git stash drop` takes
`stash@{0}`, which is whoever stashed most recently.

Measured 2026-08-29, both halves. The hazard was found by reading: `git rev-parse
--git-common-dir` returns the shared `.git` from every worktree, and in one
session's list `stash@{0}` read `WIP on fix/gqlc-m5rc-root-in-package-tests` —
another session's branch, on a bead that was in progress — then vanished as its
owner popped it, which is how the reader knew it was live work rather than an
abandoned entry. Anyone running the cleanup step in that window would have
destroyed it silently, with a green cleanup conscience. Confirmed afterwards by
writing rather than watching: one stash pushed in a sibling worktree was then
listed verbatim from two other worktrees, and `refs/stash` with its reflog exists
only under the common `.git` — the per-worktree `refs/` directory is empty (bd
`gqlc-96lf0`).

The other half of that cleanup sentence, `prune remote branches`, is over a
shared namespace too, since remote-tracking refs also live in the common dir. It
is kept because what it deletes is a cache of the remote rather than work: all
16 refs `git remote prune --dry-run origin` offered to drop that day were head
branches of merged PRs. Do not reach for `git merge-base --is-ancestor` to check
that yourself — it called all 16 unmerged, because a squash merge leaves no
branch tip on master. `gh pr list --head <branch> --state all` is the test that
answers.

## PR & GitHub issue hygiene

**PR titles are Conventional Commit headers** — `<type>[(scope)][!]: <subject>`,
type one of feat, fix, docs, test, ci, chore, refactor, perf, build, revert. The
squash merge makes the title the commit subject, release-please reads it to cut
versions, and `tidy` refuses any other shape. See CONTRIBUTING.md.

Beads IDs alone don't auto-close linked GitHub issues on merge — GitHub only recognises `Closes #N` (or `Fixes` / `Resolves`, case-insensitive) with the **GH issue number**.

- **Direct 1:1 bd↔GH issue:** put `Closes #N` in the PR body. Find N via `bd show <id>` (External link).
- **Umbrella / epic GH issues** (multi-stage tracking): child PRs must NOT `Close` them. Either the final PR of the epic writes `Closes #N`, or run `gh issue close N` manually when the beads mirror closes.
- **A `Bead: <id>` line does not satisfy this.** It answers a different question —
  which bead this PR **resolves** — and CI's `tidy` gate reads it only to find the
  bead; then, if that bead has a GH mirror, `.github/scripts/check-pr-closes.py`
  still demands `Closes #N` with the mirror's number. A body carrying `Bead:`
  alone fails `tidy` (measured 2026-08-29, PR #1614).
- **A PR that advances a mirrored bead without resolving it says so**, on a line
  whose first character is the `R` of `Refs: <bead-id> #N`. That is the opt-out:
  no `Closes` is demanded, the issue stays open at merge, and the pass is
  reported as a warning annotation on the check. The `#N` is required, and it is
  held against that bead's own mirror rather than taken on trust. Do not write
  both forms for one id — `Bead:` asserts the PR resolves the bead and `Refs:`
  asserts it leaves the bead open, so the gate refuses a body claiming both.
  Take the exact spelling from the refusal the gate printed, not from this
  paragraph: both refusals that demand a `Closes` also spell out the opt-out as
  the other answer, and that text is the copy that cannot go stale. Worth one
  careful read before you edit, because a body edit re-runs the check **and
  cancels the CI run already in flight** (`ci.yml` fires on `edited` under
  `cancel-in-progress`), so each guess costs a full round of gates.
- **The mirror lives in JSON field `external_ref`, not `external_link`.**
  `jq '.[0].external_link'` on a misnamed key prints `null` with exit 0, which
  reads exactly like "no mirror, so no Closes needed" — the same probe that
  should catch the miss confirms it instead. The plain renderer's `External:`
  line and `jq '.[0].external_ref'` agree; trust those.

See `bd memories pr-body-closes-gh-issue` for the full note and the incidents that motivated it.

## Writing a claim into a durable document

A **growing-range universal** is a claim of the form "every commit since `<sha>` is comment-only", "no package in the tree has that shape", "all 6 test files do X". It is true when written and it rots on the next commit in its range, with nobody touching the sentence. Nothing goes red; the document just starts lying.

**Do not put one into a carrier that outlives the range** — a spec, an ADR, a code comment, a bead, a memory. In those, either date the endpoint (*"measured 2026-09-10 at `e5d7cdfa`"*) or state the claim over a range that is already closed.

A PR body is the one carrier where it is acceptable left open, because the range closes at merge and dating it would defeat the point. That exemption is about the carrier, not about the sentence: the same words copied out of a merged PR body into an ADR need the date added on the way.

Three habits that keep a durable claim honest:

- **State the negative.** "This does not reach X" survives a growing corpus; "this reaches everything" does not.
- **Enumerate the limits, and say whether the list is a floor.** A count of known gaps is a record of what has been measured, not a census — write which one it is, so a later reader knows whether finding a seventh falsifies the paragraph or extends it.
- **Name what would falsify it.** A claim with no stated falsifier cannot be checked by the next reader, only believed.

The related rule for mutation rows — publish the diff, and an `md5 after` column pins movement rather than identity — is stated once in [docs/mutation/README.md](docs/mutation/README.md) rather than repeated here.

No gate holds any of this. A gate for it would have to grade English, and this repo's recurring defect is a guard green over nothing; a keyword matcher over prose is that shape by construction. The check is a reviewer reading the sentence and asking what would have to change for it to become false.

## AI attribution

Do not add AI-authorship attribution to commits or PR bodies:

- **No `Co-Authored-By: Claude ...` trailer** on commits. AI use is a given here; explicit disclosure is noise, and a bot co-author line pollutes GitHub's contributor list on the repo.
- **No `🤖 Generated with [Claude Code]` footer** in PR bodies.

The commit-trailer half is enforced at commit time by `.githooks/commit-msg`, which rejects any `Co-Authored-By` value mentioning `claude` or an `@anthropic.com` email. The PR-body footer half cannot be hook-enforced (PR bodies bypass local git); follow the rule.

## Build & Test

_Add your build and test commands here_

```bash
# Example:
# npm install
# npm test
```

## Architecture Overview

_Add a brief overview of your project architecture_

## Conventions & Patterns

_Add your project-specific conventions here_
