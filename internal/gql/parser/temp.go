package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area TEMP, bead gqlc-ie2fj.6.14: the datetime and duration value
// expressions and their functions.
//
// The operators are the engine's (expr.go). Each of this area's operator
// levels is read as expression of its ISO production's operand set, and the
// functions are primaries the engine offers wherever their level may stand:
// the datetime value functions and <duration function> at bpValueFunction,
// since they are alternatives of <datetime primary> and <duration primary> but
// not of <value expression primary>, so CURRENT_DATE IS NULL, NOT CURRENT_DATE
// and CURRENT_DATE.x are refused while (CURRENT_DATE) IS NULL is not; and
// <datetime subtraction> at bpAdditive, since ISO makes it an alternative of
// <duration value expression> and nothing tighter. So DURATION_BETWEEN(a, b)
// + d and DURATION_BETWEEN(a, b) = d are valid, while d + DURATION_BETWEEN(a,
// b), DURATION_BETWEEN(a, b) * 2 and - DURATION_BETWEEN(a, b) are refused, as
// ISO's right operand of + is a <duration term>, its left operand of * a
// <duration term 2> and a sign's operand a <duration primary>.
//
// <duration absolute value function> is spelled as area BNUM's <absolute value
// expression>, ABS and a parenthesised operand, and the engine cannot tell a
// duration operand from a numeric one: both are expression of
// setNumericValueExpression. Primary rules must not overlap, so this area
// registers no rule for ABS; BNUM's reads both, and
// parseDurationAbsoluteValueFunction serves a caller that wants the duration
// reading by name (bd gqlc-ie2fj.6.14 notes).

// setDurationAdditionAndSubtraction is <duration addition and subtraction>: a
// sum, and only a sum.
var setDurationAdditionAndSubtraction = levels(bpAdditive)

// The engine rules of area TEMP. They are variables so that the area's tests
// can run them alone (withRules).
var (
	datetimeValueFunctionRule = primaryRule{
		production: "datetime value function",
		level:      bpValueFunction,
		at:         (*parser).atDatetimeValueFunction,
		parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
			e, err := widen[ast.ValueExpression](p.parseDatetimeValueFunction())
			return e, 0, err
		},
	}
	durationFunctionRule = primaryRule{
		production: "duration function",
		level:      bpValueFunction,
		at:         func(p *parser) bool { return p.atKeyword("DURATION") && p.peekSymbol(1, "(") },
		parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
			e, err := widen[ast.ValueExpression](p.parseDurationFunction())
			return e, 0, err
		},
	}
	datetimeSubtractionRule = primaryRule{
		production: "datetime subtraction",
		level:      bpAdditive,
		at:         func(p *parser) bool { return p.atKeyword("DURATION_BETWEEN") },
		parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
			e, err := widen[ast.ValueExpression](p.parseDatetimeSubtraction())
			return e, 0, err
		},
	}
)

func init() {
	registerPrimary(datetimeValueFunctionRule)
	registerPrimary(durationFunctionRule)
	registerPrimary(datetimeSubtractionRule)
}

// parseDatetimeValueExpression parses a <datetime value expression>: a
// <datetime primary>, a <datetime value expression> plus or minus a <duration
// term>, or a <duration value expression> plus a <datetime primary>. Area VEXP
// calls it.
//
// It reads the chain of + and - itself, rather than as
// expression(setNumericValueExpression), because whether a sum is a datetime
// value expression depends on which operands are primaries, and the tree keeps
// no node for parentheses: x + (a * b) and x + a * b build the same tree. The
// engine reports the level each operand was built at, and that is what tells
// them apart.
//
// An operand that is a <datetime primary> by its syntax (setNumericPrimary)
// may be a datetime. One that is not, a signed or multiplied <duration term>
// or a <datetime subtraction>, is a duration, and so is the sum or difference
// of a duration and a term. A duration is in a datetime value expression only
// as the left operand of a + whose right operand is a <datetime primary>. So
// DURATION_BETWEEN(a, b) + c and DURATION_BETWEEN(a, b) + (x * y) are datetime
// value expressions, and DURATION_BETWEEN(a, b) + x * y, DURATION_BETWEEN(a, b)
// - c and a lone DURATION_BETWEEN(a, b) are refused at the token after them,
// where a + was wanted.
func (p *parser) parseDatetimeValueExpression() (ast.ValueExpression, error) {
	left, datetime, err := p.datetimeOperand()
	if err != nil {
		return nil, err
	}
	for p.atSymbol("+") || p.atSymbol("-") {
		op := p.next()
		right, level, err := p.expressionAt(setTerm)
		if err != nil {
			return nil, err
		}
		// A datetime plus or minus a duration term is a datetime, and a
		// duration plus a datetime primary is one. Anything else is a
		// duration: a duration plus or minus a duration term.
		datetime = datetime || (op.text == "+" && setNumericPrimary.has(level))
		left = &ast.BinaryExpression{Pos: p.startOf(left), Operator: op.text, Left: left, Right: right}
	}
	if !datetime {
		return nil, p.unexpected(quoteSymbol("+"))
	}
	return left, nil
}

