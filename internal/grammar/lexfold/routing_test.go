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
)

// moduleRoot is the repository root, relative to this package.
const moduleRoot = "../../.."

// grammarGen maps each generated grammar package to the Table its lexer must
// read through.
var grammarGen = map[string]string{
	"github.com/areqag/gqlc/internal/grammar/cypher/gen": "Cypher",
	"github.com/areqag/gqlc/internal/grammar/gql/gen":    "GQL",
}

const lexfoldPath = "github.com/areqag/gqlc/internal/grammar/lexfold"

// TestEveryLexerReadsThroughFold is the deterministic half of what the timed
// gqlc-jjot2.17 fuzz seeds witness: a lexer built over anything but a
// lexfold.Stream still yields every token, only slowly, so no functional test
// can see the bypass (bd gqlc-9lw6g). It reads the syntax tree of every
// non-test Go file in the module, so comments are not read, and requires the
// argument of each gen.New<Grammar>Lexer call to be lexfold.NewStream with
// that grammar's Table, either inline or through a local variable whose every
// assignment is one.
func TestEveryLexerReadsThroughFold(t *testing.T) {
	fset := token.NewFileSet()
	sites := map[string]int{}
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
		for _, problem := range checkLexerSites(f, func(n int) { sites[filepath.ToSlash(rel)] += n }) {
			t.Errorf("%s: %s", fset.Position(problem.pos), problem.msg)
		}
		return nil
	})
	require.NoError(t, err)

	// A floor, not a census: the sites as of 2026-12-03, so that a walk which
	// stops finding them fails rather than passes over nothing.
	for _, file := range []string{
		"internal/query/cypher/parser.go",
		"internal/query/cypher/alternation.go",
		"internal/query/cypher/functions.go",
		"internal/schema/gql/parser.go",
	} {
		require.Positive(t, sites[file], "no lexer construction found in %s", file)
	}
}

type problem struct {
	pos token.Pos
	msg string
}

func checkLexerSites(f *ast.File, found func(int)) []problem {
	imports := map[string]string{} // local name -> import path
	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue // the parser accepted it, so this cannot happen
		}
		name := path[strings.LastIndex(path, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = path
	}
	// isNewStream reports whether e is lexfold.NewStream(_, lexfold.<table>).
	isNewStream := func(e ast.Expr, table string) bool {
		call, ok := e.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 || !isSel(call.Fun, imports, lexfoldPath, "NewStream") {
			return false
		}
		return isSel(call.Args[1], imports, lexfoldPath, table)
	}

	var problems []problem
	for _, decl := range f.Decls {
		// A variable is traced only inside a function body; a lexer built in a
		// package-level initializer must take lexfold.NewStream inline.
		var scope *ast.BlockStmt
		if fn, ok := decl.(*ast.FuncDecl); ok {
			scope = fn.Body
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !strings.HasPrefix(sel.Sel.Name, "New") || !strings.HasSuffix(sel.Sel.Name, "Lexer") {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			table, ok := grammarGen[imports[pkg.Name]]
			if !ok {
				return true
			}
			found(1)
			if len(call.Args) != 1 {
				problems = append(problems, problem{call.Pos(), "lexer call with an unexpected argument count"})
				return true
			}
			arg := call.Args[0]
			if isNewStream(arg, table) {
				return true
			}
			if id, ok := arg.(*ast.Ident); ok && scope != nil && everyAssignment(scope, id.Name, func(e ast.Expr) bool { return isNewStream(e, table) }) {
				return true
			}
			problems = append(problems, problem{call.Pos(), "lexer input is not lexfold.NewStream(_, lexfold." + table + ")"})
			return true
		})
	}
	return problems
}

// isSel reports whether e is <name>.<sel> where name imports path.
func isSel(e ast.Expr, imports map[string]string, path, sel string) bool {
	s, ok := e.(*ast.SelectorExpr)
	if !ok || s.Sel.Name != sel {
		return false
	}
	id, ok := s.X.(*ast.Ident)
	return ok && imports[id.Name] == path
}

// everyAssignment reports whether name is assigned at least once in body and
// every value assigned to it, by := , = or var, satisfies ok.
func everyAssignment(body *ast.BlockStmt, name string, ok func(ast.Expr) bool) bool {
	seen, good := 0, true
	check := func(lhs []ast.Expr, rhs []ast.Expr) {
		for i, l := range lhs {
			if id, isID := l.(*ast.Ident); isID && id.Name == name {
				seen++
				if len(rhs) != len(lhs) || !ok(rhs[i]) {
					good = false
				}
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			check(s.Lhs, s.Rhs)
		case *ast.ValueSpec:
			lhs := make([]ast.Expr, len(s.Names))
			for i, id := range s.Names {
				lhs[i] = id
			}
			check(lhs, s.Values)
		}
		return true
	})
	return seen > 0 && good
}
