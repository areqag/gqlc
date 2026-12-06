package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area AGGL, bead gqlc-ie2fj.6.11: the aggregate functions, <element_id
// function>, <property reference>, <binding variable reference>, and the path,
// list and record values of ISO 20.
//
// Each of the area's productions that a value expression opens with is a rule
// of the expression engine (expr.go), registered below: the aggregate
// functions, <element_id function>, the list value functions, the three
// constructors and <binding variable reference> as primaries, and <property
// reference>'s . name as a postfix form, whose <property source> is
// setPrimary. A production that is a value expression of one of the engine's
// operand sets is the engine at that set: <list value expression> at
// setStringValueExpression, <path value expression> at
// setPathValueExpression, <numeric value expression>
// at setNumericValueExpression, <value expression primary> (and <path value
// primary>, the reference value expressions) at setPrimary, <list primary> at
// setNumericPrimary, and <value expression> at setValueExpression. The
// primaries build at bpPrimary but for the list value functions, which build
// at bpValueFunction: a <list primary> but not a <value expression primary>,
// so TRIM(l, n).x and TRIM(l, n) IS NULL are errors. The engine's primaries
// are every area's, so those reach other areas' productions through the rules
// those areas register.
//
// Two of ISO's ambiguities are decided here, on the engine's rule that
// primaries must not overlap:
//
//   - TRIM ( opens both a <trim list function> and area STR's <single-character
//     trim function>. A trim list function has a comma at the top level of its
//     parentheses, and a character trim has none outside a bracket, CASE ...
//     END or LET ... END, so atTrimListFunction looks ahead for one; area
//     STR's rule takes TRIM ( when it reports false.
//   - [ and { open both this area's <list value constructor> and <record
//     constructor> and area LIT's <list literal> and <record literal>, whose
//     bodies are the same productions. In a value expression the engine reads
//     the constructor, which is the general case; the literals are reached
//     where ISO names a <literal> outright.

func init() {
	registerPrimary(primaryRule{production: "aggregate function", at: (*parser).atAggregateFunction, parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		return primary(p.parseAggregateFunction())
	}})
	registerPrimary(primaryRule{production: "element_id function", at: func(p *parser) bool {
		return p.atKeyword("ELEMENT_ID") && p.peekSymbol(1, "(")
	}, parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		return primary(p.parseElementIDFunction())
	}})
	registerPrimary(primaryRule{production: "list value function", level: bpValueFunction, at: func(p *parser) bool {
		return p.atTrimListFunction() || p.atElementsFunction()
	}, parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		return primary(p.parseListValueFunction())
	}})
	registerPrimary(primaryRule{production: "list value constructor", at: (*parser).atListValueConstructor, parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		return primary(p.parseListValueConstructor())
	}})
	registerPrimary(primaryRule{production: "path value constructor", at: func(p *parser) bool {
		return p.atKeyword("PATH") && p.peekSymbol(1, "[")
	}, parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		return primary(p.parsePathValueConstructor())
	}})
	registerPrimary(primaryRule{production: "record constructor", at: func(p *parser) bool {
		return p.atKeyword("RECORD") || p.atSymbol("{")
	}, parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		return primary(p.parseRecordConstructor())
	}})
	registerPrimary(primaryRule{
		production: "binding variable reference",
		at:         func(p *parser) bool { t := p.tok(); return t.kind == tokWord && !isReserved(t.text) },
		parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
			return primary(p.parseBindingVariableReference())
		},
		fallback: true,
	})
	registerPostfix(postfixRule{
		production: "property reference",
		bp:         bpPostfix,
		operands:   setPrimary,
		at:         func(p *parser) bool { return p.atSymbol(".") },
		parse:      (*parser).propertyReferenceAfter,
	})
}

// valueExpressionPrimary reads a <value expression primary>: a primary and
// the postfix forms that give a primary, such as a property reference.
func (p *parser) valueExpressionPrimary() (ast.ValueExpression, error) {
	return p.expression(setPrimary)
}

// primary widens a primary's node for a primary rule, which builds at the
// rule's level.
func primary[N ast.Node](n N, err error) (ast.ValueExpression, bindingPower, error) {
	e, err := widen[ast.ValueExpression](n, err)
	return e, 0, err
}

