package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area QLIN, bead gqlc-ie2fj.6.5: composite and linear query statements, the
// primitive query statements (MATCH, LET, FOR, FILTER, ORDER BY and page), and
// the WHERE, YIELD, GROUP BY, ORDER BY, LIMIT and OFFSET clauses.
//
// Each choice below is made on the current token, or on one token ahead, by
// the keywords that open its alternatives in ISO's BNF. The one place the
// syntax does not decide is <for item source> (parseForItemSource).

// keywordIn returns the keyword of kws the current token is, upper case, or ""
// when it is none of them.
func (p *parser) keywordIn(kws ...string) string {
	for _, kw := range kws {
		if p.atKeyword(kw) {
			return kw
		}
	}
	return ""
}

// primitiveQueryOpeners are the keywords a <primitive query statement> opens
// with: MATCH and OPTIONAL for a <match statement>, LET, FOR, FILTER, and ORDER,
// OFFSET, SKIP and LIMIT for an <order by and page statement>.
var primitiveQueryOpeners = []string{"MATCH", "OPTIONAL", "LET", "FOR", "FILTER", "ORDER", "OFFSET", "SKIP", "LIMIT"}

// atSimpleQueryStatement reports whether the current token opens a <simple
// query statement>: a <primitive query statement> or a <call query statement>.
func (p *parser) atSimpleQueryStatement() bool {
	if p.atKeyword("OPTIONAL") {
		next := p.peek(1)
		return isKeyword(next, "MATCH") || isSymbol(next, "{") || isSymbol(next, "(") || isKeyword(next, "CALL")
	}
	return p.atKeyword("CALL") || p.keywordIn(primitiveQueryOpeners...) != ""
}

// atPrimitiveResultStatement reports whether the current token opens a
// <primitive result statement> (area QRES): a <return statement>, which opens
// with RETURN, or FINISH.
func (p *parser) atPrimitiveResultStatement() bool {
	return p.atKeyword("RETURN") || p.atKeyword("FINISH")
}

// atQueryConjunction reports whether the current token opens a <query
// conjunction>.
func (p *parser) atQueryConjunction() bool {
	return p.keywordIn("UNION", "EXCEPT", "INTERSECT", "OTHERWISE") != ""
}

// parseCompositeQueryStatement parses a <composite query statement>. Area PROC
// calls it.
func (p *parser) parseCompositeQueryStatement() (*ast.CompositeQueryStatement, error) {
	pos := p.pos()
	expr, err := p.parseCompositeQueryExpression()
	if err != nil {
		return nil, err
	}
	return &ast.CompositeQueryStatement{Pos: pos, Expression: expr}, nil
}

// parseCompositeQueryExpression parses a <composite query expression>: a
// <composite query primary>, then any number of <query conjunction>s each
// followed by a primary. ISO's left recursion is read as a loop, which builds
// the left-nested tree ISO's shape describes (ast.CompositeQueryExpression).
func (p *parser) parseCompositeQueryExpression() (*ast.CompositeQueryExpression, error) {
	pos := p.pos()
	primary, err := p.parseCompositeQueryPrimary()
	if err != nil {
		return nil, err
	}
	return p.compositeQueryExpressionAfter(pos, primary)
}

// compositeQueryStatementAfter finishes a <composite query statement> at pos
// whose first <composite query primary> has been read. Area PROC calls it,
// once it has read the statements a query shares with a data-modifying
// statement (bd gqlc-ie2fj.6.18).
func (p *parser) compositeQueryStatementAfter(pos ast.Pos, primary ast.LinearQueryStatement) (*ast.CompositeQueryStatement, error) {
	expr, err := p.compositeQueryExpressionAfter(pos, primary)
	if err != nil {
		return nil, err
	}
	return &ast.CompositeQueryStatement{Pos: pos, Expression: expr}, nil
}

// compositeQueryExpressionAfter finishes a <composite query expression> at pos
// whose first primary has been read: any number of query conjunctions, each
// followed by a primary.
func (p *parser) compositeQueryExpressionAfter(pos ast.Pos, primary ast.LinearQueryStatement) (*ast.CompositeQueryExpression, error) {
	expr := &ast.CompositeQueryExpression{Pos: pos, Primary: primary}
	for p.atQueryConjunction() {
		conj, err := p.parseQueryConjunction()
		if err != nil {
			return nil, err
		}
		primary, err := p.parseCompositeQueryPrimary()
		if err != nil {
			return nil, err
		}
		expr = &ast.CompositeQueryExpression{Pos: pos, Left: expr, Conjunction: conj, Primary: primary}
	}
	return expr, nil
}

// parseQueryConjunction parses a <query conjunction>: a <set operator> or
// OTHERWISE.
func (p *parser) parseQueryConjunction() (ast.QueryConjunction, error) {
	pos := p.pos()
	if p.acceptKeyword("OTHERWISE") {
		return &ast.Otherwise{Pos: pos}, nil
	}
	if p.keywordIn("UNION", "EXCEPT", "INTERSECT") == "" {
		return nil, p.unexpected("UNION", "EXCEPT", "INTERSECT", "OTHERWISE")
	}
	return widen[ast.QueryConjunction](p.parseSetOperator())
}

