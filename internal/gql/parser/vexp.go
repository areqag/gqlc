package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area VEXP, bead gqlc-ie2fj.6.10: the value expression core, its primaries,
// the value specifications, CASE and CAST.
//
// The operators are the engine's (expr.go). This area registers the primaries
// it owns: the parenthesized value expression, the general value
// specifications ($name and SESSION_USER), LET, VALUE, CASE and its
// abbreviations, CAST, and the keyword forms of a reference value expression.
// Its productions at one level are the engine read at that production's
// operand set.
//
// CASE ... END and LET ... IN ... END nest without a bracket, so each counts
// its level towards MaxDepth with descend.
//
// Three alternatives ISO lists are read through another they coincide with.
// <null literal> is a <general literal>, so a <result> or <cast operand> of
// NULL is the value expression NULL, which area LIT's literal rule reads. An
// <element variable reference> <case operand> is spelled as a <binding
// variable reference>, which a <non-parenthesized value expression primary>
// already is, so the case operand reads that.

func init() {
	registerPrimary(primaryRule{
		production: "parenthesized value expression",
		at:         func(p *parser) bool { return p.atSymbol("(") },
		parse:      (*parser).parenthesizedPrimary,
	})
	registerPrimary(primaryRule{
		production: "general value specification",
		at:         (*parser).atGeneralValueSpecification,
		parse:      asPrimary((*parser).parseGeneralValueSpecification),
	})
	registerPrimary(primaryRule{
		production: "let value expression",
		at:         func(p *parser) bool { return p.atKeyword("LET") },
		parse:      asPrimary((*parser).parseLetValueExpression),
	})
	registerPrimary(primaryRule{
		production: "value query expression",
		at:         func(p *parser) bool { return p.atKeyword("VALUE") },
		parse:      asPrimary((*parser).parseValueQueryExpression),
	})
	registerPrimary(primaryRule{
		production: "case expression",
		at:         (*parser).atCaseExpression,
		parse:      asPrimary((*parser).parseCaseExpression),
	})
	registerPrimary(primaryRule{
		production: "cast specification",
		at:         func(p *parser) bool { return p.atKeyword("CAST") },
		parse:      asPrimary((*parser).parseCastSpecification),
	})
	registerPrimary(primaryRule{
		production: "reference value expression",
		level:      bpReferenceValue,
		at:         func(p *parser) bool { return p.atGraphReferenceKeyword() || p.atBindingTableReferenceKeyword() },
		parse:      (*parser).referenceValuePrimary,
	})
	// Registered last, so every other rule is tried first.
	registerPrimary(primaryRule{
		production: "non-parenthesized value expression primary",
		at:         func(p *parser) bool { return p.otherAreaPrimaryAt(0) != nil },
		parse:      func(p *parser) (ast.ValueExpression, bindingPower, error) { return p.otherAreaPrimaryAt(0)(p) },
	})
}

// primaryParse is a primaryRule's parse.
type primaryParse = func(*parser) (ast.ValueExpression, bindingPower, error)

// otherAreaPrimaryAt returns the parse function of the alternative of a
// <non-parenthesized value expression primary> that areas AGGL and LIT own
// and that opens at the token n ahead, or nil: a <binding variable
// reference>, an <unsigned literal>, an <aggregate function>, an <element_id
// function>, or a list, record or path value constructor.
//
// It is this area's dispatch from <non-parenthesized value expression
// primary>, its special case and <unsigned value specification> to their
// alternatives in those areas, registered as the last primary rule. Their own
// rules come from files that sort before this one, so they are tried first and
// take these tokens once registered; before then, a value expression reaches
// their stubs and reports them unimplemented, rather than failing as if the
// text were not GQL (productionCase's pending). Follow-up gqlc-ie2fj.6.21
// decides its fate once both have landed. referenceOperandAt reuses it, since
// each of these opens an <object expression primary> too.
func (p *parser) otherAreaPrimaryAt(n int) primaryParse {
	t := p.peek(n)
	switch {
	case t.kind == tokWord && !isReserved(t.text):
		return asPrimary((*parser).parseBindingVariableReference)
	case isLiteralToken(t):
		return unsignedLiteralPrimary
	case isSymbol(t, "["):
		return asPrimary((*parser).parseListValueConstructor)
	case isSymbol(t, "{"):
		return asPrimary((*parser).parseRecordConstructor)
	}
	return p.otherAreaKeywordPrimaryAt(n)
}

