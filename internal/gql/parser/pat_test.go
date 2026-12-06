package parser

import "testing"

// Area PAT's tests, and its registration with the ISO production gate
// (gate_test.go). Area PAT owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "PAT", bead: "gqlc-ie2fj.6.7", files: []string{"pat.go"}, absentRatchet: 57})
}

// TestPATStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area PAT deletes a
// row as it writes the production.
func TestPATStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"element property specification": func(p *parser) error { _, err := p.parseElementPropertySpecification(); return err },
		"element variable declaration":   func(p *parser) error { _, err := p.parseElementVariableDeclaration(); return err },
		"graph pattern":                  func(p *parser) error { _, err := p.parseGraphPattern(); return err },
		"property key value pair list":   func(p *parser) error { _, err := p.parsePropertyKeyValuePairList(); return err },
	})
}
