package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area QRES, bead gqlc-ie2fj.6.6.
//
// The result statements (RETURN, FINISH, SELECT), the procedure calls, the USE
// and AT clauses, and the graph pattern binding table. Area QRES owns this file
// (doc.go).
//
// Four places where ISO's BNF allows two readings, and how the parser
// chooses:
//
//   - A <graph pattern yield item> is an <element variable reference> or a
//     <path variable reference>, and both are a <binding variable reference>.
//     Only the variable's declared type tells them apart, so the parser reads
//     every item as an element variable reference; which kind of variable it
//     names is for whoever resolves the name.
//   - After FROM, a { may open a <nested query specification> or a <graph
//     expression> that is a <record constructor>. A <query specification>
//     never opens with } or with a <field name> and a colon, so { } and
//     { name : open the graph expression, and any other { the nested query
//     specification (atNestedQuerySpecification).
//   - A <select graph match> may end in a <graph pattern yield clause>, whose
//     item list and the <select graph match list> both continue on a comma.
//     A yield item is one identifier, and a graph expression that opens with
//     one goes on with a period, or ends where a <match statement> opens with
//     MATCH or OPTIONAL. So at the depth of a select graph match, a comma
//     continues the yield list only when an identifier follows it that none
//     of those follows; elsewhere, a match statement may follow a yield list
//     with no comma between, so a comma always continues the list
//     (yieldItemAfterComma). The same comma is shared with PAT's <path pattern
//     list>, as in FROM g MATCH (n), (h) MATCH (m): the second match is a
//     select graph match, and PAT's list must stop before it (bd
//     gqlc-ie2fj.6.7.1).
//   - After a <select graph match>, WHERE may open the <graph pattern where
//     clause> of its <graph pattern> or the <select statement>'s own <where
//     clause>. The graph pattern takes it, as the longer reading; a <graph
//     pattern yield clause> ends the pattern, so a WHERE after one is the
//     statement's.

// parseAtSchemaClause parses an <at schema clause>: AT and a schema reference.
// A solidus that the <procedure body>'s binding variable definition follows is
// the root schema alone (rootThenBindingVariableDefinition).
func (p *parser) parseAtSchemaClause() (*ast.AtSchemaClause, error) {
	t, err := p.expectKeyword("AT")
	if err != nil {
		return nil, err
	}
	var ref ast.SchemaReference
	if p.rootThenBindingVariableDefinition() {
		ref, err = widen[ast.SchemaReference](p.rootSchemaReference())
	} else {
		ref, err = p.parseSchemaReference()
	}
	if err != nil {
		return nil, err
	}
	return &ast.AtSchemaClause{Pos: t.pos, Schema: ref}, nil
}

// parseUseGraphClause parses a <use graph clause>: USE and a graph expression.
func (p *parser) parseUseGraphClause() (*ast.UseGraphClause, error) {
	t, err := p.expectKeyword("USE")
	if err != nil {
		return nil, err
	}
	g, err := p.parseGraphExpression()
	if err != nil {
		return nil, err
	}
	return &ast.UseGraphClause{Pos: t.pos, Graph: g}, nil
}

// parsePrimitiveResultStatement parses a <primitive result statement>: a
// return statement and an optional order by and page statement, or FINISH.
func (p *parser) parsePrimitiveResultStatement() (ast.PrimitiveResultStatement, error) {
	if p.atKeyword("FINISH") {
		return &ast.FinishStatement{Pos: p.next().pos}, nil
	}
	if !p.atKeyword("RETURN") {
		return nil, p.unexpected("RETURN", "FINISH")
	}
	pos := p.pos()
	ret, err := p.parseReturnStatement()
	if err != nil {
		return nil, err
	}
	stmt := &ast.ReturnResultStatement{Pos: pos, Return: ret}
	if p.atOrderByAndPage() {
		if stmt.OrderByAndPage, err = p.parseOrderByAndPageStatement(); err != nil {
			return nil, err
		}
	}
	return stmt, nil
}

