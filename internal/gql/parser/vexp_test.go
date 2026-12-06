package parser

import "testing"

// Area VEXP's tests, and its registration with the ISO production gate
// (gate_test.go). Area VEXP owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.
//
// Most rows use this area's own primaries, $name and SESSION_USER, so they do
// not wait on area AGGL's variables or area LIT's literals.

func init() {
	registerArea(gateArea{name: "VEXP", bead: "gqlc-ie2fj.6.10", files: []string{"vexp.go"}, absentRatchet: 0})
}

const (
	stubBindingVariableReference = "ISO production <binding variable reference> is not implemented"
	stubUnsignedLiteral          = "ISO production <unsigned literal> is not implemented"
	// stubGraphReference is where GRAPH, taken as the keyword, reaches area
	// CAT's <graph reference> at 1:7.
	stubGraphReference = "1:7: ISO production <graph reference> is not implemented"
	// graphReferencePrefix is the dump such a row eventually starts with.
	graphReferencePrefix = `
			GraphReferenceValueExpression @1:1
		`
)

func TestParseValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseValueExpression, []productionCase{
		{name: "parameter", src: "$a", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "a"
			      Form: extended
		`},
		{name: "SESSION_USER", src: "session_user", want: `
			SessionUser @1:1
		`},
		{name: "operators", src: "$a + $b * $c", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: DynamicParameterSpecification @1:1
			    Reference: GeneralParameterReference @1:1
			      Name: Identifier @1:2
			        Name: "a"
			        Form: extended
			  Right: BinaryExpression @1:6
			    Operator: "*"
			    Left: DynamicParameterSpecification @1:6
			      Reference: GeneralParameterReference @1:6
			        Name: Identifier @1:7
			          Name: "b"
			          Form: extended
			    Right: DynamicParameterSpecification @1:11
			      Reference: GeneralParameterReference @1:11
			        Name: Identifier @1:12
			          Name: "c"
			          Form: extended
		`},
		{name: "parenthesized sum compared", src: "($a + $b) = SESSION_USER", want: `
			BinaryExpression @1:2
			  Operator: "="
			  Left: BinaryExpression @1:2
			    Operator: "+"
			    Left: DynamicParameterSpecification @1:2
			      Reference: GeneralParameterReference @1:2
			        Name: Identifier @1:3
			          Name: "a"
			          Form: extended
			    Right: DynamicParameterSpecification @1:7
			      Reference: GeneralParameterReference @1:7
			        Name: Identifier @1:8
			          Name: "b"
			          Form: extended
			  Right: SessionUser @1:13
		`},
		{name: "parenthesized boolean negated", src: "NOT ($a = $b)", want: `
			UnaryExpression @1:1
			  Operator: "NOT"
			  Operand: BinaryExpression @1:6
			    Operator: "="
			    Left: DynamicParameterSpecification @1:6
			      Reference: GeneralParameterReference @1:6
			        Name: Identifier @1:7
			          Name: "a"
			          Form: extended
			    Right: DynamicParameterSpecification @1:11
			      Reference: GeneralParameterReference @1:11
			        Name: Identifier @1:12
			          Name: "b"
			          Form: extended
		`},
		// (a + b) is a <value expression primary> but not a <boolean
		// predicand>, so not a <boolean test>.
		{name: "parenthesized sum negated", src: "NOT ($a + $b)", err: `1:14: syntax error: found end of input`},
		{name: "unclosed parenthesis", src: "($a", err: `1:4: syntax error: found end of input, expected ")"`},
		{name: "empty parentheses", src: "()", err: `1:2: syntax error: found ")", expected <value expression primary>`},
		{name: "too deep", src: "((($a)))", opts: []Option{MaxDepth(2)}, err: `1:3: syntax error: brackets nested too deep: found "("`},
		{name: "end of input", src: "", err: `1:1: syntax error: found end of input, expected <value expression primary>`},
		{name: "reserved word", src: "WHERE", err: `1:1: syntax error: found "WHERE", expected <value expression primary>`},
		// The keyword forms of a <reference value expression>.
		{name: "GRAPH", src: "GRAPH g", want: `
			GraphReferenceValueExpression @1:1
			  Graph: Identifier @1:7
			    Name: "g"
			    Form: regular
		`},
		{name: "PROPERTY GRAPH", src: "PROPERTY GRAPH CURRENT_GRAPH", pending: []string{"1:16: ISO production <current graph> is not implemented"}, want: `
			GraphReferenceValueExpression @1:1
			  Property: true
		`},
		{name: "graph references compared", src: "GRAPH g = GRAPH h", want: `
			BinaryExpression @1:1
			  Operator: "="
			  Left: GraphReferenceValueExpression @1:1
			    Graph: Identifier @1:7
			      Name: "g"
			      Form: regular
			  Right: GraphReferenceValueExpression @1:11
			    Graph: Identifier @1:17
			      Name: "h"
			      Form: regular
		`},
		{name: "graph reference concatenated", src: "GRAPH g || $a", err: `1:9: syntax error: found "||"`},
		{name: "graph reference added to", src: "$a + GRAPH g", pending: []string{"1:6: " + stubBindingVariableReference}, errAt: "1:12"},
		{name: "graph reference negated", src: "NOT GRAPH g", err: `1:12: syntax error: found end of input`},
		{name: "graph catalog path", src: "GRAPH /g", pending: []string{"1:7: ISO production <graph reference> is not implemented"}, want: `
			GraphReferenceValueExpression @1:1
		`},
		// GRAPH / x is the keyword and a catalog path, not a division
		// (referenceOperandAt); GRAPH / $x is a division.
		{name: "graph slash name", src: "graph / x", pending: []string{"1:7: ISO production <graph reference> is not implemented"}, want: `
			GraphReferenceValueExpression @1:1
		`},
		{name: "TABLE", src: "TABLE $t", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: DynamicParameterSpecification @1:7
			    Reference: GeneralParameterReference @1:7
			      Name: Identifier @1:8
			        Name: "t"
			        Form: extended
		`},
		{name: "BINDING TABLE", src: "BINDING TABLE $t", want: `
			BindingTableReferenceValueExpression @1:1
			  Binding: true
			  Table: DynamicParameterSpecification @1:15
			    Reference: GeneralParameterReference @1:15
			      Name: Identifier @1:16
			        Name: "t"
			        Form: extended
		`},
		{name: "BINDING TABLE query", src: "BINDING TABLE {MATCH (n) RETURN n}", pending: []string{"1:16: ISO production <composite query statement> is not implemented"}, want: `
			BindingTableReferenceValueExpression @1:1
			  Binding: true
		`},
		// Each token that makes GRAPH or TABLE the keyword
		// (referenceOperandAt). Read as a variable instead, each row would
		// stop at <binding variable reference> at 1:1, which it does not name.
		{name: "GRAPH VARIABLE", src: "GRAPH VARIABLE $x", want: `
			GraphReferenceValueExpression @1:1
			  Graph: VariablePrimary @1:7
			    Primary: DynamicParameterSpecification @1:16
			      Reference: GeneralParameterReference @1:16
			        Name: Identifier @1:17
			          Name: "x"
			          Form: extended
		`},
		{name: "GRAPH NULLIF", src: "GRAPH NULLIF($a, $b)", want: `
			GraphReferenceValueExpression @1:1
			  Graph: NullIfExpression @1:7
			    Left: DynamicParameterSpecification @1:14
			      Reference: GeneralParameterReference @1:14
			        Name: Identifier @1:15
			          Name: "a"
			          Form: extended
			    Right: DynamicParameterSpecification @1:18
			      Reference: GeneralParameterReference @1:18
			        Name: Identifier @1:19
			          Name: "b"
			          Form: extended
		`},
		{name: "GRAPH VALUE", src: "GRAPH VALUE {RETURN 1}", pending: []string{"1:14: ISO production <composite query statement> is not implemented"}, want: graphReferencePrefix},
		{name: "GRAPH ..", src: "GRAPH ..s/g", want: `
			GraphReferenceValueExpression @1:1
			  Graph: CatalogGraphParentAndName @1:7
			    Parent: SchemaObjectParentReference @1:7
			      Schema: RelativeDirectorySchemaReference @1:7
			        Directory: RelativeDirectoryPath @1:7
			          Parents: 1
			        Schema: Identifier @1:9
			          Name: "s"
			          Form: regular
			      Solidus: true
			    Name: Identifier @1:11
			      Name: "g"
			      Form: regular
		`},
		{name: "GRAPH ./", src: "GRAPH ./g", pending: []string{stubGraphReference}, want: graphReferencePrefix},
		{name: "GRAPH substituted parameter", src: "GRAPH $$g", pending: []string{stubGraphReference}, want: graphReferencePrefix},
		{name: "GRAPH delimited", src: `GRAPH "g"`, pending: []string{stubGraphReference}, want: graphReferencePrefix},
		{name: "GRAPH / delimited", src: `GRAPH /"g"`, pending: []string{stubGraphReference}, want: graphReferencePrefix},
		{name: "GRAPH parenthesized", src: "GRAPH ($g)", want: `
			GraphReferenceValueExpression @1:1
			  Graph: ParenthesizedObjectExpression @1:7
			    Expression: DynamicParameterSpecification @1:8
			      Reference: GeneralParameterReference @1:8
			        Name: Identifier @1:9
			          Name: "g"
			          Form: extended
		`},
		{name: "TABLE ELEMENT_ID", src: "TABLE ELEMENT_ID(n)", pending: []string{"1:7: ISO production <element_id function> is not implemented"}},
		{name: "GRAPH COUNT", src: "GRAPH COUNT(*)", pending: []string{"1:7: ISO production <aggregate function> is not implemented"}},
		{name: "GRAPH list", src: "GRAPH [1]", pending: []string{"1:7: ISO production <list value constructor> is not implemented"}},
		{name: "GRAPH LIST", src: "GRAPH LIST [1]", pending: []string{"1:7: ISO production <list value constructor> is not implemented"}},
		{name: "GRAPH record", src: "GRAPH {a: 1}", pending: []string{"1:7: ISO production <record constructor> is not implemented"}},
		{name: "GRAPH PATH", src: "GRAPH PATH [n]", pending: []string{"1:7: ISO production <path value constructor> is not implemented"}},
		{name: "TABLE string", src: "TABLE 'x'", pending: []string{"1:7: " + stubUnsignedLiteral}},
		{name: "GRAPH integer", src: "GRAPH 1", pending: []string{"1:7: " + stubUnsignedLiteral}},
		{name: "GRAPH TRUE", src: "GRAPH TRUE", pending: []string{"1:7: " + stubUnsignedLiteral}},
		{name: "GRAPH DATE", src: "GRAPH DATE '2024-01-01'", pending: []string{"1:7: " + stubUnsignedLiteral}},
		// LET may open the next statement after a value expression, so GRAPH
		// LET is a variable named graph (referenceOperandKeywords).
		{name: "graph LET", src: "graph LET x = 1 IN x END", pending: []string{"1:1: " + stubBindingVariableReference}, errAt: "1:7"},
		// GRAPH and TABLE are non-reserved, so variables may be named so.
		{name: "variable graph", src: "graph.x", pending: []string{"1:1: " + stubBindingVariableReference}},
		{name: "variable graph divided", src: "graph / $x", pending: []string{"1:1: " + stubBindingVariableReference}},
		{name: "variable table compared", src: "table = $x", pending: []string{"1:1: " + stubBindingVariableReference}},
		// The alternatives areas AGGL and LIT own, which this area's
		// dispatch reaches until their own rules land.
		{name: "variable", src: "a", pending: []string{"1:1: " + stubBindingVariableReference}},
		{name: "integer", src: "1", pending: []string{"1:1: " + stubUnsignedLiteral}},
		{name: "NULL", src: "NULL", pending: []string{"1:1: " + stubUnsignedLiteral}},
		{name: "string", src: "'s' || $a", pending: []string{"1:1: " + stubUnsignedLiteral}},
		{name: "LET", src: "LET x = 1 IN x END", pending: []string{"1:5: ISO production <let variable definition list> is not implemented"}},
		{name: "searched CASE too deep", src: "(CASE WHEN $a THEN $b END)", opts: []Option{MaxDepth(1)}, err: `1:2: syntax error: brackets nested too deep: found "CASE"`},
		{name: "UNKNOWN", src: "UNKNOWN", pending: []string{"1:1: " + stubUnsignedLiteral}},
		{name: "LET too deep", src: "(LET x = 1 IN $a END)", opts: []Option{MaxDepth(1)}, err: `1:2: syntax error: brackets nested too deep: found "LET"`},
		{name: "VALUE", src: "VALUE {RETURN 1}", pending: []string{"1:7: ISO production <nested query specification> is not implemented"}},
	})
}

func TestParseCommonValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseCommonValueExpression, []productionCase{
		{name: "sum", src: "$a - SESSION_USER", want: `
			BinaryExpression @1:1
			  Operator: "-"
			  Left: DynamicParameterSpecification @1:1
			    Reference: GeneralParameterReference @1:1
			      Name: Identifier @1:2
			        Name: "a"
			        Form: extended
			  Right: SessionUser @1:6
		`},
		{name: "graph reference", src: "GRAPH g", want: `
			GraphReferenceValueExpression @1:1
			  Graph: Identifier @1:7
			    Name: "g"
			    Form: regular
		`},
		{name: "comparison", src: "$a = $b", err: `1:4: syntax error: found "=", expected end of input`},
		{name: "negation", src: "NOT $a", err: `1:1: syntax error: found "NOT", expected <value expression primary>`},
	})
}

func TestParseAggregatingValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseAggregatingValueExpression, []productionCase{
		{name: "comparison", src: "$a <> $b", want: `
			BinaryExpression @1:1
			  Operator: "<>"
			  Left: DynamicParameterSpecification @1:1
			    Reference: GeneralParameterReference @1:1
			      Name: Identifier @1:2
			        Name: "a"
			        Form: extended
			  Right: DynamicParameterSpecification @1:7
			    Reference: GeneralParameterReference @1:7
			      Name: Identifier @1:8
			        Name: "b"
			        Form: extended
		`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected <value expression primary>`},
	})
}

func TestParseReferenceValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseReferenceValueExpression, []productionCase{
		{name: "graph", src: "property graph g", want: `
			GraphReferenceValueExpression @1:1
			  Property: true
			  Graph: Identifier @1:16
			    Name: "g"
			    Form: regular
		`},
		{name: "primary", src: "$g", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "g"
			      Form: extended
		`},
		{name: "table", src: "binding table $t", want: `
			BindingTableReferenceValueExpression @1:1
			  Binding: true
			  Table: DynamicParameterSpecification @1:15
			    Reference: GeneralParameterReference @1:15
			      Name: Identifier @1:16
			        Name: "t"
			        Form: extended
		`},
		{name: "sum", src: "$a + $b", err: `1:4: syntax error: found "+", expected end of input`},
	})
}

func TestParseGraphReferenceValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseGraphReferenceValueExpression, []productionCase{
		{name: "keyword", src: "GRAPH HOME_GRAPH", pending: []string{"1:7: ISO production <graph reference> is not implemented"}, want: `
			GraphReferenceValueExpression @1:1
		`},
		{name: "primary", src: "($g)", want: `
			DynamicParameterSpecification @1:2
			  Reference: GeneralParameterReference @1:2
			    Name: Identifier @1:3
			      Name: "g"
			      Form: extended
		`},
		{name: "PROPERTY alone", src: "PROPERTY g", pending: []string{"1:1: " + stubBindingVariableReference}, err: `1:10: syntax error: found "g", expected end of input`},
		{name: "table keyword", src: "TABLE t", pending: []string{"1:1: " + stubBindingVariableReference}, err: `1:7: syntax error: found "t", expected end of input`},
	})
}

func TestParseBindingTableReferenceValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseBindingTableReferenceValueExpression, []productionCase{
		{name: "keyword", src: "TABLE $t", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: DynamicParameterSpecification @1:7
			    Reference: GeneralParameterReference @1:7
			      Name: Identifier @1:8
			        Name: "t"
			        Form: extended
		`},
		{name: "primary", src: "$t", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "t"
			      Form: extended
		`},
		{name: "graph keyword", src: "GRAPH g", pending: []string{"1:1: " + stubBindingVariableReference}, err: `1:7: syntax error: found "g", expected end of input`},
	})
}

func TestParseNodeAndEdgeReferenceValueExpression(t *testing.T) {
	cases := []productionCase{
		{name: "primary", src: "$n", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "n"
			      Form: extended
		`},
		{name: "variable", src: "n", pending: []string{"1:1: " + stubBindingVariableReference}},
		{name: "sum", src: "$n + $m", err: `1:4: syntax error: found "+", expected end of input`},
	}
	t.Run("node", func(t *testing.T) { testProduction(t, (*parser).parseNodeReferenceValueExpression, cases) })
	t.Run("edge", func(t *testing.T) { testProduction(t, (*parser).parseEdgeReferenceValueExpression, cases) })
}

