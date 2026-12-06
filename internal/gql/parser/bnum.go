package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area BNUM, bead gqlc-ie2fj.6.12: boolean and numeric value expressions and
// the numeric value functions.
//
// The operator levels are the engine's (expr.go): each of this area's
// productions that is a level, from <boolean value expression> down to
// <boolean predicand> and from <numeric value expression> down to <numeric
// primary>, is expression of the operand set transcribed from it. The area
// adds two things to the engine, from init below:
//
//   - the truth test, IS [NOT] TRUE, FALSE or UNKNOWN of <boolean test>, a
//     postfix form at bpTest whose operand is a <boolean primary>;
//   - the <numeric value function>s, each a keyword and a parenthesised
//     argument list, as one primary.
//
// The area registers no rule for a parenthesis: <parenthesized boolean value
// expression> and area VEXP's <parenthesized value expression> both open at (,
// so the engine reads them as one rule, which reports which of the two it read
// (parenthesizedLevel). parseParenthesizedBooleanValueExpression reads the
// production on its own, for a caller that wants exactly it.

// bnumPrimaryRules and bnumPostfixRules are the rules area BNUM adds to the
// engine. Tests run the engine with them alone (withRules).
var (
	// The numeric value functions are registered at bpValueFunction: ISO
	// makes a <numeric value function> a <numeric primary> but not a <value
	// expression primary>, so not a <boolean predicand> either, and ABS(a)
	// AND b, NOT ABS(a), ABS(a) IS TRUE and ABS(a) IS NULL are refused.
	bnumPrimaryRules = []primaryRule{{
		production: "numeric value function",
		level:      bpValueFunction,
		at:         (*parser).atNumericValueFunction,
		parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
			e, err := p.parseNumericValueFunction()
			return e, 0, err
		},
	}}
	bnumPostfixRules = []postfixRule{{
		production: "boolean test",
		bp:         bpTest,
		operands:   setBooleanPrimary,
		at:         (*parser).atTruthTest,
		parse:      (*parser).readTruthTest,
	}}
)

func init() {
	for _, r := range bnumPrimaryRules {
		registerPrimary(r)
	}
	for _, r := range bnumPostfixRules {
		registerPostfix(r)
	}
}

// parseBooleanValueExpression parses a <boolean value expression>.
func (p *parser) parseBooleanValueExpression() (ast.ValueExpression, error) {
	return p.expression(setBooleanValueExpression)
}

// parseBooleanTerm parses a <boolean term>.
func (p *parser) parseBooleanTerm() (ast.ValueExpression, error) {
	return p.expression(setBooleanTerm)
}

// parseBooleanFactor parses a <boolean factor>.
func (p *parser) parseBooleanFactor() (ast.ValueExpression, error) {
	return p.expression(setBooleanFactor)
}

// parseBooleanTest parses a <boolean test>.
func (p *parser) parseBooleanTest() (ast.ValueExpression, error) {
	return p.expression(setBooleanTest)
}

// parseBooleanPrimary parses a <boolean primary>.
func (p *parser) parseBooleanPrimary() (ast.ValueExpression, error) {
	return p.expression(setBooleanPrimary)
}

// parseBooleanPredicand parses a <boolean predicand>.
func (p *parser) parseBooleanPredicand() (ast.ValueExpression, error) {
	return p.expression(setBooleanPredicand)
}

// parseParenthesizedBooleanValueExpression parses a <parenthesized boolean
// value expression>. Parentheses build no node: the tree is the expression
// inside.
func (p *parser) parseParenthesizedBooleanValueExpression() (ast.ValueExpression, error) {
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	e, err := p.parseBooleanValueExpression()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return e, nil
}

// truthValues are the <truth value>s.
var truthValues = []string{"TRUE", "FALSE", "UNKNOWN"}

// atTruthTest reports whether the truth test of a <boolean test>, IS [NOT]
// <truth value>, opens here. It looks past IS and NOT to the truth value, so
// it does not overlap area PRED's IS forms, such as IS NOT NULL.
func (p *parser) atTruthTest() bool {
	if !p.atKeyword("IS") {
		return false
	}
	n := 1
	if p.peekKeyword(n, "NOT") {
		n++
	}
	for _, v := range truthValues {
		if p.peekKeyword(n, v) {
			return true
		}
	}
	return false
}

