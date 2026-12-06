package gql_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

// TestEveryEntryPointPredictsThroughTheBoundedCache pins, for each exported
// reading of a GQL schema, that its parse leaves states in the package's
// bounded DFA, not in the generated parser's own, which keeps every state it
// builds (bd gqlc-jjot2.49; internal/grammar/dfacache pins the bound). Each row
// starts from an empty cache, so no other row's parse can satisfy it.
func TestEveryEntryPointPredictsThroughTheBoundedCache(t *testing.T) {
	antlrOnly(t, "the bounded prediction cache")
	src := "CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: LIST<RECORD { a :: INT }> }) }"
	for name, read := range map[string]func(t *testing.T){
		"Parse": func(t *testing.T) {
			t.Helper()
			_, err := gql.New().Parse(strings.NewReader(src))
			require.NoError(t, err)
		},
		"Load": func(t *testing.T) {
			t.Helper()
			_, err := gql.NewLoader(fstest.MapFS{"a.gql": file(src)}).Load("a.gql")
			require.NoError(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			gql.DropPrediction()
			require.Zero(t, gql.PredictionStates(), "the cache was not emptied, so this row cannot see %s", name)
			read(t)
			require.NotZero(t, gql.PredictionStates(), "%s predicted through another DFA", name)
		})
	}
}

// TestParseDropsThePredictionCacheAtItsBound pins maxDFAStates as a bound that
// is reached and held: distinct 110-deep property types carry the cache past
// it, and no parse leaves it over. Measured 2026-12-05, each such parse adds
// about 475 states, so the first drop comes near the 9th; the cap of 100 keeps
// a run without the bound short.
func TestParseDropsThePredictionCacheAtItsBound(t *testing.T) {
	antlrOnly(t, "the bounded prediction cache")
	parts := []string{"RECORD { a :: ", "LIST<", "ANY<", "RECORD { b :: LIST<", "RECORD { c :: INT, d :: ", "ANY < INT | "}
	gql.DropPrediction()
	prev := 0
	for i := range 100 {
		var b strings.Builder
		b.WriteString("CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: ")
		for d := range 110 {
			b.WriteString(parts[(i>>(d%11)+d)%len(parts)])
		}
		b.WriteString("INT")
		_, err := gql.New().Parse(strings.NewReader(b.String()))
		require.Error(t, err, "the brackets are never closed")
		n := gql.PredictionStates()
		require.LessOrEqual(t, n, gql.MaxDFAStates, "parse %d left the cache over its bound", i)
		if n < prev {
			return
		}
		prev = n
	}
	t.Fatalf("100 distinct nested schemas never carried the cache past %d states; it holds %d", gql.MaxDFAStates, prev)
}

// TestTheTreeFitsUnderTheBound pins maxDFAStates against the real corpus:
// every .gql file in the tree, parsed into an empty cache, never carries it
// past the bound, so no real schema parse pays for a drop. Measured
// 2026-12-05 at 04ae3c51, the 419 files leave 1342 states against 4096 (bd
// gqlc-jjot2.57). The walk reads the filesystem, not git's index, so an
// untracked .gql file in a developer's checkout joins the corpus; CI's
// checkout holds only tracked files. A drop is the only failure: the cache
// trims itself after every parse, so its final count cannot exceed the bound.
func TestTheTreeFitsUnderTheBound(t *testing.T) {
	const root = "../../.."
	var files []string
	require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != root && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if strings.HasSuffix(path, ".gql") {
			files = append(files, path)
		}
		return nil
	}))
	require.Greater(t, len(files), 100, "the walk found too few .gql files to be the corpus")
	gql.DropPrediction()
	prev, parsed := 0, 0
	for _, f := range files {
		src, err := os.ReadFile(f)
		require.NoError(t, err)
		// Refused fixtures are part of the corpus a run parses too.
		if _, err := gql.New().Parse(strings.NewReader(string(src))); err == nil {
			parsed++
		}
		n := gql.PredictionStates()
		require.GreaterOrEqual(t, n, prev, "%s: the cache was dropped at %d states, so this corpus no longer fits under maxDFAStates. "+
			"If the new input is deliberately pathological (deep nesting, a fuzz crasher), keep it out of this corpus; "+
			"otherwise raise maxDFAStates and re-measure the retained heap its comment states", f, prev)
		prev = n
	}
	require.Greater(t, parsed, 100, "too few files parsed for this to be the corpus of real schemas")
	t.Logf("%d files, %d parsed, %d states", len(files), parsed, prev)
}

// TestEveryGQLParserIsBuiltHere holds parse's rule: no Go file in the module
// names NewGQLParser as a qualified identifier except parser.go and the test
// files in builtElsewhere, and none dot-imports the generated GQL package,
// which would make the call an unqualified name this walk does not look for.
// Test files are read too, because fuzz targets live in them and run for
// hours. It reads syntax trees, so comments are not read; testdata and
// dot-directories are skipped.
//
// parser.go builds two: parse's, which predicts through the bounded cache, and
// programStarts', which parses the empty input once per process.
func TestEveryGQLParserIsBuiltHere(t *testing.T) {
	const (
		root    = "../../.."
		genPath = "github.com/chibidi-io/gqlc/internal/grammar/gql/gen"
	)
	// builtElsewhere are tests that read a raw parse tree from a fixed input.
	builtElsewhere := []string{
		"internal/schema/gql/corpus_grammar_test.go",
		"internal/schema/gql/parser_test.go",
		"internal/schema/gql/parser_test.go",
		"internal/schema/gql/propertytype_test.go",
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
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "NewGQLParser" {
				sites = append(sites, rel)
			}
			return true
		})
		return nil
	})
	require.NoError(t, err)
	parserGo := "internal/schema/gql/parser.go"
	require.ElementsMatch(t, append([]string{parserGo, parserGo}, builtElsewhere...), sites)
}
