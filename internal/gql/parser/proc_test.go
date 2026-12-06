package parser

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Area PROC's tests, and its registration with the ISO production gate
// (gate_test.go). Area PROC owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "PROC", bead: "gqlc-ie2fj.6.2", files: []string{"proc.go"}, absentRatchet: 21})
}

// TestPROCStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area PROC deletes a
// row as it writes the production.
func TestPROCStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"binding table expression":                      func(p *parser) error { _, err := p.parseBindingTableExpression(); return err },
		"current graph":                                 func(p *parser) error { _, err := p.parseCurrentGraph(); return err },
		"nested data-modifying procedure specification": func(p *parser) error { _, err := p.parseNestedDataModifyingProcedureSpecification(); return err },
		"nested procedure specification":                func(p *parser) error { _, err := p.parseNestedProcedureSpecification(); return err },
		"nested query specification":                    func(p *parser) error { _, err := p.parseNestedQuerySpecification(); return err },
		"object expression primary":                     func(p *parser) error { _, err := p.parseObjectExpressionPrimary(); return err },
		"opt typed binding table initializer":           func(p *parser) error { _, err := p.parseOptTypedBindingTableInitializer(); return err },
		"opt typed graph initializer":                   func(p *parser) error { _, err := p.parseOptTypedGraphInitializer(); return err },
		"opt typed value initializer":                   func(p *parser) error { _, err := p.parseOptTypedValueInitializer(); return err },
		"value variable definition":                     func(p *parser) error { _, err := p.parseValueVariableDefinition(); return err },
	})
}

func TestParseProcedureBody(t *testing.T) {
	testProduction(t, (*parser).parseProcedureBody, []productionCase{
		{name: "graph variable", src: "GRAPH g = h RETURN 1", err: `1:1: ISO production <binding variable definition block> is not implemented`},
		{name: "binding table variable", src: "BINDING TABLE t = x", err: `1:1: ISO production <binding variable definition block> is not implemented`},
		{name: "no statement", src: "COMMIT", err: `1:1: syntax error: found "COMMIT", expected <statement>`},
	})
	testProduction(t, (*parser).parseProcedureSpecification, []productionCase{
		{name: "value variable", src: "VALUE v = 1", err: `1:1: ISO production <binding variable definition block> is not implemented`},
	})
}

func TestParseNextStatement(t *testing.T) {
	testProduction(t, (*parser).parseNextStatement, []productionCase{
		{name: "nothing", src: "NEXT", err: `1:5: syntax error: found end of input, expected <statement>`},
		{name: "not next", src: "YIELD", err: `1:1: syntax error: found "YIELD", expected NEXT`},
	})
}

// TestStatementStart pins which area each statement goes to.
func TestStatementStart(t *testing.T) {
	for src, want := range map[string]string{
		"CREATE":         "linear catalog-modifying statement",
		"drop":           "linear catalog-modifying statement",
		"CALL":           "linear catalog-modifying statement",
		"OPTIONAL CALL":  "linear catalog-modifying statement",
		"OPTIONAL MATCH": "composite query statement",
		"MATCH":          "composite query statement",
		"USE g":          "composite query statement",
		"RETURN":         "composite query statement",
		"FINISH":         "composite query statement",
		"INSERT":         "linear data-modifying statement",
		"DETACH DELETE":  "linear data-modifying statement",
		"SET":            "linear data-modifying statement",
		"COMMIT":         "",
		"x":              "",
		"":               "",
	} {
		p, err := newParser([]byte(src), nil)
		require.NoError(t, err)
		require.Equal(t, want, p.statementStart(), "%q", src)
	}
}
