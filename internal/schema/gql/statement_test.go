package gql_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

const oneGraphType = "CREATE PROPERTY GRAPH TYPE T AS { (:A { id :: INT }) }\n"

// TestStatementRefusals pins what each kind of statement opening gets: a
// statement whose grammar reaches an expression is ErrUnsupportedStatement,
// named by its first token; a token that opens nothing in GQL, or a statement
// parse reads but not where it stands, is the parser's syntax error.
func TestStatementRefusals(t *testing.T) {
	for _, tc := range []struct {
		src   string
		wants error
		near  string
	}{
		{"RETURN 1", gql.ErrUnsupportedStatement, `"RETURN" at 1:0`},
		{"MATCH (n) RETURN n", gql.ErrUnsupportedStatement, `"MATCH" at 1:0`},
		// ISO admits no statement after a session command, so the file is
		// malformed rather than refused (before ADR 0052's cutover, ANTLR
		// refused at SESSION before it parsed).
		{"SESSION SET SCHEMA /s " + oneGraphType, errSyntax, `1:22 near "CREATE"`},
		{"VALUE x = 1 " + oneGraphType, gql.ErrUnsupportedStatement, `"VALUE" at 1:0`},
		{"CALL p() " + oneGraphType, gql.ErrUnsupportedStatement, `"CALL" at 1:0`},
		{oneGraphType + "NEXT RETURN 1", gql.ErrUnsupportedStatement, `"RETURN" at 2:5`},
		// ISO separates two statements of different kinds with NEXT, so
		// INSERT is out of place here.
		{oneGraphType + "INSERT (:A)", errSyntax, `2:0 near "INSERT"`},
		{oneGraphType + "NEXT INSERT (:A)", gql.ErrUnsupportedStatement, `"INSERT" at 2:5`},
		{"CREATE GRAPH g ANY AS COPY OF h " + oneGraphType, gql.ErrUnsupportedStatement, `AS COPY OF at 1:19`},
		{"CREATE GRAPH g ANY AS COPY OF h", gql.ErrUnsupportedStatement, `AS COPY OF at 1:19`},
		{"CREATE GRAPH g ANY CREATE GRAPH TYPE u AS COPY OF v", gql.ErrCopyOfSource, ""},
		{"CREATE GRAPH g { (:X) } NEXT CREATE GRAPH TYPE u AS COPY OF v", gql.ErrCopyOfSource, ""},
		{"SESSION RESET", gql.ErrUnsupportedStatement, `"SESSION" at 1:0`},
		{"GRAPH x = CURRENT_GRAPH " + oneGraphType, gql.ErrUnsupportedStatement, `"GRAPH" at 1:0`},
		{"CREATE GRAPH g LIKE h " + oneGraphType, gql.ErrLikeGraphSource, "LIKE at 1:15"},
		{oneGraphType + oneGraphType, gql.ErrMultipleGraphTypes, ""},
		{oneGraphType + "NEXT " + oneGraphType, gql.ErrMultipleGraphTypes, ""},
		{"CREATE SCHEMA /s", gql.ErrNoGraphType, ""},
		{"CREATE GRAPH g ANY", gql.ErrNoGraphType, ""},
		{"DROP GRAPH TYPE T", gql.ErrNoGraphType, ""},
		// ISO admits an end transaction command after START TRANSACTION only
		// with a procedure between them.
		{"START TRANSACTION COMMIT", errSyntax, `1:18 near "COMMIT"`},
		{"-- nothing\n", gql.ErrNoGraphType, ""},
		{"", gql.ErrNoGraphType, ""},
	} {
		t.Run(tc.src, func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(tc.src))
			skipPending(t, err)
			requireOutcome(t, err, tc.wants)
			require.Contains(t, err.Error(), tc.near)
		})
	}

	for _, src := range []string{
		"fish", oneGraphType + "fish", "NEXT " + oneGraphType, "SESSION PERTY",
		oneGraphType + "COMMIT NEXT RETURN 1", "CREATE PERTY GRAPH TYPE T AS { (:A) }", oneGraphType + ")",
		oneGraphType + "AT /s", oneGraphType + "START TRANSACTION", oneGraphType + "COMMIT " + oneGraphType,
		oneGraphType + "SESSION CLOSE COMMIT", oneGraphType + "NEXT", oneGraphType + "NEXT COMMIT",
	} {
		t.Run(src, func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(src))
			require.Error(t, err)
			require.True(t, isSyntaxError(err), "got %q", err)
		})
	}
}

