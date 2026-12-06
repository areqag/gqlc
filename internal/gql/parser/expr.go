package parser

import (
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
// value expression> is then p.expression at that production's level.

// bindingPower is an operator level, loosest first. Each names the ISO
// productions whose operator it is.
type bindingPower int

const (
	bpNone bindingPower = iota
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
	// bpPostfix is the postfix forms that bind to a primary and give a primary,
	// such as <property reference>'s . name, which area AGGL registers.
	bpPostfix
	// bpPrimary is the level of a primary, as a primary rule reads it. An
	// operand at bpPostfix or tighter is a <value expression primary>.
	bpPrimary
)

// infixOperator is an infix operator of the engine's.
type infixOperator struct {
	bp             bindingPower
	nonAssociative bool
}

// infixOperators are ISO's infix value operators, keyed by spelling; a keyword
// is upper case.
var infixOperators = map[string]infixOperator{
	"OR": {bp: bpDisjunction}, "XOR": {bp: bpDisjunction},
	"AND": {bp: bpConjunction},
	"=":   {bp: bpComparison, nonAssociative: true}, "<>": {bp: bpComparison, nonAssociative: true},
	"<": {bp: bpComparison, nonAssociative: true}, ">": {bp: bpComparison, nonAssociative: true},
	"<=": {bp: bpComparison, nonAssociative: true}, ">=": {bp: bpComparison, nonAssociative: true},
	"||": {bp: bpConcatenation},
	"+":  {bp: bpAdditive}, "-": {bp: bpAdditive},
	"*": {bp: bpMultiplicative}, "/": {bp: bpMultiplicative},
}

// prefixOperators are ISO's prefix value operators and the level each binds
// its operand at.
var prefixOperators = map[string]bindingPower{"NOT": bpNegation, "+": bpSign, "-": bpSign}

// primaryRule is a primary an area adds to the engine.
type primaryRule struct {
	// production is the ISO production the rule reads, for diagnostics.
	production string
	// at reports whether the primary opens at the current token. The rules of
	// all areas must not overlap: the first registered that matches is taken,
	// and registration runs in source file order.
	at func(p *parser) bool
	// parse reads the primary.
	parse func(p *parser) (ast.ValueExpression, error)
}

// postfixRule is a postfix form an area adds to the engine: something that
// follows a complete operand and extends it, such as IS NULL.
type postfixRule struct {
	production string
	// bp is the level the form binds at, and the level of what it gives:
	// bpTest, bpComparison or bpPostfix.
	bp bindingPower
	// operand is the loosest level the operand may have been built at: for
	// <null predicate> ::= <value expression primary> <null predicate part 2>
	// it is bpPostfix, so a + b IS NULL and a IS NULL IS NULL are errors.
	// bpNone admits any operand the form's bp admits.
	operand bindingPower
	// at reports whether the form opens at the current token. As for primaries,
	// the rules must not overlap.
	at func(p *parser) bool
	// parse reads the form, given the operand it follows.
	parse func(p *parser, operand ast.ValueExpression) (ast.ValueExpression, error)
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

// expression reads a value expression whose operators all bind at least as
// tightly as floor; expression(bpDisjunction) reads a whole <value expression>.
//
// Each operand is built at a level: the level of the operator that built it,
// or bpPrimary for a primary. An operator applies to an operand built at its
// own level or tighter, so ISO's left-recursive productions read left to
// right: a - b - c is (a - b) - c. A non-associative operator wants its left
// operand strictly tighter. A prefix operator reads its operand one level
// tighter than its own, so it does not repeat.
//
// The engine recurses only to read a right operand or a prefix operator's
// operand, and each recursion is to a tighter level, so its own depth is
// bounded by the number of levels. Unbounded nesting comes only through the
// primaries, such as a parenthesised expression, which count it with
// openBracket.
func (p *parser) expression(floor bindingPower) (ast.ValueExpression, error) {
	left, level, err := p.prefixExpression(floor)
	if err != nil {
		return nil, err
	}
	for {
		var more bool
		if left, level, more, err = p.extend(left, level, floor); err != nil || !more {
			return left, err
		}
	}
}

// extend reads one postfix form, or one infix operator and its right operand,
// after left, which was built at level, when one binding at least as tightly
// as floor follows. It reports whether it read one.
func (p *parser) extend(left ast.ValueExpression, level, floor bindingPower) (ast.ValueExpression, bindingPower, bool, error) {
	if r, ok := p.postfixAhead(); ok && r.bp >= floor && level >= r.operand {
		e, err := r.parse(p, left)
		return e, r.bp, err == nil, err
	}
	name, op, ok := p.infixAhead()
	if !ok || op.bp < floor {
		return left, level, false, nil
	}
	if level < op.bp || (op.nonAssociative && level == op.bp) {
		return nil, level, false, p.unexpected()
	}
	p.next()
	right, err := p.expression(op.bp + 1)
	if err != nil {
		return nil, level, false, err
	}
	return &ast.BinaryExpression{Pos: left.Position(), Operator: name, Left: left, Right: right}, op.bp, true, nil
}

// prefixExpression reads a prefix operator that binds at least as tightly as
// floor, and its operand, or a primary. It returns the level it was built at.
func (p *parser) prefixExpression(floor bindingPower) (ast.ValueExpression, bindingPower, error) {
	if name, bp, ok := p.prefixAhead(); ok && bp >= floor {
		t := p.next()
		operand, err := p.expression(bp + 1)
		if err != nil {
			return nil, bp, err
		}
		return &ast.UnaryExpression{Pos: t.pos, Operator: name, Operand: operand}, bp, nil
	}
	for _, r := range primaryRules {
		if r.at(p) {
			e, err := r.parse(p)
			return e, bpPrimary, err
		}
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

func (p *parser) prefixAhead() (string, bindingPower, bool) {
	name := operatorName(p.tok())
	bp, ok := prefixOperators[name]
	return name, bp, ok
}

func (p *parser) postfixAhead() (postfixRule, bool) {
	for _, r := range postfixRules {
		if r.at(p) {
			return r, true
		}
	}
	return postfixRule{}, false
}
