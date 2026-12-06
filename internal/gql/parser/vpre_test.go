package parser

import "testing"

// Area VPRE's tests, and its registration with the ISO production gate
// (gate_test.go). Area VPRE owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "VPRE", bead: "gqlc-ie2fj.2.7", files: []string{"vpre.go"}, absentRatchet: 31})
}

// TestVPREStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area VPRE deletes a
// row as it writes the production.
func TestVPREStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"max length":                  func(p *parser) error { _, err := p.parseMaxLength(); return err },
		"not null":                    func(p *parser) error { _, err := p.parseNotNull(); return err },
		"temporal duration qualifier": func(p *parser) error { _, err := p.parseTemporalDurationQualifier(); return err },
		"value type":                  func(p *parser) error { _, err := p.parseValueType(); return err },
	})
}
