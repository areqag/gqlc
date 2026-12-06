package parser

import "testing"

// Area BNUM's tests, and its registration with the ISO production gate
// (gate_test.go). Area BNUM owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "BNUM", bead: "gqlc-ie2fj.6.12", files: []string{"bnum.go"}, absentRatchet: 37})
}

// TestBNUMStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area BNUM deletes a
// row as it writes the production.
func TestBNUMStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"boolean predicand":        func(p *parser) error { _, err := p.parseBooleanPredicand(); return err },
		"boolean value expression": func(p *parser) error { _, err := p.parseBooleanValueExpression(); return err },
		"factor":                   func(p *parser) error { _, err := p.parseFactor(); return err },
		"numeric value expression": func(p *parser) error { _, err := p.parseNumericValueExpression(); return err },
		"term":                     func(p *parser) error { _, err := p.parseTerm(); return err },
	})
}
