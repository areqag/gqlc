package parser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area STR's tests, and its registration with the ISO production gate
// (gate_test.go). Area STR owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "STR", bead: "gqlc-ie2fj.6.13", files: []string{"str.go"}, absentRatchet: 0})
}

// strVariable stands in for area AGGL's <binding variable reference>: a word
// that is not reserved gives the node of a variable with no field set but its
// position, so its dump stays the same when area AGGL adds fields.
var strVariable = primaryRule{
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

// withSTR runs the test with area STR's rules and stand-ins for the other
// expression areas': variables, parentheses, and the null predicate, truth
// test and property reference of expr_test.go. Other areas' rules are left
// out, so the rows hold whatever lands.
func withSTR(t *testing.T) {
	t.Helper()
	primaries := append(append([]primaryRule{}, strPrimaryRules...), strVariable, parenPrimary)
	withRules(t, primaries, testPostfixes)
}

// TestSTREngine holds area STR's functions in the expression engine. A
// <character string function> is a <character string primary>, so an operand
// of || and, through <common value expression>, of a comparison; it is not a
// <value expression primary>, so no predicate's second part, postfix primary
// or boolean operator takes it unparenthesized.
func TestSTREngine(t *testing.T) {
	withSTR(t)
	testProduction(t, parseExpression, []productionCase{
		// A sign's operand is a <numeric primary>, which a value function is
		// (bd gqlc-ie2fj.6.13.1).
		{name: "function as operand of a plus sign", src: "+UPPER(a)", want: `
			UnaryExpression @1:1
			  Operator: "+"
			  Operand: Fold @1:2
			    Function: "UPPER"
			    Operand: BindingVariableReference @1:8
		`},
		{name: "function as left operand of ||", src: "UPPER(a) || b", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: Fold @1:1
			    Function: "UPPER"
			    Operand: BindingVariableReference @1:7
			  Right: BindingVariableReference @1:13
		`},
		{name: "function as right operand of ||", src: "a || lower(b)", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			  Right: Fold @1:6
			    Function: "LOWER"
			    Operand: BindingVariableReference @1:12
		`},
		{name: "function as comparison operand", src: "TRIM(a) = RTRIM(b)", want: `
			BinaryExpression @1:1
			  Operator: "="
			  Left: SingleCharacterTrimFunction @1:1
			    Operands: TrimOperands @1:6
			      Source: BindingVariableReference @1:6
			  Right: MultiCharacterTrimFunction @1:11
			    Function: "RTRIM"
			    Source: BindingVariableReference @1:17
		`},
		{name: "parenthesized function is a value expression primary", src: "(UPPER(a)) IS NULL", want: `
			UnaryExpression @1:12
			  Operator: "IS NULL"
			  Operand: Fold @1:2
			    Function: "UPPER"
			    Operand: BindingVariableReference @1:8
		`},
		{name: "function is no null predicate operand", src: "UPPER(a) IS NULL", err: `1:10: syntax error: found "IS", expected end of input`},
		{name: "function is no truth test operand", src: "LEFT(a, n) IS TRUE", err: `1:12: syntax error: found "IS", expected end of input`},
		{name: "function is no property source", src: "UPPER(a).b", err: `1:9: syntax error: found ".", expected end of input`},
		{name: "function is no NOT operand", src: "NOT NORMALIZE(a)", err: `1:17: syntax error: found end of input`},
		{name: "function is no AND operand", src: "BTRIM(a) AND b", err: `1:10: syntax error: found "AND"`},
		{name: "function arguments count towards MaxDepth", src: "UPPER(LOWER(a))", opts: []Option{MaxDepth(1)}, err: `1:12: syntax error: brackets nested too deep: found "("`},
		{name: "function keyword without parenthesis", src: "UPPER", err: `1:1: syntax error: found "UPPER", expected <value expression primary>`},
		// TRIM ( with a top-level comma is area AGGL's <trim list function>,
		// whose rule this test leaves out.
		// TRIM( with a top-level comma is area AGGL's trim list function, which
		// this test's rules leave out; STR's rule declines it (bd
		// gqlc-ie2fj.6.13.2).
		{name: "no comma in a single-character trim", src: "TRIM(a, n)", err: `1:1: syntax error: found "TRIM", expected <value expression primary>`},
	})
}

func TestStringValueExpression(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseStringValueExpression, []productionCase{
		{name: "primary", src: "a", want: `BindingVariableReference @1:1`},
		{name: "concatenation", src: "a || UPPER(b) || c", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BinaryExpression @1:1
			    Operator: "||"
			    Left: BindingVariableReference @1:1
			    Right: Fold @1:6
			      Function: "UPPER"
			      Operand: BindingVariableReference @1:12
			  Right: BindingVariableReference @1:18
		`},
		{name: "a sum is no string value expression", src: "a + b", err: `1:6: syntax error: found end of input`},
		{name: "right operand of || is a primary", src: "a || b + c", err: `1:8: syntax error: found "+"`},
		{name: "a boolean operator is no string operator", src: "NOT a", err: `1:1: syntax error: found "NOT", expected <value expression primary>`},
	})
}

func TestCharacterStringValueExpression(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseCharacterStringValueExpression, []productionCase{
		{name: "function", src: "LEFT(a, n)", want: `
			SubstringFunction @1:1
			  Function: "LEFT"
			  Source: BindingVariableReference @1:6
			  Length: BindingVariableReference @1:9
		`},
		{name: "concatenation", src: "a || b", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			  Right: BindingVariableReference @1:6
		`},
		{name: "a comparison is no string value expression", src: "a = b", err: `1:3: syntax error: found "=", expected end of input`},
	})
}