func TestParseRecordExpression(t *testing.T) {
	testProduction(t, (*parser).parseRecordExpression, []productionCase{
		{name: "primary", src: "$r", want: `
			RecordExpression @1:1
			  Primary: DynamicParameterSpecification @1:1
			    Reference: GeneralParameterReference @1:1
			      Name: Identifier @1:2
			        Name: "r"
			        Form: extended
		`},
		{name: "concatenation", src: "$r || $s", err: `1:4: syntax error: found "||", expected end of input`},
	})
}

func TestParseValueExpressionPrimary(t *testing.T) {
	testProduction(t, (*parser).parseValueExpressionPrimary, []productionCase{
		{name: "parenthesized sum", src: "($a + $b)", want: `
			BinaryExpression @1:2
			  Operator: "+"
			  Left: DynamicParameterSpecification @1:2
			    Reference: GeneralParameterReference @1:2
			      Name: Identifier @1:3
			        Name: "a"
			        Form: extended
			  Right: DynamicParameterSpecification @1:7
			    Reference: GeneralParameterReference @1:7
			      Name: Identifier @1:8
			        Name: "b"
			        Form: extended
		`},
		{name: "sum", src: "$a + $b", err: `1:4: syntax error: found "+", expected end of input`},
		{name: "signed", src: "-$a", err: `1:1: syntax error: found "-", expected <value expression primary>`},
		{name: "graph reference", src: "GRAPH g", pending: []string{"1:1: " + stubBindingVariableReference}, err: `1:7: syntax error: found "g", expected end of input`},
	})
}

func TestParseParenthesizedValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseParenthesizedValueExpression, []productionCase{
		{name: "parameter", src: "( $a )", want: `
			DynamicParameterSpecification @1:3
			  Reference: GeneralParameterReference @1:3
			    Name: Identifier @1:4
			      Name: "a"
			      Form: extended
		`},
		{name: "no parenthesis", src: "$a", err: `1:1: syntax error: found "$a", expected "("`},
		{name: "unclosed", src: "($a $b)", err: `1:5: syntax error: found "$b", expected ")"`},
	})
}

func TestParseNonParenthesizedValueExpressionPrimary(t *testing.T) {
	testProduction(t, (*parser).parseNonParenthesizedValueExpressionPrimary, []productionCase{
		{name: "parameter", src: "$a", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "a"
			      Form: extended
		`},
		{name: "cast", src: "CAST($a AS STRING)", want: `
			CastSpecification @1:1
			  Operand: DynamicParameterSpecification @1:6
			    Reference: GeneralParameterReference @1:6
			      Name: Identifier @1:7
			        Name: "a"
			        Form: extended
			  Target: CharacterStringType @1:12
			    Name: "STRING"
		`},
		{name: "parenthesized", src: "($a)", err: `1:1: syntax error: found "(", expected <non-parenthesized value expression primary>`},
		{name: "variable", src: "x", pending: []string{"1:1: " + stubBindingVariableReference}},
	})
}

func TestParseNonParenthesizedValueExpressionPrimarySpecialCase(t *testing.T) {
	testProduction(t, (*parser).parseNonParenthesizedValueExpressionPrimarySpecialCase, []productionCase{
		{name: "parameter", src: "$a", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "a"
			      Form: extended
		`},
		{name: "case", src: "COALESCE($a, $b)", want: `
			CoalesceExpression @1:1
			  Expressions: [2]
			    [0] DynamicParameterSpecification @1:10
			      Reference: GeneralParameterReference @1:10
			        Name: Identifier @1:11
			          Name: "a"
			          Form: extended
			    [1] DynamicParameterSpecification @1:14
			      Reference: GeneralParameterReference @1:14
			        Name: Identifier @1:15
			          Name: "b"
			          Form: extended
		`},
		{name: "parenthesized", src: "($a)", err: `1:1: syntax error: found "(", expected <non-parenthesized value expression primary special case>`},
		// A bare <binding variable reference> is the other alternative of a
		// <non-parenthesized value expression primary>, not a special case.
		{name: "variable", src: "x", pending: []string{"1:1: " + stubBindingVariableReference}, errAt: "1:1"},
	})
}

func TestParseValueSpecification(t *testing.T) {
	testProduction(t, (*parser).parseValueSpecification, []productionCase{
		{name: "parameter", src: "$a", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "a"
			      Form: extended
		`},
		{name: "SESSION_USER", src: "SESSION_USER", want: `
			SessionUser @1:1
		`},
		{name: "literal", src: "-1", pending: []string{"1:1: ISO production <literal> is not implemented"}},
	})
}

func TestParseUnsignedValueSpecification(t *testing.T) {
	testProduction(t, (*parser).parseUnsignedValueSpecification, []productionCase{
		{name: "SESSION_USER", src: "SESSION_USER", want: `
			SessionUser @1:1
		`},
		{name: "literal", src: "1", pending: []string{"1:1: " + stubUnsignedLiteral}},
	})
}

func TestParseGeneralValueSpecification(t *testing.T) {
	testProduction(t, (*parser).parseGeneralValueSpecification, []productionCase{
		{name: "parameter", src: "$p", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "p"
			      Form: extended
		`},
		{name: "SESSION_USER", src: "Session_User", want: `
			SessionUser @1:1
		`},
		{name: "substituted parameter", src: "$$p", err: `1:1: syntax error: found "$$p", expected <general value specification>`},
		{name: "literal", src: "1", err: `1:1: syntax error: found "1", expected <general value specification>`},
	})
}

func TestParseDynamicParameterSpecification(t *testing.T) {
	testProduction(t, (*parser).parseDynamicParameterSpecification, []productionCase{
		{name: "parameter", src: "$p", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "p"
			      Form: extended
		`},
		{name: "SESSION_USER", src: "SESSION_USER", err: `1:1: syntax error: found "SESSION_USER", expected <general parameter reference>`},
	})
}

func TestParseNonNegativeIntegerSpecification(t *testing.T) {
	testProduction(t, (*parser).parseNonNegativeIntegerSpecification, []productionCase{
		{name: "integer", src: "10", want: `
			UnsignedInteger @1:1
			  Text: "10"
			  Base: 10
		`},
		{name: "parameter", src: "$n", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "n"
			      Form: extended
		`},
		{name: "negative", src: "-1", err: `1:1: syntax error: found "-", expected <non-negative integer specification>`},
		{name: "variable", src: "n", err: `1:1: syntax error: found "n", expected <non-negative integer specification>`},
		{name: "decimal", src: "1.5", err: `1:1: syntax error: found "1.5", expected <non-negative integer specification>`},
	})
}

func TestParseLetValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseLetValueExpression, []productionCase{
		{name: "let", src: "LET x = $a IN x END", pending: []string{"1:5: ISO production <let variable definition list> is not implemented"}},
		{name: "not LET", src: "$a", err: `1:1: syntax error: found "$a", expected LET`},
	})
}

