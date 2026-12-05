package cypher_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/areqag/gqlc/internal/query/cypher"
)

// TestEveryEntryPointPredictsThroughTheBoundedCache pins, for each exported
// reading of a Cypher text, that its parse leaves states in the package's
// bounded DFA, not in the generated parser's own, which keeps every state it
// builds (bd gqlc-jjot2.43; internal/grammar/dfacache pins the bound). Each row
// starts from an empty cache, so no other row's parse can satisfy it.
func TestEveryEntryPointPredictsThroughTheBoundedCache(t *testing.T) {
	src := "MATCH (a)-[:R|S]->(b) RETURN f(a), m.g(b)"
	for name, read := range map[string]func(t *testing.T){
		"Parse": func(t *testing.T) {
			t.Helper()
			_, err := cypher.New().Parse(strings.NewReader(src))
			require.NoError(t, err)
		},
		"UnqualifiedFunctionCalls":     func(*testing.T) { cypher.UnqualifiedFunctionCalls(src) },
		"QualifiedFunctionCalls":       func(*testing.T) { cypher.QualifiedFunctionCalls(src) },
		"RelationshipTypeAlternations": func(*testing.T) { cypher.RelationshipTypeAlternations(src) },
	} {
		t.Run(name, func(t *testing.T) {
			cypher.DropPrediction()
			require.Zero(t, cypher.PredictionStates(), "the cache was not emptied, so this row cannot see %s", name)
			read(t)
			require.NotZero(t, cypher.PredictionStates(), "%s predicted through another DFA", name)
		})
	}
}

// TestParseDropsThePredictionCacheAtItsBound pins maxDFAStates as a bound that
// is reached and held: distinct 120-deep queries carry the cache past it, and
// no parse leaves it over. Measured 2026-12-05 at 5118b5e1, the first drop
// came at the 11th parse; the cap of 100 keeps a run without the bound short.
func TestParseDropsThePredictionCacheAtItsBound(t *testing.T) {
	cypher.DropPrediction()
	prev := 0
	for i := range 100 {
		var b strings.Builder
		b.WriteString("RETURN ")
		for d := range 120 {
			b.WriteString([]string{"[", "(", "{a:", "[1,"}[(i>>(d%11)+d)%4])
		}
		_, err := cypher.New().Parse(strings.NewReader(b.String()))
		require.Error(t, err, "the brackets are never closed")
		n := cypher.PredictionStates()
		require.LessOrEqual(t, n, cypher.MaxDFAStates, "parse %d left the cache over its bound", i)
		if n < prev {
			return
		}
		prev = n
	}
	t.Fatalf("100 distinct nested queries never carried the cache past %d states; it holds %d", cypher.MaxDFAStates, prev)
}

// TestEveryCypherParserIsBuiltHere holds parseCypher's rule: no non-test Go
// file but parser.go names gen.NewCypherParser, so a new reading of a Cypher
// text cannot predict around the bounded cache. It reads syntax trees, so
// comments are not read; generated code, testdata and dot-directories are
// skipped.
func TestEveryCypherParserIsBuiltHere(t *testing.T) {
	const root = "../../.."
	fset := token.NewFileSet()
	var sites []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "gen") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "NewCypherParser" {
				sites = append(sites, filepath.ToSlash(strings.TrimPrefix(path, root+"/")))
			}
			return true
		})
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, []string{"internal/query/cypher/parser.go"}, sites)
}