// parseSetOperator parses a <set operator>: UNION, EXCEPT or INTERSECT, and an
// optional <set quantifier> (area AGGL), which opens with DISTINCT or ALL.
func (p *parser) parseSetOperator() (*ast.SetOperator, error) {
	pos := p.pos()
	kw := p.keywordIn("UNION", "EXCEPT", "INTERSECT")
	if kw == "" {
		return nil, p.unexpected("UNION", "EXCEPT", "INTERSECT")
	}
	p.next()
	op := &ast.SetOperator{Pos: pos, Operator: kw}
	if p.atKeyword("DISTINCT") || p.atKeyword("ALL") {
		q, err := p.parseSetQuantifier()
		if err != nil {
			return nil, err
		}
		op.Quantifier = q
	}
	return op, nil
}

// parseCompositeQueryPrimary parses a <composite query primary>, which is a
// <linear query statement>.
func (p *parser) parseCompositeQueryPrimary() (ast.LinearQueryStatement, error) {
	return p.parseLinearQueryStatement()
}

// parseLinearQueryStatement parses a <linear query statement>. A <focused
// linear query statement> opens with USE or SELECT; anything else is an
// <ambient linear query statement>. A token that opens neither is refused here,
// so the error expects the openers of both: an ambient statement's alone would
// leave out USE and SELECT.
func (p *parser) parseLinearQueryStatement() (ast.LinearQueryStatement, error) {
	if p.atKeyword("USE") || p.atKeyword("SELECT") {
		return widen[ast.LinearQueryStatement](p.parseFocusedLinearQueryStatement())
	}
	if !p.atSymbol("{") && !p.atSimpleQueryStatement() && !p.atPrimitiveResultStatement() {
		return nil, p.unexpected(production("simple query statement"), production("primitive result statement"),
			production("nested query specification"), production("use graph clause"), production("select statement"))
	}
	return widen[ast.LinearQueryStatement](p.parseAmbientLinearQueryStatement())
}

// parseFocusedLinearQueryStatement parses a <focused linear query statement>.
// SELECT opens a <select statement> (area QRES). Otherwise each alternative
// opens with a <use graph clause>, and what follows the first one decides: a
// <nested query specification>, which opens with a brace, makes a <focused
// nested query specification>; a <primitive result statement> makes a <focused
// primitive result statement>; and a <simple linear query statement> starts
// the parts of the first alternative, which run until one is followed by a
// primitive result statement.
func (p *parser) parseFocusedLinearQueryStatement() (ast.FocusedLinearQueryStatement, error) {
	if p.atKeyword("SELECT") {
		return widen[ast.FocusedLinearQueryStatement](p.parseSelectStatement())
	}
	pos := p.pos()
	use, err := p.parseUseGraphClause()
	if err != nil {
		return nil, err
	}
	return p.focusedLinearQueryAfterUse(pos, use)
}

// focusedLinearQueryAfterUse finishes a <focused linear query statement> at
// pos whose first <use graph clause> has been read. Area PROC calls it.
func (p *parser) focusedLinearQueryAfterUse(pos ast.Pos, use *ast.UseGraphClause) (ast.FocusedLinearQueryStatement, error) {
	switch {
	case p.atSymbol("{"):
		return widen[ast.FocusedLinearQueryStatement](p.focusedNestedQuerySpecification(pos, use))
	case p.atPrimitiveResultStatement():
		return widen[ast.FocusedLinearQueryStatement](p.focusedPrimitiveResultStatement(pos, use))
	case !p.atSimpleQueryStatement():
		return nil, p.unexpected(production("simple query statement"), production("primitive result statement"),
			production("nested query specification"))
	}
	return p.focusedLinearQueryStatementParts(pos, use)
}

// focusedLinearQueryStatementParts finishes the first alternative of a
// <focused linear query statement> at pos, whose first <use graph clause> has
// been read and is followed by a <simple linear query statement>.
func (p *parser) focusedLinearQueryStatementParts(pos ast.Pos, use *ast.UseGraphClause) (*ast.FocusedLinearQueryStatementParts, error) {
	stmt, err := p.parseSimpleLinearQueryStatement()
	if err != nil {
		return nil, err
	}
	return p.focusedPartsAfter(pos, use, stmt)
}

// focusedPartsAfter finishes the first alternative of a <focused linear query
// statement> at pos, whose first <use graph clause> and the <simple linear
// query statement> after it have been read. Area PROC calls it.
func (p *parser) focusedPartsAfter(pos ast.Pos, use *ast.UseGraphClause, stmt *ast.SimpleLinearQueryStatement) (*ast.FocusedLinearQueryStatementParts, error) {
	parts := &ast.FocusedLinearQueryStatementParts{Pos: pos}
	partPos := pos
	for {
		if p.atPrimitiveResultStatement() {
			last, err := p.focusedLinearQueryAndPrimitiveResult(partPos, use, stmt)
			if err != nil {
				return nil, err
			}
			parts.Last = last
			return parts, nil
		}
		if !p.atKeyword("USE") {
			return nil, p.unexpected(production("simple query statement"), production("primitive result statement"),
				production("use graph clause"))
		}
		parts.Parts = append(parts.Parts, &ast.FocusedLinearQueryStatementPart{Pos: partPos, UseGraph: use, Statement: stmt})
		partPos = p.pos()
		var err error
		if use, err = p.parseUseGraphClause(); err != nil {
			return nil, err
		}
		if stmt, err = p.parseSimpleLinearQueryStatement(); err != nil {
			return nil, err
		}
	}
}