// otherAreaKeywordPrimaryAt is otherAreaPrimaryAt for a reserved word.
func (p *parser) otherAreaKeywordPrimaryAt(n int) primaryParse {
	t := p.peek(n)
	if k, ok := otherAreaKeywordPrimaries[operatorName(t)]; ok && t.kind == tokWord && k.opens(p.peek(n+1)) {
		return k.parse
	}
	return nil
}

// isLiteralToken reports whether t is a literal token: a number, or a
// character or byte string.
func isLiteralToken(t token) bool {
	return t.kind == tokInteger || t.kind == tokNumber || t.kind == tokString || t.kind == tokByteString
}

// keywordPrimary is a primary of another area's that opens with a reserved
// word: the word, then a token opens accepts.
type keywordPrimary struct {
	opens func(token) bool
	parse primaryParse
}

// otherAreaKeywordPrimaries are the keyword-led alternatives otherAreaPrimaryAt
// dispatches, keyed by the word.
var otherAreaKeywordPrimaries = func() map[string]keywordPrimary {
	anything := func(token) bool { return true }
	paren := func(t token) bool { return isSymbol(t, "(") }
	str := func(t token) bool { return t.kind == tokString }
	aggregate := keywordPrimary{paren, asPrimary((*parser).parseAggregateFunction)}
	list := keywordPrimary{func(t token) bool { return isSymbol(t, "[") }, asPrimary((*parser).parseListValueConstructor)}
	literal := keywordPrimary{anything, unsignedLiteralPrimary}
	temporal := keywordPrimary{str, unsignedLiteralPrimary}
	return map[string]keywordPrimary{
		"TRUE": literal, "FALSE": literal, "UNKNOWN": literal, "NULL": literal,
		"DATE": temporal, "TIME": temporal, "DATETIME": temporal, "TIMESTAMP": temporal, "DURATION": temporal,
		"COUNT": aggregate, "AVG": aggregate, "MAX": aggregate, "MIN": aggregate, "SUM": aggregate,
		"COLLECT_LIST": aggregate, "STDDEV_SAMP": aggregate, "STDDEV_POP": aggregate,
		"PERCENTILE_CONT": aggregate, "PERCENTILE_DISC": aggregate,
		"ELEMENT_ID": {paren, asPrimary((*parser).parseElementIDFunction)},
		"PATH":       {func(t token) bool { return isSymbol(t, "[") }, asPrimary((*parser).parsePathValueConstructor)},
		"RECORD":     {func(t token) bool { return isSymbol(t, "{") }, asPrimary((*parser).parseRecordConstructor)},
		"LIST":       list, "ARRAY": list,
	}
}()

// unsignedLiteralPrimary reads an <unsigned literal> as a primary, through
// <unsigned value specification>.
func unsignedLiteralPrimary(p *parser) (ast.ValueExpression, bindingPower, error) {
	e, err := p.parseUnsignedValueSpecification()
	return e, 0, err
}

// asPrimary adapts a parse function to a primaryRule's parse, which reports the
// level it built: zero, the rule's own.
func asPrimary[N ast.ValueExpression](parse func(*parser) (N, error)) func(*parser) (ast.ValueExpression, bindingPower, error) {
	return func(p *parser) (ast.ValueExpression, bindingPower, error) {
		e, err := widen[ast.ValueExpression](parse(p))
		return e, 0, err
	}
}

// parseValueExpression parses a <value expression>. Areas AGGL, DML, PAT, PROC,
// QLIN and QRES call it.
func (p *parser) parseValueExpression() (ast.ValueExpression, error) {
	return p.expression(setValueExpression)
}

// parseCommonValueExpression parses a <common value expression>. Area PRED
// calls it.
func (p *parser) parseCommonValueExpression() (ast.ValueExpression, error) {
	return p.expression(setCommonValueExpression)
}

// parseAggregatingValueExpression parses an <aggregating value expression>,
// which is a <value expression>. Areas QLIN and QRES call it.
func (p *parser) parseAggregatingValueExpression() (ast.ValueExpression, error) {
	return p.parseValueExpression()
}