// readTruthTest reads IS [NOT] <truth value> after operand, the <boolean
// primary> of a <boolean test>.
func (p *parser) readTruthTest(operand ast.ValueExpression) (ast.ValueExpression, error) {
	if _, err := p.expectKeyword("IS"); err != nil {
		return nil, err
	}
	n := &ast.BooleanTest{Pos: p.startOf(operand), Operand: operand, Not: p.acceptKeyword("NOT")}
	v, err := p.parseTruthValue()
	if err != nil {
		return nil, err
	}
	n.TruthValue = v
	return n, nil
}

// parseTruthValue parses a <truth value>, and returns it in upper case.
func (p *parser) parseTruthValue() (string, error) {
	if !p.atAnyKeyword(truthValues) {
		return "", p.unexpected(truthValues...)
	}
	return asciiUpper(p.next().text), nil
}

// parseNumericValueExpression parses a <numeric value expression>.
func (p *parser) parseNumericValueExpression() (ast.ValueExpression, error) {
	return p.expression(setNumericValueExpression)
}

// parseTerm parses a <term>.
func (p *parser) parseTerm() (ast.ValueExpression, error) {
	return p.expression(setTerm)
}

// parseFactor parses a <factor>.
func (p *parser) parseFactor() (ast.ValueExpression, error) {
	return p.expression(setFactor)
}

// parseNumericPrimary parses a <numeric primary>: a <value expression primary>
// or a <numeric value function>, which the engine reads as a primary at
// bpValueFunction.
func (p *parser) parseNumericPrimary() (ast.ValueExpression, error) {
	return p.expression(setNumericPrimary)
}

// trigonometricFunctionNames are the <trigonometric function name>s.
var trigonometricFunctionNames = []string{
	"SIN", "COS", "TAN", "COT", "SINH", "COSH", "TANH", "ASIN", "ACOS", "ATAN", "DEGREES", "RADIANS",
}

// numericValueFunctions reads each <numeric value function>, keyed by the
// keyword it opens with.
var numericValueFunctions = func() map[string]func(*parser) (ast.ValueExpression, error) {
	m := map[string]func(*parser) (ast.ValueExpression, error){
		"CHAR_LENGTH": (*parser).parseLengthExpression, "CHARACTER_LENGTH": (*parser).parseLengthExpression,
		"BYTE_LENGTH": (*parser).parseLengthExpression, "OCTET_LENGTH": (*parser).parseLengthExpression,
		"PATH_LENGTH": (*parser).parseLengthExpression,
		"CARDINALITY": asValueExpression((*parser).parseCardinalityExpression),
		"SIZE":        asValueExpression((*parser).parseCardinalityExpression),
		"ABS":         asValueExpression((*parser).parseAbsoluteValueExpression),
		"MOD":         asValueExpression((*parser).parseModulusExpression),
		"LOG":         asValueExpression((*parser).parseGeneralLogarithmFunction),
		"LOG10":       asValueExpression((*parser).parseCommonLogarithm),
		"LN":          asValueExpression((*parser).parseNaturalLogarithm),
		"EXP":         asValueExpression((*parser).parseExponentialFunction),
		"POWER":       asValueExpression((*parser).parsePowerFunction),
		"SQRT":        asValueExpression((*parser).parseSquareRoot),
		"FLOOR":       asValueExpression((*parser).parseFloorFunction),
		"CEIL":        asValueExpression((*parser).parseCeilingFunction),
		"CEILING":     asValueExpression((*parser).parseCeilingFunction),
	}
	for _, name := range trigonometricFunctionNames {
		m[name] = asValueExpression((*parser).parseTrigonometricFunction)
	}
	return m
}()

// asValueExpression adapts a parse function returning a node to one returning
// the node as a value expression, through widen.
func asValueExpression[N ast.ValueExpression](parse func(*parser) (N, error)) func(*parser) (ast.ValueExpression, error) {
	return func(p *parser) (ast.ValueExpression, error) { return widen[ast.ValueExpression](parse(p)) }
}

