package parser_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	gqlast "github.com/chibidi-io/gqlc/internal/gql/ast"
	"github.com/chibidi-io/gqlc/internal/gql/parser"
)

// boundRow is a construct one of the parse bounds counts, repeated: the
// source is prefix, unit k times, then mid, closing k times and suffix. The
// prefix opens base levels already, and each unit one more; at is the byte
// offset, inside unit, of the token that counts, which is where the bound must
// fail. found is how the error describes that token.
type boundRow struct {
	name                       string
	prefix, unit, mid, closing string
	suffix                     string
	base, at                   int
	found                      string
}

func (r boundRow) src(k int) string {
	return r.prefix + strings.Repeat(r.unit, k) + r.mid + strings.Repeat(r.closing, k) + r.suffix
}

// depthRows are the brackets a program reaches through landed productions,
// counted towards MaxDepth that a program can nest. The list was checked
// against every openBracket and descend call site on 2026-12-06 at e3c24a1f,
// each nestable one tried 200 deep through ParseProgram: the rest either do not
// nest (an edge type's -[ ]->, a node type's ( ), a string type's length) and
// so appear only in the base of a row, or are reached only through a query
// statement, whose parse then stops at area QLIN's stub before it reaches them
// (EXISTS { }, a quantifier's braces, a parenthesized label expression or path
// pattern). Those get rows when their areas land; this is a list of what was
// reachable that day, not of what the parser counts. The expression rows sit
// in an inserted node's property value, two levels in.
var depthRows = []boundRow{
	{
		name: "nested procedures", unit: "CALL { ", mid: "DROP GRAPH g", closing: " }",
		base: 0, at: 5, found: `"{"`,
	},
	{
		name: "nested procedures one per line", unit: "CALL {\n", mid: "DROP GRAPH g", closing: "\n}",
		base: 0, at: 5, found: `"{"`,
	},
	{
		name: "vector types", prefix: "CREATE GRAPH TYPE g { (:A {p ", unit: "VECTOR<", mid: "INT", closing: ">(3)", suffix: "}) }",
		base: 3, at: 6, found: `"<"`,
	},
	{
		name: "parenthesized expressions", prefix: "INSERT (a {p: ", unit: "(", mid: "1", closing: ")", suffix: "})",
		base: 2, at: 0, found: `"("`,
	},
	{
		name: "parenthesized expressions in a session value", prefix: "SESSION SET VALUE $x = ", unit: "(", mid: "1", closing: ")",
		base: 0, at: 0, found: `"("`,
	},
	{
		name: "list constructors", prefix: "INSERT (a {p: ", unit: "[", mid: "1", closing: "]", suffix: "})",
		base: 2, at: 0, found: `"["`,
	},
	{
		name: "LIST constructors", prefix: "INSERT (a {p: ", unit: "LIST[", mid: "1", closing: "]", suffix: "})",
		base: 2, at: 4, found: `"["`,
	},
	{
		name: "record constructors", prefix: "INSERT (a {p: ", unit: "{a: ", mid: "1", closing: "}", suffix: "})",
		base: 2, at: 0, found: `"{"`,
	},
	{
		name: "RECORD constructors one per line", prefix: "INSERT (a {p:\n", unit: "RECORD {a:\n", mid: "1", closing: "}", suffix: "})",
		base: 2, at: 7, found: `"{"`,
	},
	{
		name: "numeric function arguments", prefix: "INSERT (a {p: ", unit: "ABS(", mid: "1", closing: ")", suffix: "})",
		base: 2, at: 3, found: `"("`,
	},
	{
		name: "string function arguments", prefix: "INSERT (a {p: ", unit: "UPPER(", mid: "'x'", closing: ")", suffix: "})",
		base: 2, at: 5, found: `"("`,
	},
	{
		name: "casts", prefix: "INSERT (a {p: ", unit: "CAST(", mid: "1", closing: " AS INT)", suffix: "})",
		base: 2, at: 4, found: `"("`,
	},
	{
		name: "CASE expressions", prefix: "INSERT (a {p: ", unit: "CASE WHEN TRUE THEN ", mid: "1", closing: " END", suffix: "})",
		base: 2, at: 0, found: `"CASE"`,
	},
	{
		name: "property record types", prefix: "CREATE GRAPH TYPE g { (:A {p ", unit: "{q ", mid: "INT", closing: "}", suffix: "}) }",
		base: 3, at: 0, found: `"{"`,
	},
	{
		name: "list types", prefix: "CREATE GRAPH TYPE g { (:A {p ", unit: "LIST<", mid: "INT", closing: ">", suffix: "}) }",
		base: 3, at: 4, found: `"<"`,
	},
	{
		name: "list types one per line", prefix: "CREATE GRAPH TYPE g {\n  (:A {\n    p ", unit: "LIST<\n", mid: "INT", closing: ">", suffix: "\n  })\n}",
		base: 3, at: 4, found: `"<"`,
	},
	{
		name: "list types in an edge type", prefix: "CREATE GRAPH TYPE g { (a :A), (a)-[:R {p ", unit: "LIST<", mid: "INT", closing: ">", suffix: "}]->(a) }",
		base: 3, at: 4, found: `"<"`,
	},
	{
		name: "union members", prefix: "CREATE GRAPH TYPE g { (:A {p ", unit: "INT | ", mid: "INT", suffix: "}) }",
		base: 3, at: 4, found: `"|"`,
	},
	{
		name: "closed union members", prefix: "CREATE GRAPH TYPE g { (:A {p ANY<", unit: "INT | ", mid: "INT", suffix: ">}) }",
		base: 4, at: 4, found: `"|"`,
	},
	{
		name: "union members one per line", prefix: "CREATE GRAPH TYPE g {\n  (:A {p\n", unit: "    INT |\n", mid: "    INT", suffix: "\n  })\n}",
		base: 3, at: 8, found: `"|"`,
	},
	{
		name: "postfix list types", prefix: "CREATE GRAPH TYPE g { (:A {p INT", unit: " LIST", suffix: "}) }",
		base: 3, at: 1, found: `"LIST"`,
	},
	{
		name: "postfix array types one per line", prefix: "CREATE GRAPH TYPE g {\n  (:A {p INT", unit: "\n    ARRAY", suffix: "\n  })\n}",
		base: 3, at: 5, found: `"ARRAY"`,
	},
	{
		name: "postfix group lists", prefix: "CREATE GRAPH TYPE g { (:A {p INT", unit: " GROUP LIST", suffix: "}) }",
		base: 3, at: 1, found: `"GROUP"`,
	},
	{
		// The max length bracket opens one below the lists before it, so it is
		// the token past the bound.
		name: "postfix lists with a bound and NOT NULL", prefix: "CREATE GRAPH TYPE g { (:A {p INT", unit: " LIST[2] NOT NULL", suffix: "}) }",
		base: 3, at: 5, found: `"["`,
	},
	{
		name: "postfix lists after a prefix list", prefix: "CREATE GRAPH TYPE g { (:A {p LIST", unit: " LIST", suffix: "}) }",
		base: 3, at: 1, found: `"LIST"`,
	},
	{
		name: "postfix lists after an angled list", prefix: "CREATE GRAPH TYPE g { (:A {p LIST<INT>", unit: " LIST", suffix: "}) }",
		base: 3, at: 1, found: `"LIST"`,
	},
	{
		name: "postfix lists of a union member", prefix: "CREATE GRAPH TYPE g { (:A {p INT | INT", unit: " LIST", suffix: "}) }",
		base: 4, at: 1, found: `"LIST"`,
	},
	{
		name: "postfix lists inside an angled list", prefix: "CREATE GRAPH TYPE g { (:A {p LIST<INT", unit: " LIST", suffix: ">}) }",
		base: 4, at: 1, found: `"LIST"`,
	},
	{
		name: "array types", prefix: "CREATE GRAPH TYPE g { (:A {p ", unit: "ARRAY<", mid: "INT", closing: ">[2]", suffix: "}) }",
		base: 3, at: 5, found: `"<"`,
	},
	{
		name: "RECORD types", prefix: "CREATE GRAPH TYPE g { (:A {p ", unit: "RECORD {q ", mid: "INT", closing: "}", suffix: "}) }",
		base: 3, at: 7, found: `"{"`,
	},
}