func TestParseValueQueryExpression(t *testing.T) {
	testProduction(t, (*parser).parseValueQueryExpression, []productionCase{
		{name: "value", src: "VALUE {RETURN $a}", pending: []string{"1:7: ISO production <nested query specification> is not implemented"}},
		{name: "not VALUE", src: "$a", err: `1:1: syntax error: found "$a", expected VALUE`},
	})
}

func TestParseCaseExpression(t *testing.T) {
	testProduction(t, (*parser).parseCaseExpression, []productionCase{
		{name: "simple", src: "CASE $a WHEN $b THEN $c ELSE SESSION_USER END", want: `
			SimpleCase @1:1
			  Operand: DynamicParameterSpecification @1:6
			    Reference: GeneralParameterReference @1:6
			      Name: Identifier @1:7
			        Name: "a"
			        Form: extended
			  Whens: [1]
			    [0] SimpleWhenClause @1:9
			      Operands: WhenOperandList @1:14
			        Operands: [1]
			          [0] PrimaryWhenOperand @1:14
			            Primary: DynamicParameterSpecification @1:14
			              Reference: GeneralParameterReference @1:14
			                Name: Identifier @1:15
			                  Name: "b"
			                  Form: extended
			      Result: DynamicParameterSpecification @1:22
			        Reference: GeneralParameterReference @1:22
			          Name: Identifier @1:23
			            Name: "c"
			            Form: extended
			  Else: ElseClause @1:25
			    Result: SessionUser @1:30
		`},
		{name: "NULLIF", src: "NULLIF($a, $b)", want: `
			NullIfExpression @1:1
			  Left: DynamicParameterSpecification @1:8
			    Reference: GeneralParameterReference @1:8
			      Name: Identifier @1:9
			        Name: "a"
			        Form: extended
			  Right: DynamicParameterSpecification @1:12
			    Reference: GeneralParameterReference @1:12
			      Name: Identifier @1:13
			        Name: "b"
			        Form: extended
		`},
		{name: "searched", src: "CASE WHEN $a THEN $b END", pending: []string{"1:11: ISO production <search condition> is not implemented"}},
		{name: "case in a value expression", src: "CASE $a WHEN $b THEN $c END + $d", err: `1:29: syntax error: found "+", expected end of input`},
	})
}