// generalSetFunctionTypes and binarySetFunctionTypes are the keywords of
// <general set function type> and <binary set function type>.
var (
	generalSetFunctionTypes = []string{"AVG", "COUNT", "MAX", "MIN", "SUM", "COLLECT_LIST", "STDDEV_SAMP", "STDDEV_POP"}
	binarySetFunctionTypes  = []string{"PERCENTILE_CONT", "PERCENTILE_DISC"}
)

// atAggregateFunction reports whether an <aggregate function> opens at the
// current token: a set function type, then a left parenthesis.
func (p *parser) atAggregateFunction() bool {
	return (p.atAnyKeyword(generalSetFunctionTypes) || p.atAnyKeyword(binarySetFunctionTypes)) && p.peekSymbol(1, "(")
}

// parseAggregateFunction parses an <aggregate function>: COUNT(*), a general
// set function or a binary set function. Area VEXP calls it.
func (p *parser) parseAggregateFunction() (ast.AggregateFunction, error) {
	switch {
	case p.atKeyword("COUNT") && p.peekSymbol(1, "(") && p.peekSymbol(2, "*"):
		pos := p.pos()
		p.next()
		if err := p.openBracket("("); err != nil {
			return nil, err
		}
		p.next()
		if err := p.closeBracket(")"); err != nil {
			return nil, err
		}
		return &ast.CountAll{Pos: pos}, nil
	case p.atAnyKeyword(binarySetFunctionTypes):
		return widen[ast.AggregateFunction](p.parseBinarySetFunction())
	case p.atAnyKeyword(generalSetFunctionTypes):
		return widen[ast.AggregateFunction](p.parseGeneralSetFunction())
	}
	return nil, p.unexpected(production("aggregate function"))
}

// parseGeneralSetFunction parses a <general set function>.
func (p *parser) parseGeneralSetFunction() (*ast.GeneralSetFunction, error) {
	pos := p.pos()
	typ, err := p.parseGeneralSetFunctionType()
	if err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	f := &ast.GeneralSetFunction{Pos: pos, Type: typ}
	if p.atSetQuantifier() {
		if f.Quantifier, err = p.parseSetQuantifier(); err != nil {
			return nil, err
		}
	}
	if f.Operand, err = p.expression(setValueExpression); err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return f, nil
}

// parseBinarySetFunction parses a <binary set function>.
func (p *parser) parseBinarySetFunction() (*ast.BinarySetFunction, error) {
	pos := p.pos()
	typ, err := p.parseBinarySetFunctionType()
	if err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	f := &ast.BinarySetFunction{Pos: pos, Type: typ}
	if f.Dependent, err = p.parseDependentValueExpression(); err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol(","); err != nil {
		return nil, err
	}
	if f.Independent, err = p.parseIndependentValueExpression(); err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return f, nil
}

// parseGeneralSetFunctionType parses a <general set function type>.
func (p *parser) parseGeneralSetFunctionType() (*ast.GeneralSetFunctionType, error) {
	if !p.atAnyKeyword(generalSetFunctionTypes) {
		return nil, p.unexpected(production("general set function type"))
	}
	t := p.next()
	return &ast.GeneralSetFunctionType{Pos: t.pos, Keyword: asciiUpper(t.text)}, nil
}

// parseBinarySetFunctionType parses a <binary set function type>.
func (p *parser) parseBinarySetFunctionType() (*ast.BinarySetFunctionType, error) {
	if !p.atAnyKeyword(binarySetFunctionTypes) {
		return nil, p.unexpected(production("binary set function type"))
	}
	t := p.next()
	return &ast.BinarySetFunctionType{Pos: t.pos, Keyword: asciiUpper(t.text)}, nil
}

// parseSetQuantifier parses a <set quantifier>: DISTINCT or ALL. Areas QLIN and
// QRES call it.
func (p *parser) parseSetQuantifier() (*ast.SetQuantifier, error) {
	if !p.atSetQuantifier() {
		return nil, p.unexpected(production("set quantifier"))
	}
	t := p.next()
	return &ast.SetQuantifier{Pos: t.pos, Keyword: asciiUpper(t.text)}, nil
}

