package parser

import "testing"

// Area DML's tests, and its registration with the ISO production gate
// (gate_test.go). Area DML owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "DML", bead: "gqlc-ie2fj.6.4", files: []string{"dml.go"}, absentRatchet: 36})
}

// TestDMLStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area DML deletes a
// row as it writes the production.
func TestDMLStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"linear data-modifying statement": func(p *parser) error { _, err := p.parseLinearDataModifyingStatement(); return err },
	})
}
