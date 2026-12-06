package parser

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

func mustParser(t *testing.T, src string, opts ...Option) *parser {
	t.Helper()
	p, err := newParser([]byte(src), opts)
	mustNoError(t, err)
	return p
}

func TestCursorLookahead(t *testing.T) {
	p := mustParser(t, "create ( graph")
	mustTrue(t, p.atKeyword("CREATE"), "keywords match in any case")
	mustFalse(t, p.atKeyword("CREAT"))
	mustTrue(t, p.peekSymbol(1, "("))
	mustFalse(t, p.peekSymbol(1, ")"))
	mustTrue(t, p.peekKeyword(2, "GRAPH"))
	mustEqual(t, tokEOF, p.peek(3).kind)
	mustEqual(t, ast.Pos{Offset: 0, Line: 1, Column: 1}, p.pos(), "looking ahead consumes nothing")
}

func TestCursorAcceptAndExpect(t *testing.T) {
	p := mustParser(t, "NOT NULL , : x")
	mustFalse(t, p.acceptKeyword("NULL"))
	mustFalse(t, p.acceptSymbol(","))
	tk, err := p.expectKeywords("NOT", "NULL")
	mustNoError(t, err)
	mustEqual(t, 1, tk.pos.Column, "expectKeywords returns the first keyword")
	mustTrue(t, p.acceptSymbol(","))
	_, err = p.expectKeyword("Y")
	mustErrorText(t, err, `1:12: syntax error: found ":", expected Y`)
	tk, err = p.expectSymbol(":")
	mustNoError(t, err)
	mustEqual(t, 12, tk.pos.Column)
	_, err = p.expectSymbol(";")
	mustErrorText(t, err, `1:14: syntax error: found "x", expected ";"`)
	mustTrue(t, p.acceptKeyword("X"))
	mustTrue(t, p.atEOF())
	mustEqual(t, tokEOF, p.next().kind, "next never consumes end of input")
	mustEqual(t, "x", p.prev.text)
	_, err = p.expectKeywords("A", "B")
	mustErrorText(t, err, `1:15: syntax error: found end of input, expected A`)
}

// bracketOpeners and bracketClosers are ISO's bracket tokens, written out
// here so that bracketTokens is pinned by content: a token dropped from the map
// goes red in TestNextRefusesBrackets rather than passing over one row fewer
// (bd gqlc-ie2fj.2.17).
var (
	bracketOpeners = []string{"(", "[", "{", "-[", "~[", "<-[", "<~[", "-/", "~/", "<-/", "<~/"}
	bracketClosers = []string{")", "]", "}", "]-", "]~", "]->", "]~>", "/-", "/~", "/->", "/~>"}
)

// TestNextRefusesBrackets holds that a bracket is consumed only through
// openBracket or closeBracket (bd gqlc-ie2fj.2.15): next, and so expectSymbol
// and acceptSymbol, refuse every bracket token, whatever the lookahead that
// led there; and < > / . stay consumable, as operators.
func TestNextRefusesBrackets(t *testing.T) {
	mustSameElements(t, slices.Concat(bracketOpeners, bracketClosers), slices.Collect(maps.Keys(bracketTokens)), "bracketTokens")
	openers := map[string]bool{}
	for _, sym := range bracketOpeners {
		openers[sym] = true
	}
	for _, sym := range slices.Concat(bracketOpeners, bracketClosers) {
		mustContain(t, symbols, sym, "a bracket the lexer never produces")
		for name, consume := range map[string]func(p *parser){
			"next":         func(p *parser) { p.next() },
			"expectSymbol": func(p *parser) { _, err := p.expectSymbol(sym); mustNoError(t, err) },
			"acceptSymbol": func(p *parser) { p.acceptSymbol(sym) },
		} {
			p := mustParser(t, sym)
			mustTrue(t, p.atSymbol(sym), "%q lexes as one token", sym)
			mustPanic(t, func() { consume(p) }, "%s at %q", name, sym)
		}
		p := mustParser(t, sym)
		if openers[sym] {
			mustNoError(t, p.openBracket(sym), "openBracket(%q)", sym)
			mustEqual(t, 1, p.depth)
		} else {
			p.depth = 1
			mustNoError(t, p.closeBracket(sym), "closeBracket(%q)", sym)
			mustEqual(t, 0, p.depth)
		}
		mustTrue(t, p.atEOF(), "%q consumed", sym)
	}
	for _, sym := range []string{"<", ">", "<=", "<>", "/", ".", "-", "~", ","} {
		p := mustParser(t, sym)
		mustEqual(t, sym, p.next().text, "next consumes %q", sym)
	}
}

