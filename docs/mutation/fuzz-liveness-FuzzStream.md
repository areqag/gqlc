# Liveness rows: FuzzStream

FuzzStream (`internal/fuzzkit/stream_test.go`) is target T0 of
[the nightly fuzzing plan](../specs/nightly-fuzzing-plan.md). These rows
answer §10's question for it: can this harness find a defect at all, and
which detector reports it. They are run by

    just fuzz-liveness FuzzStream

which executes `.github/scripts/fuzz-liveness/FuzzStream.rows` through
`driver.sh` beside it. Each row plants one `sed` mutation in a
`git archive HEAD` extract under `mktemp -d`, never in a checkout.

## The run

Measured 2026-10-27 at `cc6680a7` (branch `feat/gqlc-jjot2.2-fuzzkit`, before a
rebase onto master that changed no file under `internal/fuzzkit` or
`.github/scripts/fuzz-liveness`),
go1.27.3, 24 CPUs, default `-parallel`, budget `LIVENESS_BUDGET=5m`. Every
row and control started from an empty grown corpus (`GQLC_FUZZ_CACHEDIR` set
per row), so the times are from the committed seeds alone. Wall time includes
`just fuzz`'s own `fuzz-list` discovery, about 3 s warm.

The md5 columns pin **movement, not identity** (see
[README](README.md)): they are the first 8 hex digits of the file before and
after the `sed`, and the diffs below are the bytes.

| row | kind | mutation | md5 before | md5 after | command | verdict | detector | wall |
|---|---|---|---|---|---|---|---|---|
| C1 | control | none | - | - | `go test -count=1 -run '^FuzzStream$' ./internal/fuzzkit` | GREEN | - | 0 s |
| C2 | control | none | - | - | `just fuzz FuzzStream 5m` | GREEN | - | 307 s |
| R1 | seed-reach | `NewStream` panics | 1b2aff3f | d8412b60 | C1's command | **KILLED** | panic, no crasher (seed pass) | 1 s |
| R2 | mutation-reach | `Byte` panics on `0x3c 0xa7` | 1b2aff3f | 90429112 | `just fuzz FuzzStream 5m` | **KILLED** | panic, 1 crasher written | 4 s |
| R3 | slow call | `Byte` sleeps 3 s on `0x3c 0xa7` | 1b2aff3f | b30d7fa9 | `just fuzz FuzzStream 5m` | **KILLED** | `fuzzkit.Guard` Fatalf, 1 crasher written | 21 s |
| R3b | hang | `Byte` never returns on `0x3c 0xa7` | 1b2aff3f | b84f8424 | `just fuzz FuzzStream 5m` | **KILLED** | Guard's watchdog ends the worker; engine reports it as hung, 1 crasher written | 14 s |
| R4a | property | `Byte` returns `0xff` when exhausted | 1b2aff3f | be685790 | `just fuzz FuzzStream 5m` | **KILLED** | property `exhaustion` (seed pass) | 1 s |
| R4b | property | `Ident` may return `maxLen+1` runes | 1b2aff3f | 28aa63ec | `just fuzz FuzzStream 5m` | **KILLED** | property `Ident length`, 1 crasher written | 1 s |

What each row means:

- **R2 is the row that says the fuzzer, not the corpus, finds things.** Before
  fuzzing, the driver ran the mutant's committed seeds (`go test -run
  '^FuzzStream$'`) and they were green, so no seed meets `0x3c` followed by
  `0xa7`; none of the five seeds carries `0xa7` at all. The engine found an
  input that does inside the budget and wrote it to
  `testdata/fuzz/FuzzStream/`. The 4 s is mostly discovery; the plan's warning
  about an R2 that kills in under a second is answered by that seed check,
  which is part of the row rather than a later re-check.
- **R3** is Guard's after-the-fact report: one guarded call took 6.0 s (both
  of FuzzStream's streams read the trigger, so it slept twice) against the
  2 s limit, under the 10 s watchdog. Guard's `Fatalf` reported it, and nothing
  else did. Most of the 21 s is the engine minimising the crasher, each step
  paying the sleep again.
- **R3b is a call that never returns, and it is why Guard has a watchdog.**
  The same mutation with the watchdog switched off (`WatchdogFactor = 1 << 20`
  in a scratch copy, otherwise identical) was measured on 2026-10-27:
  `go test -fuzz '^FuzzStream$' -fuzztime 45s` exited 0, printed PASS and
  wrote no crasher. The engine stops its workers at `-fuzztime` and says
  nothing about the input a spinning worker holds. With the watchdog, the
  worker dies at 5 × 2 s, the coordinator reports `fuzzing process hung or
  terminated unexpectedly` and writes the input, and replaying that crasher
  with `go test -run` names the cause: `fuzzkit.Guard: watchdog: FuzzStream/…
  has not returned after 10s`. The watchdog's own panic text does not appear
  in the fuzzing log (the coordinator does not relay a worker's stderr), so
  this row's evidence is the coordinator's line plus the crasher; the replay
  was checked by hand, not by the driver.
- **R4a and R4b** break a property without a panic. R4a is reported at the
  seed pass, before the engine writes anything, which shows the exhaustion
  property is checked, not that mutation reaches it. R4b's mutation is
  chosen so that an exhausted stream still reads `Int` as 0; the first version
  of this row (`n := 2 + s.Int(maxLen)`) was reported by the exhaustion
  property instead, which is why the row names the property that fired.

## D1: minimization drift (2026-12-05)

Added by gqlc-jjot2.54, together with the change that made `just fuzz` pass
`-fuzzminimizetime 0x`. Measured 2026-12-05 at `5a75593e` (before a rebase
onto `1580fba7`, whose justfile change is outside the fuzz recipes), go1.27.4,
24 CPUs, default `-parallel`, budget 5m, the whole battery once under each
setting:

| row | kind | mutation | md5 before | md5 after | minimization | verdict | detector | wall |
|---|---|---|---|---|---|---|---|---|
| D1 | drift | R2's panic, which marks the process; afterwards `NewStream` sleeps 3 s on any input without `0x3c 0xa7` | 1b2aff3f | 3aa37e4d | `0x` (the default now) | **KILLED** | panic, 1 crasher written | 2 s |
| D1 | drift | the same | 1b2aff3f | 3aa37e4d | `10x` (`GQLC_FUZZ_MINIMIZETIME=10x`) | SURVIVED | `fuzzkit.Guard` Fatalf, 1 crasher written | 38 s |

Every other row and control was the same under both settings: C1 and C2 GREEN
(C2 308 s), and R1 to R4b KILLED with the detectors in the table above. R3
took 10 s under `0x` and 38 s under `10x`.

- **Why D1 exists.** The minimizer keeps any smaller candidate that fails, for
  any reason (`tryMinimized` in go1.27.4's `internal/fuzz/worker.go`). On a
  worker that something has slowed, a real crash being minimized can turn into
  a candidate that fails only because it tripped Guard. That candidate is then
  written, with Guard's message, and the panic is written nowhere. D1 models
  "slowed" deterministically: after the panic, the process sleeps on every
  input that lacks the trigger.
- **What it measured, outside the driver** (`just fuzz FuzzStream 1m 4`, 6
  runs per setting): at `10x`, every run wrote `go test fuzz v1\n[]byte("0")`
  (crasher 582528ddfad69eb5) with `fuzzkit.Guard: slow input`. At `0x`,
  every run wrote the input that panicked, with `panic: planted: R2`.
  582528ddfad69eb5 is also the file the 2026-12-04 nightly's FuzzGeneratedBuilds
  leg reported, on a night when that runner's disk was full.
- **The row's EXPECT is the panic text,** so the verdict says whose failure the
  crasher carries, not merely that the run was red. Under `10x` the run is red
  too (rc=1, one crasher), which is why a verdict on rc alone could not tell
  the two settings apart.

## The diffs

Generated by `driver.sh` in the run above (`diff -u` against the pristine
extract). The `sed` scripts themselves are in `FuzzStream.rows`.

R1:

```diff
@@ -13,7 +13,7 @@
 // NewStream returns a Stream over b. It does not copy b.
 func NewStream(b []byte) *Stream {
-	return &Stream{b: b}
+	panic("planted: R1")
 }
```

R2:

```diff
@@ -23,6 +23,11 @@
 	}
 	c := s.b[s.i]
 	s.i++
+	if c == 0xa7 {
+		if s.i >= 2 && s.b[s.i-2] == 0x3c {
+			panic("planted: R2")
+		}
+	}
 	return c
 }
```

R3:

```diff
@@ -1,6 +1,9 @@
 package fuzzkit
 
-import "strings"
+import (
+	"strings"
+	"time"
+)
 
@@ -23,6 +26,11 @@
 	}
 	c := s.b[s.i]
 	s.i++
+	if c == 0xa7 {
+		if s.i >= 2 && s.b[s.i-2] == 0x3c {
+			time.Sleep(3 * time.Second)
+		}
+	}
 	return c
 }
```

R3b:

```diff
@@ -23,6 +23,12 @@
 	}
 	c := s.b[s.i]
 	s.i++
+	if c == 0xa7 {
+		if s.i >= 2 && s.b[s.i-2] == 0x3c {
+			for {
+			}
+		}
+	}
 	return c
 }
```

R4a:

```diff
@@ -19,7 +19,7 @@
 func (s *Stream) Byte() byte {
 	if s.i >= len(s.b) {
-		return 0
+		return 0xff
 	}
```

R4b:

```diff
@@ -67,7 +67,7 @@
 	maxLen = min(maxLen, MaxInput)
-	n := 1 + s.Int(maxLen)
+	n := 1 + s.Int(maxLen+1)
 	var sb strings.Builder
```

D1:

```diff
@@ -1,6 +1,13 @@
 package fuzzkit
 
-import "strings"
+import (
+	"bytes"
+	"strings"
+	"sync/atomic"
+	"time"
+)
+
+var planted atomic.Bool
 
 // Stream reads fuzz bytes as a sequence of small decisions. Exhaustion returns
 // zero values forever, so a generator is total: every decision past the end of
@@ -13,6 +20,9 @@
 
 // NewStream returns a Stream over b. It does not copy b.
 func NewStream(b []byte) *Stream {
+	if planted.Load() && !bytes.Contains(b, []byte{0x3c, 0xa7}) {
+		time.Sleep(3 * time.Second)
+	}
 	return &Stream{b: b}
 }
 
@@ -23,6 +33,10 @@
 	}
 	c := s.b[s.i]
 	s.i++
+	if c == 0xa7 && s.i >= 2 && s.b[s.i-2] == 0x3c {
+		planted.Store(true)
+		panic("planted: R2")
+	}
 	return c
 }
 
```

## Limits

- Every time above is one run on one machine. The R2 and R3 times depend on
  the engine's random mutation order and on the host; a GitHub runner is
  slower. What would falsify the table is a re-run in which R2 or R3 reports
  SURVIVED at the 5 m budget.
- The rows run against `HEAD`, not the working tree; uncommitted edits to
  `internal/fuzzkit` are not in the copy, and the driver says so when there
  are any.
- A defect only a determinism check would see is not planted here: the
  determinism property is asserted by FuzzStream, but no row mutates `Stream`
  into keeping state across instances.