// pathRows are the paths a program reaches through landed productions,
// counted towards MaxPathLength. The prefix ends in the path's first
// separator, and each unit carries one more. A relative path is not a row here:
// its .. and / both count (ref_test.go), so a unit of it carries two;
// relativePathCases pins it instead.
var pathRows = []boundRow{
	{
		name: "absolute graph type path", prefix: "CREATE GRAPH TYPE g COPY OF /", unit: "a/", mid: "b",
		base: 1, at: 1, found: `"/"`,
	},
	{
		name: "AT schema path", prefix: "AT /", unit: "a/", mid: "b", suffix: " INSERT (n)",
		base: 1, at: 1, found: `"/"`,
	},
	{
		name: "session schema path", prefix: "SESSION SET SCHEMA /", unit: "a/", mid: "b",
		base: 1, at: 1, found: `"/"`,
	},
	{
		name: "path after a line break", prefix: "CREATE GRAPH TYPE g\nCOPY OF\n  /", unit: "a/", mid: "b",
		base: 1, at: 1, found: `"/"`,
	},
}

// relativePathCases are relative graph type paths at and past MaxPathLength,
// written out: each .. and each / counts.
var relativePathCases = []struct {
	src   string
	bound int
	err   string
}{
	{src: "CREATE GRAPH TYPE g COPY OF ../../s/b", bound: 5},
	{src: "CREATE GRAPH TYPE g COPY OF ../../s/b", bound: 4, err: `1:36: syntax error: path has too many segments: found "/"`},
	{src: "CREATE GRAPH TYPE g COPY OF ../../s/b", bound: 3, err: `1:34: syntax error: path has too many segments: found "/"`},
	{src: "CREATE GRAPH TYPE g COPY OF ../../s/b", bound: 2, err: `1:32: syntax error: path has too many segments: found ".."`},
	{src: "CREATE GRAPH TYPE g COPY OF\n../../../s/b", bound: 4, err: `2:7: syntax error: path has too many segments: found ".."`},
	{src: "CREATE GRAPH TYPE g COPY OF ../../s/b", bound: 1, err: `1:31: syntax error: path has too many segments: found "/"`},
}

