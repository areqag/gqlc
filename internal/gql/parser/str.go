package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area STR, bead gqlc-ie2fj.6.13.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area STR owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area STR writes it;
// area STR replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseByteStringValueExpression parses a <byte string value expression>. Area
// BNUM calls it.
func (p *parser) parseByteStringValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("byte string value expression")
}

// parseCharacterStringValueExpression parses a <character string value
// expression>. Area BNUM calls it.
func (p *parser) parseCharacterStringValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("character string value expression")
}

// parseNormalForm parses a <normal form>. Area PRED calls it.
func (p *parser) parseNormalForm() (*ast.NormalForm, error) {
	return nil, p.unimplemented("normal form")
}

// parseStringValueExpression parses a <string value expression>. Areas PRED and
// VEXP call it.
func (p *parser) parseStringValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("string value expression")
}
