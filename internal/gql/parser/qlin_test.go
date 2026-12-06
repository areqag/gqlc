package parser

import (
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area QLIN's tests, and its registration with the ISO production gate
// (gate_test.go). Area QLIN owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "QLIN", bead: "gqlc-ie2fj.6.5", files: []string{"qlin.go"}, absentRatchet: 0})
}

// stopAt is the text of the ErrUnimplemented another area's stub for
// production returns at pos, for a row's pending list.
func stopAt(pos, production string) string {
	return pos + ": ISO production <" + production + "> is not implemented"
}

// The stubs of other areas that QLIN's productions reach.
const (
	bindingTableRef  = "binding table reference value expression"
	bindingVarRef    = "binding variable reference"
	callProcedure    = "call procedure statement"
	graphPattern     = "graph pattern binding table"
	listValue        = "list value expression"
	nestedQuery      = "nested query specification"
	nonNegativeInt   = "non-negative integer specification"
	primitiveResult  = "primitive result statement"
	searchCondition  = "search condition"
	selectStatement  = "select statement"
	setQuantifier    = "set quantifier"
	sortKeyExpr      = "aggregating value expression"
	useGraph         = "use graph clause"
	valueExpression  = "value expression"
	valueVariableDef = "value variable definition"
)

func TestCompositeQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseCompositeQueryStatement, []productionCase{
		{name: "one primary", src: "RETURN 1", pending: []string{stopAt("1:1", primitiveResult)}, want: `
			CompositeQueryStatement @1:1
			  Expression: CompositeQueryExpression @1:1
			    Primary: AmbientLinearQueryAndPrimitiveResult @1:1`},
		{name: "no linear query", src: "UNION RETURN 1", err: `1:1: syntax error: found "UNION", expected <simple query statement>, <primitive result statement> or <nested query specification>`},
	})
}

func TestCompositeQueryExpression(t *testing.T) {
	testProduction(t, (*parser).parseCompositeQueryExpression, []productionCase{
		{name: "left-nested", src: "RETURN 1 UNION RETURN 2 OTHERWISE RETURN 3", pending: []string{stopAt("1:1", primitiveResult)}, want: `
			CompositeQueryExpression @1:1
			  Left: CompositeQueryExpression @1:1
			    Left: CompositeQueryExpression @1:1
			      Primary: AmbientLinearQueryAndPrimitiveResult @1:1`},
		{name: "set quantifier", src: "{ RETURN 1 } EXCEPT DISTINCT { RETURN 2 }", pending: []string{stopAt("1:1", nestedQuery)}},
		{name: "focused primary after a conjunction", src: "RETURN 1 INTERSECT USE g RETURN 2", pending: []string{stopAt("1:1", primitiveResult)}},
		{name: "conjunction without a primary", src: "MATCH (a) RETURN a UNION", pending: []string{stopAt("1:7", graphPattern)}, errAt: "1:25"},
	})
}

func TestQueryConjunction(t *testing.T) {
	testProduction(t, (*parser).parseQueryConjunction, []productionCase{
		{name: "otherwise", src: "otherwise", want: `
			QueryConjunction @1:1
			  Otherwise: true
		`},
		{name: "set operator", src: "UNION", want: `
			QueryConjunction @1:1
			  SetOperator: SetOperator @1:1
			    Operator: "UNION"
		`},
		{name: "neither", src: "MINUS", err: `1:1: syntax error: found "MINUS", expected UNION, EXCEPT, INTERSECT or OTHERWISE`},
	})
}

func TestSetOperator(t *testing.T) {
	testProduction(t, (*parser).parseSetOperator, []productionCase{
		{name: "union", src: "UNION", want: `
			SetOperator @1:1
			  Operator: "UNION"
		`},
		{name: "except in lower case", src: "except", want: `
			SetOperator @1:1
			  Operator: "EXCEPT"
		`},
		{name: "intersect", src: "INTERSECT", want: `
			SetOperator @1:1
			  Operator: "INTERSECT"
		`},
		{name: "all", src: "UNION ALL", pending: []string{stopAt("1:7", setQuantifier)}, want: `
			SetOperator @1:1
			  Operator: "UNION"
			  Quantifier: SetQuantifier @1:7
		`},
		{name: "distinct", src: "INTERSECT DISTINCT", pending: []string{stopAt("1:11", setQuantifier)}, want: `
			SetOperator @1:1
			  Operator: "INTERSECT"
			  Quantifier: SetQuantifier @1:11
		`},
		{name: "otherwise is a conjunction, not a set operator", src: "OTHERWISE", err: `1:1: syntax error: found "OTHERWISE", expected UNION, EXCEPT or INTERSECT`},
	})
}

