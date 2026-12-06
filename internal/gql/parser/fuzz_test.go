package parser_test

import (
	"errors"
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/chibidi-io/gqlc/internal/fuzzkit"
	gqlast "github.com/chibidi-io/gqlc/internal/gql/ast"
	"github.com/chibidi-io/gqlc/internal/gql/parser"
)

// fuzzLimit is how long one ParseProgram may take before fuzzkit.Guard reports
// the input as slow: the plan's common limit (docs/specs/nightly-fuzzing-plan.md
// §5).
const fuzzLimit = 2 * time.Second

// Memory is bounded by what one parse allocates in all, against the input's
// length: at most allocPerByte bytes per input byte, plus allocSlack. Measured
// 2026-12-06 at d840b71f: the seed corpus at most 119 bytes per byte; the
// blow-up rows at 256 KiB at most 261, on the gqlc-jjot2.51 shapes, which a
// lookahead reads whole before refusing them near their start (bd
// gqlc-ie2fj.2.22); and the most of all, 362, on linear_test.go's "property
// types", one node type 256 KiB long that the same lookahead buffers whole. So
// the bound has 1.4x of room over a valid input. TestLongProgramsHoldTheProperties
// holds every such shape to it at the cap, so a token or a node that grows
// turns it red there, not only when a fuzzer grows a long valid input. A parser whose allocation grows faster
// than its input, as ANTLR's DFA did (bd gqlc-jjot2.43, gqlc-jjot2.49), passes
// it at some size and fails it at a larger one.
const (
	allocPerByte = 512
	allocSlack   = 4 << 20
)

// gqlSeedGlobs are every .gql the schema parser's FuzzGQLParse seeds from
// (internal/schema/gql/fuzz_test.go), relative to this package, which sits at
// the same depth. filepath.Glob has no `**`, so each depth is its own glob, and
// SeedFiles refuses a glob that matches nothing.
var gqlSeedGlobs = []string{
	"../../../test/data/schema/gql/corpus/*/*.gql",
	"../../../test/data/schema/gql/corpus/*/*/*.gql",
	"../../../test/data/schema/gql/corpus/*/*/*/*.gql",
	"../../../test/data/schema/gql/valid/*.gql",
	"../../../test/data/schema/gql/invalid/*.gql",
	"../../../test/data/resolver/*/schemas/*.gql",
	"../../../test/data/codegen/*/*/*.gql",
	"../../codegen/*/testdata/*.gql",
}

// committedCorpora are the schema parser's committed fuzz corpora, the
// FuzzGQLParse and FuzzGQLLoad inputs ADR 0052 (Testing 5) seeds this target
// from. Each file is in the engine's corpus format; every string or []byte
// value in it becomes one seed, so FuzzGQLLoad's three files give three.
var committedCorpora = []string{
	"../../schema/gql/testdata/fuzz/FuzzGQLParse/*",
	"../../schema/gql/testdata/fuzz/FuzzGQLLoad/*",
}

// FuzzParseProgram fuzzes the hand-written parser's one entry point
// (ADR 0052, Testing 5). Beyond not panicking, within fuzzLimit, ParseProgram
// must: allocate no more than allocPerByte bytes per input byte plus
// allocSlack; return a nil program with any error; fail only with a
// *SyntaxError or an ErrUnimplemented, at a position inside the source whose
// line and column are what its offset is there (lineColAt); on
// success return a program ast.Dump can print; give the same result twice; and
// keep its result when its bounds are doubled, or fail no earlier
// (boundsViolation).
func FuzzParseProgram(f *testing.F) {
	fuzzkit.SeedFiles(f, gqlSeedGlobs...)
	seedCorpora(f, committedCorpora...)
	for _, r := range blowUps {
		f.Add(r.src(seedSize))
	}
	for _, s := range nestingSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		fuzzkit.Skip(t, []byte(src))
		if msg := checkProgram(t, src); msg != "" {
			t.Fatal(msg)
		}
	})
}

