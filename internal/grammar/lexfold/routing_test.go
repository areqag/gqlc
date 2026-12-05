package lexfold_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/grammar/lexfold"
)

// moduleRoot is the repository root, relative to this package.
const moduleRoot = "../../.."

const (
	modulePath  = "github.com/chibidi-io/gqlc"
	lexersFile  = "internal/grammar/lexfold/lexers.go"
	grammarRoot = "internal/grammar/"
)

// isGen reports whether an import path is a generated grammar package.
func isGen(path string) bool {
	rest, ok := strings.CutPrefix(path, modulePath+"/"+grammarRoot)
	return ok && strings.HasSuffix(rest, "/gen")
}

// TestEveryLexerIsBuiltHere holds the rule lexers.go states: outside it, no
// non-test Go file names a generated New...Lexer, as a call or as a value, or
// calls SetInputStream, and none dot-imports a generated grammar package. The
// compiler then makes every lexer read through a *Stream. It reads syntax
// trees, so comments are not read; directories named testdata or vendor and
// dot-directories are skipped. Whether the parsers read through Stream was
// previously witnessed only by timed fuzz seeds, which a loaded run did not
// fail (2026-12-03, bd gqlc-9lw6g).
func TestEveryLexerIsBuiltHere(t *testing.T) {
	fset := token.NewFileSet()
	built := map[string]bool{} // gen import path -> referenced in lexers.go
	err := filepath.WalkDir(moduleRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != moduleRoot && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "vendor") {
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
		rel, err := filepath.Rel(moduleRoot, path)
		if err != nil {
			return err
		}
		inLexers := filepath.ToSlash(rel) == lexersFile
		gens := map[string]string{} // local name -> gen import path
		for _, spec := range f.Imports {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil || !isGen(p) {
				continue
			}
			name := p[strings.LastIndex(p, "/")+1:]
			if spec.Name != nil {
				name = spec.Name.Name
			}
			if name == "." {
				t.Errorf("%s: dot-import of %s", fset.Position(spec.Pos()), p)
			}
			gens[name] = p
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if sel.Sel.Name == "SetInputStream" && !inLexers {
				t.Errorf("%s: SetInputStream outside %s", fset.Position(sel.Pos()), lexersFile)
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || gens[id.Name] == "" || !strings.HasPrefix(sel.Sel.Name, "New") || !strings.HasSuffix(sel.Sel.Name, "Lexer") {
				return true
			}
			if !inLexers {
				t.Errorf("%s: %s.%s outside %s; use lexfold.%s", fset.Position(sel.Pos()), id.Name, sel.Sel.Name, lexersFile, sel.Sel.Name)
			}
			built[gens[id.Name]] = true
			return true
		})
		return nil
	})
	require.NoError(t, err)

	// Every grammar's gen directory has its constructor in lexers.go, so a new
	// grammar cannot be out of scope, and a walk that finds nothing fails.
	dirs, err := filepath.Glob(filepath.Join(moduleRoot, grammarRoot, "*", "gen"))
	require.NoError(t, err)
	require.NotEmpty(t, dirs)
	for _, dir := range dirs {
		rel, err := filepath.Rel(moduleRoot, dir)
		require.NoError(t, err)
		p := modulePath + "/" + filepath.ToSlash(rel)
		require.True(t, built[p], "%s builds no lexer from %s", lexersFile, p)
	}
}

// TestLexerRefusesOtherTable pins the one mistake the Stream type cannot: the
// other grammar's table keeps every token, so only this panic shows it.
func TestLexerRefusesOtherTable(t *testing.T) {
	require.Panics(t, func() { lexfold.NewCypherLexer(lexfold.NewStream(strings.NewReader("x"), lexfold.GQL)) })
	require.Panics(t, func() { lexfold.NewGQLLexer(lexfold.NewStream(strings.NewReader("x"), lexfold.Cypher)) })
	require.NotPanics(t, func() { lexfold.NewCypherLexer(lexfold.NewStream(strings.NewReader("x"), lexfold.Cypher)) })
	require.NotPanics(t, func() { lexfold.NewGQLLexer(lexfold.NewStream(strings.NewReader("x"), lexfold.GQL)) })
	require.IsType(t, &lexfold.Stream{}, lexfold.NewCypherLexer(lexfold.NewStream(strings.NewReader("x"), lexfold.Cypher)).GetInputStream())
	require.IsType(t, &lexfold.Stream{}, lexfold.NewGQLLexer(lexfold.NewStream(strings.NewReader("x"), lexfold.GQL)).GetInputStream())
}