func TestCompositeQueryPrimary(t *testing.T) {
	testProduction(t, (*parser).parseCompositeQueryPrimary, []productionCase{
		{name: "ambient", src: "FINISH", pending: []string{stopAt("1:1", primitiveResult)}, want: `
			AmbientLinearQueryAndPrimitiveResult @1:1`},
		{name: "focused", src: "USE g FINISH", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedPrimitiveResultStatement @1:1
			  UseGraph: UseGraphClause @1:5`},
	})
}

func TestLinearQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseLinearQueryStatement, []productionCase{
		{name: "select is focused", src: "SELECT *", pending: []string{stopAt("1:1", selectStatement)}, want: `
			SelectStatement @1:1`},
		{name: "use is focused", src: "USE g { RETURN 1 }", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedNestedQuerySpecification @1:1
			  UseGraph: UseGraphClause @1:5`},
		{name: "brace is ambient", src: "{ RETURN 1 }", pending: []string{stopAt("1:1", nestedQuery)}, want: `
			NestedQuerySpecification @1:1`},
		{name: "match is ambient", src: "MATCH (a) RETURN a", pending: []string{stopAt("1:7", graphPattern)}, want: `
			AmbientLinearQueryAndPrimitiveResult @1:1
			  Statement: SimpleLinearQueryStatement @1:1
			    Statements: [1]
			      [0] SimpleMatchStatement @1:1
			        Pattern: GraphPatternBindingTable @1:7`},
	})
}

func TestFocusedLinearQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseFocusedLinearQueryStatement, []productionCase{
		{name: "parts", src: "USE g MATCH (a) USE h MATCH (b) RETURN b", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedLinearQueryStatementParts @1:1
			  Parts: [1]
			    [0] FocusedLinearQueryStatementPart @1:1
			      UseGraph: UseGraphClause @1:5`},
		{name: "one part", src: "USE g LIMIT 1 FINISH", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedLinearQueryStatementParts @1:1
			  Last: FocusedLinearQueryAndPrimitiveResultStatementPart @1:1
			    UseGraph: UseGraphClause @1:5`},
		{name: "primitive result", src: "USE g RETURN 1", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedPrimitiveResultStatement @1:1
			  UseGraph: UseGraphClause @1:5`},
		{name: "nested query", src: "USE g { RETURN 1 }", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedNestedQuerySpecification @1:1
			  UseGraph: UseGraphClause @1:5`},
		{name: "select", src: "SELECT 1", pending: []string{stopAt("1:1", selectStatement)}, want: `
			SelectStatement @1:1`},
		{name: "last part needs a simple linear query", src: "USE g MATCH (a) USE h RETURN a", pending: []string{stopAt("1:1", useGraph)}, errAt: "1:23"},
		{name: "nested query only after the first use", src: "USE g MATCH (a) USE h { RETURN a }", pending: []string{stopAt("1:1", useGraph)}, errAt: "1:23"},
		{name: "parts must end in a result", src: "USE g MATCH (a)", pending: []string{stopAt("1:1", useGraph)}, errAt: "1:16"},
		{name: "nothing after use", src: "USE g", pending: []string{stopAt("1:1", useGraph)}, errAt: "1:6"},
	})
}

func TestFocusedLinearQueryStatementPart(t *testing.T) {
	testProduction(t, (*parser).parseFocusedLinearQueryStatementPart, []productionCase{
		{name: "part", src: "USE g FILTER a", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedLinearQueryStatementPart @1:1
			  UseGraph: UseGraphClause @1:5`},
		{name: "needs a simple linear query", src: "USE g RETURN 1", pending: []string{stopAt("1:1", useGraph)}, errAt: "1:7"},
	})
}

func TestFocusedLinearQueryAndPrimitiveResultStatementPart(t *testing.T) {
	testProduction(t, (*parser).parseFocusedLinearQueryAndPrimitiveResultStatementPart, []productionCase{
		{name: "part", src: "USE g LIMIT 1 RETURN 1", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedLinearQueryAndPrimitiveResultStatementPart @1:1
			  UseGraph: UseGraphClause @1:5`},
		{name: "needs a result", src: "USE g LIMIT 1 USE h", pending: []string{stopAt("1:1", useGraph)}, errAt: "1:15"},
	})
}

