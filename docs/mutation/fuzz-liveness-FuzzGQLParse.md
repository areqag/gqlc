# Liveness rows: FuzzGQLParse

FuzzGQLParse (`internal/schema/gql/fuzz_test.go`) is target T2 of
[the nightly fuzzing plan](../specs/nightly-fuzzing-plan.md). These rows
answer §10's question for it: can this harness find a defect at all, and
which detector reports it. They are run by

    just fuzz-liveness FuzzGQLParse

which executes `.github/scripts/fuzz-liveness/FuzzGQLParse.rows` through
`driver.sh` beside it. Each row plants one `sed` mutation in a
`git archive HEAD` extract under `mktemp -d`, never in a checkout.

## The run

Measured 2026-12-04 on master `d88656cf` with #3121's `driver.sh` change
applied (the run's own commit was never pushed), go1.27.4,
24 CPUs shared with other agents (load ~45 when it started), budget
`LIVENESS_BUDGET=5m`, from 04:28:35Z to 04:35:50Z. Every row and control
started from an empty grown corpus (`GQLC_FUZZ_CACHEDIR` set per row). This
is the first recorded run of these rows: the rows file cited this document
before it existed (bd gqlc-jjot2.45). The six targets recorded that day ran
one after another in one job, not concurrently. The change was later
rebased and merged as `e2afce05` (#3121), and that commit's tree is not the
run tree. Between `d88656cf` and `e2afce05`, `internal/schema/gql` itself
changed (`errors.go`, #3117) and so did its dependency closure
(`go list -deps -test`): the lexfold fold tables (#3116), lexonce (#3117) and
the generated Cypher grammar (#3115). The rows files did not change.

The md5 columns pin **movement, not identity** (see
[README](README.md)): they are the first 8 hex digits of the file before and
after the `sed`, and the diffs below are the bytes.

| row | kind | mutation | md5 before | md5 after | command | verdict | detector | wall |
|---|---|---|---|---|---|---|---|---|
| C1 | control | none | - | - | `go test -count=1 -run '^FuzzGQLParse$' ./internal/schema/gql` | GREEN | - | 8s |
| C2 | control | none | - | - | `just fuzz FuzzGQLParse 5m` | GREEN | - | 322s |
| R1 | seed-reach | `Parse` panics instead of resolving | 64d5a026 | 47040598 | C1's command | **KILLED** | detector=panic crashers=0 | 0s |
| R2 | mutation-reach | the listener panics on a property name containing `7` or `9` | f99b0383 | 61ae7517 | `just fuzz FuzzGQLParse 5m` | **KILLED** | detector=panic crashers=1 | 9s |
| R3 | slow call | R2's condition sleeps 7 s | f99b0383 | ed6d35d9 | `just fuzz FuzzGQLParse 5m` | **KILLED** | detector=fuzzkit.Guard crashers=1 | 28s |
| R3b | hang | R2's condition never returns | f99b0383 | e83ee234 | `just fuzz FuzzGQLParse 5m` | **KILLED** | detector=engine-hang crashers=1 | 45s |
| R4a | property | a refused `COPY OF` returns the name it read | 64d5a026 | 1b87be37 | C1's command | **KILLED** | detector=property crashers=0 | 1s |
| R4b | property | a repeated property name loses its sentinel (`%v`) | f99b0383 | 0f21e53d | C1's command | **KILLED** | detector=property crashers=0 | 1s |
| R4c | property | every edge's target names an undeclared node type | 1f10492d | e20c8e54 | C1's command | **KILLED** | detector=property crashers=0 | 0s |
| R4d | property | an edge is filed under its own key reversed | 1f10492d | b5ed6da1 | C1's command | **KILLED** | detector=property crashers=0 | 1s |
| R4e | property | every second successful `Parse` renames the graph type | 64d5a026 | 847da5b5 | C1's command | **KILLED** | detector=property crashers=0 | 1s |

What each row means:

- **R2 is the row that says the fuzzer, not the corpus, finds things.** Seed property names carry the digits 0-6 and 8 only (read 2026-10-28, per the rows file); the driver re-ran the mutant's seeds before fuzzing and they were green.
- **R3's evidence pins the 7 s**, not any slow input: `Parse` has a real slow input of its own (gqlc-jjot2.17). The kill printed `the call took 7.0…s`, so it is this row's plant.
- **R1 and R4a–R4e** break shapes the seeds already carry, so the seed pass reports them (`crashers=0`). They show each property is checked and name the one that fired; they do not show mutation reaches it.

Evidence lines, as the driver printed them (cut at 200 characters):

- R1: `panic: planted: R1 [recovered, repanicked]`
- R2: `testing.go:2078: panic: planted: R2`
- R3: `fuzz_test.go:85: fuzzkit.Guard: slow input: the call took 7.003804729s, over the 2s limit`
- R3b: `fuzzing process hung or terminated unexpectedly: exit status 2`
- R4a: `fuzz_test.go:88: property zero on error: the call failed with "unsupported graph type source: COPY OF names a graph type this parser cannot reach, having no catalogue" and returned schema.Schema{Name:…`
- R4b: `fuzz_test.go:88: property error class: "property name declared more than once in one property types specification: \"id\"" is class plain, not a sentinel or a syntax error`
- R4c: `fuzz_test.go:88: property edge endpoint: edge {Source:A KeyLabels:R Target:B&Planted} names "B&Planted", which is no declared node type`
- R4d: `fuzz_test.go:88: property edge key: edge filed under {Source:A KeyLabels:R Target:B} has key {Source:B KeyLabels:R Target:A}`
- R4e: `fuzz_test.go:91: property determinism: two calls on one input disagreed: ("", {Seed map[Person:{Person Person  map[]}] map[]}) then ("", {Seed_ map[Person:{Person Person  map[]}] map[]})`

## The diffs

Generated by `driver.sh` in the run above (`diff -u` against the pristine
extract). The `sed` scripts themselves are in `FuzzGQLParse.rows`.

R1:

```diff
@@ -32,7 +32,7 @@
 	if raw.copyRef != nil {
 		return schema.Schema{}, ErrCopyOfSource
 	}
-	return raw.resolve()
+	panic("planted: R1")
 }
 
 // parse runs the walk and returns the unresolved schema, so that Parse and the
```

R2:

```diff
@@ -2,6 +2,7 @@
 
 import (
 	"fmt"
+	"strings"
 
 	"github.com/antlr4-go/antlr/v4"
 
@@ -613,6 +614,9 @@
 		if _, seen := out[p.Name]; seen {
 			return nil, fmt.Errorf("%w: %q", ErrDuplicatePropertyName, p.Name)
 		}
+		if strings.ContainsAny(p.Name, "79") {
+			panic("planted: R2")
+		}
 		out[p.Name] = p
 	}
 	return out, nil
```

R3:

```diff
@@ -2,6 +2,8 @@
 
 import (
 	"fmt"
+	"strings"
+	"time"
 
 	"github.com/antlr4-go/antlr/v4"
 
@@ -613,6 +615,9 @@
 		if _, seen := out[p.Name]; seen {
 			return nil, fmt.Errorf("%w: %q", ErrDuplicatePropertyName, p.Name)
 		}
+		if strings.ContainsAny(p.Name, "79") {
+			time.Sleep(7 * time.Second)
+		}
 		out[p.Name] = p
 	}
 	return out, nil
```

R3b:

```diff
@@ -2,6 +2,7 @@
 
 import (
 	"fmt"
+	"strings"
 
 	"github.com/antlr4-go/antlr/v4"
 
@@ -613,6 +614,10 @@
 		if _, seen := out[p.Name]; seen {
 			return nil, fmt.Errorf("%w: %q", ErrDuplicatePropertyName, p.Name)
 		}
+		if strings.ContainsAny(p.Name, "79") {
+			for {
+			}
+		}
 		out[p.Name] = p
 	}
 	return out, nil
```

R4a:

```diff
@@ -30,7 +30,7 @@
 		return schema.Schema{}, err
 	}
 	if raw.copyRef != nil {
-		return schema.Schema{}, ErrCopyOfSource
+		return schema.Schema{Name: raw.name}, ErrCopyOfSource
 	}
 	return raw.resolve()
 }
```

R4b:

```diff
@@ -611,7 +611,7 @@
 			return nil, err
 		}
 		if _, seen := out[p.Name]; seen {
-			return nil, fmt.Errorf("%w: %q", ErrDuplicatePropertyName, p.Name)
+			return nil, fmt.Errorf("%v: %q", ErrDuplicatePropertyName, p.Name)
 		}
 		out[p.Name] = p
 	}
```

R4c:

```diff
@@ -135,7 +135,7 @@
 	if err != nil {
 		return schema.EdgeKey{}, err
 	}
-	return schema.EdgeKey{Source: source, KeyLabels: key, Target: target}, nil
+	return schema.EdgeKey{Source: source, KeyLabels: key, Target: target + "&Planted"}, nil
 }
 
 // labelSets turns a declaration's two raw label sets into the pair the model
```

R4d:

```diff
@@ -109,7 +109,7 @@
 			return ErrDuplicateEdgeType
 		}
 		edges[edgeKey] = schema.EdgeType{
-			EdgeKey:        edgeKey,
+			EdgeKey:        schema.EdgeKey{Source: edgeKey.Target, KeyLabels: edgeKey.KeyLabels, Target: edgeKey.Source},
 			CompleteLabels: complete,
 			Name:           e.name,
 			Properties:     e.props,
```

R4e:

```diff
@@ -15,6 +15,8 @@
 
 type parser struct{}
 
+var parseCalls int
+
 // New returns the ANTLR listener-driven GQL schema parser.
 func New() schema.Parser {
 	return parser{}
@@ -32,7 +34,12 @@
 	if raw.copyRef != nil {
 		return schema.Schema{}, ErrCopyOfSource
 	}
-	return raw.resolve()
+	parseCalls++
+	s, err := raw.resolve()
+	if err == nil && parseCalls%2 == 0 {
+		s.Name += "_"
+	}
+	return s, err
 }
 
 // parse runs the walk and returns the unresolved schema, so that Parse and the
```

## Limits

- Every time above is one run on one loaded host. R2, R3 and R3b depend on
  the engine's random mutation order. What would falsify the table is a
  re-run in which any of them reports SURVIVED at the 5 m budget.
- The rows run against `HEAD`, not the working tree.
- A seed-pass kill (`crashers=0`) shows a detector is wired, not that the
  engine's mutation reaches the planted defect.