// parseReferenceValueExpression parses a <reference value expression>: the
// keyword form of a graph or binding table reference, or a <value expression
// primary>, which each of its four alternatives may be.
func (p *parser) parseReferenceValueExpression() (ast.ValueExpression, error) {
	if p.atBindingTableReferenceKeyword() {
		return p.parseBindingTableReferenceValueExpression()
	}
	return p.parseGraphReferenceValueExpression()
}

// atGraphReferenceKeyword reports whether [ PROPERTY ] GRAPH opens a <graph
// reference value expression> here. GRAPH and PROPERTY are non-reserved, so
// either may also be a variable: GRAPH is the keyword when what follows can
// open a <graph expression> and could not follow a variable
// (referenceOperandAt).
func (p *parser) atGraphReferenceKeyword() bool {
	if p.atKeyword("PROPERTY") && p.peekKeyword(1, "GRAPH") {
		return p.referenceOperandAt(2)
	}
	return p.atKeyword("GRAPH") && p.referenceOperandAt(1)
}

// atBindingTableReferenceKeyword reports whether [ BINDING ] TABLE opens a
// <binding table reference value expression> here, as atGraphReferenceKeyword
// does for GRAPH.
func (p *parser) atBindingTableReferenceKeyword() bool {
	if p.atKeyword("BINDING") && p.peekKeyword(1, "TABLE") {
		return p.referenceOperandAt(2)
	}
	return p.atKeyword("TABLE") && p.referenceOperandAt(1)
}

// referenceOperandKeywords are the reserved words, beyond those
// otherAreaPrimaryAt knows, that open a <graph expression> or a <binding
// table expression> and never follow a complete value expression: the
// predefined graph and schema references, VARIABLE of an <object expression
// primary>, and the keywords that open this area's special cases. LET is left
// out: a <let value expression> is a special case, but a <let statement> may
// follow a value expression that ends a statement, as in LET a = graph LET b
// = 1, and only the IN after its definitions would tell the two apart, so
// GRAPH LET is a variable named graph.
var referenceOperandKeywords = []string{
	"CURRENT_GRAPH", "CURRENT_PROPERTY_GRAPH", "HOME_GRAPH", "HOME_PROPERTY_GRAPH",
	"CURRENT_SCHEMA", "HOME_SCHEMA", "VARIABLE",
	"CASE", "CAST", "COALESCE", "NULLIF", "VALUE", "SESSION_USER",
}

// referenceOperandAt reports whether the token n ahead opens the operand of
// GRAPH or TABLE, so that the word before it is the keyword and not a variable
// (bd gqlc-ie2fj.6.10's decision): a name, a parameter, a literal, a bracket,
// a catalog path, another area's special case (otherAreaPrimaryAt), or one of
// referenceOperandKeywords. Each of those is an error after a variable, save
// a solidus followed by a name, which could also be a division, graph / x:
// the keyword is taken, and a variable named graph divided by x is written
// (graph) / x. A period opens a catalog path only before a solidus, ./g;
// graph.x is a property reference.
func (p *parser) referenceOperandAt(n int) bool {
	t := p.peek(n)
	switch {
	case p.otherAreaPrimaryAt(n) != nil, t.kind == tokWord && isReferenceOperandKeyword(t):
		return true
	case t.kind == tokSymbol:
		return p.referenceOperandSymbolAt(n)
	}
	return t.kind == tokDelimited || t.kind == tokGeneralParameter || t.kind == tokSubstitutedParameter
}

// referenceOperandSymbolAt is referenceOperandAt for a symbol: a bracket, or
// the start of a catalog path.
func (p *parser) referenceOperandSymbolAt(n int) bool {
	t := p.peek(n)
	switch {
	case isSymbol(t, "/"):
		after := p.peek(n + 1)
		return after.kind == tokWord && !isReserved(after.text) || after.kind == tokDelimited
	case isSymbol(t, "."):
		return p.peekSymbol(n+1, "/")
	}
	return isSymbol(t, "(") || isSymbol(t, "{") || isSymbol(t, "..")
}

// isReferenceOperandKeyword reports whether t is one of
// referenceOperandKeywords.
func isReferenceOperandKeyword(t token) bool {
	for _, kw := range referenceOperandKeywords {
		if isKeyword(t, kw) {
			return true
		}
	}
	return false
}

