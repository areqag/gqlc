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
// Two of ISO's choices here cannot be made by syntax, and the parser decides
// them as follows:
//
//   - A <graph pattern yield item> is an <element variable reference> or a
//     <path variable reference>, and both are a <binding variable reference>.
//     The parser reads every item as an element variable reference; which kind
//     of variable it names is for whoever resolves the name.
//   - After FROM, a { opens a <nested query specification>, the first
//     alternative of <select query specification>. A <graph expression> that
//     opens with {, a record constructor, is not a graph, so this refuses
//     nothing a graph could be.

// parseAtSchemaClause parses an <at schema clause>: AT and a schema reference.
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
// A { after FROM opens a nested query specification (the file comment says
// why). Otherwise both alternatives open with a graph expression, and what
// follows it tells them apart: a { continues a select query specification,
// anything else a select graph match. So the graph expression is read once,
// here, and handed to the alternative it turns out to open.
func (p *parser) parseSelectStatementBody() (*ast.SelectStatementBody, error) {
	t, err := p.expectKeyword("FROM")
	if err != nil {
		return nil, err
	}
	body := &ast.SelectStatementBody{Pos: t.pos}
	if p.atSymbol("{") {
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
func (p *parser) selectGraphMatchAfter(pos ast.Pos, g ast.GraphExpression) (*ast.SelectGraphMatch, error) {
	m, err := p.parseMatchStatement()
	if err != nil {
		return nil, err
	}
	return &ast.SelectGraphMatch{Pos: pos, Graph: g, Match: m}, nil
}

// parseSelectQuerySpecification parses a <select query specification>: a
// nested query specification, with or without a graph expression before it.
func (p *parser) parseSelectQuerySpecification() (ast.SelectQuerySpecification, error) {
	if p.atSymbol("{") {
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
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseGraphPatternYieldItem parses a <graph pattern yield item>. Its two
// alternatives are spelled alike, and the parser reads each as an element
// variable reference (the file comment says why).
func (p *parser) parseGraphPatternYieldItem() (ast.GraphPatternYieldItem, error) {
	return widen[ast.GraphPatternYieldItem](p.parseElementVariableReference())
}
