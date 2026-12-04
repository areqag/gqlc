package gql_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/areqag/gqlc/internal/schema/gql"
)

const oneGraphType = "CREATE PROPERTY GRAPH TYPE T AS { (:A { id :: INT }) }\n"

func nestedCase(depth int) string {
	return strings.Repeat("CASE WHEN TRUE THEN ", depth) + "1" + strings.Repeat(" END", depth)
}

// TestRefusalPrecedesPrediction pins, without a clock, that a statement other
// than CREATE GRAPH TYPE, and LIKE's graph expression, are refused before the
// parser predicts across them: what Parse allocates beyond lexing does not grow
// with the refused input. Each shape is one gqlc-jjot2.34, .35 or .37 measured
// at a second or more under 16 KiB when Parse still parsed a whole gqlProgram;
// parsing them grows these allocations by thousands per added repetition.
func TestRefusalPrecedesPrediction(t *testing.T) {
	for _, tc := range []struct {
		name  string
		src   func(n int) string
		few   int
		many  int
		wants error
	}{{
		name: "binary chain in WHERE (jjot2.34)",
		src:  func(n int) string { return "MATCH (n) WHERE " + strings.Repeat("1+", n) + "1 RETURN n" },
		few:  10, many: 1000, wants: gql.ErrNotGraphTypeStatement,
	}, {
		name: "AND chain in WHERE (jjot2.34)",
		src:  func(n int) string { return "MATCH (n) WHERE " + strings.Repeat("1 AND ", n) + "1 RETURN n" },
		few:  10, many: 1000, wants: gql.ErrNotGraphTypeStatement,
	}, {
		name: "binary chain in a property map (jjot2.34)",
		src:  func(n int) string { return "MATCH (n {a: " + strings.Repeat("1+", n) + "1}) RETURN n" },
		few:  10, many: 1000, wants: gql.ErrNotGraphTypeStatement,
	}, {
		name: "prefix runs inside brackets (jjot2.35)",
		src: func(n int) string {
			return "MATCH (n) WHERE " + strings.Repeat("("+strings.Repeat("NOT ", 32), n) + "TRUE" + strings.Repeat(")", n)
		},
		few: 2, many: 64, wants: gql.ErrNotGraphTypeStatement,
	}, {
		name: "nested CASE (jjot2.35)",
		src:  func(n int) string { return "RETURN " + nestedCase(n) },
		few:  2, many: 200, wants: gql.ErrNotGraphTypeStatement,
	}, {
		name: "many dotted RETURN items (jjot2.37)",
		src:  func(n int) string { return "MATCH (n) RETURN " + strings.Repeat("n.a, ", n) + "n.a" },
		few:  10, many: 1000, wants: gql.ErrNotGraphTypeStatement,
	}, {
		name: "NEXT statements (jjot2.37)",
		src:  func(n int) string { return strings.Repeat("MATCH (n) RETURN n NEXT ", n) + "MATCH (n) RETURN n" },
		few:  2, many: 200, wants: gql.ErrNotGraphTypeStatement,
	}, {
		name: "a query after a graph type",
		src: func(n int) string {
			return oneGraphType + "NEXT MATCH (n) WHERE " + strings.Repeat("1+", n) + "1 RETURN n"
		},
		few: 10, many: 1000, wants: gql.ErrNotGraphTypeStatement,
	}, {
		name: "a procedure call after a graph type",
		src:  func(n int) string { return oneGraphType + "CALL p(" + nestedCase(n) + ")" },
		few:  2, many: 200, wants: gql.ErrNotGraphTypeStatement,
	}, {
		name: "a session command before a graph type",
		src:  func(n int) string { return "SESSION SET VALUE $x = " + strings.Repeat("1+", n) + "1 " + oneGraphType },
		few:  10, many: 1000, wants: gql.ErrNotGraphTypeStatement,
	}, {
		name: "a query inside LIKE's graph expression",
		src: func(n int) string {
			return "CREATE GRAPH TYPE G LIKE (VALUE { MATCH (n) RETURN " + strings.Repeat("n.a, ", n) + "n.a })"
		},
		few: 10, many: 1000, wants: gql.ErrLikeGraphSource,
	}, {
		name: "nested CASE inside LIKE's graph expression",
		src:  func(n int) string { return "CREATE GRAPH TYPE G LIKE (" + nestedCase(n) + ")" },
		few:  2, many: 200, wants: gql.ErrLikeGraphSource,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(tc.src(tc.many)))
			require.ErrorIs(t, err, tc.wants)
			few, many := parseAllocs(t, tc.src(tc.few)), parseAllocs(t, tc.src(tc.many))
			require.Less(t, many-few, 50.0,
				"Parse's own allocations grew from %.0f to %.0f as the refused input grew: the parser is predicting across it", few, many)
		})
	}
}

// TestStatementRefusals pins what each kind of statement opening gets: a
// statement GQL defines other than CREATE GRAPH TYPE is ErrNotGraphTypeStatement,
// named by its first token, and a token that opens nothing in GQL is the
// parser's syntax error.
func TestStatementRefusals(t *testing.T) {
	for _, tc := range []struct {
		src   string
		wants error
		near  string
	}{
		{"RETURN 1", gql.ErrNotGraphTypeStatement, `"RETURN" at 1:0`},
		{"MATCH (n) RETURN n", gql.ErrNotGraphTypeStatement, `"MATCH" at 1:0`},
		{"START TRANSACTION " + oneGraphType + "COMMIT", gql.ErrNotGraphTypeStatement, `"START" at 1:0`},
		{"CREATE SCHEMA /s", gql.ErrNotGraphTypeStatement, `"CREATE" at 1:0`},
		{"CREATE GRAPH g ANY", gql.ErrNotGraphTypeStatement, `"CREATE" at 1:0`},
		{"CREATE OR REPLACE PROPERTY GRAPH g ANY", gql.ErrNotGraphTypeStatement, `"CREATE" at 1:0`},
		{"DROP GRAPH TYPE T", gql.ErrNotGraphTypeStatement, `"DROP" at 1:0`},
		{oneGraphType + "COMMIT", gql.ErrNotGraphTypeStatement, `"COMMIT" at 2:0`},
		{oneGraphType + "CREATE GRAPH g ANY", gql.ErrNotGraphTypeStatement, `"CREATE" at 2:0`},
		{oneGraphType + "NEXT RETURN 1", gql.ErrNotGraphTypeStatement, `"NEXT" at 2:0`},
		{oneGraphType + oneGraphType, gql.ErrMultipleGraphTypes, ""},
		{"-- nothing\n", gql.ErrNoGraphType, ""},
		{"", gql.ErrNoGraphType, ""},
	} {
		t.Run(tc.src, func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(tc.src))
			require.ErrorIs(t, err, tc.wants)
			require.Contains(t, err.Error(), tc.near)
		})
	}

	for _, src := range []string{"fish", oneGraphType + "fish", "CREATE PERTY GRAPH TYPE T AS { (:A) }", oneGraphType + ")"} {
		t.Run(src, func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(src))
			require.Error(t, err)
			require.True(t, isSyntaxError(err), "a token that opens no GQL statement is a syntax error, got %q", err)
		})
	}
}

// TestGraphTypeOpenings pins that every spelling of a createGraphTypeStatement
// opening reaches the parser, including `AS COPY OF`, which a gqlProgram reads
// as a CREATE GRAPH statement (TestCorpusSpellingTraps) and Parse reads as the
// graph type source ISO's graphTypeSource spells.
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
