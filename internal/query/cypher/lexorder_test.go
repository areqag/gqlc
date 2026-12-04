package cypher_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/areqag/gqlc/internal/query/cypher"
)

// TestLexerErrorOrder pins which of a lexer error and a parser error Parse
// reports when a query has both. The lexer runs to EOF before the parse
// (lexonce), so its errors are replayed as the parser pulls tokens; reporting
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