// parseFocusedLinearQueryStatementPart parses a <focused linear query statement
// part>: a <use graph clause> and a <simple linear query statement>.
func (p *parser) parseFocusedLinearQueryStatementPart() (*ast.FocusedLinearQueryStatementPart, error) {
	pos := p.pos()
	use, err := p.parseUseGraphClause()
	if err != nil {
		return nil, err
	}
	stmt, err := p.parseSimpleLinearQueryStatement()
	if err != nil {
		return nil, err
	}
	return &ast.FocusedLinearQueryStatementPart{Pos: pos, UseGraph: use, Statement: stmt}, nil
}

// parseFocusedLinearQueryAndPrimitiveResultStatementPart parses a <focused
// linear query and primitive result statement part>: a <use graph clause>, a
// <simple linear query statement> and a <primitive result statement>.
func (p *parser) parseFocusedLinearQueryAndPrimitiveResultStatementPart() (*ast.FocusedLinearQueryAndPrimitiveResultStatementPart, error) {
	pos := p.pos()
	use, err := p.parseUseGraphClause()
	if err != nil {
		return nil, err
	}
	stmt, err := p.parseSimpleLinearQueryStatement()
	if err != nil {
		return nil, err
	}
	return p.focusedLinearQueryAndPrimitiveResult(pos, use, stmt)
}

// focusedLinearQueryAndPrimitiveResult finishes a <focused linear query and
// primitive result statement part> at pos whose <use graph clause> and <simple
// linear query statement> have been read.
func (p *parser) focusedLinearQueryAndPrimitiveResult(pos ast.Pos, use *ast.UseGraphClause, stmt *ast.SimpleLinearQueryStatement) (*ast.FocusedLinearQueryAndPrimitiveResultStatementPart, error) {
	if !p.atPrimitiveResultStatement() {
		return nil, p.unexpected(production("simple query statement"), production("primitive result statement"))
	}
	result, err := p.parsePrimitiveResultStatement()
	if err != nil {
		return nil, err
	}
	return &ast.FocusedLinearQueryAndPrimitiveResultStatementPart{Pos: pos, UseGraph: use, Statement: stmt, Result: result}, nil
}

// parseFocusedPrimitiveResultStatement parses a <focused primitive result
// statement>: a <use graph clause> and a <primitive result statement>.
func (p *parser) parseFocusedPrimitiveResultStatement() (*ast.FocusedPrimitiveResultStatement, error) {
	pos := p.pos()
	use, err := p.parseUseGraphClause()
	if err != nil {
		return nil, err
	}
	return p.focusedPrimitiveResultStatement(pos, use)
}

// focusedPrimitiveResultStatement finishes a <focused primitive result
// statement> at pos whose <use graph clause> has been read.
func (p *parser) focusedPrimitiveResultStatement(pos ast.Pos, use *ast.UseGraphClause) (*ast.FocusedPrimitiveResultStatement, error) {
	if !p.atPrimitiveResultStatement() {
		return nil, p.unexpected(production("primitive result statement"))
	}
	result, err := p.parsePrimitiveResultStatement()
	if err != nil {
		return nil, err
	}
	return &ast.FocusedPrimitiveResultStatement{Pos: pos, UseGraph: use, Result: result}, nil
}

// parseFocusedNestedQuerySpecification parses a <focused nested query
// specification>: a <use graph clause> and a <nested query specification>
// (area PROC).
func (p *parser) parseFocusedNestedQuerySpecification() (*ast.FocusedNestedQuerySpecification, error) {
	pos := p.pos()
	use, err := p.parseUseGraphClause()
	if err != nil {
		return nil, err
	}
	return p.focusedNestedQuerySpecification(pos, use)
}

// focusedNestedQuerySpecification finishes a <focused nested query
// specification> at pos whose <use graph clause> has been read.
func (p *parser) focusedNestedQuerySpecification(pos ast.Pos, use *ast.UseGraphClause) (*ast.FocusedNestedQuerySpecification, error) {
	query, err := p.parseNestedQuerySpecification()
	if err != nil {
		return nil, err
	}
	return &ast.FocusedNestedQuerySpecification{Pos: pos, UseGraph: use, Query: query}, nil
}

// parseAmbientLinearQueryStatement parses an <ambient linear query statement>:
// a <nested query specification> (area PROC), which opens with a brace, or an
// optional <simple linear query statement> and a <primitive result statement>
// (area QRES).
func (p *parser) parseAmbientLinearQueryStatement() (ast.AmbientLinearQueryStatement, error) {
	if p.atSymbol("{") {
		return widen[ast.AmbientLinearQueryStatement](p.parseNestedQuerySpecification())
	}
	pos := p.pos()
	var simple *ast.SimpleLinearQueryStatement
	if p.atSimpleQueryStatement() {
		s, err := p.parseSimpleLinearQueryStatement()
		if err != nil {
			return nil, err
		}
		simple = s
	}
	return widen[ast.AmbientLinearQueryStatement](p.ambientLinearQueryAfter(pos, simple))
}

