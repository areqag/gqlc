package lexonce_test

import (
	"fmt"
	"testing"

	"github.com/antlr4-go/antlr/v4"
	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/grammar/gql/gen"
	"github.com/chibidi-io/gqlc/internal/grammar/lexonce"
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

// TestSourceReplaysErrorsBeforeTheirToken pins that a lexer error is reported
// in the NextToken call that hands out the token after it, as the live lexer
// reported it, and that Lex itself reports none. Lex stops at the first error,
// so the second '#' of "##" is never lexed and the token after it is EOF.
func TestSourceReplaysErrorsBeforeTheirToken(t *testing.T) {
	x := lex("a ## b # c")
	l := &log{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	src := x.Source(l, func() bool { return false })
	require.Empty(t, l.events, "Lex reported an error itself")
	for {
		tok := src.NextToken()
		if tok.GetChannel() == antlr.TokenDefaultChannel {
			l.events = append(l.events, fmt.Sprintf("token %d", tok.GetTokenType()))
		}
		if tok.GetTokenType() == antlr.TokenEOF {
			break
		}
	}
	require.Equal(t, []string{
		fmt.Sprintf("token %d", gen.GQLLexerREGULAR_IDENTIFIER),
		"error 1:2", fmt.Sprintf("token %d", antlr.TokenEOF),
	}, l.events)
}

// TestLexStopsAtTheFirstError pins that Lex reads nothing past the first
// lexer error, so the bounds checks over Tokens do not see past it either, and
// that a run of refused runes, which the lexer recovers from inside one
// NextToken call, costs one error rather than one per rune.
func TestLexStopsAtTheFirstError(t *testing.T) {
	x := lex("a #### b c")
	var got []int
	for _, tok := range x.Tokens {
		got = append(got, tok.GetTokenType())
	}
	require.Equal(t, []int{gen.GQLLexerREGULAR_IDENTIFIER, gen.GQLLexerSP, antlr.TokenEOF}, got)
	l := &log{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	src := x.Source(l, func() bool { return false })
	require.Equal(t, gen.GQLLexerREGULAR_IDENTIFIER, src.NextToken().GetTokenType())
	require.Equal(t, gen.GQLLexerSP, src.NextToken().GetTokenType())
	require.Equal(t, antlr.TokenEOF, src.NextToken().GetTokenType())
	require.Equal(t, []string{"error 1:2"}, l.events)
}

// TestSourceStopsOnceFailed pins the source's cut: once failed reports true
// it hands out EOF, so a parser does not recover from every later error. The
// source has no lexer error, so Lex's own cut plays no part.
func TestSourceStopsOnceFailed(t *testing.T) {
	x := lex("a b c")
	failed := false
	src := x.Source(&log{DefaultErrorListener: antlr.NewDefaultErrorListener()}, func() bool { return failed })
	require.Equal(t, "a", src.NextToken().GetText())
	failed = true
	for range 3 {
		require.Equal(t, antlr.TokenEOF, src.NextToken().GetTokenType())
	}
}

// TestLexKeepsEveryChannel pins that Tokens is the lexer's whole output on a
// source with no lexer error, hidden channel included, ending in EOF: the
// bounds checks read it.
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
// reaches this through one; without the early return the pull past the end
// indexes past Tokens and panics (bd gqlc-jjot2.42, mutation M7 of the gqlc-jjot2.38 review).
func TestSourceKeepsReturningEOF(t *testing.T) {
	x := lex("a")
	src := x.Source(&log{DefaultErrorListener: antlr.NewDefaultErrorListener()}, func() bool { return false })
	require.Equal(t, "a", src.NextToken().GetText())
	// The source's own EOF, then three pulls past it.
	for range 4 {
		require.Equal(t, antlr.TokenEOF, src.NextToken().GetTokenType())
	}
}
