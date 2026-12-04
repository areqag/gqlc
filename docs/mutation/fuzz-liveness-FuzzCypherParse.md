# Liveness rows: FuzzCypherParse

FuzzCypherParse (`internal/query/cypher/fuzz_test.go`) is target T1 of
[the nightly fuzzing plan](../specs/nightly-fuzzing-plan.md). These rows
answer §10's question for it: can this harness find a defect at all, and
which detector reports it. They are run by

    just fuzz-liveness FuzzCypherParse

which executes `.github/scripts/fuzz-liveness/FuzzCypherParse.rows` through
`driver.sh` beside it. Each row plants one `sed` mutation in a
`git archive HEAD` extract under `mktemp -d`, never in a checkout.

## The run

Measured 2026-12-04 at `2384334b` (branch
`test/gqlc-jjot2.42-cut-seeds-and-pins`, on master `dac29de0`), go1.27.4,
24 CPUs at load ~1.5 when it started, budget `LIVENESS_BUDGET=5m`, from
02:19:39Z to 02:27:14Z. Every row and control started from an empty grown
corpus (`GQLC_FUZZ_CACHEDIR` set per row). This is the first recorded run of
these rows: the rows file cited this document before it existed (bd
gqlc-jjot2.42).

The md5 columns pin **movement, not identity** (see
[README](README.md)): they are the first 8 hex digits of the file before and
after the `sed`, and the diffs below are the bytes.

| row | kind | mutation | md5 before | md5 after | command | verdict | detector | wall |
|---|---|---|---|---|---|---|---|---|
| C1 | control | none | - | - | `go test -count=1 -run '^FuzzCypherParse$' ./internal/query/cypher` | GREEN | - | 7s |
| C2 | control | none | - | - | `just fuzz FuzzCypherParse 5m` | GREEN | - | 320s |
| R1 | seed-reach | `build` panics on entry | 52cea1c4 | 3b41406c | C1's command | **KILLED** | detector=panic crashers=0 | 0s |
| R2 | mutation-reach | an aggregate call given one argument over its arity panics | 1c3c8315 | 0f855a2e | `just fuzz FuzzCypherParse 5m` | **KILLED** | detector=panic crashers=1 | 11s |
| R3 | slow call | R2's condition sleeps 3 s | 1c3c8315 | 985771f3 | `just fuzz FuzzCypherParse 5m` | **KILLED** | detector=fuzzkit.Guard crashers=1 | 54s |
| R3b | hang | R2's condition never returns | 1c3c8315 | 3c98e518 | `just fuzz FuzzCypherParse 5m` | **KILLED** | detector=engine-hang crashers=1 | 23s |
| R4a | property | a refusal returns a non-zero Query | 9a10110b | bb0fc0b1 | `just fuzz FuzzCypherParse 5m` | **KILLED** | detector=property crashers=0 | 4s |
| R4b | property | the aggregate-arity refusal loses its sentinel (`%v`) | 1c3c8315 | 727cf2db | `just fuzz FuzzCypherParse 5m` | **KILLED** | detector=property crashers=0 | 6s |
| R4c | property | every parameter is appended twice | 52cea1c4 | 88846e09 | `just fuzz FuzzCypherParse 5m` | **KILLED** | detector=property crashers=0 | 4s |
| R4d | property | `StatementKind` refuses to marshal | 1e88587e | 9ac3bb10 | `just fuzz FuzzCypherParse 5m` | **KILLED** | detector=property crashers=0 | 4s |
| R4e | property | every second successful Parse reports a write | 52cea1c4 | 25a1e1fa | `just fuzz FuzzCypherParse 5m` | **KILLED** | detector=property crashers=0 | 4s |
| R5 | classifier | the classifier reads the text "bug:" again, ahead of the `fuzzkit.Bug` type check | e10c579a | 26fe7e64 | `just fuzz FuzzCypherParse 5m` | **KILLED** | detector=property crashers=0 | 5s |

What each row means:

- **R2 is the row that says the fuzzer, not the corpus, finds things.** Its
  condition (an aggregate call with exactly one argument too many) sits ahead
  of the refusal gqlc-jjot2.12 added, and no committed seed carries one; the
  driver re-ran the mutant's seeds before fuzzing and they were green. R3 and
  R3b reuse the condition for the slow and the hung call.
- **R1 and R4a–R4e** break one thing each on shapes the seeds already carry,
  so the seed pass reports them before the engine writes anything
  (`crashers=0`). They show each detector is wired and name the one that
  fired; they do not show mutation reaches it.
- **R5** plants back the text search fuzzkit used before gqlc-jjot2.39, ahead
  of the `fuzzkit.Bug` type check. The committed seed
  `testdata/fuzz/FuzzCypherParse/echoed-bug-marker` (``MATCH (n) RETURN `bug:x` ``)
  is then refused with a message that echoes the marker, and the property
  reads it as a bug. It shows the classifier must not read the text.

Evidence lines, as the driver printed them:

- R1: `panic: planted: R1 [recovered, repanicked]`
- R2: `testing.go:2078: panic: planted: R2`
- R3: `fuzz_test.go:88: fuzzkit.Guard: slow input: the call took 3.002815022s, over the 2s limit`
- R3b: `fuzzing process hung or terminated unexpectedly: exit status 2`
- R4a: `fuzz_test.go:97: property zero on error: Parse("CALL test.float.proc(1.5) YIELD reading\nRETURN reading\n") failed with unknown procedure: test.float.proc but returned a non-zero Query query.Query{Branches:[]query.Branch…`
- R4b: `fuzz_test.go:101: property error class: Parse("RETURN Count()") returned a plain error: aggregate arity mismatch: count expects 1 argument(s), got 0`
- R4c: `parser_test.go:3738: parameter "p" is not deduped in "MATCH (n:Person) DELETE nodes($p)\n"`
- R4d: `fuzz_test.go:106: property marshal: Parse("MATCH (a:Person) WITH count(a) AS n RETURN n\n") returned a Query json.Marshal refuses: json: error calling MarshalJSON for type *query.StatementKind: planted: R4d`
- R4e: `fuzz_test.go:92: property determinism: two Parse calls on "MATCH (a:Person) WITH count(a) AS n RETURN n\n" disagree:`
- R5: ``fuzz_test.go:101: property error class: Parse("MATCH (n) RETURN `bug:x`") returned a bug error: unbound variable: bug:x``

## The diffs

Generated by `driver.sh` in the run above (`diff -u` against the pristine
extract). The `sed` scripts themselves are in `FuzzCypherParse.rows`.

R1:

```diff
@@ -23,6 +23,7 @@
 		return query.Query{}, l.err
 	}
 
+	panic("planted: R1")
 	branches := make([]query.Branch, 0, len(l.branches))
 	for _, rb := range l.branches {
 		branch, err := l.buildBranch(rb)
```

R2:

```diff
@@ -506,6 +506,9 @@
 		if name, ok := functionName(fi); ok {
 			if fn, ok := aggregateFunc(name); ok {
 				want, got := aggregateArity(fn), len(fi.AllOC_Expression())
+				if got == want+1 {
+					panic("planted: R2")
+				}
 				if got != want {
 					l.fail(fmt.Errorf("%w: %s expects %d argument(s), got %d", ErrAggregateArity, name, want, got))
 					return
```

R3:

```diff
@@ -2,6 +2,7 @@
 
 import (
 	"fmt"
+	"time"
 
 	"github.com/antlr4-go/antlr/v4"
 
@@ -506,6 +507,9 @@
 		if name, ok := functionName(fi); ok {
 			if fn, ok := aggregateFunc(name); ok {
 				want, got := aggregateArity(fn), len(fi.AllOC_Expression())
+				if got == want+1 {
+					time.Sleep(3 * time.Second)
+				}
 				if got != want {
 					l.fail(fmt.Errorf("%w: %s expects %d argument(s), got %d", ErrAggregateArity, name, want, got))
 					return
```

R3b:

```diff
@@ -506,6 +506,10 @@
 		if name, ok := functionName(fi); ok {
 			if fn, ok := aggregateFunc(name); ok {
 				want, got := aggregateArity(fn), len(fi.AllOC_Expression())
+				if got == want+1 {
+					for {
+					}
+				}
 				if got != want {
 					l.fail(fmt.Errorf("%w: %s expects %d argument(s), got %d", ErrAggregateArity, name, want, got))
 					return
```

R4a:

```diff
@@ -85,7 +85,7 @@
 
 	tree := cp.OC_Cypher()
 	if err := l.walk(tree); err != nil {
-		return query.Query{}, err
+		return query.Query{StatementKind: query.StatementWrite}, err
 	}
 
 	return l.build()
```

R4b:

```diff
@@ -507,7 +507,7 @@
 			if fn, ok := aggregateFunc(name); ok {
 				want, got := aggregateArity(fn), len(fi.AllOC_Expression())
 				if got != want {
-					l.fail(fmt.Errorf("%w: %s expects %d argument(s), got %d", ErrAggregateArity, name, want, got))
+					l.fail(fmt.Errorf("%v: %s expects %d argument(s), got %d", ErrAggregateArity, name, want, got))
 					return
 				}
 				l.refuseNestedAggregate(name, fi)
```

R4c:

```diff
@@ -34,7 +34,7 @@
 
 	params := make([]query.Parameter, 0, len(l.params))
 	for _, p := range l.params {
-		params = append(params, *p)
+		params = append(params, *p, *p)
 	}
 
 	q := query.Query{Branches: branches}
```

R4d:

```diff
@@ -243,7 +243,7 @@
 // MarshalJSON renders a StatementKind as its wire string (derived from String,
 // the single source), matching the always-emit convention.
 func (k StatementKind) MarshalJSON() ([]byte, error) {
-	return json.Marshal(k.String())
+	return nil, errors.New("planted: R4d")
 }
 
 // BindingKind is which kind of query-level binding a value is (Stage 8 spec §3.1):
```

R4e:

```diff
@@ -18,6 +18,8 @@
 // own part is a kind conflict (else ErrVariableKindConflict). This is a
 // validation, not a schema resolution — no schema is consulted. build returns the
 // zero Query on any error.
+var plantedCalls int
+
 func (l *listener) build() (query.Query, error) {
 	if l.err != nil {
 		return query.Query{}, l.err
@@ -48,6 +50,10 @@
 		q.StatementKind = query.StatementWrite
 	}
 	q.ComprehensionPaths = l.comprehensionPaths
+	plantedCalls++
+	if plantedCalls%2 == 0 {
+		q.StatementKind = query.StatementWrite
+	}
 	return q, nil
 }
```

R5:

```diff
@@ -23,6 +23,7 @@
 
 import (
 	"errors"
+	"strings"
 	"fmt"
 	"os"
 	"path/filepath"
@@ -126,6 +127,9 @@
 		return ClassNil
 	}
 	var bug Bug
+	if strings.Contains(err.Error(), "bug:") {
+		return ClassBug
+	}
 	if errors.As(err, &bug) {
 		return ClassBug
 	}
```