// referenceValuePrimary reads the keyword form of a <reference value
// expression> as a primary at bpReferenceValue.
func (p *parser) referenceValuePrimary() (ast.ValueExpression, bindingPower, error) {
	e, err := p.parseReferenceValueExpression()
	return e, 0, err
}

// parseGraphReferenceValueExpression parses a <graph reference value
// expression>: [ PROPERTY ] GRAPH and a <graph expression>, or a <value
// expression primary>.
func (p *parser) parseGraphReferenceValueExpression() (ast.ValueExpression, error) {
	if !p.atGraphReferenceKeyword() {
		return p.parseValueExpressionPrimary()
	}
	pos := p.pos()
	property := p.acceptKeyword("PROPERTY")
	if _, err := p.expectKeyword("GRAPH"); err != nil {
		return nil, err
	}
	g, err := p.parseGraphExpression()
	if err != nil {
		return nil, err
	}
	return &ast.GraphReferenceValueExpression{Pos: pos, Property: property, Graph: g}, nil
}

// parseBindingTableReferenceValueExpression parses a <binding table reference
// value expression>: [ BINDING ] TABLE and a <binding table expression>, or a
// <value expression primary>. Areas BNUM and QLIN call it.
func (p *parser) parseBindingTableReferenceValueExpression() (ast.ValueExpression, error) {
	if !p.atBindingTableReferenceKeyword() {
		return p.parseValueExpressionPrimary()
	}
	pos := p.pos()
	binding := p.acceptKeyword("BINDING")
	if _, err := p.expectKeyword("TABLE"); err != nil {
		return nil, err
	}
	t, err := p.parseBindingTableExpression()
	if err != nil {
		return nil, err
	}
	return &ast.BindingTableReferenceValueExpression{Pos: pos, Binding: binding, Table: t}, nil
}

// parseNodeReferenceValueExpression parses a <node reference value
// expression>, which is a <value expression primary>. Area AGGL calls it.
func (p *parser) parseNodeReferenceValueExpression() (ast.ValueExpression, error) {
	return p.parseValueExpressionPrimary()
}

// parseEdgeReferenceValueExpression parses an <edge reference value
// expression>, which is a <value expression primary>. Area AGGL calls it.
func (p *parser) parseEdgeReferenceValueExpression() (ast.ValueExpression, error) {
	return p.parseValueExpressionPrimary()
}

// parseRecordExpression parses a <record expression>, which is a <value
// expression primary>. Areas AGGL and BNUM call it.
func (p *parser) parseRecordExpression() (*ast.RecordExpression, error) {
	pos := p.pos()
	e, err := p.parseValueExpressionPrimary()
	if err != nil {
		return nil, err
	}
	return &ast.RecordExpression{Pos: pos, Primary: e}, nil
}

// parseValueExpressionPrimary parses a <value expression primary>: a primary
// and the postfix forms that give one, such as a property reference. Areas
// AGGL, BNUM, PRED, PROC, STR and TEMP call it.
func (p *parser) parseValueExpressionPrimary() (ast.ValueExpression, error) {
	return p.expression(setPrimary)
}

// parenthesizedPrimary is the engine's rule for a <parenthesized value
// expression>, which reports its level by what it encloses
// (parenthesizedLevel): (a = b) is also a <parenthesized boolean value
// expression>, and (a + b) is not. It returns the enclosed expression's node:
// the parentheses have none (ast/vexp.go). It records where they open
// (parenthesized), for startOf and isParenthesized.
func (p *parser) parenthesizedPrimary() (ast.ValueExpression, bindingPower, error) {
	pos := p.pos()
	if err := p.openBracket("("); err != nil {
		return nil, 0, err
	}
	e, level, err := p.expressionAt(setValueExpression)
	if err != nil {
		return nil, 0, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, 0, err
	}
	p.parenthesized(e, pos)
	return e, parenthesizedLevel(level), nil
}

// parseParenthesizedValueExpression parses a <parenthesized value
// expression>. Area PROC calls it.
func (p *parser) parseParenthesizedValueExpression() (ast.ValueExpression, error) {
	e, _, err := p.parenthesizedPrimary()
	if err != nil {
		return nil, err
	}
	return e, nil
}

// parseNonParenthesizedValueExpressionPrimary parses a <non-parenthesized
// value expression primary>: a <value expression primary> that is not a
// <parenthesized value expression>. (a).b is one, a property reference; (a)
// is not. Area BNUM calls it.
func (p *parser) parseNonParenthesizedValueExpressionPrimary() (ast.ValueExpression, error) {
	return p.nonParenthesizedPrimary("non-parenthesized value expression primary")
}

