package parser

import (
	"strings"
	"testing"
)

// Area AGGL's tests, and its registration with the ISO production gate
// (gate_test.go). Area AGGL owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.
//
// The rows run against every area's registered expression rules, not a test
// set, so they are written to hold in any landing order: an operand is a
// binding variable, which this area reads, and an error row stops at a token
// no area's primary opens at, such as a comma or a closing bracket. A row that
// reaches another area's production by a parse function pins that area's tree
// under its own.

func init() {
	registerArea(gateArea{name: "AGGL", bead: "gqlc-ie2fj.6.11", files: []string{"aggl.go"}, absentRatchet: 0})
}

func TestParseAggregateFunction(t *testing.T) {
	testProduction(t, (*parser).parseAggregateFunction, []productionCase{
		{name: "count all", src: "COUNT(*)", want: `
			CountAll @1:1
		`},
		{name: "count all spaced, lower case", src: "count ( * )", want: `
			CountAll @1:1
		`},
		{name: "general set function", src: "AVG(a)", want: `
			GeneralSetFunction @1:1
			  Type: GeneralSetFunctionType @1:1
			    Keyword: "AVG"
			  Operand: BindingVariableReference @1:5
			    Variable: Identifier @1:5
			      Name: "a"
			      Form: regular
		`},
		{name: "count of a value", src: "COUNT(a)", want: `
			GeneralSetFunction @1:1
			  Type: GeneralSetFunctionType @1:1
			    Keyword: "COUNT"
			  Operand: BindingVariableReference @1:7
			    Variable: Identifier @1:7
			      Name: "a"
			      Form: regular
		`},
		{name: "distinct", src: "COUNT(DISTINCT a.b)", want: `
			GeneralSetFunction @1:1
			  Type: GeneralSetFunctionType @1:1
			    Keyword: "COUNT"
			  Quantifier: SetQuantifier @1:7
			    Keyword: "DISTINCT"
			  Operand: PropertyReference @1:16
			    Source: BindingVariableReference @1:16
			      Variable: Identifier @1:16
			        Name: "a"
			        Form: regular
			    Name: Identifier @1:18
			      Name: "b"
			      Form: regular
		`},
		{name: "all", src: "sum(all a + b)", want: `
			GeneralSetFunction @1:1
			  Type: GeneralSetFunctionType @1:1
			    Keyword: "SUM"
			  Quantifier: SetQuantifier @1:5
			    Keyword: "ALL"
			  Operand: BinaryExpression @1:9
			    Operator: "+"
			    Left: BindingVariableReference @1:9
			      Variable: Identifier @1:9
			        Name: "a"
			        Form: regular
			    Right: BindingVariableReference @1:13
			      Variable: Identifier @1:13
			        Name: "b"
			        Form: regular
		`},
		{name: "operand is a value expression", src: "COLLECT_LIST(a OR b)", want: `
			GeneralSetFunction @1:1
			  Type: GeneralSetFunctionType @1:1
			    Keyword: "COLLECT_LIST"
			  Operand: BinaryExpression @1:14
			    Operator: "OR"
			    Left: BindingVariableReference @1:14
			      Variable: Identifier @1:14
			        Name: "a"
			        Form: regular
			    Right: BindingVariableReference @1:19
			      Variable: Identifier @1:19
			        Name: "b"
			        Form: regular
		`},
		{name: "binary set function", src: "PERCENTILE_CONT(a, b)", want: `
			BinarySetFunction @1:1
			  Type: BinarySetFunctionType @1:1
			    Keyword: "PERCENTILE_CONT"
			  Dependent: DependentValueExpression @1:17
			    Expression: BindingVariableReference @1:17
			      Variable: Identifier @1:17
			        Name: "a"
			        Form: regular
			  Independent: BindingVariableReference @1:20
			    Variable: Identifier @1:20
			      Name: "b"
			      Form: regular
		`},
		{name: "binary set function with quantifier", src: "percentile_disc(DISTINCT a * b, c - d)", want: `
			BinarySetFunction @1:1
			  Type: BinarySetFunctionType @1:1
			    Keyword: "PERCENTILE_DISC"
			  Dependent: DependentValueExpression @1:17
			    Quantifier: SetQuantifier @1:17
			      Keyword: "DISTINCT"
			    Expression: BinaryExpression @1:26
			      Operator: "*"
			      Left: BindingVariableReference @1:26
			        Variable: Identifier @1:26
			          Name: "a"
			          Form: regular
			      Right: BindingVariableReference @1:30
			        Variable: Identifier @1:30
			          Name: "b"
			          Form: regular
			  Independent: BinaryExpression @1:33
			    Operator: "-"
			    Left: BindingVariableReference @1:33
			      Variable: Identifier @1:33
			        Name: "c"
			        Form: regular
			    Right: BindingVariableReference @1:37
			      Variable: Identifier @1:37
			        Name: "d"
			        Form: regular
		`},
		{name: "min", src: "MIN(a)", want: "GeneralSetFunction @1:1\n  Type: GeneralSetFunctionType @1:1\n    Keyword: \"MIN\"\n  Operand: BindingVariableReference @1:5\n    Variable: Identifier @1:5\n      Name: \"a\"\n      Form: regular"},
		{name: "stddev_samp", src: "STDDEV_SAMP(a)", want: "GeneralSetFunction @1:1\n  Type: GeneralSetFunctionType @1:1\n    Keyword: \"STDDEV_SAMP\"\n  Operand: BindingVariableReference @1:13\n    Variable: Identifier @1:13\n      Name: \"a\"\n      Form: regular"},
		{name: "stddev_pop", src: "stddev_pop(a)", want: "GeneralSetFunction @1:1\n  Type: GeneralSetFunctionType @1:1\n    Keyword: \"STDDEV_POP\"\n  Operand: BindingVariableReference @1:12\n    Variable: Identifier @1:12\n      Name: \"a\"\n      Form: regular"},
		{name: "empty", src: "COUNT()", err: `1:7: syntax error: found ")", expected <value expression primary>`},
		{name: "count all unclosed", src: "COUNT(*", err: `1:8: syntax error: found end of input, expected ")"`},
		{name: "count all with more", src: "COUNT(*, a)", err: `1:8: syntax error: found ",", expected ")"`},
		{name: "quantifier alone", src: "AVG(DISTINCT)", err: `1:13: syntax error: found ")", expected <value expression primary>`},
		{name: "no parenthesis", src: "AVG a", err: `1:5: syntax error: found "a", expected "("`},
		{name: "not a set function", src: "a(b)", err: `1:1: syntax error: found "a", expected <aggregate function>`},
		{name: "general set function has one argument", src: "MAX(a, b)", err: `1:6: syntax error: found ",", expected ")"`},
		{name: "binary set function has two arguments", src: "PERCENTILE_CONT(a)", err: `1:18: syntax error: found ")", expected ","`},
		{name: "independent value expression has no quantifier", src: "PERCENTILE_CONT(a, DISTINCT b)", err: `1:20: syntax error: found "DISTINCT", expected <value expression primary>`},
		{name: "dependent value expression is numeric", src: "PERCENTILE_DISC(a = b, c)", err: `1:19: syntax error: found "=", expected ","`},
		{name: "independent value expression is numeric", src: "PERCENTILE_DISC(a, b || c)", err: `1:22: syntax error: found "||", expected ")"`},
		{name: "the parenthesis counts toward the depth", src: "COUNT([[a]])", opts: []Option{MaxDepth(2)}, err: `1:8: syntax error: brackets nested too deep: found "["`},
	})
	// The ISO alternatives, written out: a range over the code's own list
	// would lose a row with the keyword it pins (review finding 2, PR #3226).
	for _, kw := range []string{"AVG", "COUNT", "MAX", "MIN", "SUM", "COLLECT_LIST", "STDDEV_SAMP", "STDDEV_POP"} {
		testProduction(t, (*parser).parseGeneralSetFunctionType, []productionCase{
			{name: kw, src: strings.ToLower(kw), want: "GeneralSetFunctionType @1:1\n  Keyword: \"" + kw + "\""},
		})
	}
	testProduction(t, (*parser).parseGeneralSetFunctionType, []productionCase{
		{name: "binary type", src: "PERCENTILE_CONT", err: `1:1: syntax error: found "PERCENTILE_CONT", expected <general set function type>`},
	})
	for _, kw := range []string{"PERCENTILE_CONT", "PERCENTILE_DISC"} {
		testProduction(t, (*parser).parseBinarySetFunctionType, []productionCase{
			{name: kw, src: strings.ToLower(kw), want: "BinarySetFunctionType @1:1\n  Keyword: \"" + kw + "\""},
		})
	}
	testProduction(t, (*parser).parseBinarySetFunctionType, []productionCase{
		{name: "general type", src: "COUNT", err: `1:1: syntax error: found "COUNT", expected <binary set function type>`},
	})
	testProduction(t, (*parser).parseGeneralSetFunction, []productionCase{
		{name: "count all is not one", src: "COUNT(*)", err: `1:7: syntax error: found "*", expected <value expression primary>`},
	})
	testProduction(t, (*parser).parseBinarySetFunction, []productionCase{
		{name: "general type", src: "AVG(a, b)", err: `1:1: syntax error: found "AVG", expected <binary set function type>`},
	})
}