// TestAcceptStandalone pins the decision of bd gqlc-ie2fj.2.16: a < or > that
// nests nothing, as in a <simplified direction override>, is consumed by
// parser.go's acceptStandalone, which refuses every bracket token whether or
// not it is the current token, so the exception is the foundation's and cannot
// take a bracket past MaxDepth.
func TestAcceptStandalone(t *testing.T) {
	for _, sym := range slices.Concat(bracketOpeners, bracketClosers) {
		p := mustParser(t, sym)
		mustPanic(t, func() { p.acceptStandalone(sym) }, "%q at itself", sym)
		p = mustParser(t, "<")
		mustPanic(t, func() { p.acceptStandalone(sym) }, "%q at another token", sym)
		mustTrue(t, p.atSymbol("<"), "a refused call consumes nothing")
	}
	for _, sym := range []string{"<", ">", "~", "<~", "-"} {
		p := mustParser(t, sym+" A")
		mustTrue(t, p.acceptStandalone(sym), "%q", sym)
		mustFalse(t, p.acceptStandalone(sym), "%q is consumed once", sym)
		mustEqual(t, 0, p.depth, "%q counts no nesting", sym)
	}
}

// TestAscendRefusesUnderflow holds the depth to a floor of 0 (bd
// gqlc-ie2fj.2.17): giving back a level nothing counted is a programming error,
// a production closing what it did not open, and would buy nesting past
// MaxDepth. It panics, at ascend and so at closeBracket.
func TestAscendRefusesUnderflow(t *testing.T) {
	p := mustParser(t, ")")
	mustPanic(t, func() { p.ascend() }, "ascend at depth 0")
	mustEqual(t, 0, p.depth, "the refused ascend changed nothing")
	mustPanic(t, func() { mustNoError(t, p.closeBracket(")")) }, "closeBracket at depth 0")
	p = mustParser(t, "( )")
	mustNoError(t, p.openBracket("("))
	mustNoError(t, p.closeBracket(")"))
	mustEqual(t, 0, p.depth)
}

func TestUnexpectedAhead(t *testing.T) {
	p := mustParser(t, "a b #")
	mustErrorText(t, p.unexpectedAhead(1, "C"), `1:3: syntax error: found "b", expected C`)
	mustErrorText(t, p.unexpectedAhead(2, "C"), `1:5: syntax error: character cannot begin a token: found "#"`,
		"a lexical error ahead is the first error in the input")
	mustNoError(t, p.err, "looking at an error ahead does not reach it")
}

// TestStickyLexicalError holds that a lexical error becomes the parse's error
// when it is reached, and that the cursor then reports end of input.
func TestStickyLexicalError(t *testing.T) {
	p := mustParser(t, "a #")
	p.next()
	mustTrue(t, p.atEOF())
	mustErrorText(t, p.finish(p.unexpected("B")), `1:3: syntax error: character cannot begin a token: found "#"`)
	mustNoError(t, mustParser(t, "a").finish(nil))
}

