package gql_test

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/areqag/gqlc/internal/schema/gql"
)

// TestLexerErrorOrder pins which of a lexer error and a parser error Parse
// reports when a source has both. The lexer runs to EOF before the parse
// (lexonce), so its errors are replayed as the parser pulls tokens; reporting
// them all up front, or one token late, changes the first error on these
// sources (bd gqlc-jjot2.38).
func TestLexerErrorOrder(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
	}{{
		name: "a parser error before a later bad character",
		src:  "CREATE PERTY GRAPH TYPE T AS { (:A { p :: INT }) } #",
		want: `syntax error at 1:7 near "PERTY": no viable alternative`,
	}, {
		name: "a bad character the parser's lookahead reaches before it reports",
		src:  "CREATE PROPERTY GRAPH TYPE T AS { (m :Sample { s :: STRI\x9fNG, c :: CHAR(8) }) }",
		want: "syntax error at 1:56: token recognition error",
	}, {
		name: "a bad character before any parser error",
		src:  "# CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: INT }) }",
		want: "syntax error at 1:0: token recognition error",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(tc.src))
			require.Error(t, err)
			require.True(t, strings.HasPrefix(err.Error(), tc.want), "got %q, want prefix %q", err, tc.want)
		})
	}
}

// TestParseWritesNothingToStderr pins that a lexer error reaches the caller
// only as Parse's error. ANTLR gives every lexer a console listener that
// prints each error to os.Stderr; lexonce.Lex replaces the lexer's listeners
// with its recorder, and without that the answers stay right and every
// refused character prints a line over gqlc's own output (bd gqlc-jjot2.42,
// mutation M6 of the gqlc-jjot2.38 review).
func TestParseWritesNothingToStderr(t *testing.T) {
	for _, src := range []string{"CREATE PROPERTY GRAPH TYPE T AS { (:A) } #", "#", "\x9f\x9f", "\"\x9f"} {
		t.Run(src, func(t *testing.T) {
			var err error
			printed := stderrOf(t, func() { _, err = gql.New().Parse(strings.NewReader(src)) })
			require.Error(t, err, "the source has a lexer error")
			require.Empty(t, printed, "Parse must answer its caller and say nothing to anyone else")
		})
	}
}

// stderrOf runs fn with os.Stderr redirected and returns what it wrote. The
// writer is closed before the read: fn is synchronous and a grammar diagnostic
// fits the pipe buffer, so the read then terminates.
func stderrOf(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	require.NoError(t, err)
	saved := os.Stderr
	os.Stderr = w
	fn()
	os.Stderr = saved
	require.NoError(t, w.Close())
	printed, err := io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, r.Close())
	return string(printed)
}
