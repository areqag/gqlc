package parser

import (
	"encoding/csv"
	"errors"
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
	"sync"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/isobnf"
	ddlclosure "github.com/chibidi-io/gqlc/internal/schema/gql/isobnf"
)

// The ISO production gate: ADR 0052 decision 2, built on ADR 0014. doc.go
// explains it to an area; this file is the mechanism, and the foundation owns
// it. No area edits this file: each registers itself from its own test file,
// and testdata/partition.tsv, which the foundation writes, says who owns what.
//
// The rules are one function, checkGate, over everything the gate judges.
// TestISOProductionGate runs it over the package; TestGateRules runs it over a
// synthetic package once compliant and once per rule with a single violator,
// so that no rule can go green over nothing.

// gateArea is one area's registration with the gate. Which productions an
// area owns is not here: testdata/partition.tsv says, for all of them at once.
type gateArea struct {
	// name is the area's name, as testdata/partition.tsv spells it.
	name string
	// bead is the bead that writes the area.
	bead string
	// files are the source files the area owns; its parse functions live there.
	// A test file belongs to the area that owns the source file of its stem:
	// stmt_test.go to the owner of stmt.go.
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

// loadPartition reads testdata/partition.tsv: which area owns each production.
// A production listed twice is an error.
func loadPartition() (map[string]string, error) {
	f, err := os.Open(filepath.Join("testdata", "partition.tsv"))
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	r := csv.NewReader(f)
	r.Comma = '\t'
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("partition.tsv is empty")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	pc, okP := col["production"]
	ac, okA := col["area"]
	if !okP || !okA {
		return nil, errors.New("partition.tsv has no production or no area column")
	}
	owner := map[string]string{}
	for _, row := range rows[1:] {
		if _, dup := owner[row[pc]]; dup {
			return nil, fmt.Errorf("partition.tsv lists %q twice", row[pc])
		}
		owner[row[pc]] = row[ac]
	}
	return owner, nil
}

func readPartition(tb testing.TB) map[string]string {
	tb.Helper()
	owner, err := loadPartition()
	mustNoError(tb, err)
	return owner
}

// parseFuncName is the parse function a production's name gives: parse, then
// each word capitalised (id as Go's initialism ID), with the spaces, hyphens,
// solidi and underscores between words dropped.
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
	mustEqual(t, "parseCreateGraphTypeStatement", parseFuncName("create graph type statement"))
	mustEqual(t, "parseGQLProgram", parseFuncName("GQL-program"))
	mustEqual(t, "parseLinearCatalogModifyingStatement", parseFuncName("linear catalog-modifying statement"))
	mustEqual(t, "parseSourceDestinationPredicate", parseFuncName("source/destination predicate"))
	mustEqual(t, "parseAllDifferentPredicate", parseFuncName("all_different predicate"))
	mustEqual(t, "parseElementIDFunction", parseFuncName("element_id function"))
}

// sourceFacts is what the gate reads off the package's source.
type sourceFacts struct {
	// parseFuncs maps each parse function of parser to its file.
	parseFuncs map[string]string
	// funcs maps each other top-level function and method to its file, for
	// the lexical functions areas register.
	funcs map[string]string
	// unimplemented maps each name passed to unimplemented, or set as an
	// ErrUnimplemented's Production, to the files that pass it.
	unimplemented map[string][]string
	// problems are uses the gate cannot read: a name that is not a literal.
	problems []string
	// tests are the package's Test functions, from its test files.
	tests map[string]bool
	// rawBrackets are the places outside parser.go that consume a bracket
	// without openBracket or closeBracket, so without MaxDepth's count.
	rawBrackets []string
}

func newSourceFacts() sourceFacts {
	return sourceFacts{
		parseFuncs: map[string]string{}, funcs: map[string]string{},
		unimplemented: map[string][]string{}, tests: map[string]bool{},
	}
}

// loadSource reads the package's source files.
func loadSource() (sourceFacts, error) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		return sourceFacts{}, err
	}
	facts := newSourceFacts()
	fset := gotoken.NewFileSet()
	for _, name := range files {
		f, err := goparser.ParseFile(fset, name, nil, 0)
		if err != nil {
			return sourceFacts{}, err
		}
		facts.read(fset, name, f)
	}
	return facts, nil
}

