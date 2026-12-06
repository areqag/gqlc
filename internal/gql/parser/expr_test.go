package parser

import (
	"testing"

	"github.com/stretchr/testify/require"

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

// isNull is a postfix form at bpTest, as area PRED's <null predicate part 2>
// would register it.
var isNull = postfixRule{
	production: "null predicate part 2",
	bp:         bpTest,
	at:         func(p *parser) bool { return p.atKeyword("IS") && p.peekKeyword(1, "NULL") },
	parse: func(p *parser, operand ast.ValueExpression) (ast.ValueExpression, error) {
		t := p.next()
		p.next()
		return &ast.UnaryExpression{Pos: t.pos, Operator: "IS NULL", Operand: operand}, nil
	},
}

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
		if e.Operator == "IS NULL" {
			return "(" + render(e.Operand) + " IS NULL)"
		}
		return "(" + e.Operator + " " + render(e.Operand) + ")"
	}
	return "?"
}

// TestExpressionPrecedence pins the ISO operator levels, loosest first: OR
// XOR, AND, NOT, the IS tests, comparison, ||, + -, * /, the signs.
func TestExpressionPrecedence(t *testing.T) {
	withRules(t, []primaryRule{wordPrimary}, []postfixRule{isNull})
	for src, want := range map[string]string{
		"a":                    "a",
		"a OR b AND c":         "(a OR (b AND c))",
		"a AND b OR c":         "((a AND b) OR c)",
		"a OR b XOR c":         "((a OR b) XOR c)",
		"NOT a AND b":          "((NOT a) AND b)",
		"NOT a = b":            "(NOT (a = b))",
		"not not a":            "(NOT (NOT a))",
		"a = b IS NULL":        "((a = b) IS NULL)",
		"NOT a IS NULL":        "(NOT (a IS NULL))",
		"a + b IS NULL":        "((a + b) IS NULL)",
		"a < b || c":           "(a < (b || c))",
		"a || b + c":           "(a || (b + c))",
		"a + b * c":            "(a + (b * c))",
		"a * b + c":            "((a * b) + c)",
		"a - b - c":            "((a - b) - c)",
		"a / b / c":            "((a / b) / c)",
		"-a * b":               "((- a) * b)",
		"a - -b":               "(a - (- b))",
		"+ - a":                "(+ (- a))",
		"a <> b AND c >= d":    "((a <> b) AND (c >= d))",
		"a <= b OR NOT c > d":  "((a <= b) OR (NOT (c > d)))",
		"a IS NULL IS NULL":    "((a IS NULL) IS NULL)",
		"a = b AND c = d OR e": "(((a = b) AND (c = d)) OR e)",
		"a * b || c * d = e":   "(((a * b) || (c * d)) = e)",
		"NOT a OR NOT b AND c": "((NOT a) OR ((NOT b) AND c))",
		"a XOR b XOR c":        "((a XOR b) XOR c)",
		"a || b || c":          "((a || b) || c)",
		"x + y * - z IS NULL":  "((x + (y * (- z))) IS NULL)",
		"a AND NOT NOT b = c":  "(a AND (NOT (NOT (b = c))))",
		"a = b OR c":           "((a = b) OR c)",
	} {
		p, err := newParser([]byte(src), nil)
		require.NoError(t, err)
		e, err := parseExpression(p)
		require.NoError(t, p.finish(err), "%q", src)
		require.True(t, p.atEOF(), "%q stopped at %v", src, p.tok())
		require.Equal(t, want, render(e), "%q", src)
	}
}

func TestExpressionTree(t *testing.T) {
	withRules(t, []primaryRule{wordPrimary}, nil)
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
		{name: "comparison does not associate", src: "a = b = c", err: `1:7: syntax error: found "=", expected <value expression>`},
		{name: "mixed comparisons do not associate", src: "a < b > c", err: `1:7: syntax error: found ">", expected <value expression>`},
		{name: "no primary", src: "a + )", err: `1:5: syntax error: found ")", expected <value expression primary>`},
		{name: "nothing", src: "", err: `1:1: syntax error: found end of input, expected <value expression primary>`},
		{name: "operator then end", src: "NOT", err: `1:4: syntax error: found end of input, expected <value expression primary>`},
		{name: "stops at a token it does not know", src: "a b", err: `1:3: syntax error: found "b", expected end of input`},
		{
			name: "prefix operators count towards MaxDepth", src: "- - - a", opts: []Option{MaxDepth(2)},
			err: `1:5: syntax error: brackets nested too deep: found "-"`,
		},
	})
}

// TestExpressionLevel holds that expression(min) stops at the first operator
// looser than min, as an area's production at one level needs.
func TestExpressionLevel(t *testing.T) {
	withRules(t, []primaryRule{wordPrimary}, nil)
	p, err := newParser([]byte("a * b + c"), nil)
	require.NoError(t, err)
	e, err := p.expression(bpMultiplicative)
	require.NoError(t, err)
	require.Equal(t, "(a * b)", render(e))
	require.True(t, p.atSymbol("+"))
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
	require.NoError(t, err)
	e, err := parseExpression(p)
	require.NoError(t, err)
	require.Equal(t, "(a IS NULL)", render(e))
}

// TestEveryAreaRuleIsAnISOProduction holds the rules areas register to ISO
// production names, as the gate holds parse functions.
func TestEveryAreaRuleIsAnISOProduction(t *testing.T) {
	owner := readPartition(t)
	for _, r := range primaryRules {
		require.Contains(t, owner, r.production)
	}
	for _, r := range postfixRules {
		require.Contains(t, owner, r.production)
		require.Contains(t, []bindingPower{bpTest, bpPostfix}, r.bp, "<%s>", r.production)
	}
}
