package parser

import (
	"errors"
	"fmt"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PROC, bead gqlc-ie2fj.6.2: procedure specifications, the procedure
// body, binding variable definitions, statement blocks, and the binding table
// and object expressions (doc.go).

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

// rootThenBindingVariableDefinition reports whether the <schema reference> of
// an <at schema clause>, which opens with the current token, is the root
// schema alone (bd gqlc-ie2fj.5.10). ISO makes the words that open a <binding
// variable definition> non-reserved, so after a solidus such a word is either
// the <schema name> of an <absolute catalog schema reference> or the start of
// the <procedure body>'s first definition: AT / GRAPH b = g reads only as the
// root, AT /GRAPH RETURN 1 only as a schema named GRAPH.
//
// A schema name may be followed only by the procedure body, which opens with a
// binding variable definition or a statement, and every statement opener is
// reserved. So the root is read when a binding variable definition opens
// after the solidus and none opens after the word past it.
//
// Decision: where both readings parse, the schema name is read, as the path
// was read before this rule. In AT / PROPERTY GRAPH g = h, the words open a
// property graph definition after the root, and also a graph definition after
// a schema named PROPERTY; gqlc reads the latter. Pinned by
// TestAtRootSchemaThenDefinition.
func (p *parser) rootThenBindingVariableDefinition() bool {
	return p.atSymbol("/") && p.bindingVariableDefinitionAhead(1) && !p.bindingVariableDefinitionAhead(2)
}

// bindingVariableDefinitionAhead reports whether a <binding variable
// definition> opens n tokens ahead: its keywords, then a <binding variable>.
func (p *parser) bindingVariableDefinitionAhead(n int) bool {
	switch {
	case p.peekKeyword(n, "PROPERTY"):
		return p.peekKeyword(n+1, "GRAPH") && bindingVariableToken(p.peek(n+2))
	case p.peekKeyword(n, "BINDING"):
		return p.peekKeyword(n+1, "TABLE") && bindingVariableToken(p.peek(n+2))
	case p.peekKeyword(n, "GRAPH"), p.peekKeyword(n, "TABLE"), p.peekKeyword(n, "VALUE"):
		return bindingVariableToken(p.peek(n + 1))
	}
	return false
}

// bindingVariableToken reports whether t is a <binding variable>: a regular
// identifier, which is a word that is not reserved.
func bindingVariableToken(t token) bool { return t.kind == tokWord && !isReserved(t.text) }

// parseProcedureSpecification parses a <procedure specification>. Its three
// alternatives are each a <procedure body>, told apart by what the body
// contains, not by syntax, so it reads the body without choosing one
// (ast.ProcedureSpecification). Choosing is not the parser's job: it applies
// no rule ISO states outside the BNF.
func (p *parser) parseProcedureSpecification() (*ast.ProcedureSpecification, error) {
	pos := p.pos()
	body, err := p.parseProcedureBody()
	if err != nil {
		return nil, err
	}
	return &ast.ProcedureSpecification{Pos: pos, Body: body}, nil
}

// parseProcedureBody parses a <procedure body>: an optional <at schema clause>,
// an optional <binding variable definition block>, then a <statement block>.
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
		bindings, err := p.parseBindingVariableDefinitionBlock()
		if err != nil {
			return nil, err
		}
		body.Bindings = bindings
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
// ones it opens with, a <linear data-modifying statement>; parseStatement
// settles which.
var (
	dataModifyingOpeners = []string{"INSERT", "SET", "REMOVE", "DELETE", "DETACH", "NODETACH"}
	queryOpeners         = []string{
		"MATCH", "OPTIONAL", "LET", "FOR", "FILTER", "ORDER", "LIMIT", "OFFSET", "SKIP",
		"RETURN", "SELECT", "FINISH", "USE",
	}
)

// statementStart returns the alternative of <statement> that its first token
// opens on its own, or "" when none does. Area CAT reads it to tell whether
// the next statement of a linear catalog-modifying statement opens. For the
// openers that stand in more than one alternative, CALL, a left brace, and
// those a query shares with a data-modifying statement, it names the
// alternative the token suggests; parseStatement does not use it for them,
// and reads what follows instead.
func (p *parser) statementStart() string {
	switch {
	case p.atKeyword("CREATE"), p.atKeyword("DROP"), p.atKeyword("CALL"),
		p.atKeyword("OPTIONAL") && p.peekKeyword(1, "CALL"):
		return "linear catalog-modifying statement"
	case p.atSymbol("{"):
		return "composite query statement"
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
//
// Four kinds of opener stand in more than one alternative, and the token does
// not say which (bd gqlc-ie2fj.6.18, gqlc-ie2fj.6.19). Each is read once, and
// what was read, with what follows it, decides:
//
//   - A left brace opens a <nested query specification> or a <nested
//     data-modifying procedure specification>; both hold a procedure body,
//     spelled alike. The body is data-modifying when any statement of its
//     block is a linear data-modifying statement, and a query otherwise.
//   - CALL, OPTIONAL CALL, a <primitive data-modifying statement> and a
//     <simple query statement> (MATCH, OPTIONAL, LET, FOR, FILTER, ORDER,
//     LIMIT, OFFSET, SKIP) all open a <simple data-accessing statement>.
//     dataAccessingStatement reads the run of them (area DML's <simple linear
//     data-accessing statement>), then decides by its contents (accessKinds).
//     With a primitive data-modifying statement among them it is a <linear
//     data-modifying statement>. Otherwise, with RETURN or FINISH next, it is
//     a <composite query statement>, its CALLs <call query statement>s. With
//     neither, CALLs alone, perhaps followed by more catalog-modifying
//     statements, are a <linear catalog-modifying statement>, as the
//     foundation read a CALL; CALLs among query statements are a linear
//     data-modifying statement, its CALLs data-modifying; and query
//     statements alone are a composite query statement missing its result,
//     which fails where the result should open.
//   - USE opens a focused query or a focused data-modifying statement.
//     focusedStatement reads the <use graph clause>, then decides as above
//     from the brace or the statements after it. A focused query may chain
//     another USE where a data-modifying statement cannot, so USE next also
//     makes it a query; and nothing after USE is catalog-modifying, so CALLs
//     without a result are data-modifying.
//
// A CALL's procedure, not its spelling, decides which alternative ISO means;
// the tree says which reading the parser took, as area DML's atCall says.
func (p *parser) parseStatement() (ast.Statement, error) {
	switch {
	case p.atSymbol("{"):
		return p.nestedStatement()
	case p.atSimpleDataAccessing():
		return p.dataAccessingStatement()
	case p.atKeyword("USE"):
		return p.focusedStatement()
	}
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

// nestedStatement reads a statement that opens with a left brace (the
// parseStatement comment says how it decides).
func (p *parser) nestedStatement() (ast.Statement, error) {
	data, query, err := p.nestedEither()
	if err != nil {
		return nil, err
	}
	if data != nil {
		return data, nil
	}
	return widen[ast.Statement](p.compositeQueryStatementAfter(query.Pos, query))
}

// nestedEither reads a procedure body in braces and returns it as a <nested
// data-modifying procedure specification> when any statement of its block is
// a linear data-modifying statement, else as a <nested query specification>.
func (p *parser) nestedEither() (*ast.NestedDataModifyingProcedureSpecification, *ast.NestedQuerySpecification, error) {
	pos := p.pos()
	if err := p.openBracket("{"); err != nil {
		return nil, nil, err
	}
	body, err := p.parseProcedureBody()
	if err != nil {
		return nil, nil, err
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, nil, err
	}
	if modifiesData(body.Statements) {
		proc := &ast.DataModifyingProcedureSpecification{Pos: body.Pos, Body: body}
		return &ast.NestedDataModifyingProcedureSpecification{Pos: pos, Procedure: proc}, nil, nil
	}
	return nil, &ast.NestedQuerySpecification{Pos: pos, Query: &ast.QuerySpecification{Pos: body.Pos, Body: body}}, nil
}

// modifiesData reports whether any statement of block is a <linear
// data-modifying statement>.
func modifiesData(block *ast.StatementBlock) bool {
	if _, ok := block.First.(ast.LinearDataModifyingStatement); ok {
		return true
	}
	for _, next := range block.Next {
		if _, ok := next.Statement.(ast.LinearDataModifyingStatement); ok {
			return true
		}
	}
	return false
}

// accessKinds reports which kinds of statement stmts holds: a primitive
// data-modifying statement, a CALL, and a simple query statement other than a
// CALL.
func accessKinds(stmts *ast.SimpleLinearDataAccessingStatement) (primitive, calls, queries bool) {
	for _, s := range stmts.Statements {
		switch s.(type) {
		case *ast.CallDataModifyingProcedureStatement:
			calls = true
		case ast.SimpleQueryStatement:
			queries = true
		default:
			primitive = true
		}
	}
	return primitive, calls, queries
}

// dataAccessingStatement reads a statement that opens with a <simple
// data-accessing statement> (the parseStatement comment says how it decides).
func (p *parser) dataAccessingStatement() (ast.Statement, error) {
	stmts, err := p.parseSimpleLinearDataAccessingStatement()
	if err != nil {
		return nil, err
	}
	primitive, calls, queries := accessKinds(stmts)
	switch {
	case primitive:
		return widen[ast.Statement](p.ambientLinearDataModifyingBodyAfter(stmts))
	case p.atPrimitiveResultStatement() || !calls:
		primary, err := p.ambientLinearQueryAfter(stmts.Pos, asSimpleLinearQuery(stmts))
		if err != nil {
			return nil, err
		}
		return widen[ast.Statement](p.compositeQueryStatementAfter(stmts.Pos, primary))
	case !queries:
		return widen[ast.Statement](p.catalogModifyingAfter(stmts))
	}
	return widen[ast.Statement](p.ambientLinearDataModifyingBodyAfter(stmts))
}

// focusedStatement reads a statement that opens with USE (the parseStatement
// comment says how it decides).
func (p *parser) focusedStatement() (ast.Statement, error) {
	pos := p.pos()
	use, err := p.parseUseGraphClause()
	if err != nil {
		return nil, err
	}
	switch {
	case p.atSymbol("{"):
		data, query, err := p.nestedEither()
		if err != nil {
			return nil, err
		}
		if data != nil {
			return &ast.FocusedNestedDataModifyingProcedureSpecification{Pos: pos, UseGraph: use, Procedure: data}, nil
		}
		focused := &ast.FocusedNestedQuerySpecification{Pos: pos, UseGraph: use, Query: query}
		return widen[ast.Statement](p.compositeQueryStatementAfter(pos, focused))
	case p.atSimpleDataAccessing():
		return p.focusedAccessingAfter(pos, use)
	}
	primary, err := p.focusedLinearQueryAfterUse(pos, use)
	if err != nil {
		return nil, err
	}
	return widen[ast.Statement](p.compositeQueryStatementAfter(pos, primary))
}

// focusedAccessingAfter finishes a statement at pos whose <use graph clause>
// has been read and is followed by a <simple data-accessing statement>.
func (p *parser) focusedAccessingAfter(pos ast.Pos, use *ast.UseGraphClause) (ast.Statement, error) {
	stmts, err := p.parseSimpleLinearDataAccessingStatement()
	if err != nil {
		return nil, err
	}
	primitive, calls, _ := accessKinds(stmts)
	if primitive || calls && !p.atPrimitiveResultStatement() && !p.atKeyword("USE") {
		return widen[ast.Statement](p.focusedBodyAfterStatements(pos, use, stmts))
	}
	primary, err := p.focusedPartsAfter(pos, use, asSimpleLinearQuery(stmts))
	if err != nil {
		return nil, err
	}
	return widen[ast.Statement](p.compositeQueryStatementAfter(pos, primary))
}

// asSimpleLinearQuery returns stmts, which hold no primitive data-modifying
// statement, as a <simple linear query statement>: each CALL among them is a
// <call query statement>.
func asSimpleLinearQuery(stmts *ast.SimpleLinearDataAccessingStatement) *ast.SimpleLinearQueryStatement {
	simple := &ast.SimpleLinearQueryStatement{Pos: stmts.Pos}
	for _, s := range stmts.Statements {
		switch s := s.(type) {
		case *ast.CallDataModifyingProcedureStatement:
			simple.Statements = append(simple.Statements, &ast.CallQueryStatement{Pos: s.Pos, Call: s.Call})
		case ast.SimpleQueryStatement:
			simple.Statements = append(simple.Statements, s)
		default:
			panic(fmt.Sprintf("parser: asSimpleLinearQuery given a %T, which its callers rule out", s))
		}
	}
	return simple
}

// catalogModifyingAfter finishes a <linear catalog-modifying statement> whose
// first statements were read as stmts, which are all CALLs; each is a <call
// catalog-modifying procedure statement>.
func (p *parser) catalogModifyingAfter(stmts *ast.SimpleLinearDataAccessingStatement) (*ast.LinearCatalogModifyingStatement, error) {
	stmt := &ast.LinearCatalogModifyingStatement{Pos: stmts.Pos}
	for _, s := range stmts.Statements {
		call, ok := s.(*ast.CallDataModifyingProcedureStatement)
		if !ok {
			panic(fmt.Sprintf("parser: catalogModifyingAfter given a %T, which its callers rule out", s))
		}
		stmt.Statements = append(stmt.Statements, &ast.CallCatalogModifyingProcedureStatement{Pos: call.Pos, Call: call.Call})
	}
	for p.statementStart() == "linear catalog-modifying statement" {
		simple, err := p.parseSimpleCatalogModifyingStatement()
		if err != nil {
			return nil, err
		}
		stmt.Statements = append(stmt.Statements, simple)
	}
	return stmt, nil
}

// parseCatalogModifyingProcedureSpecification parses a <catalog-modifying
// procedure specification>, which is a <procedure body>.
func (p *parser) parseCatalogModifyingProcedureSpecification() (*ast.CatalogModifyingProcedureSpecification, error) {
	pos := p.pos()
	body, err := p.parseProcedureBody()
	if err != nil {
		return nil, err
	}
	return &ast.CatalogModifyingProcedureSpecification{Pos: pos, Body: body}, nil
}

// parseDataModifyingProcedureSpecification parses a <data-modifying procedure
// specification>, which is a <procedure body>.
func (p *parser) parseDataModifyingProcedureSpecification() (*ast.DataModifyingProcedureSpecification, error) {
	pos := p.pos()
	body, err := p.parseProcedureBody()
	if err != nil {
		return nil, err
	}
	return &ast.DataModifyingProcedureSpecification{Pos: pos, Body: body}, nil
}

// parseQuerySpecification parses a <query specification>, which is a
// <procedure body>.
func (p *parser) parseQuerySpecification() (*ast.QuerySpecification, error) {
	pos := p.pos()
	body, err := p.parseProcedureBody()
	if err != nil {
		return nil, err
	}
	return &ast.QuerySpecification{Pos: pos, Body: body}, nil
}

// parseNestedProcedureSpecification parses a <nested procedure
// specification>: a <procedure specification> in braces.
func (p *parser) parseNestedProcedureSpecification() (*ast.NestedProcedureSpecification, error) {
	pos := p.pos()
	if err := p.openBracket("{"); err != nil {
		return nil, err
	}
	proc, err := p.parseProcedureSpecification()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return &ast.NestedProcedureSpecification{Pos: pos, Procedure: proc}, nil
}

// parseNestedDataModifyingProcedureSpecification parses a <nested
// data-modifying procedure specification>: a <data-modifying procedure
// specification> in braces.
func (p *parser) parseNestedDataModifyingProcedureSpecification() (*ast.NestedDataModifyingProcedureSpecification, error) {
	pos := p.pos()
	if err := p.openBracket("{"); err != nil {
		return nil, err
	}
	proc, err := p.parseDataModifyingProcedureSpecification()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return &ast.NestedDataModifyingProcedureSpecification{Pos: pos, Procedure: proc}, nil
}

// parseNestedQuerySpecification parses a <nested query specification>: a
// <query specification> in braces.
func (p *parser) parseNestedQuerySpecification() (*ast.NestedQuerySpecification, error) {
	pos := p.pos()
	if err := p.openBracket("{"); err != nil {
		return nil, err
	}
	query, err := p.parseQuerySpecification()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return &ast.NestedQuerySpecification{Pos: pos, Query: query}, nil
}

// parseNestedBindingTableQuerySpecification parses a <nested binding table
// query specification>, which is a <nested query specification> and has its
// node.
func (p *parser) parseNestedBindingTableQuerySpecification() (*ast.NestedQuerySpecification, error) {
	return p.parseNestedQuerySpecification()
}

// parseBindingVariableDefinitionBlock parses a <binding variable definition
// block>: one or more <binding variable definition>s.
func (p *parser) parseBindingVariableDefinitionBlock() (*ast.BindingVariableDefinitionBlock, error) {
	block := &ast.BindingVariableDefinitionBlock{Pos: p.pos()}
	for {
		def, err := p.parseBindingVariableDefinition()
		if err != nil {
			return nil, err
		}
		block.Definitions = append(block.Definitions, def)
		if !p.atBindingVariableDefinition() {
			return block, nil
		}
	}
}

// parseBindingVariableDefinition parses a <binding variable definition>, told
// apart by its first keyword.
func (p *parser) parseBindingVariableDefinition() (ast.BindingVariableDefinition, error) {
	switch {
	case p.atKeyword("GRAPH"), p.atKeyword("PROPERTY"):
		return widen[ast.BindingVariableDefinition](p.parseGraphVariableDefinition())
	case p.atKeyword("TABLE"), p.atKeyword("BINDING"):
		return widen[ast.BindingVariableDefinition](p.parseBindingTableVariableDefinition())
	case p.atKeyword("VALUE"):
		return widen[ast.BindingVariableDefinition](p.parseValueVariableDefinition())
	}
	return nil, p.unexpected(production("binding variable definition"))
}

// parseGraphVariableDefinition parses a <graph variable definition>: [
// PROPERTY ] GRAPH, a <binding variable>, and an <opt typed graph
// initializer>.
func (p *parser) parseGraphVariableDefinition() (*ast.GraphVariableDefinition, error) {
	def := &ast.GraphVariableDefinition{Pos: p.pos(), Property: p.acceptKeyword("PROPERTY")}
	var err error
	if _, err = p.expectKeyword("GRAPH"); err != nil {
		return nil, err
	}
	if def.Variable, err = p.parseBindingVariable(); err != nil {
		return nil, err
	}
	if def.Initializer, err = p.parseOptTypedGraphInitializer(); err != nil {
		return nil, err
	}
	return def, nil
}

// parseOptTypedGraphInitializer parses an <opt typed graph initializer>: a
// <graph initializer>, after a <graph reference value type> when the current
// token is not =, which a <typed> may introduce.
func (p *parser) parseOptTypedGraphInitializer() (*ast.OptTypedGraphInitializer, error) {
	init := &ast.OptTypedGraphInitializer{Pos: p.pos()}
	var err error
	if !p.atSymbol("=") {
		if init.Typed, err = p.optTyped(); err != nil {
			return nil, err
		}
		if init.Type, err = p.parseGraphReferenceValueType(); err != nil {
			if init.Typed == nil {
				err = typeOrInitializer(err, init.Pos, "ANY", "PROPERTY", "GRAPH")
			}
			return nil, err
		}
	}
	if init.Initializer, err = p.parseGraphInitializer(); err != nil {
		return nil, err
	}
	return init, nil
}

// parseGraphInitializer parses a <graph initializer>: = and a <graph
// expression>.
func (p *parser) parseGraphInitializer() (*ast.GraphInitializer, error) {
	t, err := p.expectSymbol("=")
	if err != nil {
		return nil, err
	}
	init := &ast.GraphInitializer{Pos: t.pos}
	if init.Expression, err = p.parseGraphExpression(); err != nil {
		return nil, err
	}
	return init, nil
}

// parseBindingTableVariableDefinition parses a <binding table variable
// definition>: [ BINDING ] TABLE, a <binding variable>, and an <opt typed
// binding table initializer>.
func (p *parser) parseBindingTableVariableDefinition() (*ast.BindingTableVariableDefinition, error) {
	def := &ast.BindingTableVariableDefinition{Pos: p.pos(), Binding: p.acceptKeyword("BINDING")}
	var err error
	if _, err = p.expectKeyword("TABLE"); err != nil {
		return nil, err
	}
	if def.Variable, err = p.parseBindingVariable(); err != nil {
		return nil, err
	}
	if def.Initializer, err = p.parseOptTypedBindingTableInitializer(); err != nil {
		return nil, err
	}
	return def, nil
}

// parseOptTypedBindingTableInitializer parses an <opt typed binding table
// initializer>, as parseOptTypedGraphInitializer does with a <binding table
// reference value type>.
func (p *parser) parseOptTypedBindingTableInitializer() (*ast.OptTypedBindingTableInitializer, error) {
	init := &ast.OptTypedBindingTableInitializer{Pos: p.pos()}
	var err error
	if !p.atSymbol("=") {
		if init.Typed, err = p.optTyped(); err != nil {
			return nil, err
		}
		if init.Type, err = p.parseBindingTableReferenceValueType(); err != nil {
			if init.Typed == nil {
				err = typeOrInitializer(err, init.Pos, "BINDING", "TABLE")
			}
			return nil, err
		}
	}
	if init.Initializer, err = p.parseBindingTableInitializer(); err != nil {
		return nil, err
	}
	return init, nil
}

// parseBindingTableInitializer parses a <binding table initializer>: = and a
// <binding table expression>.
func (p *parser) parseBindingTableInitializer() (*ast.BindingTableInitializer, error) {
	t, err := p.expectSymbol("=")
	if err != nil {
		return nil, err
	}
	init := &ast.BindingTableInitializer{Pos: t.pos}
	if init.Expression, err = p.parseBindingTableExpression(); err != nil {
		return nil, err
	}
	return init, nil
}

// parseValueVariableDefinition parses a <value variable definition>: VALUE, a
// <binding variable>, and an <opt typed value initializer>.
func (p *parser) parseValueVariableDefinition() (*ast.ValueVariableDefinition, error) {
	t, err := p.expectKeyword("VALUE")
	if err != nil {
		return nil, err
	}
	def := &ast.ValueVariableDefinition{Pos: t.pos}
	if def.Variable, err = p.parseBindingVariable(); err != nil {
		return nil, err
	}
	if def.Initializer, err = p.parseOptTypedValueInitializer(); err != nil {
		return nil, err
	}
	return def, nil
}

// parseOptTypedValueInitializer parses an <opt typed value initializer>, as
// parseOptTypedGraphInitializer does with a <value type>.
func (p *parser) parseOptTypedValueInitializer() (*ast.OptTypedValueInitializer, error) {
	init := &ast.OptTypedValueInitializer{Pos: p.pos()}
	var err error
	if !p.atSymbol("=") {
		if init.Typed, err = p.optTyped(); err != nil {
			return nil, err
		}
		if init.Type, err = p.parseValueType(); err != nil {
			if init.Typed == nil {
				err = typeOrInitializer(err, init.Pos, production("value type"))
			}
			return nil, err
		}
	}
	if init.Initializer, err = p.parseValueInitializer(); err != nil {
		return nil, err
	}
	return init, nil
}

// parseValueInitializer parses a <value initializer>: = and a <value
// expression>.
func (p *parser) parseValueInitializer() (*ast.ValueInitializer, error) {
	t, err := p.expectSymbol("=")
	if err != nil {
		return nil, err
	}
	init := &ast.ValueInitializer{Pos: t.pos}
	if init.Expression, err = p.parseValueExpression(); err != nil {
		return nil, err
	}
	return init, nil
}

// typeOrInitializer widens err, the failure of the type of an opt typed
// initializer at start with no <typed> before it, when it fails at start: that
// token may open the initializer's = or a <typed> as well as the type, whose
// openers are typeOpeners (bd gqlc-ie2fj.6.30).
func typeOrInitializer(err error, start ast.Pos, typeOpeners ...string) error {
	var se *SyntaxError
	if errors.As(err, &se) && se.Err == nil && se.Pos == start {
		se.Expected = append([]string{quoteSymbol("="), quoteSymbol("::"), "TYPED"}, typeOpeners...)
	}
	return err
}

// optTyped parses the optional <typed> before the type of an opt typed
// initializer, returning nil when there is none: a <typed> is :: or TYPED.
func (p *parser) optTyped() (*ast.Typed, error) {
	if !p.atSymbol("::") && !p.atKeyword("TYPED") {
		return nil, nil
	}
	return p.parseTyped()
}

// parseCurrentGraph parses a <current graph>: CURRENT_PROPERTY_GRAPH or
// CURRENT_GRAPH.
func (p *parser) parseCurrentGraph() (*ast.CurrentGraph, error) {
	t := p.tok()
	switch {
	case p.acceptKeyword("CURRENT_GRAPH"):
		return &ast.CurrentGraph{Pos: t.pos}, nil
	case p.acceptKeyword("CURRENT_PROPERTY_GRAPH"):
		return &ast.CurrentGraph{Pos: t.pos, Property: true}, nil
	}
	return nil, p.unexpected("CURRENT_PROPERTY_GRAPH", "CURRENT_GRAPH")
}

// parseBindingTableExpression parses a <binding table expression>. Its
// alternatives are told apart by their first tokens:
//
//   - A left brace opens a <nested binding table query specification>, unless
//     a right brace, or a field name and a colon, follows it: then it opens a
//     <record constructor>, which is an <object expression primary>.
//   - VARIABLE and a left parenthesis open an <object expression primary>.
//   - A substituted parameter, a delimited identifier, /, ., .., HOME_SCHEMA and
//     CURRENT_SCHEMA open a <binding table reference>, and so does a regular
//     identifier followed by a period: <object name> <period> opens its
//     <catalog object parent reference>.
//   - Any other regular identifier is an <object name or binding variable>.
//   - Anything else is left to the <object expression primary>.
//
// ISO's BNF is ambiguous at a.b: a <binding table reference> to b under the
// catalog object a, or a <property reference> to the property b of the
// binding variable a, which is an <object expression primary> too. gqlc reads
// the bare form as the binding table reference, and VARIABLE a.b as the
// property reference: ISO's VARIABLE is the explicit way to the value reading.
// This is a decision, not a forced one: "a".b and ./a.b reach the catalog
// object either way. Area STMT decides <graph expression>'s identical overlap
// the same way (graphExpressionAhead).
func (p *parser) parseBindingTableExpression() (ast.BindingTableExpression, error) {
	t := p.tok()
	switch {
	case isSymbol(t, "{") && !p.recordAhead():
		return widen[ast.BindingTableExpression](p.parseNestedBindingTableQuerySpecification())
	case isKeyword(t, "VARIABLE"), isSymbol(t, "("):
		// The fall-through below reads these too (VARIABLE is reserved, and a
		// parenthesis is no word), so this case only names them; it is kept
		// as documentation (bd gqlc-ie2fj.6.2.1).
		return widen[ast.BindingTableExpression](p.parseObjectExpressionPrimary())
	case p.atCatalogReference():
		return widen[ast.BindingTableExpression](p.parseBindingTableReference())
	case t.kind == tokWord && !isReserved(t.text):
		return widen[ast.BindingTableExpression](p.parseObjectNameOrBindingVariable())
	}
	return widen[ast.BindingTableExpression](p.parseObjectExpressionPrimary())
}

// recordAhead reports whether the left brace at the current token opens a
// <fields specification>, whose field list is empty or opens with a <field
// name> and a colon, rather than a procedure body, which never opens with
// either.
func (p *parser) recordAhead() bool {
	if p.peekSymbol(1, "}") {
		return true
	}
	t := p.peek(1)
	return (t.kind == tokDelimited || t.kind == tokWord && !isReserved(t.text)) && p.peekSymbol(2, ":")
}

// atCatalogReference reports whether the current token opens a <binding table
// reference> rather than an <object name or binding variable>
// (parseBindingTableExpression).
func (p *parser) atCatalogReference() bool {
	t := p.tok()
	switch t.kind {
	case tokSubstitutedParameter, tokDelimited:
		return true
	case tokWord:
		if isKeyword(t, "HOME_SCHEMA") || isKeyword(t, "CURRENT_SCHEMA") {
			return true
		}
		return !isReserved(t.text) && p.peekSymbol(1, ".")
	default:
	}
	return isSymbol(t, "/") || isSymbol(t, ".") || isSymbol(t, "..")
}

// parseObjectExpressionPrimary parses an <object expression primary>: VARIABLE
// and a <value expression primary>, a <parenthesized value expression>, or a
// <non-parenthesized value expression primary special case>, which takes
// whatever opens with neither VARIABLE nor a left parenthesis.
//
// A <property reference> whose source is parenthesized, as in (a).b, is a
// special case that opens with a left parenthesis too. So a left parenthesis
// opens a <value expression primary>, which the engine reads with its postfix
// forms: one a postfix form extended is the special case, and one none did is
// the parenthesized value expression (bd gqlc-ie2fj.6.17). The binding table
// expression and the graph expression both reach (a).b here, so they read it
// alike; a.b without parentheses stays theirs to decide.
func (p *parser) parseObjectExpressionPrimary() (ast.ObjectExpressionPrimary, error) {
	pos := p.pos()
	switch {
	case p.acceptKeyword("VARIABLE"):
		primary, err := p.parseValueExpressionPrimary()
		if err != nil {
			return nil, err
		}
		return &ast.VariablePrimary{Pos: pos, Primary: primary}, nil
	case p.atSymbol("("):
		return p.parenthesizedObjectExpressionPrimary()
	}
	return widen[ast.ObjectExpressionPrimary](p.parseNonParenthesizedValueExpressionPrimarySpecialCase())
}

// parenthesizedObjectExpressionPrimary reads an <object expression primary>
// that opens with a left parenthesis: a <parenthesized value expression>, or
// a special case whose first primary is one, such as (a).b.
func (p *parser) parenthesizedObjectExpressionPrimary() (ast.ObjectExpressionPrimary, error) {
	t := p.tok()
	e, level, err := p.expressionAt(setPrimary)
	if err != nil {
		return nil, err
	}
	if level != bpPostfix {
		return &ast.ParenthesizedObjectExpression{Pos: t.pos, Expression: e}, nil
	}
	// Every postfix form at bpPostfix gives a special case today; one that did
	// not would be no object expression primary.
	s, ok := e.(ast.NonParenthesizedValueExpressionPrimarySpecialCase)
	if !ok {
		return nil, &SyntaxError{Pos: t.pos, Found: t.describe(), Expected: []string{production("object expression primary")}}
	}
	return s, nil
}