func TestParseSetQuantifier(t *testing.T) {
	testProduction(t, (*parser).parseSetQuantifier, []productionCase{
		{name: "distinct", src: "DISTINCT", want: `
			SetQuantifier @1:1
			  Keyword: "DISTINCT"
		`},
		{name: "all", src: "all", want: `
			SetQuantifier @1:1
			  Keyword: "ALL"
		`},
		{name: "any", src: "ANY", err: `1:1: syntax error: found "ANY", expected <set quantifier>`},
	})
}

func TestParseDependentAndIndependentValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseDependentValueExpression, []productionCase{
		{name: "plain", src: "a", want: `
			DependentValueExpression @1:1
			  Expression: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
		`},
		{name: "quantified", src: "ALL a - b", want: `
			DependentValueExpression @1:1
			  Quantifier: SetQuantifier @1:1
			    Keyword: "ALL"
			  Expression: BinaryExpression @1:5
			    Operator: "-"
			    Left: BindingVariableReference @1:5
			      Variable: Identifier @1:5
			        Name: "a"
			        Form: regular
			    Right: BindingVariableReference @1:9
			      Variable: Identifier @1:9
			        Name: "b"
			        Form: regular
		`},
		{name: "not a concatenation", src: "a || b", err: `1:3: syntax error: found "||", expected end of input`},
	})
	testProduction(t, (*parser).parseIndependentValueExpression, []productionCase{
		{name: "numeric", src: "a / b", want: `
			BinaryExpression @1:1
			  Operator: "/"
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Right: BindingVariableReference @1:5
			    Variable: Identifier @1:5
			      Name: "b"
			      Form: regular
		`},
		{name: "not a comparison", src: "a = b", err: `1:3: syntax error: found "=", expected end of input`},
	})
}

