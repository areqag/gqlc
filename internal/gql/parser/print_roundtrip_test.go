package parser

import (
	"fmt"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// The print, re-parse, compare-equal property of ADR 0052 (Testing 5): a tree
// the parser built, printed by ast.Print and parsed again by the same
// production, gives the same tree, positions aside. testProduction holds every
// row that parses to it, and print_test.go holds every program of the corpora
// and of the rapid generators to it.

// roundTripBounds are the bounds the printed text is re-parsed under. Print
// adds parentheses the source may not have had, so the text can nest deeper
// than the source did; the property is about the tree, not the bounds, so the
// re-parse is given room.
var roundTripBounds = []Option{MaxDepth(1 << 16), MaxPathLength(1 << 16)}

// standInRules is set while a test runs the parser under stand-in rules, such
// as withRules's engine rules or a stand-in value type suffix. A tree they
// build is the stand-in's, not one any production of the parser builds, so
// the printer, which writes ISO's syntax, owes it nothing, and testProduction
// does not hold such a row to the round trip.
var standInRules bool

// useStandInRules sets standInRules for the rest of the test.
func useStandInRules(t *testing.T) {
	t.Helper()
	saved := standInRules
	standInRules = true
	t.Cleanup(func() { standInRules = saved })
}

// framings are the productions whose node is another production's: the node
// of a <return item alias> is the alias's <identifier>, and the AS before it is
// in no node. The printer writes the node, which is all it is given, and the
// framing adds what the production spells around it, so that the production
// reads the text back. A parenthesised production is framed the same way,
// since the tree keeps no node for parentheses that only group (ast vexp.go).
// Each is keyed by its parse function's name.
var framings = map[string]func(string) string{
	"parseParameterName":                func(s string) string { return "$" + s },
	"parseSeparatedIdentifier":          func(s string) string { return "$$" + s },
	"parseForItemAlias":                 func(s string) string { return s + " IN" },
	"parseYieldItemAlias":               func(s string) string { return "AS " + s },
	"parseReturnItemAlias":              func(s string) string { return "AS " + s },
	"parseSelectItemAlias":              func(s string) string { return "AS " + s },
	"parseValueExpressionPrimary":       func(s string) string { return "( " + s + " )" },
	"parseParenthesizedValueExpression": func(s string) string { return "( " + s + " )" },
}

// framing returns parse's framing, or the identity.
func framing(parse any) func(string) string {
	name := runtime.FuncForPC(reflect.ValueOf(parse).Pointer()).Name()
	if f, ok := framings[name[strings.LastIndex(name, ".")+1:]]; ok {
		return f
	}
	return func(s string) string { return s }
}

// astPackage is the package path of the tree's nodes.
var astPackage = reflect.TypeFor[ast.Pos]().PkgPath()

// roundTripProblem prints n, parses the text with parse, and says how that
// fails the property, or "": the printer panics, the text does not parse or is
// not consumed whole, or the tree differs from n in more than positions. A
// node of a type declared outside package ast, as a test builds to read a
// production that has no node of its own, is none of the printer's business.
func roundTripProblem[N ast.Node](parse func(*parser) (N, error), n N) (problem string) {
	if t := reflect.TypeOf(n); t.Kind() == reflect.Pointer && t.Elem().PkgPath() != astPackage {
		return ""
	}
	defer func() {
		if r := recover(); r != nil {
			problem = fmt.Sprintf("ast.Print panicked: %v", r)
		}
	}()
	text := framing(parse)(ast.Print(n))
	p, err := newParser([]byte(text), roundTripBounds)
	if err != nil {
		return err.Error()
	}
	again, err := parse(p)
	err = p.finish(err)
	if err == nil && !p.atEOF() {
		err = p.unexpected("end of input")
	}
	if err != nil {
		return fmt.Sprintf("the printed text does not parse back: %v\nprinted: %s", err, text)
	}
	if !equalIgnoringPos(reflect.ValueOf(n), reflect.ValueOf(again)) {
		return fmt.Sprintf("the printed text parses back to another tree\nprinted: %s\nwant:\n%s\ngot:\n%s",
			text, dumpWithoutPos(n), dumpWithoutPos(again))
	}
	return ""
}

var posInDump = regexp.MustCompile(` @\d+:\d+`)

// dumpWithoutPos is ast.Dump without the positions, which the property ignores.
func dumpWithoutPos(n ast.Node) string { return posInDump.ReplaceAllString(ast.Dump(n), "") }

var posType = reflect.TypeFor[ast.Pos]()

// equalIgnoringPos is reflect.DeepEqual over trees, but blind to every ast.Pos.
// It is linear in the tree, where comparing dumps is not (bd gqlc-ie2fj.5.6).
func equalIgnoringPos(a, b reflect.Value) bool {
	if a.IsValid() != b.IsValid() {
		return false
	}
	if !a.IsValid() {
		return true
	}
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Pointer, reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return equalIgnoringPos(a.Elem(), b.Elem())
	case reflect.Struct:
		if a.Type() == posType {
			return true
		}
		for i := range a.NumField() {
			if !equalIgnoringPos(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !equalIgnoringPos(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	default:
		return a.Equal(b)
	}
}

// ProgramRoundTripProblem is roundTripProblem for a whole program, for the
// external tests of print_test.go.
func ProgramRoundTripProblem(prog *ast.GQLProgram) string {
	return roundTripProblem((*parser).parseGQLProgram, prog)
}
