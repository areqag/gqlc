package ast_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMarkerPlacement holds the package to doc.go's marker rule: a sealed
// interface's marker method, an empty method named is<Interface>, is declared
// in the file of the type it marks or in the file of the interface, never in a
// third area's file (bd gqlc-ie2fj.2.19).
func TestMarkerPlacement(t *testing.T) {
	files, err := filepath.Glob("*.go")
	noError(t, err)
	fset := token.NewFileSet()
	typeFile := map[string]string{}
	type marker struct{ recv, name, file string }
	var markers []marker
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		noError(t, err)
		file, err := parser.ParseFile(fset, f, src, 0)
		noError(t, err)
		for _, d := range file.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				for _, s := range d.Specs {
					if ts, ok := s.(*ast.TypeSpec); ok {
						typeFile[ts.Name.Name] = f
					}
				}
			case *ast.FuncDecl:
				if isMarker(d) {
					markers = append(markers, marker{receiverName(d.Recv.List[0].Type), d.Name.Name, f})
				}
			}
		}
	}
	if len(markers) == 0 {
		t.Fatal("found no marker methods: the test reads nothing")
	}
	for _, m := range markers {
		typ, iface := typeFile[m.recv], typeFile[strings.TrimPrefix(m.name, "is")]
		if iface == "" {
			t.Errorf("%s.%s marks no interface of this package", m.recv, m.name)
			continue
		}
		if m.file != typ && m.file != iface {
			t.Errorf("%s.%s is declared in %s, neither beside %s in %s nor beside %s in %s", m.recv, m.name, m.file, m.recv, typ, m.name[2:], iface)
		}
	}
}

// isMarker reports whether d is a marker method: a method named is followed by
// an upper-case letter, taking and returning nothing, with an empty body.
func isMarker(d *ast.FuncDecl) bool {
	n := d.Name.Name
	return d.Recv != nil && len(n) > 2 && strings.HasPrefix(n, "is") && n[2] >= 'A' && n[2] <= 'Z' &&
		d.Type.Params.NumFields() == 0 && d.Type.Results.NumFields() == 0 &&
		d.Body != nil && len(d.Body.List) == 0
}

func receiverName(e ast.Expr) string {
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}