func TestCaseExpressionInValueExpression(t *testing.T) {
	testProduction(t, (*parser).parseValueExpression, []productionCase{
		{name: "case operand of a sum", src: "CASE $a WHEN $b THEN $c END + $d", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: SimpleCase @1:1
			    Operand: DynamicParameterSpecification @1:6
			      Reference: GeneralParameterReference @1:6
			        Name: Identifier @1:7
			          Name: "a"
			          Form: extended
			    Whens: [1]
			      [0] SimpleWhenClause @1:9
			        Operands: WhenOperandList @1:14
			          Operands: [1]
			            [0] PrimaryWhenOperand @1:14
			              Primary: DynamicParameterSpecification @1:14
			                Reference: GeneralParameterReference @1:14
			                  Name: Identifier @1:15
			                    Name: "b"
			                    Form: extended
			        Result: DynamicParameterSpecification @1:22
			          Reference: GeneralParameterReference @1:22
			            Name: Identifier @1:23
			              Name: "c"
			              Form: extended
			  Right: DynamicParameterSpecification @1:31
			    Reference: GeneralParameterReference @1:31
			      Name: Identifier @1:32
			        Name: "d"
			        Form: extended
		`},
	})
}

func TestParseCaseAbbreviation(t *testing.T) {
	testProduction(t, (*parser).parseCaseAbbreviation, []productionCase{
		{name: "COALESCE of three", src: "coalesce($a, $b, $c)", want: `
			CoalesceExpression @1:1
			  Expressions: [3]
			    [0] DynamicParameterSpecification @1:10
			      Reference: GeneralParameterReference @1:10
			        Name: Identifier @1:11
			          Name: "a"
			          Form: extended
			    [1] DynamicParameterSpecification @1:14
			      Reference: GeneralParameterReference @1:14
			        Name: Identifier @1:15
			          Name: "b"
			          Form: extended
			    [2] DynamicParameterSpecification @1:18
			      Reference: GeneralParameterReference @1:18
			        Name: Identifier @1:19
			          Name: "c"
			          Form: extended
		`},
		{name: "COALESCE of one", src: "COALESCE($a)", err: `1:12: syntax error: found ")", expected ","`},
		{name: "NULLIF of one", src: "NULLIF($a)", err: `1:10: syntax error: found ")", expected ","`},
		{name: "NULLIF of three", src: "NULLIF($a, $b, $c)", err: `1:14: syntax error: found ",", expected ")"`},
		{name: "no parenthesis", src: "NULLIF $a", err: `1:8: syntax error: found "$a", expected "("`},
		{name: "CASE", src: "CASE", err: `1:1: syntax error: found "CASE", expected NULLIF or COALESCE`},
	})
}

func TestParseCaseSpecification(t *testing.T) {
	testProduction(t, (*parser).parseCaseSpecification, []productionCase{
		{name: "two whens", src: "CASE $a WHEN $b, $c THEN $d WHEN $e THEN $f END", want: `
			SimpleCase @1:1
			  Operand: DynamicParameterSpecification @1:6
			    Reference: GeneralParameterReference @1:6
			      Name: Identifier @1:7
			        Name: "a"
			        Form: extended
			  Whens: [2]
			    [0] SimpleWhenClause @1:9
			      Operands: WhenOperandList @1:14
			        Operands: [2]
			          [0] PrimaryWhenOperand @1:14
			            Primary: DynamicParameterSpecification @1:14
			              Reference: GeneralParameterReference @1:14
			                Name: Identifier @1:15
			                  Name: "b"
			                  Form: extended
			          [1] PrimaryWhenOperand @1:18
			            Primary: DynamicParameterSpecification @1:18
			              Reference: GeneralParameterReference @1:18
			                Name: Identifier @1:19
			                  Name: "c"
			                  Form: extended
			      Result: DynamicParameterSpecification @1:26
			        Reference: GeneralParameterReference @1:26
			          Name: Identifier @1:27
			            Name: "d"
			            Form: extended
			    [1] SimpleWhenClause @1:29
			      Operands: WhenOperandList @1:34
			        Operands: [1]
			          [0] PrimaryWhenOperand @1:34
			            Primary: DynamicParameterSpecification @1:34
			              Reference: GeneralParameterReference @1:34
			                Name: Identifier @1:35
			                  Name: "e"
			                  Form: extended
			      Result: DynamicParameterSpecification @1:42
			        Reference: GeneralParameterReference @1:42
			          Name: Identifier @1:43
			            Name: "f"
			            Form: extended
		`},
		{name: "searched", src: "CASE WHEN $a THEN $b ELSE $c END", pending: []string{"1:11: ISO production <search condition> is not implemented"}},
		{name: "no when", src: "CASE $a ELSE $b END", err: `1:9: syntax error: found "ELSE", expected WHEN`},
		{name: "no END", src: "CASE $a WHEN $b THEN $c", err: `1:24: syntax error: found end of input, expected END`},
		{name: "parenthesized operand", src: "CASE ($a) WHEN $b THEN $c END", err: `1:6: syntax error: found "(", expected <non-parenthesized value expression primary>`},
	})
}

func TestParseSimpleCase(t *testing.T) {
	testProduction(t, (*parser).parseSimpleCase, []productionCase{
		{name: "else", src: "CASE SESSION_USER WHEN $u THEN $a ELSE $b END", want: `
			SimpleCase @1:1
			  Operand: SessionUser @1:6
			  Whens: [1]
			    [0] SimpleWhenClause @1:19
			      Operands: WhenOperandList @1:24
			        Operands: [1]
			          [0] PrimaryWhenOperand @1:24
			            Primary: DynamicParameterSpecification @1:24
			              Reference: GeneralParameterReference @1:24
			                Name: Identifier @1:25
			                  Name: "u"
			                  Form: extended
			      Result: DynamicParameterSpecification @1:32
			        Reference: GeneralParameterReference @1:32
			          Name: Identifier @1:33
			            Name: "a"
			            Form: extended
			  Else: ElseClause @1:35
			    Result: DynamicParameterSpecification @1:40
			      Reference: GeneralParameterReference @1:40
			        Name: Identifier @1:41
			          Name: "b"
			          Form: extended
		`},
		{name: "variable operand", src: "CASE x WHEN $a THEN $b END", pending: []string{"1:6: " + stubBindingVariableReference}},
		{name: "comparison when", src: "CASE $a WHEN > $b THEN $c END", pending: []string{"1:14: ISO production <comparison predicate part 2> is not implemented"}},
		{name: "nested within MaxDepth", src: "CASE $a WHEN $b THEN CASE $c WHEN $d THEN $e END END", opts: []Option{MaxDepth(2)}, want: `
			SimpleCase @1:1
			  Operand: DynamicParameterSpecification @1:6
			    Reference: GeneralParameterReference @1:6
			      Name: Identifier @1:7
			        Name: "a"
			        Form: extended
			  Whens: [1]
			    [0] SimpleWhenClause @1:9
			      Operands: WhenOperandList @1:14
			        Operands: [1]
			          [0] PrimaryWhenOperand @1:14
			            Primary: DynamicParameterSpecification @1:14
			              Reference: GeneralParameterReference @1:14
			                Name: Identifier @1:15
			                  Name: "b"
			                  Form: extended
			      Result: SimpleCase @1:22
			        Operand: DynamicParameterSpecification @1:27
			          Reference: GeneralParameterReference @1:27
			            Name: Identifier @1:28
			              Name: "c"
			              Form: extended
			        Whens: [1]
			          [0] SimpleWhenClause @1:30
			            Operands: WhenOperandList @1:35
			              Operands: [1]
			                [0] PrimaryWhenOperand @1:35
			                  Primary: DynamicParameterSpecification @1:35
			                    Reference: GeneralParameterReference @1:35
			                      Name: Identifier @1:36
			                        Name: "d"
			                        Form: extended
			            Result: DynamicParameterSpecification @1:43
			              Reference: GeneralParameterReference @1:43
			                Name: Identifier @1:44
			                  Name: "e"
			                  Form: extended
		`},
		// Each CASE gives its level back at END, so siblings fit a depth
		// that holds one at a time.
		{name: "siblings within MaxDepth", src: "CASE $a WHEN $b THEN CASE $c WHEN $d THEN $e END ELSE CASE $f WHEN $g THEN $h END END", opts: []Option{MaxDepth(2)}, want: `
			SimpleCase @1:1
			  Operand: DynamicParameterSpecification @1:6
			    Reference: GeneralParameterReference @1:6
			      Name: Identifier @1:7
			        Name: "a"
			        Form: extended
			  Whens: [1]
			    [0] SimpleWhenClause @1:9
			      Operands: WhenOperandList @1:14
			        Operands: [1]
			          [0] PrimaryWhenOperand @1:14
			            Primary: DynamicParameterSpecification @1:14
			              Reference: GeneralParameterReference @1:14
			                Name: Identifier @1:15
			                  Name: "b"
			                  Form: extended
			      Result: SimpleCase @1:22
			        Operand: DynamicParameterSpecification @1:27
			          Reference: GeneralParameterReference @1:27
			            Name: Identifier @1:28
			              Name: "c"
			              Form: extended
			        Whens: [1]
			          [0] SimpleWhenClause @1:30
			            Operands: WhenOperandList @1:35
			              Operands: [1]
			                [0] PrimaryWhenOperand @1:35
			                  Primary: DynamicParameterSpecification @1:35
			                    Reference: GeneralParameterReference @1:35
			                      Name: Identifier @1:36
			                        Name: "d"
			                        Form: extended
			            Result: DynamicParameterSpecification @1:43
			              Reference: GeneralParameterReference @1:43
			                Name: Identifier @1:44
			                  Name: "e"
			                  Form: extended
			  Else: ElseClause @1:50
			    Result: SimpleCase @1:55
			      Operand: DynamicParameterSpecification @1:60
			        Reference: GeneralParameterReference @1:60
			          Name: Identifier @1:61
			            Name: "f"
			            Form: extended
			      Whens: [1]
			        [0] SimpleWhenClause @1:63
			          Operands: WhenOperandList @1:68
			            Operands: [1]
			              [0] PrimaryWhenOperand @1:68
			                Primary: DynamicParameterSpecification @1:68
			                  Reference: GeneralParameterReference @1:68
			                    Name: Identifier @1:69
			                      Name: "g"
			                      Form: extended
			          Result: DynamicParameterSpecification @1:76
			            Reference: GeneralParameterReference @1:76
			              Name: Identifier @1:77
			                Name: "h"
			                Form: extended
		`},
		{name: "nested too deep", src: "CASE $a WHEN $b THEN CASE $c WHEN $d THEN CASE $e WHEN $f THEN $g END END END", opts: []Option{MaxDepth(2)}, err: `1:43: syntax error: brackets nested too deep: found "CASE"`},
		{name: "two elses", src: "CASE $a WHEN $b THEN $c ELSE $d ELSE $e END", err: `1:33: syntax error: found "ELSE", expected END`},
	})
}

func TestParseSearchedCase(t *testing.T) {
	testProduction(t, (*parser).parseSearchedCase, []productionCase{
		{name: "searched", src: "CASE WHEN $a = $b THEN $c END", pending: []string{"1:11: ISO production <search condition> is not implemented"}},
		{name: "no when", src: "CASE END", err: `1:6: syntax error: found "END", expected WHEN`},
	})
}

func TestParseSimpleWhenClause(t *testing.T) {
	testProduction(t, (*parser).parseSimpleWhenClause, []productionCase{
		{name: "parameter", src: "WHEN $a THEN $b", want: `
			SimpleWhenClause @1:1
			  Operands: WhenOperandList @1:6
			    Operands: [1]
			      [0] PrimaryWhenOperand @1:6
			        Primary: DynamicParameterSpecification @1:6
			          Reference: GeneralParameterReference @1:6
			            Name: Identifier @1:7
			              Name: "a"
			              Form: extended
			  Result: DynamicParameterSpecification @1:14
			    Reference: GeneralParameterReference @1:14
			      Name: Identifier @1:15
			        Name: "b"
			        Form: extended
		`},
		{name: "no THEN", src: "WHEN $a $b", err: `1:9: syntax error: found "$b", expected THEN`},
		{name: "NULL result", src: "WHEN $a THEN NULL", pending: []string{"1:14: " + stubUnsignedLiteral}},
	})
}

func TestParseSearchedWhenClause(t *testing.T) {
	testProduction(t, (*parser).parseSearchedWhenClause, []productionCase{
		{name: "condition", src: "WHEN $a IS NULL THEN $b", pending: []string{"1:6: ISO production <search condition> is not implemented"}},
		{name: "no WHEN", src: "THEN $b", err: `1:1: syntax error: found "THEN", expected WHEN`},
	})
}

func TestParseElseClause(t *testing.T) {
	testProduction(t, (*parser).parseElseClause, []productionCase{
		{name: "else", src: "ELSE $a || $b", want: `
			ElseClause @1:1
			  Result: BinaryExpression @1:6
			    Operator: "||"
			    Left: DynamicParameterSpecification @1:6
			      Reference: GeneralParameterReference @1:6
			        Name: Identifier @1:7
			          Name: "a"
			          Form: extended
			    Right: DynamicParameterSpecification @1:12
			      Reference: GeneralParameterReference @1:12
			        Name: Identifier @1:13
			          Name: "b"
			          Form: extended
		`},
		{name: "no result", src: "ELSE", err: `1:5: syntax error: found end of input, expected <value expression primary>`},
	})
}

func TestParseCaseOperand(t *testing.T) {
	testProduction(t, (*parser).parseCaseOperand, []productionCase{
		{name: "parameter", src: "$a", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "a"
			      Form: extended
		`},
		{name: "element variable", src: "e", pending: []string{"1:1: " + stubBindingVariableReference}},
		{name: "sum", src: "$a + $b", err: `1:4: syntax error: found "+", expected end of input`},
	})
}