func TestFocusedPrimitiveResultStatement(t *testing.T) {
	testProduction(t, (*parser).parseFocusedPrimitiveResultStatement, []productionCase{
		{name: "finish", src: "USE g FINISH", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedPrimitiveResultStatement @1:1
			  UseGraph: UseGraphClause @1:5`},
		{name: "not a result", src: "USE g MATCH (a)", pending: []string{stopAt("1:1", useGraph)}, errAt: "1:7"},
	})
}

func TestFocusedNestedQuerySpecification(t *testing.T) {
	testProduction(t, (*parser).parseFocusedNestedQuerySpecification, []productionCase{
		{name: "nested", src: "USE g { RETURN 1 }", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedNestedQuerySpecification @1:1
			  UseGraph: UseGraphClause @1:5`},
	})
}

func TestAmbientLinearQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseAmbientLinearQueryStatement, []productionCase{
		{name: "result alone", src: "RETURN 1", pending: []string{stopAt("1:1", primitiveResult)}, want: `
			AmbientLinearQueryAndPrimitiveResult @1:1`},
		{name: "statements then result", src: "OFFSET 1 RETURN 1", pending: []string{stopAt("1:8", nonNegativeInt)}, want: `
			AmbientLinearQueryAndPrimitiveResult @1:1
			  Statement: SimpleLinearQueryStatement @1:1
			    Statements: [1]
			      [0] OffsetAndLimit @1:1
			        Offset: OffsetClause @1:1
			          Synonym: OffsetSynonym @1:1
			            Keyword: "OFFSET"`},
		{name: "nested query", src: "{ RETURN 1 }", pending: []string{stopAt("1:1", nestedQuery)}, want: `
			NestedQuerySpecification @1:1`},
		{name: "statements without a result", src: "LIMIT 1 INSERT (a)", pending: []string{stopAt("1:7", nonNegativeInt)}, err: `1:9: syntax error: found "INSERT", expected <simple query statement> or <primitive result statement>`},
		{name: "nothing", src: "DELETE a", err: `1:1: syntax error: found "DELETE", expected <simple query statement>, <primitive result statement> or <nested query specification>`},
		{name: "error inside a statement comes first", src: "OPTIONAL { } RETURN 1", err: `1:12: syntax error: found "}", expected MATCH or OPTIONAL`},
	})
}

func TestSimpleLinearQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleLinearQueryStatement, []productionCase{
		{name: "several", src: "LIMIT 1 FILTER a", pending: []string{stopAt("1:7", nonNegativeInt)}, want: `
			SimpleLinearQueryStatement @1:1
			  Statements: [2]
			    [0] LimitClause @1:1`},
		{name: "none", src: "RETURN 1", err: `1:1: syntax error: found "RETURN", expected <simple query statement>`},
	})
}

func TestSimpleQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleQueryStatement, []productionCase{
		{name: "call", src: "CALL p()", pending: []string{stopAt("1:1", callProcedure)}, want: `
			CallQueryStatement @1:1
			  Call: CallProcedureStatement @1:1`},
		{name: "optional call", src: "OPTIONAL CALL p()", pending: []string{stopAt("1:1", callProcedure)}, want: `
			CallQueryStatement @1:1
			  Call: CallProcedureStatement @1:1`},
		{name: "optional match", src: "OPTIONAL MATCH (a)", pending: []string{stopAt("1:16", graphPattern)}, want: `
			OptionalMatchStatement @1:1
			  Operand: OptionalOperand @1:10
			    Simple: SimpleMatchStatement @1:10
			      Pattern: GraphPatternBindingTable @1:16`},
		{name: "not one", src: "INSERT (a)", err: `1:1: syntax error: found "INSERT", expected <simple query statement>`},
	})
}

func TestPrimitiveQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parsePrimitiveQueryStatement, []productionCase{
		{name: "match", src: "MATCH (a)", pending: []string{stopAt("1:7", graphPattern)}, want: `
			SimpleMatchStatement @1:1`},
		{name: "let", src: "LET a = 1", pending: []string{stopAt("1:9", valueExpression)}, want: `
			LetStatement @1:1`},
		{name: "for", src: "FOR a IN b", pending: []string{stopAt("1:10", listValue)}, want: `
			ForStatement @1:1`},
		{name: "filter", src: "FILTER a", pending: []string{stopAt("1:8", searchCondition)}, want: `
			FilterStatement @1:1`},
		{name: "order by", src: "ORDER BY a", pending: []string{stopAt("1:10", sortKeyExpr)}, want: `
			OrderByAndPage @1:1`},
		{name: "skip", src: "SKIP 1", pending: []string{stopAt("1:6", nonNegativeInt)}, want: `
			OffsetAndLimit @1:1`},
		{name: "call is not primitive", src: "CALL p()", err: `1:1: syntax error: found "CALL", expected <primitive query statement>`},
	})
}