// ambientLinearQueryAfter finishes the second alternative of an <ambient
// linear query statement> at pos, whose <simple linear query statement>, nil
// when there is none, has been read: a <primitive result statement> must
// follow. Area PROC calls it (bd gqlc-ie2fj.6.18).
func (p *parser) ambientLinearQueryAfter(pos ast.Pos, simple *ast.SimpleLinearQueryStatement) (*ast.AmbientLinearQueryAndPrimitiveResult, error) {
	stmt := &ast.AmbientLinearQueryAndPrimitiveResult{Pos: pos, Statement: simple}
	if !p.atPrimitiveResultStatement() {
		if stmt.Statement == nil {
			return nil, p.unexpected(production("simple query statement"), production("primitive result statement"),
				production("nested query specification"))
		}
		return nil, p.unexpected(production("simple query statement"), production("primitive result statement"))
	}
	result, err := p.parsePrimitiveResultStatement()
	if err != nil {
		return nil, err
	}
	stmt.Result = result
	return stmt, nil
}

// parseSimpleLinearQueryStatement parses a <simple linear query statement>:
// one or more <simple query statement>s, as many as follow.
func (p *parser) parseSimpleLinearQueryStatement() (*ast.SimpleLinearQueryStatement, error) {
	stmt := &ast.SimpleLinearQueryStatement{Pos: p.pos()}
	for first := true; first || p.atSimpleQueryStatement(); first = false {
		s, err := p.parseSimpleQueryStatement()
		if err != nil {
			return nil, err
		}
		stmt.Statements = append(stmt.Statements, s)
	}
	return stmt, nil
}

// parseSimpleQueryStatement parses a <simple query statement>. Area DML calls
// it. A <call query statement> opens with CALL or OPTIONAL CALL; anything else
// is a <primitive query statement>.
func (p *parser) parseSimpleQueryStatement() (ast.SimpleQueryStatement, error) {
	if p.atKeyword("CALL") || (p.atKeyword("OPTIONAL") && p.peekKeyword(1, "CALL")) {
		return widen[ast.SimpleQueryStatement](p.parseCallQueryStatement())
	}
	if p.keywordIn(primitiveQueryOpeners...) == "" {
		return nil, p.unexpected(production("simple query statement"))
	}
	return widen[ast.SimpleQueryStatement](p.parsePrimitiveQueryStatement())
}

// parsePrimitiveQueryStatement parses a <primitive query statement>, each
// alternative told by the keyword it opens with.
func (p *parser) parsePrimitiveQueryStatement() (ast.PrimitiveQueryStatement, error) {
	switch p.keywordIn(primitiveQueryOpeners...) {
	case "MATCH", "OPTIONAL":
		return widen[ast.PrimitiveQueryStatement](p.parseMatchStatement())
	case "LET":
		return widen[ast.PrimitiveQueryStatement](p.parseLetStatement())
	case "FOR":
		return widen[ast.PrimitiveQueryStatement](p.parseForStatement())
	case "FILTER":
		return widen[ast.PrimitiveQueryStatement](p.parseFilterStatement())
	case "ORDER", "OFFSET", "SKIP", "LIMIT":
		return widen[ast.PrimitiveQueryStatement](p.parseOrderByAndPageStatement())
	}
	return nil, p.unexpected(production("primitive query statement"))
}

// parseMatchStatement parses a <match statement>. Area QRES calls it.
func (p *parser) parseMatchStatement() (ast.MatchStatement, error) {
	switch {
	case p.atKeyword("MATCH"):
		return widen[ast.MatchStatement](p.parseSimpleMatchStatement())
	case p.atKeyword("OPTIONAL"):
		return widen[ast.MatchStatement](p.parseOptionalMatchStatement())
	}
	return nil, p.unexpected("MATCH", "OPTIONAL")
}

// parseSimpleMatchStatement parses a <simple match statement>: MATCH and a
// <graph pattern binding table> (area QRES).
func (p *parser) parseSimpleMatchStatement() (*ast.SimpleMatchStatement, error) {
	t, err := p.expectKeyword("MATCH")
	if err != nil {
		return nil, err
	}
	pattern, err := p.parseGraphPatternBindingTable()
	if err != nil {
		return nil, err
	}
	return &ast.SimpleMatchStatement{Pos: t.pos, Pattern: pattern}, nil
}

// parseOptionalMatchStatement parses an <optional match statement>.
func (p *parser) parseOptionalMatchStatement() (*ast.OptionalMatchStatement, error) {
	t, err := p.expectKeyword("OPTIONAL")
	if err != nil {
		return nil, err
	}
	operand, err := p.parseOptionalOperand()
	if err != nil {
		return nil, err
	}
	return &ast.OptionalMatchStatement{Pos: t.pos, Operand: operand}, nil
}

