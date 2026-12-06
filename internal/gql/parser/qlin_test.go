package parser

import "testing"

// Area QLIN's tests, and its registration with the ISO production gate
// (gate_test.go). Area QLIN owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "QLIN", bead: "gqlc-ie2fj.6.5", files: []string{"qlin.go"}, absentRatchet: 50})
}

// TestQLINStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area QLIN deletes a
// row as it writes the production.
func TestQLINStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"composite query statement":    func(p *parser) error { _, err := p.parseCompositeQueryStatement(); return err },
		"group by clause":              func(p *parser) error { _, err := p.parseGroupByClause(); return err },
		"let variable definition list": func(p *parser) error { _, err := p.parseLetVariableDefinitionList(); return err },
		"limit clause":                 func(p *parser) error { _, err := p.parseLimitClause(); return err },
		"match statement":              func(p *parser) error { _, err := p.parseMatchStatement(); return err },
		"match statement block":        func(p *parser) error { _, err := p.parseMatchStatementBlock(); return err },
		"offset clause":                func(p *parser) error { _, err := p.parseOffsetClause(); return err },
		"order by and page statement":  func(p *parser) error { _, err := p.parseOrderByAndPageStatement(); return err },
		"order by clause":              func(p *parser) error { _, err := p.parseOrderByClause(); return err },
		"simple query statement":       func(p *parser) error { _, err := p.parseSimpleQueryStatement(); return err },
		"where clause":                 func(p *parser) error { _, err := p.parseWhereClause(); return err },
		"yield clause":                 func(p *parser) error { _, err := p.parseYieldClause(); return err },
	})
}
