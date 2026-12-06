package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PROC, bead gqlc-ie2fj.6.2.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area PROC owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area PROC writes it;
// area PROC replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// The foundation wrote the productions below so that ParseProgram reads the
// statement sequence the schema parser reads today, in ISO's shape. Area PROC
// owns them from here.

// atProcedureSpecification reports whether the current token opens a
// <procedure specification>, which is a <procedure body>: an <at schema
// clause>, a <binding variable definition block>, or a statement.
func (p *parser) atProcedureSpecification() bool {
	return p.atKeyword("AT") || p.atBindingVariableDefinition() || p.statementStart() != ""
}

// atBindingVariableDefinition reports whether the current token opens a
// <binding variable definition>: GRAPH, PROPERTY GRAPH, TABLE, BINDING TABLE
// or VALUE.
func (p *parser) atBindingVariableDefinition() bool {
	for _, kw := range []string{"GRAPH", "PROPERTY", "TABLE", "BINDING", "VALUE"} {
		if p.atKeyword(kw) {
			return true
		}
	}
	return false
}

// parseProcedureSpecification parses a <procedure specification>. Its three
// alternatives are each a <procedure body>, told apart by what the body
// contains (ast.ProcedureSpecification).
func (p *parser) parseProcedureSpecification() (*ast.ProcedureSpecification, error) {
	pos := p.pos()
	body, err := p.parseProcedureBody()
	if err != nil {
		return nil, err
	}
	return &ast.ProcedureSpecification{Pos: pos, Body: body}, nil
}

// parseProcedureBody parses a <procedure body>: an optional <at schema clause>,
// then a <binding variable definition block>, which is not written, then a
// statement block.
func (p *parser) parseProcedureBody() (*ast.ProcedureBody, error) {
	body := &ast.ProcedureBody{Pos: p.pos()}
	if p.atKeyword("AT") {
		at, err := p.parseAtSchemaClause()
		if err != nil {
			return nil, err
		}
		body.AtSchema = at
	}
	if p.atBindingVariableDefinition() {
		return nil, p.unimplemented("binding variable definition block")
	}
	block, err := p.parseStatementBlock()
	if err != nil {
		return nil, err
	}
	body.Statements = block
	return body, nil
}

// parseStatementBlock parses a <statement block>: a statement, then any number
// of <next statement>s.
func (p *parser) parseStatementBlock() (*ast.StatementBlock, error) {
	block := &ast.StatementBlock{Pos: p.pos()}
	first, err := p.parseStatement()
	if err != nil {
		return nil, err
	}
	block.First = first
	for p.atKeyword("NEXT") {
		next, err := p.parseNextStatement()
		if err != nil {
			return nil, err
		}
		block.Next = append(block.Next, next)
	}
	return block, nil
}

// parseNextStatement parses a <next statement>: NEXT, an optional <yield
// clause>, and a statement.
func (p *parser) parseNextStatement() (*ast.NextStatement, error) {
	t, err := p.expectKeyword("NEXT")
	if err != nil {
		return nil, err
	}
	next := &ast.NextStatement{Pos: t.pos}
	if p.atKeyword("YIELD") {
		if next.Yield, err = p.parseYieldClause(); err != nil {
			return nil, err
		}
	}
	if next.Statement, err = p.parseStatement(); err != nil {
		return nil, err
	}
	return next, nil
}

// Statement openers that are not catalog-modifying. A statement that opens with
// one of dataModifyingOpeners can only be a <linear data-modifying statement>.
// One that opens with one of queryOpeners may be a <composite query
// statement> or, when a data-modifying statement follows the data-accessing
// ones it opens with, a <linear data-modifying statement>; until area QLIN and
// area DML settle that between them, it goes to QLIN.
var (
	dataModifyingOpeners = []string{"INSERT", "SET", "REMOVE", "DELETE", "DETACH", "NODETACH"}
	queryOpeners         = []string{
		"MATCH", "OPTIONAL", "LET", "FOR", "FILTER", "ORDER", "LIMIT", "OFFSET", "SKIP",
		"RETURN", "SELECT", "FINISH", "USE",
	}
)

