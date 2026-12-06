package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PRED, bead gqlc-ie2fj.6.9.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area PRED owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area PRED writes it;
// area PRED replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseComparisonPredicatePart2 parses a <comparison predicate part 2>. Area
// VEXP calls it.
func (p *parser) parseComparisonPredicatePart2() (*ast.ComparisonPredicatePart2, error) {
	return nil, p.unimplemented("comparison predicate part 2")
}

// parseDestinationPredicatePart2 parses a <destination predicate part 2>. Area
// VEXP calls it.
func (p *parser) parseDestinationPredicatePart2() (*ast.DestinationPredicatePart2, error) {
	return nil, p.unimplemented("destination predicate part 2")
}

// parseDirectedPredicatePart2 parses a <directed predicate part 2>. Area VEXP
// calls it.
func (p *parser) parseDirectedPredicatePart2() (*ast.DirectedPredicatePart2, error) {
	return nil, p.unimplemented("directed predicate part 2")
}

// parseLabeledPredicatePart2 parses a <labeled predicate part 2>. Area VEXP
// calls it.
func (p *parser) parseLabeledPredicatePart2() (*ast.LabeledPredicatePart2, error) {
	return nil, p.unimplemented("labeled predicate part 2")
}

// parseNormalizedPredicatePart2 parses a <normalized predicate part 2>. Area
// VEXP calls it.
func (p *parser) parseNormalizedPredicatePart2() (*ast.NormalizedPredicatePart2, error) {
	return nil, p.unimplemented("normalized predicate part 2")
}

// parseNullPredicatePart2 parses a <null predicate part 2>. Area VEXP calls it.
func (p *parser) parseNullPredicatePart2() (*ast.NullPredicatePart2, error) {
	return nil, p.unimplemented("null predicate part 2")
}

// parsePredicate parses a <predicate>. Area BNUM calls it.
func (p *parser) parsePredicate() (ast.ValueExpression, error) {
	return nil, p.unimplemented("predicate")
}

// parseSearchCondition parses a <search condition>. Areas PAT, QLIN, QRES and
// VEXP call it.
func (p *parser) parseSearchCondition() (ast.ValueExpression, error) {
	return nil, p.unimplemented("search condition")
}

// parseSourcePredicatePart2 parses a <source predicate part 2>. Area VEXP calls
// it.
func (p *parser) parseSourcePredicatePart2() (*ast.SourcePredicatePart2, error) {
	return nil, p.unimplemented("source predicate part 2")
}

// parseValueTypePredicatePart2 parses a <value type predicate part 2>. Area
// VEXP calls it.
func (p *parser) parseValueTypePredicatePart2() (*ast.ValueTypePredicatePart2, error) {
	return nil, p.unimplemented("value type predicate part 2")
}
