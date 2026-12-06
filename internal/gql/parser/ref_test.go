package parser

import "testing"

// Area REF's tests, and its registration with the ISO production gate
// (gate_test.go). Area REF owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "REF", bead: "gqlc-ie2fj.2.3", files: []string{"ref.go"}, absentRatchet: 12})
}

// TestREFStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area REF deletes a
// row as it writes the production.
func TestREFStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"absolute directory path":           func(p *parser) error { _, err := p.parseAbsoluteDirectoryPath(); return err },
		"catalog object parent reference":   func(p *parser) error { _, err := p.parseCatalogObjectParentReference(); return err },
		"external object reference":         func(p *parser) error { _, err := p.parseExternalObjectReference(); return err },
		"graph type reference":              func(p *parser) error { _, err := p.parseGraphTypeReference(); return err },
		"reference parameter specification": func(p *parser) error { _, err := p.parseReferenceParameterSpecification(); return err },
		"schema reference":                  func(p *parser) error { _, err := p.parseSchemaReference(); return err },
	})
}
