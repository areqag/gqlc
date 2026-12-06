package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area LBLQ, bead gqlc-ie2fj.6.8.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area LBLQ owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area LBLQ writes it;
// area LBLQ replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseElementVariableReference parses an <element variable reference>. Areas
// AGGL, PRED, QRES and VEXP call it.
func (p *parser) parseElementVariableReference() (*ast.ElementVariableReference, error) {
	return nil, p.unimplemented("element variable reference")
}

// parseGraphPatternQuantifier parses a <graph pattern quantifier>. Area PAT
// calls it.
func (p *parser) parseGraphPatternQuantifier() (ast.GraphPatternQuantifier, error) {
	return nil, p.unimplemented("graph pattern quantifier")
}

// parseLabelExpression parses a <label expression>. Areas PAT and PRED call it.
func (p *parser) parseLabelExpression() (ast.LabelExpression, error) {
	return nil, p.unimplemented("label expression")
}

// parsePathVariableReference parses a <path variable reference>. Area QRES
// calls it.
func (p *parser) parsePathVariableReference() (*ast.PathVariableReference, error) {
	return nil, p.unimplemented("path variable reference")
}

// parseSimplifiedPathPatternExpression parses a <simplified path pattern
// expression>. Area PAT calls it.
func (p *parser) parseSimplifiedPathPatternExpression() (ast.SimplifiedPathPatternExpression, error) {
	return nil, p.unimplemented("simplified path pattern expression")
}