func TestParseElementIDFunction(t *testing.T) {
	testProduction(t, (*parser).parseElementIDFunction, []productionCase{
		{name: "element variable", src: "ELEMENT_ID(n)", want: `
			ElementIDFunction @1:1
			  Variable: ElementVariableReference @1:12
			    Reference: BindingVariableReference @1:12
			      Variable: Identifier @1:12
			        Name: "n"
			        Form: regular
		`},
		{name: "unclosed", src: "element_id(n", err: `1:13: syntax error: found end of input, expected ")"`},
		{name: "no parenthesis", src: "ELEMENT_ID n", err: `1:12: syntax error: found "n", expected "("`},
		{name: "not element_id", src: "ID(n)", err: `1:1: syntax error: found "ID", expected ELEMENT_ID`},
	})
}

func TestParsePropertyReference(t *testing.T) {
	testProduction(t, (*parser).parsePropertyReference, []productionCase{
		// A parenthesized source: the reference's Pos is its first token, the
		// left parenthesis (bd gqlc-ie2fj.6.9.1).
		{name: "parenthesized source", src: "(a).b", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:2
			    Variable: Identifier @1:2
			      Name: "a"
			      Form: regular
			  Name: Identifier @1:5
			    Name: "b"
			    Form: regular
		`},
		{name: "property", src: "a.b", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Name: Identifier @1:3
			    Name: "b"
			    Form: regular
		`},
		{name: "chain", src: "a.b.c", want: `
			PropertyReference @1:1
			  Source: PropertyReference @1:1
			    Source: BindingVariableReference @1:1
			      Variable: Identifier @1:1
			        Name: "a"
			        Form: regular
			    Name: Identifier @1:3
			      Name: "b"
			      Form: regular
			  Name: Identifier @1:5
			    Name: "c"
			    Form: regular
		`},
		{name: "spaced over lines", src: "a .\n b", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Name: Identifier @2:2
			    Name: "b"
			    Form: regular
		`},
		{name: "delimited name", src: "a.`b c`", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Name: Identifier @1:3
			    Name: "b c"
			    Form: accent-quoted
		`},
		{name: "record source", src: "RECORD {x: a}.x", want: `
			PropertyReference @1:1
			  Source: RecordConstructor @1:1
			    Record: true
			    Fields: FieldsSpecification @1:8
			      Fields: FieldList @1:9
			        Fields: [1]
			          [0] Field @1:9
			            Name: Identifier @1:9
			              Name: "x"
			              Form: regular
			            Value: BindingVariableReference @1:12
			              Variable: Identifier @1:12
			                Name: "a"
			                Form: regular
			  Name: Identifier @1:15
			    Name: "x"
			    Form: regular
		`},
		{name: "no period", src: "a", err: `1:2: syntax error: found end of input, expected "."`},
		{name: "no name", src: "a.", err: `1:3: syntax error: found end of input, expected <property name>`},
		{name: "reserved name", src: "a.SELECT", err: `1:3: syntax error: found "SELECT", expected <property name>`},
		{name: "a sum is not a source", src: "a + b.c", err: `1:3: syntax error: found "+", expected "."`},
	})
	testProduction(t, (*parser).parsePropertySource, []productionCase{
		{name: "variable", src: "a", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "a"
			    Form: regular
		`},
		{name: "property reference", src: "a.b", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Name: Identifier @1:3
			    Name: "b"
			    Form: regular
		`},
		{name: "not a sum", src: "a + b", err: `1:3: syntax error: found "+", expected end of input`},
	})
}

func TestParseBindingVariableReference(t *testing.T) {
	testProduction(t, (*parser).parseBindingVariableReference, []productionCase{
		{name: "variable", src: "n", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "n"
			    Form: regular
		`},
		{name: "non-reserved word", src: "elements", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "elements"
			    Form: regular
		`},
		{name: "reserved word", src: "MATCH", err: `1:1: syntax error: found "MATCH", expected <binding variable>`},
		{name: "delimited", src: "`n`", err: "1:1: syntax error: found \"`n`\", expected <binding variable>"},
	})
}

func TestParsePathValueExpression(t *testing.T) {
	testProduction(t, (*parser).parsePathValueExpression, []productionCase{
		{name: "primary", src: "p", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "p"
			    Form: regular
		`},
		{name: "concatenation", src: "p || q || r", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BinaryExpression @1:1
			    Operator: "||"
			    Left: BindingVariableReference @1:1
			      Variable: Identifier @1:1
			        Name: "p"
			        Form: regular
			    Right: BindingVariableReference @1:6
			      Variable: Identifier @1:6
			        Name: "q"
			        Form: regular
			  Right: BindingVariableReference @1:11
			    Variable: Identifier @1:11
			      Name: "r"
			      Form: regular
		`},
		{name: "constructor", src: "PATH[a, e, b] || q", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: PathValueConstructor @1:1
			    ByEnumeration: PathValueConstructorByEnumeration @1:1
			      Elements: PathElementList @1:6
			        Start: BindingVariableReference @1:6
			          Variable: Identifier @1:6
			            Name: "a"
			            Form: regular
			        Steps: [1]
			          [0] PathElementListStep @1:7
			            Edge: BindingVariableReference @1:9
			              Variable: Identifier @1:9
			                Name: "e"
			                Form: regular
			            Node: BindingVariableReference @1:12
			              Variable: Identifier @1:12
			                Name: "b"
			                Form: regular
			  Right: BindingVariableReference @1:18
			    Variable: Identifier @1:18
			      Name: "q"
			      Form: regular
		`},
		{name: "a sum is not one", src: "p + q", err: `1:6: syntax error: found end of input`},
		{name: "a value function is not a path value primary", src: "TRIM(l, 1)", err: `1:11: syntax error: found end of input`},
		{name: "not a comparison", src: "p = q", err: `1:3: syntax error: found "=", expected end of input`},
	})
	testProduction(t, (*parser).parsePathValueConcatenation, []productionCase{
		{name: "concatenation", src: "p || q", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "p"
			      Form: regular
			  Right: BindingVariableReference @1:6
			    Variable: Identifier @1:6
			      Name: "q"
			      Form: regular
		`},
		{name: "primary alone", src: "p", err: `1:2: syntax error: found end of input, expected "||"`},
		{name: "a sum is not one", src: "p + q", err: `1:6: syntax error: found end of input`},
	})
	testProduction(t, (*parser).parsePathValueExpression1, []productionCase{
		{name: "primary", src: "p.q", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "p"
			      Form: regular
			  Name: Identifier @1:3
			    Name: "q"
			    Form: regular
		`},
	})
	testProduction(t, (*parser).parsePathValuePrimary, []productionCase{
		{name: "property reference", src: "p.q", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "p"
			      Form: regular
			  Name: Identifier @1:3
			    Name: "q"
			    Form: regular
		`},
		{name: "not a concatenation", src: "p || q", err: `1:3: syntax error: found "||", expected end of input`},
	})
}