// atOrderByAndPage reports whether the current token opens an <order by and
// page statement>: an order by, offset or limit clause.
func (p *parser) atOrderByAndPage() bool {
	return p.atKeyword("ORDER") || p.atOffset() || p.atKeyword("LIMIT")
}

// atOffset reports whether the current token opens an <offset clause>, whose
// <offset synonym> is OFFSET or SKIP.
func (p *parser) atOffset() bool { return p.atKeyword("OFFSET") || p.atKeyword("SKIP") }

// atNoBindings reports whether NO BINDINGS opens at the current token. NO is
// not reserved, so it takes BINDINGS after it to be the keyword.
func (p *parser) atNoBindings() bool { return p.atKeyword("NO") && p.peekKeyword(1, "BINDINGS") }

// parseReturnStatement parses a <return statement>: RETURN and its body.
func (p *parser) parseReturnStatement() (*ast.ReturnStatement, error) {
	t, err := p.expectKeyword("RETURN")
	if err != nil {
		return nil, err
	}
	body, err := p.parseReturnStatementBody()
	if err != nil {
		return nil, err
	}
	return &ast.ReturnStatement{Pos: t.pos, Body: body}, nil
}

// parseReturnStatementBody parses a <return statement body>: NO BINDINGS, or
// an optional set quantifier, * or a return item list, and an optional group
// by clause.
func (p *parser) parseReturnStatementBody() (*ast.ReturnStatementBody, error) {
	body := &ast.ReturnStatementBody{Pos: p.pos()}
	if p.atNoBindings() {
		p.next()
		p.next()
		body.NoBindings = true
		return body, nil
	}
	var err error
	if p.atSetQuantifier() {
		if body.Quantifier, err = p.parseSetQuantifier(); err != nil {
			return nil, err
		}
	}
	if p.acceptSymbol("*") {
		body.Asterisk = true
	} else if body.Items, err = p.parseReturnItemList(); err != nil {
		return nil, err
	}
	if p.atKeyword("GROUP") {
		if body.GroupBy, err = p.parseGroupByClause(); err != nil {
			return nil, err
		}
	}
	return body, nil
}

// atSetQuantifier reports whether the current token opens a <set quantifier>:
// DISTINCT or ALL.
func (p *parser) atSetQuantifier() bool { return p.atKeyword("DISTINCT") || p.atKeyword("ALL") }