// statementStart returns the alternative of <statement> that opens at the
// current token, or "" when none does. CALL opens a <call procedure statement>
// that may stand in any of the three alternatives, depending on what the
// procedure does, not on how it is spelled; until area PROC settles that, it
// goes to the catalog-modifying one.
func (p *parser) statementStart() string {
	switch {
	case p.atKeyword("CREATE"), p.atKeyword("DROP"), p.atKeyword("CALL"),
		p.atKeyword("OPTIONAL") && p.peekKeyword(1, "CALL"):
		return "linear catalog-modifying statement"
	}
	for _, kw := range dataModifyingOpeners {
		if p.atKeyword(kw) {
			return "linear data-modifying statement"
		}
	}
	for _, kw := range queryOpeners {
		if p.atKeyword(kw) {
			return "composite query statement"
		}
	}
	return ""
}

// parseStatement parses a <statement>, handing each alternative to the area
// that owns it.
func (p *parser) parseStatement() (ast.Statement, error) {
	switch p.statementStart() {
	case "linear catalog-modifying statement":
		return widen[ast.Statement](p.parseLinearCatalogModifyingStatement())
	case "linear data-modifying statement":
		return widen[ast.Statement](p.parseLinearDataModifyingStatement())
	case "composite query statement":
		return widen[ast.Statement](p.parseCompositeQueryStatement())
	}
	return nil, p.unexpected(production("statement"))
}

// parseBindingTableExpression parses a <binding table expression>. Area VEXP
// calls it.
func (p *parser) parseBindingTableExpression() (ast.BindingTableExpression, error) {
	return nil, p.unimplemented("binding table expression")
}

// parseCurrentGraph parses a <current graph>. Area STMT calls it.
func (p *parser) parseCurrentGraph() (*ast.CurrentGraph, error) {
	return nil, p.unimplemented("current graph")
}

// parseNestedDataModifyingProcedureSpecification parses a <nested
// data-modifying procedure specification>. Area DML calls it.
func (p *parser) parseNestedDataModifyingProcedureSpecification() (*ast.NestedDataModifyingProcedureSpecification, error) {
	return nil, p.unimplemented("nested data-modifying procedure specification")
}

// parseNestedProcedureSpecification parses a <nested procedure specification>.
// Area QRES calls it.
func (p *parser) parseNestedProcedureSpecification() (*ast.NestedProcedureSpecification, error) {
	return nil, p.unimplemented("nested procedure specification")
}

// parseNestedQuerySpecification parses a <nested query specification>. Areas
// PRED, QLIN, QRES and VEXP call it.
func (p *parser) parseNestedQuerySpecification() (*ast.NestedQuerySpecification, error) {
	return nil, p.unimplemented("nested query specification")
}

// parseObjectExpressionPrimary parses an <object expression primary>. Area STMT
// calls it.
func (p *parser) parseObjectExpressionPrimary() (ast.ObjectExpressionPrimary, error) {
	return nil, p.unimplemented("object expression primary")
}

// parseOptTypedBindingTableInitializer parses an <opt typed binding table
// initializer>. Area PROG calls it.
func (p *parser) parseOptTypedBindingTableInitializer() (*ast.OptTypedBindingTableInitializer, error) {
	return nil, p.unimplemented("opt typed binding table initializer")
}

// parseOptTypedGraphInitializer parses an <opt typed graph initializer>. Area
// PROG calls it.
func (p *parser) parseOptTypedGraphInitializer() (*ast.OptTypedGraphInitializer, error) {
	return nil, p.unimplemented("opt typed graph initializer")
}

// parseOptTypedValueInitializer parses an <opt typed value initializer>. Area
// PROG calls it.
func (p *parser) parseOptTypedValueInitializer() (*ast.OptTypedValueInitializer, error) {
	return nil, p.unimplemented("opt typed value initializer")
}

// parseValueVariableDefinition parses a <value variable definition>. Area QLIN
// calls it.
func (p *parser) parseValueVariableDefinition() (*ast.ValueVariableDefinition, error) {
	return nil, p.unimplemented("value variable definition")
}
