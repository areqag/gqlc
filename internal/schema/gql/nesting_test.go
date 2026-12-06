package gql_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/grammar/nesting"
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

// TestNestingDepthBound pins nesting.MaxDepth from both sides (bd
// gqlc-jjot2.31). A real schema exactly at the limit resolves; for each bracket
// kind, and for a compound token that opens one, a source one past the limit
// is refused with ErrNestingTooDeep and one at it is not.
func TestNestingDepthBound(t *testing.T) {
	antlrOnly(t, "the bracket-depth pre-scan over lexed tokens; TestNestingTooDeepOnTheTree is the bound on both")
	t.Run("schema at the limit", func(t *testing.T) {
		_, err := gql.New().Parse(strings.NewReader(recordSchema(nesting.MaxDepth)))
		require.NoError(t, err)
	})
	t.Run("schema past the limit", func(t *testing.T) {
		s, err := gql.New().Parse(strings.NewReader(recordSchema(nesting.MaxDepth + 1)))
		require.ErrorIs(t, err, gql.ErrNestingTooDeep)
		require.Equal(t, schema.Schema{}, s)
	})
	for _, open := range []string{"(", "[", "{", "-[", "<-[", "~[", "<~[", "<"} {
		t.Run(open+"/at the limit", func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(strings.Repeat(open, nesting.MaxDepth)))
			require.Error(t, err, "a run of openers is no schema")
			require.NotErrorIs(t, err, gql.ErrNestingTooDeep)
		})
		t.Run(open+"/past the limit", func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(strings.Repeat(open, nesting.MaxDepth+1)))
			require.ErrorIs(t, err, gql.ErrNestingTooDeep)
		})
	}
	// A compound closer closes: ']-' after each '[' keeps the depth at one.
	t.Run("compound closer", func(t *testing.T) {
		_, err := gql.New().Parse(strings.NewReader(strings.Repeat("[ ]-", 2*nesting.MaxDepth)))
		require.NotErrorIs(t, err, gql.ErrNestingTooDeep)
	})
}

// listSchema declares one property whose value type nests LIST<> deep enough
// that its innermost angle bracket sits at depth, counted with the graph
// type's brace, the node's parenthesis and its property brace.
func listSchema(depth int) string {
	k := depth - 3
	return "CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: " +
		strings.Repeat("LIST<", k) + "INT" + strings.Repeat(">", k) + " }) }"
}

// TestAngleNestingDepthBound pins that < > count toward nesting.MaxDepth with
// the other brackets (bd gqlc-jjot2.51): LIST<…> 40000 deep took 7.6 s in
// prediction. A schema at the limit resolves; one past it is refused. Arrows
// spell < and > inside compound tokens and must not count: an edge type's
// '<-' and '->' alternate opener and closer, so a run of them past the limit
// would be refused if they did.
func TestAngleNestingDepthBound(t *testing.T) {
	t.Run("schema at the limit", func(t *testing.T) {
		_, err := gql.New().Parse(strings.NewReader(listSchema(nesting.MaxDepth)))
		require.NoError(t, err)
	})
	t.Run("schema past the limit", func(t *testing.T) {
		_, err := gql.New().Parse(strings.NewReader(listSchema(nesting.MaxDepth + 1)))
		require.ErrorIs(t, err, gql.ErrNestingTooDeep)
	})
	t.Run("mixed with braces past the limit", func(t *testing.T) {
		k := (nesting.MaxDepth - 2) / 2
		src := "CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: " +
			strings.Repeat("LIST<RECORD { a :: ", k) + "INT" + strings.Repeat(" }>", k) + " }) }"
		_, err := gql.New().Parse(strings.NewReader(src))
		require.ErrorIs(t, err, gql.ErrNestingTooDeep)
	})
	t.Run("a closer closes", func(t *testing.T) {
		var props []string
		for i := range nesting.MaxDepth + 1 {
			props = append(props, fmt.Sprintf("p%d :: LIST<INT>", i))
		}
		_, err := gql.New().Parse(strings.NewReader("CREATE PROPERTY GRAPH TYPE T AS { (:A { " + strings.Join(props, ", ") + " }) }"))
		require.NoError(t, err)
	})
	for _, arrow := range []string{"<-", "->", "<~", "~>"} {
		t.Run(arrow+" is not an angle bracket", func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader(strings.Repeat(arrow+" ", nesting.MaxDepth+1)))
			require.Error(t, err)
			require.NotErrorIs(t, err, gql.ErrNestingTooDeep)
		})
	}
}

// TestNestingLeadingClosersBuyNoDepth pins the floor at depth 0: closers
// before any opener must not let the openers after them nest deeper.
func TestNestingLeadingClosersBuyNoDepth(t *testing.T) {
	antlrOnly(t, "the bracket-depth pre-scan over lexed tokens; TestNestingTooDeepOnTheTree is the bound on both")
	src := strings.Repeat("}", 10) + strings.Repeat("{", nesting.MaxDepth+1)
	_, err := gql.New().Parse(strings.NewReader(src))
	require.ErrorIs(t, err, gql.ErrNestingTooDeep)
}

// TestLoadRefusesNestingTooDeep pins the Loader's path through the same
// check: it shares parse with Parse, but a Loader is what the pipeline calls.
func TestLoadRefusesNestingTooDeep(t *testing.T) {
	antlrOnly(t, "the bracket-depth pre-scan over lexed tokens; TestNestingTooDeepOnTheTree is the bound on both")
	fsys := fstest.MapFS{"a.gql": file(strings.Repeat("{", nesting.MaxDepth+1))}
	_, err := gql.NewLoader(fsys).Load("a.gql")
	require.ErrorIs(t, err, gql.ErrNestingTooDeep)
}

// TestNestingTooDeepOnTheTree pins the depth bound on both pipelines through
// a real schema, the shape the bound exists for: records nested exactly to
// nesting.MaxDepth resolve, and one level more is ErrNestingTooDeep, whether
// the ANTLR pre-scan or the ISO parser's MaxDepth refuses it.
func TestNestingTooDeepOnTheTree(t *testing.T) {
	for _, iso := range []bool{false, true} {
		t.Run(fmt.Sprintf("iso=%v", iso), func(t *testing.T) {
			s, err := gql.ParseWith(iso, strings.NewReader(recordSchema(nesting.MaxDepth)))
			require.NoError(t, err)
			require.Len(t, s.Nodes, 1)

			s, err = gql.ParseWith(iso, strings.NewReader(recordSchema(nesting.MaxDepth+1)))
			require.ErrorIs(t, err, gql.ErrNestingTooDeep)
			require.Equal(t, schema.Schema{}, s)
		})
	}
}