func TestMatchStatement(t *testing.T) {
	testProduction(t, (*parser).parseMatchStatement, []productionCase{
		{name: "simple", src: "MATCH (a)", pending: []string{stopAt("1:7", graphPattern)}, want: `
			SimpleMatchStatement @1:1
			  Pattern: GraphPatternBindingTable @1:7`},
		{name: "optional", src: "optional match (a)", pending: []string{stopAt("1:16", graphPattern)}, want: `
			OptionalMatchStatement @1:1`},
		{name: "neither", src: "RETURN a", err: `1:1: syntax error: found "RETURN", expected MATCH or OPTIONAL`},
	})
}

func TestSimpleMatchStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleMatchStatement, []productionCase{
		{name: "match", src: "MATCH (a)-[e]->(b)", pending: []string{stopAt("1:7", graphPattern)}, want: `
			SimpleMatchStatement @1:1
			  Pattern: GraphPatternBindingTable @1:7`},
		{name: "not match", src: "OPTIONAL MATCH (a)", err: `1:1: syntax error: found "OPTIONAL", expected MATCH`},
	})
}

func TestOptionalMatchStatement(t *testing.T) {
	testProduction(t, (*parser).parseOptionalMatchStatement, []productionCase{
		{name: "simple", src: "OPTIONAL MATCH (a)", pending: []string{stopAt("1:16", graphPattern)}, want: `
			OptionalMatchStatement @1:1
			  Operand: OptionalOperand @1:10
			    Simple: SimpleMatchStatement @1:10`},
		{name: "not optional", src: "MATCH (a)", err: `1:1: syntax error: found "MATCH", expected OPTIONAL`},
		{name: "call is a call query statement", src: "OPTIONAL CALL p()", err: `1:10: syntax error: found "CALL", expected MATCH, "{" or "("`},
	})
}

func TestOptionalOperand(t *testing.T) {
	testProduction(t, (*parser).parseOptionalOperand, []productionCase{
		{name: "simple", src: "MATCH (a)", pending: []string{stopAt("1:7", graphPattern)}, want: `
			OptionalOperand @1:1
			  Simple: SimpleMatchStatement @1:1
			    Pattern: GraphPatternBindingTable @1:7`},
		{name: "braces", src: "{ MATCH (a) OPTIONAL MATCH (b) }", pending: []string{stopAt("1:9", graphPattern)}, want: `
			OptionalOperand @1:1
			  Braces: MatchStatementBlock @1:3
			    Statements: [2]
			      [0] SimpleMatchStatement @1:3`},
		{name: "parentheses", src: "( MATCH (a) )", pending: []string{stopAt("1:9", graphPattern)}, want: `
			OptionalOperand @1:1
			  Parens: MatchStatementBlock @1:3
			    Statements: [1]
			      [0] SimpleMatchStatement @1:3`},
		{name: "empty block", src: "{ }", err: `1:3: syntax error: found "}", expected MATCH or OPTIONAL`},
		{name: "mismatched bracket", src: "( MATCH (a) }", pending: []string{stopAt("1:9", graphPattern)}, err: `1:13: syntax error: found "}", expected ")"`},
		{name: "neither", src: "[ MATCH (a) ]", err: `1:1: syntax error: found "[", expected MATCH, "{" or "("`},
		{name: "unclosed", src: "{ OPTIONAL ( OPTIONAL {", err: `1:24: syntax error: found end of input, expected MATCH or OPTIONAL`},
		// Each block opens a bracket, which counts towards MaxDepth.
		{name: "nested blocks count towards MaxDepth", src: "{ OPTIONAL ( OPTIONAL {", opts: []Option{MaxDepth(2)}, err: `1:23: syntax error: brackets nested too deep: found "{"`},
	})
}

func TestMatchStatementBlock(t *testing.T) {
	testProduction(t, (*parser).parseMatchStatementBlock, []productionCase{
		{name: "several", src: "MATCH (a) OPTIONAL { MATCH (b) } MATCH (c)", pending: []string{stopAt("1:7", graphPattern)}, want: `
			MatchStatementBlock @1:1
			  Statements: [3]
			    [0] SimpleMatchStatement @1:1`},
		{name: "none", src: "LET a = 1", err: `1:1: syntax error: found "LET", expected MATCH or OPTIONAL`},
	})
}

func TestCallQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseCallQueryStatement, []productionCase{
		{name: "call", src: "CALL p() YIELD a", pending: []string{stopAt("1:1", callProcedure)}, want: `
			CallQueryStatement @1:1
			  Call: CallProcedureStatement @1:1`},
	})
}

func TestFilterStatement(t *testing.T) {
	testProduction(t, (*parser).parseFilterStatement, []productionCase{
		{name: "where clause", src: "FILTER WHERE a", pending: []string{stopAt("1:14", searchCondition)}, want: `
			FilterStatement @1:1
			  Where: WhereClause @1:8`},
		{name: "search condition", src: "FILTER a", pending: []string{stopAt("1:8", searchCondition)}, want: `
			FilterStatement @1:1`},
	})
}

func TestLetStatement(t *testing.T) {
	testProduction(t, (*parser).parseLetStatement, []productionCase{
		{name: "let", src: "LET a = 1", pending: []string{stopAt("1:9", valueExpression)}, want: `
			LetStatement @1:1
			  Definitions: LetVariableDefinitionList @1:5
			    Definitions: [1]
			      [0] LetValueAssignment @1:5
			        Variable: Identifier @1:5
			          Name: "a"
			          Form: regular`},
		{name: "no definition", src: "LET RETURN", err: `1:5: syntax error: found "RETURN", expected VALUE or <binding variable>`},
	})
}

func TestLetVariableDefinitionList(t *testing.T) {
	testProduction(t, (*parser).parseLetVariableDefinitionList, []productionCase{
		{name: "two", src: "a = 1, VALUE b = 2", pending: []string{stopAt("1:5", valueExpression)}, want: `
			LetVariableDefinitionList @1:1
			  Definitions: [2]
			    [0] LetValueAssignment @1:1`},
		{name: "trailing comma", src: "VALUE a = 1,", pending: []string{stopAt("1:1", valueVariableDef)}, errAt: "1:13"},
	})
}

func TestLetVariableDefinition(t *testing.T) {
	testProduction(t, (*parser).parseLetVariableDefinition, []productionCase{
		{name: "value variable definition", src: "VALUE v :: INT = 1", pending: []string{stopAt("1:1", valueVariableDef)}, want: `
			ValueVariableDefinition @1:1`},
		{name: "assignment", src: "v = w", pending: []string{stopAt("1:5", valueExpression)}, want: `
			LetValueAssignment @1:1
			  Variable: Identifier @1:1
			    Name: "v"
			    Form: regular`},
		{name: "missing equals", src: "v 1", err: `1:3: syntax error: found "1", expected "="`},
		{name: "delimited is not a binding variable", src: `"v" = 1`, err: `1:1: syntax error: found "\"v\"", expected VALUE or <binding variable>`},
	})
}

func TestForStatement(t *testing.T) {
	testProduction(t, (*parser).parseForStatement, []productionCase{
		{name: "with ordinality", src: "FOR x IN xs WITH ORDINALITY i", pending: []string{stopAt("1:10", listValue)}, want: `
			ForStatement @1:1
			  Item: ForItem @1:5
			    Alias: Identifier @1:5
			      Name: "x"
			      Form: regular`},
		{name: "no item", src: "FOR IN xs", err: `1:5: syntax error: found "IN", expected <binding variable>`},
	})
}

func TestForItem(t *testing.T) {
	testProduction(t, (*parser).parseForItem, []productionCase{
		{name: "item", src: "x IN [1, 2]", pending: []string{stopAt("1:6", listValue)}, want: `
			ForItem @1:1
			  Alias: Identifier @1:1
			    Name: "x"
			    Form: regular`},
	})
}

func TestForItemAlias(t *testing.T) {
	testProduction(t, (*parser).parseForItemAlias, []productionCase{
		{name: "alias", src: "x in", want: `
			Identifier @1:1
			  Name: "x"
			  Form: regular
		`},
		{name: "missing in", src: "x OF", err: `1:3: syntax error: found "OF", expected IN`},
		{name: "reserved word", src: "MATCH IN", err: `1:1: syntax error: found "MATCH", expected <binding variable>`},
	})
}

