package gql_test

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/grammar/lexfold"
	"github.com/chibidi-io/gqlc/internal/grammar/lexonce"
	"github.com/chibidi-io/gqlc/internal/grammar/nesting"
	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

// TestLexerErrorOrder pins which of a lexer error and a parser error Parse
// reports when a source has both. The lexer runs to its first error before the
// parse (lexonce), so its errors are replayed as the parser pulls tokens; reporting
// them all up front, or one token late, changes the first error on these
// sources (bd gqlc-jjot2.38).
func TestLexerErrorOrder(t *testing.T) {
	antlrOnly(t, "lexonce's replay order and ANTLR's error wording")
	for _, tc := range []struct {
		name, src, want string
	}{{
		name: "a parser error before a later bad character",
		src:  "CREATE PERTY GRAPH TYPE T AS { (:A { p :: INT }) } #",
		want: `syntax error at 1:7 near "PERTY": no viable alternative`,
	}, {
		name: "a parser error at a statement opening, a bad character just after it",
		src:  "CREATE PERTY # x",
		want: `syntax error at 1:7 near "PERTY": no viable alternative`,
	}, {
		name: "the same after OR REPLACE",
		src:  "CREATE OR REPLACE PERTY # x",
		want: `syntax error at 1:18 near "PERTY": no viable alternative`,
	}, {
		name: "the same after a graph type",
		src:  "CREATE PROPERTY GRAPH TYPE T AS { (:A) } CREATE PERTY # x",
		want: `syntax error at 1:48 near "PERTY": no viable alternative`,
	}, {
		name: "a failed match in a graph type's COPY OF, a bad character just after it",
		src:  "CREATE GRAPH TYPE t AS COPY PERTY # x",
		want: `syntax error at 1:28 near "PERTY": `,
	}, {
		name: "the same in COPY OF after OR REPLACE",
		src:  "CREATE OR REPLACE GRAPH TYPE t AS COPY PERTY # x",
		want: `syntax error at 1:39 near "PERTY": `,
	}, {
		name: "the same in COPY OF after another graph type",
		src:  "CREATE PROPERTY GRAPH TYPE T AS { (:A) } CREATE GRAPH TYPE t AS COPY PERTY # x",
		want: `syntax error at 1:69 near "PERTY": `,
	}, {
		name: "a failed match in a transaction opening",
		src:  "START PERTY # x",
		want: `syntax error at 1:6 near "PERTY": `,
	}, {
		name: "a SESSION opening neither SET, RESET nor CLOSE",
		src:  "SESSION PERTY # x",
		want: `syntax error at 1:8 near "PERTY": `,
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

// TestLexerErrorBeforeABrokenBound pins the order between a lexer error and
// the bounds checks that run before the parse: the earlier of the two in the
// source is reported. Lex stops at the first lexer error, so a bound broken
// after it is never counted; a bound broken before it is refused as before (bd
// gqlc-jjot2.44), and a parser error before the lexer error comes first.
func TestLexerErrorBeforeABrokenBound(t *testing.T) {
	antlrOnly(t, "the pre-scans over lexed tokens")
	for _, b := range []struct {
		name, src string
		err       error
	}{
		{"nesting", strings.Repeat("[", nesting.MaxDepth+1), gql.ErrNestingTooDeep},
		{"LIKE", "CREATE GRAPH TYPE G LIKE g", gql.ErrLikeGraphSource},
		{"path run", "RETURN 1" + strings.Repeat("/1", gql.MaxPathRun+1), gql.ErrPathTooLong},
	} {
		t.Run(b.name+"/lexer error first", func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader("# " + b.src))
			require.ErrorContains(t, err, "syntax error at 1:0: token recognition error")
			require.NotErrorIs(t, err, b.err)
		})
		t.Run(b.name+"/parser error before the lexer error", func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader("CREATE PERTY # " + b.src))
			require.ErrorContains(t, err, `syntax error at 1:7 near "PERTY"`)
			require.NotErrorIs(t, err, b.err)
		})
		t.Run(b.name+"/bound broken first", func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(b.src + " #"))
			require.ErrorIs(t, err, b.err)
		})
	}
	t.Run("another bound broken before the lexer error", func(t *testing.T) {
		deep := strings.Repeat("[", nesting.MaxDepth+1)
		path := "RETURN 1" + strings.Repeat("/1", gql.MaxPathRun+1)
		_, err := gql.New().Parse(strings.NewReader(deep + " # " + path))
		require.ErrorIs(t, err, gql.ErrNestingTooDeep)
	})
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

// TestParseStopsAtTheFirstError pins the cut without a clock: once the
// listener holds an error the token source hands the parser EOF, so what Parse
// allocates beyond lexing the source does not grow with the tokens after the
// first error. Measured 2026-12-04 at 217a03ea on the two heads below: flat at
// 420 and 336-337 with the cut, 460 to 4434 and 705 to 37288 without it, from
// 10 to 1000 trailing ", a" (bd gqlc-jjot2.42).
//
// Since bd gqlc-jjot2.44 Lex stops at a lexer error, so no token after one
// exists: a subcase whose first error is a lexer error now fails only with
// both Lex's cut and the source's removed. The source's cut is pinned by the
// parser-error-first subcase and by lexonce's TestSourceStopsOnceFailed.
func TestParseStopsAtTheFirstError(t *testing.T) {
	for _, tc := range []struct{ name, head string }{
		{"a parser error first", "CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: INT }) ) "},
		{"a lexer error first", "CREATE PROPERTY GRAPH TYPE T AS { # "},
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
	var err error
	parse := testing.AllocsPerRun(5, func() { _, err = gql.New().Parse(strings.NewReader(src)) })
	require.Error(t, err, "%q must be refused", src)
	lex := testing.AllocsPerRun(5, func() {
		lexonce.Lex(lexfold.NewGQLLexer(lexfold.NewStream(strings.NewReader(src), lexfold.GQL)))
	})
	return parse - lex
}