// TestMaxDepth holds openBracket and closeBracket to MaxDepth: a production
// counts the brackets it opens, and nothing else counts.
func TestMaxDepth(t *testing.T) {
	p := mustParser(t, "( -[ <~[ ]~> ]-> )", MaxDepth(3))
	for _, sym := range []string{"(", "-[", "<~["} {
		err := p.openBracket(sym)
		mustNoError(t, err, "%s", sym)
	}
	mustEqual(t, 3, p.depth)
	for _, sym := range []string{"]~>", "]->", ")"} {
		err := p.closeBracket(sym)
		mustNoError(t, err, "%s", sym)
	}
	mustEqual(t, 0, p.depth, "each closer gives its level back")
	mustTrue(t, p.atEOF())

	p = mustParser(t, "(((", MaxDepth(2))
	err := p.openBracket("(")
	mustNoError(t, err)
	err = p.openBracket("(")
	mustNoError(t, err)
	err = p.openBracket("(")
	mustErrorIs(t, err, ErrTooDeep)
	mustErrorText(t, err, `1:3: syntax error: brackets nested too deep: found "("`)

	p = mustParser(t, "[", MaxDepth(2))
	err = p.openBracket("(")
	mustErrorText(t, err, `1:1: syntax error: found "[", expected "("`)
	mustEqual(t, 0, p.depth, "a bracket not found is not counted")
	err = p.closeBracket(")")
	mustErrorText(t, err, `1:1: syntax error: found "[", expected ")"`)
}

// TestMaxDepthRegressions are review finding 1's cases (PR #3187): the cursor
// once counted < and > as brackets, which the expression engine reads as
// comparison operators.
func TestMaxDepthRegressions(t *testing.T) {
	withRules(t, testPrimaries, testPostfixes)
	// Each > once gave a level back, so 5000 comparisons bought 5000 levels of
	// recursion past the bound: the 129th bracket must still fail.
	head := strings.Repeat("a > b OR ", 5000)
	src := head + strings.Repeat("(", 5000) + "a" + strings.Repeat(")", 5000)
	p := mustParser(t, src)
	_, err := parseExpression(p)
	mustErrorIs(t, p.finish(err), ErrTooDeep)
	mustErrorText(t, p.finish(err), fmt.Sprintf(`1:%d: syntax error: brackets nested too deep: found "("`, len(head)+DefaultMaxDepth+1))

	// Each < once took a level, so 200 comparisons were refused as too deep.
	p = mustParser(t, strings.Repeat("a < b OR ", 200)+"a")
	_, err = parseExpression(p)
	mustNoError(t, p.finish(err))
	mustTrue(t, p.atEOF())

	// The bound itself, through the engine: DefaultMaxDepth brackets fit.
	p = mustParser(t, strings.Repeat("(", DefaultMaxDepth)+"a"+strings.Repeat(")", DefaultMaxDepth))
	_, err = parseExpression(p)
	mustNoError(t, p.finish(err))
	mustEqual(t, 0, p.depth)
}

// TestMaxPathLength holds pathRun to MaxPathLength: a path production counts
// the separators it consumes, and nothing else counts.
func TestMaxPathLength(t *testing.T) {
	p := mustParser(t, "/a/b/c", MaxPathLength(2))
	run := p.newPathRun()
	for i, want := range []string{"", "", `1:5: syntax error: path has too many segments: found "/"`} {
		sep := p.next()
		err := run.separator(sep)
		p.next()
		if want == "" {
			mustNoError(t, err, "separator %d", i)
			continue
		}
		mustErrorIs(t, err, ErrPathTooLong)
		mustErrorText(t, err, want)
	}
	mustEqual(t, 0, p.newPathRun().separators, "each path counts from zero")
}

// TestMaxPathLengthRegressions are review finding 2's cases (PR #3187): the
// cursor once counted every / and . as a path separator, so a long division
// was refused as a long path.
func TestMaxPathLengthRegressions(t *testing.T) {
	withRules(t, testPrimaries, testPostfixes)
	src := "a" + strings.Repeat(" / a", DefaultMaxPathLength+1)
	p := mustParser(t, src)
	_, err := parseExpression(p)
	mustNoError(t, p.finish(err), "%d divisions", DefaultMaxPathLength+1)
	mustTrue(t, p.atEOF())
}