// TestForItemSource pins how parseForItemSource tells its alternatives apart,
// by which stub it reaches: BINDING TABLE, and TABLE before a token that can
// open a binding table expression, go to the binding table reference value
// expression; everything else, a variable named table included, goes to the
// list value expression.
func TestForItemSource(t *testing.T) {
	testProduction(t, (*parser).parseForItemSource, []productionCase{
		{name: "list", src: "xs", pending: []string{stopAt("1:1", listValue)}},
		{name: "table", src: "TABLE t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "binding table", src: "BINDING TABLE t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table braces", src: "TABLE { MATCH (a) RETURN a }", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table parameter", src: "TABLE $t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table delimited", src: "TABLE `t`", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "variable named table", src: "table", pending: []string{stopAt("1:1", listValue)}},
		{name: "variable named table, concatenated", src: "table || [1]", pending: []string{stopAt("1:1", listValue)}},
		{name: "variable named binding", src: "binding", pending: []string{stopAt("1:1", listValue)}},
	})
}

func TestForOrdinalityOrOffset(t *testing.T) {
	testProduction(t, (*parser).parseForOrdinalityOrOffset, []productionCase{
		{name: "ordinality", src: "WITH ORDINALITY i", want: `
			ForOrdinalityOrOffset @1:1
			  Keyword: "ORDINALITY"
			  Variable: Identifier @1:17
			    Name: "i"
			    Form: regular
		`},
		{name: "offset", src: "with offset o", want: `
			ForOrdinalityOrOffset @1:1
			  Keyword: "OFFSET"
			  Variable: Identifier @1:13
			    Name: "o"
			    Form: regular
		`},
		{name: "neither", src: "WITH INDEX i", err: `1:6: syntax error: found "INDEX", expected ORDINALITY or OFFSET`},
		{name: "no variable", src: "WITH OFFSET", err: `1:12: syntax error: found end of input, expected <binding variable>`},
	})
}

func TestOrderByAndPageStatement(t *testing.T) {
	testProduction(t, (*parser).parseOrderByAndPageStatement, []productionCase{
		{name: "order by", src: "ORDER BY a DESC SKIP 1 LIMIT 2", pending: []string{stopAt("1:10", sortKeyExpr)}, want: `
			OrderByAndPage @1:1
			  OrderBy: OrderByClause @1:1`},
		{name: "offset and limit", src: "OFFSET 1 LIMIT 2", pending: []string{stopAt("1:8", nonNegativeInt)}, want: `
			OffsetAndLimit @1:1
			  Offset: OffsetClause @1:1`},
		{name: "limit", src: "LIMIT 2", pending: []string{stopAt("1:7", nonNegativeInt)}, want: `
			LimitClause @1:1`},
		{name: "limit before offset", src: "LIMIT 2 OFFSET 1", pending: []string{stopAt("1:7", nonNegativeInt)}, errAt: "1:9"},
		{name: "none", src: "GROUP BY a", err: `1:1: syntax error: found "GROUP", expected ORDER, OFFSET, SKIP or LIMIT`},
	})
}

func TestWhereClause(t *testing.T) {
	testProduction(t, (*parser).parseWhereClause, []productionCase{
		{name: "where", src: "WHERE a.x > 1", pending: []string{stopAt("1:7", searchCondition)}, want: `
			WhereClause @1:1`},
		{name: "not where", src: "WHEN a", err: `1:1: syntax error: found "WHEN", expected WHERE`},
	})
}

func TestYieldClause(t *testing.T) {
	testProduction(t, (*parser).parseYieldClause, []productionCase{
		{name: "yield", src: "YIELD a, b AS c", want: `
			YieldClause @1:1
			  Items: YieldItemList @1:7
			    Items: [2]
			      [0] YieldItem @1:7
			        Name: Identifier @1:7
			          Name: "a"
			          Form: regular
			      [1] YieldItem @1:10
			        Name: Identifier @1:10
			          Name: "b"
			          Form: regular
			        Alias: Identifier @1:15
			          Name: "c"
			          Form: regular
		`},
		{name: "empty", src: "YIELD", err: `1:6: syntax error: found end of input, expected <field name>`},
	})
}

func TestYieldItemList(t *testing.T) {
	testProduction(t, (*parser).parseYieldItemList, []productionCase{
		{name: "one", src: "a", want: `
			YieldItemList @1:1
			  Items: [1]
			    [0] YieldItem @1:1
			      Name: Identifier @1:1
			        Name: "a"
			        Form: regular
		`},
		{name: "trailing comma", src: "a,", err: `1:3: syntax error: found end of input, expected <field name>`},
	})
}