// parseDependentValueExpression parses a <dependent value expression>: an
// optional set quantifier, then a numeric value expression.
func (p *parser) parseDependentValueExpression() (*ast.DependentValueExpression, error) {
	d := &ast.DependentValueExpression{Pos: p.pos()}
	var err error
	if p.atSetQuantifier() {
		if d.Quantifier, err = p.parseSetQuantifier(); err != nil {
			return nil, err
		}
	}
	if d.Expression, err = p.expression(setNumericValueExpression); err != nil {
		return nil, err
	}
	return d, nil
}

// parseIndependentValueExpression parses an <independent value expression>,
// which is a <numeric value expression>.
func (p *parser) parseIndependentValueExpression() (ast.ValueExpression, error) {
	return p.expression(setNumericValueExpression)
}

// parseElementIDFunction parses an <element_id function>. Area VEXP calls it.
func (p *parser) parseElementIDFunction() (*ast.ElementIDFunction, error) {
	pos := p.pos()
	if _, err := p.expectKeyword("ELEMENT_ID"); err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	v, err := p.parseElementVariableReference()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return &ast.ElementIDFunction{Pos: pos, Variable: v}, nil
}

// parsePropertyReference parses a <property reference>: a property source,
// then a period and a property name. Area VEXP calls it.
//
// The engine reads the source and the . name together, so a.b.c is (a.b).c,
// and what it read is a property reference only when a period followed the
// source.
func (p *parser) parsePropertyReference() (*ast.PropertyReference, error) {
	e, err := p.valueExpressionPrimary()
	if err != nil {
		return nil, err
	}
	ref, ok := e.(*ast.PropertyReference)
	if !ok {
		return nil, p.unexpected(quoteSymbol("."))
	}
	return ref, nil
}

// propertyReferenceAfter reads the . name of a <property reference> whose
// <property source> the engine has read already.
func (p *parser) propertyReferenceAfter(source ast.ValueExpression) (ast.ValueExpression, error) {
	if _, err := p.expectSymbol("."); err != nil {
		return nil, err
	}
	name, err := p.parsePropertyName()
	if err != nil {
		return nil, err
	}
	return &ast.PropertyReference{Pos: p.startOf(source), Source: source, Name: name}, nil
}

// parsePropertySource parses a <property source>: a node or edge reference
// value expression or a record expression. Each of the three is a <value
// expression primary>, and which one is a matter of type, not syntax, so it is
// read as one.
func (p *parser) parsePropertySource() (ast.ValueExpression, error) {
	return p.valueExpressionPrimary()
}

// parseBindingVariableReference parses a <binding variable reference>, which is
// a <binding variable>. Areas DML, LBLQ, QLIN, QRES and VEXP call it.
func (p *parser) parseBindingVariableReference() (*ast.BindingVariableReference, error) {
	v, err := p.parseBindingVariable()
	if err != nil {
		return nil, err
	}
	return &ast.BindingVariableReference{Pos: v.Pos, Variable: v}, nil
}

// setPathValueExpression is <path value expression>: a <path value
// concatenation> or a <path value primary>, which is a <value expression
// primary>. Unlike a <list primary>, it is never a value function.
var setPathValueExpression = setPrimary | levels(bpConcatenation)

// parsePathValueExpression parses a <path value expression>: path value
// primaries joined by ||. Areas BNUM and VEXP call it.
func (p *parser) parsePathValueExpression() (ast.ValueExpression, error) {
	return p.expression(setPathValueExpression)
}

// parsePathValueConcatenation parses a <path value concatenation>: a path
// value expression, ||, and a path value primary. It is a path value
// expression whose last operator is ||.
func (p *parser) parsePathValueConcatenation() (ast.ValueExpression, error) {
	return p.concatenation(setPathValueExpression)
}

// parsePathValueExpression1 parses a <path value expression 1>, which is a
// <path value expression>.
func (p *parser) parsePathValueExpression1() (ast.ValueExpression, error) {
	return p.parsePathValueExpression()
}

// parsePathValuePrimary parses a <path value primary>, which is a <value
// expression primary>.
func (p *parser) parsePathValuePrimary() (ast.ValueExpression, error) {
	return p.valueExpressionPrimary()
}