func TestCharacterStringConcatenation(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseCharacterStringConcatenation, []productionCase{
		{name: "concatenation", src: "(a) || TRIM(b)", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:2
			  Right: SingleCharacterTrimFunction @1:8
			    Operands: TrimOperands @1:13
			      Source: BindingVariableReference @1:13
		`},
		{name: "a primary is no concatenation", src: "a", err: `1:2: syntax error: found end of input`},
	})
}

func TestCharacterStringPrimary(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseCharacterStringPrimary, []productionCase{
		{name: "value expression primary", src: "(a || b)", want: `
			BinaryExpression @1:2
			  Operator: "||"
			  Left: BindingVariableReference @1:2
			  Right: BindingVariableReference @1:7
		`},
		{name: "character string function", src: "LOWER(a)", want: `
			Fold @1:1
			  Function: "LOWER"
			  Operand: BindingVariableReference @1:7
		`},
		{name: "a concatenation is no primary", src: "a || b", err: `1:3: syntax error: found "||", expected end of input`},
	})
}

func TestByteStringValueExpression(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseByteStringValueExpression, []productionCase{
		{name: "concatenation", src: "a || RIGHT(b, n)", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			  Right: SubstringFunction @1:6
			    Function: "RIGHT"
			    Source: BindingVariableReference @1:12
			    Length: BindingVariableReference @1:15
		`},
		{name: "a product is no byte string value expression", src: "a * b", err: `1:6: syntax error: found end of input`},
	})
}

func TestByteStringPrimary(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseByteStringPrimary, []productionCase{
		{name: "byte string function", src: "TRIM(a)", want: `
			SingleCharacterTrimFunction @1:1
			  Operands: TrimOperands @1:6
			    Source: BindingVariableReference @1:6
		`},
		{name: "a concatenation is no primary", src: "a || b", err: `1:3: syntax error: found "||", expected end of input`},
	})
}