// parseReturnItemList parses a <return item list>: return items separated by
// commas.
func (p *parser) parseReturnItemList() (*ast.ReturnItemList, error) {
	list := &ast.ReturnItemList{Pos: p.pos()}
	for {
		item, err := p.parseReturnItem()
		if err != nil {
			return nil, err
		}
		list.Items = append(list.Items, item)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseReturnItem parses a <return item>: an aggregating value expression and
// an optional return item alias.
func (p *parser) parseReturnItem() (*ast.ReturnItem, error) {
	pos := p.pos()
	v, err := p.parseAggregatingValueExpression()
	if err != nil {
		return nil, err
	}
	item := &ast.ReturnItem{Pos: pos, Value: v}
	if p.atKeyword("AS") {
		if item.Alias, err = p.parseReturnItemAlias(); err != nil {
			return nil, err
		}
	}
	return item, nil
}

// parseReturnItemAlias parses a <return item alias>: AS and an identifier,
// which is its node.
func (p *parser) parseReturnItemAlias() (*ast.Identifier, error) {
	if _, err := p.expectKeyword("AS"); err != nil {
		return nil, err
	}
	return p.parseIdentifier()
}

// parseSelectStatement parses a <select statement>: SELECT, an optional set
// quantifier, * or a select item list, and then, when FROM follows, the select
// statement body and the clauses that may follow it.
func (p *parser) parseSelectStatement() (*ast.SelectStatement, error) {
	t, err := p.expectKeyword("SELECT")
	if err != nil {
		return nil, err
	}
	stmt := &ast.SelectStatement{Pos: t.pos}
	if p.atSetQuantifier() {
		if stmt.Quantifier, err = p.parseSetQuantifier(); err != nil {
			return nil, err
		}
	}
	if p.acceptSymbol("*") {
		stmt.Asterisk = true
	} else if stmt.Items, err = p.parseSelectItemList(); err != nil {
		return nil, err
	}
	if !p.atKeyword("FROM") {
		return stmt, nil
	}
	if stmt.Body, err = p.parseSelectStatementBody(); err != nil {
		return nil, err
	}
	if err = p.selectClauses(stmt); err != nil {
		return nil, err
	}
	return stmt, nil
}

// selectClauses parses the optional clauses of a <select statement> that
// follow its body, in ISO's order: where, group by, having, order by, offset
// and limit.
func (p *parser) selectClauses(stmt *ast.SelectStatement) error {
	if err := optionalClause(p.atKeyword("WHERE"), &stmt.Where, p.parseWhereClause); err != nil {
		return err
	}
	if err := optionalClause(p.atKeyword("GROUP"), &stmt.GroupBy, p.parseGroupByClause); err != nil {
		return err
	}
	if err := optionalClause(p.atKeyword("HAVING"), &stmt.Having, p.parseHavingClause); err != nil {
		return err
	}
	if err := optionalClause(p.atKeyword("ORDER"), &stmt.OrderBy, p.parseOrderByClause); err != nil {
		return err
	}
	if err := optionalClause(p.atOffset(), &stmt.Offset, p.parseOffsetClause); err != nil {
		return err
	}
	return optionalClause(p.atKeyword("LIMIT"), &stmt.Limit, p.parseLimitClause)
}

// optionalClause parses an optional clause into dst with parse when at says
// the clause opens at the current token, and leaves dst alone otherwise.
func optionalClause[N ast.Node](at bool, dst *N, parse func() (N, error)) error {
	if !at {
		return nil
	}
	n, err := parse()
	if err != nil {
		return err
	}
	*dst = n
	return nil
}

// parseSelectItemList parses a <select item list>: select items separated by
// commas.
func (p *parser) parseSelectItemList() (*ast.SelectItemList, error) {
	list := &ast.SelectItemList{Pos: p.pos()}
	for {
		item, err := p.parseSelectItem()
		if err != nil {
			return nil, err
		}
		list.Items = append(list.Items, item)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseSelectItem parses a <select item>: an aggregating value expression and
// an optional select item alias.
func (p *parser) parseSelectItem() (*ast.SelectItem, error) {
	pos := p.pos()
	v, err := p.parseAggregatingValueExpression()
	if err != nil {
		return nil, err
	}
	item := &ast.SelectItem{Pos: pos, Value: v}
	if p.atKeyword("AS") {
		if item.Alias, err = p.parseSelectItemAlias(); err != nil {
			return nil, err
		}
	}
	return item, nil
}

// parseSelectItemAlias parses a <select item alias>: AS and an identifier,
// which is its node.
func (p *parser) parseSelectItemAlias() (*ast.Identifier, error) {
	if _, err := p.expectKeyword("AS"); err != nil {
		return nil, err
	}
	return p.parseIdentifier()
}

// parseHavingClause parses a <having clause>: HAVING and a search condition.
func (p *parser) parseHavingClause() (*ast.HavingClause, error) {
	t, err := p.expectKeyword("HAVING")
	if err != nil {
		return nil, err
	}
	cond, err := p.parseSearchCondition()
	if err != nil {
		return nil, err
	}
	return &ast.HavingClause{Pos: t.pos, Condition: cond}, nil
}

// parseSelectStatementBody parses a <select statement body>: FROM and a select
// graph match list or a select query specification.
//
// A { that atNestedQuerySpecification accepts opens a nested query
// specification (the file comment says why). Otherwise both alternatives open with a graph expression, and what
// follows it tells them apart: a { continues a select query specification,
// anything else a select graph match. So the graph expression is read once,
// here, and handed to the alternative it turns out to open.
func (p *parser) parseSelectStatementBody() (*ast.SelectStatementBody, error) {
	t, err := p.expectKeyword("FROM")
	if err != nil {
		return nil, err
	}
	body := &ast.SelectStatementBody{Pos: t.pos}
	if p.atNestedQuerySpecification() {
		body.Query, err = p.parseSelectQuerySpecification()
		if err != nil {
			return nil, err
		}
		return body, nil
	}
	pos := p.pos()
	g, err := p.parseGraphExpression()
	if err != nil {
		return nil, err
	}
	if p.atSymbol("{") {
		q, err := p.parseNestedQuerySpecification()
		if err != nil {
			return nil, err
		}
		body.Query = &ast.GraphQuerySpecification{Pos: pos, Graph: g, Query: q}
		return body, nil
	}
	first, err := p.selectGraphMatchAfter(pos, g)
	if err != nil {
		return nil, err
	}
	if body.Matches, err = p.selectGraphMatchListAfter(first); err != nil {
		return nil, err
	}
	return body, nil
}

// parseSelectGraphMatchList parses a <select graph match list>: select graph
// matches separated by commas.
func (p *parser) parseSelectGraphMatchList() (*ast.SelectGraphMatchList, error) {
	first, err := p.parseSelectGraphMatch()
	if err != nil {
		return nil, err
	}
	return p.selectGraphMatchListAfter(first)
}

// selectGraphMatchListAfter parses the rest of a <select graph match list>
// whose first select graph match has been read.
func (p *parser) selectGraphMatchListAfter(first *ast.SelectGraphMatch) (*ast.SelectGraphMatchList, error) {
	list := &ast.SelectGraphMatchList{Pos: first.Pos, Matches: []*ast.SelectGraphMatch{first}}
	for p.acceptSymbol(",") {
		m, err := p.parseSelectGraphMatch()
		if err != nil {
			return nil, err
		}
		list.Matches = append(list.Matches, m)
	}
	return list, nil
}

// parseSelectGraphMatch parses a <select graph match>: a graph expression and
// a match statement.
func (p *parser) parseSelectGraphMatch() (*ast.SelectGraphMatch, error) {
	pos := p.pos()
	g, err := p.parseGraphExpression()
	if err != nil {
		return nil, err
	}
	return p.selectGraphMatchAfter(pos, g)
}

// selectGraphMatchAfter parses the rest of a <select graph match> at pos whose
// graph expression g has been read: its match statement.
//
// While it reads the match statement it records its depth, so that a graph
// pattern yield list at that depth leaves a comma that opens the next select
// graph match alone (yieldItemAfterComma).
func (p *parser) selectGraphMatchAfter(pos ast.Pos, g ast.GraphExpression) (*ast.SelectGraphMatch, error) {
	saved := p.selectMatchDepth
	p.selectMatchDepth = p.depth + 1
	m, err := p.parseMatchStatement()
	p.selectMatchDepth = saved
	if err != nil {
		return nil, err
	}
	return &ast.SelectGraphMatch{Pos: pos, Graph: g, Match: m}, nil
}

// parseSelectQuerySpecification parses a <select query specification>: a
// nested query specification, with or without a graph expression before it.
func (p *parser) parseSelectQuerySpecification() (ast.SelectQuerySpecification, error) {
	if p.atNestedQuerySpecification() {
		return widen[ast.SelectQuerySpecification](p.parseNestedQuerySpecification())
	}
	pos := p.pos()
	g, err := p.parseGraphExpression()
	if err != nil {
		return nil, err
	}
	q, err := p.parseNestedQuerySpecification()
	if err != nil {
		return nil, err
	}
	return &ast.GraphQuerySpecification{Pos: pos, Graph: g, Query: q}, nil
}

// atNestedQuerySpecification reports whether the current token opens a
// <nested query specification> where a <graph expression> could also open: a
// { that is not followed by } or by a field name and a colon, which open a
// record constructor.
func (p *parser) atNestedQuerySpecification() bool {
	if !p.atSymbol("{") || p.peekSymbol(1, "}") {
		return false
	}
	return !isIdentifierToken(p.peek(1)) || !p.peekSymbol(2, ":")
}

// isIdentifierToken reports whether t is an <identifier>, as atIdentifier does
// for the current token.
func isIdentifierToken(t token) bool {
	return t.kind == tokDelimited || (t.kind == tokWord && !isReserved(t.text))
}

// parseCallProcedureStatement parses a <call procedure statement>: an optional
// OPTIONAL, CALL and a procedure call.
func (p *parser) parseCallProcedureStatement() (*ast.CallProcedureStatement, error) {
	stmt := &ast.CallProcedureStatement{Pos: p.pos(), Optional: p.acceptKeyword("OPTIONAL")}
	if _, err := p.expectKeyword("CALL"); err != nil {
		return nil, err
	}
	call, err := p.parseProcedureCall()
	if err != nil {
		return nil, err
	}
	stmt.Call = call
	return stmt, nil
}

// parseProcedureCall parses a <procedure call>. An inline procedure call opens
// with the ( of a variable scope clause or the { of a nested procedure
// specification; a procedure reference opens with neither.
func (p *parser) parseProcedureCall() (ast.ProcedureCall, error) {
	if p.atSymbol("(") || p.atSymbol("{") {
		return widen[ast.ProcedureCall](p.parseInlineProcedureCall())
	}
	return widen[ast.ProcedureCall](p.parseNamedProcedureCall())
}

// parseInlineProcedureCall parses an <inline procedure call>: an optional
// variable scope clause and a nested procedure specification.
func (p *parser) parseInlineProcedureCall() (*ast.InlineProcedureCall, error) {
	call := &ast.InlineProcedureCall{Pos: p.pos()}
	var err error
	if p.atSymbol("(") {
		if call.Scope, err = p.parseVariableScopeClause(); err != nil {
			return nil, err
		}
	}
	if call.Procedure, err = p.parseNestedProcedureSpecification(); err != nil {
		return nil, err
	}
	return call, nil
}

// parseVariableScopeClause parses a <variable scope clause>: parentheses
// around an optional binding variable reference list.
func (p *parser) parseVariableScopeClause() (*ast.VariableScopeClause, error) {
	clause := &ast.VariableScopeClause{Pos: p.pos()}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	if !p.atSymbol(")") {
		var err error
		if clause.Variables, err = p.parseBindingVariableReferenceList(); err != nil {
			return nil, err
		}
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return clause, nil
}

// parseBindingVariableReferenceList parses a <binding variable reference
// list>: binding variable references separated by commas.
func (p *parser) parseBindingVariableReferenceList() (*ast.BindingVariableReferenceList, error) {
	list := &ast.BindingVariableReferenceList{Pos: p.pos()}
	for {
		v, err := p.parseBindingVariableReference()
		if err != nil {
			return nil, err
		}
		list.Variables = append(list.Variables, v)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseNamedProcedureCall parses a <named procedure call>: a procedure
// reference, parentheses around an optional procedure argument list, and an
// optional yield clause.
func (p *parser) parseNamedProcedureCall() (*ast.NamedProcedureCall, error) {
	pos := p.pos()
	ref, err := p.parseProcedureReference()
	if err != nil {
		return nil, err
	}
	call := &ast.NamedProcedureCall{Pos: pos, Procedure: ref}
	if err = p.openBracket("("); err != nil {
		return nil, err
	}
	if !p.atSymbol(")") {
		if call.Arguments, err = p.parseProcedureArgumentList(); err != nil {
			return nil, err
		}
	}
	if err = p.closeBracket(")"); err != nil {
		return nil, err
	}
	if p.atKeyword("YIELD") {
		if call.Yield, err = p.parseYieldClause(); err != nil {
			return nil, err
		}
	}
	return call, nil
}

// parseProcedureArgumentList parses a <procedure argument list>: procedure
// arguments separated by commas.
func (p *parser) parseProcedureArgumentList() (*ast.ProcedureArgumentList, error) {
	list := &ast.ProcedureArgumentList{Pos: p.pos()}
	for {
		arg, err := p.parseProcedureArgument()
		if err != nil {
			return nil, err
		}
		list.Arguments = append(list.Arguments, arg)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseProcedureArgument parses a <procedure argument>, a value expression,
// which is its node.
func (p *parser) parseProcedureArgument() (ast.ValueExpression, error) {
	return p.parseValueExpression()
}

// parseGraphPatternBindingTable parses a <graph pattern binding table>: a
// graph pattern and an optional graph pattern yield clause.
func (p *parser) parseGraphPatternBindingTable() (*ast.GraphPatternBindingTable, error) {
	pos := p.pos()
	pat, err := p.parseGraphPattern()
	if err != nil {
		return nil, err
	}
	table := &ast.GraphPatternBindingTable{Pos: pos, Pattern: pat}
	if p.atKeyword("YIELD") {
		if table.Yield, err = p.parseGraphPatternYieldClause(); err != nil {
			return nil, err
		}
	}
	return table, nil
}

// parseGraphPatternYieldClause parses a <graph pattern yield clause>: YIELD
// and a graph pattern yield item list.
func (p *parser) parseGraphPatternYieldClause() (*ast.GraphPatternYieldClause, error) {
	t, err := p.expectKeyword("YIELD")
	if err != nil {
		return nil, err
	}
	items, err := p.parseGraphPatternYieldItemList()
	if err != nil {
		return nil, err
	}
	return &ast.GraphPatternYieldClause{Pos: t.pos, Items: items}, nil
}

// parseGraphPatternYieldItemList parses a <graph pattern yield item list>:
// graph pattern yield items separated by commas, or NO BINDINGS.
func (p *parser) parseGraphPatternYieldItemList() (*ast.GraphPatternYieldItemList, error) {
	list := &ast.GraphPatternYieldItemList{Pos: p.pos()}
	if p.atNoBindings() {
		p.next()
		p.next()
		list.NoBindings = true
		return list, nil
	}
	for {
		item, err := p.parseGraphPatternYieldItem()
		if err != nil {
			return nil, err
		}
		list.Items = append(list.Items, item)
		if !p.atSymbol(",") || !p.yieldItemAfterComma() {
			return list, nil
		}
		p.next()
	}
}

// yieldItemAfterComma reports whether the comma at the current token goes on
// to another <graph pattern yield item>. Directly inside a <select graph
// match> it may instead open the next one: there, it goes on to an item only
// when an identifier follows it and no period, MATCH or OPTIONAL follows that
// (the file comment says why).
func (p *parser) yieldItemAfterComma() bool {
	if p.selectMatchDepth != p.depth+1 {
		return true
	}
	if !isIdentifierToken(p.peek(1)) {
		return false
	}
	return !p.peekSymbol(2, ".") && !p.peekKeyword(2, "MATCH") && !p.peekKeyword(2, "OPTIONAL")
}

// parseGraphPatternYieldItem parses a <graph pattern yield item>. Its two
// alternatives are spelled alike, and the parser reads each as an element
// variable reference (the file comment says why).
func (p *parser) parseGraphPatternYieldItem() (ast.GraphPatternYieldItem, error) {
	return widen[ast.GraphPatternYieldItem](p.parseElementVariableReference())
}