// atNumericValueFunction reports whether a <numeric value function> opens
// here: one of its keywords, then a left paren.
//
// ABS ( opens area TEMP's <duration absolute value function> as well, whose
// argument is a <duration value expression>: the same operand set as a
// <numeric value expression>, so the two are one syntax, which this rule reads
// for both. Area TEMP registers no rule of its own for it, since the first
// rule that matches is taken and the rules must not overlap (expr.go).
func (p *parser) atNumericValueFunction() bool {
	_, ok := numericValueFunctions[operatorName(p.tok())]
	return ok && p.peekSymbol(1, "(")
}

// parseNumericValueFunction parses a <numeric value function>.
func (p *parser) parseNumericValueFunction() (ast.ValueExpression, error) {
	if parse, ok := numericValueFunctions[operatorName(p.tok())]; ok {
		return parse(p)
	}
	return nil, p.unexpected(production("numeric value function"))
}

// parseLengthExpression parses a <length expression>.
func (p *parser) parseLengthExpression() (ast.ValueExpression, error) {
	switch {
	case p.atKeyword("CHAR_LENGTH") || p.atKeyword("CHARACTER_LENGTH"):
		return widen[ast.ValueExpression](p.parseCharLengthExpression())
	case p.atKeyword("BYTE_LENGTH") || p.atKeyword("OCTET_LENGTH"):
		return widen[ast.ValueExpression](p.parseByteLengthExpression())
	case p.atKeyword("PATH_LENGTH"):
		return widen[ast.ValueExpression](p.parsePathLengthExpression())
	}
	return nil, p.unexpected(production("length expression"))
}

// bnumArgument reads ( operand ) after a function's keyword, which the caller has
// consumed, with read reading the operand.
func (p *parser) bnumArgument(read func() (ast.ValueExpression, error)) (ast.ValueExpression, error) {
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	e, err := read()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return e, nil
}

// bnumArguments reads ( first , second ) after a function's keyword, which the
// caller has consumed, with readFirst and readSecond reading the operands.
func (p *parser) bnumArguments(readFirst, readSecond func() (ast.ValueExpression, error)) (first, second ast.ValueExpression, err error) {
	if err = p.openBracket("("); err != nil {
		return nil, nil, err
	}
	if first, err = readFirst(); err != nil {
		return nil, nil, err
	}
	if _, err = p.expectSymbol(","); err != nil {
		return nil, nil, err
	}
	if second, err = readSecond(); err != nil {
		return nil, nil, err
	}
	if err = p.closeBracket(")"); err != nil {
		return nil, nil, err
	}
	return first, second, nil
}

// parseCharLengthExpression parses a <char length expression>.
func (p *parser) parseCharLengthExpression() (*ast.CharLengthExpression, error) {
	if !p.atKeyword("CHAR_LENGTH") && !p.atKeyword("CHARACTER_LENGTH") {
		return nil, p.unexpected("CHAR_LENGTH", "CHARACTER_LENGTH")
	}
	n := &ast.CharLengthExpression{Pos: p.pos(), Character: p.atKeyword("CHARACTER_LENGTH")}
	p.next()
	e, err := p.bnumArgument(p.parseCharacterStringValueExpression)
	if err != nil {
		return nil, err
	}
	n.Operand = e
	return n, nil
}

// parseByteLengthExpression parses a <byte length expression>.
func (p *parser) parseByteLengthExpression() (*ast.ByteLengthExpression, error) {
	if !p.atKeyword("BYTE_LENGTH") && !p.atKeyword("OCTET_LENGTH") {
		return nil, p.unexpected("BYTE_LENGTH", "OCTET_LENGTH")
	}
	n := &ast.ByteLengthExpression{Pos: p.pos(), Octet: p.atKeyword("OCTET_LENGTH")}
	p.next()
	e, err := p.bnumArgument(p.parseByteStringValueExpression)
	if err != nil {
		return nil, err
	}
	n.Operand = e
	return n, nil
}

// parsePathLengthExpression parses a <path length expression>.
func (p *parser) parsePathLengthExpression() (*ast.PathLengthExpression, error) {
	t, err := p.expectKeyword("PATH_LENGTH")
	if err != nil {
		return nil, err
	}
	e, err := p.bnumArgument(p.parsePathValueExpression)
	if err != nil {
		return nil, err
	}
	return &ast.PathLengthExpression{Pos: t.pos, Operand: e}, nil
}

