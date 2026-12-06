package parser

import "testing"

// Area AGGL's tests, and its registration with the ISO production gate
// (gate_test.go). Area AGGL owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "AGGL", bead: "gqlc-ie2fj.6.11", files: []string{"aggl.go"}, absentRatchet: 36})
}

// TestAGGLStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area AGGL deletes a
// row as it writes the production.
func TestAGGLStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"aggregate function":                    func(p *parser) error { _, err := p.parseAggregateFunction(); return err },
		"binding variable reference":            func(p *parser) error { _, err := p.parseBindingVariableReference(); return err },
		"element_id function":                   func(p *parser) error { _, err := p.parseElementIDFunction(); return err },
		"list value constructor":                func(p *parser) error { _, err := p.parseListValueConstructor(); return err },
		"list value constructor by enumeration": func(p *parser) error { _, err := p.parseListValueConstructorByEnumeration(); return err },
		"list value expression":                 func(p *parser) error { _, err := p.parseListValueExpression(); return err },
		"path value constructor":                func(p *parser) error { _, err := p.parsePathValueConstructor(); return err },
		"path value expression":                 func(p *parser) error { _, err := p.parsePathValueExpression(); return err },
		"property reference":                    func(p *parser) error { _, err := p.parsePropertyReference(); return err },
		"record constructor":                    func(p *parser) error { _, err := p.parseRecordConstructor(); return err },
		"set quantifier":                        func(p *parser) error { _, err := p.parseSetQuantifier(); return err },
	})
}