func TestParsePathValueConstructor(t *testing.T) {
	testProduction(t, (*parser).parsePathValueConstructor, []productionCase{
		{name: "one node", src: "path [a]", want: `
			PathValueConstructor @1:1
			  ByEnumeration: PathValueConstructorByEnumeration @1:1
			    Elements: PathElementList @1:7
			      Start: BindingVariableReference @1:7
			        Variable: Identifier @1:7
			          Name: "a"
			          Form: regular
		`},
		{name: "two steps", src: "PATH[a, e, b, f, c.d]", want: `
			PathValueConstructor @1:1
			  ByEnumeration: PathValueConstructorByEnumeration @1:1
			    Elements: PathElementList @1:6
			      Start: BindingVariableReference @1:6
			        Variable: Identifier @1:6
			          Name: "a"
			          Form: regular
			      Steps: [2]
			        [0] PathElementListStep @1:7
			          Edge: BindingVariableReference @1:9
			            Variable: Identifier @1:9
			              Name: "e"
			              Form: regular
			          Node: BindingVariableReference @1:12
			            Variable: Identifier @1:12
			              Name: "b"
			              Form: regular
			        [1] PathElementListStep @1:13
			          Edge: BindingVariableReference @1:15
			            Variable: Identifier @1:15
			              Name: "f"
			              Form: regular
			          Node: PropertyReference @1:18
			            Source: BindingVariableReference @1:18
			              Variable: Identifier @1:18
			                Name: "c"
			                Form: regular
			            Name: Identifier @1:20
			              Name: "d"
			              Form: regular
		`},
		{name: "empty", src: "PATH[]", err: `1:6: syntax error: found "]", expected <value expression primary>`},
		{name: "edge without node", src: "PATH[a, e]", err: `1:10: syntax error: found "]", expected ","`},
		{name: "trailing comma", src: "PATH[a,]", err: `1:8: syntax error: found "]", expected <value expression primary>`},
		{name: "element is a primary", src: "PATH[a || b]", err: `1:8: syntax error: found "||", expected "]"`},
		{name: "no bracket", src: "PATH a", err: `1:6: syntax error: found "a", expected "["`},
		{name: "no keyword", src: "[a]", err: `1:1: syntax error: found "[", expected PATH`},
		{name: "the bracket counts toward the depth", src: "PATH[[a]]", opts: []Option{MaxDepth(1)}, err: `1:6: syntax error: brackets nested too deep: found "["`},
	})
	testProduction(t, (*parser).parsePathValueConstructorByEnumeration, []productionCase{
		{name: "unclosed", src: "PATH[a", err: `1:7: syntax error: found end of input, expected "]"`},
	})
	testProduction(t, (*parser).parsePathElementList, []productionCase{
		{name: "start and a step", src: "a, e, b", want: `
			PathElementList @1:1
			  Start: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Steps: [1]
			    [0] PathElementListStep @1:2
			      Edge: BindingVariableReference @1:4
			        Variable: Identifier @1:4
			          Name: "e"
			          Form: regular
			      Node: BindingVariableReference @1:7
			        Variable: Identifier @1:7
			          Name: "b"
			          Form: regular
		`},
	})
	testProduction(t, (*parser).parsePathElementListStart, []productionCase{
		{name: "node", src: "a", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "a"
			    Form: regular
		`},
		{name: "a value function is not a value expression primary", src: "TRIM(l, 1)", err: `1:1: syntax error: found "TRIM", expected <value expression primary>`},
	})
	testProduction(t, (*parser).parsePathElementListStep, []productionCase{
		{name: "step", src: ", e, b", want: `
			PathElementListStep @1:1
			  Edge: BindingVariableReference @1:3
			    Variable: Identifier @1:3
			      Name: "e"
			      Form: regular
			  Node: BindingVariableReference @1:6
			    Variable: Identifier @1:6
			      Name: "b"
			      Form: regular
		`},
		{name: "no comma", src: "e, b", err: `1:1: syntax error: found "e", expected ","`},
	})
}

func TestParseListValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseListValueExpression, []productionCase{
		{name: "primary", src: "l", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "l"
			    Form: regular
		`},
		{name: "concatenation", src: "l || [a] || TRIM(m, n)", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BinaryExpression @1:1
			    Operator: "||"
			    Left: BindingVariableReference @1:1
			      Variable: Identifier @1:1
			        Name: "l"
			        Form: regular
			    Right: ListValueConstructor @1:6
			      ByEnumeration: ListValueConstructorByEnumeration @1:6
			        Elements: ListElementList @1:7
			          Elements: [1]
			            [0] BindingVariableReference @1:7
			              Variable: Identifier @1:7
			                Name: "a"
			                Form: regular
			  Right: TrimListFunction @1:13
			    List: BindingVariableReference @1:18
			      Variable: Identifier @1:18
			        Name: "m"
			        Form: regular
			    Count: BindingVariableReference @1:21
			      Variable: Identifier @1:21
			        Name: "n"
			        Form: regular
		`},
		{name: "a sum is not one", src: "l + m", err: `1:6: syntax error: found end of input`},
		{name: "the right operand of || is a list primary", src: "l || m + n", err: `1:8: syntax error: found "+"`},
		{name: "not a comparison", src: "l = m", err: `1:3: syntax error: found "=", expected end of input`},
	})
	testProduction(t, (*parser).parseListConcatenation, []productionCase{
		{name: "concatenation", src: "l || m", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "l"
			      Form: regular
			  Right: BindingVariableReference @1:6
			    Variable: Identifier @1:6
			      Name: "m"
			      Form: regular
		`},
		{name: "primary alone", src: "[a]", err: `1:4: syntax error: found end of input, expected "||"`},
	})
	testProduction(t, (*parser).parseListValueExpression1, []productionCase{
		{name: "primary", src: "l", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "l"
			    Form: regular
		`},
	})
	testProduction(t, (*parser).parseListPrimary, []productionCase{
		{name: "list value function", src: "ELEMENTS(p)", want: `
			ElementsFunction @1:1
			  Path: BindingVariableReference @1:10
			    Variable: Identifier @1:10
			      Name: "p"
			      Form: regular
		`},
		{name: "value expression primary", src: "l.m", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "l"
			      Form: regular
			  Name: Identifier @1:3
			    Name: "m"
			    Form: regular
		`},
		{name: "not a concatenation", src: "l || m", err: `1:3: syntax error: found "||", expected end of input`},
	})
}