func TestByteStringConcatenation(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseByteStringConcatenation, []productionCase{
		{name: "concatenation", src: "a || b", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			  Right: BindingVariableReference @1:6
		`},
		{name: "a primary is no concatenation", src: "a", err: `1:2: syntax error: found end of input`},
	})
}

func TestCharacterStringFunction(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseCharacterStringFunction, []productionCase{
		{name: "substring", src: "right(a, n)", want: `
			SubstringFunction @1:1
			  Function: "RIGHT"
			  Source: BindingVariableReference @1:7
			  Length: BindingVariableReference @1:10
		`},
		{name: "fold", src: "upper(a)", want: `
			Fold @1:1
			  Function: "UPPER"
			  Operand: BindingVariableReference @1:7
		`},
		{name: "trim", src: "LTRIM(a)", want: `
			MultiCharacterTrimFunction @1:1
			  Function: "LTRIM"
			  Source: BindingVariableReference @1:7
		`},
		{name: "normalize", src: "NORMALIZE(a)", want: `
			NormalizeFunction @1:1
			  Operand: BindingVariableReference @1:11
		`},
		{name: "not a function", src: "a", err: `1:1: syntax error: found "a", expected <character string function>`},
		{name: "keyword without parenthesis", src: "UPPER a", err: `1:1: syntax error: found "UPPER", expected <character string function>`},
	})
}

func TestSubstringFunction(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseSubstringFunction, []productionCase{
		{name: "left", src: "LEFT(a, n)", want: `
			SubstringFunction @1:1
			  Function: "LEFT"
			  Source: BindingVariableReference @1:6
			  Length: BindingVariableReference @1:9
		`},
		{name: "concatenated source, numeric length", src: "right(a || b, n + m)", want: `
			SubstringFunction @1:1
			  Function: "RIGHT"
			  Source: BinaryExpression @1:7
			    Operator: "||"
			    Left: BindingVariableReference @1:7
			    Right: BindingVariableReference @1:12
			  Length: BinaryExpression @1:15
			    Operator: "+"
			    Left: BindingVariableReference @1:15
			    Right: BindingVariableReference @1:19
		`},
		{name: "no length", src: "LEFT(a)", err: `1:7: syntax error: found ")", expected ","`},
		{name: "the length is numeric", src: "LEFT(a, b || c)", err: `1:11: syntax error: found "||", expected ")"`},
		{name: "the source is a string", src: "LEFT(a + b, n)", err: `1:11: syntax error: found ","`},
		{name: "unclosed", src: "LEFT(a, n", err: `1:10: syntax error: found end of input, expected ")"`},
		{name: "not LEFT or RIGHT", src: "MID(a, n)", err: `1:1: syntax error: found "MID", expected <substring function>`},
	})
}

func TestFold(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseFold, []productionCase{
		{name: "upper", src: "UPPER(a)", want: `
			Fold @1:1
			  Function: "UPPER"
			  Operand: BindingVariableReference @1:7
		`},
		{name: "lower of a concatenation", src: "Lower(a || b)", want: `
			Fold @1:1
			  Function: "LOWER"
			  Operand: BinaryExpression @1:7
			    Operator: "||"
			    Left: BindingVariableReference @1:7
			    Right: BindingVariableReference @1:12
		`},
		{name: "one operand", src: "UPPER(a, b)", err: `1:8: syntax error: found ",", expected ")"`},
		{name: "no parenthesis", src: "UPPER a", err: `1:7: syntax error: found "a", expected "("`},
		{name: "not UPPER or LOWER", src: "TRIM(a)", err: `1:1: syntax error: found "TRIM", expected <fold>`},
	})
}

func TestTrimFunction(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseTrimFunction, []productionCase{
		{name: "single-character", src: "TRIM(a)", want: `
			SingleCharacterTrimFunction @1:1
			  Operands: TrimOperands @1:6
			    Source: BindingVariableReference @1:6
		`},
		{name: "multi-character", src: "BTRIM(a, b)", want: `
			MultiCharacterTrimFunction @1:1
			  Function: "BTRIM"
			  Source: BindingVariableReference @1:7
			  Character: BindingVariableReference @1:10
		`},
	})
}

func TestSingleCharacterTrimFunction(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseSingleCharacterTrimFunction, []productionCase{
		{name: "every operand", src: "trim(both b from a)", want: `
			SingleCharacterTrimFunction @1:1
			  Operands: TrimOperands @1:6
			    Specification: TrimSpecification @1:6
			      Specification: "BOTH"
			    Character: BindingVariableReference @1:11
			    From: true
			    Source: BindingVariableReference @1:18
		`},
		{name: "empty", src: "TRIM()", err: `1:6: syntax error: found ")", expected <value expression primary>`},
		{name: "not TRIM", src: "BTRIM(a)", err: `1:1: syntax error: found "BTRIM", expected TRIM`},
	})
}

func TestMultiCharacterTrimFunction(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseMultiCharacterTrimFunction, []productionCase{
		{name: "source only", src: "RTRIM(a || b)", want: `
			MultiCharacterTrimFunction @1:1
			  Function: "RTRIM"
			  Source: BinaryExpression @1:7
			    Operator: "||"
			    Left: BindingVariableReference @1:7
			    Right: BindingVariableReference @1:12
		`},
		{name: "trim characters", src: "ltrim(a, b)", want: `
			MultiCharacterTrimFunction @1:1
			  Function: "LTRIM"
			  Source: BindingVariableReference @1:7
			  Character: BindingVariableReference @1:10
		`},
		{name: "no FROM form", src: "BTRIM(b FROM a)", err: `1:9: syntax error: found "FROM", expected ")"`},
		{name: "empty trim characters", src: "LTRIM(a,)", err: `1:9: syntax error: found ")", expected <value expression primary>`},
		{name: "two trim characters", src: "LTRIM(a, b, c)", err: `1:11: syntax error: found ",", expected ")"`},
		{name: "not a multi-character trim", src: "TRIM(a)", err: `1:1: syntax error: found "TRIM", expected <multi-character trim function>`},
	})
}

func TestTrimOperands(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseTrimOperands, []productionCase{
		{name: "source", src: "a", want: `
			TrimOperands @1:1
			  Source: BindingVariableReference @1:1
		`},
		{name: "FROM and source", src: "FROM a", want: `
			TrimOperands @1:1
			  From: true
			  Source: BindingVariableReference @1:6
		`},
		{name: "specification", src: "LEADING FROM a", want: `
			TrimOperands @1:1
			  Specification: TrimSpecification @1:1
			    Specification: "LEADING"
			  From: true
			  Source: BindingVariableReference @1:14
		`},
		{name: "trim characters", src: "b FROM a", want: `
			TrimOperands @1:1
			  Character: BindingVariableReference @1:1
			  From: true
			  Source: BindingVariableReference @1:8
		`},
		{name: "everything", src: "TRAILING b || c FROM a || d", want: `
			TrimOperands @1:1
			  Specification: TrimSpecification @1:1
			    Specification: "TRAILING"
			  Character: BinaryExpression @1:10
			    Operator: "||"
			    Left: BindingVariableReference @1:10
			    Right: BindingVariableReference @1:15
			  From: true
			  Source: BinaryExpression @1:22
			    Operator: "||"
			    Left: BindingVariableReference @1:22
			    Right: BindingVariableReference @1:27
		`},
		{name: "a specification needs FROM", src: "LEADING a", err: `1:10: syntax error: found end of input, expected FROM`},
		{name: "a specification alone", src: "TRAILING", err: `1:9: syntax error: found end of input, expected <value expression primary>`},
		{name: "FROM needs a source", src: "b FROM", err: `1:7: syntax error: found end of input, expected <value expression primary>`},
		{name: "two specifications", src: "LEADING BOTH FROM a", err: `1:9: syntax error: found "BOTH", expected <value expression primary>`},
	})
}

func TestTrimSource(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseTrimSource, []productionCase{
		{name: "string value", src: "a || b", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			  Right: BindingVariableReference @1:6
		`},
		{name: "not a sum", src: "a + b", err: `1:6: syntax error: found end of input`},
	})
}