// parseOptionalOperand parses an <optional operand>: a <simple match
// statement>, or a <match statement block> in braces or in parentheses. The
// bracket counts towards MaxDepth, since a block may hold an <optional match
// statement> of its own.
func (p *parser) parseOptionalOperand() (ast.OptionalOperand, error) {
	pos := p.pos()
	switch {
	case p.atKeyword("MATCH"):
		return widen[ast.OptionalOperand](p.parseSimpleMatchStatement())
	case p.atSymbol("{"):
		block, err := p.bracketedMatchStatementBlock("{", "}")
		if err != nil {
			return nil, err
		}
		return &ast.BracedMatchStatementBlock{Pos: pos, Block: block}, nil
	case p.atSymbol("("):
		block, err := p.bracketedMatchStatementBlock("(", ")")
		if err != nil {
			return nil, err
		}
		return &ast.ParenthesizedMatchStatementBlock{Pos: pos, Block: block}, nil
	}
	return nil, p.unexpected("MATCH", quoteSymbol("{"), quoteSymbol("("))
}

// bracketedMatchStatementBlock reads a <match statement block> between the
// brackets open and closing.
func (p *parser) bracketedMatchStatementBlock(open, closing string) (*ast.MatchStatementBlock, error) {
	if err := p.openBracket(open); err != nil {
		return nil, err
	}
	block, err := p.parseMatchStatementBlock()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(closing); err != nil {
		return nil, err
	}
	return block, nil
}

// parseMatchStatementBlock parses a <match statement block>: one or more
// <match statement>s, as many as follow. Area PRED calls it.
func (p *parser) parseMatchStatementBlock() (*ast.MatchStatementBlock, error) {
	block := &ast.MatchStatementBlock{Pos: p.pos()}
	for first := true; first || p.atKeyword("MATCH") || p.atKeyword("OPTIONAL"); first = false {
		m, err := p.parseMatchStatement()
		if err != nil {
			return nil, err
		}
		block.Statements = append(block.Statements, m)
	}
	return block, nil
}

// parseCallQueryStatement parses a <call query statement>, which is a <call
// procedure statement> (area QRES).
func (p *parser) parseCallQueryStatement() (*ast.CallQueryStatement, error) {
	pos := p.pos()
	call, err := p.parseCallProcedureStatement()
	if err != nil {
		return nil, err
	}
	return &ast.CallQueryStatement{Pos: pos, Call: call}, nil
}

// parseFilterStatement parses a <filter statement>: FILTER and either a <where
// clause> or a <search condition> (area PRED).
func (p *parser) parseFilterStatement() (*ast.FilterStatement, error) {
	t, err := p.expectKeyword("FILTER")
	if err != nil {
		return nil, err
	}
	stmt := &ast.FilterStatement{Pos: t.pos}
	if p.atKeyword("WHERE") {
		if stmt.Where, err = p.parseWhereClause(); err != nil {
			return nil, err
		}
		return stmt, nil
	}
	if stmt.Condition, err = p.parseSearchCondition(); err != nil {
		return nil, err
	}
	return stmt, nil
}

// parseLetStatement parses a <let statement>.
func (p *parser) parseLetStatement() (*ast.LetStatement, error) {
	t, err := p.expectKeyword("LET")
	if err != nil {
		return nil, err
	}
	defs, err := p.parseLetVariableDefinitionList()
	if err != nil {
		return nil, err
	}
	return &ast.LetStatement{Pos: t.pos, Definitions: defs}, nil
}

// parseLetVariableDefinitionList parses a <let variable definition list>: <let
// variable definition>s separated by commas. Area VEXP calls it.
func (p *parser) parseLetVariableDefinitionList() (*ast.LetVariableDefinitionList, error) {
	list := &ast.LetVariableDefinitionList{Pos: p.pos()}
	for first := true; first || p.acceptSymbol(","); first = false {
		def, err := p.parseLetVariableDefinition()
		if err != nil {
			return nil, err
		}
		list.Definitions = append(list.Definitions, def)
	}
	return list, nil
}

// parseLetVariableDefinition parses a <let variable definition>: a <value
// variable definition> (area PROC), which opens with the reserved word VALUE,
// or a <binding variable>, =, and a <value expression> (area VEXP).
func (p *parser) parseLetVariableDefinition() (ast.LetVariableDefinition, error) {
	if p.atKeyword("VALUE") {
		return widen[ast.LetVariableDefinition](p.parseValueVariableDefinition())
	}
	if t := p.tok(); t.kind != tokWord || isReserved(t.text) {
		return nil, p.unexpected("VALUE", production("binding variable"))
	}
	pos := p.pos()
	v, err := p.parseBindingVariable()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol("="); err != nil {
		return nil, err
	}
	value, err := p.parseValueExpression()
	if err != nil {
		return nil, err
	}
	return &ast.LetValueAssignment{Pos: pos, Variable: v, Value: value}, nil
}