func TestParseListValueFunction(t *testing.T) {
	testProduction(t, (*parser).parseListValueFunction, []productionCase{
		{name: "trim", src: "TRIM(l || m, a + b)", want: `
			TrimListFunction @1:1
			  List: BinaryExpression @1:6
			    Operator: "||"
			    Left: BindingVariableReference @1:6
			      Variable: Identifier @1:6
			        Name: "l"
			        Form: regular
			    Right: BindingVariableReference @1:11
			      Variable: Identifier @1:11
			        Name: "m"
			        Form: regular
			  Count: BinaryExpression @1:14
			    Operator: "+"
			    Left: BindingVariableReference @1:14
			      Variable: Identifier @1:14
			        Name: "a"
			        Form: regular
			    Right: BindingVariableReference @1:18
			      Variable: Identifier @1:18
			        Name: "b"
			        Form: regular
		`},
		{name: "elements", src: "elements(p || q)", want: `
			ElementsFunction @1:1
			  Path: BinaryExpression @1:10
			    Operator: "||"
			    Left: BindingVariableReference @1:10
			      Variable: Identifier @1:10
			        Name: "p"
			        Form: regular
			    Right: BindingVariableReference @1:15
			      Variable: Identifier @1:15
			        Name: "q"
			        Form: regular
		`},
		{name: "neither", src: "l", err: `1:1: syntax error: found "l", expected <list value function>`},
	})
	testProduction(t, (*parser).parseTrimListFunction, []productionCase{
		{name: "one argument", src: "TRIM(l)", err: `1:7: syntax error: found ")", expected ","`},
		{name: "count is numeric", src: "TRIM(l, a || b)", err: `1:11: syntax error: found "||", expected ")"`},
		{name: "unclosed", src: "TRIM(l, a", err: `1:10: syntax error: found end of input, expected ")"`},
	})
	testProduction(t, (*parser).parseElementsFunction, []productionCase{
		{name: "two arguments", src: "ELEMENTS(p, q)", err: `1:11: syntax error: found ",", expected ")"`},
		{name: "no parenthesis", src: "ELEMENTS p", err: `1:10: syntax error: found "p", expected "("`},
	})
}

