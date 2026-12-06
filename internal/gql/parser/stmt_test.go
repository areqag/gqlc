package parser

import "testing"

// Area STMT's tests, and its registration with the ISO production gate
// (gate_test.go). Area STMT owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "STMT", bead: "gqlc-ie2fj.2.2", files: []string{"stmt.go"}, absentRatchet: 8})
}

// TestSTMTStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area STMT deletes a
// row as it writes the production.
func TestSTMTStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"catalog graph type parent and name": func(p *parser) error { _, err := p.parseCatalogGraphTypeParentAndName(); return err },
		"create graph type statement":        func(p *parser) error { _, err := p.parseCreateGraphTypeStatement(); return err },
		"drop graph type statement":          func(p *parser) error { _, err := p.parseDropGraphTypeStatement(); return err },
		"graph expression":                   func(p *parser) error { _, err := p.parseGraphExpression(); return err },
		"graph type like graph":              func(p *parser) error { _, err := p.parseGraphTypeLikeGraph(); return err },
		"typed":                              func(p *parser) error { _, err := p.parseTyped(); return err },
	})
}
