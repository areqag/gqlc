package lexonce_test

import (
	"fmt"
	"testing"

	"github.com/antlr4-go/antlr/v4"
	"github.com/stretchr/testify/require"

	"github.com/areqag/gqlc/internal/grammar/gql/gen"
	"github.com/areqag/gqlc/internal/grammar/lexonce"
)

// log is an error listener that records, in one sequence, each error it is
// told and each token the source hands out after it.
type log struct {
	*antlr.DefaultErrorListener
	events []string
}

func (l *log) SyntaxError(_ antlr.Recognizer, _ any, line, column int, _ string, _ antlr.RecognitionException) {
	l.events = append(l.events, fmt.Sprintf("error %d:%d", line, column))
}

func lex(src string) *lexonce.Lexed {
	return lexonce.Lex(gen.NewGQLLexer(antlr.NewInputStream(src)))
}

// TestSourceReplaysErrorsBeforeTheirToken pins that each lexer error is
// reported in the NextToken call that hands out the token after it, as the
// live lexer reported it, and that Lex itself reports none.
func TestSourceReplaysErrorsBeforeTheirToken(t *testing.T) {
	x := lex("a # b ## c")
	l := &log{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	src := x.Source(l, func() bool { return false })
	require.Empty(t, l.events, "Lex reported an error itself")
	for {
		tok := src.NextToken()
		if tok.GetChannel() == antlr.TokenDefaultChannel {
			l.events = append(l.events, "token "+tok.GetText())
		}
		if tok.GetTokenType() == antlr.TokenEOF {
			break
		}
	}
	require.Equal(t, []string{
		"token a",
		"error 1:2", "token b",
		"error 1:6", "error 1:7", "token c",
		"token <EOF>",
	}, l.events)
}

// TestSourceStopsOnceFailed pins the cut: once failed reports true the source
// hands out EOF, so a parser does not recover from every later error.
func TestSourceStopsOnceFailed(t *testing.T) {
	x := lex("a b # c d")
	failed := false
	src := x.Source(&log{DefaultErrorListener: antlr.NewDefaultErrorListener()}, func() bool { return failed })
	require.Equal(t, "a", src.NextToken().GetText())
	failed = true
	for range 3 {
		require.Equal(t, antlr.TokenEOF, src.NextToken().GetTokenType())
	}
}

// TestLexKeepsEveryChannel pins that Tokens is the lexer's whole output,
// hidden channel included, ending in EOF: the bounds checks read it.
func TestLexKeepsEveryChannel(t *testing.T) {
	x := lex("a /* c */ b")
	var got []string
	for _, tok := range x.Tokens {
		got = append(got, fmt.Sprintf("%s@%d", tok.GetText(), tok.GetChannel()))
	}
	require.Len(t, got, 6)
	require.Equal(t, "<EOF>@0", got[len(got)-1])
	require.Contains(t, got, "/* c */@1")
}

// TestSourceKeepsReturningEOF pins antlr.TokenSource's contract that a source
// past its end keeps answering EOF, with failed reporting false throughout.
// antlr v4.13.1's CommonTokenStream stops pulling at EOF, so no parser here
// reaches this through one;
// without the early return the pull past the end indexes past Tokens and
// panics (bd gqlc-jjot2.42, mutation M7 of the gqlc-jjot2.38 review).
func TestSourceKeepsReturningEOF(t *testing.T) {
	x := lex("a")
	src := x.Source(&log{DefaultErrorListener: antlr.NewDefaultErrorListener()}, func() bool { return false })
	require.Equal(t, "a", src.NextToken().GetText())
	// The source's own EOF, then three pulls past it.
	for range 4 {
		require.Equal(t, antlr.TokenEOF, src.NextToken().GetTokenType())
	}
}