// seedSize is the size a blow-up row is seeded at: large enough to carry its
// shape, small enough that mutating it is cheap. TestANTLRBlowUpRegressions
// runs the rows at fuzzkit.MaxInput.
const seedSize = 4 << 10

// nestingSeeds sit on either side of the default bounds, so that a mutation of
// one byte moves an input across MaxDepth or MaxPathLength.
var nestingSeeds = []string{
	strings.Repeat("CALL { ", parser.DefaultMaxDepth) + "DROP GRAPH g" + strings.Repeat(" }", parser.DefaultMaxDepth),
	"INSERT (a {p: " + strings.Repeat("[(", parser.DefaultMaxDepth/2-1) + "1" + strings.Repeat(")]", parser.DefaultMaxDepth/2-1) + "})",
	"INSERT (a {p: " + strings.Repeat("CASE WHEN TRUE THEN ", parser.DefaultMaxDepth-2) + "1" + strings.Repeat(" END", parser.DefaultMaxDepth-2) + "})",
	"RETURN " + strings.Repeat("(", parser.DefaultMaxDepth) + "1" + strings.Repeat(")", parser.DefaultMaxDepth),
	"RETURN " + strings.Repeat("[", parser.DefaultMaxDepth) + strings.Repeat("]", parser.DefaultMaxDepth),
	"MATCH " + strings.Repeat("(", parser.DefaultMaxDepth/2) + "(n)" + strings.Repeat(")", parser.DefaultMaxDepth/2) + " RETURN n",
	"CREATE GRAPH TYPE g { (:A {p " + strings.Repeat("LIST<", parser.DefaultMaxDepth-3) + "INT" + strings.Repeat(">", parser.DefaultMaxDepth-3) + "}) }",
	"CREATE GRAPH TYPE g COPY OF /" + strings.Repeat("a/", parser.DefaultMaxPathLength-1) + "b",
	"CREATE GRAPH TYPE g COPY OF " + strings.Repeat("../", parser.DefaultMaxPathLength-1) + "b",
}

// outcome is one call's result, compared whole for determinism: the tree, by
// reflect.DeepEqual, or the error's text.
//
// The tree is kept, not its ast.Dump. Dump indents every level of nesting, so
// a left-nested chain of k operators dumps O(k²) bytes: 113 MB at k = 4000,
// and about 13 GB for the chains that fit under fuzzkit.MaxInput, which hung
// TestANTLRBlowUpRegressions once area QLIN let its rows parse to the end (bd
// gqlc-ie2fj.5.6). DeepEqual is linear in the tree. A dump is made only for
// a failure's message, and cut short there (shortDump).
type outcome struct {
	prog  *gqlast.GQLProgram
	err   error
	alloc uint64
}

func parse(src string, opts ...parser.Option) outcome {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	prog, err := parser.ParseProgram([]byte(src), opts...)
	runtime.ReadMemStats(&after)
	return outcome{prog: prog, err: err, alloc: after.TotalAlloc - before.TotalAlloc}
}

// sameTree reports whether two outcomes hold the same tree, or none.
func sameTree(a, b outcome) bool { return reflect.DeepEqual(a.prog, b.prog) }

// shortDumpLimit is how much of a tree a failure message prints.
const shortDumpLimit = 2048

// shortDump returns the start of o's tree as ast.Dump prints it, for a
// failure's message. It dumps the whole tree first, so a failure on a deep
// chain is slow to report; a passing call never dumps.
func shortDump(o outcome) string {
	if o.prog == nil {
		return "<no program>"
	}
	d := gqlast.Dump(o.prog)
	if len(d) > shortDumpLimit {
		return d[:shortDumpLimit] + fmt.Sprintf("... (%d bytes in all)", len(d))
	}
	return d
}

// checkProgram parses src three times under Guard, twice with the default
// bounds and once with them doubled, and returns the first property the
// results break, or "".
func checkProgram(t *testing.T, src string) string {
	t.Helper()
	return checkProgramWithin(t, src, fuzzLimit)
}