// read records what file says: its Test functions if it is a test file, else
// its functions, the productions it reports unimplemented, and the brackets it
// consumes raw.
func (s *sourceFacts) read(fset *gotoken.FileSet, file string, f *goast.File) {
	if strings.HasSuffix(file, "_test.go") {
		for _, d := range f.Decls {
			if fn, ok := d.(*goast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				s.tests[fn.Name.Name] = true
			}
		}
		return
	}
	for _, d := range f.Decls {
		if fn, ok := d.(*goast.FuncDecl); ok {
			if fn.Recv != nil && strings.HasPrefix(fn.Name.Name, "parse") {
				s.parseFuncs[fn.Name.Name] = file
			} else {
				s.funcs[fn.Name.Name] = file
			}
			if file != "parser.go" {
				s.brackets(fset, fn)
			}
		}
		goast.Inspect(d, func(n goast.Node) bool {
			switch n := n.(type) {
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
}

// bracketSymbols are the symbols the lint holds to openBracket and
// closeBracket: the bracket tokens next refuses, and < and >, which next lets
// through for the expression engine's comparisons. A production that asks for
// < or > by name through expectSymbol or acceptSymbol is taken to want a
// bracket, which the cursor cannot tell, so for those two the lint is the only
// check (doc.go). A < or > that nests nothing, as in a <simplified direction
// override>, is consumed with acceptStandalone (parser.go), which the lint
// accepts for < and > and refuses for a bracket token (bd gqlc-ie2fj.2.16).
var bracketSymbols = func() map[string]bool {
	m := map[string]bool{"<": true, ">": true}
	for sym := range bracketTokens {
		m[sym] = true
	}
	return m
}()

// brackets records where fn, outside parser.go, consumes a bracket without
// openBracket or closeBracket: expectSymbol or acceptSymbol given a bracket,
// or a symbol that is not a literal, which could be one; or a function that
// tests for a bracket with atSymbol, peekSymbol or isSymbol and consumes with
// next, but never opens, closes or descends; or a call to consume, or a write
// to the token buffer p.buf, either of which takes a token past next's refusal
// (bd gqlc-ie2fj.2.17); or a write to the nesting depth p.depth, which would
// buy nesting past MaxDepth as surely (bd gqlc-ie2fj.2.30). Each function
// literal is its own scope, so two rules registered in one init are judged
// apart.
//
// It is an early warning, not the guarantee: next refuses the bracket tokens
// at run time. The lint finds the forms above as written, and misses a test
// made in another function, a test of the token's text, a bracket named by a
// constant, a descend elsewhere in the same scope (review round 3, R3-2), and
// a write to the depth of a parser not named p (a floor, not a census).
func (s *sourceFacts) brackets(fset *gotoken.FileSet, fn *goast.FuncDecl) {
	s.bracketScope(fset, fn.Name.Name, fn.Pos(), fn.Body)
}

// bracketScope judges one function body, and each function literal in it as a
// scope of its own.
func (s *sourceFacts) bracketScope(fset *gotoken.FileSet, name string, pos gotoken.Pos, body goast.Node) {
	if body == nil {
		return
	}
	tests, consumes, counts := false, false, false
	called := map[goast.Expr]bool{}
	goast.Inspect(body, func(n goast.Node) bool {
		switch n := n.(type) {
		case *goast.FuncLit:
			s.bracketScope(fset, name+" (function literal)", n.Pos(), n.Body)
			return false
		case *goast.SelectorExpr:
			if n.Sel.Name == "consume" && !called[n] {
				s.rawBrackets = append(s.rawBrackets, fmt.Sprintf("%s: %s names consume, which only parser.go's next, openBracket and closeBracket may call", fset.Position(n.Pos()), name))
			}
			return true
		case *goast.AssignStmt:
			for _, lhs := range n.Lhs {
				if writesBuf(lhs) {
					s.rawBrackets = append(s.rawBrackets, fmt.Sprintf("%s: %s writes the token buffer p.buf, which only parser.go's cursor may", fset.Position(lhs.Pos()), name))
				}
				if writesDepth(lhs) {
					s.rawBrackets = append(s.rawBrackets, fmt.Sprintf("%s: %s writes the nesting depth p.depth, which only parser.go's descend and ascend may", fset.Position(lhs.Pos()), name))
				}
			}
			return true
		case *goast.IncDecStmt:
			if writesDepth(n.X) {
				s.rawBrackets = append(s.rawBrackets, fmt.Sprintf("%s: %s writes the nesting depth p.depth, which only parser.go's descend and ascend may", fset.Position(n.X.Pos()), name))
			}
			return true
		}
		call, ok := n.(*goast.CallExpr)
		if !ok {
			return true
		}
		switch callee := calleeName(call); callee {
		case "consume":
			called[call.Fun] = true
			s.rawBrackets = append(s.rawBrackets, fmt.Sprintf("%s: %s calls consume, which takes any token, a bracket too, past MaxDepth; only parser.go's next, openBracket and closeBracket may", fset.Position(call.Pos()), name))
		case "expectSymbol", "acceptSymbol":
			if len(call.Args) > 0 {
				s.rawSymbol(fset, call, callee)
			}
		case "acceptStandalone":
			if len(call.Args) > 0 {
				if sym, isLit := stringLiteral(call.Args[0]); isLit && bracketTokens[sym] {
					s.rawBrackets = append(s.rawBrackets, fmt.Sprintf("%s: acceptStandalone(%q) consumes a bracket; use openBracket or closeBracket", fset.Position(call.Pos()), sym))
				}
			}
		case "atSymbol", "peekSymbol", "isSymbol":
			if len(call.Args) == 0 {
				break
			}
			if sym, isLit := stringLiteral(call.Args[len(call.Args)-1]); isLit && bracketSymbols[sym] {
				tests = true
			}
		case "next":
			consumes = true
		case "openBracket", "closeBracket", "descend":
			counts = true
		}
		return true
	})
	if tests && consumes && !counts {
		s.rawBrackets = append(s.rawBrackets, fmt.Sprintf("%s: %s tests for a bracket and consumes with next, but never calls openBracket or closeBracket", fset.Position(pos), name))
	}
}

// writesDepth reports whether the assignment target e is the nesting depth,
// p.depth. Only a parser named p is seen, as every parse function names it:
// another type's depth, such as commaScan's (aggl.go), is not the parser's.
func writesDepth(e goast.Expr) bool {
	for {
		switch x := e.(type) {
		case *goast.ParenExpr:
			e = x.X
		case *goast.SelectorExpr:
			id, ok := x.X.(*goast.Ident)
			return ok && id.Name == "p" && x.Sel.Name == "depth"
		default:
			return false
		}
	}
}

// writesBuf reports whether the assignment target e is the token buffer, or an
// element or slice of it: p.buf, p.buf[i], p.buf[i:].
func writesBuf(e goast.Expr) bool {
	for {
		switch x := e.(type) {
		case *goast.ParenExpr:
			e = x.X
		case *goast.IndexExpr:
			e = x.X
		case *goast.SliceExpr:
			e = x.X
		case *goast.SelectorExpr:
			return x.Sel.Name == "buf"
		default:
			return false
		}
	}
}

// rawSymbol records a call to expectSymbol or acceptSymbol that may consume a
// bracket.
func (s *sourceFacts) rawSymbol(fset *gotoken.FileSet, call *goast.CallExpr, name string) {
	sym, isLit := stringLiteral(call.Args[len(call.Args)-1])
	switch {
	case !isLit:
		s.rawBrackets = append(s.rawBrackets, fmt.Sprintf("%s: %s with a symbol that is not a literal, which could be a bracket", fset.Position(call.Pos()), name))
	case bracketSymbols[sym]:
		s.rawBrackets = append(s.rawBrackets, fmt.Sprintf("%s: %s(%q) consumes a bracket; use openBracket or closeBracket", fset.Position(call.Pos()), name, sym))
	}
}

// calleeName is the name a call calls: f in f(...) or x.f(...).
func calleeName(call *goast.CallExpr) string {
	switch f := call.Fun.(type) {
	case *goast.Ident:
		return f.Name
	case *goast.SelectorExpr:
		return f.Sel.Name
	default:
		return ""
	}
}

// stringLiteral returns the value of e when it is a string literal.
func stringLiteral(e goast.Expr) (string, bool) {
	lit, ok := e.(*goast.BasicLit)
	if !ok || lit.Kind != gotoken.STRING {
		return "", false
	}
	v, err := strconv.Unquote(lit.Value)
	return v, err == nil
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

// gateInput is everything the gate judges.
type gateInput struct {
	productions []string
	proseOnly   []string
	owner       map[string]string
	areas       map[string]gateArea
	src         sourceFacts
	readings    []reading
	lexical     []lexicalFunction
	// foundationLexical are the productions area F's lexer reads, with a case
	// each in lexicalProductions (lexer_test.go).
	foundationLexical []string
}

// The gate's rules, as checkGate names its violations.
const (
	rulePartition      = "partition.tsv names every ISO production once"
	ruleAreas          = "the registered areas are the partition's"
	ruleAreaFiles      = "no source file is registered by two areas"
	ruleLiteral        = "names passed to unimplemented are string literals"
	ruleFuncName       = "parse functions are named after productions"
	ruleFuncFile       = "a parse function lives in its production's area"
	ruleFuncCollision  = "no two productions give one parse function name"
	ruleUnimplFile     = "every source file belongs to an area"
	ruleUnimplOwner    = "unimplemented names a production of the calling file's area"
	ruleReadingProse   = "readings are of prose-only productions"
	ruleReadingOnce    = "a production has one reading"
	ruleReadingOwner   = "a reading is registered by its production's area"
	ruleReadingSays    = "a reading states its decision"
	ruleReadingPin     = "a reading's pin is a Test function"
	ruleLexicalProse   = "lexical functions are not of prose-only productions"
	ruleLexicalOnce    = "a production has one lexical function"
	ruleLexicalOwner   = "a lexical function is registered by its production's area"
	ruleLexicalFunc    = "a lexical function exists in its area's or area F's source"
	ruleLexicalPin     = "a lexical function's pin is a Test function"
	ruleFoundationLex  = "the lexer's own productions are area F's and not prose-only"
	ruleAbsentRatchet  = "each area's absent count is its ratchet"
	ruleRawBracket     = "brackets are consumed through openBracket and closeBracket"
	gateRuleCountTotal = 22 // the rules above; TestGateRules has a violator for each
)

type violation struct {
	rule, msg string
}

// gateReport is what checkGate measured.
type gateReport struct {
	violations []violation
	// absent is each area's absent productions, sorted.
	absent map[string][]string
}

// checkGate applies every rule of the gate to in.
func checkGate(in gateInput) gateReport {
	var r gateReport
	add := func(rule, format string, args ...any) {
		r.violations = append(r.violations, violation{rule, fmt.Sprintf(format, args...)})
	}
	checkPartition(in, add)
	checkParseFuncs(in, add)
	checkUnimplemented(in, add)
	checkReadings(in, add)
	checkLexical(in, add)
	r.absent = checkRatchets(in, add)
	return r
}

type addFunc func(rule, format string, args ...any)

func checkPartition(in gateInput, add addFunc) {
	if !slices.Equal(slices.Sorted(maps.Keys(in.owner)), slices.Sorted(slices.Values(in.productions))) {
		add(rulePartition, "testdata/partition.tsv must name every one of the %d ISO productions once; it names %d", len(in.productions), len(in.owner))
	}
	partitioned := slices.Compact(slices.Sorted(maps.Values(in.owner)))
	if registered := slices.Sorted(maps.Keys(in.areas)); !slices.Equal(partitioned, registered) {
		add(ruleAreas, "areas in partition.tsv: %v; registered from test files: %v", partitioned, registered)
	}
	// areaOfFile picks a file's area by map order, so a file two areas
	// register would belong to either from run to run (bd gqlc-ie2fj.2.12).
	byFile := map[string][]string{}
	for _, a := range in.areas {
		for _, f := range a.files {
			byFile[f] = append(byFile[f], a.name)
		}
	}
	for _, f := range slices.Sorted(maps.Keys(byFile)) {
		if areas := byFile[f]; len(areas) > 1 {
			slices.Sort(areas)
			add(ruleAreaFiles, "%s is registered by areas %v; a source file belongs to one area", f, areas)
		}
	}
}

func checkParseFuncs(in gateInput, add addFunc) {
	for _, p := range in.src.problems {
		add(ruleLiteral, "%s", p)
	}
	for _, b := range in.src.rawBrackets {
		add(ruleRawBracket, "%s: MaxDepth counts only brackets a production opens with openBracket (doc.go)", b)
	}
	byFunc := map[string]string{}
	for name := range in.owner {
		f := parseFuncName(name)
		if other, dup := byFunc[f]; dup {
			add(ruleFuncCollision, "%q and %q both give %s", name, other, f)
		}
		byFunc[f] = name
	}
	for fn, file := range in.src.parseFuncs {
		name, ok := byFunc[fn]
		if !ok {
			add(ruleFuncName, "%s: %s names no ISO production; parse functions are named after productions (doc.go)", file, fn)
			continue
		}
		area := in.areas[in.owner[name]]
		if !slices.Contains(area.files, file) {
			add(ruleFuncFile, "%s: %s implements <%s>, which area %s owns, so it belongs in %v", file, fn, name, area.name, area.files)
		}
	}
}

func checkUnimplemented(in gateInput, add addFunc) {
	for name, files := range in.src.unimplemented {
		for _, file := range files {
			area, ok := areaOfFile(in.areas, file)
			if !ok {
				add(ruleUnimplFile, "%s is a source file no area registers", file)
				continue
			}
			if in.owner[name] != area {
				add(ruleUnimplOwner, "%s: unimplemented(%q): area %s does not own that production; call the owner's parse function instead (doc.go)", file, name, area)
			}
		}
	}
}

func checkReadings(in gateInput, add addFunc) {
	seen := map[string]bool{}
	for _, r := range in.readings {
		if !slices.Contains(in.proseOnly, r.production) {
			add(ruleReadingProse, "%s: a reading of <%s>, which does not defer to the Syntax Rules; transcribe its BNF instead", r.file, r.production)
		}
		if seen[r.production] {
			add(ruleReadingOnce, "%s: <%s> has two readings", r.file, r.production)
		}
		seen[r.production] = true
		if area := in.areas[in.owner[r.production]]; !slices.Contains(area.files, r.file) {
			add(ruleReadingOwner, "%s: a reading of <%s>, which area %s owns, so it belongs in %v", r.file, r.production, area.name, area.files)
		}
		if strings.TrimSpace(r.decision) == "" {
			add(ruleReadingSays, "%s: the reading of <%s> states no decision", r.file, r.production)
		}
		if !in.src.tests[r.pin] {
			add(ruleReadingPin, "%s: the reading of <%s> is pinned by %q, which is no Test function of this package", r.file, r.production, r.pin)
		}
	}
}

func checkLexical(in gateInput, add addFunc) {
	seen := map[string]bool{}
	foundation := in.areas["F"].files
	for _, f := range in.lexical {
		if slices.Contains(in.proseOnly, f.production) {
			add(ruleLexicalProse, "%s: <%s> defers to the Syntax Rules, so it counts through a reading (readings.go)", f.file, f.production)
		}
		if seen[f.production] {
			add(ruleLexicalOnce, "%s: <%s> has two lexical functions", f.file, f.production)
		}
		seen[f.production] = true
		area := in.areas[in.owner[f.production]]
		if !slices.Contains(area.files, f.file) {
			add(ruleLexicalOwner, "%s: a lexical function of <%s>, which area %s owns, so it is registered from %v", f.file, f.production, area.name, area.files)
		}
		if file, ok := in.src.funcs[f.function]; !ok || (!slices.Contains(area.files, file) && !slices.Contains(foundation, file)) {
			add(ruleLexicalFunc, "%s: <%s> names the function %s, which is not in area %s's source or area F's", f.file, f.production, f.function, area.name)
		}
		if !in.src.tests[f.pin] {
			add(ruleLexicalPin, "%s: the lexical function of <%s> is pinned by %q, which is no Test function of this package", f.file, f.production, f.pin)
		}
	}
	for _, p := range in.foundationLexical {
		if in.owner[p] != "F" || slices.Contains(in.proseOnly, p) {
			add(ruleFoundationLex, "lexicalProductions has <%s>, which is area %s's%s", p, in.owner[p],
				map[bool]string{true: " and defers to the Syntax Rules", false: ""}[slices.Contains(in.proseOnly, p)])
		}
	}
}

func checkRatchets(in gateInput, add addFunc) map[string][]string {
	absent := map[string][]string{}
	for p, o := range in.owner {
		if !implemented(in, p) {
			absent[o] = append(absent[o], p)
		}
	}
	for name, a := range in.areas {
		sort.Strings(absent[name])
		if n := len(absent[name]); n != a.absentRatchet {
			add(ruleAbsentRatchet, "area %s (bead %s): %d of its productions are absent, and its ratchet says %d. Set absentRatchet to %d in its test file. Absent: %s",
				name, a.bead, n, a.absentRatchet, n, strings.Join(absent[name], "; "))
		}
	}
	return absent
}

// implemented reports whether production p is implemented.
//
//   - A production that defers to the Syntax Rules is implemented when its
//     reading is registered (readings.go).
//   - Any other is implemented when nothing reports it unimplemented, and its
//     parse function exists, or a lexical function is registered for it, or
//     the foundation's lexer reads it with a case in lexicalProductions.
//
// A stub reports itself unimplemented, so it is absent. The rules above hold
// each registration to its owner and its pin.
//
// Decided (bd gqlc-ie2fj.2.12, part 3): a parse function counts without its
// area's test file naming it. Measured 2026-12-06 at 8dd7451e, 33 of the 625
// parse functions are named in no test file, and are tested all the same,
// through a dispatch the area's rows go through: BNUM's numeric functions
// through the keyword table the expression engine calls (the FLOOR row reaches
// parseFloorFunction), PROG's session clauses through parseGQLProgram. A rule
// on the name would measure how a test is spelled, not what it reaches, and
// would be met by a reference that asserts nothing. What holds a parse
// function to its production is its area's rows, golden trees and exact error
// positions, which review reads. TestGateRules pins this: the synthetic
// package's parse functions are named in no test, and it is compliant.
func implemented(in gateInput, p string) bool {
	if slices.Contains(in.proseOnly, p) {
		return slices.ContainsFunc(in.readings, func(r reading) bool { return r.production == p })
	}
	if len(in.src.unimplemented[p]) > 0 {
		return false
	}
	if _, ok := in.src.parseFuncs[parseFuncName(p)]; ok {
		return true
	}
	return slices.ContainsFunc(in.lexical, func(f lexicalFunction) bool { return f.production == p }) ||
		slices.Contains(in.foundationLexical, p)
}

func areaOfFile(areas map[string]gateArea, file string) (string, bool) {
	for name, a := range areas {
		if slices.Contains(a.files, file) {
			return name, true
		}
	}
	return "", false
}

// loadGate gathers the package's gateInput once per test binary.
var loadGate = sync.OnceValues(func() (gateInput, error) {
	owner, err := loadPartition()
	if err != nil {
		return gateInput{}, err
	}
	src, err := loadSource()
	if err != nil {
		return gateInput{}, err
	}
	return gateInput{
		productions: isobnf.Productions, proseOnly: isobnf.ProseOnly, owner: owner,
		areas: gateAreas, src: src, readings: readings, lexical: lexicalFunctions,
		foundationLexical: slices.Sorted(maps.Keys(lexicalProductions)),
	}, nil
})

// TestISOProductionGate is the gate: checkGate over this package. Each
// violation is reported under its rule.
func TestISOProductionGate(t *testing.T) {
	in, err := loadGate()
	mustNoError(t, err)
	report := checkGate(in)
	for _, v := range report.violations {
		t.Errorf("%s: %s", v.rule, v.msg)
	}
	closure := map[string]bool{}
	for _, p := range ddlclosure.DDLClosure {
		closure[p] = true
	}
	total, ddl := 0, 0
	for _, ps := range report.absent {
		total += len(ps)
		for _, p := range ps {
			if closure[p] {
				ddl++
			}
		}
	}
	t.Logf("ISO productions absent: %d of %d; of the graph-type DDL closure: %d of %d", total, len(in.owner), ddl, len(closure))
}

// syntheticGate is a small compliant package for TestGateRules: areas A and B
// and the foundation F, with one production implemented each way the gate
// counts, and one absent.
func syntheticGate() gateInput {
	src := newSourceFacts()
	src.parseFuncs["parseAlpha"] = "a.go"
	src.parseFuncs["parseBetaStatement"] = "b.go"
	src.parseFuncs["parseGamma"] = "b.go"
	src.unimplemented["gamma"] = []string{"b.go"}
	src.funcs["scanZeta"] = "a.go"
	src.funcs["shared"] = "f.go"
	src.tests["TestDelta"] = true
	src.tests["TestZeta"] = true
	return gateInput{
		productions: []string{"alpha", "beta statement", "gamma", "delta", "epsilon", "zeta", "eta", "theta"},
		proseOnly:   []string{"delta", "eta"},
		owner: map[string]string{
			"alpha": "A", "delta": "A", "zeta": "A", "theta": "A",
			"beta statement": "B", "gamma": "B",
			"epsilon": "F", "eta": "F",
		},
		areas: map[string]gateArea{
			"A": {name: "A", files: []string{"a.go"}, absentRatchet: 0},
			"B": {name: "B", files: []string{"b.go"}, absentRatchet: 1},
			"F": {name: "F", files: []string{"f.go"}, absentRatchet: 0},
		},
		src: src,
		readings: []reading{
			{production: "delta", decision: "d", pin: "TestDelta", file: "a.go"},
			{production: "eta", decision: "e", pin: "TestDelta", file: "f.go"},
		},
		lexical: []lexicalFunction{
			{production: "zeta", function: "scanZeta", pin: "TestZeta", file: "a.go"},
			{production: "theta", function: "shared", pin: "TestZeta", file: "a.go"},
		},
		foundationLexical: []string{"epsilon"},
	}
}

// TestGateRules is the gate's negative control: the synthetic package passes
// every rule, and each mutation breaks exactly the rules it names.
func TestGateRules(t *testing.T) {
	report := checkGate(syntheticGate())
	mustEmpty(t, report.violations, "the synthetic package is compliant: %v", report.violations)
	// No test names parseAlpha, parseBetaStatement or parseGamma, and they
	// count: a parse function needs no test reference (implemented, bd
	// gqlc-ie2fj.2.12 part 3).
	mustFalse(t, slices.ContainsFunc(slices.Collect(maps.Keys(syntheticGate().src.tests)), func(test string) bool {
		return strings.Contains(test, "Alpha") || strings.Contains(test, "Beta")
	}))
	mustEqual(t, map[string][]string{"B": {"gamma"}}, report.absent, "alpha and beta statement count as implemented")

	covered := map[string]bool{}
	for _, c := range []struct {
		name   string
		mutate func(*gateInput)
		rules  []string
	}{
		{
			"production missing from the partition", func(in *gateInput) { in.productions = append(in.productions, "kappa") },
			[]string{rulePartition},
		},
		{
			"area registered but not partitioned", func(in *gateInput) { in.areas["C"] = gateArea{name: "C", files: []string{"c.go"}} },
			[]string{ruleAreas},
		},
		{
			"source file registered by two areas", func(in *gateInput) {
				in.areas["B"] = gateArea{name: "B", files: []string{"b.go", "a.go"}, absentRatchet: 1}
			},
			[]string{ruleAreaFiles},
		},
		{
			"unimplemented with a non-literal", func(in *gateInput) { in.src.problems = []string{"b.go:9: the production must be a string literal"} },
			[]string{ruleLiteral},
		},
		{
			"bracket consumed raw", func(in *gateInput) { in.src.rawBrackets = []string{`b.go:4: expectSymbol("(") consumes a bracket`} },
			[]string{ruleRawBracket},
		},
		{
			"parse function naming no production", func(in *gateInput) { in.src.parseFuncs["parseNothing"] = "a.go" },
			[]string{ruleFuncName},
		},
		{
			"parse function in another area's file", func(in *gateInput) { in.src.parseFuncs["parseAlpha"] = "b.go" },
			[]string{ruleFuncFile},
		},
		{"two productions, one parse function", func(in *gateInput) {
			in.productions = append(in.productions, "alpha-")
			in.owner["alpha-"] = "A"
			in.areas["A"] = gateArea{name: "A", files: []string{"a.go"}, absentRatchet: 0}
		}, []string{ruleFuncCollision}},
		{
			"unimplemented in a file no area owns", func(in *gateInput) { in.src.unimplemented["gamma"] = []string{"b.go", "z.go"} },
			[]string{ruleUnimplFile},
		},
		{
			"unimplemented naming another area's production", func(in *gateInput) { in.src.unimplemented["gamma"] = []string{"b.go", "a.go"} },
			[]string{ruleUnimplOwner},
		},
		{"reading of a production with a BNF body", func(in *gateInput) {
			in.readings = append(in.readings, reading{production: "alpha", decision: "x", pin: "TestDelta", file: "a.go"})
		}, []string{ruleReadingProse}},
		{
			"two readings of one production", func(in *gateInput) { in.readings = append(in.readings, in.readings[0]) },
			[]string{ruleReadingOnce},
		},
		{
			"reading registered by another area", func(in *gateInput) { in.readings[0].file = "b.go" },
			[]string{ruleReadingOwner},
		},
		{
			"reading with no decision", func(in *gateInput) { in.readings[0].decision = " \t" },
			[]string{ruleReadingSays},
		},
		{
			"reading pinned by no test", func(in *gateInput) { in.readings[0].pin = "TestNone" },
			[]string{ruleReadingPin},
		},
		{"lexical function of a prose-only production", func(in *gateInput) {
			in.lexical = append(in.lexical, lexicalFunction{production: "delta", function: "scanZeta", pin: "TestZeta", file: "a.go"})
		}, []string{ruleLexicalProse}},
		{
			"two lexical functions of one production", func(in *gateInput) { in.lexical = append(in.lexical, in.lexical[0]) },
			[]string{ruleLexicalOnce},
		},
		{
			"lexical function registered by another area", func(in *gateInput) { in.lexical[0].file = "b.go" },
			[]string{ruleLexicalOwner},
		},
		{
			"lexical function that does not exist", func(in *gateInput) { in.lexical[0].function = "scanNothing" },
			[]string{ruleLexicalFunc},
		},
		{
			"lexical function in a third area's file", func(in *gateInput) { in.src.funcs["scanZeta"] = "b.go" },
			[]string{ruleLexicalFunc},
		},
		{
			"lexical function pinned by no test", func(in *gateInput) { in.lexical[0].pin = "TestNone" },
			[]string{ruleLexicalPin},
		},
		{
			"lexer case for another area's production", func(in *gateInput) { in.foundationLexical = append(in.foundationLexical, "alpha") },
			[]string{ruleFoundationLex},
		},
		{
			"lexer case for a prose-only production", func(in *gateInput) { in.foundationLexical = append(in.foundationLexical, "eta") },
			[]string{ruleFoundationLex},
		},
		{
			"stub counted absent", func(in *gateInput) { in.src.unimplemented["alpha"] = []string{"a.go"} },
			[]string{ruleAbsentRatchet},
		},
		{
			"production with nothing registered", func(in *gateInput) { in.lexical = in.lexical[:1] },
			[]string{ruleAbsentRatchet},
		},
		{
			"ratchet off by one", func(in *gateInput) { in.areas["B"] = gateArea{name: "B", files: []string{"b.go"}, absentRatchet: 0} },
			[]string{ruleAbsentRatchet},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := syntheticGate()
			c.mutate(&in)
			var got []string
			for _, v := range checkGate(in).violations {
				got = append(got, v.rule)
			}
			got = slices.Compact(slices.Sorted(slices.Values(got)))
			mustEqual(t, c.rules, got, "rules broken")
		})
		for _, r := range c.rules {
			covered[r] = true
		}
	}
	mustLen(t, covered, gateRuleCountTotal, "every rule has a violator: %v", slices.Sorted(maps.Keys(covered)))
}

// TestSourceFactsRead holds the source reader to what the gate's rules
// consume: parse functions, other functions, unimplemented names, non-literal
// names, and Test functions.
func TestSourceFactsRead(t *testing.T) {
	fset := gotoken.NewFileSet()
	parse := func(name, src string) *goast.File {
		f, err := goparser.ParseFile(fset, name, src, 0)
		mustNoError(t, err)
		return f
	}
	s := newSourceFacts()
	s.read(fset, "x.go", parse("x.go", `package parser
func (p *parser) parseX() error { return p.unimplemented("x") }
func (p *parser) parseY() error { n := "y"; return p.unimplemented(n) }
func scanZ() {}
func (lx *lexer) scanW() {}
var _ = ErrUnimplemented{Production: "v"}
`))
	s.read(fset, "x_test.go", parse("x_test.go", `package parser
func TestX(t *testing.T) {}
func helper() {}
`))
	mustEqual(t, map[string]string{"parseX": "x.go", "parseY": "x.go"}, s.parseFuncs)
	mustEqual(t, map[string]string{"scanZ": "x.go", "scanW": "x.go"}, s.funcs)
	mustEqual(t, map[string][]string{"x": {"x.go"}, "v": {"x.go"}}, s.unimplemented)
	mustLen(t, s.problems, 1)
	mustContain(t, s.problems[0], "x.go:3:")
	mustEqual(t, map[string]bool{"TestX": true}, s.tests)
	mustEmpty(t, s.rawBrackets)
}

// TestSourceFactsBrackets holds the raw-bracket reader (bd gqlc-ie2fj.2.15):
// each way of consuming a bracket without counting it is caught, and the
// counted ways and plain lookahead are not.
func TestSourceFactsBrackets(t *testing.T) {
	fset := gotoken.NewFileSet()
	read := func(file, body string) []string {
		f, err := goparser.ParseFile(fset, file, "package parser\n"+body, 0)
		mustNoError(t, err)
		s := newSourceFacts()
		s.read(fset, file, f)
		return s.rawBrackets
	}
	for body, want := range map[string]string{
		`func (p *parser) parseA() { p.expectSymbol("(") }`:                                                                 `expectSymbol("(") consumes a bracket`,
		`func (p *parser) parseA() { p.acceptSymbol("-[") }`:                                                                `acceptSymbol("-[") consumes a bracket`,
		`func (p *parser) parseA() { p.expectSymbol(">") }`:                                                                 `expectSymbol(">") consumes a bracket`,
		`func (p *parser) parseA() { p.expectSymbol("]->") }`:                                                               `expectSymbol("]->") consumes a bracket`,
		`func (p *parser) parseA() { s := "("; p.expectSymbol(s) }`:                                                         "expectSymbol with a symbol that is not a literal",
		`func (p *parser) parseA() { if p.atSymbol("[") { p.next() } }`:                                                     "parseA tests for a bracket and consumes with next",
		`func (p *parser) parseA() { if isSymbol(p.tok(), "{") { p.next() } }`:                                              "parseA tests for a bracket and consumes with next",
		`func (p *parser) parseA() { if p.peekSymbol(0, "<~[") { p.next() } }`:                                              "parseA tests for a bracket and consumes with next",
		`func (p *parser) parseA() { p.expectSymbol(","); p.acceptSymbol("::") }`:                                           "",
		`func (p *parser) parseA() { if p.atSymbol("(") { p.openBracket("(") } }`:                                           "",
		`func (p *parser) parseA() { if p.atSymbol("(") { p.next(); p.descend(p.prev) } }`:                                  "",
		`func (p *parser) aheadA() bool { return p.atSymbol("(") && p.peekSymbol(1, ")") }`:                                 "",
		`func init() { f(func(p *parser) bool { return p.atSymbol("(") }, func(p *parser) { p.next() }) }`:                  "",
		`func init() { f(func(p *parser) { if p.atSymbol("<") { p.next() } }); g(func(p *parser) { p.openBracket("{") }) }`: "init (function literal) tests for a bracket",
		`func (p *parser) parseA() { if p.atSymbol("/->") { p.next() } }`:                                                   "parseA tests for a bracket",
		`func (p *parser) parseA() { p.acceptStandalone("(") }`:                                                             `acceptStandalone("(") consumes a bracket`,
		`func (p *parser) parseA() { if p.atSymbol("<") { p.acceptStandalone("<") } }`:                                      "",
		`func (p *parser) parseA() { s := "<"; p.acceptStandalone(s) }`:                                                     "",
		`func (p *parser) parseA() { p.consume() }`:                                                                         "parseA calls consume",
		`func (p *parser) parseA() { f := p.consume; f() }`:                                                                 "parseA names consume",
		`func (p *parser) parseA() { p.buf = p.buf[1:] }`:                                                                   "parseA writes the token buffer",
		`func (p *parser) parseA() { p.buf[0] = token{} }`:                                                                  "parseA writes the token buffer",
		`func (p *parser) parseA() { n := len(p.buf); _ = n }`:                                                              "",
		`func (p *parser) parseA() { p.depth = 0 }`:                                                                         "parseA writes the nesting depth",
		`func (p *parser) parseA() { p.depth-- }`:                                                                           "parseA writes the nesting depth",
		`func (p *parser) parseA() { p.depth++ }`:                                                                           "parseA writes the nesting depth",
		`func (p *parser) parseA() { (p.depth) += 2 }`:                                                                      "parseA writes the nesting depth",
		`func (p *parser) parseA() { p.selectMatchDepth = p.depth + 1 }`:                                                    "",
		`func (s *scan) step() { s.depth++; s.depth = 0 }`:                                                                  "",
	} {
		got := read("a.go", body)
		if want == "" {
			mustEmpty(t, got, "%s", body)
			continue
		}
		mustLen(t, got, 1, "%s: %v", body, got)
		mustContain(t, got[0], want, "%s", body)
	}
	mustEmpty(t, read("parser.go", `func (p *parser) openBracket(sym string) { p.expectSymbol(sym) }`), "parser.go defines the helpers")
	mustEmpty(t, read("parser.go", `func (p *parser) next() token { p.buf = p.buf[1:]; return p.consume() }`), "parser.go owns the cursor")
	mustEmpty(t, read("parser.go", `func (p *parser) ascend() { p.depth-- }`), "parser.go owns the depth")
}

// TestRegistrationsRecordTheirFile holds registerReadings and registerLexical
// to the file that calls them, which the owner rules judge.
func TestRegistrationsRecordTheirFile(t *testing.T) {
	savedR, savedL := readings, lexicalFunctions
	t.Cleanup(func() { readings, lexicalFunctions = savedR, savedL })
	readings, lexicalFunctions = nil, nil
	registerReadings(reading{production: "p"})
	registerLexical(lexicalFunction{production: "q"})
	mustEqual(t, "gate_test.go", readings[0].file)
	mustEqual(t, "gate_test.go", lexicalFunctions[0].file)
}

// TestEveryAreaHasItsFiles holds the layout doc.go describes: each area's
// source and test files exist here, and its node file in internal/gql/ast.
func TestEveryAreaHasItsFiles(t *testing.T) {
	for name, a := range gateAreas {
		if name == "F" {
			continue
		}
		mustLen(t, a.files, 1, "area %s owns one source file", name)
		base := strings.TrimSuffix(a.files[0], ".go")
		for _, f := range []string{a.files[0], base + "_test.go", filepath.Join("..", "ast", a.files[0])} {
			_, err := os.Stat(f)
			mustNoError(t, err, "area %s", name)
		}
	}
}
