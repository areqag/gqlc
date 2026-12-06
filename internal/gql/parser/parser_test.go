package parser

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

func mustParser(t *testing.T, src string, opts ...Option) *parser {
	t.Helper()
	p, err := newParser([]byte(src), opts)
	require.NoError(t, err)
	return p
}

func TestCursorLookahead(t *testing.T) {
	p := mustParser(t, "create ( graph")
	require.True(t, p.atKeyword("CREATE"), "keywords match in any case")
	require.False(t, p.atKeyword("CREAT"))
	require.True(t, p.peekSymbol(1, "("))
	require.False(t, p.peekSymbol(1, ")"))
	require.True(t, p.peekKeyword(2, "GRAPH"))
	require.Equal(t, tokEOF, p.peek(3).kind)
	require.Equal(t, ast.Pos{Offset: 0, Line: 1, Column: 1}, p.pos(), "looking ahead consumes nothing")
}

func TestCursorAcceptAndExpect(t *testing.T) {
	p := mustParser(t, "NOT NULL ( ) x")
	require.False(t, p.acceptKeyword("NULL"))
	require.False(t, p.acceptSymbol("("))
	tk, err := p.expectKeywords("NOT", "NULL")
	require.NoError(t, err)
	require.Equal(t, 1, tk.pos.Column, "expectKeywords returns the first keyword")
	require.True(t, p.acceptSymbol("("))
	_, err = p.expectKeyword("Y")
	require.EqualError(t, err, `1:12: syntax error: found ")", expected Y`)
	tk, err = p.expectSymbol(")")
	require.NoError(t, err)
	require.Equal(t, 12, tk.pos.Column)
	_, err = p.expectSymbol(";")
	require.EqualError(t, err, `1:14: syntax error: found "x", expected ";"`)
	require.True(t, p.acceptKeyword("X"))
	require.True(t, p.atEOF())
	require.Equal(t, tokEOF, p.next().kind, "next never consumes end of input")
	require.Equal(t, "x", p.prev.text)
	_, err = p.expectKeywords("A", "B")
	require.EqualError(t, err, `1:15: syntax error: found end of input, expected A`)
}

func TestUnexpectedAhead(t *testing.T) {
	p := mustParser(t, "a b #")
	require.EqualError(t, p.unexpectedAhead(1, "C"), `1:3: syntax error: found "b", expected C`)
	require.EqualError(t, p.unexpectedAhead(2, "C"), `1:5: syntax error: character cannot begin a token: found "#"`,
		"a lexical error ahead is the first error in the input")
	require.NoError(t, p.err, "looking at an error ahead does not reach it")
}

// TestStickyLexicalError holds that a lexical error becomes the parse's error
// when it is reached, and that the cursor then reports end of input.
func TestStickyLexicalError(t *testing.T) {
	p := mustParser(t, "a #")
	p.next()
	require.True(t, p.atEOF())
	require.EqualError(t, p.finish(p.unexpected("B")), `1:3: syntax error: character cannot begin a token: found "#"`)
	require.NoError(t, mustParser(t, "a").finish(nil))
}

func TestMaxDepth(t *testing.T) {
	p := mustParser(t, "( [ { < -[ ~[ <-[ ]-> ]~ ]- > } ] )", MaxDepth(7))
	for !p.atEOF() {
		p.next()
	}
	require.NoError(t, p.finish(nil), "seven brackets fit a bound of seven")
	require.Equal(t, 0, p.depth, "each closer closes")

	p = mustParser(t, "(((", MaxDepth(2))
	for !p.atEOF() {
		p.next()
	}
	err := p.finish(nil)
	require.ErrorIs(t, err, ErrTooDeep)
	require.EqualError(t, err, `1:3: syntax error: brackets nested too deep: found "("`)
}

func TestMaxPathLength(t *testing.T) {
	p := mustParser(t, "/a/b/c x /d", MaxPathLength(3))
	for !p.atEOF() {
		p.next()
	}
	require.NoError(t, p.finish(nil), "a token that is not a separator ends the run")

	p = mustParser(t, "../a/b", MaxPathLength(2))
	for !p.atEOF() {
		p.next()
	}
	err := p.finish(nil)
	require.ErrorIs(t, err, ErrPathTooLong)
	require.EqualError(t, err, `1:5: syntax error: path has too many segments: found "/"`)
}

func TestOptions(t *testing.T) {
	_, err := ParseProgram([]byte("COMMIT"), MaxDepth(0))
	require.EqualError(t, err, "parser: MaxDepth(0): the bound must be at least 1")
	_, err = ParseProgram([]byte("COMMIT"), MaxPathLength(-1))
	require.EqualError(t, err, "parser: MaxPathLength(-1): the bound must be at least 1")
	p := mustParser(t, "")
	require.Equal(t, DefaultMaxDepth, p.cfg.maxDepth)
	require.Equal(t, DefaultMaxPathLength, p.cfg.maxPathLength)
}

func TestParseProgram(t *testing.T) {
	prog, err := ParseProgram([]byte("ROLLBACK"))
	require.NoError(t, err)
	require.Equal(t, "GQLProgram @1:1\n  Activity: TransactionActivity @1:1\n    End: RollbackCommand @1:1\n", ast.Dump(prog))
	prog, err = ParseProgram([]byte("CREATE SCHEMA /s"))
	require.Nil(t, prog)
	var u ErrUnimplemented
	require.ErrorAs(t, err, &u)
	require.Equal(t, "create schema statement", u.Production)
}

func TestWiden(t *testing.T) {
	s, err := widen[ast.EndTransactionCommand](&ast.CommitCommand{}, nil)
	require.NoError(t, err)
	require.IsType(t, &ast.CommitCommand{}, s)
	s, err = widen[ast.EndTransactionCommand]((*ast.CommitCommand)(nil), ErrTooDeep)
	require.ErrorIs(t, err, ErrTooDeep)
	require.Nil(t, s, "a failed parse is a nil interface, not a nil pointer in one")
	require.Panics(t, func() {
		if _, err := widen[ast.EndTransactionCommand](&ast.SessionCloseCommand{}, nil); err != nil {
			t.Error(err)
		}
	})
}