// parseForStatement parses a <for statement>.
func (p *parser) parseForStatement() (*ast.ForStatement, error) {
	t, err := p.expectKeyword("FOR")
	if err != nil {
		return nil, err
	}
	item, err := p.parseForItem()
	if err != nil {
		return nil, err
	}
	stmt := &ast.ForStatement{Pos: t.pos, Item: item}
	if p.atKeyword("WITH") {
		if stmt.OrdinalityOrOffset, err = p.parseForOrdinalityOrOffset(); err != nil {
			return nil, err
		}
	}
	return stmt, nil
}

// parseForItem parses a <for item>: a <for item alias> and a <for item
// source>.
func (p *parser) parseForItem() (*ast.ForItem, error) {
	pos := p.pos()
	alias, err := p.parseForItemAlias()
	if err != nil {
		return nil, err
	}
	source, err := p.parseForItemSource()
	if err != nil {
		return nil, err
	}
	return &ast.ForItem{Pos: pos, Alias: alias, Source: source}, nil
}

// parseForItemAlias parses a <for item alias>: a <binding variable> and IN. It
// returns the variable.
func (p *parser) parseForItemAlias() (*ast.Identifier, error) {
	v, err := p.parseBindingVariable()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("IN"); err != nil {
		return nil, err
	}
	return v, nil
}

// parseForItemSource parses a <for item source>: a <list value expression>
// (area AGGL) or a <binding table reference value expression> (area VEXP).
//
// The syntax tells them apart only partly. The binding table alternative's
// first form opens with BINDING TABLE or TABLE; its second form is a <value
// expression primary>, which a list value expression also is, as a <list
// primary>. So a source that opens otherwise is read as a list value
// expression, which covers that shared primary and the list forms besides;
// which of the two a primary is, is a matter of its type, not its spelling.
//
// TABLE and BINDING are not reserved words, so either may also be a variable
// standing as a primary, as in FOR x IN table. BINDING TABLE always opens the
// binding table form: no variable named binding can be followed by TABLE.
// TABLE is the variable exactly when the next token is one a variable named
// table can be followed by here (tableIsVariable); anything else after it
// opens a <binding table expression>, whose openers are too many to list.
func (p *parser) parseForItemSource() (ast.ValueExpression, error) {
	if (p.atKeyword("BINDING") && p.peekKeyword(1, "TABLE")) || (p.atKeyword("TABLE") && !p.tableIsVariable()) {
		return p.parseBindingTableReferenceValueExpression()
	}
	return p.parseListValueExpression()
}

// afterForItemSource are the reserved words that may follow a <for item
// source>: WITH, for its <for ordinality or offset>; the openers of the
// statements that may follow a <for statement> in a linear query or
// data-modifying statement; RETURN, FINISH and USE; the <query
// conjunction>s; NEXT; and COMMIT, ROLLBACK and SESSION, which may follow the
// procedure of a program.
var afterForItemSource = []string{
	"WITH",
	"MATCH", "OPTIONAL", "LET", "FOR", "FILTER", "ORDER", "OFFSET", "SKIP", "LIMIT", "CALL",
	"INSERT", "SET", "REMOVE", "DELETE", "DETACH", "NODETACH",
	"RETURN", "FINISH", "USE",
	"UNION", "EXCEPT", "INTERSECT", "OTHERWISE",
	"NEXT", "COMMIT", "ROLLBACK", "SESSION",
}

// tableIsVariable reports whether the TABLE at the current token of a <for
// item source> is a variable named table, rather than the TABLE that opens a
// binding table reference value expression. It is a variable when the token
// after it may follow a variable there: the end of input, one of
// afterForItemSource, the || of a <list concatenation>, or the } or ) that
// closes an enclosing block.
//
// A period after it is ISO's one true ambiguity here: table.items is a
// property reference on the variable, and TABLE .items a binding table
// reference whose <schema reference> is the period, the current schema. gqlc
// reads the period as a property reference, the commoner reading; TABLE ./items,
// whose solidus no property reference can hold, stays the binding table, as
// does TABLE CURRENT_SCHEMA/items, which spells the same reference.
func (p *parser) tableIsVariable() bool {
	t := p.peek(1)
	switch {
	case t.kind == tokEOF || t.kind == tokError:
		return true
	case isSymbol(t, "||") || isSymbol(t, "}") || isSymbol(t, ")"):
		return true
	case isSymbol(t, "."):
		return !isSymbol(p.peek(2), "/")
	}
	for _, kw := range afterForItemSource {
		if isKeyword(t, kw) {
			return true
		}
	}
	return false
}

// parseForOrdinalityOrOffset parses a <for ordinality or offset>: WITH,
// ORDINALITY or OFFSET, and a <binding variable>.
func (p *parser) parseForOrdinalityOrOffset() (*ast.ForOrdinalityOrOffset, error) {
	t, err := p.expectKeyword("WITH")
	if err != nil {
		return nil, err
	}
	kw := p.keywordIn("ORDINALITY", "OFFSET")
	if kw == "" {
		return nil, p.unexpected("ORDINALITY", "OFFSET")
	}
	p.next()
	v, err := p.parseBindingVariable()
	if err != nil {
		return nil, err
	}
	return &ast.ForOrdinalityOrOffset{Pos: t.pos, Keyword: kw, Variable: v}, nil
}

