package ast

import (
	goast "go/ast"
	goparser "go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestPrintIsTotal fails while a node type of this package has no case in the
// printer, so a node added later cannot slip past Print. A node type is a struct
// that embeds Pos, as doc.go says every node does; its printer case is a
// printTo method on its pointer, in a print*.go file (collectCases). The check
// reads the source, since Go's reflection cannot list a package's types; the
// printer's panic on a node that is not printable is the run-time half.
func TestPrintIsTotal(t *testing.T) {
	nodes, cases := map[string]bool{}, map[string]bool{}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := goparser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(name, "print") {
			collectCases(f, cases)
			continue
		}
		collectNodes(f, nodes)
	}
	if len(nodes) < 400 {
		t.Fatalf("found %d node types; the reading of the source has gone wrong", len(nodes))
	}
	var missing, extra []string
	for n := range nodes {
		if !cases[n] {
			missing = append(missing, n)
		}
	}
	for c := range cases {
		if !nodes[c] {
			extra = append(extra, c)
		}
	}
	slices.Sort(missing)
	slices.Sort(extra)
	if len(missing) > 0 {
		t.Errorf("%d node types have no printer case: %s", len(missing), strings.Join(missing, ", "))
	}
	if len(extra) > 0 {
		t.Errorf("printer cases name types that are not nodes, so the reading has gone wrong: %s", strings.Join(extra, ", "))
	}
}

// collectNodes adds the struct types of f that embed Pos.
func collectNodes(f *goast.File, nodes map[string]bool) {
	goast.Inspect(f, func(n goast.Node) bool {
		ts, ok := n.(*goast.TypeSpec)
		if !ok {
			return true
		}
		st, ok := ts.Type.(*goast.StructType)
		if !ok {
			return false
		}
		for _, fld := range st.Fields.List {
			if id, ok := fld.Type.(*goast.Ident); ok && len(fld.Names) == 0 && id.Name == "Pos" {
				nodes[ts.Name.Name] = true
			}
		}
		return false
	})
}

// collectCases adds the types f declares a printTo method on, the printer's
// case for a node type (printable).
func collectCases(f *goast.File, cases map[string]bool) {
	for _, d := range f.Decls {
		fn, ok := d.(*goast.FuncDecl)
		if !ok || fn.Recv == nil || fn.Name.Name != "printTo" {
			continue
		}
		if star, ok := fn.Recv.List[0].Type.(*goast.StarExpr); ok {
			if id, ok := star.X.(*goast.Ident); ok {
				cases[id.Name] = true
			}
		}
	}
}

// TestPrintRefusesWhatItCannotPrint pins the run-time half of totality: a nil
// node, and a node of a type no printer case names, panic rather than print
// nothing.
func TestPrintRefusesWhatItCannotPrint(t *testing.T) {
	for name, n := range map[string]Node{
		"nil":         nil,
		"nil pointer": (*Identifier)(nil),
		"stranger":    stranger{},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("Print did not panic")
				}
			}()
			_ = Print(n)
		})
	}
}

// stranger is a Node no printer case names.
type stranger struct{ Pos }
