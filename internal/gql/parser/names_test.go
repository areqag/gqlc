package parser

import (
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

func TestParseIdentifier(t *testing.T) {
	testProduction(t, (*parser).parseIdentifier, []productionCase{
		{name: "regular", src: "city", want: `
			Identifier @1:1
			  Name: "city"
			  Form: regular
		`},
		{name: "non-reserved word", src: "GRAPH", want: `
			Identifier @1:1
			  Name: "GRAPH"
			  Form: regular
		`},
		{name: "extension word UUID", src: "uuid", want: `
			Identifier @1:1
			  Name: "uuid"
			  Form: regular
		`},
		{name: "double-quoted reserved word", src: ` "CREATE"`, want: `
			Identifier @1:2
			  Name: "CREATE"
			  Form: double-quoted
		`},
		{name: "accent-quoted decodes", src: "`a``b`", want: `
			Identifier @1:1
			  Name: "a` + "`" + `b"
			  Form: accent-quoted
		`},
		{name: "empty delimited", src: `""`, want: `
			Identifier @1:1
			  Form: double-quoted
		`},
		{name: "reserved word", src: "create", err: `1:1: syntax error: found "create", expected <identifier>`},
		{name: "symbol", src: "(", err: `1:1: syntax error: found "(", expected <identifier>`},
		{name: "end of input", src: " ", err: `1:2: syntax error: found end of input, expected <identifier>`},
		{name: "integer", src: "12", err: `1:1: syntax error: found "12", expected <identifier>`},
		{name: "lexical error reached", src: `"\q"`, err: `1:2: syntax error: unrecognised escape in a double-quoted sequence: found "\\q"`},
		{name: "stops after one", src: "a b", err: `1:3: syntax error: found "b", expected end of input`},
	})
}

func TestParseRegularIdentifier(t *testing.T) {
	testProduction(t, (*parser).parseRegularIdentifier, []productionCase{
		{name: "word", src: "_x1", want: `
			Identifier @1:1
			  Name: "_x1"
			  Form: regular
		`},
		{name: "delimited is not regular", src: `"x"`, err: `1:1: syntax error: found "\"x\"", expected <regular identifier>`},
		{name: "reserved", src: "NULL", err: `1:1: syntax error: found "NULL", expected <regular identifier>`},
	})
}

func TestParseDelimitedIdentifier(t *testing.T) {
	testProduction(t, (*parser).parseDelimitedIdentifier, []productionCase{
		{name: "escape", src: `"aB"`, want: `
			Identifier @1:1
			  Name: "aB"
			  Form: double-quoted
		`},
		{name: "regular is not delimited", src: "x", err: `1:1: syntax error: found "x", expected <delimited identifier>`},
	})
}

// TestNameWrappers holds that each name production is an <identifier> and
// names itself in a syntax error.
func TestNameWrappers(t *testing.T) {
	for name, parse := range map[string]func(*parser) (*ast.Identifier, error){
		"object name":              (*parser).parseObjectName,
		"graph type name":          (*parser).parseGraphTypeName,
		"node type name":           (*parser).parseNodeTypeName,
		"edge type name":           (*parser).parseEdgeTypeName,
		"label name":               (*parser).parseLabelName,
		"property name":            (*parser).parsePropertyName,
		"field name":               (*parser).parseFieldName,
		"schema name":              (*parser).parseSchemaName,
		"directory name":           (*parser).parseDirectoryName,
		"authorization identifier": (*parser).parseAuthorizationIdentifier,
		"procedure name":           (*parser).parseProcedureName,
		"graph name":               (*parser).parseGraphName,
		"binding table name":       (*parser).parseBindingTableName,
	} {
		t.Run(name, func(t *testing.T) {
			testProduction(t, parse, []productionCase{
				{name: "regular", src: "n", want: `
					Identifier @1:1
					  Name: "n"
					  Form: regular
				`},
				{name: "delimited", src: "`n`", want: `
					Identifier @1:1
					  Name: "n"
					  Form: accent-quoted
				`},
				{name: "not a name", src: "TYPED", err: `1:1: syntax error: found "TYPED", expected <` + name + `>`},
			})
		})
	}
}

func TestParseParameterName(t *testing.T) {
	testProduction(t, (*parser).parseParameterName, []productionCase{
		{name: "extended", src: "$$1x", want: `
			Identifier @1:3
			  Name: "1x"
			  Form: extended
		`},
		{name: "delimited", src: ` $$"a b"`, want: `
			Identifier @1:4
			  Name: "a b"
			  Form: double-quoted
		`},
		{name: "general", src: "$p", want: `
			Identifier @1:2
			  Name: "p"
			  Form: extended
		`},
		{name: "bare name", src: "p", err: `1:1: syntax error: found "p", expected <parameter name>`},
	})
	testProduction(t, (*parser).parseSeparatedIdentifier, []productionCase{
		{name: "separated", src: "$$`q`", want: `
			Identifier @1:3
			  Name: "q"
			  Form: accent-quoted
		`},
	})
}

func TestParseUnsignedInteger(t *testing.T) {
	testProduction(t, (*parser).parseUnsignedInteger, []productionCase{
		{name: "decimal", src: "1_024", want: `
			UnsignedInteger @1:1
			  Text: "1_024"
			  Base: 10
		`},
		{name: "hexadecimal", src: "0xFF", want: `
			UnsignedInteger @1:1
			  Text: "0xFF"
			  Base: 16
		`},
		{name: "word", src: "x", err: `1:1: syntax error: found "x", expected <unsigned integer>`},
	})
	testProduction(t, (*parser).parseUnsignedDecimalInteger, []productionCase{
		{name: "decimal", src: "08", want: `
			UnsignedInteger @1:1
			  Text: "08"
			  Base: 10
		`},
		{name: "octal is not decimal", src: "0o7", err: `1:1: syntax error: found "0o7", expected <unsigned decimal integer>`},
	})
}

func TestParseImplies(t *testing.T) {
	testProduction(t, (*parser).parseImplies, []productionCase{
		{name: "symbol", src: "=>", want: "Implies @1:1\n"},
		{name: "keyword", src: "implies", want: `
			Implies @1:1
			  Keyword: true
		`},
		{name: "neither", src: "->", err: `1:1: syntax error: found "->", expected "=>" or IMPLIES`},
	})
}

// TestRegularNames holds that each variable production is a <regular
// identifier>, so a delimited one is refused, and names itself in the error.
func TestRegularNames(t *testing.T) {
	for name, parse := range map[string]func(*parser) (*ast.Identifier, error){
		"binding variable":                (*parser).parseBindingVariable,
		"element variable":                (*parser).parseElementVariable,
		"path variable":                   (*parser).parsePathVariable,
		"subpath variable":                (*parser).parseSubpathVariable,
		"path or subpath variable":        (*parser).parsePathOrSubpathVariable,
		"graph pattern variable":          (*parser).parseGraphPatternVariable,
		"object name or binding variable": (*parser).parseObjectNameOrBindingVariable,
		"non-delimited identifier":        (*parser).parseNonDelimitedIdentifier,
	} {
		t.Run(name, func(t *testing.T) {
			testProduction(t, parse, []productionCase{
				{name: "regular", src: "v", want: `
					Identifier @1:1
					  Name: "v"
					  Form: regular
				`},
				{name: "delimited", src: "`v`", err: "1:1: syntax error: found \"`v`\", expected <" + name + ">"},
				{name: "reserved", src: "MATCH", err: `1:1: syntax error: found "MATCH", expected <` + name + `>`},
			})
		})
	}
}

// TestDelimitedNames holds that the delimited name productions take only a
// delimited identifier.
func TestDelimitedNames(t *testing.T) {
	for name, parse := range map[string]func(*parser) (*ast.Identifier, error){
		"delimited graph name":         (*parser).parseDelimitedGraphName,
		"delimited binding table name": (*parser).parseDelimitedBindingTableName,
	} {
		t.Run(name, func(t *testing.T) {
			testProduction(t, parse, []productionCase{
				{name: "delimited", src: `"g"`, want: `
					Identifier @1:1
					  Name: "g"
					  Form: double-quoted
				`},
				{name: "regular", src: "g", err: `1:1: syntax error: found "g", expected <` + name + `>`},
			})
		})
	}
}

func TestParseGeneralParameterReference(t *testing.T) {
	testProduction(t, (*parser).parseGeneralParameterReference, []productionCase{
		{name: "extended", src: "$limit", want: `
			GeneralParameterReference @1:1
			  Name: Identifier @1:2
			    Name: "limit"
			    Form: extended
		`},
		{name: "substituted is not general", src: "$$p", err: `1:1: syntax error: found "$$p", expected <general parameter reference>`},
	})
}

// TestNoEscapeIdentifier holds that the identifier productions refuse a
// delimited identifier after a <no escape>, at its @.
func TestNoEscapeIdentifier(t *testing.T) {
	want := `1:3: syntax error: delimited identifier after a no escape (@): gqlc does not take one as a name: found "@\"a\""`
	for name, parse := range map[string]func(*parser) (*ast.Identifier, error){
		"identifier":           (*parser).parseIdentifier,
		"delimited identifier": (*parser).parseDelimitedIdentifier,
		"graph name":           (*parser).parseGraphName,
		"delimited graph name": (*parser).parseDelimitedGraphName,
	} {
		p := mustParser(t, `  @"a"`)
		_, err := parse(p)
		mustErrorIs(t, err, ErrNoEscapeIdentifier, "<%s>", name)
		mustErrorText(t, err, want, "<%s>", name)
	}
}
