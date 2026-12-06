package parser

import (
	"errors"
	"strings"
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
	parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		id, err := p.parseRegularIdentifier()
		if err != nil {
			return nil, 0, err
		}
		return &testPrimary{ast.UnaryExpression{Pos: id.Pos, Operator: id.Name}}, 0, nil
	},
}

// existsPrimary is a predicate that opens with a keyword, as area PRED's
// <exists predicate> would register it: a primary rule at bpComparison, since
// a <predicate> is a <boolean primary> and nothing tighter. It reads EXISTS
// and a word.
var existsPrimary = primaryRule{
	production: "exists predicate",
	level:      bpComparison,
	at:         func(p *parser) bool { return p.atKeyword("EXISTS") },
	parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		t := p.next()
		id, err := p.parseRegularIdentifier()
		if err != nil {
			return nil, 0, err
		}
		g := &testPrimary{ast.UnaryExpression{Pos: id.Pos, Operator: id.Name}}
		return &ast.UnaryExpression{Pos: t.pos, Operator: "EXISTS", Operand: g}, 0, nil
	},
}

// isNull is a postfix form at the predicate level, as area PRED's <null
// predicate part 2> would register it: its operand is a <value expression
// primary>, the zero value's set at bpComparison.
var isNull = postfixRule{
	production: "null predicate part 2",
	bp:         bpComparison,
	at:         func(p *parser) bool { return p.atKeyword("IS") && p.peekKeyword(1, "NULL") },
	parse: func(p *parser, operand ast.ValueExpression) (ast.ValueExpression, error) {
		t := p.next()
		p.next()
		return &ast.UnaryExpression{Pos: t.pos, Operator: "IS NULL", Operand: operand}, nil
	},
}

// isTrue is the truth test, as area BNUM's <boolean test> would register it:
// its operand is a <boolean primary>, a predicate or a primary, which it
// states though the zero value would give it.
var isTrue = postfixRule{
	production: "boolean test",
	bp:         bpTest,
	operands:   setBooleanPrimary,
	at:         func(p *parser) bool { return p.atKeyword("IS") && p.peekKeyword(1, "TRUE") },
	parse: func(p *parser, operand ast.ValueExpression) (ast.ValueExpression, error) {
		t := p.next()
		p.next()
		return &ast.UnaryExpression{Pos: t.pos, Operator: "IS TRUE", Operand: operand}, nil
	},
}

// parenPrimary is a parenthesised expression, as areas VEXP and BNUM's
// <parenthesized value expression> and <parenthesized boolean value
// expression> would register it between them: one rule, since both open at
// (, reporting the level of what it read inside with parenthesizedLevel. It
// counts its nesting with openBracket.
var parenPrimary = primaryRule{
	production: "parenthesized value expression",
	at:         func(p *parser) bool { return p.atSymbol("(") },
	parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		if err := p.openBracket("("); err != nil {
			return nil, 0, err
		}
		e, inside, err := p.expressionAt(setValueExpression)
		if err != nil {
			return nil, 0, err
		}
		if err := p.closeBracket(")"); err != nil {
			return nil, 0, err
		}
		return e, parenthesizedLevel(inside), nil
	},
}

// dotName is a postfix primary, as area AGGL's <property reference> would
// register it: its operand is a <property source>, a primary.
var dotName = postfixRule{
	production: "property reference",
	bp:         bpPostfix,
	at:         func(p *parser) bool { return p.atSymbol(".") },
	parse: func(p *parser, operand ast.ValueExpression) (ast.ValueExpression, error) {
		t := p.next()
		id, err := p.parseRegularIdentifier()
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpression{Pos: t.pos, Operator: "." + id.Name, Operand: operand}, nil
	},
}

var (
	testPrimaries = []primaryRule{existsPrimary, wordPrimary, parenPrimary}
	testPostfixes = []postfixRule{isNull, isTrue, dotName}
)

