package parser

import "testing"

// Area PRED's tests, and its registration with the ISO production gate
// (gate_test.go). Area PRED owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "PRED", bead: "gqlc-ie2fj.6.9", files: []string{"pred.go"}, absentRatchet: 26})
}

// TestPREDStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area PRED deletes a
// row as it writes the production.
func TestPREDStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"comparison predicate part 2":  func(p *parser) error { _, err := p.parseComparisonPredicatePart2(); return err },
		"destination predicate part 2": func(p *parser) error { _, err := p.parseDestinationPredicatePart2(); return err },
		"directed predicate part 2":    func(p *parser) error { _, err := p.parseDirectedPredicatePart2(); return err },
		"labeled predicate part 2":     func(p *parser) error { _, err := p.parseLabeledPredicatePart2(); return err },
		"normalized predicate part 2":  func(p *parser) error { _, err := p.parseNormalizedPredicatePart2(); return err },
		"null predicate part 2":        func(p *parser) error { _, err := p.parseNullPredicatePart2(); return err },
		"predicate":                    func(p *parser) error { _, err := p.parsePredicate(); return err },
		"search condition":             func(p *parser) error { _, err := p.parseSearchCondition(); return err },
		"source predicate part 2":      func(p *parser) error { _, err := p.parseSourcePredicatePart2(); return err },
		"value type predicate part 2":  func(p *parser) error { _, err := p.parseValueTypePredicatePart2(); return err },
	})
}