// parseCardinalityExpression parses a <cardinality expression>.
func (p *parser) parseCardinalityExpression() (*ast.CardinalityExpression, error) {
	if !p.atKeyword("CARDINALITY") && !p.atKeyword("SIZE") {
		return nil, p.unexpected("CARDINALITY", "SIZE")
	}
	n := &ast.CardinalityExpression{Pos: p.pos(), Size: p.atKeyword("SIZE")}
	p.next()
	read := p.parseCardinalityExpressionArgument
	if n.Size {
		read = p.parseListValueExpression
	}
	e, err := p.bnumArgument(read)
	if err != nil {
		return nil, err
	}
	n.Argument = e
	return n, nil
}

// parseCardinalityExpressionArgument parses a <cardinality expression
// argument>. Its alternatives are other areas' productions, and three of them,
// a <path value expression>, a <list value expression> and a <record
// expression>, cannot be told apart by syntax: each is a primary, and the
// first two a concatenation as well. So it reads them as one, the union of
// their operand sets, which is setStringValueExpression, and leaves which it
// is to resolution, as the engine does where one operator serves several
// families. The fourth, a <binding table reference value expression>, is read
// by area VEXP when [ BINDING ] TABLE opens its keyword form; otherwise it is
// a <value expression primary>, which the union holds. BINDING and TABLE are
// non-reserved, so either may be a variable: the keyword form opens only
// where a binding table expression follows (atBindingTableReferenceKeyword),
// and CARDINALITY(table || other) is a concatenation (bd gqlc-ie2fj.6.23).
func (p *parser) parseCardinalityExpressionArgument() (ast.ValueExpression, error) {
	if p.atBindingTableReferenceKeyword() {
		return p.parseBindingTableReferenceValueExpression()
	}
	return p.expression(setStringValueExpression)
}

// parseAbsoluteValueExpression parses an <absolute value expression>.
func (p *parser) parseAbsoluteValueExpression() (*ast.AbsoluteValueExpression, error) {
	t, err := p.expectKeyword("ABS")
	if err != nil {
		return nil, err
	}
	e, err := p.bnumArgument(p.parseNumericValueExpression)
	if err != nil {
		return nil, err
	}
	return &ast.AbsoluteValueExpression{Pos: t.pos, Operand: e}, nil
}

// parseModulusExpression parses a <modulus expression>.
func (p *parser) parseModulusExpression() (*ast.ModulusExpression, error) {
	t, err := p.expectKeyword("MOD")
	if err != nil {
		return nil, err
	}
	dividend, divisor, err := p.bnumArguments(p.parseNumericValueExpressionDividend, p.parseNumericValueExpressionDivisor)
	if err != nil {
		return nil, err
	}
	return &ast.ModulusExpression{Pos: t.pos, Dividend: dividend, Divisor: divisor}, nil
}

// parseNumericValueExpressionDividend parses a <numeric value expression
// dividend>.
func (p *parser) parseNumericValueExpressionDividend() (ast.ValueExpression, error) {
	return p.parseNumericValueExpression()
}

// parseNumericValueExpressionDivisor parses a <numeric value expression
// divisor>.
func (p *parser) parseNumericValueExpressionDivisor() (ast.ValueExpression, error) {
	return p.parseNumericValueExpression()
}

// parseTrigonometricFunction parses a <trigonometric function>.
func (p *parser) parseTrigonometricFunction() (*ast.TrigonometricFunction, error) {
	pos := p.pos()
	name, err := p.parseTrigonometricFunctionName()
	if err != nil {
		return nil, err
	}
	e, err := p.bnumArgument(p.parseNumericValueExpression)
	if err != nil {
		return nil, err
	}
	return &ast.TrigonometricFunction{Pos: pos, Name: name, Operand: e}, nil
}

// parseTrigonometricFunctionName parses a <trigonometric function name>, and
// returns it in upper case.
func (p *parser) parseTrigonometricFunctionName() (string, error) {
	if !p.atAnyKeyword(trigonometricFunctionNames) {
		return "", p.unexpected(production("trigonometric function name"))
	}
	return asciiUpper(p.next().text), nil
}

// parseGeneralLogarithmFunction parses a <general logarithm function>.
func (p *parser) parseGeneralLogarithmFunction() (*ast.GeneralLogarithmFunction, error) {
	t, err := p.expectKeyword("LOG")
	if err != nil {
		return nil, err
	}
	base, argument, err := p.bnumArguments(p.parseGeneralLogarithmBase, p.parseGeneralLogarithmArgument)
	if err != nil {
		return nil, err
	}
	return &ast.GeneralLogarithmFunction{Pos: t.pos, Base: base, Argument: argument}, nil
}