func TestOptions(t *testing.T) {
	_, err := ParseProgram([]byte("COMMIT"), MaxDepth(0))
	mustErrorText(t, err, "parser: MaxDepth(0): the bound must be at least 1")
	_, err = ParseProgram([]byte("COMMIT"), MaxPathLength(-1))
	mustErrorText(t, err, "parser: MaxPathLength(-1): the bound must be at least 1")
	p := mustParser(t, "")
	mustEqual(t, DefaultMaxDepth, p.cfg.maxDepth)
	mustEqual(t, DefaultMaxPathLength, p.cfg.maxPathLength)
}

func TestParseProgram(t *testing.T) {
	prog, err := ParseProgram([]byte("ROLLBACK"))
	mustNoError(t, err)
	mustEqual(t, "GQLProgram @1:1\n  Activity: TransactionActivity @1:1\n    End: RollbackCommand @1:1\n", ast.Dump(prog))
	// An ErrUnimplemented reaches the caller as it is. Area CAT parses CREATE
	// SCHEMA up to the directory path, area REF's, so the row holds in either
	// order the two land.
	prog, err = ParseProgram([]byte("CREATE SCHEMA /s"))
	var u ErrUnimplemented
	if errors.As(err, &u) {
		mustNil(t, prog)
		mustEqual(t, "absolute directory path", u.Production)
	} else {
		mustNoError(t, err)
	}
}

func TestWiden(t *testing.T) {
	s, err := widen[ast.EndTransactionCommand](&ast.CommitCommand{}, nil)
	mustNoError(t, err)
	_, isCommit := s.(*ast.CommitCommand)
	mustTrue(t, isCommit)
	s, err = widen[ast.EndTransactionCommand]((*ast.CommitCommand)(nil), ErrTooDeep)
	mustErrorIs(t, err, ErrTooDeep)
	mustNil(t, s, "a failed parse is a nil interface, not a nil pointer in one")
	mustPanic(t, func() {
		if _, err := widen[ast.EndTransactionCommand](&ast.SessionCloseCommand{}, nil); err != nil {
			t.Error(err)
		}
	})
}

// TestCallerArea holds callerArea to the stem rule: this file is parser's,
// which area F owns.
func TestCallerArea(t *testing.T) {
	mustEqual(t, "F", callerArea(t))
}

// TestRowProblem is the negative control of testProduction's refusals.
func TestRowProblem(t *testing.T) {
	owner := map[string]string{"own": "A", "other": "B"}
	stub := func(p string) string { return "1:3: ISO production <" + p + "> is not implemented" }
	for _, c := range []struct {
		row  productionCase
		want string
	}{
		{productionCase{want: "X"}, ""},
		{productionCase{err: stub("own")}, ""},
		{productionCase{err: stub("other")}, "the row expects area B's stub <other>"},
		{productionCase{}, "set exactly one of want and err"},
		{productionCase{want: "X", err: "e"}, "set exactly one of want and err"},
		{productionCase{err: "e", errAt: "1:1"}, "errAt goes with pending"},
		{productionCase{pending: []string{stub("other")}}, ""},
		{productionCase{pending: []string{stub("other")}, want: "X", errAt: "1:1"}, "set at most one"},
		{productionCase{pending: []string{"1:1: syntax error"}}, "is not an ErrUnimplemented's text"},
		{productionCase{pending: []string{stub("own")}}, "area A's own stub: expect it with err"},
	} {
		got := rowProblem("A", owner, c.row)
		if c.want == "" {
			mustEqual(t, "", got, "%+v", c.row)
			continue
		}
		mustContain(t, got, c.want, "%+v", c.row)
	}
}