// TestAtTrimListFunction pins which TRIM ( this area's <trim list function>
// takes, on lookahead alone: those with a comma at the top level of the
// parentheses. Area STR's <single-character trim function> takes the rest.
func TestAtTrimListFunction(t *testing.T) {
	for src, want := range map[string]bool{
		"TRIM(l, 1)":                           true,
		"trim ( l , n )":                       true,
		"TRIM([a, b], 1)":                      true,
		"TRIM((l), n)":                         true,
		"TRIM(f(a, b), n)":                     true,
		"TRIM(EXISTS {MATCH (a)-[e]->(b)}, n)": true,
		"TRIM(l, ":                             true,
		"TRIM(l)":                              false,
		"TRIM(BOTH 'x' FROM s)":                false,
		"TRIM(f(a, b))":                        false,
		"TRIM([a, b])":                         false,
		"TRIM({x: a, y: b})":                   false,
		"TRIM(EXISTS {MATCH (a)-[e]->(b)})":    false,
		"TRIM(l":                               false,
		"TRIM":                                 false,
		"TRIM l, n":                            false,
		"BTRIM(l, n)":                          false,
		"TRIM(a) , b":                          false,
		// A comma in CASE ... END or LET ... END is nested, though no bracket
		// holds it (review finding 1, PR #3226).
		"TRIM(CASE s WHEN 'a', 'b' THEN 'x' ELSE 'y' END)":            false,
		"TRIM(LET a = 'x', b = 'y' IN a || b END)":                    false,
		"TRIM(BOTH FROM LET a = 'x', b = 'y' IN a END)":               false,
		"TRIM(CASE WHEN a THEN [b, c] END, n)":                        true,
		"TRIM(LET a = l IN a END, n)":                                 true,
		"TRIM(CASE CASE a WHEN b, c THEN d END WHEN e, f THEN g END)": false,
		"TRIM(CASE CASE a WHEN b THEN d END WHEN e THEN g END, n)":    true,
		// A <let statement> in a brace has no END.
		"TRIM(VALUE {LET x = a RETURN x}, n)":     true,
		"TRIM(VALUE {LET x = a, y = b RETURN x})": false,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustEqual(t, want, p.atTrimListFunction(), "%q", src)
		mustEqual(t, 0, p.tok().pos.Offset, "%q: lookahead consumed", src)
	}
}

