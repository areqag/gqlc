package parser_test

import (
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/fuzzkit"
	"github.com/chibidi-io/gqlc/internal/gql/parser"
)

// blowUp is one input shape that blew up the ANTLR GQL parser, named by the
// gqlc-jjot2 bead that found it (ADR 0052, Testing 5). src builds the shape at
// about n bytes, and never more.
type blowUp struct {
	bead  string
	name  string
	build func(n int) string
}

func (b blowUp) src(n int) string { return b.build(n) }

// run repeats unit between prefix and suffix as often as n bytes hold.
func run(prefix, unit, suffix string) func(int) string {
	return func(n int) string {
		k := max(1, (n-len(prefix)-len(suffix))/len(unit))
		return prefix + strings.Repeat(unit, k) + suffix
	}
}

// nest opens k times between prefix and mid and closes k times after it, as
// often as n bytes hold.
func nest(prefix, open, mid, closing, suffix string) func(int) string {
	return func(n int) string {
		k := max(1, (n-len(prefix)-len(mid)-len(suffix))/(len(open)+len(closing)))
		return prefix + strings.Repeat(open, k) + mid + strings.Repeat(closing, k) + suffix
	}
}

// blowUps is every input a gqlc-jjot2 child recorded as costing the ANTLR
// parsers superlinear or excessive time or memory, read from `bd list --parent
// gqlc-jjot2 --all` on 2026-12-06: the GQL shapes as the beads spell them, and
// the Cypher-only shapes (jjot2.22, .33, .43) carried over into GQL text, since
// a lexer or an operator loop has the same chance to be slow on either. The
// children not here are not blow-ups: jjot2.1, .12, .15 and .16 are Cypher
// arity and binding defects, and the rest are harness, resolver, codegen and
// config work.
var blowUps = []blowUp{
	{"gqlc-jjot2.17", "invalid UTF-8 after a quote", run(`"`, "\x9f", "")},
	{"gqlc-jjot2.17", "non-Latin-1 run after a quote", run(`"`, "Ж", "")},
	{"gqlc-jjot2.31", "braces in a graph type", run("CREATE GRAPH TYPE g {", "{", "")},
	{"gqlc-jjot2.31", "braces after a word", run(" VA", "{", "")},
	{"gqlc-jjot2.31", "parentheses after RETURN", run("RETURN ", "(", "")},
	{"gqlc-jjot2.31", "brackets after RETURN", run("RETURN ", "[", "")},
	{"gqlc-jjot2.31", "balanced parentheses", nest("RETURN ", "(", "1", ")", "")},
	{"gqlc-jjot2.32", "unary plus run", run("CR DELETE ", "+", "")},
	{"gqlc-jjot2.32", "unary plus run in an expression", run("RETURN ", "+", "1")},
	{"gqlc-jjot2.34", "binary plus chain in WHERE", run("MATCH (n) WHERE ", "1+", "1 RETURN n")},
	{"gqlc-jjot2.34", "AND chain in WHERE", run("MATCH (n) WHERE ", "1 AND ", "1 RETURN n")},
	{"gqlc-jjot2.34", "binary plus chain in a property map", run("MATCH (n {a: ", "1+", "1}) RETURN n")},
	{"gqlc-jjot2.35", "NOT runs at every depth", func(n int) string {
		unit := "(" + strings.Repeat("NOT ", 32)
		k := max(1, (n-len("MATCH (n) WHERE TRUE"))/(len(unit)+1))
		return "MATCH (n) WHERE " + strings.Repeat(unit, k) + "TRUE" + strings.Repeat(")", k)
	}},
	{"gqlc-jjot2.35", "nested CASE", nest("RETURN ", "CASE WHEN TRUE THEN ", "1", " END", "")},
	{"gqlc-jjot2.36", "absolute COPY OF path", run("CREATE GRAPH TYPE g COPY OF /", "a/", "b")},
	{"gqlc-jjot2.36", "relative COPY OF path", run("CREATE GRAPH TYPE g COPY OF ", "../", "b")},
	{"gqlc-jjot2.37", "dotted return items", run("MATCH (n) RETURN ", "n.a, ", "n.a")},
	{"gqlc-jjot2.37", "NEXT statements", run("MATCH (n) RETURN n", " NEXT MATCH (n) RETURN n", "")},
	{"gqlc-jjot2.38", "invalid UTF-8 at the cap", run(`"`, "\x9f", "")},
	{"gqlc-jjot2.42", "commas after a syntax error", run("set)n=c:l", ",", "")},
	{"gqlc-jjot2.42", "invalid UTF-8 in a comment", run("/*", "\x9f", "")},
	{"gqlc-jjot2.42", "brackets after a lexer error", run(`MATCH (n) RETURN n ORDER BY \S `, "[x ", "")},
	{"gqlc-jjot2.49", "mixed open brackets", run("RETURN ", "[({a:[1,", "")},
	{"gqlc-jjot2.49", "balanced brackets", nest("RETURN ", "[", "1", "]", "")},
	{"gqlc-jjot2.51", "closed union property type", run("CREATE GRAPH TYPE g { (:A {a :: ANY<", "INT | ", "INT>}) }")},
	{"gqlc-jjot2.51", "bare union property type", run("CREATE GRAPH TYPE g { (:A {a :: ", "INT|", "INT}) }")},
	{"gqlc-jjot2.51", "nested list types", nest("CREATE GRAPH TYPE g { (:A {a :: ", "LIST<", "INT", ">", "}) }")},
	{"gqlc-jjot2.22", "unicode dashes (Cypher)", run("MATCH (a)", "—", "(b) RETURN a")},
	{"gqlc-jjot2.22", "all 18 dashes and arrowheads (Cypher)", run("MATCH (a)", cypherDashesAndArrowheads, "(b) RETURN a")},
	{"gqlc-jjot2.22", "all 18 dashes and arrowheads in a comment (Cypher)", run("/* ", cypherDashesAndArrowheads, "")},
	{"gqlc-jjot2.33", "property reference chain (Cypher)", run("MATCH (n) RETURN n", ".a", "")},
	{"gqlc-jjot2.33", "binary plus chain after RETURN (Cypher)", run("RETURN 1", "+1", "")},
	{"gqlc-jjot2.43", "deep nesting (Cypher)", nest("RETURN ", "{a: [", "1", "]}", "")},
}

