package parser

import "testing"

// Area EDGE's tests, and its registration with the ISO production gate
// (gate_test.go). Area EDGE owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "EDGE", bead: "gqlc-ie2fj.2.5", files: []string{"edge.go"}, absentRatchet: 30})
}

// TestEDGEStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area EDGE deletes a
// row as it writes the production.
func TestEDGEStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"edge synonym":            func(p *parser) error { _, err := p.parseEdgeSynonym(); return err },
		"edge type specification": func(p *parser) error { _, err := p.parseEdgeTypeSpecification(); return err },
	})
}
