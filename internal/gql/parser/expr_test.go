package parser

import (
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// testPrimary is a primary for the engine's own tests: a word, whose spelling
// it keeps in the embedded node's Operator. The embedded node lends it the
// sealed marker, which a type outside package ast cannot declare. The engine is
// tested apart from every area's rules: withRules swaps them out.
type testPrimary struct {
	ast.UnaryExpression
}

// withRules runs the test with only the given rules registered.
func withRules(t *testing.T, primaries []primaryRule, postfixes []postfixRule) {
	t.Helper()
	savedPrimaries, savedPostfixes := primaryRules, postfixRules
	primaryRules, postfixRules = primaries, postfixes
	t.Cleanup(func() { primaryRules, postfixRules = savedPrimaries, savedPostfixes })
}

var wordPrimary = primaryRule{
	production: "binding variable reference",
	at:         func(p *parser) bool { return p.tok().kind == tokWord && !isReserved(p.tok().text) },
	parse: func(p *parser) (ast.ValueExpression, error) {
		id, err := p.parseRegularIdentifier()
		if err != nil {
			return nil, err
		}
		return &testPrimary{ast.UnaryExpression{Pos: id.Pos, Operator: id.Name}}, nil
	},
}

// isNull is a postfix form at the predicate level, as area PRED's <null
// predicate part 2> would register it: its operand is a <value expression
// primary>.
var isNull = postfixRule{
	production: "null predicate part 2",
	bp:         bpComparison,
	operand:    bpPostfix,
	at:         func(p *parser) bool { return p.atKeyword("IS") && p.peekKeyword(1, "NULL") },
	parse: func(p *parser, operand ast.ValueExpression) (ast.ValueExpression, error) {
		t := p.next()
		p.next()
		return &ast.UnaryExpression{Pos: t.pos, Operator: "IS NULL", Operand: operand}, nil
	},
}

// isTrue is the truth test, as area BNUM's <boolean test> would register it:
// its operand is a <boolean primary>, a predicate or a primary.
var isTrue = postfixRule{
	production: "boolean test",
	bp:         bpTest,
	operand:    bpComparison,
	at:         func(p *parser) bool { return p.atKeyword("IS") && p.peekKeyword(1, "TRUE") },
	parse: func(p *parser, operand ast.ValueExpression) (ast.ValueExpression, error) {
		t := p.next()
		p.next()
		return &ast.UnaryExpression{Pos: t.pos, Operator: "IS TRUE", Operand: operand}, nil
	},
}

// parenPrimary is a parenthesised expression, as area VEXP's <parenthesized
// value expression> would register it, counting its nesting with openBracket.
var parenPrimary = primaryRule{
	production: "parenthesized value expression",
	at:         func(p *parser) bool { return p.atSymbol("(") },
	parse: func(p *parser) (ast.ValueExpression, error) {
		if err := p.openBracket("("); err != nil {
			return nil, err
		}
		e, err := p.expression(bpDisjunction)
		if err != nil {
			return nil, err
		}
		if err := p.closeBracket(")"); err != nil {
			return nil, err
		}
		return e, nil
	},
}

var (
	testPrimaries = []primaryRule{wordPrimary, parenPrimary}
	testPostfixes = []postfixRule{isNull, isTrue}
)

func parseExpression(p *parser) (ast.ValueExpression, error) { return p.expression(bpDisjunction) }

// render prints an expression with every operator bracketed, so a test pins
// how the engine grouped it.
func render(e ast.ValueExpression) string {
	switch e := e.(type) {
	case *testPrimary:
		return e.Operator
	case *ast.BinaryExpression:
		return "(" + render(e.Left) + " " + e.Operator + " " + render(e.Right) + ")"
	case *ast.UnaryExpression:
		if e.Operator == "IS NULL" || e.Operator == "IS TRUE" {
			return "(" + render(e.Operand) + " " + e.Operator + ")"
		}
		return "(" + e.Operator + " " + render(e.Operand) + ")"
	}
	return "?"
}

// TestExpressionPrecedence pins the ISO operator levels, loosest first: OR
// XOR, AND, NOT, the truth test, the predicates, ||, + -, * /, the signs.
// Every row is valid ISO GQL.
func TestExpressionPrecedence(t *testing.T) {
	withRules(t, testPrimaries, testPostfixes)
	for src, want := range map[string]string{
		"a":                    "a",
		"a OR b AND c":         "(a OR (b AND c))",
		"a AND b OR c":         "((a AND b) OR c)",
		"a OR b XOR c":         "((a OR b) XOR c)",
		"a XOR b XOR c":        "((a XOR b) XOR c)",
		"NOT a AND b":          "((NOT a) AND b)",
		"a AND NOT b":          "(a AND (NOT b))",
		"not a = b":            "(NOT (a = b))",
		"NOT a IS NULL":        "(NOT (a IS NULL))",
		"NOT a IS TRUE":        "(NOT (a IS TRUE))",
		"a IS NULL IS TRUE":    "((a IS NULL) IS TRUE)",
		"a = b IS TRUE":        "((a = b) IS TRUE)",
		"a < b || c":           "(a < (b || c))",
		"a || b || c":          "((a || b) || c)",
		"a + b * c":            "(a + (b * c))",
		"a * b + c":            "((a * b) + c)",
		"a - b - c":            "((a - b) - c)",
		"a / b / c":            "((a / b) / c)",
		"-a * b":               "((- a) * b)",
		"a - -b":               "(a - (- b))",
		"a * +b":               "(a * (+ b))",
		"a + b = c * d":        "((a + b) = (c * d))",
		"a <> b AND c >= d":    "((a <> b) AND (c >= d))",
		"a <= b OR NOT c > d":  "((a <= b) OR (NOT (c > d)))",
		"a = b AND c = d OR e": "(((a = b) AND (c = d)) OR e)",
		"NOT (NOT a)":          "(NOT (NOT a))",
		"- (- a)":              "(- (- a))",
		"(a = b) = c":          "((a = b) = c)",
		"(a OR b) AND c":       "((a OR b) AND c)",
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		e, err := parseExpression(p)
		mustNoError(t, p.finish(err), "%q", src)
		mustTrue(t, p.atEOF(), "%q stopped at %v", src, p.tok())
		mustEqual(t, want, render(e), "%q", src)
	}
}

func TestExpressionTree(t *testing.T) {
	withRules(t, testPrimaries, testPostfixes)
	testProduction(t, parseExpression, []productionCase{
		{name: "positions", src: "a +\n -b", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: testPrimary @1:1
			    UnaryExpression: UnaryExpression @1:1
			      Operator: "a"
			  Right: UnaryExpression @2:2
			    Operator: "-"
			    Operand: testPrimary @2:3
			      UnaryExpression: UnaryExpression @2:3
			        Operator: "b"
		`},
		{name: "keyword operators are upper case", src: "a and b", want: `
			BinaryExpression @1:1
			  Operator: "AND"
			  Left: testPrimary @1:1
			    UnaryExpression: UnaryExpression @1:1
			      Operator: "a"
			  Right: testPrimary @1:7
			    UnaryExpression: UnaryExpression @1:7
			      Operator: "b"
		`},
		// NOT applies once, to a <boolean test>; a sign once, to a primary.
		{name: "NOT does not repeat", src: "NOT NOT a", err: `1:5: syntax error: found "NOT", expected <value expression primary>`},
		{name: "NOT NOT inside AND", src: "a AND NOT NOT b = c", err: `1:11: syntax error: found "NOT", expected <value expression primary>`},
		{name: "NOT is not a numeric operand", src: "a + NOT b", err: `1:5: syntax error: found "NOT", expected <value expression primary>`},
		{name: "NOT is not a signed operand", src: "- NOT b", err: `1:3: syntax error: found "NOT", expected <value expression primary>`},
		{name: "NOT is not a comparison operand", src: "a = NOT b", err: `1:5: syntax error: found "NOT", expected <value expression primary>`},
		{name: "sign does not repeat", src: "- - a", err: `1:3: syntax error: found "-", expected <value expression primary>`},
		{name: "sign does not repeat after an operator", src: "a * + - b", err: `1:7: syntax error: found "-", expected <value expression primary>`},
		// A comparison's operands are comparison predicands, not predicates.
		{name: "comparison does not associate", src: "a = b = c", err: `1:7: syntax error: found "="`},
		{name: "mixed comparisons do not associate", src: "a < b > c", err: `1:7: syntax error: found ">"`},
		{name: "a predicate is not a comparison operand", src: "a IS NULL = b", err: `1:11: syntax error: found "="`},
		{name: "a predicate is not a numeric operand", src: "a IS NULL + b", err: `1:11: syntax error: found "+"`},
		// A null predicate's operand is a primary; a truth test's a boolean primary.
		{name: "null predicate of a sum", src: "a + b IS NULL", err: `1:7: syntax error: found "IS", expected end of input`},
		{name: "null predicate of a comparison", src: "a = b IS NULL", err: `1:7: syntax error: found "IS", expected end of input`},
		{name: "null predicate does not repeat", src: "a IS NULL IS NULL", err: `1:11: syntax error: found "IS", expected end of input`},
		{name: "truth test does not repeat", src: "a IS TRUE IS TRUE", err: `1:11: syntax error: found "IS", expected end of input`},
		{name: "no primary", src: "a + )", err: `1:5: syntax error: found ")", expected <value expression primary>`},
		{name: "nothing", src: "", err: `1:1: syntax error: found end of input, expected <value expression primary>`},
		{name: "operator then end", src: "NOT", err: `1:4: syntax error: found end of input, expected <value expression primary>`},
		{name: "stops at a token it does not know", src: "a b", err: `1:3: syntax error: found "b", expected end of input`},
		{name: "unclosed bracket", src: "(a", err: `1:3: syntax error: found end of input, expected ")"`},
		{
			name: "brackets count towards MaxDepth", src: "(((a)))", opts: []Option{MaxDepth(2)},
			err: `1:3: syntax error: brackets nested too deep: found "("`,
		},
		{name: "brackets within MaxDepth", src: "((a))", opts: []Option{MaxDepth(2)}, want: `
			testPrimary @1:3
			  UnaryExpression: UnaryExpression @1:3
			    Operator: "a"
		`},
	})
}

// TestExpressionLevel holds that expression(floor) stops at the first operator
// looser than min, as an area's production at one level needs.
func TestExpressionLevel(t *testing.T) {
	withRules(t, []primaryRule{wordPrimary}, nil)
	p, err := newParser([]byte("a * b + c"), nil)
	mustNoError(t, err)
	e, err := p.expression(bpMultiplicative)
	mustNoError(t, err)
	mustEqual(t, "(a * b)", render(e))
	mustTrue(t, p.atSymbol("+"))
}

// TestRegistration holds that registerPrimary and registerPostfix add rules
// the engine then consults, first registered first.
func TestRegistration(t *testing.T) {
	withRules(t, nil, nil)
	registerPrimary(wordPrimary)
	registerPrimary(primaryRule{production: "shadowed", at: wordPrimary.at, parse: func(*parser) (ast.ValueExpression, error) {
		panic("the first matching rule is taken")
	}})
	registerPostfix(isNull)
	p, err := newParser([]byte("a IS NULL"), nil)
	mustNoError(t, err)
	e, err := parseExpression(p)
	mustNoError(t, err)
	mustEqual(t, "(a IS NULL)", render(e))
}

// TestEveryAreaRuleIsAnISOProduction holds the rules areas register to ISO
// production names, as the gate holds parse functions.
func TestEveryAreaRuleIsAnISOProduction(t *testing.T) {
	owner := readPartition(t)
	for _, r := range primaryRules {
		mustContain(t, owner, r.production)
	}
	for _, r := range postfixRules {
		mustContain(t, owner, r.production)
		mustContain(t, []bindingPower{bpTest, bpComparison, bpPostfix}, r.bp, "<%s>", r.production)
		mustTrue(t, r.operand == bpNone || r.operand >= bpTest, "<%s>: operand floor %d", r.production, r.operand)
	}
}
