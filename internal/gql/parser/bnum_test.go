package parser

import (
	"slices"
	"strconv"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area BNUM's tests, and its registration with the ISO production gate
// (gate_test.go). Area BNUM owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "BNUM", bead: "gqlc-ie2fj.6.12", files: []string{"bnum.go"}, absentRatchet: 0})
}

// bnumVariable stands in for area VEXP's <binding variable reference>
// primary: a word that is not reserved. Its node has no field set but its
// position, so its dump stays the same when another area adds fields.
var bnumVariable = primaryRule{
	production: "binding variable reference",
	at:         func(p *parser) bool { return p.tok().kind == tokWord && !isReserved(p.tok().text) },
	parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		id, err := p.parseRegularIdentifier()
		if err != nil {
			return nil, 0, err
		}
		return &ast.BindingVariableReference{Pos: id.Pos}, 0, nil
	},
}

// withBNUM runs the test with area BNUM's rules and stand-ins for the other
// areas' it needs: variables, parentheses (parenPrimary) and IS NULL (isNull).
func withBNUM(t *testing.T) {
	t.Helper()
	primaries := append(append([]primaryRule{}, bnumPrimaryRules...), bnumVariable, parenPrimary)
	postfixes := append(append([]postfixRule{}, bnumPostfixRules...), isNull)
	withRules(t, primaries, postfixes)
}

// bnumParse adapts a parse function of area BNUM's to testProduction.
func bnumParse[N ast.Node](f func(*parser) (N, error)) func(*parser) (ast.Node, error) {
	return func(p *parser) (ast.Node, error) {
		n, err := f(p)
		if err != nil {
			return nil, err
		}
		return n, nil
	}
}

// TestBNUMRegistered holds that area BNUM's rules are in the engine, not only
// in the lists the tests swap in.
func TestBNUMRegistered(t *testing.T) {
	for _, r := range bnumPrimaryRules {
		if !slices.ContainsFunc(primaryRules, func(g primaryRule) bool { return g.production == r.production }) {
			t.Errorf("primary <%s> is not registered", r.production)
		}
	}
	for _, r := range bnumPostfixRules {
		if !slices.ContainsFunc(postfixRules, func(g postfixRule) bool { return g.production == r.production }) {
			t.Errorf("postfix form <%s> is not registered", r.production)
		}
	}
}