// blowUpLimit is how long one ParseProgram of a blow-up row may take. It is
// fuzzLimit five times over because, measured 2026-12-06 once area QLIN let
// six rows parse all 256 KiB, one such parse took 0.13 to 0.53 s alone and
// over 2 s in the package's run at load ~23 (bd gqlc-ie2fj.5.6): a whole parse
// at the cap cannot hold fuzzLimit without flaking (review of PR #3257, round
// 2). The
// blow-ups these rows pin were exponential, so they would pass any limit a
// linear parse cannot reach; linear time itself is TestParseTimeIsLinear's.
const blowUpLimit = 5 * fuzzLimit

// cypherDashesAndArrowheads are the 18 code points Cypher spells as dash and
// arrowhead token literals, which its ANTLR lexer read on the slow path (bd
// gqlc-jjot2.22): ten dashes, then eight arrowheads.
const cypherDashesAndArrowheads = "\u2010\u2011\u2012\u2013\u2014\u2015\u2212\ufe58\ufe63\uff0d" +
	"\u27e8\u27e9\u3008\u3009\ufe64\ufe65\uff1c\uff1e"

// TestANTLRBlowUpRegressions runs every blow-up shape at fuzzkit.MaxInput, the
// largest input a fuzz target examines, against FuzzParseProgram's properties:
// no panic, within blowUpLimit, within the memory bound, a nil program with an
// error of a declared class at a position in the source, determinism, and
// bounds that only cut a parse short.
func TestANTLRBlowUpRegressions(t *testing.T) {
	for _, r := range blowUps {
		t.Run(r.bead+"/"+r.name, func(t *testing.T) {
			src := r.src(fuzzkit.MaxInput)
			if len(src) > fuzzkit.MaxInput || len(src) < fuzzkit.MaxInput*7/8 {
				t.Fatalf("the shape built %d bytes, not just under the %d-byte cap", len(src), fuzzkit.MaxInput)
			}
			if msg := checkProgramWithin(t, src, blowUpLimit); msg != "" {
				t.Fatal(msg)
			}
		})
	}
}

// TestLongProgramsHoldTheProperties runs every linear shape at
// fuzzkit.MaxInput against FuzzParseProgram's properties, all but the time
// limit (checkProgramUntimed): a whole 256 KiB parse is a third of a second
// alone and over a second under load, too close to Guard's 2 s for a one-shot
// test. Their time is TestParseTimeIsLinear's. They are the inputs
// that parse to the end at the cap, so they are the ones the memory bound
// reaches. Most blow-up rows stop at a lexical error or a bound within their
// first KiB; measured 2026-12-06 once area QLIN landed, six parse to the end and
// reach the bound under TestANTLRBlowUpRegressions (bd gqlc-ie2fj.5.6). A
// seed file is swamped by allocSlack (review of PR #3257, where 2 KiB more
// per token passed every other test). Each is checked to
// parse first, or it would hold the properties over an early stop. Under
// -short it is skipped: it parses about 6 MB.
func TestLongProgramsHoldTheProperties(t *testing.T) {
	if testing.Short() {
		t.Skip("parses about 6 MB")
	}
	for _, s := range linearShapes {
		t.Run(s.name, func(t *testing.T) {
			src := s.src(fuzzkit.MaxInput)
			if len(src) > fuzzkit.MaxInput || len(src) < fuzzkit.MaxInput*7/8 {
				t.Fatalf("the shape built %d bytes, not just under the %d-byte cap", len(src), fuzzkit.MaxInput)
			}
			if _, err := parser.ParseProgram([]byte(src)); err != nil {
				t.Fatalf("at %d bytes the shape does not parse: %v", len(src), err)
			}
			if msg := checkProgramUntimed(src); msg != "" {
				t.Fatal(msg)
			}
		})
	}
}