// parseOrderByAndPageStatement parses an <order by and page statement>. Area
// QRES calls it. Its alternatives open with an <order by clause>, an <offset
// clause> and a <limit clause>, each told by its keyword.
func (p *parser) parseOrderByAndPageStatement() (ast.OrderByAndPageStatement, error) {
	pos := p.pos()
	switch p.keywordIn("ORDER", "OFFSET", "SKIP", "LIMIT") {
	case "ORDER":
		orderBy, err := p.parseOrderByClause()
		if err != nil {
			return nil, err
		}
		offset, limit, err := p.page()
		if err != nil {
			return nil, err
		}
		return &ast.OrderByAndPage{Pos: pos, OrderBy: orderBy, Offset: offset, Limit: limit}, nil
	case "OFFSET", "SKIP":
		offset, limit, err := p.page()
		if err != nil {
			return nil, err
		}
		return &ast.OffsetAndLimit{Pos: pos, Offset: offset, Limit: limit}, nil
	case "LIMIT":
		return widen[ast.OrderByAndPageStatement](p.parseLimitClause())
	}
	return nil, p.unexpected("ORDER", "OFFSET", "SKIP", "LIMIT")
}

// page reads an optional <offset clause> and then an optional <limit clause>.
func (p *parser) page() (*ast.OffsetClause, *ast.LimitClause, error) {
	var offset *ast.OffsetClause
	if p.atKeyword("OFFSET") || p.atKeyword("SKIP") {
		o, err := p.parseOffsetClause()
		if err != nil {
			return nil, nil, err
		}
		offset = o
	}
	var limit *ast.LimitClause
	if p.atKeyword("LIMIT") {
		l, err := p.parseLimitClause()
		if err != nil {
			return nil, nil, err
		}
		limit = l
	}
	return offset, limit, nil
}

// parseWhereClause parses a <where clause>: WHERE and a <search condition>
// (area PRED). Area QRES calls it.
func (p *parser) parseWhereClause() (*ast.WhereClause, error) {
	t, err := p.expectKeyword("WHERE")
	if err != nil {
		return nil, err
	}
	cond, err := p.parseSearchCondition()
	if err != nil {
		return nil, err
	}
	return &ast.WhereClause{Pos: t.pos, Condition: cond}, nil
}

// parseYieldClause parses a <yield clause>. Areas PROC and QRES call it.
func (p *parser) parseYieldClause() (*ast.YieldClause, error) {
	t, err := p.expectKeyword("YIELD")
	if err != nil {
		return nil, err
	}
	items, err := p.parseYieldItemList()
	if err != nil {
		return nil, err
	}
	return &ast.YieldClause{Pos: t.pos, Items: items}, nil
}

// parseYieldItemList parses a <yield item list>: <yield item>s separated by
// commas.
func (p *parser) parseYieldItemList() (*ast.YieldItemList, error) {
	list := &ast.YieldItemList{Pos: p.pos()}
	for first := true; first || p.acceptSymbol(","); first = false {
		item, err := p.parseYieldItem()
		if err != nil {
			return nil, err
		}
		list.Items = append(list.Items, item)
	}
	return list, nil
}

// parseYieldItem parses a <yield item>: a <yield item name> and an optional
// <yield item alias>.
func (p *parser) parseYieldItem() (*ast.YieldItem, error) {
	pos := p.pos()
	name, err := p.parseYieldItemName()
	if err != nil {
		return nil, err
	}
	item := &ast.YieldItem{Pos: pos, Name: name}
	if p.atKeyword("AS") {
		if item.Alias, err = p.parseYieldItemAlias(); err != nil {
			return nil, err
		}
	}
	return item, nil
}

// parseYieldItemName parses a <yield item name>, which is a <field name>.
func (p *parser) parseYieldItemName() (*ast.Identifier, error) {
	return p.parseFieldName()
}

// parseYieldItemAlias parses a <yield item alias>: AS and a <binding
// variable>. It returns the variable.
func (p *parser) parseYieldItemAlias() (*ast.Identifier, error) {
	if _, err := p.expectKeyword("AS"); err != nil {
		return nil, err
	}
	return p.parseBindingVariable()
}

// parseGroupByClause parses a <group by clause>. Area QRES calls it.
func (p *parser) parseGroupByClause() (*ast.GroupByClause, error) {
	t, err := p.expectKeywords("GROUP", "BY")
	if err != nil {
		return nil, err
	}
	elements, err := p.parseGroupingElementList()
	if err != nil {
		return nil, err
	}
	return &ast.GroupByClause{Pos: t.pos, Elements: elements}, nil
}

// parseGroupingElementList parses a <grouping element list>: an <empty
// grouping set>, which opens with a parenthesis, or <grouping element>s
// separated by commas.
func (p *parser) parseGroupingElementList() (ast.GroupingElementList, error) {
	if p.atSymbol("(") {
		return widen[ast.GroupingElementList](p.parseEmptyGroupingSet())
	}
	list := &ast.GroupingElements{Pos: p.pos()}
	for first := true; first || p.acceptSymbol(","); first = false {
		el, err := p.parseGroupingElement()
		if err != nil {
			return nil, err
		}
		list.Elements = append(list.Elements, el)
	}
	return list, nil
}

