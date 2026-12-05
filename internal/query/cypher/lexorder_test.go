package cypher_test

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/grammar/lexfold"
	"github.com/chibidi-io/gqlc/internal/grammar/lexonce"
	"github.com/chibidi-io/gqlc/internal/grammar/nesting"
	"github.com/chibidi-io/gqlc/internal/query/cypher"
)

// TestLexerErrorOrder pins which of a lexer error and a parser error Parse
// reports when a query has both. The lexer runs to its first error before the
// parse (lexonce), so its errors are replayed as the parser pulls tokens; reporting
// them all up front, or one token late, changes the first error on these
// queries (bd gqlc-jjot2.38).
func TestLexerErrorOrder(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
	}{{
		name: "a parser error before a later bad character",
		src:  "MATCH (n:Person) DETAC@H DELETE n",
		want: `syntax error at 1:17 near "DETAC": no viable alternative`,
	}, {
		name: "an unterminated string before the parser's error at EOF",
		src:  "MATCH '(n:Person) DETACH DELETE n",
		want: "syntax error at 1:6: token recognition error",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := cypher.New().Parse(strings.NewReader(tc.src))
			require.Error(t, err)
			require.True(t, strings.HasPrefix(err.Error(), tc.want), "got %q, want prefix %q", err, tc.want)
		})
	}
}

// TestLexerErrorBeforeTooDeep pins the order between a lexer error and the
// nesting bound, which is checked before the parse: the earlier of the two in
// the query is reported. Lex stops at the first lexer error, so brackets after
// it are never counted; brackets too deep before it are refused as before (bd
// gqlc-jjot2.44), and a parser error before the lexer error comes first.
func TestLexerErrorBeforeTooDeep(t *testing.T) {
	deep := "RETURN " + strings.Repeat("[", nesting.MaxDepth+1)
	_, err := cypher.New().Parse(strings.NewReader("# " + deep))
	require.ErrorContains(t, err, "syntax error at 1:0: token recognition error")
	require.NotErrorIs(t, err, cypher.ErrNestingTooDeep)

	_, err = cypher.New().Parse(strings.NewReader("RETURN 1 ) # " + deep))
	require.ErrorContains(t, err, "syntax error at 1:9", "a parser error before the lexer error comes first")
	require.NotErrorIs(t, err, cypher.ErrNestingTooDeep)

	_, err = cypher.New().Parse(strings.NewReader(deep + " #"))
	require.ErrorIs(t, err, cypher.ErrNestingTooDeep)
}

// TestParseWritesNothingToStderr pins that a lexer error reaches the caller
// only as Parse's error. ANTLR gives every lexer a console listener that
// prints each error to os.Stderr; lexonce.Lex replaces the lexer's listeners
// with its recorder, and without that the answers stay right and every
// refused character prints a line over gqlc's own output (bd gqlc-jjot2.42,
// mutation M6 of the gqlc-jjot2.38 review).
func TestParseWritesNothingToStderr(t *testing.T) {
	for _, src := range []string{"RETURN #", "MATCH (n) RETURN n # ##", "\x9f\x9f", "/*\x9f"} {
		t.Run(src, func(t *testing.T) {
			var err error
			printed := stderrOf(t, func() { _, err = cypher.New().Parse(strings.NewReader(src)) })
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

// TestParseStopsAtTheFirstError pins the cut without a clock: once the
// listener holds an error the token source hands the parser EOF, so what Parse
// allocates beyond lexing the source does not grow with the tokens after the
// first error. Without the cut the parser recovers through every one of them:
// measured 2026-12-04 at 7db8677d, its own allocations went from about 400 at
// 10 trailing ", a" to about 6400 at 1000, against a flat 403 with it (bd
// gqlc-jjot2.42, mutation M9 of the gqlc-jjot2.38 review).
//
// Since bd gqlc-jjot2.44 Lex stops at a lexer error, so no token after one
// exists: a subcase whose first error is a lexer error now fails only with
// both Lex's cut and the source's removed. The source's cut is pinned by the
// parser-error-first subcase and by lexonce's TestSourceStopsOnceFailed.
func TestParseStopsAtTheFirstError(t *testing.T) {
	for _, tc := range []struct{ name, head string }{
		{"a parser error first", "RETURN 1 ) "},
		{"a lexer error first", "RETURN # "},
		{"an error inside ORDER BY", "MATCH (n) RETURN n ORDER BY a # "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			few, many := parseAllocs(t, tc.head+strings.Repeat(", a", 10)), parseAllocs(t, tc.head+strings.Repeat(", a", 1000))
			require.Less(t, many-few, 50.0,
				"Parse's own allocations grew from %.0f to %.0f over 990 more tokens after the first error: "+
					"either the parser is recovering past it, or Parse gained a pass that allocates per token", few, many)
		})
	}
}

// parseAllocs is what Parse allocates on src beyond lexing it once. Every
// src here is refused, which the caller's bound relies on: it measures the
// refusing path.
func parseAllocs(t *testing.T, src string) float64 {
	t.Helper()
	p := cypher.New()
	var err error
	parse := testing.AllocsPerRun(5, func() { _, err = p.Parse(strings.NewReader(src)) })
	require.Error(t, err, "%q must be refused", src)
	lex := testing.AllocsPerRun(5, func() {
		lexonce.Lex(lexfold.NewCypherLexer(lexfold.NewStream(strings.NewReader(src), lexfold.Cypher)))
	})
	return parse - lex
}
