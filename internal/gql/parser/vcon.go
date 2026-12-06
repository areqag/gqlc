package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area VCON, bead gqlc-ie2fj.2.8.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area VCON owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area VCON writes it;
// area VCON replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseBindingTableReferenceValueType parses a <binding table reference value
// type>. Area PROC calls it.
func (p *parser) parseBindingTableReferenceValueType() (*ast.BindingTableReferenceValueType, error) {
	return nil, p.unimplemented("binding table reference value type")
}

// parseConstructedValueType parses a <constructed value type>. Area VPRE calls
// it.
func (p *parser) parseConstructedValueType() (ast.ConstructedValueType, error) {
	return nil, p.unimplemented("constructed value type")
}

// parseDynamicUnionType parses a <dynamic union type>. Area VPRE calls it.
func (p *parser) parseDynamicUnionType() (ast.DynamicUnionType, error) {
	return nil, p.unimplemented("dynamic union type")
}

// parseGraphReferenceValueType parses a <graph reference value type>. Area PROC
// calls it.
func (p *parser) parseGraphReferenceValueType() (ast.GraphReferenceValueType, error) {
	return nil, p.unimplemented("graph reference value type")
}

// parseListValueTypeName parses a <list value type name>. Area AGGL calls it.
func (p *parser) parseListValueTypeName() (*ast.ListValueTypeName, error) {
	return nil, p.unimplemented("list value type name")
}

// parseReferenceValueType parses a <reference value type>. Area VPRE calls it.
func (p *parser) parseReferenceValueType() (ast.ReferenceValueType, error) {
	return nil, p.unimplemented("reference value type")
}
