package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area AGGL, bead gqlc-ie2fj.6.11.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area AGGL owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area AGGL writes it;
// area AGGL replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseAggregateFunction parses an <aggregate function>. Area VEXP calls it.
func (p *parser) parseAggregateFunction() (ast.AggregateFunction, error) {
	return nil, p.unimplemented("aggregate function")
}

// parseBindingVariableReference parses a <binding variable reference>. Areas
// DML, LBLQ, QLIN, QRES and VEXP call it.
func (p *parser) parseBindingVariableReference() (*ast.BindingVariableReference, error) {
	return nil, p.unimplemented("binding variable reference")
}

// parseElementIDFunction parses an <element_id function>. Area VEXP calls it.
func (p *parser) parseElementIDFunction() (*ast.ElementIDFunction, error) {
	return nil, p.unimplemented("element_id function")
}

// parseListValueConstructor parses a <list value constructor>. Area VEXP calls
// it.
func (p *parser) parseListValueConstructor() (*ast.ListValueConstructor, error) {
	return nil, p.unimplemented("list value constructor")
}

// parseListValueConstructorByEnumeration parses a <list value constructor by
// enumeration>. Area LIT calls it.
func (p *parser) parseListValueConstructorByEnumeration() (*ast.ListValueConstructorByEnumeration, error) {
	return nil, p.unimplemented("list value constructor by enumeration")
}

// parseListValueExpression parses a <list value expression>. Areas BNUM, QLIN
// and VEXP call it.
func (p *parser) parseListValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("list value expression")
}

// parsePathValueConstructor parses a <path value constructor>. Area VEXP calls
// it.
func (p *parser) parsePathValueConstructor() (*ast.PathValueConstructor, error) {
	return nil, p.unimplemented("path value constructor")
}

// parsePathValueExpression parses a <path value expression>. Areas BNUM and
// VEXP call it.
func (p *parser) parsePathValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("path value expression")
}

// parsePropertyReference parses a <property reference>. Area VEXP calls it.
func (p *parser) parsePropertyReference() (*ast.PropertyReference, error) {
	return nil, p.unimplemented("property reference")
}

// parseRecordConstructor parses a <record constructor>. Areas LIT, TEMP and
// VEXP call it.
func (p *parser) parseRecordConstructor() (*ast.RecordConstructor, error) {
	return nil, p.unimplemented("record constructor")
}

// parseSetQuantifier parses a <set quantifier>. Areas QLIN and QRES call it.
func (p *parser) parseSetQuantifier() (*ast.SetQuantifier, error) {
	return nil, p.unimplemented("set quantifier")
}