func TestTrimSpecification(t *testing.T) {
	testProduction(t, (*parser).parseTrimSpecification, []productionCase{
		{name: "leading", src: "leading", want: `
			TrimSpecification @1:1
			  Specification: "LEADING"
		`},
		{name: "trailing", src: "TRAILING", want: `
			TrimSpecification @1:1
			  Specification: "TRAILING"
		`},
		{name: "both", src: "Both", want: `
			TrimSpecification @1:1
			  Specification: "BOTH"
		`},
		{name: "other", src: "EITHER", err: `1:1: syntax error: found "EITHER", expected <trim specification>`},
	})
}

func TestTrimCharacterString(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseTrimCharacterString, []productionCase{
		{name: "function", src: "UPPER(a)", want: `
			Fold @1:1
			  Function: "UPPER"
			  Operand: BindingVariableReference @1:7
		`},
		{name: "not a comparison", src: "a = b", err: `1:3: syntax error: found "=", expected end of input`},
	})
}

func TestNormalizeFunction(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseNormalizeFunction, []productionCase{
		{name: "operand", src: "NORMALIZE(a)", want: `
			NormalizeFunction @1:1
			  Operand: BindingVariableReference @1:11
		`},
		{name: "normal form", src: "normalize(a || b, nfkc)", want: `
			NormalizeFunction @1:1
			  Operand: BinaryExpression @1:11
			    Operator: "||"
			    Left: BindingVariableReference @1:11
			    Right: BindingVariableReference @1:16
			  NormalForm: NormalForm @1:19
			    Form: "NFKC"
		`},
		{name: "unknown normal form", src: "NORMALIZE(a, NFX)", err: `1:14: syntax error: found "NFX", expected <normal form>`},
		{name: "empty normal form", src: "NORMALIZE(a,)", err: `1:13: syntax error: found ")", expected <normal form>`},
		{name: "not NORMALIZE", src: "UPPER(a)", err: `1:1: syntax error: found "UPPER", expected NORMALIZE`},
	})
}

