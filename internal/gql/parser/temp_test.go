package parser

import "testing"

// Area TEMP's tests, and its registration with the ISO production gate
// (gate_test.go). Area TEMP owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "TEMP", bead: "gqlc-ie2fj.6.14", files: []string{"temp.go"}, absentRatchet: 27})
}

// TestTEMPStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area TEMP deletes a
// row as it writes the production.
func TestTEMPStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"datetime value expression": func(p *parser) error { _, err := p.parseDatetimeValueExpression(); return err },
		"duration value expression": func(p *parser) error { _, err := p.parseDurationValueExpression(); return err },
	})
}
