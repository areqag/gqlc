package gql_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
	isoparser "github.com/chibidi-io/gqlc/internal/gql/parser"
)

// declared is what a corpus file's graph type declares, read off the ISO
// syntax tree rather than out of the model under test, so that the count
// TestCorpusOutcomes compares against is independent of what the lowering
// collected.
type declared struct {
	// elementTypes is the number of element type declarations belonging to
	// the statement's own graph type. Declarations inside a nested
	// graph-typed property are not among them: they are elements of that
	// graph type, not of this one.
	elementTypes int

	// declaresElements records that the graph type source is a nested
	// specification. COPY OF and LIKE sources declare no elements inline, so
	// for them the count carries no information and the silent-drop guard has
	// nothing to compare against.
	declaresElements bool
}

// declaredElements parses src with internal/gql/parser and reads its first
// CREATE GRAPH TYPE statement. A corpus file is valid ISO GQL by definition, so
// a parse error here is a broken corpus file, and a source with no graph type
// statement is one too.
func declaredElements(t *testing.T, src string) declared {
	t.Helper()

	prog, err := isoparser.ParseProgram([]byte(src))
	require.NoError(t, err, "a corpus file must be valid ISO GQL")
	s := firstGraphType(prog)
	require.NotNil(t, s, "a corpus file must declare a graph type")
	if s.Source == nil || s.Source.Nested == nil {
		return declared{}
	}
	d := declared{declaresElements: true}
	if s.Source.Nested.Body != nil {
		d.elementTypes = len(s.Source.Nested.Body.Elements)
	}
	return d
}

// firstGraphType returns the first CREATE GRAPH TYPE statement in prog, or nil.
func firstGraphType(prog *ast.GQLProgram) *ast.CreateGraphTypeStatement {
	a, ok := prog.Activity.(*ast.TransactionActivity)
	if !ok || a.Procedure == nil || a.Procedure.Body == nil || a.Procedure.Body.Statements == nil {
		return nil
	}
	block := a.Procedure.Body.Statements
	statements := []ast.Statement{block.First}
	for _, next := range block.Next {
		statements = append(statements, next.Statement)
	}
	for _, st := range statements {
		lin, ok := st.(*ast.LinearCatalogModifyingStatement)
		if !ok {
			continue
		}
		for _, simple := range lin.Statements {
			if s, ok := simple.(*ast.CreateGraphTypeStatement); ok {
				return s
			}
		}
	}
	return nil
}

// TestDeclaredElementCount pins the measurement TestCorpusOutcomes compares
// every resolving file against. The nested cases are the ones that matter: a
// count that ignored nesting would demand the inner graph's node types from
// the outer schema and so fail a correct lowering.
func TestDeclaredElementCount(t *testing.T) {
	for _, tc := range []struct {
		name             string
		src              string
		elements         int
		declaresElements bool
	}{
		{"one node", "CREATE GRAPH TYPE t { (:A) }", 1, true},
		{"node and edge", "CREATE GRAPH TYPE t { (:A), (:B), (:A)-[:R]->(:B) }", 3, true},
		{"graph typed property", "CREATE GRAPH TYPE t { (:A { p :: GRAPH { (:B) } }) }", 1, true},
		{"graph typed property with edge", "CREATE GRAPH TYPE t { (:A { p :: GRAPH { (:B), (:C), (:B)-[:R]->(:C) } }) }", 1, true},
		{"twice nested", "CREATE GRAPH TYPE t { (:A { p :: GRAPH { (:B { q :: GRAPH { (:C) } }) } }) }", 1, true},
		{"after another statement", "CREATE SCHEMA /s NEXT CREATE GRAPH TYPE t { (:A), (:B) }", 2, true},
		{"copy of", "CREATE GRAPH TYPE t COPY OF CURRENT_SCHEMA/gt", 0, false},
		{"like", "CREATE GRAPH TYPE t LIKE g", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := declaredElements(t, tc.src)
			require.Equal(t, tc.elements, got.elementTypes)
			require.Equal(t, tc.declaresElements, got.declaresElements)
		})
	}
}