func TestMaxPathLengthCountsEveryRelativeStep(t *testing.T) {
	for _, c := range relativePathCases {
		t.Run(fmt.Sprintf("%q/MaxPathLength(%d)", c.src, c.bound), func(t *testing.T) {
			_, err := parser.ParseProgram([]byte(c.src), parser.MaxPathLength(c.bound))
			if errText(err) != c.err {
				t.Fatalf("got %v, want %q", err, c.err)
			}
			if c.err != "" && !errors.Is(err, parser.ErrPathTooLong) {
				t.Fatalf("%v does not carry ErrPathTooLong", err)
			}
		})
	}
}

// TestMaxDepthFailsAtTheExactPosition holds every bracket row to MaxDepth
// (ADR 0052, Testing 6): at exactly the bound the program parses, and one
// level past it the parse fails with ErrTooDeep at the token that opened the
// level, by offset, line and column. Each row runs at a small bound and at the
// default.
func TestMaxDepthFailsAtTheExactPosition(t *testing.T) {
	for _, r := range depthRows {
		for _, bound := range []int{r.base + 2, parser.DefaultMaxDepth} {
			t.Run(fmt.Sprintf("%s/MaxDepth(%d)", r.name, bound), func(t *testing.T) {
				var opts []parser.Option
				if bound != parser.DefaultMaxDepth {
					opts = append(opts, parser.MaxDepth(bound))
				}
				checkBound(t, r, bound, parser.ErrTooDeep, opts)
			})
		}
	}
}

// TestMaxDepthBoundsListNestingQuadratically pins what vcon.go's decision 5
// bounds: each run of postfix lists counts from where it opens and gives its
// levels back at its end, so runs inside nested LIST< > add up. k angle
// brackets deep, at default bounds, a run may hold 125 - k lists (the prefix
// opens 3 levels), so 64 brackets, each closing on the longest run it admits,
// then one more run of 125 outside them, nest 64 + 5920 + 125 = 6109 lists on
// one path: about MaxDepth²/2, not MaxDepth. One more list in the innermost
// run fails with ErrTooDeep.
func TestMaxDepthBoundsListNestingQuadratically(t *testing.T) {
	const angles = 64
	build := func(extra int) string {
		var b strings.Builder
		b.WriteString("CREATE GRAPH TYPE g { (:A {p ")
		b.WriteString(strings.Repeat("LIST<", angles))
		b.WriteString("INT")
		for k := angles; k >= 1; k-- {
			n := 125 - k
			if k == angles {
				n += extra
			}
			b.WriteString(strings.Repeat(" LIST", n))
			b.WriteString(">")
		}
		b.WriteString(strings.Repeat(" LIST", 125))
		b.WriteString("}) }")
		return b.String()
	}
	prog, err := parser.ParseProgram([]byte(build(0)))
	if err != nil {
		t.Fatalf("the construction failed at the default MaxDepth: %v", err)
	}
	// Every list in the construction is the element type of the next, so the
	// number of list types is the depth of the path they make.
	if got := strings.Count(gqlast.Dump(prog), "ListValueType @"); got != 6109 {
		t.Fatalf("the construction nests %d list types, want 6109", got)
	}
	if _, err := parser.ParseProgram([]byte(build(1))); !errors.Is(err, parser.ErrTooDeep) {
		t.Fatalf("one more list in the innermost run: got %v, want ErrTooDeep", err)
	}
}

