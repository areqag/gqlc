package gql_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

const oneGraphType = "CREATE PROPERTY GRAPH TYPE T AS { (:A { id :: INT }) }\n"

func nestedCase(depth int) string {
	return strings.Repeat("CASE WHEN TRUE THEN ", depth) + "1" + strings.Repeat(" END", depth)
}

// TestRefusalPrecedesPrediction pins, without a clock, that a statement whose
// grammar reaches an expression, LIKE's graph expression, and a CREATE GRAPH
// copy source are refused before the parser predicts across them: what Parse
// allocates beyond lexing does not grow with the refused input. Each shape is
// one gqlc-jjot2.34, .35 or .37 measured at a second or more under 16 KiB when
// Parse still parsed a whole gqlProgram; parsing them grows these allocations
// by thousands per added repetition.
func TestRefusalPrecedesPrediction(t *testing.T) {
	antlrOnly(t, "statement refusal ahead of ANTLR prediction")
	for _, tc := range []struct {
		name  string
		src   func(n int) string
		few   int
		many  int
		wants error
	}{{
		name: "binary chain in WHERE (jjot2.34)",
		src:  func(n int) string { return "MATCH (n) WHERE " + strings.Repeat("1+", n) + "1 RETURN n" },
		few:  10, many: 1000, wants: gql.ErrUnsupportedStatement,
	}, {
		name: "AND chain in WHERE (jjot2.34)",
		src:  func(n int) string { return "MATCH (n) WHERE " + strings.Repeat("1 AND ", n) + "1 RETURN n" },
		few:  10, many: 1000, wants: gql.ErrUnsupportedStatement,
	}, {
		name: "binary chain in a property map (jjot2.34)",
		src:  func(n int) string { return "MATCH (n {a: " + strings.Repeat("1+", n) + "1}) RETURN n" },
		few:  10, many: 1000, wants: gql.ErrUnsupportedStatement,
	}, {
		name: "prefix runs inside brackets (jjot2.35)",
		src: func(n int) string {
			return "MATCH (n) WHERE " + strings.Repeat("("+strings.Repeat("NOT ", 32), n) + "TRUE" + strings.Repeat(")", n)
		},
		few: 2, many: 64, wants: gql.ErrUnsupportedStatement,
	}, {
		name: "nested CASE (jjot2.35)",
		src:  func(n int) string { return "RETURN " + nestedCase(n) },
		few:  2, many: 200, wants: gql.ErrUnsupportedStatement,
	}, {
		name: "many dotted RETURN items (jjot2.37)",
		src:  func(n int) string { return "MATCH (n) RETURN " + strings.Repeat("n.a, ", n) + "n.a" },
		few:  10, many: 1000, wants: gql.ErrUnsupportedStatement,
	}, {
		name: "NEXT statements (jjot2.37)",
		src:  func(n int) string { return strings.Repeat("MATCH (n) RETURN n NEXT ", n) + "MATCH (n) RETURN n" },
		few:  2, many: 200, wants: gql.ErrUnsupportedStatement,
	}, {
		name: "a query after a graph type",
		src: func(n int) string {
			return oneGraphType + "NEXT MATCH (n) WHERE " + strings.Repeat("1+", n) + "1 RETURN n"
		},
		few: 10, many: 1000, wants: gql.ErrUnsupportedStatement,
	}, {
		name: "a procedure call after a graph type",
		src:  func(n int) string { return oneGraphType + "CALL p(" + nestedCase(n) + ")" },
		few:  2, many: 200, wants: gql.ErrUnsupportedStatement,
	}, {
		name: "a session command before a graph type",
		src:  func(n int) string { return "SESSION SET VALUE $x = " + strings.Repeat("1+", n) + "1 " + oneGraphType },
		few:  10, many: 1000, wants: gql.ErrUnsupportedStatement,
	}, {
		name: "a graph expression in a CREATE GRAPH copy source",
		src:  func(n int) string { return "CREATE GRAPH g ANY AS COPY OF (" + nestedCase(n) + ") " + oneGraphType },
		few:  2, many: 200, wants: gql.ErrUnsupportedStatement,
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
// statement whose grammar reaches an expression is ErrUnsupportedStatement,
// named by its first token; a token that opens nothing in GQL, or a statement
// parse reads but not where it stands, is the parser's syntax error.
func TestStatementRefusals(t *testing.T) {
	for _, tc := range []struct {
		src   string
		wants error
		near  string
		// iso, when set, is the outcome on the ISO parser, where it differs
		// from wants for a reason the row states.
		iso error
	}{
		{"RETURN 1", gql.ErrUnsupportedStatement, `"RETURN" at 1:0`, nil},
		{"MATCH (n) RETURN n", gql.ErrUnsupportedStatement, `"MATCH" at 1:0`, nil},
		// ISO admits no statement after a session command, so the ISO parser
		// finds the file malformed; ANTLR refuses at SESSION before it parses.
		{"SESSION SET SCHEMA /s " + oneGraphType, gql.ErrUnsupportedStatement, `"SESSION" at 1:0`, errSyntax},
		{"VALUE x = 1 " + oneGraphType, gql.ErrUnsupportedStatement, `"VALUE" at 1:0`, nil},
		{"CALL p() " + oneGraphType, gql.ErrUnsupportedStatement, `"CALL" at 1:0`, nil},
		{oneGraphType + "NEXT RETURN 1", gql.ErrUnsupportedStatement, `"RETURN" at 2:5`, nil},
		// ISO separates two statements of different kinds with NEXT, so the
		// ISO parser finds INSERT out of place; ANTLR refuses at it unparsed.
		{oneGraphType + "INSERT (:A)", gql.ErrUnsupportedStatement, `"INSERT" at 2:0`, errSyntax},
		{oneGraphType + "NEXT INSERT (:A)", gql.ErrUnsupportedStatement, `"INSERT" at 2:5`, nil},
		{"CREATE GRAPH g ANY AS COPY OF h " + oneGraphType, gql.ErrUnsupportedStatement, `AS COPY OF at 1:19`, nil},
		{"CREATE GRAPH g ANY AS COPY OF h", gql.ErrUnsupportedStatement, `AS COPY OF at 1:19`, nil},
		{"CREATE GRAPH g ANY CREATE GRAPH TYPE u AS COPY OF v", gql.ErrCopyOfSource, "", nil},
		{"CREATE GRAPH g { (:X) } NEXT CREATE GRAPH TYPE u AS COPY OF v", gql.ErrCopyOfSource, "", nil},
		{"SESSION RESET", gql.ErrUnsupportedStatement, `"SESSION" at 1:0`, nil},
		{"GRAPH x = CURRENT_GRAPH " + oneGraphType, gql.ErrUnsupportedStatement, `"GRAPH" at 1:0`, nil},
		{"CREATE GRAPH g LIKE h " + oneGraphType, gql.ErrLikeGraphSource, "LIKE at 1:15", nil},
		{oneGraphType + oneGraphType, gql.ErrMultipleGraphTypes, "", nil},
		{oneGraphType + "NEXT " + oneGraphType, gql.ErrMultipleGraphTypes, "", nil},
		{"CREATE SCHEMA /s", gql.ErrNoGraphType, "", nil},
		{"CREATE GRAPH g ANY", gql.ErrNoGraphType, "", nil},
		{"DROP GRAPH TYPE T", gql.ErrNoGraphType, "", nil},
		// ISO admits an end transaction command after START TRANSACTION only
		// with a procedure between them; the ANTLR pipeline's hand-assembled
		// program shape admits it alone.
		{"START TRANSACTION COMMIT", gql.ErrNoGraphType, "", errSyntax},
		{"-- nothing\n", gql.ErrNoGraphType, "", nil},
		{"", gql.ErrNoGraphType, "", nil},
	} {
		t.Run(tc.src, func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(tc.src))
			if gql.UseISO {
				skipPending(t, err)
				if tc.iso != nil {
					requireOutcome(t, err, tc.iso)
					return
				}
			}
			require.ErrorIs(t, err, tc.wants)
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