// datetimeOperand reads the first operand of a <datetime value expression>,
// and reports whether it may be a datetime: whether it is a <datetime primary>
// by its syntax, rather than a <duration term> that is not one or a <datetime
// subtraction>.
func (p *parser) datetimeOperand() (ast.ValueExpression, bool, error) {
	if p.atKeyword("DURATION_BETWEEN") {
		e, err := p.parseDatetimeSubtraction()
		return e, false, err
	}
	e, level, err := p.expressionAt(setTerm)
	return e, setNumericPrimary.has(level), err
}

// parseDatetimeValueExpression1 parses a <datetime value expression 1>.
func (p *parser) parseDatetimeValueExpression1() (ast.ValueExpression, error) {
	return p.parseDatetimeValueExpression()
}

// parseDatetimeValueExpression2 parses a <datetime value expression 2>.
func (p *parser) parseDatetimeValueExpression2() (ast.ValueExpression, error) {
	return p.parseDatetimeValueExpression()
}

// parseDatetimePrimary parses a <datetime primary>: a <value expression
// primary> or a <datetime value function>, which the engine reads as one of
// its primaries.
func (p *parser) parseDatetimePrimary() (ast.ValueExpression, error) {
	return p.expression(setNumericPrimary)
}

// atDatetimeValueFunction reports whether a <datetime value function> opens at
// the current token. DATE opens one only before a parenthesis: before a
// character string it opens area LIT's <date literal>.
func (p *parser) atDatetimeValueFunction() bool {
	for _, kw := range []string{
		"CURRENT_DATE", "CURRENT_TIME", "ZONED_TIME", "LOCAL_TIME",
		"CURRENT_TIMESTAMP", "ZONED_DATETIME", "LOCAL_TIMESTAMP", "LOCAL_DATETIME",
	} {
		if p.atKeyword(kw) {
			return true
		}
	}
	return p.atKeyword("DATE") && p.peekSymbol(1, "(")
}

// parseDatetimeValueFunction parses a <datetime value function>.
func (p *parser) parseDatetimeValueFunction() (ast.DatetimeValueFunction, error) {
	switch {
	case p.atKeyword("CURRENT_DATE"), p.atKeyword("DATE"):
		return widen[ast.DatetimeValueFunction](p.parseDateFunction())
	case p.atKeyword("CURRENT_TIME"), p.atKeyword("ZONED_TIME"):
		return widen[ast.DatetimeValueFunction](p.parseTimeFunction())
	case p.atKeyword("LOCAL_TIME"):
		return widen[ast.DatetimeValueFunction](p.parseLocaltimeFunction())
	case p.atKeyword("CURRENT_TIMESTAMP"), p.atKeyword("ZONED_DATETIME"):
		return widen[ast.DatetimeValueFunction](p.parseDatetimeFunction())
	case p.atKeyword("LOCAL_TIMESTAMP"), p.atKeyword("LOCAL_DATETIME"):
		return widen[ast.DatetimeValueFunction](p.parseLocaldatetimeFunction())
	}
	return nil, p.unexpected(production("datetime value function"))
}

// temporalFunction reads the two forms of a datetime function other than
// LOCAL_TIME: the keyword current alone, or the keyword named followed by
// parentheses holding parameters if any, which params reads. It returns the
// keyword's token and spelling, and the parameters or nil.
func temporalFunction[N ast.Node](p *parser, current, named string, params func(*parser) (N, error)) (token, string, N, error) {
	var none N
	switch {
	case p.atKeyword(current):
		return p.next(), current, none, nil
	case p.atKeyword(named):
		t := p.next()
		n, err := parenthesizedParameters(p, params)
		return t, named, n, err
	}
	return token{}, "", none, p.unexpected(current, named)
}

// parenthesizedParameters reads ( [ parameters ] ), the parameters by params,
// and returns them or nil.
func parenthesizedParameters[N ast.Node](p *parser, params func(*parser) (N, error)) (N, error) {
	var none N
	if err := p.openBracket("("); err != nil {
		return none, err
	}
	if p.atSymbol(")") {
		return none, p.closeBracket(")")
	}
	n, err := params(p)
	if err != nil {
		return none, err
	}
	return n, p.closeBracket(")")
}

