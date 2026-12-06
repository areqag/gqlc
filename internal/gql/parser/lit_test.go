package parser

import "testing"

// Area LIT's tests, and its registration with the ISO production gate
// (gate_test.go). Area LIT owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "LIT", bead: "gqlc-ie2fj.6.15", files: []string{"lit.go"}, absentRatchet: 61})
}

// TestLITStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area LIT deletes a
// row as it writes the production.
func TestLITStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"date string":      func(p *parser) error { _, err := p.parseDateString(); return err },
		"datetime string":  func(p *parser) error { _, err := p.parseDatetimeString(); return err },
		"duration string":  func(p *parser) error { _, err := p.parseDurationString(); return err },
		"literal":          func(p *parser) error { _, err := p.parseLiteral(); return err },
		"null literal":     func(p *parser) error { _, err := p.parseNullLiteral(); return err },
		"sign":             func(p *parser) error { _, err := p.parseSign(); return err },
		"time string":      func(p *parser) error { _, err := p.parseTimeString(); return err },
		"time zone string": func(p *parser) error { _, err := p.parseTimeZoneString(); return err },
		"unsigned literal": func(p *parser) error { _, err := p.parseUnsignedLiteral(); return err },
	})
}