func parseExpression(p *parser) (ast.ValueExpression, error) { return p.expression(setValueExpression) }

// render prints an expression with every operator bracketed, so a test pins
// how the engine grouped it.
func render(e ast.ValueExpression) string {
	switch e := e.(type) {
	case *testPrimary:
		return e.Operator
	case *ast.BinaryExpression:
		return "(" + render(e.Left) + " " + e.Operator + " " + render(e.Right) + ")"
	case *ast.UnaryExpression:
		switch {
		case e.Operator == "EXISTS":
			return "(EXISTS " + render(e.Operand) + ")"
		case e.Operator == "IS NULL" || e.Operator == "IS TRUE" || e.Operator == "IS NORMALIZED":
			return "(" + render(e.Operand) + " " + e.Operator + ")"
		case e.Operator[0] == '.':
			return render(e.Operand) + e.Operator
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
		"a AND b AND c":        "((a AND b) AND c)",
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
		// Operand sets: a sum or a concatenation is a boolean operand once a
		// predicate makes it one. In parentheses it is a <value expression
		// primary>, so a predicate's operand, but not a <boolean predicand>.
		"NOT a + b = c":     "(NOT ((a + b) = c))",
		"a AND b + c = d":   "(a AND ((b + c) = d))",
		"a + b = c AND d":   "(((a + b) = c) AND d)",
		"a || b = c OR d":   "(((a || b) = c) OR d)",
		"(a + b) IS NULL":   "((a + b) IS NULL)",
		"(a || b) = c":      "((a || b) = c)",
		"(a + b) * c":       "((a + b) * c)",
		"NOT (a = b)":       "(NOT (a = b))",
		"NOT (a)":           "(NOT a)",
		"NOT (a OR b)":      "(NOT (a OR b))",
		"(a.b) IS TRUE":     "(a.b IS TRUE)",
		"(a + b).c AND d":   "((a + b).c AND d)",
		"((a + b)) IS NULL": "((a + b) IS NULL)",
		// A predicate that opens with a keyword is a <boolean primary>.
		"NOT EXISTS g":       "(NOT (EXISTS g))",
		"EXISTS g IS TRUE":   "((EXISTS g) IS TRUE)",
		"EXISTS g AND a = b": "((EXISTS g) AND (a = b))",
		"a OR NOT EXISTS g":  "(a OR (NOT (EXISTS g)))",
		"a AND -b < c":       "(a AND ((- b) < c))",
		"a || (b + c)":       "(a || (b + c))",
		"(a * b) || c":       "((a * b) || c)",
		"(a || b) + c":       "((a || b) + c)",
		"a || b.c":           "(a || b.c)",
		"a.b || c":           "(a.b || c)",
		"a = b || c":         "(a = (b || c))",
		"a || b < c + d":     "((a || b) < (c + d))",
		"a IS NULL AND b":    "((a IS NULL) AND b)",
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
		// A boolean operand is a predicate or a primary (<boolean primary>),
		// never a numeric or string expression (bd gqlc-ie2fj.2.14). Where a
		// comparison could still follow, the refusal is at the end.
		{name: "NOT of a sum", src: "NOT a + b", err: `1:10: syntax error: found end of input`},
		{name: "NOT of a product", src: "NOT a * b AND c", err: `1:11: syntax error: found "AND"`},
		{name: "NOT of a concatenation", src: "NOT a || b", err: `1:11: syntax error: found end of input`},
		{name: "NOT of a signed primary", src: "NOT -a", err: `1:7: syntax error: found end of input`},
		{name: "sum as AND's left operand", src: "a + b AND c", err: `1:7: syntax error: found "AND"`},
		{name: "sum as AND's right operand", src: "a AND b + c", err: `1:12: syntax error: found end of input`},
		{name: "sum as OR's right operand", src: "a OR b - c OR d", err: `1:12: syntax error: found "OR"`},
		{name: "concatenation as XOR's left operand", src: "a || b XOR c", err: `1:8: syntax error: found "XOR"`},
		{name: "signed primary as OR's left operand", src: "-a OR b", err: `1:4: syntax error: found "OR"`},
		{name: "truth test of a concatenation", src: "a || b IS TRUE", err: `1:8: syntax error: found "IS", expected end of input`},
		{name: "truth test of a sum", src: "a + b IS TRUE", err: `1:7: syntax error: found "IS", expected end of input`},
		{name: "truth test of a signed primary", src: "-a IS TRUE", err: `1:4: syntax error: found "IS", expected end of input`},
		{name: "null predicate of a signed primary", src: "-a IS NULL", err: `1:4: syntax error: found "IS", expected end of input`},
		// <boolean predicand> is a <parenthesized boolean value expression>,
		// not any parenthesized expression: (a + b) is no boolean operand.
		{name: "NOT of a parenthesized sum", src: "NOT (a + b)", err: `1:12: syntax error: found end of input`},
		{name: "truth test of a parenthesized concatenation", src: "(a || b) IS TRUE", err: `1:10: syntax error: found "IS", expected end of input`},
		{name: "parenthesized concatenation as AND's left operand", src: "(a || b) AND c", err: `1:10: syntax error: found "AND"`},
		{name: "doubly parenthesized sum as OR's right operand", src: "a OR ((b - c))", err: `1:15: syntax error: found end of input`},
		{name: "NOT of a parenthesized signed primary", src: "NOT (-a)", err: `1:9: syntax error: found end of input`},
		// A predicate is a <boolean primary> and no tighter operand, though it
		// opens like a primary.
		{name: "predicate as a comparison operand", src: "x = EXISTS g", err: `1:5: syntax error: found "EXISTS", expected <value expression primary>`},
		{name: "predicate as a signed operand", src: "- EXISTS g", err: `1:3: syntax error: found "EXISTS", expected <value expression primary>`},
		{name: "predicate as a numeric operand", src: "a * EXISTS g", err: `1:5: syntax error: found "EXISTS", expected <value expression primary>`},
		{name: "predicate as right operand of ||", src: "a || EXISTS g", err: `1:6: syntax error: found "EXISTS", expected <value expression primary>`},
		{name: "null predicate of a predicate", src: "EXISTS g IS NULL", err: `1:10: syntax error: found "IS", expected end of input`},
		{name: "predicate as left operand of ||", src: "EXISTS g || x", err: `1:10: syntax error: found "||"`},
		{name: "predicate as left operand of a comparison", src: "EXISTS g = x", err: `1:10: syntax error: found "="`},
		// || takes a string value expression and a primary; + and * take
		// numeric terms and factors: the families do not mix unparenthesised.
		{name: "sum as right operand of ||", src: "a || b + c", err: `1:8: syntax error: found "+"`},
		{name: "product as right operand of ||", src: "a || b * c", err: `1:8: syntax error: found "*"`},
		{name: "signed primary as right operand of ||", src: "a || -b", err: `1:6: syntax error: found "-", expected <value expression primary>`},
		{name: "product as left operand of ||", src: "a * b || c", err: `1:7: syntax error: found "||"`},
		{name: "sum as left operand of ||", src: "a + b || c", err: `1:7: syntax error: found "||"`},
		{name: "signed primary as left operand of ||", src: "-a || b", err: `1:4: syntax error: found "||"`},
		{name: "concatenation inside a comparison", src: "c = a || b + d", err: `1:12: syntax error: found "+"`},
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

// TestExpressionLevel holds that expression(s) stops at the first operator
// looser than any level in s, as an area's production at one level needs.
func TestExpressionLevel(t *testing.T) {
	withRules(t, []primaryRule{wordPrimary}, nil)
	p, err := newParser([]byte("a * b + c"), nil)
	mustNoError(t, err)
	e, err := p.expression(setTerm)
	mustNoError(t, err)
	mustEqual(t, "(a * b)", render(e))
	mustTrue(t, p.atSymbol("+"))
}

// TestRegistration holds that registerPrimary and registerPostfix add rules
// the engine then consults, first registered first.
func TestRegistration(t *testing.T) {
	withRules(t, nil, nil)
	registerPrimary(wordPrimary)
	registerPrimary(primaryRule{production: "shadowed", at: wordPrimary.at, parse: func(*parser) (ast.ValueExpression, bindingPower, error) {
		panic("the first matching rule is taken")
	}})
	registerPostfix(isNull)
	p, err := newParser([]byte("a IS NULL"), nil)
	mustNoError(t, err)
	e, err := parseExpression(p)
	mustNoError(t, err)
	mustEqual(t, "(a IS NULL)", render(e))
}

// TestFallbackPrimary holds that a fallback primary is tried only after every
// other rule has declined, though registered first.
func TestFallbackPrimary(t *testing.T) {
	withRules(t, nil, nil)
	fallback := wordPrimary
	fallback.fallback = true
	registerPrimary(fallback)
	registerPrimary(primaryRule{production: "element_id function", at: func(p *parser) bool { return p.atKeyword("ELEMENTS") }, parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		t := p.next()
		return &testPrimary{ast.UnaryExpression{Pos: t.pos, Operator: "taken"}}, 0, nil
	}})
	for src, want := range map[string]string{"elements": "taken", "a": "a"} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		e, err := parseExpression(p)
		mustNoError(t, err)
		mustEqual(t, want, render(e), "%q", src)
	}
}

// TestPostfixOperands holds that a postfix form admits the operands its set
// names, and that the zero set is ISO's usual one at the form's level: a
// <boolean primary> for the truth test, a <value expression primary> for a
// predicate's second part.
func TestPostfixOperands(t *testing.T) {
	zeroTest := isTrue
	zeroTest.operands = 0
	// isNormalized is <normalized predicate>, whose operand is a <string value
	// expression>, as area PRED would register it.
	isNormalized := postfixRule{
		production: "normalized predicate part 2",
		bp:         bpComparison,
		operands:   setStringValueExpression,
		at:         func(p *parser) bool { return p.atKeyword("IS") && p.peekKeyword(1, "NORMALIZED") },
		parse: func(p *parser, operand ast.ValueExpression) (ast.ValueExpression, error) {
			t := p.next()
			p.next()
			return &ast.UnaryExpression{Pos: t.pos, Operator: "IS NORMALIZED", Operand: operand}, nil
		},
	}
	withRules(t, testPrimaries, []postfixRule{isNull, zeroTest, isNormalized})
	for src, want := range map[string]string{
		"a = b IS TRUE":            "((a = b) IS TRUE)",
		"a IS NULL IS TRUE":        "((a IS NULL) IS TRUE)",
		"a || b IS NORMALIZED":     "((a || b) IS NORMALIZED)",
		"a IS NORMALIZED IS TRUE":  "((a IS NORMALIZED) IS TRUE)",
		"x = a || b IS NORMALIZED": "error",
		"a + b IS TRUE":            "error",
		"a + b IS NORMALIZED":      "error",
		"a || b IS NULL":           "error",
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		e, err := parseExpression(p)
		err = p.finish(err)
		if want == "error" {
			mustTrue(t, err != nil || !p.atEOF(), "%q parsed", src)
			continue
		}
		mustNoError(t, err, "%q", src)
		mustTrue(t, p.atEOF(), "%q stopped at %v", src, p.tok())
		mustEqual(t, want, render(e), "%q", src)
	}
}

// TestEveryAreaRuleIsAnISOProduction holds the rules areas register to ISO
// production names, as the gate holds parse functions.
func TestEveryAreaRuleIsAnISOProduction(t *testing.T) {
	owner := readPartition(t)
	for _, r := range primaryRules {
		mustContain(t, owner, r.production)
		// bpAdditive is <datetime subtraction>'s: a <duration value
		// expression> and nothing tighter (area TEMP).
		mustContain(t, []bindingPower{0, bpComparison, bpAdditive, bpValueFunction, bpPrimary}, r.level, "<%s>", r.production)
	}
	for _, r := range postfixRules {
		mustContain(t, owner, r.production)
		mustContain(t, []bindingPower{bpTest, bpComparison, bpPostfix}, r.bp, "<%s>", r.production)
		mustTrue(t, r.admits().loosest() >= r.bp, "<%s>: operands %b looser than the form", r.production, r.admits())
		mustTrue(t, r.admits()&^setValueExpression == 0, "<%s>: operands %b are not levels", r.production, r.admits())
	}
}

// TestValueFunctionLevel holds that a primary at bpValueFunction, as an area
// registers <fold> or <absolute value expression>, is an operand of the
// numeric and string operators and of a comparison, and not a <value
// expression primary>: no predicate's second part, no postfix primary and no
// boolean operand takes it unless it is parenthesized.
func TestValueFunctionLevel(t *testing.T) {
	// fn is F ( a ), a value function.
	fn := primaryRule{
		production: "fold",
		level:      bpValueFunction,
		at:         func(p *parser) bool { return p.atKeyword("F") && p.peekSymbol(1, "(") },
		parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
			t := p.next()
			if err := p.openBracket("("); err != nil {
				return nil, 0, err
			}
			e, err := p.expression(setNumericValueExpression)
			if err != nil {
				return nil, 0, err
			}
			return &ast.UnaryExpression{Pos: t.pos, Operator: "F", Operand: e}, 0, p.closeBracket(")")
		},
	}
	withRules(t, append([]primaryRule{fn}, testPrimaries...), testPostfixes)
	for src, want := range map[string]string{
		"F(a) + b":       "((F a) + b)",
		"-F(a) * b":      "((- (F a)) * b)",
		"a || F(b)":      "(a || (F b))",
		"F(a) || b":      "((F a) || b)",
		"F(a) = b":       "((F a) = b)",
		"(F(a)) IS NULL": "((F a) IS NULL)",
		"F(a) IS NULL":   "error",
		"F(a) IS TRUE":   "error",
		"F(a).b":         "error",
		"NOT F(a)":       "error",
		"F(a) AND b":     "error",
		"NOT (F(a))":     "error",
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		e, err := parseExpression(p)
		err = p.finish(err)
		if want == "error" {
			mustTrue(t, err != nil || !p.atEOF(), "%q parsed", src)
			continue
		}
		mustNoError(t, err, "%q", src)
		mustTrue(t, p.atEOF(), "%q stopped at %v", src, p.tok())
		mustEqual(t, want, render(e), "%q", src)
	}
}

// TestBareNameFallback holds that a bare name no rule reads is read through
// area AGGL's parseBindingVariableReference: the parse stops there with
// ErrUnimplemented until AGGL lands, the stop a row across areas expects, and
// builds AGGL's node after. A reserved word is still a syntax error.
func TestBareNameFallback(t *testing.T) {
	withRules(t, nil, nil)
	p, err := newParser([]byte("a"), nil)
	mustNoError(t, err)
	e, err := p.expression(setValueExpression)
	if u := (ErrUnimplemented{}); errors.As(err, &u) {
		mustEqual(t, "1:1: ISO production <binding variable reference> is not implemented", u.Error())
	} else {
		mustNoError(t, err)
		if d := ast.Dump(e); !strings.HasPrefix(d, "BindingVariableReference @1:1\n") {
			t.Fatalf("dump:\n%s\nwant a BindingVariableReference at 1:1", d)
		}
	}
	p, err = newParser([]byte("MATCH"), nil)
	mustNoError(t, err)
	_, err = p.expression(setValueExpression)
	mustErrorText(t, err, `1:1: syntax error: found "MATCH", expected <value expression primary>`)
}
