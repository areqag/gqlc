# Liveness rows: FuzzParseProgram

FuzzParseProgram (`internal/gql/parser/fuzz_test.go`) is target T11 of
[the nightly fuzzing plan](../specs/nightly-fuzzing-plan.md): the hand-written
GQL parser's entry point, ADR 0052's Testing 5. These rows answer §10's
question for it: can this harness find a defect at all, and which detector
reports it. They are run by

    just fuzz-liveness FuzzParseProgram

which executes `.github/scripts/fuzz-liveness/FuzzParseProgram.rows` through
`driver.sh` beside it. Each row plants one `sed` mutation in a
`git archive HEAD` extract under `mktemp -d`, never in a checkout.

## The run

Measured 2026-12-06 at `950257e8` (bd gqlc-ie2fj.5.1's branch rebased on master
`95ed0d27`), go1.27.4, 16 CPUs shared with other agents (load ~35-46),
budget `LIVENESS_BUDGET=2m` rather than the plan's 5m: the swarm this was
written in caps a local fuzz run at 2 minutes. The run finished at 12:38:31Z.
Every row and control started from an empty grown corpus (`GQLC_FUZZ_CACHEDIR`
set per row).

Two earlier runs that day did not all go KILLED, and both were the rows'
fault, not the harness's:

- At `b42374e0`, R1 was VOID: its `panic` left `prog` unused, so the mutant
  did not compile. R1 now writes `_ = prog` first.
- At `694cbd87`, R2 and R3b SURVIVED at the 2m budget, having been KILLED at
  79 s and 132 s in the run before. Their condition then was an identifier
  holding `qz`, which needs one particular byte at one particular place. It is
  now an identifier holding `J`, which no seed identifier holds and any
  one-byte change to one can make; the run below killed R2 in 15 s.

The md5 columns pin **movement, not identity** (see
[README](README.md)): they are the first 8 hex digits of the file before and
after the `sed`, and the diffs below are the bytes.

| row | kind | mutation | md5 before | md5 after | command | verdict | detector | wall |
|---|---|---|---|---|---|---|---|---|
| C1 | control | none | - | - | `go test -count=1 -run '^FuzzParseProgram$' ./internal/gql/parser` | GREEN | - | 2s |
| C2 | control | none | - | - | `just fuzz FuzzParseProgram 2m` | GREEN | - | 152s |
| R1 | seed-reach | `ParseProgram` panics before returning a program | d98b33ef | 98ff8ac0 | C1's command | **KILLED** | detector=panic crashers=0 | 0s |
| R2 | mutation-reach | a regular identifier holding `J` panics | 3eff4bc1 | a794d1c7 | `just fuzz FuzzParseProgram 2m` | **KILLED** | detector=panic crashers=1 | 15s |
| R3 | slow call | R2's condition sleeps 7 s | 3eff4bc1 | 68cdd570 | `just fuzz FuzzParseProgram 2m` | **KILLED** | detector=fuzzkit.Guard crashers=1 | 25s |
| R3b | hang | R2's condition never returns | 3eff4bc1 | 387cdfe3 | `just fuzz FuzzParseProgram 2m` | **KILLED** | detector=engine-hang crashers=1 | 19s |
| R4a | property nil on error | a failed parse returns an empty program | d98b33ef | c30974bf | C1's command | **KILLED** | detector=property crashers=0 | 0s |
| R4b | property error class | a lexical error is rewrapped as a plain error | d98b33ef | 4b36a06f | C1's command | **KILLED** | detector=property crashers=0 | 1s |
| R4c | property error position | MaxDepth's error carries no position | d98b33ef | 499d616e | C1's command | **KILLED** | detector=property crashers=0 | 0s |
| R4d | property determinism | every second parse runs under `MaxDepth(4)` | d98b33ef | 3b917799 | C1's command | **KILLED** | detector=property crashers=0 | 1s |
| R4e | property bounds monotone | a MaxDepth wider than the default stops at depth 6 | d98b33ef | 4e4b7fac | C1's command | **KILLED** | detector=property crashers=0 | 0s |
| R4f | property memory | every parse allocates 4 KiB per input byte | d98b33ef | c2988055 | C1's command | **KILLED** | detector=property crashers=0 | 1s |

What each row means:

- **R2 is the row that says the fuzzer, not the corpus, finds things.** The
  driver re-ran the mutant's seeds before fuzzing and they were green.
- **R3's evidence pins the 7 s**, not any slow input: the kill printed
  `the call took 7.03…s`.
- **R1 and R4a-R4f** break what the seeds already reach, so the seed pass
  reports them (`crashers=0`). They show each property is checked; they do not
  show that mutation reaches it.
- This is a record of the rows above, not a census of what the target can
  miss. Its known limits: inputs over 256 KiB are skipped (`fuzzkit.Skip`), and
  while areas of the parser are still stubs, inputs that reach them stop at an
  `ErrUnimplemented` and test nothing past it.

Evidence lines, as the driver printed them (cut at 200 characters):