// nonParenthesizedPrimary reads a <value expression primary> and refuses it,
// at its first token, as not the production named name when it is a
// parenthesized expression: one that opens at ( and that no postfix form
// extends.
func (p *parser) nonParenthesizedPrimary(name string) (ast.ValueExpression, error) {
	t := p.tok()
	e, level, err := p.expressionAt(setPrimary)
	if err != nil {
		return nil, err
	}
	if isSymbol(t, "(") && level != bpPostfix {
		return nil, &SyntaxError{Pos: t.pos, Found: t.describe(), Expected: []string{production(name)}}
	}
	return e, nil
}

// parseNonParenthesizedValueExpressionPrimarySpecialCase parses a
// <non-parenthesized value expression primary special case>: a
// <non-parenthesized value expression primary> that is not a bare <binding
// variable reference>. Each of its alternatives' nodes, and no other,
// implements ast.NonParenthesizedValueExpressionPrimarySpecialCase. Area PROC
// calls it.
func (p *parser) parseNonParenthesizedValueExpressionPrimarySpecialCase() (ast.NonParenthesizedValueExpressionPrimarySpecialCase, error) {
	const name = "non-parenthesized value expression primary special case"
	t := p.tok()
	e, err := p.nonParenthesizedPrimary(name)
	if err != nil {
		return nil, err
	}
	s, ok := e.(ast.NonParenthesizedValueExpressionPrimarySpecialCase)
	if !ok {
		return nil, &SyntaxError{Pos: t.pos, Found: t.describe(), Expected: []string{production(name)}}
	}
	return s, nil
}

// atGeneralValueSpecification reports whether a <general value specification>
// opens here: a parameter, $name, or SESSION_USER.
func (p *parser) atGeneralValueSpecification() bool {
	return p.tok().kind == tokGeneralParameter || p.atKeyword("SESSION_USER")
}

// parseValueSpecification parses a <value specification>: a <literal> or a
// <general value specification>.
func (p *parser) parseValueSpecification() (ast.ValueSpecification, error) {
	if p.atGeneralValueSpecification() {
		return widen[ast.ValueSpecification](p.parseGeneralValueSpecification())
	}
	return widen[ast.ValueSpecification](p.parseLiteral())
}

// parseUnsignedValueSpecification parses an <unsigned value specification>:
// an <unsigned literal> or a <general value specification>.
func (p *parser) parseUnsignedValueSpecification() (ast.UnsignedValueSpecification, error) {
	if p.atGeneralValueSpecification() {
		return widen[ast.UnsignedValueSpecification](p.parseGeneralValueSpecification())
	}
	return widen[ast.UnsignedValueSpecification](p.parseUnsignedLiteral())
}

// parseGeneralValueSpecification parses a <general value specification>: a
// <dynamic parameter specification> or SESSION_USER.
func (p *parser) parseGeneralValueSpecification() (ast.GeneralValueSpecification, error) {
	if t := p.tok(); isKeyword(t, "SESSION_USER") {
		p.next()
		return &ast.SessionUser{Pos: t.pos}, nil
	}
	if p.tok().kind != tokGeneralParameter {
		return nil, p.unexpected(production("general value specification"))
	}
	return widen[ast.GeneralValueSpecification](p.parseDynamicParameterSpecification())
}

// parseDynamicParameterSpecification parses a <dynamic parameter
// specification>: a <general parameter reference>.
func (p *parser) parseDynamicParameterSpecification() (*ast.DynamicParameterSpecification, error) {
	pos := p.pos()
	r, err := p.parseGeneralParameterReference()
	if err != nil {
		return nil, err
	}
	return &ast.DynamicParameterSpecification{Pos: pos, Reference: r}, nil
}

// parseNonNegativeIntegerSpecification parses a <non-negative integer
// specification>: an <unsigned integer> or a <dynamic parameter
// specification>. Areas PAT and QLIN call it.
func (p *parser) parseNonNegativeIntegerSpecification() (ast.NonNegativeIntegerSpecification, error) {
	if k := p.tok().kind; k == tokInteger {
		return widen[ast.NonNegativeIntegerSpecification](p.parseUnsignedInteger())
	} else if k == tokGeneralParameter {
		return widen[ast.NonNegativeIntegerSpecification](p.parseDynamicParameterSpecification())
	}
	return nil, p.unexpected(production("non-negative integer specification"))
}

