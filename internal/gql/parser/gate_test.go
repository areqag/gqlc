package parser

import (
	"encoding/csv"
	"fmt"
	goast "go/ast"
	goparser "go/parser"
	gotoken "go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/gql/isobnf"
	ddlclosure "github.com/chibidi-io/gqlc/internal/schema/gql/isobnf"
)

// The ISO production gate: ADR 0052 decision 2, built on ADR 0014. doc.go
// explains it to an area; this file is the mechanism, and the foundation owns
// it. No area edits this file: each registers itself from its own test file,
// and testdata/partition.tsv, which the foundation writes, says who owns what.

// gateArea is one area's registration with the gate. Which productions an
// area owns is not here: testdata/partition.tsv says, for all of them at once.
type gateArea struct {
	// name is the area's name, as testdata/partition.tsv spells it.
	name string
	// bead is the bead that writes the area.
	bead string
	// files are the source files the area owns; its parse functions live there.
	files []string
	// absentRatchet is the exact count of owned productions not implemented.
	absentRatchet int
}

var gateAreas = map[string]gateArea{}

// registerArea adds a to the gate. Each area calls it from an init function in
// its own test file.
func registerArea(a gateArea) {
	if _, dup := gateAreas[a.name]; dup {
		panic("gate: area " + a.name + " registered twice")
	}
	gateAreas[a.name] = a
}

// readPartition reads testdata/partition.tsv: which area owns each production.
func readPartition(t *testing.T) map[string]string {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "partition.tsv"))
	require.NoError(t, err)
	defer func() { require.NoError(t, f.Close()) }()
	r := csv.NewReader(f)
	r.Comma = '\t'
	rows, err := r.ReadAll()
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	require.Contains(t, col, "production")
	require.Contains(t, col, "area")
	owner := map[string]string{}
	for _, row := range rows[1:] {
		p := row[col["production"]]
		require.NotContains(t, owner, p, "partition.tsv lists %q twice", p)
		owner[p] = row[col["area"]]
	}
	return owner
}