func TestParseWhenOperandList(t *testing.T) {
	testProduction(t, (*parser).parseWhenOperandList, []productionCase{
		{name: "two", src: "$a, SESSION_USER", want: `
			WhenOperandList @1:1
			  Operands: [2]
			    [0] PrimaryWhenOperand @1:1
			      Primary: DynamicParameterSpecification @1:1
			        Reference: GeneralParameterReference @1:1
			          Name: Identifier @1:2
			            Name: "a"
			            Form: extended
			    [1] PrimaryWhenOperand @1:5
			      Primary: SessionUser @1:5
		`},
		{name: "trailing comma", src: "$a,", err: `1:4: syntax error: found end of input, expected <value expression primary>`},
		{name: "second part after a primary", src: "$a, IS NULL", pending: []string{"1:5: ISO production <null predicate part 2> is not implemented"}},
	})
}

// TestParseWhenOperand holds the dispatch to each predicate's second part:
// a row stops at the stub of the part it chose, at its first token.
func TestParseWhenOperand(t *testing.T) {
	part := func(name string) []string {
		return []string{"1:1: ISO production <" + name + "> is not implemented"}
	}
	testProduction(t, (*parser).parseWhenOperand, []productionCase{
		{name: "primary", src: "$a", want: `
			PrimaryWhenOperand @1:1
			  Primary: DynamicParameterSpecification @1:1
			    Reference: GeneralParameterReference @1:1
			      Name: Identifier @1:2
			        Name: "a"
			        Form: extended
		`},
		{name: "=", src: "= $a", pending: part("comparison predicate part 2")},
		{name: "<>", src: "<> $a", pending: part("comparison predicate part 2")},
		{name: "<", src: "< $a", pending: part("comparison predicate part 2")},
		{name: ">", src: "> $a", pending: part("comparison predicate part 2")},
		{name: "<=", src: "<= $a", pending: part("comparison predicate part 2")},
		{name: ">=", src: ">= $a", pending: part("comparison predicate part 2")},
		{name: "IS NULL", src: "IS NULL", pending: part("null predicate part 2")},
		{name: "IS NOT NULL", src: "IS NOT NULL", pending: part("null predicate part 2")},
		{name: "IS TYPED", src: "IS TYPED INT", pending: part("value type predicate part 2")},
		{name: "IS ::", src: "IS NOT :: INT", pending: part("value type predicate part 2")},
		{name: "bare ::", src: ":: INT", err: `1:1: syntax error: found "::", expected <value expression primary>`},
		{name: "IS NORMALIZED", src: "IS NORMALIZED", pending: part("normalized predicate part 2")},
		{name: "IS NFKC NORMALIZED", src: "IS NOT NFKC NORMALIZED", pending: part("normalized predicate part 2")},
		{name: "IS NFC", src: "IS NFC NORMALIZED", pending: part("normalized predicate part 2")},
		{name: "IS NFD", src: "IS NFD NORMALIZED", pending: part("normalized predicate part 2")},
		{name: "IS NFKD", src: "IS NFKD NORMALIZED", pending: part("normalized predicate part 2")},
		{name: "IS DIRECTED", src: "IS DIRECTED", pending: part("directed predicate part 2")},
		{name: "IS LABELED", src: "IS NOT LABELED L", pending: part("labeled predicate part 2")},
		{name: ":", src: ": L", pending: part("labeled predicate part 2")},
		{name: "IS SOURCE OF", src: "IS SOURCE OF e", pending: part("source predicate part 2")},
		{name: "IS DESTINATION OF", src: "IS NOT DESTINATION OF e", pending: part("destination predicate part 2")},
		{name: "IS TRUE", src: "IS TRUE", err: `1:4: syntax error: found "TRUE", expected NULL, TYPED, "::", NORMALIZED, NFC, NFD, NFKC, NFKD, DIRECTED, LABELED, SOURCE or DESTINATION`},
		{name: "IS NOT end", src: "IS NOT", err: `1:7: syntax error: found end of input, expected NULL, TYPED, "::", NORMALIZED, NFC, NFD, NFKC, NFKD, DIRECTED, LABELED, SOURCE or DESTINATION`},
		{name: "parenthesized", src: "($a)", err: `1:1: syntax error: found "(", expected <non-parenthesized value expression primary>`},
	})
}