func TestBooleanValueExpression(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseBooleanValueExpression), []productionCase{
		{name: "a variable", src: "a", want: `
			BindingVariableReference @1:1
		`},
		{name: "OR and XOR associate left", src: "a OR b xor c", want: `
			BinaryExpression @1:1
			  Operator: "XOR"
			  Left: BinaryExpression @1:1
			    Operator: "OR"
			    Left: BindingVariableReference @1:1
			    Right: BindingVariableReference @1:6
			  Right: BindingVariableReference @1:12
		`},
		{name: "AND binds tighter than OR", src: "a OR b AND c", want: `
			BinaryExpression @1:1
			  Operator: "OR"
			  Left: BindingVariableReference @1:1
			  Right: BinaryExpression @1:6
			    Operator: "AND"
			    Left: BindingVariableReference @1:6
			    Right: BindingVariableReference @1:12
		`},
		{name: "NOT binds looser than the truth test", src: "NOT a IS TRUE AND b", want: `
			BinaryExpression @1:1
			  Operator: "AND"
			  Left: UnaryExpression @1:1
			    Operator: "NOT"
			    Operand: BooleanTest @1:5
			      Operand: BindingVariableReference @1:5
			      TruthValue: "TRUE"
			  Right: BindingVariableReference @1:19
		`},
		{name: "a comparison is a truth test's operand", src: "a = b IS NOT FALSE", want: `
			BooleanTest @1:1
			  Operand: BinaryExpression @1:1
			    Operator: "="
			    Left: BindingVariableReference @1:1
			    Right: BindingVariableReference @1:5
			  Not: true
			  TruthValue: "FALSE"
		`},
		{name: "a predicate is a truth test's operand", src: "a IS NULL IS UNKNOWN", want: `
			BooleanTest @1:3
			  Operand: UnaryExpression @1:3
			    Operator: "IS NULL"
			    Operand: BindingVariableReference @1:1
			  TruthValue: "UNKNOWN"
		`},
		{name: "a parenthesized boolean value expression", src: "(a OR b) AND c", want: `
			BinaryExpression @1:1
			  Operator: "AND"
			  Left: BinaryExpression @1:2
			    Operator: "OR"
			    Left: BindingVariableReference @1:2
			    Right: BindingVariableReference @1:7
			  Right: BindingVariableReference @1:14
		`},
		{name: "a truth test of a parenthesized boolean value expression", src: "(a OR b) IS TRUE", want: `
			BooleanTest @1:1
			  Operand: BinaryExpression @1:2
			    Operator: "OR"
			    Left: BindingVariableReference @1:2
			    Right: BindingVariableReference @1:7
			  TruthValue: "TRUE"
		`},
		{name: "a sum is not a boolean value expression", src: "a + b", err: `1:6: syntax error: found end of input`},
		{name: "a sum is not a boolean primary", src: "a + b AND c", err: `1:7: syntax error: found "AND"`},
		{name: "a sum is not a truth test's operand", src: "a + b IS TRUE", err: `1:7: syntax error: found "IS"`},
		{name: "a parenthesized sum is not a truth test's operand", src: "(a + b) IS TRUE", err: `1:9: syntax error: found "IS"`},
		{name: "a truth test is not a truth test's operand", src: "a IS TRUE IS FALSE", err: `1:11: syntax error: found "IS", expected end of input`},
		{name: "NOT does not repeat", src: "NOT NOT a", err: `1:5: syntax error: found "NOT", expected <value expression primary>`},
		{name: "a truth value is required", src: "a IS MAYBE", err: `1:3: syntax error: found "IS", expected end of input`},
		{name: "a numeric value function is not a boolean predicand", src: "ABS(a) AND b", err: `1:8: syntax error: found "AND"`},
		{name: "NOT of a numeric value function", src: "NOT ABS(a)", err: `1:11: syntax error: found end of input`},
		{name: "a truth test of a numeric value function", src: "ABS(a) IS TRUE", err: `1:8: syntax error: found "IS"`},
		{name: "a null test of a numeric value function", src: "ABS(a) IS NULL", err: `1:8: syntax error: found "IS"`},
		{name: "a numeric value function compared", src: "ABS(a) = b", want: `
			BinaryExpression @1:1
			  Operator: "="
			  Left: AbsoluteValueExpression @1:1
			    Operand: BindingVariableReference @1:5
			  Right: BindingVariableReference @1:10
		`},
		{name: "a parenthesized numeric value function is a primary", src: "(ABS(a)) IS NULL", want: `
			UnaryExpression @1:10
			  Operator: "IS NULL"
			  Operand: AbsoluteValueExpression @1:2
			    Operand: BindingVariableReference @1:6
		`},
		{name: "OR needs a right operand", src: "a OR", err: `1:5: syntax error: found end of input, expected <value expression primary>`},
	})
}

func TestBooleanTerm(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseBooleanTerm), []productionCase{
		{name: "AND associates left", src: "a AND b AND NOT c", want: `
			BinaryExpression @1:1
			  Operator: "AND"
			  Left: BinaryExpression @1:1
			    Operator: "AND"
			    Left: BindingVariableReference @1:1
			    Right: BindingVariableReference @1:7
			  Right: UnaryExpression @1:13
			    Operator: "NOT"
			    Operand: BindingVariableReference @1:17
		`},
		{name: "OR is not in a term", src: "a OR b", err: `1:3: syntax error: found "OR", expected end of input`},
	})
}

