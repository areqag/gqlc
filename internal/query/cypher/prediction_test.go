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

	"github.com/chibidi-io/gqlc/internal/query/cypher"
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

// TestTheTCKFitsUnderTheBound pins maxDFAStates against a real corpus: every
// executing TCK query, parsed into an empty cache, never carries it past the
// bound, so no real query parse pays for a drop. Measured 2026-12-05 at
// 04ae3c51, the 3805 queries leave 6680 states against 16384 (bd
// gqlc-jjot2.57). A drop is the only failure: the cache trims itself after
// every parse, so its final count cannot exceed the bound.
func TestTheTCKFitsUnderTheBound(t *testing.T) {
	queries := harvestExecutingQueries(t, readCoreDirs)
	require.Greater(t, len(queries), 1000, "the harvest found too few TCK queries to be the corpus")
	cypher.DropPrediction()
	prev, parsed := 0, 0
	for i, q := range queries {
		// Queries the parser refuses are part of the corpus a run parses too.
		if _, err := cypher.New().Parse(strings.NewReader(q)); err == nil {
			parsed++
		}
		n := cypher.PredictionStates()
		require.GreaterOrEqual(t, n, prev, "query %d: the cache was dropped at %d states, so this corpus no longer fits under maxDFAStates. "+
			"If the new input is deliberately pathological (deep nesting, a fuzz crasher), keep it out of this corpus; "+
			"otherwise raise maxDFAStates and re-measure the retained heap its comment states", i, prev)
		prev = n
	}
	require.Greater(t, parsed, 1000, "too few queries parsed for this to be the corpus of real queries")
	t.Logf("%d queries, %d parsed, %d states", len(queries), parsed, prev)
}

// TestEveryCypherParserIsBuiltHere holds parseCypher's rule: no Go file in the
// module names NewCypherParser as a qualified identifier except parser.go and
// the test files in builtElsewhere, and none dot-imports the generated Cypher
// package, which would make the call an unqualified name this walk does not
// look for. Test files are read too, because fuzz targets live in them and run
// for hours. It reads syntax trees, so comments are not read; testdata and
// dot-directories are skipped. The generated package itself declares
// NewCypherParser and never calls it qualified, so it needs no exemption.
func TestEveryCypherParserIsBuiltHere(t *testing.T) {
	const (
		root    = "../../.."
		genPath = "github.com/chibidi-io/gqlc/internal/grammar/cypher/gen"
	)
	// builtElsewhere are tests that need a parser of their own: one reads the
	// raw tree with no listener, the other is the bounded cache's own test.
	builtElsewhere := []string{
		"internal/grammar/dfacache/dfacache_test.go",
		"internal/query/cypher/certificate_test.go",
	}
	fset := token.NewFileSet()
	var sites []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, root+"/"))
		for _, spec := range f.Imports {
			if spec.Name != nil && spec.Name.Name == "." && strings.Trim(spec.Path.Value, `"`) == genPath {
				t.Errorf("%s: dot-import of %s", rel, genPath)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "NewCypherParser" {
				sites = append(sites, rel)
			}
			return true
		})
		return nil
	})
	require.NoError(t, err)
	require.ElementsMatch(t, append([]string{"internal/query/cypher/parser.go"}, builtElsewhere...), sites)
}