// concatenation reads a <path value concatenation> or <list concatenation>:
// an expression in s, the path or list value expression set, built at the
// level of ||.
// A primary, a parenthesized concatenation among them, is not one.
func (p *parser) concatenation(s operandSet) (ast.ValueExpression, error) {
	e, level, err := p.expressionAt(s)
	if err != nil {
		return nil, err
	}
	if level != bpConcatenation {
		return nil, p.unexpected(quoteSymbol("||"))
	}
	return e, nil
}

// parsePathValueConstructor parses a <path value constructor>, which is a
// <path value constructor by enumeration>. Area VEXP calls it.
func (p *parser) parsePathValueConstructor() (*ast.PathValueConstructor, error) {
	pos := p.pos()
	e, err := p.parsePathValueConstructorByEnumeration()
	if err != nil {
		return nil, err
	}
	return &ast.PathValueConstructor{Pos: pos, ByEnumeration: e}, nil
}

// parsePathValueConstructorByEnumeration parses a <path value constructor by
// enumeration>: PATH, then a path element list between brackets.
func (p *parser) parsePathValueConstructorByEnumeration() (*ast.PathValueConstructorByEnumeration, error) {
	pos := p.pos()
	if _, err := p.expectKeyword("PATH"); err != nil {
		return nil, err
	}
	if err := p.openBracket("["); err != nil {
		return nil, err
	}
	list, err := p.parsePathElementList()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket("]"); err != nil {
		return nil, err
	}
	return &ast.PathValueConstructorByEnumeration{Pos: pos, Elements: list}, nil
}

// parsePathElementList parses a <path element list>: a start node, then a
// step for each edge and the node it reaches.
func (p *parser) parsePathElementList() (*ast.PathElementList, error) {
	pos := p.pos()
	start, err := p.parsePathElementListStart()
	if err != nil {
		return nil, err
	}
	list := &ast.PathElementList{Pos: pos, Start: start}
	for p.atSymbol(",") {
		step, err := p.parsePathElementListStep()
		if err != nil {
			return nil, err
		}
		list.Steps = append(list.Steps, step)
	}
	return list, nil
}

// parsePathElementListStart parses a <path element list start>, which is a
// <node reference value expression>, itself a <value expression primary>.
func (p *parser) parsePathElementListStart() (ast.ValueExpression, error) {
	return p.valueExpressionPrimary()
}

// parsePathElementListStep parses a <path element list step>: a comma, an
// edge reference value expression, a comma and a node reference value
// expression. Each reference value expression is a <value expression
// primary>.
func (p *parser) parsePathElementListStep() (*ast.PathElementListStep, error) {
	pos := p.pos()
	if _, err := p.expectSymbol(","); err != nil {
		return nil, err
	}
	edge, err := p.valueExpressionPrimary()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol(","); err != nil {
		return nil, err
	}
	node, err := p.valueExpressionPrimary()
	if err != nil {
		return nil, err
	}
	return &ast.PathElementListStep{Pos: pos, Edge: edge, Node: node}, nil
}

// parseListValueExpression parses a <list value expression>: list primaries
// joined by ||. Areas BNUM, QLIN and VEXP call it.
func (p *parser) parseListValueExpression() (ast.ValueExpression, error) {
	return p.expression(setStringValueExpression)
}

// parseListConcatenation parses a <list concatenation>: a list value
// expression, ||, and a list primary. It is a list value expression whose last
// operator is ||.
func (p *parser) parseListConcatenation() (ast.ValueExpression, error) {
	return p.concatenation(setStringValueExpression)
}

// parseListValueExpression1 parses a <list value expression 1>, which is a
// <list value expression>.
func (p *parser) parseListValueExpression1() (ast.ValueExpression, error) {
	return p.parseListValueExpression()
}

// parseListPrimary parses a <list primary>: a list value function or a value
// expression primary. The list value functions are primaries of the engine at
// bpValueFunction, so both are read as one, the set setNumericPrimary.
func (p *parser) parseListPrimary() (ast.ValueExpression, error) {
	return p.expression(setNumericPrimary)
}