func TestParseListValueConstructor(t *testing.T) {
	testProduction(t, (*parser).parseListValueConstructor, []productionCase{
		{name: "empty", src: "[]", want: `
			ListValueConstructor @1:1
			  ByEnumeration: ListValueConstructorByEnumeration @1:1
		`},
		{name: "one", src: "[a]", want: `
			ListValueConstructor @1:1
			  ByEnumeration: ListValueConstructorByEnumeration @1:1
			    Elements: ListElementList @1:2
			      Elements: [1]
			        [0] BindingVariableReference @1:2
			          Variable: Identifier @1:2
			            Name: "a"
			            Form: regular
		`},
		{name: "nested and expressions", src: "[a, b.c, [d], a AND b]", want: `
			ListValueConstructor @1:1
			  ByEnumeration: ListValueConstructorByEnumeration @1:1
			    Elements: ListElementList @1:2
			      Elements: [4]
			        [0] BindingVariableReference @1:2
			          Variable: Identifier @1:2
			            Name: "a"
			            Form: regular
			        [1] PropertyReference @1:5
			          Source: BindingVariableReference @1:5
			            Variable: Identifier @1:5
			              Name: "b"
			              Form: regular
			          Name: Identifier @1:7
			            Name: "c"
			            Form: regular
			        [2] ListValueConstructor @1:10
			          ByEnumeration: ListValueConstructorByEnumeration @1:10
			            Elements: ListElementList @1:11
			              Elements: [1]
			                [0] BindingVariableReference @1:11
			                  Variable: Identifier @1:11
			                    Name: "d"
			                    Form: regular
			        [3] BinaryExpression @1:15
			          Operator: "AND"
			          Left: BindingVariableReference @1:15
			            Variable: Identifier @1:15
			              Name: "a"
			              Form: regular
			          Right: BindingVariableReference @1:21
			            Variable: Identifier @1:21
			              Name: "b"
			              Form: regular
		`},
		{name: "type name", src: "LIST[a]", want: `
			ListValueConstructor @1:1
			  ByEnumeration: ListValueConstructorByEnumeration @1:1
			    TypeName: ListValueTypeName @1:1
			      Synonym: ListValueTypeNameSynonym @1:1
			        Keyword: "LIST"
			    Elements: ListElementList @1:6
			      Elements: [1]
			        [0] BindingVariableReference @1:6
			          Variable: Identifier @1:6
			            Name: "a"
			            Form: regular
		`},
		{name: "group type name", src: "GROUP ARRAY []", want: `
			ListValueConstructor @1:1
			  ByEnumeration: ListValueConstructorByEnumeration @1:1
			    TypeName: ListValueTypeName @1:1
			      Group: true
			      Synonym: ListValueTypeNameSynonym @1:7
			        Keyword: "ARRAY"
		`},
		{name: "trailing comma", src: "[a,]", err: `1:4: syntax error: found "]", expected <value expression primary>`},
		{name: "leading comma", src: "[, a]", err: `1:2: syntax error: found ",", expected <value expression primary>`},
		{name: "missing comma", src: "[a b]", err: `1:4: syntax error: found "b", expected "]"`},
		{name: "unclosed", src: "[a", err: `1:3: syntax error: found end of input, expected "]"`},
		{name: "the bracket counts toward the depth", src: "[[[a]]]", opts: []Option{MaxDepth(2)}, err: `1:3: syntax error: brackets nested too deep: found "["`},
	})
	testProduction(t, (*parser).parseListValueConstructorByEnumeration, []productionCase{
		{name: "elements", src: "[a, b]", want: `
			ListValueConstructorByEnumeration @1:1
			  Elements: ListElementList @1:2
			    Elements: [2]
			      [0] BindingVariableReference @1:2
			        Variable: Identifier @1:2
			          Name: "a"
			          Form: regular
			      [1] BindingVariableReference @1:5
			        Variable: Identifier @1:5
			          Name: "b"
			          Form: regular
		`},
		// Every way in is offered, not only the type name's synonyms.
		{name: "neither a type name nor a bracket", src: "SET [a]", err: `1:1: syntax error: found "SET", expected GROUP, LIST, ARRAY or "["`},
		{name: "GROUP needs a synonym", src: "GROUP [a]", err: `1:7: syntax error: found "[", expected LIST or ARRAY`},
	})
	testProduction(t, (*parser).parseListElementList, []productionCase{
		{name: "two", src: "a, b", want: `
			ListElementList @1:1
			  Elements: [2]
			    [0] BindingVariableReference @1:1
			      Variable: Identifier @1:1
			        Name: "a"
			        Form: regular
			    [1] BindingVariableReference @1:4
			      Variable: Identifier @1:4
			        Name: "b"
			        Form: regular
		`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected <value expression primary>`},
	})
	testProduction(t, (*parser).parseListElement, []productionCase{
		{name: "value expression", src: "a OR b", want: `
			BinaryExpression @1:1
			  Operator: "OR"
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Right: BindingVariableReference @1:6
			    Variable: Identifier @1:6
			      Name: "b"
			      Form: regular
		`},
	})
}

func TestParseRecordConstructor(t *testing.T) {
	testProduction(t, (*parser).parseRecordConstructor, []productionCase{
		{name: "empty", src: "{}", want: `
			RecordConstructor @1:1
			  Fields: FieldsSpecification @1:1
		`},
		{name: "keyword", src: "RECORD {}", want: `
			RecordConstructor @1:1
			  Record: true
			  Fields: FieldsSpecification @1:8
		`},
		{name: "fields", src: "{a: b, c: d.e}", want: `
			RecordConstructor @1:1
			  Fields: FieldsSpecification @1:1
			    Fields: FieldList @1:2
			      Fields: [2]
			        [0] Field @1:2
			          Name: Identifier @1:2
			            Name: "a"
			            Form: regular
			          Value: BindingVariableReference @1:5
			            Variable: Identifier @1:5
			              Name: "b"
			              Form: regular
			        [1] Field @1:8
			          Name: Identifier @1:8
			            Name: "c"
			            Form: regular
			          Value: PropertyReference @1:11
			            Source: BindingVariableReference @1:11
			              Variable: Identifier @1:11
			                Name: "d"
			                Form: regular
			            Name: Identifier @1:13
			              Name: "e"
			              Form: regular
		`},
		{name: "nested", src: "record{x: {y: z}, w: [v]}", want: `
			RecordConstructor @1:1
			  Record: true
			  Fields: FieldsSpecification @1:7
			    Fields: FieldList @1:8
			      Fields: [2]
			        [0] Field @1:8
			          Name: Identifier @1:8
			            Name: "x"
			            Form: regular
			          Value: RecordConstructor @1:11
			            Fields: FieldsSpecification @1:11
			              Fields: FieldList @1:12
			                Fields: [1]
			                  [0] Field @1:12
			                    Name: Identifier @1:12
			                      Name: "y"
			                      Form: regular
			                    Value: BindingVariableReference @1:15
			                      Variable: Identifier @1:15
			                        Name: "z"
			                        Form: regular
			        [1] Field @1:19
			          Name: Identifier @1:19
			            Name: "w"
			            Form: regular
			          Value: ListValueConstructor @1:22
			            ByEnumeration: ListValueConstructorByEnumeration @1:22
			              Elements: ListElementList @1:23
			                Elements: [1]
			                  [0] BindingVariableReference @1:23
			                    Variable: Identifier @1:23
			                      Name: "v"
			                      Form: regular
		`},
		{name: "delimited field name", src: "{`a b`: c}", want: `
			RecordConstructor @1:1
			  Fields: FieldsSpecification @1:1
			    Fields: FieldList @1:2
			      Fields: [1]
			        [0] Field @1:2
			          Name: Identifier @1:2
			            Name: "a b"
			            Form: accent-quoted
			          Value: BindingVariableReference @1:9
			            Variable: Identifier @1:9
			              Name: "c"
			              Form: regular
		`},
		{name: "no colon", src: "{a}", err: `1:3: syntax error: found "}", expected ":"`},
		{name: "trailing comma", src: "{a: b,}", err: `1:7: syntax error: found "}", expected <field name>`},
		{name: "no name", src: "{: b}", err: `1:2: syntax error: found ":", expected <field name>`},
		{name: "keyword alone", src: "RECORD", err: `1:7: syntax error: found end of input, expected "{"`},
		{name: "neither RECORD nor a brace", src: "(a: b)", err: `1:1: syntax error: found "(", expected RECORD or "{"`},
		{name: "unclosed", src: "{a: b", err: `1:6: syntax error: found end of input, expected "}"`},
		{name: "the brace counts toward the depth", src: "{a: {b: c}}", opts: []Option{MaxDepth(1)}, err: `1:5: syntax error: brackets nested too deep: found "{"`},
	})
	testProduction(t, (*parser).parseFieldsSpecification, []productionCase{
		{name: "one field", src: "{a: b}", want: `
			FieldsSpecification @1:1
			  Fields: FieldList @1:2
			    Fields: [1]
			      [0] Field @1:2
			        Name: Identifier @1:2
			          Name: "a"
			          Form: regular
			        Value: BindingVariableReference @1:5
			          Variable: Identifier @1:5
			            Name: "b"
			            Form: regular
		`},
		{name: "keyword is not part of it", src: "RECORD {}", err: `1:1: syntax error: found "RECORD", expected "{"`},
	})
	testProduction(t, (*parser).parseFieldList, []productionCase{
		{name: "two", src: "a: b, c: d", want: `
			FieldList @1:1
			  Fields: [2]
			    [0] Field @1:1
			      Name: Identifier @1:1
			        Name: "a"
			        Form: regular
			      Value: BindingVariableReference @1:4
			        Variable: Identifier @1:4
			          Name: "b"
			          Form: regular
			    [1] Field @1:7
			      Name: Identifier @1:7
			        Name: "c"
			        Form: regular
			      Value: BindingVariableReference @1:10
			        Variable: Identifier @1:10
			          Name: "d"
			          Form: regular
		`},
	})
	testProduction(t, (*parser).parseField, []productionCase{
		{name: "field", src: "a: b OR c", want: `
			Field @1:1
			  Name: Identifier @1:1
			    Name: "a"
			    Form: regular
			  Value: BinaryExpression @1:4
			    Operator: "OR"
			    Left: BindingVariableReference @1:4
			      Variable: Identifier @1:4
			        Name: "b"
			        Form: regular
			    Right: BindingVariableReference @1:9
			      Variable: Identifier @1:9
			        Name: "c"
			        Form: regular
		`},
		{name: "reserved name", src: "MATCH: b", err: `1:1: syntax error: found "MATCH", expected <field name>`},
	})
}

// TestAGGLInValueExpressions holds the area's engine rules in place among the
// operators: a property reference binds to a primary, tighter than a sign or
// any infix operator, and the primaries are operands like any other.
func TestAGGLInValueExpressions(t *testing.T) {
	testProduction(t, (*parser).parseListElement, []productionCase{
		{name: "property reference binds tightest", src: "a + b.c * -d.e", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Right: BinaryExpression @1:5
			    Operator: "*"
			    Left: PropertyReference @1:5
			      Source: BindingVariableReference @1:5
			        Variable: Identifier @1:5
			          Name: "b"
			          Form: regular
			      Name: Identifier @1:7
			        Name: "c"
			        Form: regular
			    Right: UnaryExpression @1:11
			      Operator: "-"
			      Operand: PropertyReference @1:12
			        Source: BindingVariableReference @1:12
			          Variable: Identifier @1:12
			            Name: "d"
			            Form: regular
			        Name: Identifier @1:14
			          Name: "e"
			          Form: regular
		`},
		{name: "non-reserved word is a variable", src: "elements || edges", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "elements"
			      Form: regular
			  Right: BindingVariableReference @1:13
			    Variable: Identifier @1:13
			      Name: "edges"
			      Form: regular
		`},
		{name: "aggregate compared", src: "COUNT(*) > a.b", want: `
			BinaryExpression @1:1
			  Operator: ">"
			  Left: CountAll @1:1
			  Right: PropertyReference @1:12
			    Source: BindingVariableReference @1:12
			      Variable: Identifier @1:12
			        Name: "a"
			        Form: regular
			    Name: Identifier @1:14
			      Name: "b"
			      Form: regular
		`},
		{name: "property of a constructor", src: "{x: a}.x = [b]", want: `
			BinaryExpression @1:1
			  Operator: "="
			  Left: PropertyReference @1:1
			    Source: RecordConstructor @1:1
			      Fields: FieldsSpecification @1:1
			        Fields: FieldList @1:2
			          Fields: [1]
			            [0] Field @1:2
			              Name: Identifier @1:2
			                Name: "x"
			                Form: regular
			              Value: BindingVariableReference @1:5
			                Variable: Identifier @1:5
			                  Name: "a"
			                  Form: regular
			    Name: Identifier @1:8
			      Name: "x"
			      Form: regular
			  Right: ListValueConstructor @1:12
			    ByEnumeration: ListValueConstructorByEnumeration @1:12
			      Elements: ListElementList @1:13
			        Elements: [1]
			          [0] BindingVariableReference @1:13
			            Variable: Identifier @1:13
			              Name: "b"
			              Form: regular
		`},
		{name: "group list constructor", src: "GROUP LIST [a] || l", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: ListValueConstructor @1:1
			    ByEnumeration: ListValueConstructorByEnumeration @1:1
			      TypeName: ListValueTypeName @1:1
			        Group: true
			        Synonym: ListValueTypeNameSynonym @1:7
			          Keyword: "LIST"
			      Elements: ListElementList @1:13
			        Elements: [1]
			          [0] BindingVariableReference @1:13
			            Variable: Identifier @1:13
			              Name: "a"
			              Form: regular
			  Right: BindingVariableReference @1:19
			    Variable: Identifier @1:19
			      Name: "l"
			      Form: regular
		`},
		{name: "a list value function is no property source", src: "TRIM(l, n).x", err: `1:11: syntax error: found ".", expected end of input`},
		{name: "a list value function is a list primary", src: "l || ELEMENTS(p)", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "l"
			      Form: regular
			  Right: ElementsFunction @1:6
			    Path: BindingVariableReference @1:15
			      Variable: Identifier @1:15
			        Name: "p"
			        Form: regular
		`},
		{name: "a TRIM without a top-level comma is area STR's", src: "TRIM(s)", want: `
			SingleCharacterTrimFunction @1:1
			  Operands: TrimOperands @1:6
			    Source: BindingVariableReference @1:6
			      Variable: Identifier @1:6
			        Name: "s"
			        Form: regular
		`},
		{name: "property of nothing", src: ".a", err: `1:1: syntax error: found ".", expected <value expression primary>`},
	})
}

// TestBindingVariableReferenceIsAFallback holds that area AGGL registers
// <binding variable reference>, which opens at any word that is not reserved,
// as a fallback primary, so it shadows no other area's primary led by a
// non-reserved word (expr.go). It is the only fallback rule.
func TestBindingVariableReferenceIsAFallback(t *testing.T) {
	var fallbacks []string
	for _, r := range primaryRules {
		if r.fallback {
			fallbacks = append(fallbacks, r.production)
		}
	}
	mustEqual(t, []string{"binding variable reference"}, fallbacks)
}
