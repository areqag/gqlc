package parser

import "testing"

// Area LBLQ's tests, and its registration with the ISO production gate
// (gate_test.go). Area LBLQ owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "LBLQ", bead: "gqlc-ie2fj.6.8", files: []string{"lblq.go"}, absentRatchet: 46})
}

// TestLBLQStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area LBLQ deletes a
// row as it writes the production.
func TestLBLQStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"element variable reference":         func(p *parser) error { _, err := p.parseElementVariableReference(); return err },
		"graph pattern quantifier":           func(p *parser) error { _, err := p.parseGraphPatternQuantifier(); return err },
		"label expression":                   func(p *parser) error { _, err := p.parseLabelExpression(); return err },
		"path variable reference":            func(p *parser) error { _, err := p.parsePathVariableReference(); return err },
		"simplified path pattern expression": func(p *parser) error { _, err := p.parseSimplifiedPathPatternExpression(); return err },
	})
}