func TestBooleanFactor(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseBooleanFactor), []productionCase{
		{name: "NOT and a truth test", src: "not a is not true", want: `
			UnaryExpression @1:1
			  Operator: "NOT"
			  Operand: BooleanTest @1:5
			    Operand: BindingVariableReference @1:5
			    Not: true
			    TruthValue: "TRUE"
		`},
		{name: "AND is not in a factor", src: "a AND b", err: `1:3: syntax error: found "AND", expected end of input`},
		{name: "NOT of a sum", src: "NOT a + b", err: `1:10: syntax error: found end of input`},
	})
}

func TestBooleanTest(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseBooleanTest), []productionCase{
		{name: "IS FALSE", src: "a IS FALSE", want: `
			BooleanTest @1:1
			  Operand: BindingVariableReference @1:1
			  TruthValue: "FALSE"
		`},
		{name: "IS NOT UNKNOWN", src: "a IS NOT UNKNOWN", want: `
			BooleanTest @1:1
			  Operand: BindingVariableReference @1:1
			  Not: true
			  TruthValue: "UNKNOWN"
		`},
		{name: "a boolean primary alone", src: "a", want: `
			BindingVariableReference @1:1
		`},
		{name: "NOT is not in a test", src: "NOT a", err: `1:1: syntax error: found "NOT", expected <value expression primary>`},
	})
}

func TestTruthValue(t *testing.T) {
	// The row's node is the test's own, a truth test with no operand, which no
	// production builds: the printer owes it nothing (standInRules).
	useStandInRules(t)
	testProduction(t, func(p *parser) (*ast.BooleanTest, error) {
		v, err := p.parseTruthValue()
		if err != nil {
			return nil, err
		}
		return &ast.BooleanTest{TruthValue: v}, nil
	}, []productionCase{
		{name: "TRUE", src: "TRUE", want: `
			BooleanTest @0:0
			  TruthValue: "TRUE"
		`},
		{name: "any case", src: "Unknown", want: `
			BooleanTest @0:0
			  TruthValue: "UNKNOWN"
		`},
		{name: "FALSE", src: "false", want: `
			BooleanTest @0:0
			  TruthValue: "FALSE"
		`},
		{name: "not a truth value", src: "NULL", err: `1:1: syntax error: found "NULL", expected TRUE, FALSE or UNKNOWN`},
	})
}

func TestBooleanPrimary(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseBooleanPrimary), []productionCase{
		{name: "a comparison", src: "a <> b", want: `
			BinaryExpression @1:1
			  Operator: "<>"
			  Left: BindingVariableReference @1:1
			  Right: BindingVariableReference @1:6
		`},
		{name: "a predicand", src: "a", want: `
			BindingVariableReference @1:1
		`},
		{name: "a truth test is not a primary", src: "a IS TRUE", err: `1:3: syntax error: found "IS", expected end of input`},
		{name: "a sum is not a primary", src: "a + b", err: `1:6: syntax error: found end of input`},
	})
}

func TestBooleanPredicand(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseBooleanPredicand), []productionCase{
		{name: "a non-parenthesized primary", src: "a", want: `
			BindingVariableReference @1:1
		`},
		{name: "a parenthesized boolean value expression", src: "(a AND b)", want: `
			BinaryExpression @1:2
			  Operator: "AND"
			  Left: BindingVariableReference @1:2
			  Right: BindingVariableReference @1:8
		`},
		{name: "a parenthesized sum", src: "(a + b)", err: `1:8: syntax error: found end of input`},
		{name: "a comparison", src: "a = b", err: `1:3: syntax error: found "=", expected end of input`},
	})
}

