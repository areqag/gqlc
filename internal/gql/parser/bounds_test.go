package parser_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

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
