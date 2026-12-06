package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area QRES, bead gqlc-ie2fj.6.6.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area QRES owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area QRES writes it;
// area QRES replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseAtSchemaClause parses an <at schema clause>: AT and a schema reference.
// The foundation wrote it for the program; area QRES owns it from here.
func (p *parser) parseAtSchemaClause() (*ast.AtSchemaClause, error) {
	t, err := p.expectKeyword("AT")
	if err != nil {
		return nil, err
	}
	ref, err := p.parseSchemaReference()
	if err != nil {
		return nil, err
	}
	return &ast.AtSchemaClause{Pos: t.pos, Schema: ref}, nil
}

// parseCallProcedureStatement parses a <call procedure statement>. Areas CAT,
// DML and QLIN call it.
func (p *parser) parseCallProcedureStatement() (*ast.CallProcedureStatement, error) {
	return nil, p.unimplemented("call procedure statement")
}

// parseGraphPatternBindingTable parses a <graph pattern binding table>. Area
// QLIN calls it.
func (p *parser) parseGraphPatternBindingTable() (*ast.GraphPatternBindingTable, error) {
	return nil, p.unimplemented("graph pattern binding table")
}

// parsePrimitiveResultStatement parses a <primitive result statement>. Areas
// DML and QLIN call it.
func (p *parser) parsePrimitiveResultStatement() (ast.PrimitiveResultStatement, error) {
	return nil, p.unimplemented("primitive result statement")
}

// parseSelectStatement parses a <select statement>. Area QLIN calls it.
func (p *parser) parseSelectStatement() (*ast.SelectStatement, error) {
	return nil, p.unimplemented("select statement")
}

// parseUseGraphClause parses an <use graph clause>. Areas DML and QLIN call it.
func (p *parser) parseUseGraphClause() (*ast.UseGraphClause, error) {
	return nil, p.unimplemented("use graph clause")
}
