package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area VEXP, bead gqlc-ie2fj.6.10.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area VEXP owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area VEXP writes it;
// area VEXP replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseAggregatingValueExpression parses an <aggregating value expression>.
// Areas QLIN and QRES call it.
func (p *parser) parseAggregatingValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("aggregating value expression")
}

// parseBindingTableReferenceValueExpression parses a <binding table reference
// value expression>. Areas BNUM and QLIN call it.
func (p *parser) parseBindingTableReferenceValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("binding table reference value expression")
}

// parseCommonValueExpression parses a <common value expression>. Area PRED
// calls it.
func (p *parser) parseCommonValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("common value expression")
}

// parseEdgeReferenceValueExpression parses an <edge reference value
// expression>. Area AGGL calls it.
func (p *parser) parseEdgeReferenceValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("edge reference value expression")
}

// parseNodeReferenceValueExpression parses a <node reference value expression>.
// Area AGGL calls it.
func (p *parser) parseNodeReferenceValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("node reference value expression")
}

// parseNonNegativeIntegerSpecification parses a <non-negative integer
// specification>. Areas PAT and QLIN call it.
func (p *parser) parseNonNegativeIntegerSpecification() (ast.NonNegativeIntegerSpecification, error) {
	return nil, p.unimplemented("non-negative integer specification")
}

// parseNonParenthesizedValueExpressionPrimary parses a <non-parenthesized value
// expression primary>. Area BNUM calls it.
func (p *parser) parseNonParenthesizedValueExpressionPrimary() (ast.ValueExpression, error) {
	return nil, p.unimplemented("non-parenthesized value expression primary")
}

// parseNonParenthesizedValueExpressionPrimarySpecialCase parses a
// <non-parenthesized value expression primary special case>. Area PROC calls
// it.
func (p *parser) parseNonParenthesizedValueExpressionPrimarySpecialCase() (ast.NonParenthesizedValueExpressionPrimarySpecialCase, error) {
	return nil, p.unimplemented("non-parenthesized value expression primary special case")
}

// parseParenthesizedValueExpression parses a <parenthesized value expression>.
// Area PROC calls it.
func (p *parser) parseParenthesizedValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("parenthesized value expression")
}

// parseRecordExpression parses a <record expression>. Areas AGGL and BNUM call
// it.
func (p *parser) parseRecordExpression() (*ast.RecordExpression, error) {
	return nil, p.unimplemented("record expression")
}

// parseValueExpression parses a <value expression>. Areas AGGL, DML, PAT, PROC,
// QLIN and QRES call it.
func (p *parser) parseValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("value expression")
}

// parseValueExpressionPrimary parses a <value expression primary>. Areas AGGL,
// BNUM, PRED, PROC, STR and TEMP call it.
func (p *parser) parseValueExpressionPrimary() (ast.ValueExpression, error) {
	return nil, p.unimplemented("value expression primary")
}
