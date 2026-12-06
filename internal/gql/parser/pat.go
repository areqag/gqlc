package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PAT, bead gqlc-ie2fj.6.7.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area PAT owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area PAT writes it;
// area PAT replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseElementPropertySpecification parses an <element property specification>.
// Area DML calls it.
func (p *parser) parseElementPropertySpecification() (*ast.ElementPropertySpecification, error) {
	return nil, p.unimplemented("element property specification")
}

// parseElementVariableDeclaration parses an <element variable declaration>.
// Area DML calls it.
func (p *parser) parseElementVariableDeclaration() (*ast.ElementVariableDeclaration, error) {
	return nil, p.unimplemented("element variable declaration")
}

// parseGraphPattern parses a <graph pattern>. Areas PRED and QRES call it.
func (p *parser) parseGraphPattern() (*ast.GraphPattern, error) {
	return nil, p.unimplemented("graph pattern")
}

// parsePropertyKeyValuePairList parses a <property key value pair list>. Area
// DML calls it.
func (p *parser) parsePropertyKeyValuePairList() (*ast.PropertyKeyValuePairList, error) {
	return nil, p.unimplemented("property key value pair list")
}
