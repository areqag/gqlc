package parser

import (
	"math/bits"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// The value-expression engine: a precedence-climbing (Pratt) reading of ISO's
// value expressions.
//
// ISO spells each operator level as a left-recursive production of its own,
// <boolean value expression> OR <boolean term>, <numeric value expression> +
// <term> and so on, and splits each level by the type of its operands. A
// recursive-descent parser cannot follow left recursion, and the operand types
// are not syntax, so the engine reads every level at once by binding power and
// builds ast.BinaryExpression and ast.UnaryExpression for the operators.
//
// The engine owns the operators. The primaries, everything an operator
// applies to, belong to the expression areas (VEXP, AGGL, BNUM, STR, TEMP,
// PRED, LIT), and so do the postfix forms that bind to a primary, such as IS
// NULL and the property reference's . name. An area adds one by calling
// registerPrimary or registerPostfix from an init function in its own source
// file, so no two areas edit one list. An area's production such as <numeric
// value expression> is then p.expression of that production's operand set,
// setNumericValueExpression.

// bindingPower is an operator level, loosest first. Each names the ISO
// productions whose operator it is.
type bindingPower int

const (
	// Level 0 is no level, so an operandSet's zero value is empty.
	_ bindingPower = iota
	// bpDisjunction is OR and XOR: <boolean value expression>.
	bpDisjunction
	// bpConjunction is AND: <boolean term>.
	bpConjunction
	// bpNegation is prefix NOT: <boolean factor> ::= [ NOT ] <boolean test>. It
	// applies once, to a boolean test: NOT NOT a and a = NOT b are errors.
	bpNegation
	// bpTest is the postfix truth test, IS [NOT] TRUE, FALSE or UNKNOWN in
	// <boolean test>, which area BNUM registers.
	bpTest
	// bpComparison is the level of the predicates: the comparison operators =
	// <> < > <= >= of <comparison predicate>, and the postfix second parts of
	// the other predicates, such as <null predicate part 2>, which area PRED
	// registers. A comparison does not associate: in a = b = c, and in a IS
	// NULL = b, the left operand of the second operator is a predicate, which a
	// <comparison predicand> is not.
	bpComparison
	// bpReferenceValue is the keyword forms of a <reference value
	// expression>, [ PROPERTY ] GRAPH and [ BINDING ] TABLE, which area VEXP
	// registers. Each is a <common value expression> and no operator's operand
	// but a comparison's: GRAPH g = GRAPH h is a comparison, and GRAPH g || x
	// and NOT TABLE t are errors.
	bpReferenceValue
	// bpConcatenation is ||: <character string concatenation>, <byte string
	// concatenation>, <list concatenation>, <path value concatenation>.
	bpConcatenation
	// bpAdditive is infix + and -: <numeric value expression>, and the datetime
	// and duration additions and subtractions.
	bpAdditive
	// bpMultiplicative is * and /: <term>, <duration term>.
	bpMultiplicative
	// bpSign is prefix + and -: <factor> ::= [ <sign> ] <numeric primary>, and
	// <duration factor>. It applies once, to a primary: - - a and a * + - b are
	// errors.
	bpSign
	// bpValueFunction is a function ISO makes a primary of its type's
	// expressions but not a <value expression primary>: a <numeric value
	// function>, <character string function>, <byte string function>,
	// <datetime value function>, <duration value function> or <list value
	// function>, such as UPPER(a) or ABS(a). So UPPER(a) IS NULL, NOT ABS(a)
	// and UPPER(a).b are errors, while (UPPER(a)) IS NULL is not.
	bpValueFunction
	// bpPostfix is the postfix forms that bind to a primary and give a primary,
	// such as <property reference>'s . name, which area AGGL registers.
	bpPostfix
	// bpParenthesizedValue is a parenthesized expression that is not a
	// <parenthesized boolean value expression>, such as (a + b): a <value
	// expression primary> but not a <boolean predicand>, so NOT (a + b) is an
	// error. parenthesizedLevel gives it.
	bpParenthesizedValue
	// bpPrimary is the level of a primary, as a primary rule reads it, and of a
	// parenthesized boolean value expression. An operand at bpPostfix or
	// tighter is a <value expression primary>.
	bpPrimary
)

// operandSet is a set of levels: the levels an operand may have been built at
// for an operator or postfix form to apply to it. ISO's operand rules are not
// monotone in binding power, so a floor cannot state them: a <boolean
// primary> is a <predicate> or a primary but not a sum, though + binds more
// tightly than a predicate, and the right operand of || is a primary, not a
// <term>. Each set below transcribes one ISO production's alternatives as
// levels. The engine cannot tell operand types apart, so where one operator
// serves several families, as + serves the numeric, datetime and duration
// ones, its set is the union over them.
type operandSet uint32

// levels returns the set of the given levels.
func levels(bps ...bindingPower) operandSet {
	var s operandSet
	for _, bp := range bps {
		s |= 1 << bp
	}
	return s
}

// has reports whether level is in s.
func (s operandSet) has(level bindingPower) bool { return s&(1<<level) != 0 }

// loosest returns the loosest level in s, which the engine climbs from to read
// an operand of s.
func (s operandSet) loosest() bindingPower {
	return bindingPower(bits.TrailingZeros32(uint32(s)))
}

// The operand sets, named for the ISO productions they transcribe. An area
// states a postfix form's operands, or reads one of its own productions with
// expression, by naming one of these.
var (
	// setPrimary is <value expression primary>, and every production that is
	// one or a primary an area registers below bpValueFunction: <path value
	// primary> and <record expression>.
	setPrimary = levels(bpPostfix, bpParenthesizedValue, bpPrimary)
	// setNumericPrimary is <numeric primary>, <character string primary>,
	// <byte string primary>, <datetime primary>, <duration primary> and <list
	// primary>: a <value expression primary> or a value function.
	setNumericPrimary = setPrimary | levels(bpValueFunction)
	// setBooleanPredicand is <boolean predicand>: a <non-parenthesized value
	// expression primary> or a <parenthesized boolean value expression>, so a
	// primary but not (a + b).
	setBooleanPredicand = levels(bpPostfix, bpPrimary)
	// setFactor is <factor> and <duration factor>: [ <sign> ] and a primary.
	setFactor = setNumericPrimary | levels(bpSign)
	// setTerm is <term> and <duration term>.
	setTerm = setFactor | levels(bpMultiplicative)
	// setNumericValueExpression is <numeric value expression>, <datetime value
	// expression> and <duration value expression>.
	setNumericValueExpression = setTerm | levels(bpAdditive)
	// setStringValueExpression is <character string value expression>, <byte
	// string value expression>, <list value expression> and <path value
	// expression>: a concatenation or a primary, never a sum.
	setStringValueExpression = setNumericPrimary | levels(bpConcatenation)
	// setCommonValueExpression is <common value expression>: a numeric,
	// string, datetime, duration, list or path value expression, a <record
	// expression>, or a <reference value expression>.
	setCommonValueExpression = setNumericValueExpression | setStringValueExpression | levels(bpReferenceValue)
	// setComparisonPredicand is <comparison predicand>: a <common value
	// expression> or a <boolean predicand>, never a predicate.
	setComparisonPredicand = setCommonValueExpression | setBooleanPredicand
	// setBooleanPrimary is <boolean primary>: a <predicate> or a <boolean
	// predicand>, never a sum, a concatenation or a parenthesized one.
	setBooleanPrimary = setBooleanPredicand | levels(bpComparison)
	// setBooleanTest is <boolean test>.
	setBooleanTest = setBooleanPrimary | levels(bpTest)
	// setBooleanFactor is <boolean factor>.
	setBooleanFactor = setBooleanTest | levels(bpNegation)
	// setBooleanTerm is <boolean term>.
	setBooleanTerm = setBooleanFactor | levels(bpConjunction)
	// setBooleanValueExpression is <boolean value expression>.
	setBooleanValueExpression = setBooleanTerm | levels(bpDisjunction)
	// setValueExpression is <value expression>: every level.
	setValueExpression = setComparisonPredicand | setBooleanValueExpression
)

// infixOperator is an infix operator of the engine's.
type infixOperator struct {
	// bp is the level the operator binds at, and the level of what it builds.
	bp bindingPower
	// left and right are the operands it admits. A non-associative operator's
	// left set leaves out its own level.
	left, right operandSet
}

// infixOperators are ISO's infix value operators, keyed by spelling; a keyword
// is upper case.
var infixOperators = func() map[string]infixOperator {
	disjunction := infixOperator{bp: bpDisjunction, left: setBooleanValueExpression, right: setBooleanTerm}
	comparison := infixOperator{bp: bpComparison, left: setComparisonPredicand, right: setComparisonPredicand}
	additive := infixOperator{bp: bpAdditive, left: setNumericValueExpression, right: setTerm}
	multiplicative := infixOperator{bp: bpMultiplicative, left: setTerm, right: setFactor}
	return map[string]infixOperator{
		"OR": disjunction, "XOR": disjunction,
		"AND": {bp: bpConjunction, left: setBooleanTerm, right: setBooleanFactor},
		"=":   comparison, "<>": comparison, "<": comparison, ">": comparison, "<=": comparison, ">=": comparison,
		"||": {bp: bpConcatenation, left: setStringValueExpression, right: setNumericPrimary},
		"+":  additive, "-": additive,
		"*": multiplicative, "/": multiplicative,
	}
}()

// prefixOperator is a prefix operator of the engine's.
type prefixOperator struct {
	// bp is the level the operator binds at, and the level of what it builds.
	bp bindingPower
	// operand is the operand it admits.
	operand operandSet
}

// prefixOperators are ISO's prefix value operators: NOT of <boolean factor>,
// and the <sign> of <factor> and <duration factor>.
var prefixOperators = map[string]prefixOperator{
	"NOT": {bp: bpNegation, operand: setBooleanTest},
	"+":   {bp: bpSign, operand: setNumericPrimary}, "-": {bp: bpSign, operand: setNumericPrimary},
}

// primaryRule is a primary an area adds to the engine.
type primaryRule struct {
	// production is the ISO production the rule reads, for diagnostics.
	production string
	// level is the level the primary is built at, and the engine tries the
	// rule only where an operand at that level could stand. The zero value is
	// bpPrimary. A predicate that opens with a keyword, such as <exists
	// predicate>, is bpComparison: it is a <boolean primary> and nothing
	// tighter, so x = EXISTS {...} and - EXISTS {...} are refused at EXISTS.
	// A value function, such as <fold>, is bpValueFunction.
	// <datetime subtraction> is bpAdditive: ISO makes it a <duration value
	// expression> and nothing tighter, so d + DURATION_BETWEEN(a, b) is
	// refused at DURATION_BETWEEN.
	level bindingPower
	// at reports whether the primary opens at the current token. The rules of
	// all areas must not overlap, a fallback rule aside: the first registered
	// that matches is taken, and registration runs in source file order.
	// TestPrimaryRulesDoNotOverlap holds that over a corpus of token
	// sequences, and lists the one rule sanctioned to overlap.
	at func(p *parser) bool
	// parse reads the primary and returns the level it built, or zero for the
	// rule's level. Only a primary that encloses an expression returns another
	// level: a parenthesized expression returns parenthesizedLevel of the level
	// expressionAt reports for the expression inside.
	parse func(p *parser) (ast.ValueExpression, bindingPower, error)
	// fallback defers the rule until every other rule has declined the
	// token, whatever the registration order. It is for a primary that opens
	// at any token of a class others open at too: <binding variable
	// reference> opens at any word that is not reserved, and so do primaries
	// led by a non-reserved word, such as GRAPH or ELEMENTS.
	fallback bool
}

// builds returns the level r builds at, its zero value resolved.
func (r primaryRule) builds() bindingPower {
	if r.level == 0 {
		return bpPrimary
	}
	return r.level
}

// postfixRule is a postfix form an area adds to the engine: something that
// follows a complete operand and extends it, such as IS NULL.
type postfixRule struct {
	production string
	// bp is the level the form binds at, and the level of what it gives:
	// bpTest, bpComparison or bpPostfix.
	bp bindingPower
	// operands is the operands the form admits, one of the sets above: for
	// <normalized predicate> ::= <string value expression> <normalized
	// predicate part 2> it is setStringValueExpression. The zero value is the
	// set ISO gives most forms at bp: setBooleanPrimary for the truth test
	// (<boolean test>), and setPrimary for a predicate's second part (<null
	// predicate> ::= <value expression primary> <null predicate part 2>) and
	// for a postfix primary. So a + b IS NULL and a IS NULL IS NULL are errors.
	operands operandSet
	// at reports whether the form opens at the current token. As for primaries,
	// the rules must not overlap (TestPostfixRulesDoNotOverlap).
	at func(p *parser) bool
	// parse reads the form, given the operand it follows.
	parse func(p *parser, operand ast.ValueExpression) (ast.ValueExpression, error)
}

// admits returns the operands r admits, its zero value resolved.
func (r postfixRule) admits() operandSet {
	switch {
	case r.operands != 0:
		return r.operands
	case r.bp == bpTest:
		return setBooleanPrimary
	default:
		return setPrimary
	}
}

var (
	primaryRules []primaryRule
	postfixRules []postfixRule
)

// registerPrimary adds a primary to the engine. Call it from an init function.
func registerPrimary(r primaryRule) { primaryRules = append(primaryRules, r) }

// registerPostfix adds a postfix form to the engine. Call it from an init
// function.
func registerPostfix(r postfixRule) { postfixRules = append(postfixRules, r) }

// expression reads a value expression in the operand set s:
// expression(setValueExpression) reads a whole <value expression>, and
// expression(setNumericValueExpression) a <numeric value expression>. It
// refuses an expression built at a level outside s at the token after it,
// where an operator that would have brought it into s, such as a comparison
// after NOT a + b, was wanted.
func (p *parser) expression(s operandSet) (ast.ValueExpression, error) {
	e, _, err := p.expressionAt(s)
	return e, err
}

// expressionAt reads as expression does, and returns the level the expression
// was built at, for a primary that encloses one to report its own level from.
func (p *parser) expressionAt(s operandSet) (ast.ValueExpression, bindingPower, error) {
	e, level, err := p.climb(s.loosest())
	if err == nil && !s.has(level) {
		return nil, level, p.unexpected()
	}
	return e, level, err
}

// parenthesizedLevel returns the level of an expression in parentheses, given
// the level inside: bpPrimary for a <parenthesized boolean value expression>,
// which is a <boolean predicand>, and bpParenthesizedValue for any other
// <parenthesized value expression>, such as (a + b), which is not.
func parenthesizedLevel(inside bindingPower) bindingPower {
	if setBooleanValueExpression.has(inside) {
		return bpPrimary
	}
	return bpParenthesizedValue
}

// parenthesized records that e was read in parentheses opening at pos. The
// call for the outermost parentheses comes last, so its position stays.
func (p *parser) parenthesized(e ast.ValueExpression, pos ast.Pos) {
	if p.parenStart == nil {
		p.parenStart = map[ast.ValueExpression]ast.Pos{}
	}
	p.parenStart[e] = pos
}

// isParenthesized reports whether e was read in parentheses, so that (a) is
// not the bare variable a, though both give the same node.
func (p *parser) isParenthesized(e ast.ValueExpression) bool {
	_, ok := p.parenStart[e]
	return ok
}

// startOf returns the position of the first token of an operand: the left
// parenthesis around it if it was read in parentheses, and its own position
// otherwise. A node built on an operand, such as (a + b) * c or (a) IS NULL,
// takes this as its Pos, so that its Pos is its first token as ast/doc.go
// says, though the parentheses have no node (bd gqlc-ie2fj.6.9.1).
func (p *parser) startOf(e ast.ValueExpression) ast.Pos {
	if pos, ok := p.parenStart[e]; ok {
		return pos
	}
	return e.Position()
}

// climb reads a value expression whose operators all bind at least as tightly
// as floor, and returns the level it was built at.
//
// Each operand is built at a level: the level of the operator that built it,
// or bpPrimary for a primary. An operator applies to a left operand only when
// its level is in the operator's left set, so ISO's left-recursive productions
// read left to right (a - b - c is (a - b) - c), a comparison does not
// associate, and a + b AND c is refused at AND. It reads its right operand,
// and a prefix operator its operand, with expression at the operand's set, so
// a || b + c is refused at +, where the right operand of || ends, and NOT a +
// b at the end, where a comparison could still have made a + b a predicate.
//
// The engine recurses only to read a right operand or a prefix operator's
// operand, and each recursion is to a tighter level, so its own depth is
// bounded by the number of levels. Unbounded nesting comes only through the
// primaries, such as a parenthesised expression, which count it with
// openBracket.
func (p *parser) climb(floor bindingPower) (ast.ValueExpression, bindingPower, error) {
	left, level, err := p.prefixExpression(floor)
	if err != nil {
		return nil, level, err
	}
	for {
		var more bool
		if left, level, more, err = p.extend(left, level, floor); err != nil || !more {
			return left, level, err
		}
	}
}

// extend reads one postfix form, or one infix operator and its right operand,
// after left, which was built at level, when one binding at least as tightly
// as floor follows. It reports whether it read one.
func (p *parser) extend(left ast.ValueExpression, level, floor bindingPower) (ast.ValueExpression, bindingPower, bool, error) {
	if r, ok := p.postfixAhead(); ok && r.bp >= floor && r.admits().has(level) {
		e, err := r.parse(p, left)
		return e, r.bp, err == nil, err
	}
	name, op, ok := p.infixAhead()
	if !ok || op.bp < floor {
		return left, level, false, nil
	}
	if !op.left.has(level) {
		return nil, level, false, p.unexpected()
	}
	p.next()
	right, err := p.expression(op.right)
	if err != nil {
		return nil, level, false, err
	}
	return &ast.BinaryExpression{Pos: p.startOf(left), Operator: name, Left: left, Right: right}, op.bp, true, nil
}

// prefixExpression reads a prefix operator that binds at least as tightly as
// floor, and its operand, or a primary. It returns the level it was built at.
func (p *parser) prefixExpression(floor bindingPower) (ast.ValueExpression, bindingPower, error) {
	if name, op, ok := p.prefixAhead(); ok && op.bp >= floor {
		t := p.next()
		operand, err := p.expression(op.operand)
		if err != nil {
			return nil, op.bp, err
		}
		return &ast.UnaryExpression{Pos: t.pos, Operator: name, Operand: operand}, op.bp, nil
	}
	if r, ok := p.primaryAhead(floor); ok {
		e, level, err := r.parse(p)
		if level == 0 {
			level = r.builds()
		}
		return e, level, err
	}
	return nil, bpPrimary, p.unexpected(production("value expression primary"))
}

// operatorName returns the spelling an operator token is keyed by: a symbol as
// written, a word in upper case, or "" for any other token.
func operatorName(t token) string {
	switch t.kind {
	case tokSymbol:
		return t.text
	case tokWord:
		return asciiUpper(t.text)
	default:
		return ""
	}
}

func (p *parser) infixAhead() (string, infixOperator, bool) {
	name := operatorName(p.tok())
	op, ok := infixOperators[name]
	return name, op, ok
}

func (p *parser) prefixAhead() (string, prefixOperator, bool) {
	name := operatorName(p.tok())
	op, ok := prefixOperators[name]
	return name, op, ok
}

// primaryAhead returns the primary rule that opens at the current token and
// builds at floor or tighter: the first registered, a fallback rule only when
// no other matches.
func (p *parser) primaryAhead(floor bindingPower) (primaryRule, bool) {
	for _, fallback := range []bool{false, true} {
		for _, r := range primaryRules {
			if r.fallback == fallback && r.builds() >= floor && r.at(p) {
				return r, true
			}
		}
	}
	return primaryRule{}, false
}

func (p *parser) postfixAhead() (postfixRule, bool) {
	for _, r := range postfixRules {
		if r.at(p) {
			return r, true
		}
	}
	return postfixRule{}, false
}
