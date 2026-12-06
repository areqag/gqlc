package parser

import "testing"

// Area QRES's tests, and its registration with the ISO production gate
// (gate_test.go). Area QRES owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "QRES", bead: "gqlc-ie2fj.6.6", files: []string{"qres.go"}, absentRatchet: 28})
}

// TestQRESStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area QRES deletes a
// row as it writes the production.
func TestQRESStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"call procedure statement":    func(p *parser) error { _, err := p.parseCallProcedureStatement(); return err },
		"graph pattern binding table": func(p *parser) error { _, err := p.parseGraphPatternBindingTable(); return err },
		"primitive result statement":  func(p *parser) error { _, err := p.parsePrimitiveResultStatement(); return err },
		"select statement":            func(p *parser) error { _, err := p.parseSelectStatement(); return err },
		"use graph clause":            func(p *parser) error { _, err := p.parseUseGraphClause(); return err },
	})
}

func TestParseAtSchemaClause(t *testing.T) {
	testProduction(t, (*parser).parseAtSchemaClause, []productionCase{
		{name: "not at", src: "IN /s", err: `1:1: syntax error: found "IN", expected AT`},
	})
}