// parseDateFunction parses a <date function>.
func (p *parser) parseDateFunction() (*ast.DateFunction, error) {
	t, name, params, err := temporalFunction(p, "CURRENT_DATE", "DATE", (*parser).parseDateFunctionParameters)
	if err != nil {
		return nil, err
	}
	return &ast.DateFunction{Pos: t.pos, Name: name, Parameters: params}, nil
}

// parseTimeFunction parses a <time function>.
func (p *parser) parseTimeFunction() (*ast.TimeFunction, error) {
	t, name, params, err := temporalFunction(p, "CURRENT_TIME", "ZONED_TIME", (*parser).parseTimeFunctionParameters)
	if err != nil {
		return nil, err
	}
	return &ast.TimeFunction{Pos: t.pos, Name: name, Parameters: params}, nil
}

// parseLocaltimeFunction parses a <localtime function>: LOCAL_TIME, whose
// parentheses are optional.
func (p *parser) parseLocaltimeFunction() (*ast.LocaltimeFunction, error) {
	t, err := p.expectKeyword("LOCAL_TIME")
	if err != nil {
		return nil, err
	}
	n := &ast.LocaltimeFunction{Pos: t.pos}
	if !p.atSymbol("(") {
		return n, nil
	}
	n.Parenthesized = true
	if n.Parameters, err = parenthesizedParameters(p, (*parser).parseTimeFunctionParameters); err != nil {
		return nil, err
	}
	return n, nil
}

// parseDatetimeFunction parses a <datetime function>.
func (p *parser) parseDatetimeFunction() (*ast.DatetimeFunction, error) {
	t, name, params, err := temporalFunction(p, "CURRENT_TIMESTAMP", "ZONED_DATETIME", (*parser).parseDatetimeFunctionParameters)
	if err != nil {
		return nil, err
	}
	return &ast.DatetimeFunction{Pos: t.pos, Name: name, Parameters: params}, nil
}

// parseLocaldatetimeFunction parses a <localdatetime function>.
func (p *parser) parseLocaldatetimeFunction() (*ast.LocaldatetimeFunction, error) {
	t, name, params, err := temporalFunction(p, "LOCAL_TIMESTAMP", "LOCAL_DATETIME", (*parser).parseDatetimeFunctionParameters)
	if err != nil {
		return nil, err
	}
	return &ast.LocaldatetimeFunction{Pos: t.pos, Name: name, Parameters: params}, nil
}

// atCharacterString reports whether a <character string literal> opens at the
// current token: a single-quoted string, or a double-quoted sequence, which
// lexes as a delimited identifier.
func (p *parser) atCharacterString() bool {
	t := p.tok()
	return t.kind == tokString || (t.kind == tokDelimited && t.form == ast.DoubleQuotedIdentifier)
}

// atRecordConstructor reports whether a <record constructor> opens at the
// current token: RECORD, or the brace of its field list.
func (p *parser) atRecordConstructor() bool {
	return p.atKeyword("RECORD") || p.atSymbol("{")
}

// parseDateFunctionParameters parses a <date function parameters>.
func (p *parser) parseDateFunctionParameters() (ast.DateFunctionParameters, error) {
	switch {
	case p.atCharacterString():
		return widen[ast.DateFunctionParameters](p.parseDateString())
	case p.atRecordConstructor():
		return widen[ast.DateFunctionParameters](p.parseRecordConstructor())
	}
	return nil, p.unexpected(production("date function parameters"))
}

// parseTimeFunctionParameters parses a <time function parameters>.
func (p *parser) parseTimeFunctionParameters() (ast.TimeFunctionParameters, error) {
	switch {
	case p.atCharacterString():
		return widen[ast.TimeFunctionParameters](p.parseTimeString())
	case p.atRecordConstructor():
		return widen[ast.TimeFunctionParameters](p.parseRecordConstructor())
	}
	return nil, p.unexpected(production("time function parameters"))
}

// parseDatetimeFunctionParameters parses a <datetime function parameters>.
func (p *parser) parseDatetimeFunctionParameters() (ast.DatetimeFunctionParameters, error) {
	switch {
	case p.atCharacterString():
		return widen[ast.DatetimeFunctionParameters](p.parseDatetimeString())
	case p.atRecordConstructor():
		return widen[ast.DatetimeFunctionParameters](p.parseRecordConstructor())
	}
	return nil, p.unexpected(production("datetime function parameters"))
}

// parseDurationValueExpression parses a <duration value expression>: a
// <duration term>, a sum or a <datetime subtraction>. Area VEXP calls it.
func (p *parser) parseDurationValueExpression() (ast.ValueExpression, error) {
	return p.expression(setNumericValueExpression)
}

// parseDurationValueExpression1 parses a <duration value expression 1>.
func (p *parser) parseDurationValueExpression1() (ast.ValueExpression, error) {
	return p.parseDurationValueExpression()
}

