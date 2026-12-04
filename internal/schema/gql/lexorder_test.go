package gql_test

import (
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