func TestYieldItem(t *testing.T) {
	testProduction(t, (*parser).parseYieldItem, []productionCase{
		{name: "delimited name with alias", src: "`a b` AS c", want: `
			YieldItem @1:1
			  Name: Identifier @1:1
			    Name: "a b"
			    Form: accent-quoted
			  Alias: Identifier @1:10
			    Name: "c"
			    Form: regular
		`},
		{name: "alias must be a binding variable", src: `a AS "c"`, err: `1:6: syntax error: found "\"c\"", expected <binding variable>`},
	})
}

func TestYieldItemName(t *testing.T) {
	testProduction(t, (*parser).parseYieldItemName, []productionCase{
		{name: "regular", src: "total", want: `
			Identifier @1:1
			  Name: "total"
			  Form: regular
		`},
		{name: "reserved", src: "RETURN", err: `1:1: syntax error: found "RETURN", expected <field name>`},
	})
}

func TestYieldItemAlias(t *testing.T) {
	testProduction(t, (*parser).parseYieldItemAlias, []productionCase{
		{name: "alias", src: "AS c", want: `
			Identifier @1:4
			  Name: "c"
			  Form: regular
		`},
		{name: "no as", src: "c", err: `1:1: syntax error: found "c", expected AS`},
	})
}

func TestGroupByClause(t *testing.T) {
	testProduction(t, (*parser).parseGroupByClause, []productionCase{
		{name: "empty grouping set", src: "GROUP BY ( )", want: `
			GroupByClause @1:1
			  Elements: GroupingElementList @1:10
			    Empty: EmptyGroupingSet @1:10
		`},
		{name: "elements", src: "GROUP BY a, b", pending: []string{stopAt("1:10", bindingVarRef)}, want: `
			GroupByClause @1:1
			  Elements: GroupingElementList @1:10
			    Elements: [2]
			      [0] BindingVariableReference @1:10`},
		{name: "no by", src: "GROUP a", err: `1:7: syntax error: found "a", expected BY`},
	})
}

func TestGroupingElementList(t *testing.T) {
	testProduction(t, (*parser).parseGroupingElementList, []productionCase{
		{name: "empty", src: "()", want: `
			GroupingElementList @1:1
			  Empty: EmptyGroupingSet @1:1
		`},
		{name: "empty set is not a list element", src: "(), a", err: `1:3: syntax error: found ",", expected end of input`},
		{name: "one", src: "a", pending: []string{stopAt("1:1", bindingVarRef)}, want: `
			GroupingElementList @1:1
			  Elements: [1]`},
	})
}

func TestGroupingElement(t *testing.T) {
	testProduction(t, (*parser).parseGroupingElement, []productionCase{
		{name: "reference", src: "a", pending: []string{stopAt("1:1", bindingVarRef)}, want: `
			BindingVariableReference @1:1`},
	})
}

func TestEmptyGroupingSet(t *testing.T) {
	testProduction(t, (*parser).parseEmptyGroupingSet, []productionCase{
		{name: "empty", src: "( )", want: `
			EmptyGroupingSet @1:1
		`},
		{name: "not empty", src: "(a)", err: `1:2: syntax error: found "a", expected ")"`},
		{name: "no parenthesis", src: "a", err: `1:1: syntax error: found "a", expected "("`},
	})
}

func TestOrderByClause(t *testing.T) {
	testProduction(t, (*parser).parseOrderByClause, []productionCase{
		{name: "order by", src: "ORDER BY a ASC, b", pending: []string{stopAt("1:10", sortKeyExpr)}, want: `
			OrderByClause @1:1
			  Specifications: SortSpecificationList @1:10
			    Specifications: [2]
			      [0] SortSpecification @1:10`},
		{name: "no by", src: "ORDER a", err: `1:7: syntax error: found "a", expected BY`},
	})
}

func TestSortSpecificationList(t *testing.T) {
	testProduction(t, (*parser).parseSortSpecificationList, []productionCase{
		{name: "two", src: "a, b DESC", pending: []string{stopAt("1:1", sortKeyExpr)}, want: `
			SortSpecificationList @1:1
			  Specifications: [2]`},
	})
}

func TestSortSpecification(t *testing.T) {
	testProduction(t, (*parser).parseSortSpecification, []productionCase{
		{name: "key alone", src: "a", pending: []string{stopAt("1:1", sortKeyExpr)}, want: `
			SortSpecification @1:1`},
		{name: "ordering and null ordering", src: "a DESCENDING NULLS FIRST", pending: []string{stopAt("1:1", sortKeyExpr)}, want: `
			SortSpecification @1:1`},
		{name: "null ordering alone", src: "a NULLS LAST", pending: []string{stopAt("1:1", sortKeyExpr)}},
		{name: "null ordering before ordering", src: "a NULLS LAST ASC", pending: []string{stopAt("1:1", sortKeyExpr)}, errAt: "1:14"},
	})
}