// parseLetValueExpression parses a <let value expression>: LET, a <let
// variable definition list>, IN, a <value expression> and END.
func (p *parser) parseLetValueExpression() (*ast.LetValueExpression, error) {
	t, err := p.expectKeyword("LET")
	if err != nil {
		return nil, err
	}
	if err := p.descend(t); err != nil {
		return nil, err
	}
	defer p.ascend()
	defs, err := p.parseLetVariableDefinitionList()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("IN"); err != nil {
		return nil, err
	}
	e, err := p.parseValueExpression()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("END"); err != nil {
		return nil, err
	}
	return &ast.LetValueExpression{Pos: t.pos, Definitions: defs, Expression: e}, nil
}

// parseValueQueryExpression parses a <value query expression>: VALUE and a
// <nested query specification>.
func (p *parser) parseValueQueryExpression() (*ast.ValueQueryExpression, error) {
	t, err := p.expectKeyword("VALUE")
	if err != nil {
		return nil, err
	}
	q, err := p.parseNestedQuerySpecification()
	if err != nil {
		return nil, err
	}
	return &ast.ValueQueryExpression{Pos: t.pos, Query: q}, nil
}

// atCaseExpression reports whether a <case expression> opens here.
func (p *parser) atCaseExpression() bool {
	return p.atKeyword("CASE") || p.atKeyword("NULLIF") || p.atKeyword("COALESCE")
}

// parseCaseExpression parses a <case expression>: a <case abbreviation> or a
// <case specification>.
func (p *parser) parseCaseExpression() (ast.CaseExpression, error) {
	if p.atKeyword("CASE") {
		return widen[ast.CaseExpression](p.parseCaseSpecification())
	}
	return widen[ast.CaseExpression](p.parseCaseAbbreviation())
}

// parseCaseAbbreviation parses a <case abbreviation>: NULLIF of two value
// expressions, or COALESCE of two or more.
func (p *parser) parseCaseAbbreviation() (ast.CaseAbbreviation, error) {
	t := p.tok()
	coalesce := isKeyword(t, "COALESCE")
	if !coalesce && !isKeyword(t, "NULLIF") {
		return nil, p.unexpected("NULLIF", "COALESCE")
	}
	p.next()
	operands, err := p.caseAbbreviationOperands(coalesce)
	if err != nil {
		return nil, err
	}
	if coalesce {
		return &ast.CoalesceExpression{Pos: t.pos, Expressions: operands}, nil
	}
	return &ast.NullIfExpression{Pos: t.pos, Left: operands[0], Right: operands[1]}, nil
}