// atTrimListFunction reports whether a <trim list function> opens at the
// current token: TRIM and a left parenthesis whose contents have a comma at
// their top level, before the matching right parenthesis. Area STR's
// <single-character trim function> opens with TRIM ( too. Its trim
// specification, trim character string and FROM are not separated by commas,
// and any comma in its operands is nested: in a bracket, or in a <case
// expression> or <let value expression>, which open with CASE and LET and
// close with END without a bracket (commaScan). Input that ends or fails to
// lex first is not a trim list function here, and is left to area STR's
// production to report.
func (p *parser) atTrimListFunction() bool {
	return p.atKeyword("TRIM") && p.peekSymbol(1, "(") && p.topLevelCommaAhead(1)
}

// topLevelCommaAhead reports whether the bracket opened by the token n places
// ahead holds a comma at its top level before it closes, consuming nothing.
func (p *parser) topLevelCommaAhead(n int) bool {
	var s commaScan
	for ; ; n++ {
		if done, found := s.step(p.peek(n)); done {
			return found
		}
	}
}

// commaScan is the state of topLevelCommaAhead: the brackets open, the braces
// among them, and the CASE and LET expressions open outside any brace.
//
// A value expression nests without a bracket in two places only, CASE ... END
// and LET ... IN ... END, and each puts commas at its own top level: a <when
// operand list>, a <let variable definition list>. Inside a brace, LET may also
// open a <let statement>, which has no END, so the keywords are counted only
// while no brace is open; a comma inside a brace is nested anyway.
type commaScan struct {
	depth, braces, keywords int
}

// step reads token t. It reports whether the scan is done, and if so whether
// it found a top-level comma.
func (s *commaScan) step(t token) (done, found bool) {
	switch t.kind {
	case tokEOF, tokError:
		return true, false
	case tokWord:
		s.keyword(asciiUpper(t.text))
	case tokSymbol:
		return s.symbol(t.text)
	default:
	}
	return false, false
}

// symbol reads the symbol sym, as step does.
func (s *commaScan) symbol(sym string) (done, found bool) {
	switch {
	case openingBrackets[sym]:
		s.depth++
		if sym == "{" {
			s.braces++
		}
	case bracketTokens[sym]:
		if sym == "}" {
			s.braces--
		}
		if s.depth--; s.depth == 0 {
			return true, false
		}
	case sym == ",":
		top := s.depth == 1 && s.keywords == 0
		return top, top
	}
	return false, false
}

// keyword counts CASE, LET and END outside any brace.
func (s *commaScan) keyword(kw string) {
	if s.braces > 0 {
		return
	}
	switch kw {
	case "CASE", "LET":
		s.keywords++
	case "END":
		if s.keywords > 0 {
			s.keywords--
		}
	}
}

// atElementsFunction reports whether an <elements function> opens at the
// current token. ELEMENTS is not a reserved word, but a binding variable
// reference is never followed by a left parenthesis.
func (p *parser) atElementsFunction() bool {
	return p.atKeyword("ELEMENTS") && p.peekSymbol(1, "(")
}

// parseListValueFunction parses a <list value function>: a trim list function
// or an elements function.
func (p *parser) parseListValueFunction() (ast.ListValueFunction, error) {
	switch {
	case p.atKeyword("TRIM"):
		return widen[ast.ListValueFunction](p.parseTrimListFunction())
	case p.atKeyword("ELEMENTS"):
		return widen[ast.ListValueFunction](p.parseElementsFunction())
	}
	return nil, p.unexpected(production("list value function"))
}

// parseTrimListFunction parses a <trim list function>: TRIM, then a list value
// expression and a numeric value expression between parentheses.
func (p *parser) parseTrimListFunction() (*ast.TrimListFunction, error) {
	pos := p.pos()
	if _, err := p.expectKeyword("TRIM"); err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	list, err := p.parseListValueExpression()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol(","); err != nil {
		return nil, err
	}
	count, err := p.expression(setNumericValueExpression)
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return &ast.TrimListFunction{Pos: pos, List: list, Count: count}, nil
}

// parseElementsFunction parses an <elements function>: ELEMENTS, then a path
// value expression between parentheses.
func (p *parser) parseElementsFunction() (*ast.ElementsFunction, error) {
	pos := p.pos()
	if _, err := p.expectKeyword("ELEMENTS"); err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	path, err := p.parsePathValueExpression()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return &ast.ElementsFunction{Pos: pos, Path: path}, nil
}

