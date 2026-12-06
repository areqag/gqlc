package parser

import "testing"

// Area LABEL's tests, and its registration with the ISO production gate
// (gate_test.go). Area LABEL owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "LABEL", bead: "gqlc-ie2fj.2.6", files: []string{"label.go"}, absentRatchet: 7})
}

// TestLABELStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area LABEL deletes a
// row as it writes the production.
func TestLABELStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"is or colon":                  func(p *parser) error { _, err := p.parseIsOrColon(); return err },
		"label set phrase":             func(p *parser) error { _, err := p.parseLabelSetPhrase(); return err },
		"label set specification":      func(p *parser) error { _, err := p.parseLabelSetSpecification(); return err },
		"property types specification": func(p *parser) error { _, err := p.parsePropertyTypesSpecification(); return err },
	})
}
