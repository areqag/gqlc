package gql_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/schema"
	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

// recordSchema declares one property whose value type nests records deep
// enough that its innermost brace sits at depth: the graph type's brace, the
// node's parenthesis and its property brace are the first three.
func recordSchema(depth int) string {
	k := depth - 3
	return "CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: " +
		strings.Repeat("RECORD { a :: ", k) + "INT" + strings.Repeat(" }", k) + " }) }"
}

// TestNestingDepthBound pins the bracket depth bound from both sides through
// a real schema, the shape the bound exists for (bd gqlc-jjot2.31): records
// nested exactly to gql.MaxNestingDepth resolve, and one level more is
// ErrNestingTooDeep, from the ISO parser's MaxDepth at the bracket that breaks
// it.
func TestNestingDepthBound(t *testing.T) {
	s, err := gql.New().Parse(strings.NewReader(recordSchema(gql.MaxNestingDepth)))
	require.NoError(t, err)
	require.Len(t, s.Nodes, 1)

	s, err = gql.New().Parse(strings.NewReader(recordSchema(gql.MaxNestingDepth + 1)))
	require.ErrorIs(t, err, gql.ErrNestingTooDeep)
	require.Equal(t, schema.Schema{}, s)
}

// listSchema declares one property whose value type nests LIST<> deep enough
// that its innermost angle bracket sits at depth, counted with the graph
// type's brace, the node's parenthesis and its property brace.
func listSchema(depth int) string {
	k := depth - 3
	return "CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: " +
		strings.Repeat("LIST<", k) + "INT" + strings.Repeat(">", k) + " }) }"
}

// TestAngleNestingDepthBound pins that < > count toward gql.MaxNestingDepth with
// the other brackets (bd gqlc-jjot2.51; under ANTLR, LIST<…> 40000 deep took
// 7.6 s in prediction). A schema at the limit resolves; one past it is refused. Arrows
// spell < and > inside compound tokens and must not count: an edge type's
// '<-' and '->' alternate opener and closer, so a run of them past the limit
// would be refused if they did.
func TestAngleNestingDepthBound(t *testing.T) {
	t.Run("schema at the limit", func(t *testing.T) {
		_, err := gql.New().Parse(strings.NewReader(listSchema(gql.MaxNestingDepth)))
		require.NoError(t, err)
	})
	t.Run("schema past the limit", func(t *testing.T) {
		_, err := gql.New().Parse(strings.NewReader(listSchema(gql.MaxNestingDepth + 1)))
		require.ErrorIs(t, err, gql.ErrNestingTooDeep)
	})
	t.Run("mixed with braces past the limit", func(t *testing.T) {
		k := (gql.MaxNestingDepth - 2) / 2
		src := "CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: " +
			strings.Repeat("LIST<RECORD { a :: ", k) + "INT" + strings.Repeat(" }>", k) + " }) }"
		_, err := gql.New().Parse(strings.NewReader(src))
		require.ErrorIs(t, err, gql.ErrNestingTooDeep)
	})
	t.Run("a closer closes", func(t *testing.T) {
		var props []string
		for i := range gql.MaxNestingDepth + 1 {
			props = append(props, fmt.Sprintf("p%d :: LIST<INT>", i))
		}
		_, err := gql.New().Parse(strings.NewReader("CREATE PROPERTY GRAPH TYPE T AS { (:A { " + strings.Join(props, ", ") + " }) }"))
		require.NoError(t, err)
	})
	for _, arrow := range []string{"<-", "->", "<~", "~>"} {
		t.Run(arrow+" is not an angle bracket", func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(strings.Repeat(arrow+" ", gql.MaxNestingDepth+1)))
			require.Error(t, err)
			require.NotErrorIs(t, err, gql.ErrNestingTooDeep)
		})
	}
}

// TestLoadRefusesNestingTooDeep pins the Loader's path through the same
// bound: it shares parse with Parse, but a Loader is what the pipeline calls.
func TestLoadRefusesNestingTooDeep(t *testing.T) {
	fsys := fstest.MapFS{"a.gql": file(recordSchema(gql.MaxNestingDepth + 1))}
	_, err := gql.NewLoader(fsys).Load("a.gql")
	require.ErrorIs(t, err, gql.ErrNestingTooDeep)
}