// operatorChains are left-associative chains that the expression engine reads
// in a loop. Each link wraps the chain so far one level deeper in the tree, as
// a postfix list does, but MaxDepth does not count them (options.go): a long
// OR or || chain is how generated programs are written, and counting it would
// refuse them. A walker of an expression must take a left spine as deep as the
// chain is long. The prefix opens two levels.
var operatorChains = []struct{ name, prefix, unit, suffix string }{
	{"property references", "INSERT (a {p: a", ".p", "})"},
	{"concatenation", "INSERT (a {p: 'a'", " || 'a'", "})"},
	{"addition", "INSERT (a {p: 1", " + 1", "})"},
	{"disjunction", "INSERT (a {p: TRUE", " OR TRUE", "})"},
}

// TestMaxDepthDoesNotCountOperatorChains pins that decision: at MaxDepth(2),
// the levels its prefix opens, a chain of 1000 links parses, and the same
// chain with one parenthesis after it fails with ErrTooDeep, which shows the
// prefix leaves no level spare.
func TestMaxDepthDoesNotCountOperatorChains(t *testing.T) {
	for _, c := range operatorChains {
		t.Run(c.name, func(t *testing.T) {
			chain := c.prefix + strings.Repeat(c.unit, 1000)
			if _, err := parser.ParseProgram([]byte(chain+c.suffix), parser.MaxDepth(2)); err != nil {
				t.Fatalf("a 1000-link chain failed at MaxDepth(2): %v", err)
			}
			past := chain + " = (1)" + c.suffix
			if _, err := parser.ParseProgram([]byte(past), parser.MaxDepth(2)); !errors.Is(err, parser.ErrTooDeep) {
				t.Fatalf("one parenthesis after the chain: got %v, want ErrTooDeep", err)
			}
		})
	}
}

// TestMaxPathLengthFailsAtTheExactPosition is the same for every path row and
// MaxPathLength.
func TestMaxPathLengthFailsAtTheExactPosition(t *testing.T) {
	for _, r := range pathRows {
		for _, bound := range []int{r.base + 2, parser.DefaultMaxPathLength} {
			t.Run(fmt.Sprintf("%s/MaxPathLength(%d)", r.name, bound), func(t *testing.T) {
				var opts []parser.Option
				if bound != parser.DefaultMaxPathLength {
					opts = append(opts, parser.MaxPathLength(bound))
				}
				checkBound(t, r, bound, parser.ErrPathTooLong, opts)
			})
		}
	}
}

// checkBound parses row r at the bound and one unit past it.
func checkBound(t *testing.T, r boundRow, bound int, sentinel error, opts []parser.Option) {
	t.Helper()
	k := bound - r.base
	at := r.src(k)
	if _, err := parser.ParseProgram([]byte(at), opts...); err != nil {
		t.Fatalf("at the bound, %d units deep, the parse failed: %v\nsource:\n%s", k, err, at)
	}
	past := r.src(k + 1)
	_, err := parser.ParseProgram([]byte(past), opts...)
	var se *parser.SyntaxError
	if !errors.Is(err, sentinel) || !errors.As(err, &se) {
		t.Fatalf("one unit past the bound, want a *SyntaxError carrying %v, got %v\nsource:\n%s", sentinel, err, past)
	}
	off := len(r.prefix) + k*len(r.unit) + r.at
	line, col := lineCol(past, off)
	if se.Pos.Offset != off || se.Pos.Line != line || se.Pos.Column != col {
		t.Fatalf("the bound failed at offset %d (%s), want offset %d (%d:%d), the counted token of unit %d: %v",
			se.Pos.Offset, se.Pos, off, line, col, k+1, err)
	}
	if se.Found != r.found {
		t.Fatalf("the error found %s, want %s: %v", se.Found, r.found, err)
	}
}

// lineCol is the 1-based line and column of byte offset off in src, an ASCII
// source whose only line break is \n.
func lineCol(src string, off int) (line, col int) {
	before := src[:off]
	return strings.Count(before, "\n") + 1, off - strings.LastIndex(before, "\n")
}