// checkProgramWithin is checkProgram with limit in place of fuzzLimit.
func checkProgramWithin(t *testing.T, src string, limit time.Duration) string {
	t.Helper()
	return programViolation(src, func(fn func()) { fuzzkit.Guard(t, limit, fn) })
}

// checkProgramUntimed is checkProgram without Guard: every property but the
// time limit, which is the one that depends on the machine. A test that parses
// an input of the full size once, rather than a fuzzer that parses millions,
// cannot hold a single call to a wall-clock limit without flaking under load
// (review of PR #3257, round 2: 2 of 8 runs at load ~35).
func checkProgramUntimed(src string) string {
	return programViolation(src, func(fn func()) { fn() })
}

// programViolation makes checkProgram's three calls, each through call, and
// returns the first property the results break, or "".
func programViolation(src string, call func(func())) string {
	var first, second, wide outcome
	call(func() { first = parse(src) })
	call(func() { second = parse(src) })
	if msg := resultViolation(src, first); msg != "" {
		return msg
	}
	if !sameTree(first, second) || errText(first.err) != errText(second.err) {
		return fmt.Sprintf("property determinism: two calls on one input disagreed: (%q, %q) then (%q, %q)",
			errText(first.err), shortDump(first), errText(second.err), shortDump(second))
	}
	call(func() {
		wide = parse(src, parser.MaxDepth(2*parser.DefaultMaxDepth), parser.MaxPathLength(2*parser.DefaultMaxPathLength))
	})
	if msg := resultViolation(src, wide); msg != "" {
		return "with the bounds doubled: " + msg
	}
	return boundsViolation(first, wide)
}

// resultViolation checks one call's outcome against the properties that need
// no second call, and returns the one it breaks, or "".
func resultViolation(src string, o outcome) string {
	if limit := allocPerByte*uint64(len(src)) + allocSlack; o.alloc > limit {
		return fmt.Sprintf("property memory: the call allocated %d bytes for %d bytes of input, over the %d-byte bound",
			o.alloc, len(src), limit)
	}
	if o.err == nil {
		if o.prog == nil {
			return "property program: ParseProgram returned neither a program nor an error"
		}
		return ""
	}
	if o.prog != nil {
		return fmt.Sprintf("property nil on error: the call failed with %q and returned a program", o.err)
	}
	pos, ok := errorPos(o.err)
	if !ok {
		return fmt.Sprintf("property error class: %q (%T) is neither a *SyntaxError nor an ErrUnimplemented", o.err, o.err)
	}
	if pos.Offset < 0 || pos.Offset > len(src) || pos.Line < 1 || pos.Column < 1 {
		return fmt.Sprintf("property error position: %q is at offset %d, line %d, column %d, outside a %d-byte source",
			o.err, pos.Offset, pos.Line, pos.Column, len(src))
	}
	line, col, ok := lineColAt(src, pos.Offset)
	if !ok {
		return fmt.Sprintf("property error position: %q is at offset %d, inside a code point", o.err, pos.Offset)
	}
	if pos.Line != line || pos.Column != col {
		return fmt.Sprintf("property error position: %q is at offset %d, which is %d:%d, but says %d:%d",
			o.err, pos.Offset, line, col, pos.Line, pos.Column)
	}
	return ""
}