func TestParenthesizedBooleanValueExpression(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseParenthesizedBooleanValueExpression), []productionCase{
		{name: "a disjunction", src: "(a OR NOT b)", want: `
			BinaryExpression @1:2
			  Operator: "OR"
			  Left: BindingVariableReference @1:2
			  Right: UnaryExpression @1:7
			    Operator: "NOT"
			    Operand: BindingVariableReference @1:11
		`},
		{name: "nested", src: "((a))", want: `
			BindingVariableReference @1:3
		`},
		{name: "a sum inside", src: "(a + b)", err: `1:7: syntax error: found ")"`},
		{name: "no left paren", src: "a", err: `1:1: syntax error: found "a", expected "("`},
		{name: "unclosed", src: "(a AND b", err: `1:9: syntax error: found end of input, expected ")"`},
		{name: "too deep", src: "((a))", opts: []Option{MaxDepth(1)}, err: `1:2: syntax error: brackets nested too deep: found "("`},
	})
}

func TestNumericValueExpression(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseNumericValueExpression), []productionCase{
		{name: "+ and - associate left", src: "a - b + c", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: BinaryExpression @1:1
			    Operator: "-"
			    Left: BindingVariableReference @1:1
			    Right: BindingVariableReference @1:5
			  Right: BindingVariableReference @1:9
		`},
		{name: "* binds tighter than +", src: "a + b * c", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: BindingVariableReference @1:1
			  Right: BinaryExpression @1:5
			    Operator: "*"
			    Left: BindingVariableReference @1:5
			    Right: BindingVariableReference @1:9
		`},
		{name: "a sign on a factor", src: "-a / +b", want: `
			BinaryExpression @1:1
			  Operator: "/"
			  Left: UnaryExpression @1:1
			    Operator: "-"
			    Operand: BindingVariableReference @1:2
			  Right: UnaryExpression @1:6
			    Operator: "+"
			    Operand: BindingVariableReference @1:7
		`},
		{name: "functions as operands", src: "ABS(a) + SQRT(b * c)", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: AbsoluteValueExpression @1:1
			    Operand: BindingVariableReference @1:5
			  Right: SquareRoot @1:10
			    Operand: BinaryExpression @1:15
			      Operator: "*"
			      Left: BindingVariableReference @1:15
			      Right: BindingVariableReference @1:19
		`},
		{name: "a parenthesized sum is a primary", src: "(a + b) * c", want: `
			BinaryExpression @1:1
			  Operator: "*"
			  Left: BinaryExpression @1:2
			    Operator: "+"
			    Left: BindingVariableReference @1:2
			    Right: BindingVariableReference @1:6
			  Right: BindingVariableReference @1:11
		`},
		{name: "signed numeric value functions as factors", src: "-ABS(a) * SQRT(b)", want: `
			BinaryExpression @1:1
			  Operator: "*"
			  Left: UnaryExpression @1:1
			    Operator: "-"
			    Operand: AbsoluteValueExpression @1:2
			      Operand: BindingVariableReference @1:6
			  Right: SquareRoot @1:11
			    Operand: BindingVariableReference @1:16
		`},
		{name: "a sign does not repeat", src: "- - a", err: `1:3: syntax error: found "-", expected <value expression primary>`},
		{name: "a comparison is not numeric", src: "a + b = c", err: `1:7: syntax error: found "=", expected end of input`},
		{name: "a boolean operand", src: "a + NOT b", err: `1:5: syntax error: found "NOT", expected <value expression primary>`},
		{name: "a missing operand", src: "a *", err: `1:4: syntax error: found end of input, expected <value expression primary>`},
	})
}

func TestTerm(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseTerm), []productionCase{
		{name: "* and / associate left", src: "a / b * -c", want: `
			BinaryExpression @1:1
			  Operator: "*"
			  Left: BinaryExpression @1:1
			    Operator: "/"
			    Left: BindingVariableReference @1:1
			    Right: BindingVariableReference @1:5
			  Right: UnaryExpression @1:9
			    Operator: "-"
			    Operand: BindingVariableReference @1:10
		`},
		{name: "+ is not in a term", src: "a + b", err: `1:3: syntax error: found "+", expected end of input`},
	})
}

func TestFactor(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseFactor), []productionCase{
		{name: "a sign", src: "-FLOOR(a)", want: `
			UnaryExpression @1:1
			  Operator: "-"
			  Operand: FloorFunction @1:2
			    Operand: BindingVariableReference @1:8
		`},
		{name: "no sign", src: "a", want: `
			BindingVariableReference @1:1
		`},
		{name: "* is not in a factor", src: "a * b", err: `1:3: syntax error: found "*", expected end of input`},
	})
}

func TestNumericPrimary(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseNumericPrimary), []productionCase{
		{name: "a value expression primary", src: "a", want: `
			BindingVariableReference @1:1
		`},
		{name: "a numeric value function", src: "exp(a)", want: `
			ExponentialFunction @1:1
			  Operand: BindingVariableReference @1:5
		`},
		{name: "a sign is not in a primary", src: "-a", err: `1:1: syntax error: found "-", expected <value expression primary>`},
	})
}

// numericFunctionCases are rows for the <numeric value function>s whose
// arguments are this area's own productions, each with the source as written.
func numericFunctionCases() []productionCase {
	return []productionCase{
		{name: "ABS", src: "ABS(a)", want: `
			AbsoluteValueExpression @1:1
			  Operand: BindingVariableReference @1:5
		`},
		{name: "MOD", src: "MOD(a, b + c)", want: `
			ModulusExpression @1:1
			  Dividend: BindingVariableReference @1:5
			  Divisor: BinaryExpression @1:8
			    Operator: "+"
			    Left: BindingVariableReference @1:8
			    Right: BindingVariableReference @1:12
		`},
		{name: "LOG", src: "LOG(a, b)", want: `
			GeneralLogarithmFunction @1:1
			  Base: BindingVariableReference @1:5
			  Argument: BindingVariableReference @1:8
		`},
		{name: "LOG10", src: "LOG10(a)", want: `
			CommonLogarithm @1:1
			  Operand: BindingVariableReference @1:7
		`},
		{name: "LN", src: "LN(a)", want: `
			NaturalLogarithm @1:1
			  Operand: BindingVariableReference @1:4
		`},
		{name: "EXP", src: "EXP(a)", want: `
			ExponentialFunction @1:1
			  Operand: BindingVariableReference @1:5
		`},
		{name: "POWER", src: "POWER(a, -b)", want: `
			PowerFunction @1:1
			  Base: BindingVariableReference @1:7
			  Exponent: UnaryExpression @1:10
			    Operator: "-"
			    Operand: BindingVariableReference @1:11
		`},
		{name: "SQRT", src: "SQRT(a)", want: `
			SquareRoot @1:1
			  Operand: BindingVariableReference @1:6
		`},
		{name: "FLOOR", src: "FLOOR(a)", want: `
			FloorFunction @1:1
			  Operand: BindingVariableReference @1:7
		`},
		{name: "CEIL", src: "CEIL(a)", want: `
			CeilingFunction @1:1
			  Operand: BindingVariableReference @1:6
		`},
		{name: "CEILING", src: "CEILING(a)", want: `
			CeilingFunction @1:1
			  Ceiling: true
			  Operand: BindingVariableReference @1:9
		`},
		{name: "a keyword in lower case", src: "sqrt(a)", want: `
			SquareRoot @1:1
			  Operand: BindingVariableReference @1:6
		`},
		{name: "nested", src: "ABS(MOD(a, b))", want: `
			AbsoluteValueExpression @1:1
			  Operand: ModulusExpression @1:5
			    Dividend: BindingVariableReference @1:9
			    Divisor: BindingVariableReference @1:12
		`},
		{name: "a boolean argument", src: "ABS(a OR b)", err: `1:7: syntax error: found "OR", expected ")"`},
		{name: "a comparison argument", src: "SQRT(a = b)", err: `1:8: syntax error: found "=", expected ")"`},
		{name: "no argument", src: "ABS()", err: `1:5: syntax error: found ")", expected <value expression primary>`},
		{name: "one argument of two", src: "MOD(a)", err: `1:6: syntax error: found ")", expected ","`},
		{name: "three arguments of two", src: "POWER(a, b, c)", err: `1:11: syntax error: found ",", expected ")"`},
		{name: "unclosed", src: "LN(a", err: `1:5: syntax error: found end of input, expected ")"`},
		{name: "too deep", src: "ABS(ABS(a))", opts: []Option{MaxDepth(1)}, err: `1:8: syntax error: brackets nested too deep: found "("`},
	}
}

func TestNumericValueFunction(t *testing.T) {
	withBNUM(t)
	cases := numericFunctionCases()
	// The <trigonometric function name>s, written out from ISO rather than
	// read from trigonometricFunctionNames, so a wrong transcription goes red.
	for _, name := range []string{"SIN", "COS", "TAN", "COT", "SINH", "COSH", "TANH", "ASIN", "ACOS", "ATAN", "DEGREES", "RADIANS"} {
		cases = append(cases, productionCase{name: name, src: name + "(a)", want: `
			TrigonometricFunction @1:1
			  Name: "` + name + `"
			  Operand: BindingVariableReference @1:` + strconv.Itoa(len(name)+2) + `
		`})
	}
	cases = append(cases, productionCase{name: "not a function", src: "a", err: `1:1: syntax error: found "a", expected <numeric value function>`})
	testProduction(t, bnumParse((*parser).parseNumericValueFunction), cases)
}

// TestLengthAndCardinality holds the <numeric value function>s whose
// arguments are other areas' productions: a row whose area has not landed
// names the stub it reaches today, and states its result once that area
// lands, its prefix running past the synonym flag so the flag's absence is
// checked too.
func TestLengthAndCardinality(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseNumericValueFunction), []productionCase{
		{name: "CHAR_LENGTH", src: "CHAR_LENGTH(a)", want: `
			CharLengthExpression @1:1
			  Operand: BindingVariableReference @1:13
		`},
		{name: "CHARACTER_LENGTH", src: "CHARACTER_LENGTH(a)", want: `
			CharLengthExpression @1:1
			  Character: true
			  Operand: BindingVariableReference @1:18
		`},
		{name: "BYTE_LENGTH", src: "BYTE_LENGTH(a)", want: `
			ByteLengthExpression @1:1
			  Operand: BindingVariableReference @1:13
		`},
		{name: "OCTET_LENGTH", src: "OCTET_LENGTH(a)", want: `
			ByteLengthExpression @1:1
			  Octet: true
			  Operand: BindingVariableReference @1:14
		`},
		{name: "PATH_LENGTH", src: "PATH_LENGTH(a)", want: `
			PathLengthExpression @1:1
			  Operand: BindingVariableReference @1:13
		`},
		{name: "PATH_LENGTH of a concatenation", src: "PATH_LENGTH(a || b)", want: `
			PathLengthExpression @1:1
			  Operand: BinaryExpression @1:13
			    Operator: "||"
			    Left: BindingVariableReference @1:13
			    Right: BindingVariableReference @1:18
		`},
		{name: "PATH_LENGTH of a sum", src: "PATH_LENGTH(a + b)", err: `1:18: syntax error: found ")"`},
		{name: "SIZE", src: "SIZE(a)", want: `
			CardinalityExpression @1:1
			  Size: true
			  Argument: BindingVariableReference @1:6
		`},
		{name: "SIZE of a concatenation", src: "SIZE(a || b)", want: `
			CardinalityExpression @1:1
			  Size: true
			  Argument: BinaryExpression @1:6
			    Operator: "||"
			    Left: BindingVariableReference @1:6
			    Right: BindingVariableReference @1:11
		`},
		{name: "SIZE of a sum", src: "SIZE(a + b)", err: `1:11: syntax error: found ")"`},
		{
			name: "CARDINALITY of a binding table", src: "CARDINALITY(TABLE t)", want: "CardinalityExpression @1:1\n  Argument: BindingTableReferenceValueExpression @1:13",
			pending: []string{"1:13: ISO production <binding table reference value expression> is not implemented"},
		},
		{
			name: "CARDINALITY of BINDING TABLE", src: "CARDINALITY(BINDING TABLE t)", want: "CardinalityExpression @1:1\n  Argument: BindingTableReferenceValueExpression @1:13",
			pending: []string{"1:13: ISO production <binding table reference value expression> is not implemented"},
		},
		// TABLE is non-reserved: before || it is a variable (bd gqlc-ie2fj.6.23).
		{name: "CARDINALITY of a concatenation of a variable named table", src: "CARDINALITY(table || other)", want: `
			CardinalityExpression @1:1
			  Argument: BinaryExpression @1:13
			    Operator: "||"
			    Left: BindingVariableReference @1:13
			    Right: BindingVariableReference @1:22
		`},
		{name: "CHAR_LENGTH of a concatenation", src: "CHAR_LENGTH(a || b)", want: `
			CharLengthExpression @1:1
			  Operand: BinaryExpression @1:13
			    Operator: "||"
			    Left: BindingVariableReference @1:13
			    Right: BindingVariableReference @1:18
		`},
		{name: "CHAR_LENGTH of a sum", src: "CHAR_LENGTH(a + b)", err: `1:18: syntax error: found ")"`},
		{name: "BYTE_LENGTH of a concatenation", src: "BYTE_LENGTH(a || b)", want: `
			ByteLengthExpression @1:1
			  Operand: BinaryExpression @1:13
			    Operator: "||"
			    Left: BindingVariableReference @1:13
			    Right: BindingVariableReference @1:18
		`},
		{name: "BYTE_LENGTH of a sum", src: "BYTE_LENGTH(a + b)", err: `1:18: syntax error: found ")"`},
		{name: "CHAR_LENGTH unclosed", src: "CHAR_LENGTH(a", err: `1:14: syntax error: found end of input, expected ")"`},
	})
}

// TestCardinalityExpressionArgument holds that the argument of CARDINALITY is
// a primary or a concatenation, the union of the sets of its alternatives that
// syntax cannot tell apart, and never a sum.
func TestCardinalityExpressionArgument(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseCardinalityExpressionArgument), []productionCase{
		{name: "a primary", src: "a", want: `
			BindingVariableReference @1:1
		`},
		{name: "a concatenation", src: "a || b", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			  Right: BindingVariableReference @1:6
		`},
		{name: "a sum", src: "a + b", err: `1:6: syntax error: found end of input`},
		// TABLE and BINDING are non-reserved, so each may be a variable: the
		// argument is a binding table reference value expression only where
		// a binding table expression follows (bd gqlc-ie2fj.6.23).
		{name: "a variable named table", src: "table", want: `
			BindingVariableReference @1:1
		`},
		{name: "a concatenation of a variable named table", src: "table || other", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			  Right: BindingVariableReference @1:10
		`},
		{name: "a concatenation of a variable named binding", src: "binding || other", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			  Right: BindingVariableReference @1:12
		`},
		{name: "a binding table", src: "TABLE t", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: Identifier @1:7
			    Name: "t"
			    Form: regular
		`},
	})
	testProduction(t, bnumParse((*parser).parseNumericValueFunction), []productionCase{
		{name: "CARDINALITY of a variable", src: "CARDINALITY(a)", want: `
			CardinalityExpression @1:1
			  Argument: BindingVariableReference @1:13
		`},
		{name: "CARDINALITY of a sum", src: "CARDINALITY(a + b)", err: `1:18: syntax error: found ")"`},
	})
}

// TestNumericValueFunctionAsPrimary holds that a function keyword without its
// left paren is no primary: the rule does not match, and the keyword, which
// is reserved, is no variable either.
func TestNumericValueFunctionAsPrimary(t *testing.T) {
	withBNUM(t)
	testProduction(t, bnumParse((*parser).parseNumericValueExpression), []productionCase{
		{name: "no left paren", src: "ABS a", err: `1:1: syntax error: found "ABS", expected <value expression primary>`},
	})
}