// parseGeneralLogarithmBase parses a <general logarithm base>.
func (p *parser) parseGeneralLogarithmBase() (ast.ValueExpression, error) {
	return p.parseNumericValueExpression()
}

// parseGeneralLogarithmArgument parses a <general logarithm argument>.
func (p *parser) parseGeneralLogarithmArgument() (ast.ValueExpression, error) {
	return p.parseNumericValueExpression()
}

// parseCommonLogarithm parses a <common logarithm>.
func (p *parser) parseCommonLogarithm() (*ast.CommonLogarithm, error) {
	t, err := p.expectKeyword("LOG10")
	if err != nil {
		return nil, err
	}
	e, err := p.bnumArgument(p.parseNumericValueExpression)
	if err != nil {
		return nil, err
	}
	return &ast.CommonLogarithm{Pos: t.pos, Operand: e}, nil
}

// parseNaturalLogarithm parses a <natural logarithm>.
func (p *parser) parseNaturalLogarithm() (*ast.NaturalLogarithm, error) {
	t, err := p.expectKeyword("LN")
	if err != nil {
		return nil, err
	}
	e, err := p.bnumArgument(p.parseNumericValueExpression)
	if err != nil {
		return nil, err
	}
	return &ast.NaturalLogarithm{Pos: t.pos, Operand: e}, nil
}

// parseExponentialFunction parses an <exponential function>.
func (p *parser) parseExponentialFunction() (*ast.ExponentialFunction, error) {
	t, err := p.expectKeyword("EXP")
	if err != nil {
		return nil, err
	}
	e, err := p.bnumArgument(p.parseNumericValueExpression)
	if err != nil {
		return nil, err
	}
	return &ast.ExponentialFunction{Pos: t.pos, Operand: e}, nil
}

// parsePowerFunction parses a <power function>.
func (p *parser) parsePowerFunction() (*ast.PowerFunction, error) {
	t, err := p.expectKeyword("POWER")
	if err != nil {
		return nil, err
	}
	base, exponent, err := p.bnumArguments(p.parseNumericValueExpressionBase, p.parseNumericValueExpressionExponent)
	if err != nil {
		return nil, err
	}
	return &ast.PowerFunction{Pos: t.pos, Base: base, Exponent: exponent}, nil
}

// parseNumericValueExpressionBase parses a <numeric value expression base>.
func (p *parser) parseNumericValueExpressionBase() (ast.ValueExpression, error) {
	return p.parseNumericValueExpression()
}

// parseNumericValueExpressionExponent parses a <numeric value expression
// exponent>.
func (p *parser) parseNumericValueExpressionExponent() (ast.ValueExpression, error) {
	return p.parseNumericValueExpression()
}

// parseSquareRoot parses a <square root>.
func (p *parser) parseSquareRoot() (*ast.SquareRoot, error) {
	t, err := p.expectKeyword("SQRT")
	if err != nil {
		return nil, err
	}
	e, err := p.bnumArgument(p.parseNumericValueExpression)
	if err != nil {
		return nil, err
	}
	return &ast.SquareRoot{Pos: t.pos, Operand: e}, nil
}

// parseFloorFunction parses a <floor function>.
func (p *parser) parseFloorFunction() (*ast.FloorFunction, error) {
	t, err := p.expectKeyword("FLOOR")
	if err != nil {
		return nil, err
	}
	e, err := p.bnumArgument(p.parseNumericValueExpression)
	if err != nil {
		return nil, err
	}
	return &ast.FloorFunction{Pos: t.pos, Operand: e}, nil
}

// parseCeilingFunction parses a <ceiling function>.
func (p *parser) parseCeilingFunction() (*ast.CeilingFunction, error) {
	if !p.atKeyword("CEIL") && !p.atKeyword("CEILING") {
		return nil, p.unexpected("CEIL", "CEILING")
	}
	n := &ast.CeilingFunction{Pos: p.pos(), Ceiling: p.atKeyword("CEILING")}
	p.next()
	e, err := p.bnumArgument(p.parseNumericValueExpression)
	if err != nil {
		return nil, err
	}
	n.Operand = e
	return n, nil
}
