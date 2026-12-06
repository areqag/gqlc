package parser

import "testing"

// Area VEXP's tests, and its registration with the ISO production gate
// (gate_test.go). Area VEXP owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "VEXP", bead: "gqlc-ie2fj.6.10", files: []string{"vexp.go"}, absentRatchet: 36})
}

// TestVEXPStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area VEXP deletes a
// row as it writes the production.
func TestVEXPStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"aggregating value expression":               func(p *parser) error { _, err := p.parseAggregatingValueExpression(); return err },
		"binding table reference value expression":   func(p *parser) error { _, err := p.parseBindingTableReferenceValueExpression(); return err },
		"common value expression":                    func(p *parser) error { _, err := p.parseCommonValueExpression(); return err },
		"edge reference value expression":            func(p *parser) error { _, err := p.parseEdgeReferenceValueExpression(); return err },
		"node reference value expression":            func(p *parser) error { _, err := p.parseNodeReferenceValueExpression(); return err },
		"non-negative integer specification":         func(p *parser) error { _, err := p.parseNonNegativeIntegerSpecification(); return err },
		"non-parenthesized value expression primary": func(p *parser) error { _, err := p.parseNonParenthesizedValueExpressionPrimary(); return err },
		"non-parenthesized value expression primary special case": func(p *parser) error {
			_, err := p.parseNonParenthesizedValueExpressionPrimarySpecialCase()
			return err
		},
		"parenthesized value expression": func(p *parser) error { _, err := p.parseParenthesizedValueExpression(); return err },
		"record expression":              func(p *parser) error { _, err := p.parseRecordExpression(); return err },
		"value expression":               func(p *parser) error { _, err := p.parseValueExpression(); return err },
		"value expression primary":       func(p *parser) error { _, err := p.parseValueExpressionPrimary(); return err },
	})
}