// lineColAt is the 1-based line and column of byte offset off in src, the way
// ast.Pos counts them: a line ends at \n alone, and a column is a code point,
// a byte that is not UTF-8 counting as one, as the lexer decodes it. ok is
// false when off falls inside a code point.
func lineColAt(src string, off int) (line, col int, ok bool) {
	line, col = 1, 1
	for i := 0; i < off; {
		r, w := utf8.DecodeRuneInString(src[i:])
		if i+w > off {
			return 0, 0, false
		}
		i += w
		if r == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return line, col, true
}

// boundsViolation compares a parse under the default bounds with one under
// bounds twice as wide. A bound may only cut a parse short: what succeeded
// must succeed with the same tree, and what failed must fail no earlier, and
// fail the same way unless the bound was what stopped it. A production that
// recovered from a bound's error and parsed on differently would break this.
func boundsViolation(def, wide outcome) string {
	if def.err == nil {
		if wide.err != nil || !sameTree(def, wide) {
			return fmt.Sprintf("property bounds monotone: the parse succeeded under the default bounds and gave (%q, %q) under wider ones",
				errText(wide.err), shortDump(wide))
		}
		return ""
	}
	if errors.Is(def.err, parser.ErrTooDeep) || errors.Is(def.err, parser.ErrPathTooLong) {
		if wide.err == nil {
			return ""
		}
		dp, _ := errorPos(def.err)
		wp, _ := errorPos(wide.err)
		if wp.Offset < dp.Offset {
			return fmt.Sprintf("property bounds monotone: the default bounds stopped the parse with %q, and wider ones failed earlier with %q",
				def.err, wide.err)
		}
		return ""
	}
	if errText(def.err) != errText(wide.err) {
		return fmt.Sprintf("property bounds monotone: the parse failed with %q under the default bounds and with %q under wider ones",
			def.err, wide.err)
	}
	return ""
}

// errorPos returns where err says the parse stopped, when err is one of the
// two classes ParseProgram may return.
func errorPos(err error) (gqlast.Pos, bool) {
	var se *parser.SyntaxError
	if errors.As(err, &se) {
		return se.Pos, true
	}
	var u parser.ErrUnimplemented
	if errors.As(err, &u) {
		return u.Pos, true
	}
	return gqlast.Pos{}, false
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// seedCorpora adds every value of every corpus file the globs match to f, and
// fails f when a glob matches no file or a file holds no value it can read.
func seedCorpora(f *testing.F, globs ...string) {
	f.Helper()
	for _, g := range globs {
		paths, err := filepath.Glob(g)
		if err != nil || len(paths) == 0 {
			f.Fatalf("corpus glob %q matched no file (%v)", g, err)
		}
		for _, p := range paths {
			values, err := readCorpusFile(p)
			if err != nil {
				f.Fatal(err)
			}
			for _, v := range values {
				f.Add(v)
			}
		}
	}
}

// readCorpusFile reads a file in the fuzzing engine's corpus format: the line
// "go test fuzz v1", then one Go expression per line, string(...) or
// []byte(...) of a quoted literal. Go does not export its reader.
func readCorpusFile(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	header, body, ok := strings.Cut(string(b), "\n")
	if !ok || header != "go test fuzz v1" {
		return nil, fmt.Errorf("%s: not a corpus file: first line %q", path, header)
	}
	var out []string
	for line := range strings.SplitSeq(strings.TrimRight(body, "\n"), "\n") {
		v, err := corpusValue(line)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no value in the corpus file", path)
	}
	return out, nil
}

func corpusValue(line string) (string, error) {
	e, err := goparser.ParseExprFrom(token.NewFileSet(), "", line, 0)
	if err != nil {
		return "", fmt.Errorf("corpus line %.40q: %w", line, err)
	}
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return "", fmt.Errorf("corpus line %.40q is not a conversion of one literal", line)
	}
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		if fn.Name != "string" {
			return "", fmt.Errorf("corpus line %.40q converts to %s, not a string or []byte", line, fn.Name)
		}
	case *ast.ArrayType:
		if id, ok := fn.Elt.(*ast.Ident); !ok || id.Name != "byte" || fn.Len != nil {
			return "", fmt.Errorf("corpus line %.40q converts to an array type other than []byte", line)
		}
	default:
		return "", fmt.Errorf("corpus line %.40q converts to a type other than string or []byte", line)
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", fmt.Errorf("corpus line %.40q does not convert a string literal", line)
	}
	return strconv.Unquote(lit.Value)
}