func TestNormalForm(t *testing.T) {
	testProduction(t, (*parser).parseNormalForm, []productionCase{
		{name: "NFC", src: "NFC", want: `
			NormalForm @1:1
			  Form: "NFC"
		`},
		{name: "NFD", src: "nfd", want: `
			NormalForm @1:1
			  Form: "NFD"
		`},
		{name: "NFKC", src: "NfKc", want: `
			NormalForm @1:1
			  Form: "NFKC"
		`},
		{name: "NFKD", src: "NFKD", want: `
			NormalForm @1:1
			  Form: "NFKD"
		`},
		{name: "other", src: "NFE", err: `1:1: syntax error: found "NFE", expected <normal form>`},
	})
}

func TestStringLength(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseStringLength, []productionCase{
		{name: "sum", src: "n - m", want: `
			BinaryExpression @1:1
			  Operator: "-"
			  Left: BindingVariableReference @1:1
			  Right: BindingVariableReference @1:5
		`},
		{name: "not a concatenation", src: "a || b", err: `1:3: syntax error: found "||", expected end of input`},
	})
}

func TestByteStringFunction(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseByteStringFunction, []productionCase{
		{name: "substring", src: "LEFT(a, n)", want: `
			SubstringFunction @1:1
			  Function: "LEFT"
			  Source: BindingVariableReference @1:6
			  Length: BindingVariableReference @1:9
		`},
		{name: "trim", src: "TRIM(LEADING b FROM a)", want: `
			SingleCharacterTrimFunction @1:1
			  Operands: TrimOperands @1:6
			    Specification: TrimSpecification @1:6
			      Specification: "LEADING"
			    Character: BindingVariableReference @1:14
			    From: true
			    Source: BindingVariableReference @1:21
		`},
		// Fold, NORMALIZE and the multi-character trims have no byte string form.
		{name: "no byte string fold", src: "UPPER(a)", err: `1:1: syntax error: found "UPPER", expected <byte string function>`},
		{name: "no byte string multi-character trim", src: "BTRIM(a)", err: `1:1: syntax error: found "BTRIM", expected <byte string function>`},
	})
}

