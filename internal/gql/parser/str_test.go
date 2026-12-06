package parser

import "testing"

// Area STR's tests, and its registration with the ISO production gate
// (gate_test.go). Area STR owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "STR", bead: "gqlc-ie2fj.6.13", files: []string{"str.go"}, absentRatchet: 26})
}

// TestSTRStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area STR deletes a
// row as it writes the production.
func TestSTRStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"byte string value expression":      func(p *parser) error { _, err := p.parseByteStringValueExpression(); return err },
		"character string value expression": func(p *parser) error { _, err := p.parseCharacterStringValueExpression(); return err },
		"normal form":                       func(p *parser) error { _, err := p.parseNormalForm(); return err },
		"string value expression":           func(p *parser) error { _, err := p.parseStringValueExpression(); return err },
	})
}
