package parser

import "testing"

// Area VCON's tests, and its registration with the ISO production gate
// (gate_test.go). Area VCON owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "VCON", bead: "gqlc-ie2fj.2.8", files: []string{"vcon.go"}, absentRatchet: 27})
}

// TestVCONStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area VCON deletes a
// row as it writes the production.
func TestVCONStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"binding table reference value type": func(p *parser) error { _, err := p.parseBindingTableReferenceValueType(); return err },
		"constructed value type":             func(p *parser) error { _, err := p.parseConstructedValueType(); return err },
		"dynamic union type":                 func(p *parser) error { _, err := p.parseDynamicUnionType(); return err },
		"graph reference value type":         func(p *parser) error { _, err := p.parseGraphReferenceValueType(); return err },
		"list value type name":               func(p *parser) error { _, err := p.parseListValueTypeName(); return err },
		"reference value type":               func(p *parser) error { _, err := p.parseReferenceValueType(); return err },
	})
}
