package parser

import "testing"

// Area NODE's tests, and its registration with the ISO production gate
// (gate_test.go). Area NODE owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "NODE", bead: "gqlc-ie2fj.2.4", files: []string{"node.go"}, absentRatchet: 11})
}

// TestNODEStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area NODE deletes a
// row as it writes the production.
func TestNODEStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"node synonym":            func(p *parser) error { _, err := p.parseNodeSynonym(); return err },
		"node type filler":        func(p *parser) error { _, err := p.parseNodeTypeFiller(); return err },
		"node type specification": func(p *parser) error { _, err := p.parseNodeTypeSpecification(); return err },
	})
}