func TestParseResult(t *testing.T) {
	cases := []productionCase{
		{name: "sum", src: "$a + 1", pending: []string{"1:6: " + stubUnsignedLiteral}},
		{name: "NULL", src: "NULL", pending: []string{"1:1: " + stubUnsignedLiteral}},
		{name: "comparison", src: "$a = SESSION_USER", want: `
			BinaryExpression @1:1
			  Operator: "="
			  Left: DynamicParameterSpecification @1:1
			    Reference: GeneralParameterReference @1:1
			      Name: Identifier @1:2
			        Name: "a"
			        Form: extended
			  Right: SessionUser @1:6
		`},
	}
	t.Run("result", func(t *testing.T) { testProduction(t, (*parser).parseResult, cases) })
	t.Run("result expression", func(t *testing.T) { testProduction(t, (*parser).parseResultExpression, cases) })
}

func TestParseCastSpecification(t *testing.T) {
	testProduction(t, (*parser).parseCastSpecification, []productionCase{
		{name: "cast", src: "CAST($a + $b AS INT64)", want: `
			CastSpecification @1:1
			  Operand: BinaryExpression @1:6
			    Operator: "+"
			    Left: DynamicParameterSpecification @1:6
			      Reference: GeneralParameterReference @1:6
			        Name: Identifier @1:7
			          Name: "a"
			          Form: extended
			    Right: DynamicParameterSpecification @1:11
			      Reference: GeneralParameterReference @1:11
			        Name: Identifier @1:12
			          Name: "b"
			          Form: extended
			  Target: SignedBinaryExactNumericType @1:17
			    Name: "INT64"
		`},
		{name: "NULL", src: "CAST(NULL AS STRING)", pending: []string{"1:6: " + stubUnsignedLiteral}},
		{name: "no AS", src: "CAST($a INT)", err: `1:9: syntax error: found "INT", expected AS`},
		{name: "no target", src: "CAST($a AS)", err: `1:11: syntax error: found ")", expected <value type>`},
		{name: "unclosed", src: "CAST($a AS INT", err: `1:15: syntax error: found end of input, expected ")"`},
		{name: "no parenthesis", src: "CAST $a", err: `1:6: syntax error: found "$a", expected "("`},
	})
}

func TestParseCastOperand(t *testing.T) {
	testProduction(t, (*parser).parseCastOperand, []productionCase{
		{name: "parameter", src: "$a", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "a"
			      Form: extended
		`},
		{name: "NULL", src: "NULL", pending: []string{"1:1: " + stubUnsignedLiteral}},
	})
}

func TestParseCastTarget(t *testing.T) {
	testProduction(t, (*parser).parseCastTarget, []productionCase{
		{name: "type", src: "BOOL", want: `
			BooleanType @1:1
			  Name: "BOOL"
		`},
		{name: "not a type", src: "$a", err: `1:1: syntax error: found "$a", expected <value type>`},
	})
}

// TestVEXPGivesDepthBack holds that CASE and LET, which count a level of
// nesting with descend, give it back whatever their parse ends in: the
// searched CASE and LET rows stop inside another area's production, and the
// simple CASE row succeeds.
func TestVEXPGivesDepthBack(t *testing.T) {
	for _, src := range []string{
		"CASE $a WHEN $b THEN $c END",
		"CASE WHEN $a THEN $b END",
		"LET x = 1 IN x END",
		"CASE $a WHEN $b THEN $c ELSE",
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		_, err = p.parseValueExpression()
		t.Logf("%q: %v", src, err)
		mustEqual(t, 0, p.depth, "%q", src)
	}
}