// TestAcrossAreasProblem is the negative control of the pending form: a row
// stops where pending says while nothing it names has landed, then anywhere
// absent further along the chain, and never at a landed stub.
func TestAcrossAreasProblem(t *testing.T) {
	stop := ErrUnimplemented{Production: "y prod", Pos: ast.Pos{Line: 1, Column: 4}}
	row := productionCase{pending: []string{stop.Error()}, err: `1:9: syntax error: found "x"`}
	absent := func(string) bool { return true }
	landed := func(string) bool { return false }
	only := func(ps ...string) func(string) bool {
		return func(p string) bool { return slices.Contains(ps, p) }
	}
	n := &ast.Identifier{Pos: ast.Pos{Line: 1, Column: 1}, Name: "a", Form: ast.RegularIdentifier}
	eventual := &SyntaxError{Pos: ast.Pos{Line: 1, Column: 9}, Found: `"x"`}

	mustEqual(t, "", acrossAreasProblem(row, nil, stop, absent), "a named stop, still absent")
	mustContain(t, acrossAreasProblem(row, nil, stop, landed), "is implemented now")
	moved := ErrUnimplemented{Production: "y prod", Pos: ast.Pos{Line: 1, Column: 5}}
	mustContain(t, acrossAreasProblem(row, nil, moved, absent), "which pending does not name, and nothing pending names has landed")
	unnamed := ErrUnimplemented{Production: "w prod", Pos: ast.Pos{Line: 1, Column: 2}}
	mustContain(t, acrossAreasProblem(row, nil, unnamed, absent), "which pending does not name")

	// R2-1: Y has landed and calls Z's stub, which X's row could not name.
	chained := ErrUnimplemented{Production: "z prod", Pos: ast.Pos{Line: 1, Column: 7}}
	mustEqual(t, "", acrossAreasProblem(row, nil, chained, only("z prod")), "a later hand-over, still absent")
	mustContain(t, acrossAreasProblem(row, nil, chained, landed), "is implemented now")
	// R3-1: Y has landed and calls back into X, which X has not written yet.
	loop := ErrUnimplemented{Production: "x inner", Pos: ast.Pos{Line: 1, Column: 9}}
	mustEqual(t, "", acrossAreasProblem(row, nil, loop, only("x inner")), "a loop back into the row's own area")
	// A production pending pins, reached first elsewhere through a landed area.
	two := productionCase{pending: []string{stop.Error(), chained.Error()}, err: row.err}
	elsewhere := ErrUnimplemented{Production: "z prod", Pos: ast.Pos{Line: 1, Column: 12}}
	mustEqual(t, "", acrossAreasProblem(two, nil, elsewhere, only("z prod")), "a pinned production at another position, after a landing")
	mustContain(t, acrossAreasProblem(two, nil, elsewhere, absent), "nothing pending names has landed")

	mustEqual(t, "", acrossAreasProblem(row, nil, eventual, landed), "the eventual error")
	mustContain(t, acrossAreasProblem(row, nil, errors.New("other"), landed), "eventual error")

	at := productionCase{pending: row.pending, errAt: "1:9"}
	mustEqual(t, "", acrossAreasProblem(at, nil, eventual, landed))
	mustContain(t, acrossAreasProblem(at, nil, &SyntaxError{Pos: ast.Pos{Line: 1, Column: 8}}, landed), "want a syntax error at 1:9")

	ok := productionCase{pending: row.pending, want: "Identifier @1:1\n"}
	mustEqual(t, "", acrossAreasProblem(ok, n, nil, landed), "want is a prefix")
	mustContain(t, acrossAreasProblem(ok, n, eventual, landed), "want the parse to succeed")
	mustContain(t, acrossAreasProblem(productionCase{pending: row.pending, want: "Other @1:1"}, n, nil, landed), "want prefix")
	mustEqual(t, "", acrossAreasProblem(productionCase{pending: row.pending}, n, nil, landed), "no want: success is the result")

	// bd gqlc-ie2fj.2.21: while nothing pending names has landed, the parse
	// runs only through code that was there when the row was written, so it
	// must stop at a named stop; reaching the eventual result instead means it
	// never reached the stub it names, whatever the result.
	mustContain(t, acrossAreasProblem(ok, n, nil, absent), "without stopping where pending says")
	mustContain(t, acrossAreasProblem(row, nil, eventual, absent), "without stopping where pending says")
	mustContain(t, acrossAreasProblem(at, nil, eventual, absent), "without stopping where pending says")
	mustContain(t, acrossAreasProblem(productionCase{pending: row.pending}, n, nil, absent), "without stopping where pending says")
	mustEqual(t, "", acrossAreasProblem(two, n, eventual, only("y prod")), "one of two pending productions landed")
}
