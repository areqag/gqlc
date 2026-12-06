package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area QLIN, bead gqlc-ie2fj.6.5.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area QLIN owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area QLIN writes it;
// area QLIN replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseCompositeQueryStatement parses a <composite query statement>. Area PROC
// calls it.
func (p *parser) parseCompositeQueryStatement() (*ast.CompositeQueryStatement, error) {
	return nil, p.unimplemented("composite query statement")
}

// parseGroupByClause parses a <group by clause>. Area QRES calls it.
func (p *parser) parseGroupByClause() (*ast.GroupByClause, error) {
	return nil, p.unimplemented("group by clause")
}

// parseLetVariableDefinitionList parses a <let variable definition list>. Area
// VEXP calls it.
func (p *parser) parseLetVariableDefinitionList() (*ast.LetVariableDefinitionList, error) {
	return nil, p.unimplemented("let variable definition list")
}

// parseLimitClause parses a <limit clause>. Area QRES calls it.
func (p *parser) parseLimitClause() (*ast.LimitClause, error) {
	return nil, p.unimplemented("limit clause")
}

// parseMatchStatement parses a <match statement>. Area QRES calls it.
func (p *parser) parseMatchStatement() (ast.MatchStatement, error) {
	return nil, p.unimplemented("match statement")
}

// parseMatchStatementBlock parses a <match statement block>. Area PRED calls
// it.
func (p *parser) parseMatchStatementBlock() (*ast.MatchStatementBlock, error) {
	return nil, p.unimplemented("match statement block")
}

// parseOffsetClause parses an <offset clause>. Area QRES calls it.
func (p *parser) parseOffsetClause() (*ast.OffsetClause, error) {
	return nil, p.unimplemented("offset clause")
}

// parseOrderByAndPageStatement parses an <order by and page statement>. Area
// QRES calls it.
func (p *parser) parseOrderByAndPageStatement() (ast.OrderByAndPageStatement, error) {
	return nil, p.unimplemented("order by and page statement")
}

// parseOrderByClause parses an <order by clause>. Area QRES calls it.
func (p *parser) parseOrderByClause() (*ast.OrderByClause, error) {
	return nil, p.unimplemented("order by clause")
}

// parseSimpleQueryStatement parses a <simple query statement>. Area DML calls
// it.
func (p *parser) parseSimpleQueryStatement() (ast.SimpleQueryStatement, error) {
	return nil, p.unimplemented("simple query statement")
}

// parseWhereClause parses a <where clause>. Area QRES calls it.
func (p *parser) parseWhereClause() (*ast.WhereClause, error) {
	return nil, p.unimplemented("where clause")
}

// parseYieldClause parses a <yield clause>. Areas PROC and QRES call it.
func (p *parser) parseYieldClause() (*ast.YieldClause, error) {
	return nil, p.unimplemented("yield clause")
}