func TestByteStringSubstringFunction(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseByteStringSubstringFunction, []productionCase{
		{name: "right", src: "RIGHT(a || b, n)", want: `
			SubstringFunction @1:1
			  Function: "RIGHT"
			  Source: BinaryExpression @1:7
			    Operator: "||"
			    Left: BindingVariableReference @1:7
			    Right: BindingVariableReference @1:12
			  Length: BindingVariableReference @1:15
		`},
		{name: "no length", src: "RIGHT(a)", err: `1:8: syntax error: found ")", expected ","`},
	})
}

func TestByteStringTrimFunction(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseByteStringTrimFunction, []productionCase{
		{name: "trim", src: "TRIM(FROM a)", want: `
			SingleCharacterTrimFunction @1:1
			  Operands: TrimOperands @1:6
			    From: true
			    Source: BindingVariableReference @1:11
		`},
		{name: "unclosed", src: "TRIM(a", err: `1:7: syntax error: found end of input, expected ")"`},
	})
}

func TestByteStringTrimOperands(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseByteStringTrimOperands, []productionCase{
		{name: "both", src: "BOTH b FROM a", want: `
			TrimOperands @1:1
			  Specification: TrimSpecification @1:1
			    Specification: "BOTH"
			  Character: BindingVariableReference @1:6
			  From: true
			  Source: BindingVariableReference @1:13
		`},
		{name: "a specification needs FROM", src: "BOTH a", err: `1:7: syntax error: found end of input, expected FROM`},
	})
}

func TestByteStringTrimSource(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseByteStringTrimSource, []productionCase{
		{name: "primary", src: "a", want: `BindingVariableReference @1:1`},
		{name: "not a product", src: "a * b", err: `1:6: syntax error: found end of input`},
	})
}

func TestTrimByteString(t *testing.T) {
	withSTR(t)
	testProduction(t, (*parser).parseTrimByteString, []productionCase{
		{name: "concatenation", src: "a || b", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			  Right: BindingVariableReference @1:6
		`},
		{name: "not a comparison", src: "a <> b", err: `1:3: syntax error: found "<>", expected end of input`},
	})
}

// TestPrimaryRulesDoNotDependOnOrder parses each source with the engine's
// primary rules in registration order and reversed, and wants the same tree:
// the rules must not overlap (expr.go primaryRule.at), so which file
// registers first must not decide what a primary is. TRIM ( opens both area
// AGGL's <trim list function> and area STR's <single-character trim
// function>, and STR's rule declines a trim list function (bd
// gqlc-ie2fj.6.13.2).
func TestPrimaryRulesDoNotDependOnOrder(t *testing.T) {
	sources := []string{
		"TRIM(l, n)", "TRIM(l || m, a + b)", "TRIM(a)", "TRIM(BOTH 'x' FROM a)", "TRIM(CASE WHEN a THEN [b, c] END)",
		"UPPER(a)", "a", "a.b", "(a).b", "1", `"x"`, "'s'", "TRUE", "NULL", "DATE '2024-01-01'", "[1, 2]", "{a: 1}",
		"LIST [1]", "RECORD {a: 1}", "PATH [a]", "COUNT(*)", "ELEMENT_ID(a)", "ELEMENTS(p)", "$p", "SESSION_USER",
		"CASE a WHEN 1 THEN 2 END", "CAST(a AS INT)", "GRAPH g", "TABLE t", "ABS(a)", "CARDINALITY(a)",
		"CURRENT_DATE", "DURATION_BETWEEN(a, b)", "EXISTS {(a)}", "SAME(a, b)",
	}
	parse := func(src string) string {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		e, err := parseExpression(p)
		if err = p.finish(err); err != nil {
			return "error: " + err.Error()
		}
		return ast.Dump(e)
	}
	inOrder := map[string]string{}
	for _, src := range sources {
		inOrder[src] = parse(src)
		mustFalse(t, strings.HasPrefix(inOrder[src], "error"), src, inOrder[src])
	}
	reversed := slices.Clone(primaryRules)
	slices.Reverse(reversed)
	withRules(t, reversed, postfixRules)
	for _, src := range sources {
		mustEqual(t, inOrder[src], parse(src), src)
	}
}
