package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area BNUM, bead gqlc-ie2fj.6.12.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area BNUM owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area BNUM writes it;
// area BNUM replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseBooleanPredicand parses a <boolean predicand>. Area PRED calls it.
func (p *parser) parseBooleanPredicand() (ast.ValueExpression, error) {
	return nil, p.unimplemented("boolean predicand")
}

// parseBooleanValueExpression parses a <boolean value expression>. Areas PRED
// and VEXP call it.
func (p *parser) parseBooleanValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("boolean value expression")
}

// parseFactor parses a <factor>. Area TEMP calls it.
func (p *parser) parseFactor() (ast.ValueExpression, error) {
	return nil, p.unimplemented("factor")
}

// parseNumericValueExpression parses a <numeric value expression>. Areas AGGL,
// STR and VEXP call it.
func (p *parser) parseNumericValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("numeric value expression")
}

// parseTerm parses a <term>. Area TEMP calls it.
func (p *parser) parseTerm() (ast.ValueExpression, error) {
	return nil, p.unimplemented("term")
}