// caseAbbreviationOperands reads the parenthesized operands of a <case
// abbreviation>: two value expressions, or for COALESCE two or more.
func (p *parser) caseAbbreviationOperands(coalesce bool) ([]ast.ValueExpression, error) {
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	var operands []ast.ValueExpression
	for len(operands) < 2 || coalesce && p.atSymbol(",") {
		if len(operands) > 0 {
			if _, err := p.expectSymbol(","); err != nil {
				return nil, err
			}
		}
		e, err := p.parseValueExpression()
		if err != nil {
			return nil, err
		}
		operands = append(operands, e)
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return operands, nil
}

// parseCaseSpecification parses a <case specification>: a <searched case>
// when WHEN follows CASE, which no <case operand> can open since WHEN is
// reserved, and a <simple case> otherwise.
func (p *parser) parseCaseSpecification() (ast.CaseSpecification, error) {
	if p.atKeyword("CASE") && p.peekKeyword(1, "WHEN") {
		return widen[ast.CaseSpecification](p.parseSearchedCase())
	}
	return widen[ast.CaseSpecification](p.parseSimpleCase())
}

// parseSimpleCase parses a <simple case>: CASE, a <case operand>, one or more
// <simple when clause>s, an optional <else clause>, and END.
func (p *parser) parseSimpleCase() (*ast.SimpleCase, error) {
	t, err := p.expectKeyword("CASE")
	if err != nil {
		return nil, err
	}
	if err := p.descend(t); err != nil {
		return nil, err
	}
	defer p.ascend()
	operand, err := p.parseCaseOperand()
	if err != nil {
		return nil, err
	}
	c := &ast.SimpleCase{Pos: t.pos, Operand: operand}
	for len(c.Whens) == 0 || p.atKeyword("WHEN") {
		w, err := p.parseSimpleWhenClause()
		if err != nil {
			return nil, err
		}
		c.Whens = append(c.Whens, w)
	}
	if c.Else, err = p.optionalElseClause(); err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("END"); err != nil {
		return nil, err
	}
	return c, nil
}

// parseSearchedCase parses a <searched case>: CASE, one or more <searched
// when clause>s, an optional <else clause>, and END.
func (p *parser) parseSearchedCase() (*ast.SearchedCase, error) {
	t, err := p.expectKeyword("CASE")
	if err != nil {
		return nil, err
	}
	if err := p.descend(t); err != nil {
		return nil, err
	}
	defer p.ascend()
	c := &ast.SearchedCase{Pos: t.pos}
	for len(c.Whens) == 0 || p.atKeyword("WHEN") {
		w, err := p.parseSearchedWhenClause()
		if err != nil {
			return nil, err
		}
		c.Whens = append(c.Whens, w)
	}
	if c.Else, err = p.optionalElseClause(); err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("END"); err != nil {
		return nil, err
	}
	return c, nil
}

// optionalElseClause reads an <else clause> if ELSE opens one, and returns
// nil otherwise.
func (p *parser) optionalElseClause() (*ast.ElseClause, error) {
	if !p.atKeyword("ELSE") {
		return nil, nil
	}
	return p.parseElseClause()
}

// parseSimpleWhenClause parses a <simple when clause>: WHEN, a <when operand
// list>, THEN and a <result>.
func (p *parser) parseSimpleWhenClause() (*ast.SimpleWhenClause, error) {
	t, err := p.expectKeyword("WHEN")
	if err != nil {
		return nil, err
	}
	operands, err := p.parseWhenOperandList()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("THEN"); err != nil {
		return nil, err
	}
	result, err := p.parseResult()
	if err != nil {
		return nil, err
	}
	return &ast.SimpleWhenClause{Pos: t.pos, Operands: operands, Result: result}, nil
}

// parseSearchedWhenClause parses a <searched when clause>: WHEN, a <search
// condition>, THEN and a <result>.
func (p *parser) parseSearchedWhenClause() (*ast.SearchedWhenClause, error) {
	t, err := p.expectKeyword("WHEN")
	if err != nil {
		return nil, err
	}
	cond, err := p.parseSearchCondition()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("THEN"); err != nil {
		return nil, err
	}
	result, err := p.parseResult()
	if err != nil {
		return nil, err
	}
	return &ast.SearchedWhenClause{Pos: t.pos, Condition: cond, Result: result}, nil
}

// parseElseClause parses an <else clause>: ELSE and a <result>.
func (p *parser) parseElseClause() (*ast.ElseClause, error) {
	t, err := p.expectKeyword("ELSE")
	if err != nil {
		return nil, err
	}
	result, err := p.parseResult()
	if err != nil {
		return nil, err
	}
	return &ast.ElseClause{Pos: t.pos, Result: result}, nil
}

// parseCaseOperand parses a <case operand>: a <non-parenthesized value
// expression primary>, which an <element variable reference> is spelled as.
func (p *parser) parseCaseOperand() (ast.ValueExpression, error) {
	return p.parseNonParenthesizedValueExpressionPrimary()
}

// parseWhenOperandList parses a <when operand list>: one or more <when
// operand>s separated by commas.
func (p *parser) parseWhenOperandList() (*ast.WhenOperandList, error) {
	l := &ast.WhenOperandList{Pos: p.pos()}
	for len(l.Operands) == 0 || p.acceptSymbol(",") {
		o, err := p.parseWhenOperand()
		if err != nil {
			return nil, err
		}
		l.Operands = append(l.Operands, o)
	}
	return l, nil
}

// parseWhenOperand parses a <when operand>: the second part of a predicate,
// whose first part is the case operand, or a <non-parenthesized value
// expression primary> the case operand is compared to. A second part opens at
// a <comp op>, at IS, or at the colon of a labeled predicate; after IS [ NOT ]
// the next word says which predicate it is. The double colon of a value type
// predicate stands only after IS [ NOT ], as its <typed>, so a bare :: is no
// when operand.
func (p *parser) parseWhenOperand() (ast.WhenOperand, error) {
	for _, op := range compOps {
		if p.atSymbol(op) {
			return widen[ast.WhenOperand](p.parseComparisonPredicatePart2())
		}
	}
	switch {
	case p.atSymbol(":"):
		return widen[ast.WhenOperand](p.parseLabeledPredicatePart2())
	case p.atKeyword("IS"):
		return p.isWhenOperand()
	}
	pos := p.pos()
	e, err := p.parseNonParenthesizedValueExpressionPrimary()
	if err != nil {
		return nil, err
	}
	return &ast.PrimaryWhenOperand{Pos: pos, Primary: e}, nil
}

// isWhenOperands are the predicate second parts that open with IS [ NOT ],
// keyed by the word after them that says which predicate it is.
var isWhenOperands = map[string]func(*parser) (ast.WhenOperand, error){
	"NULL":        whenOperand((*parser).parseNullPredicatePart2),
	"TYPED":       whenOperand((*parser).parseValueTypePredicatePart2),
	"::":          whenOperand((*parser).parseValueTypePredicatePart2),
	"NORMALIZED":  whenOperand((*parser).parseNormalizedPredicatePart2),
	"NFC":         whenOperand((*parser).parseNormalizedPredicatePart2),
	"NFD":         whenOperand((*parser).parseNormalizedPredicatePart2),
	"NFKC":        whenOperand((*parser).parseNormalizedPredicatePart2),
	"NFKD":        whenOperand((*parser).parseNormalizedPredicatePart2),
	"DIRECTED":    whenOperand((*parser).parseDirectedPredicatePart2),
	"LABELED":     whenOperand((*parser).parseLabeledPredicatePart2),
	"SOURCE":      whenOperand((*parser).parseSourcePredicatePart2),
	"DESTINATION": whenOperand((*parser).parseDestinationPredicatePart2),
}

// whenOperand adapts a predicate second part's parse function to return a
// <when operand>.
func whenOperand[N ast.WhenOperand](parse func(*parser) (N, error)) func(*parser) (ast.WhenOperand, error) {
	return func(p *parser) (ast.WhenOperand, error) { return widen[ast.WhenOperand](parse(p)) }
}

// isWhenOperand reads the predicate second part that opens with IS [ NOT ],
// chosen by the word after them.
func (p *parser) isWhenOperand() (ast.WhenOperand, error) {
	n := 1
	if p.peekKeyword(1, "NOT") {
		n = 2
	}
	if parse, ok := isWhenOperands[operatorName(p.peek(n))]; ok {
		return parse(p)
	}
	return nil, p.unexpectedAhead(n, "NULL", "TYPED", quoteSymbol("::"), "NORMALIZED", "NFC", "NFD", "NFKC", "NFKD", "DIRECTED", "LABELED", "SOURCE", "DESTINATION")
}

// parseResult parses a <result>: a <result expression>, or a <null literal>,
// which is one (the file comment).
func (p *parser) parseResult() (ast.ValueExpression, error) {
	return p.parseResultExpression()
}

// parseResultExpression parses a <result expression>, a <value expression>.
func (p *parser) parseResultExpression() (ast.ValueExpression, error) {
	return p.parseValueExpression()
}

// parseCastSpecification parses a <cast specification>: CAST, then in
// parentheses a <cast operand>, AS and a <cast target>.
func (p *parser) parseCastSpecification() (*ast.CastSpecification, error) {
	t, err := p.expectKeyword("CAST")
	if err != nil {
		return nil, err
	}
	c := &ast.CastSpecification{Pos: t.pos}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	if c.Operand, err = p.parseCastOperand(); err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("AS"); err != nil {
		return nil, err
	}
	if c.Target, err = p.parseCastTarget(); err != nil {
		return nil, err
	}
	return c, p.closeBracket(")")
}

// parseCastOperand parses a <cast operand>: a <value expression>, or a <null
// literal>, which is one (the file comment).
func (p *parser) parseCastOperand() (ast.ValueExpression, error) {
	return p.parseValueExpression()
}

// parseCastTarget parses a <cast target>, a <value type>.
func (p *parser) parseCastTarget() (ast.ValueType, error) {
	return p.parseValueType()
}