// parseDurationAdditionAndSubtraction parses a <duration addition and
// subtraction>. A <datetime subtraction> is built at the level of a sum, so
// one alone is refused here at the token after it, where + or - was wanted.
func (p *parser) parseDurationAdditionAndSubtraction() (ast.ValueExpression, error) {
	e, err := p.expression(setDurationAdditionAndSubtraction)
	if err != nil {
		return nil, err
	}
	if _, ok := e.(*ast.BinaryExpression); !ok {
		return nil, p.unexpected(quoteSymbol("+"), quoteSymbol("-"))
	}
	return e, nil
}

// parseDatetimeSubtraction parses a <datetime subtraction>: DURATION_BETWEEN,
// its parameters in parentheses, and a <temporal duration qualifier> if one
// follows.
func (p *parser) parseDatetimeSubtraction() (*ast.DatetimeSubtraction, error) {
	t, err := p.expectKeyword("DURATION_BETWEEN")
	if err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	n := &ast.DatetimeSubtraction{Pos: t.pos}
	if n.Parameters, err = p.parseDatetimeSubtractionParameters(); err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	if p.atKeyword("YEAR") || p.atKeyword("DAY") {
		if n.Qualifier, err = p.parseTemporalDurationQualifier(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// parseDatetimeSubtractionParameters parses a <datetime subtraction
// parameters>: two datetime value expressions and a comma between them.
func (p *parser) parseDatetimeSubtractionParameters() (*ast.DatetimeSubtractionParameters, error) {
	pos := p.pos()
	first, err := p.parseDatetimeValueExpression1()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol(","); err != nil {
		return nil, err
	}
	second, err := p.parseDatetimeValueExpression2()
	if err != nil {
		return nil, err
	}
	return &ast.DatetimeSubtractionParameters{Pos: pos, First: first, Second: second}, nil
}

// parseDurationTerm parses a <duration term>: a <duration factor>, or a
// product or quotient of one with a <factor>.
func (p *parser) parseDurationTerm() (ast.ValueExpression, error) {
	return p.expression(setTerm)
}

// parseDurationTerm1 parses a <duration term 1>.
func (p *parser) parseDurationTerm1() (ast.ValueExpression, error) {
	return p.parseDurationTerm()
}

// parseDurationTerm2 parses a <duration term 2>.
func (p *parser) parseDurationTerm2() (ast.ValueExpression, error) {
	return p.parseDurationTerm()
}

// parseDurationFactor parses a <duration factor>: a <duration primary> and a
// sign if any.
func (p *parser) parseDurationFactor() (ast.ValueExpression, error) {
	return p.expression(setFactor)
}

// parseDurationPrimary parses a <duration primary>: a <value expression
// primary> or a <duration value function>.
func (p *parser) parseDurationPrimary() (ast.ValueExpression, error) {
	return p.expression(setNumericPrimary)
}

// parseDurationValueFunction parses a <duration value function>.
func (p *parser) parseDurationValueFunction() (ast.DurationValueFunction, error) {
	switch {
	case p.atKeyword("DURATION"):
		return widen[ast.DurationValueFunction](p.parseDurationFunction())
	case p.atKeyword("ABS"):
		return widen[ast.DurationValueFunction](p.parseDurationAbsoluteValueFunction())
	}
	return nil, p.unexpected("DURATION", "ABS")
}

// parseDurationFunction parses a <duration function>: DURATION and its
// parameters, which are not optional, in parentheses.
func (p *parser) parseDurationFunction() (*ast.DurationFunction, error) {
	t, err := p.expectKeyword("DURATION")
	if err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	n := &ast.DurationFunction{Pos: t.pos}
	if n.Parameters, err = p.parseDurationFunctionParameters(); err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return n, nil
}

// parseDurationFunctionParameters parses a <duration function parameters>.
func (p *parser) parseDurationFunctionParameters() (ast.DurationFunctionParameters, error) {
	switch {
	case p.atCharacterString():
		return widen[ast.DurationFunctionParameters](p.parseDurationString())
	case p.atRecordConstructor():
		return widen[ast.DurationFunctionParameters](p.parseRecordConstructor())
	}
	return nil, p.unexpected(production("duration function parameters"))
}

// parseDurationAbsoluteValueFunction parses a <duration absolute value
// function>: ABS and a duration value expression in parentheses. The engine
// reads ABS through area BNUM's <absolute value expression>, spelled alike
// (the head of this file).
func (p *parser) parseDurationAbsoluteValueFunction() (*ast.DurationAbsoluteValueFunction, error) {
	t, err := p.expectKeyword("ABS")
	if err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	n := &ast.DurationAbsoluteValueFunction{Pos: t.pos}
	if n.Operand, err = p.parseDurationValueExpression(); err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return n, nil
}