// TestExpressionFreeNeighbours pins that the statements of a gqlProgram that
// reach no expression are read around a graph type, and contribute nothing to
// the schema, as before gqlc-jjot2.37. ISO GQL is accepted where gqlc can.
func TestExpressionFreeNeighbours(t *testing.T) {
	want, err := gql.New().Parse(strings.NewReader(oneGraphType))
	require.NoError(t, err)
	for _, src := range []string{
		"AT /s " + oneGraphType,
		"START TRANSACTION " + oneGraphType + "COMMIT",
		"START TRANSACTION READ WRITE AT /s " + oneGraphType + "ROLLBACK SESSION CLOSE",
		oneGraphType + "COMMIT",
		oneGraphType + "SESSION CLOSE",
		"CREATE SCHEMA /s " + oneGraphType,
		"DROP SCHEMA /s " + oneGraphType,
		"DROP GRAPH TYPE u " + oneGraphType,
		"DROP PROPERTY GRAPH g " + oneGraphType,
		"CREATE GRAPH g ANY " + oneGraphType,
		"CREATE GRAPH g { (:X { x :: STRING }) } " + oneGraphType,
		oneGraphType + "CREATE OR REPLACE GRAPH g TYPED u",
		"CREATE SCHEMA /s NEXT YIELD a " + oneGraphType,
		"CREATE SCHEMA /s NEXT " + oneGraphType,
	} {
		t.Run(src, func(t *testing.T) {
			got, err := gql.New().Parse(strings.NewReader(src))
			skipPending(t, err)
			require.NoError(t, err)
			require.Equal(t, want, got)
		})
	}
}

// TestGraphTypeOpenings pins that every spelling of a createGraphTypeStatement
// opening reaches the parser, including `AS COPY OF`, the graph type source
// ISO's <graph type source> spells (GQL.g4 read it as a CREATE GRAPH statement
// for a graph named TYPE until gqlc-jjot2.37).
func TestGraphTypeOpenings(t *testing.T) {
	for _, opening := range []string{
		"CREATE GRAPH TYPE", "CREATE PROPERTY GRAPH TYPE", "CREATE GRAPH TYPE IF NOT EXISTS",
		"CREATE OR REPLACE GRAPH TYPE", "CREATE OR REPLACE PROPERTY GRAPH TYPE",
	} {
		t.Run(opening, func(t *testing.T) {
			got, err := gql.New().Parse(strings.NewReader(opening + " T AS { (:A { id :: INT }) }"))
			require.NoError(t, err)
			require.Len(t, got.Nodes, 1)

			_, err = gql.New().Parse(strings.NewReader(opening + " T AS COPY OF other"))
			require.ErrorIs(t, err, gql.ErrCopyOfSource)
		})
	}
}

// TestOpeningWord pins how ErrUnsupportedStatement names a statement: by the
// word at its first token, read rune by rune, so a non-ASCII letter does not
// cut the word short (bd gqlc-ie2fj.3.1), or by its first character when no
// word starts there.
func TestOpeningWord(t *testing.T) {
	for _, tc := range []struct {
		src  string
		off  int
		want string
	}{
		{"RETURN 1", 0, "RETURN"},
		{"x RETURN_2 y", 2, "RETURN_2"},
		{"naïve x", 0, "naïve"},
		{"Ωmega(", 0, "Ωmega"},
		{"(x)", 0, "("},
		{"é", 0, "é"},
		{"", 0, ""},
		{"x", 5, ""},
	} {
		require.Equal(t, tc.want, gql.OpeningWord([]byte(tc.src), tc.off), "%q at %d", tc.src, tc.off)
	}
}