func TestSortKey(t *testing.T) {
	testProduction(t, (*parser).parseSortKey, []productionCase{
		{name: "key", src: "count(*)", pending: []string{stopAt("1:1", sortKeyExpr)}},
	})
}

func TestOrderingSpecification(t *testing.T) {
	testProduction(t, (*parser).parseOrderingSpecification, []productionCase{
		{name: "asc", src: "asc", want: `
			OrderingSpecification @1:1
			  Keyword: "ASC"
		`},
		{name: "ascending", src: "ASCENDING", want: `
			OrderingSpecification @1:1
			  Keyword: "ASCENDING"
		`},
		{name: "desc", src: "DESC", want: `
			OrderingSpecification @1:1
			  Keyword: "DESC"
		`},
		{name: "descending", src: "Descending", want: `
			OrderingSpecification @1:1
			  Keyword: "DESCENDING"
		`},
		{name: "neither", src: "UP", err: `1:1: syntax error: found "UP", expected ASC, ASCENDING, DESC or DESCENDING`},
	})
}

func TestNullOrdering(t *testing.T) {
	testProduction(t, (*parser).parseNullOrdering, []productionCase{
		{name: "first", src: "NULLS FIRST", want: `
			NullOrdering @1:1
			  Keyword: "FIRST"
		`},
		{name: "last", src: "nulls last", want: `
			NullOrdering @1:1
			  Keyword: "LAST"
		`},
		{name: "neither", src: "NULLS HIGH", err: `1:7: syntax error: found "HIGH", expected FIRST or LAST`},
		{name: "no nulls", src: "FIRST", err: `1:1: syntax error: found "FIRST", expected NULLS`},
	})
}

func TestLimitClause(t *testing.T) {
	testProduction(t, (*parser).parseLimitClause, []productionCase{
		{name: "limit", src: "LIMIT 10", pending: []string{stopAt("1:7", nonNegativeInt)}, want: `
			LimitClause @1:1`},
		{name: "not limit", src: "TOP 10", err: `1:1: syntax error: found "TOP", expected LIMIT`},
	})
}

func TestOffsetClause(t *testing.T) {
	testProduction(t, (*parser).parseOffsetClause, []productionCase{
		{name: "skip", src: "SKIP $n", pending: []string{stopAt("1:6", nonNegativeInt)}, want: `
			OffsetClause @1:1
			  Synonym: OffsetSynonym @1:1
			    Keyword: "SKIP"`},
	})
}

func TestOffsetSynonym(t *testing.T) {
	testProduction(t, (*parser).parseOffsetSynonym, []productionCase{
		{name: "offset", src: "OFFSET", want: `
			OffsetSynonym @1:1
			  Keyword: "OFFSET"
		`},
		{name: "skip", src: "skip", want: `
			OffsetSynonym @1:1
			  Keyword: "SKIP"
		`},
		{name: "neither", src: "LIMIT", err: `1:1: syntax error: found "LIMIT", expected OFFSET or SKIP`},
	})
}

// TestQLINNodesAreStatements pins the sealed interfaces the area's statement
// nodes satisfy: every <simple query statement> alternative is a <simple
// data-accessing statement> (area DML's interface), so area DML can hold it.
func TestQLINNodesAreStatements(t *testing.T) {
	for _, n := range []ast.SimpleDataAccessingStatement{
		&ast.SimpleMatchStatement{}, &ast.OptionalMatchStatement{}, &ast.LetStatement{}, &ast.ForStatement{},
		&ast.FilterStatement{}, &ast.OrderByAndPage{}, &ast.OffsetAndLimit{}, &ast.LimitClause{},
		&ast.CallQueryStatement{},
	} {
		_, ok := n.(ast.SimpleQueryStatement)
		mustTrue(t, ok, "%T is a simple query statement", n)
	}
	for _, n := range []ast.LinearQueryStatement{
		&ast.FocusedLinearQueryStatementParts{}, &ast.FocusedPrimitiveResultStatement{},
		&ast.FocusedNestedQuerySpecification{}, &ast.SelectStatement{},
		&ast.AmbientLinearQueryAndPrimitiveResult{}, &ast.NestedQuerySpecification{},
	} {
		_, focused := n.(ast.FocusedLinearQueryStatement)
		_, ambient := n.(ast.AmbientLinearQueryStatement)
		mustTrue(t, focused != ambient, "%T is exactly one of focused and ambient", n)
	}
}