// atListValueConstructor reports whether a <list value constructor> opens at
// the current token: a left bracket, or a list value type name, [ GROUP ]
// LIST or ARRAY.
func (p *parser) atListValueConstructor() bool {
	listName := func(n int) bool { return p.peekKeyword(n, "LIST") || p.peekKeyword(n, "ARRAY") }
	return p.atSymbol("[") || listName(0) || (p.atKeyword("GROUP") && listName(1))
}

// parseListValueConstructor parses a <list value constructor>, which is a
// <list value constructor by enumeration>. Area VEXP calls it.
func (p *parser) parseListValueConstructor() (*ast.ListValueConstructor, error) {
	pos := p.pos()
	e, err := p.parseListValueConstructorByEnumeration()
	if err != nil {
		return nil, err
	}
	return &ast.ListValueConstructor{Pos: pos, ByEnumeration: e}, nil
}

// parseListValueConstructorByEnumeration parses a <list value constructor by
// enumeration>: an optional list value type name, then an optional list
// element list between brackets. Area LIT calls it.
func (p *parser) parseListValueConstructorByEnumeration() (*ast.ListValueConstructorByEnumeration, error) {
	c := &ast.ListValueConstructorByEnumeration{Pos: p.pos()}
	var err error
	if !p.atSymbol("[") {
		if !p.atKeyword("GROUP") && !p.atKeyword("LIST") && !p.atKeyword("ARRAY") {
			return nil, p.unexpected("GROUP", "LIST", "ARRAY", `"["`)
		}
		if c.TypeName, err = p.parseListValueTypeName(); err != nil {
			return nil, err
		}
	}
	if err := p.openBracket("["); err != nil {
		return nil, err
	}
	if !p.atSymbol("]") {
		if c.Elements, err = p.parseListElementList(); err != nil {
			return nil, err
		}
	}
	if err := p.closeBracket("]"); err != nil {
		return nil, err
	}
	return c, nil
}

// parseListElementList parses a <list element list>: list elements separated
// by commas.
func (p *parser) parseListElementList() (*ast.ListElementList, error) {
	list := &ast.ListElementList{Pos: p.pos()}
	for {
		e, err := p.parseListElement()
		if err != nil {
			return nil, err
		}
		list.Elements = append(list.Elements, e)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseListElement parses a <list element>, which is a <value expression>.
func (p *parser) parseListElement() (ast.ValueExpression, error) {
	return p.expression(setValueExpression)
}

// parseRecordConstructor parses a <record constructor>: an optional RECORD,
// then a fields specification. Areas LIT, TEMP and VEXP call it.
func (p *parser) parseRecordConstructor() (*ast.RecordConstructor, error) {
	if !p.atKeyword("RECORD") && !p.atSymbol("{") {
		return nil, p.unexpected("RECORD", `"{"`)
	}
	c := &ast.RecordConstructor{Pos: p.pos(), Record: p.acceptKeyword("RECORD")}
	var err error
	if c.Fields, err = p.parseFieldsSpecification(); err != nil {
		return nil, err
	}
	return c, nil
}

// parseFieldsSpecification parses a <fields specification>: an optional field
// list between braces.
func (p *parser) parseFieldsSpecification() (*ast.FieldsSpecification, error) {
	s := &ast.FieldsSpecification{Pos: p.pos()}
	if err := p.openBracket("{"); err != nil {
		return nil, err
	}
	if !p.atSymbol("}") {
		var err error
		if s.Fields, err = p.parseFieldList(); err != nil {
			return nil, err
		}
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return s, nil
}

// parseFieldList parses a <field list>: fields separated by commas.
func (p *parser) parseFieldList() (*ast.FieldList, error) {
	list := &ast.FieldList{Pos: p.pos()}
	for {
		f, err := p.parseField()
		if err != nil {
			return nil, err
		}
		list.Fields = append(list.Fields, f)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseField parses a <field>: a field name, a colon and a value expression.
func (p *parser) parseField() (*ast.Field, error) {
	name, err := p.parseFieldName()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol(":"); err != nil {
		return nil, err
	}
	value, err := p.expression(setValueExpression)
	if err != nil {
		return nil, err
	}
	return &ast.Field{Pos: name.Pos, Name: name, Value: value}, nil
}