// parseGroupingElement parses a <grouping element>, which is a <binding
// variable reference> (area AGGL).
func (p *parser) parseGroupingElement() (*ast.BindingVariableReference, error) {
	return p.parseBindingVariableReference()
}

// parseEmptyGroupingSet parses an <empty grouping set>, ().
func (p *parser) parseEmptyGroupingSet() (*ast.EmptyGroupingSet, error) {
	pos := p.pos()
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return &ast.EmptyGroupingSet{Pos: pos}, nil
}

// parseOrderByClause parses an <order by clause>. Area QRES calls it.
func (p *parser) parseOrderByClause() (*ast.OrderByClause, error) {
	t, err := p.expectKeywords("ORDER", "BY")
	if err != nil {
		return nil, err
	}
	specs, err := p.parseSortSpecificationList()
	if err != nil {
		return nil, err
	}
	return &ast.OrderByClause{Pos: t.pos, Specifications: specs}, nil
}

// parseSortSpecificationList parses a <sort specification list>: <sort
// specification>s separated by commas.
func (p *parser) parseSortSpecificationList() (*ast.SortSpecificationList, error) {
	list := &ast.SortSpecificationList{Pos: p.pos()}
	for first := true; first || p.acceptSymbol(","); first = false {
		spec, err := p.parseSortSpecification()
		if err != nil {
			return nil, err
		}
		list.Specifications = append(list.Specifications, spec)
	}
	return list, nil
}

// parseSortSpecification parses a <sort specification>: a <sort key>, an
// optional <ordering specification> and an optional <null ordering>.
func (p *parser) parseSortSpecification() (*ast.SortSpecification, error) {
	pos := p.pos()
	key, err := p.parseSortKey()
	if err != nil {
		return nil, err
	}
	spec := &ast.SortSpecification{Pos: pos, Key: key}
	if p.keywordIn("ASC", "ASCENDING", "DESC", "DESCENDING") != "" {
		if spec.Ordering, err = p.parseOrderingSpecification(); err != nil {
			return nil, err
		}
	}
	if p.atKeyword("NULLS") {
		if spec.NullOrdering, err = p.parseNullOrdering(); err != nil {
			return nil, err
		}
	}
	return spec, nil
}

// parseSortKey parses a <sort key>, which is an <aggregating value expression>
// (area VEXP).
func (p *parser) parseSortKey() (ast.ValueExpression, error) {
	return p.parseAggregatingValueExpression()
}

// parseOrderingSpecification parses an <ordering specification>.
func (p *parser) parseOrderingSpecification() (*ast.OrderingSpecification, error) {
	pos := p.pos()
	kw := p.keywordIn("ASC", "ASCENDING", "DESC", "DESCENDING")
	if kw == "" {
		return nil, p.unexpected("ASC", "ASCENDING", "DESC", "DESCENDING")
	}
	p.next()
	return &ast.OrderingSpecification{Pos: pos, Keyword: kw}, nil
}

// parseNullOrdering parses a <null ordering>: NULLS FIRST or NULLS LAST.
func (p *parser) parseNullOrdering() (*ast.NullOrdering, error) {
	t, err := p.expectKeyword("NULLS")
	if err != nil {
		return nil, err
	}
	kw := p.keywordIn("FIRST", "LAST")
	if kw == "" {
		return nil, p.unexpected("FIRST", "LAST")
	}
	p.next()
	return &ast.NullOrdering{Pos: t.pos, Keyword: kw}, nil
}

// parseLimitClause parses a <limit clause>: LIMIT and a <non-negative integer
// specification> (area VEXP). Area QRES calls it.
func (p *parser) parseLimitClause() (*ast.LimitClause, error) {
	t, err := p.expectKeyword("LIMIT")
	if err != nil {
		return nil, err
	}
	count, err := p.parseNonNegativeIntegerSpecification()
	if err != nil {
		return nil, err
	}
	return &ast.LimitClause{Pos: t.pos, Count: count}, nil
}

// parseOffsetClause parses an <offset clause>: an <offset synonym> and a
// <non-negative integer specification> (area VEXP). Area QRES calls it.
func (p *parser) parseOffsetClause() (*ast.OffsetClause, error) {
	pos := p.pos()
	synonym, err := p.parseOffsetSynonym()
	if err != nil {
		return nil, err
	}
	count, err := p.parseNonNegativeIntegerSpecification()
	if err != nil {
		return nil, err
	}
	return &ast.OffsetClause{Pos: pos, Synonym: synonym, Count: count}, nil
}

// parseOffsetSynonym parses an <offset synonym>: OFFSET or SKIP.
func (p *parser) parseOffsetSynonym() (*ast.OffsetSynonym, error) {
	pos := p.pos()
	kw := p.keywordIn("OFFSET", "SKIP")
	if kw == "" {
		return nil, p.unexpected("OFFSET", "SKIP")
	}
	p.next()
	return &ast.OffsetSynonym{Pos: pos, Keyword: kw}, nil
}