- R1: `panic: planted: R1 [recovered, repanicked]`
- R2: `testing.go:2078: panic: planted: R2`
- R3: `fuzz_test.go:86: fuzzkit.Guard: slow input: the call took 7.035141363s, over the 2s limit`
- R3b: `fuzzing process hung or terminated unexpectedly: exit status 2`
- R4a: `fuzz_test.go:87: property nil on error: the call failed with "5:45: syntax error: found \"/\", expected <schema name>" and returned a program`
- R4b: `fuzz_test.go:87: property error class: "6:14: syntax error: escape in a delimited identifier denotes no character: found \"\\\\uD800\"" (*errors.errorString) is neither a *SyntaxError nor an ErrUnimpl`
- R4c: `fuzz_test.go:87: property error position: "0:0: syntax error: brackets nested too deep: found \"{\"" is at offset 0, line 0, column 0, outside a 2368-byte source`
- R4d: `fuzz_test.go:87: property determinism: two calls on one input disagreed: ("2:35: syntax error: brackets nested too deep: found \"|\"", "") then ("", "GQLProgram @1:1\n  Activity: TransactionActivity @`
- R4e: `fuzz_test.go:87: property bounds monotone: the default bounds stopped the parse with "6:1773: syntax error: brackets nested too deep: found \"{\"", and wider ones failed earlier with "6:51: syntax err`
- R4f: `fuzz_test.go:87: property memory: the call allocated 5464552 bytes for 1332 bytes of input, over the 4876288-byte bound`

## The diffs

Generated by `driver.sh` in the run above (`diff -u` against the pristine
extract). The `sed` scripts themselves are in `FuzzParseProgram.rows`.

R1:

```diff
@@ -24,7 +24,8 @@
 	if err = p.finish(err); err != nil {
 		return nil, err
 	}
-	return prog, nil
+	_ = prog
+	panic("planted: R1")
 }
 
 // parser is the state of one parse: a cursor over the tokens, and the nesting
```

R2:

```diff
@@ -1,6 +1,8 @@
 package parser
 
 import (
+	"strings"
+
 	"github.com/chibidi-io/gqlc/internal/gql/ast"
 )
 
@@ -22,6 +24,9 @@
 		return nil, p.unexpected(production("regular identifier"))
 	}
 	p.next()
+	if strings.Contains(t.text, "J") {
+		panic("planted: R2")
+	}
 	return &ast.Identifier{Pos: t.pos, Name: t.text, Form: ast.RegularIdentifier}, nil
 }
```

R3:

```diff
@@ -1,6 +1,9 @@
 package parser
 
 import (
+	"strings"
+	"time"
+
 	"github.com/chibidi-io/gqlc/internal/gql/ast"
 )
 
@@ -22,6 +25,9 @@
 		return nil, p.unexpected(production("regular identifier"))
 	}
 	p.next()
+	if strings.Contains(t.text, "J") {
+		time.Sleep(7 * time.Second)
+	}
 	return &ast.Identifier{Pos: t.pos, Name: t.text, Form: ast.RegularIdentifier}, nil
 }
```

R3b:

```diff
@@ -1,6 +1,8 @@
 package parser
 
 import (
+	"strings"
+
 	"github.com/chibidi-io/gqlc/internal/gql/ast"
 )
 
@@ -22,6 +24,10 @@
 		return nil, p.unexpected(production("regular identifier"))
 	}
 	p.next()
+	if strings.Contains(t.text, "J") {
+		for {
+		}
+	}
 	return &ast.Identifier{Pos: t.pos, Name: t.text, Form: ast.RegularIdentifier}, nil
 }
```

R4a:

```diff
@@ -22,6 +22,7 @@
 	}
 	prog, err := p.parseGQLProgram()
 	if err = p.finish(err); err != nil {
+		return &ast.GQLProgram{}, err
 		return nil, err
 	}
 	return prog, nil
```

R4b:

```diff
@@ -70,7 +70,7 @@
 // there is one, which is what made the running production fail, else err.
 func (p *parser) finish(err error) error {
 	if p.err != nil {
-		return p.err
+		return fmt.Errorf("%v", p.err)
 	}
 	return err
 }
```

R4c:

```diff
@@ -174,7 +174,7 @@
 func (p *parser) descend(t token) error {
 	p.depth++
 	if p.depth > p.cfg.maxDepth {
-		return &SyntaxError{Pos: t.pos, Found: t.describe(), Err: ErrTooDeep}
+		return &SyntaxError{Found: t.describe(), Err: ErrTooDeep}
 	}
 	return nil
 }
```

R4d:

```diff
@@ -15,7 +15,13 @@
 // an ErrUnimplemented naming the ISO production the input reached before its
 // parse function was written. An Option that is out of range is an error
 // before anything is parsed.
+var parseCalls int
+
 func ParseProgram(src []byte, opts ...Option) (*ast.GQLProgram, error) {
+	parseCalls++
+	if parseCalls%2 == 0 {
+		opts = append(opts, MaxDepth(4))
+	}
 	p, err := newParser(src, opts)
 	if err != nil {
 		return nil, err
```

R4e:

```diff
@@ -173,7 +173,7 @@
 // gives the level back.
 func (p *parser) descend(t token) error {
 	p.depth++
-	if p.depth > p.cfg.maxDepth {
+	if p.depth > p.cfg.maxDepth || (p.cfg.maxDepth > DefaultMaxDepth && p.depth > 5) {
 		return &SyntaxError{Pos: t.pos, Found: t.describe(), Err: ErrTooDeep}
 	}
 	return nil
```

R4f:

```diff
@@ -15,7 +15,10 @@
 // an ErrUnimplemented naming the ISO production the input reached before its
 // parse function was written. An Option that is out of range is an error
 // before anything is parsed.
+var allocSink []byte
+
 func ParseProgram(src []byte, opts ...Option) (*ast.GQLProgram, error) {
+	allocSink = make([]byte, 4096*len(src))
 	p, err := newParser(src, opts)
 	if err != nil {
 		return nil, err
```