// parseFuncName is the parse function a production's name gives: parse, then
// each word capitalised (id as Go's initialism ID), with the spaces, hyphens, solidi and underscores
// between words dropped.
func parseFuncName(production string) string {
	var b strings.Builder
	b.WriteString("parse")
	for w := range strings.FieldsFuncSeq(production, func(r rune) bool { return strings.ContainsRune(" -/_", r) }) {
		if w == "id" {
			w = "ID" // Go's initialism, as in <element_id function>
		}
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	return b.String()
}

func TestParseFuncName(t *testing.T) {
	require.Equal(t, "parseCreateGraphTypeStatement", parseFuncName("create graph type statement"))
	require.Equal(t, "parseGQLProgram", parseFuncName("GQL-program"))
	require.Equal(t, "parseLinearCatalogModifyingStatement", parseFuncName("linear catalog-modifying statement"))
	require.Equal(t, "parseSourceDestinationPredicate", parseFuncName("source/destination predicate"))
	require.Equal(t, "parseAllDifferentPredicate", parseFuncName("all_different predicate"))
	require.Equal(t, "parseElementIDFunction", parseFuncName("element_id function"))
}

// sourceFacts is what the gate reads off the package's non-test source.
type sourceFacts struct {
	// parseFuncs maps each parse function of parser to its file.
	parseFuncs map[string]string
	// unimplemented maps each name passed to unimplemented, or set as an
	// ErrUnimplemented's Production, to the files that pass it.
	unimplemented map[string][]string
	// problems are uses the gate cannot read: a name that is not a literal.
	problems []string
	// tests are the package's Test functions, from its test files.
	tests map[string]bool
}

func readSource(t *testing.T) sourceFacts {
	t.Helper()
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	facts := sourceFacts{parseFuncs: map[string]string{}, unimplemented: map[string][]string{}, tests: map[string]bool{}}
	fset := gotoken.NewFileSet()
	for _, name := range files {
		f, err := goparser.ParseFile(fset, name, nil, 0)
		require.NoError(t, err)
		if strings.HasSuffix(name, "_test.go") {
			for _, d := range f.Decls {
				if fn, ok := d.(*goast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
					facts.tests[fn.Name.Name] = true
				}
			}
			continue
		}
		facts.read(fset, name, f)
	}
	return facts
}

func (s *sourceFacts) read(fset *gotoken.FileSet, file string, f *goast.File) {
	goast.Inspect(f, func(n goast.Node) bool {
		switch n := n.(type) {
		case *goast.FuncDecl:
			if n.Recv != nil && strings.HasPrefix(n.Name.Name, "parse") {
				s.parseFuncs[n.Name.Name] = file
			}
		case *goast.CallExpr:
			if sel, ok := n.Fun.(*goast.SelectorExpr); ok && sel.Sel.Name == "unimplemented" && len(n.Args) == 1 {
				s.name(fset, file, n.Args[0])
			}
		case *goast.CompositeLit:
			if id, ok := n.Type.(*goast.Ident); ok && id.Name == "ErrUnimplemented" {
				s.compositeName(fset, file, n)
			}
		}
		return true
	})
}

func (s *sourceFacts) compositeName(fset *gotoken.FileSet, file string, n *goast.CompositeLit) {
	for _, e := range n.Elts {
		if kv, ok := e.(*goast.KeyValueExpr); ok {
			if k, ok := kv.Key.(*goast.Ident); ok && k.Name == "Production" {
				s.name(fset, file, kv.Value)
			}
		}
	}
}

// name records the production a call to unimplemented names. The helper's own
// body passes its parameter through, which is the one non-literal allowed.
func (s *sourceFacts) name(fset *gotoken.FileSet, file string, e goast.Expr) {
	lit, ok := e.(*goast.BasicLit)
	if !ok || lit.Kind != gotoken.STRING {
		if id, isIdent := e.(*goast.Ident); isIdent && id.Name == "name" && file == "parser.go" {
			return
		}
		s.problems = append(s.problems, fmt.Sprintf("%s: the production must be a string literal", fset.Position(e.Pos())))
		return
	}
	v, err := strconv.Unquote(lit.Value)
	if err != nil {
		s.problems = append(s.problems, fmt.Sprintf("%s: %v", fset.Position(e.Pos()), err))
		return
	}
	if !slices.Contains(s.unimplemented[v], file) {
		s.unimplemented[v] = append(s.unimplemented[v], file)
	}
}

// TestISOProductionGate is the gate. Its subtests are its rules, in the order
// doc.go states them.
func TestISOProductionGate(t *testing.T) {
	owner := readPartition(t)
	require.ElementsMatch(t, isobnf.Productions, slices.Collect(maps.Keys(owner)),
		"testdata/partition.tsv must name every ISO production once")
	areas := slices.Sorted(maps.Keys(gateAreas))
	partitioned := slices.Compact(slices.Sorted(maps.Values(owner)))
	require.Equal(t, partitioned, areas, "every area in partition.tsv registers from its own test file, and only those")

	src := readSource(t)
	require.Empty(t, src.problems)
	byFunc := map[string]string{}
	for name := range owner {
		f := parseFuncName(name)
		require.NotContains(t, byFunc, f, "%q and %q give the same parse function name", name, byFunc[f])
		byFunc[f] = name
	}

	t.Run("parse functions are named after productions their file's area owns", func(t *testing.T) {
		for fn, file := range src.parseFuncs {
			name, ok := byFunc[fn]
			if !assertf(t, ok, "%s: %s names no ISO production; parse functions are named after productions (doc.go)", file, fn) {
				continue
			}
			area := gateAreas[owner[name]]
			assertf(t, slices.Contains(area.files, file), "%s: %s implements <%s>, which area %s owns, so it belongs in %v", file, fn, name, area.name, area.files)
		}
	})

	t.Run("names passed to unimplemented are productions the calling file's area owns", func(t *testing.T) {
		for name, files := range src.unimplemented {
			for _, file := range files {
				area, ok := areaOfFile(file)
				if !assertf(t, ok, "%s is a source file no area registers", file) {
					continue
				}
				assertf(t, owner[name] == area,
					"%s: unimplemented(%q): area %s does not own that production; call the owner's parse function instead (doc.go)", file, name, area)
			}
		}
	})

	t.Run("readings are of prose-only productions, registered by their owners, and pinned", func(t *testing.T) {
		seen := map[string]bool{}
		for _, r := range readings {
			assertf(t, slices.Contains(isobnf.ProseOnly, r.production),
				"%s: a reading of <%s>, which does not defer to the Syntax Rules; transcribe its BNF instead", r.file, r.production)
			assertf(t, !seen[r.production], "%s: <%s> has two readings", r.file, r.production)
			seen[r.production] = true
			area := gateAreas[owner[r.production]]
			assertf(t, slices.Contains(area.files, r.file), "%s: a reading of <%s>, which area %s owns, so it belongs in %v", r.file, r.production, area.name, area.files)
			assertf(t, strings.TrimSpace(r.decision) != "", "%s: the reading of <%s> states no decision", r.file, r.production)
			assertf(t, src.tests[r.pin], "%s: the reading of <%s> is pinned by %q, which is no Test function of this package", r.file, r.production, r.pin)
		}
	})

	t.Run("each area's absent count is its ratchet", func(t *testing.T) {
		total, ddl := 0, 0
		closure := map[string]bool{}
		for _, p := range ddlclosure.DDLClosure {
			closure[p] = true
		}
		for _, name := range areas {
			a := gateAreas[name]
			var absent []string
			owns := 0
			for p, o := range owner {
				if o != name {
					continue
				}
				owns++
				if !implemented(src, p) {
					absent = append(absent, p)
					if closure[p] {
						ddl++
					}
				}
			}
			sort.Strings(absent)
			total += len(absent)
			assertf(t, len(absent) == a.absentRatchet,
				"area %s (bead %s): %d of its %d productions are absent, and its ratchet says %d. Set absentRatchet to %d in its test file. Absent: %s",
				name, a.bead, len(absent), owns, a.absentRatchet, len(absent), strings.Join(absent, "; "))
		}
		t.Logf("ISO productions absent: %d of %d; of the graph-type DDL closure: %d of %d", total, len(owner), ddl, len(closure))
	})
}

// implemented reports whether production p is implemented. A production that
// defers to the Syntax Rules is implemented when its reading is registered
// (readings.go), which the gate's readings rule holds to its owner and its pin.
// Any other is implemented when its parse function exists and nothing reports
// it unimplemented, or when the foundation's lexer reads it and lexer_test.go
// has a case for it. A stub reports itself unimplemented, so it is absent.
func implemented(src sourceFacts, p string) bool {
	if slices.Contains(isobnf.ProseOnly, p) {
		return slices.ContainsFunc(readings, func(r reading) bool { return r.production == p })
	}
	if len(src.unimplemented[p]) > 0 {
		return false
	}
	if _, ok := src.parseFuncs[parseFuncName(p)]; ok {
		return true
	}
	return len(lexicalProductions[p]) > 0
}

func areaOfFile(file string) (string, bool) {
	for name, a := range gateAreas {
		if slices.Contains(a.files, file) {
			return name, true
		}
	}
	return "", false
}

func assertf(t *testing.T, ok bool, format string, args ...any) bool {
	t.Helper()
	if !ok {
		t.Errorf(format, args...)
	}
	return ok
}

// TestEveryAreaHasItsFiles holds the layout doc.go describes: each area's
// source and test files exist here, and its node file in internal/gql/goast.
func TestEveryAreaHasItsFiles(t *testing.T) {
	for name, a := range gateAreas {
		if name == "F" {
			continue
		}
		require.Len(t, a.files, 1, "area %s owns one source file", name)
		base := strings.TrimSuffix(a.files[0], ".go")
		for _, f := range []string{a.files[0], base + "_test.go", filepath.Join("..", "ast", a.files[0])} {
			_, err := os.Stat(f)
			require.NoError(t, err, "area %s", name)
		}
	}
}

// TestLexicalProductionsAreTheFoundations holds lexicalProductions to the
// productions area F owns: every other area's productions are parse functions.
func TestLexicalProductionsAreTheFoundations(t *testing.T) {
	owner := readPartition(t)
	for p := range lexicalProductions {
		require.Equal(t, "F", owner[p], "<%s>", p)
		require.NotContains(t, isobnf.ProseOnly, p, "<%s> defers to the Syntax Rules: it counts through its reading, pinned in TestLexerReadings", p)
	}
}
