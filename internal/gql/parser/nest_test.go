package parser

import "testing"

// Area NEST's tests, and its registration with the ISO production gate
// (gate_test.go). Area NEST owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "NEST", bead: "gqlc-ie2fj.2.2", files: []string{"nest.go"}, absentRatchet: 4})
}

// TestNESTStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area NEST deletes a
// row as it writes the production.
func TestNESTStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"nested graph type specification": func(p *parser) error { _, err := p.parseNestedGraphTypeSpecification(); return err },
	})
}
