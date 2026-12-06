package parser

import (
	"errors"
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
			Otherwise @1:1
		`},
		{name: "set operator", src: "UNION", want: `
			SetOperator @1:1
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
			  UseGraph: UseGraphClause @1:1`},
	})
}

func TestLinearQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseLinearQueryStatement, []productionCase{
		{name: "select is focused", src: "SELECT *", pending: []string{stopAt("1:1", selectStatement)}, want: `
			SelectStatement @1:1`},
		{name: "use is focused", src: "USE g { RETURN 1 }", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedNestedQuerySpecification @1:1
			  UseGraph: UseGraphClause @1:1`},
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
			      UseGraph: UseGraphClause @1:1`},
		{name: "one part", src: "USE g LIMIT 1 FINISH", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedLinearQueryStatementParts @1:1
			  Last: FocusedLinearQueryAndPrimitiveResultStatementPart @1:1
			    UseGraph: UseGraphClause @1:1`},
		{name: "primitive result", src: "USE g RETURN 1", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedPrimitiveResultStatement @1:1
			  UseGraph: UseGraphClause @1:1`},
		{name: "nested query", src: "USE g { RETURN 1 }", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedNestedQuerySpecification @1:1
			  UseGraph: UseGraphClause @1:1`},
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
			  UseGraph: UseGraphClause @1:1`},
		{name: "needs a simple linear query", src: "USE g RETURN 1", pending: []string{stopAt("1:1", useGraph)}, errAt: "1:7"},
	})
}

func TestFocusedLinearQueryAndPrimitiveResultStatementPart(t *testing.T) {
	testProduction(t, (*parser).parseFocusedLinearQueryAndPrimitiveResultStatementPart, []productionCase{
		{name: "part", src: "USE g LIMIT 1 RETURN 1", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedLinearQueryAndPrimitiveResultStatementPart @1:1
			  UseGraph: UseGraphClause @1:1`},
		{name: "needs a result", src: "USE g LIMIT 1 USE h", pending: []string{stopAt("1:1", useGraph)}, errAt: "1:15"},
	})
}

func TestFocusedPrimitiveResultStatement(t *testing.T) {
	testProduction(t, (*parser).parseFocusedPrimitiveResultStatement, []productionCase{
		{name: "finish", src: "USE g FINISH", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedPrimitiveResultStatement @1:1
			  UseGraph: UseGraphClause @1:1`},
		{name: "not a result", src: "USE g MATCH (a)", pending: []string{stopAt("1:1", useGraph)}, errAt: "1:7"},
	})
}

func TestFocusedNestedQuerySpecification(t *testing.T) {
	testProduction(t, (*parser).parseFocusedNestedQuerySpecification, []productionCase{
		{name: "nested", src: "USE g { RETURN 1 }", pending: []string{stopAt("1:1", useGraph)}, want: `
			FocusedNestedQuerySpecification @1:1
			  UseGraph: UseGraphClause @1:1`},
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
			  Operand: SimpleMatchStatement @1:10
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
			  Operand: SimpleMatchStatement @1:10`},
		{name: "not optional", src: "MATCH (a)", err: `1:1: syntax error: found "MATCH", expected OPTIONAL`},
		{name: "call is a call query statement", src: "OPTIONAL CALL p()", err: `1:10: syntax error: found "CALL", expected MATCH, "{" or "("`},
	})
}

func TestOptionalOperand(t *testing.T) {
	testProduction(t, (*parser).parseOptionalOperand, []productionCase{
		{name: "simple", src: "MATCH (a)", pending: []string{stopAt("1:7", graphPattern)}, want: `
			SimpleMatchStatement @1:1
			  Pattern: GraphPatternBindingTable @1:7`},
		{name: "braces", src: "{ MATCH (a) OPTIONAL MATCH (b) }", pending: []string{stopAt("1:9", graphPattern)}, want: `
			BracedMatchStatementBlock @1:1
			  Block: MatchStatementBlock @1:3
			    Statements: [2]
			      [0] SimpleMatchStatement @1:3`},
		{name: "parentheses", src: "( MATCH (a) )", pending: []string{stopAt("1:9", graphPattern)}, want: `
			ParenthesizedMatchStatementBlock @1:1
			  Block: MatchStatementBlock @1:3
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
// by which stub it reaches: BINDING TABLE, and TABLE before any token a
// variable named table cannot be followed by, go to the binding table
// reference value expression; everything else, a variable named table
// included, goes to the list value expression. Each row reads a whole source,
// so it stops at the stub its first token reaches.
func TestForItemSource(t *testing.T) {
	testProduction(t, (*parser).parseForItemSource, []productionCase{
		{name: "list", src: "xs", pending: []string{stopAt("1:1", listValue)}},
		{name: "table", src: "TABLE t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "binding table", src: "BINDING TABLE t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table braces", src: "TABLE { MATCH (a) RETURN a }", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table parameter", src: "TABLE $t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table delimited", src: "TABLE `t`", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table absolute catalog path", src: "TABLE /cat/t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table relative catalog path", src: "TABLE ../../s/t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table home schema", src: "TABLE HOME_SCHEMA/t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table current schema", src: "TABLE CURRENT_SCHEMA/t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table current schema period and solidus", src: "TABLE ./t", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table variable expression", src: "TABLE VARIABLE v", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table list constructor", src: "TABLE [1]", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "table case", src: "TABLE CASE WHEN a THEN b END", pending: []string{stopAt("1:1", bindingTableRef)}},
		{name: "variable named table", src: "table", pending: []string{stopAt("1:1", listValue)}},
		{name: "variable named table, concatenated", src: "table || [1]", pending: []string{stopAt("1:1", listValue)}},
		{name: "variable named table, property reference", src: "table.items", pending: []string{stopAt("1:1", listValue)}},
		// ISO's one ambiguity here: also a binding table reference whose schema
		// is the period. gqlc reads the property reference (tableIsVariable).
		{name: "table period name is a property reference", src: "TABLE .items", pending: []string{stopAt("1:1", listValue)}},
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
			  Elements: EmptyGroupingSet @1:10
		`},
		{name: "elements", src: "GROUP BY a, b", pending: []string{stopAt("1:10", bindingVarRef)}, want: `
			GroupByClause @1:1
			  Elements: GroupingElements @1:10
			    Elements: [2]
			      [0] BindingVariableReference @1:10`},
		{name: "no by", src: "GROUP a", err: `1:7: syntax error: found "a", expected BY`},
	})
}

func TestGroupingElementList(t *testing.T) {
	testProduction(t, (*parser).parseGroupingElementList, []productionCase{
		{name: "empty", src: "()", want: `
			EmptyGroupingSet @1:1
		`},
		{name: "empty set is not a list element", src: "(), a", err: `1:3: syntax error: found ",", expected end of input`},
		{name: "one", src: "a", pending: []string{stopAt("1:1", bindingVarRef)}, want: `
			GroupingElements @1:1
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

// TestQLINChoicesAreSealed pins the alternatives of the area's choice
// productions that are not statements: each alternative's node satisfies the
// production's sealed interface.
func TestQLINChoicesAreSealed(t *testing.T) {
	for _, n := range []ast.Node{&ast.SetOperator{}, &ast.Otherwise{}} {
		_, ok := n.(ast.QueryConjunction)
		mustTrue(t, ok, "%T is a query conjunction", n)
	}
	for _, n := range []ast.Node{
		&ast.SimpleMatchStatement{}, &ast.BracedMatchStatementBlock{}, &ast.ParenthesizedMatchStatementBlock{},
	} {
		_, ok := n.(ast.OptionalOperand)
		mustTrue(t, ok, "%T is an optional operand", n)
	}
	for _, n := range []ast.Node{&ast.GroupingElements{}, &ast.EmptyGroupingSet{}} {
		_, ok := n.(ast.GroupingElementList)
		mustTrue(t, ok, "%T is a grouping element list", n)
	}
	for _, n := range []ast.Node{&ast.ValueVariableDefinition{}, &ast.LetValueAssignment{}} {
		_, ok := n.(ast.LetVariableDefinition)
		mustTrue(t, ok, "%T is a let variable definition", n)
	}
}

// TestAtSimpleQueryStatement pins which tokens open a <simple query
// statement>, the test that ends a <simple linear query statement>. It needs
// no other area, so it holds before any of them lands.
func TestAtSimpleQueryStatement(t *testing.T) {
	for src, want := range map[string]bool{
		"MATCH (a)": true, "OPTIONAL MATCH (a)": true, "OPTIONAL { MATCH (a) }": true,
		"OPTIONAL ( MATCH (a) )": true, "OPTIONAL CALL p()": true, "CALL p()": true,
		"LET a = 1": true, "FOR a IN b": true, "FILTER a": true, "ORDER BY a": true,
		"OFFSET 1": true, "SKIP 1": true, "LIMIT 1": true,
		"OPTIONAL x": false, "OPTIONAL": false, "RETURN a": false, "FINISH": false, "USE g": false,
		"INSERT (a)": false, "SELECT a": false, "UNION": false, "": false,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustEqual(t, want, p.atSimpleQueryStatement(), "atSimpleQueryStatement(%q)", src)
	}
}

// TestTableIsVariable pins the decision of parseForItemSource directly, on the
// token after TABLE: a variable named table is followed only by what may
// follow a <for item source>.
func TestTableIsVariable(t *testing.T) {
	for src, want := range map[string]bool{
		"table": true, "table WITH ORDINALITY i": true, "table with offset o": true,
		"table RETURN x": true, "table FINISH": true, "table MATCH (a)": true, "table OPTIONAL MATCH (a)": true,
		"table LET a = 1": true, "table FOR y IN z": true, "table FILTER a": true, "table ORDER BY a": true,
		"table OFFSET 1": true, "table SKIP 1": true, "table LIMIT 1": true, "table CALL p()": true,
		"table INSERT (a)": true, "table SET a.x = 1": true, "table REMOVE a.x": true, "table DELETE a": true,
		"table DETACH DELETE a": true, "table NODETACH DELETE a": true, "table USE g": true,
		"table UNION": true, "table EXCEPT": true, "table INTERSECT": true, "table OTHERWISE": true,
		"table NEXT": true, "table COMMIT": true, "table ROLLBACK": true, "table SESSION CLOSE": true,
		"table || [1]": true, "table }": true, "table )": true, "table.items": true,
		"TABLE ./t": false, "TABLE /cat/t": false, "TABLE ../s/t": false, "TABLE HOME_SCHEMA/t": false,
		"TABLE CURRENT_SCHEMA/t": false, "TABLE VARIABLE v": false, "TABLE [1]": false,
		"TABLE CASE WHEN a THEN b END": false, "TABLE t": false, "TABLE `t`": false, "TABLE $t": false,
		"TABLE { MATCH (a) RETURN a }": false, "TABLE (t)": false, "TABLE 1": false, "TABLE 'a'": false,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustEqual(t, want, p.tableIsVariable(), "tableIsVariable(%q)", src)
	}
}

// testShape parses src with parse and runs check on the node. A pending row's
// want is only a prefix of the dump, so it cannot reach this area's fields
// that come after another area's subtree; check states them instead.
//
// It keeps the rows' stop discipline (productionCase): until the parse gets
// past every other area's stub, it may stop at one that is still absent, and
// check waits; it may never stop at a stub of this area's own, or at one that
// has landed. Once the stubs it reaches land, check runs.
func testShape[N ast.Node](t *testing.T, parse func(*parser) (N, error), src string, check func(*testing.T, N)) {
	t.Helper()
	t.Run(src, func(t *testing.T) {
		t.Helper()
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		n, err := parse(p)
		err = p.finish(err)
		if err == nil && !p.atEOF() {
			err = p.unexpected("end of input")
		}
		if u := (ErrUnimplemented{}); errors.As(err, &u) {
			in, loadErr := loadGate()
			mustNoError(t, loadErr)
			mustTrue(t, readPartition(t)[u.Production] != "QLIN", "the parse stopped at area QLIN's own stub <%s>", u.Production)
			mustFalse(t, implemented(in, u.Production), "<%s> has landed, so the parse must get past it, not %q", u.Production, err)
			t.Logf("the check waits for <%s>", u.Production)
			return
		}
		mustNoError(t, err)
		check(t, n)
	})
}

// TestQLINShapes states the area's own fields that the pending rows' dump
// prefixes cannot reach (review round 1 of PR #3218, finding 2).
func TestQLINShapes(t *testing.T) {
	at := func(t *testing.T, n ast.Node, want string) {
		t.Helper()
		mustEqual(t, want, n.Position().String())
	}
	testShape(t, (*parser).parseCompositeQueryExpression, "RETURN 1 UNION ALL RETURN 2 OTHERWISE RETURN 3",
		func(t *testing.T, n *ast.CompositeQueryExpression) {
			t.Helper()
			_, otherwise := n.Conjunction.(*ast.Otherwise)
			mustTrue(t, otherwise, "the last conjunction is OTHERWISE")
			at(t, n.Primary, "1:39")
			mid := n.Left
			mustTrue(t, mid != nil, "left-nested")
			op, ok := mid.Conjunction.(*ast.SetOperator)
			mustTrue(t, ok, "the first conjunction is a set operator")
			mustEqual(t, "UNION", op.Operator)
			mustTrue(t, op.Quantifier != nil, "UNION ALL has a quantifier")
			at(t, mid.Primary, "1:20")
			mustTrue(t, mid.Left != nil && mid.Left.Left == nil && mid.Left.Conjunction == nil, "the innermost is one primary")
			at(t, mid.Left.Primary, "1:1")
		})
	testShape(t, (*parser).parseFocusedLinearQueryStatement, "USE g MATCH (a) USE h MATCH (b) RETURN b",
		func(t *testing.T, n ast.FocusedLinearQueryStatement) {
			t.Helper()
			parts, ok := n.(*ast.FocusedLinearQueryStatementParts)
			mustTrue(t, ok, "parts, got %T", n)
			mustLen(t, parts.Parts, 1)
			at(t, parts.Parts[0], "1:1")
			at(t, parts.Parts[0].Statement, "1:7")
			at(t, parts.Last, "1:17")
			at(t, parts.Last.Statement, "1:23")
			mustTrue(t, parts.Last.Result != nil, "the last part has its result")
		})
	testShape(t, (*parser).parseSimpleLinearQueryStatement, "MATCH (a) OPTIONAL CALL p() LET b = 1",
		func(t *testing.T, n *ast.SimpleLinearQueryStatement) {
			t.Helper()
			mustLen(t, n.Statements, 3)
			_, call := n.Statements[1].(*ast.CallQueryStatement)
			mustTrue(t, call, "OPTIONAL CALL after a statement is a call query statement, got %T", n.Statements[1])
			_, let := n.Statements[2].(*ast.LetStatement)
			mustTrue(t, let, "then LET, got %T", n.Statements[2])
		})
	testShape(t, (*parser).parseOptionalOperand, "{ MATCH (a) }", func(t *testing.T, n ast.OptionalOperand) {
		t.Helper()
		b, ok := n.(*ast.BracedMatchStatementBlock)
		mustTrue(t, ok, "braces, got %T", n)
		mustLen(t, b.Block.Statements, 1)
	})
	testShape(t, (*parser).parseOptionalOperand, "( MATCH (a) )", func(t *testing.T, n ast.OptionalOperand) {
		t.Helper()
		_, ok := n.(*ast.ParenthesizedMatchStatementBlock)
		mustTrue(t, ok, "parentheses, got %T", n)
	})
	testShape(t, (*parser).parseFilterStatement, "FILTER WHERE a", func(t *testing.T, n *ast.FilterStatement) {
		t.Helper()
		mustTrue(t, n.Where != nil && n.Condition == nil, "a where clause")
	})
	testShape(t, (*parser).parseFilterStatement, "FILTER a", func(t *testing.T, n *ast.FilterStatement) {
		t.Helper()
		mustTrue(t, n.Where == nil && n.Condition != nil, "a search condition")
	})
	testShape(t, (*parser).parseForStatement, "FOR x IN xs WITH ORDINALITY i", func(t *testing.T, n *ast.ForStatement) {
		t.Helper()
		o := n.OrdinalityOrOffset
		mustTrue(t, o != nil, "WITH ORDINALITY is read")
		at(t, o, "1:13")
		mustEqual(t, "ORDINALITY", o.Keyword)
		mustEqual(t, "i", o.Variable.Name)
	})
	testShape(t, (*parser).parseLetVariableDefinitionList, "a = 1, b = 2", func(t *testing.T, n *ast.LetVariableDefinitionList) {
		t.Helper()
		mustLen(t, n.Definitions, 2)
		at(t, n.Definitions[1], "1:8")
	})
	testShape(t, (*parser).parseOrderByAndPageStatement, "ORDER BY a DESC SKIP 1 LIMIT 2", func(t *testing.T, n ast.OrderByAndPageStatement) {
		t.Helper()
		o, ok := n.(*ast.OrderByAndPage)
		mustTrue(t, ok, "order by and page, got %T", n)
		mustTrue(t, o.Offset != nil && o.Limit != nil, "offset and limit are read")
		at(t, o.Offset, "1:17")
		mustEqual(t, "SKIP", o.Offset.Synonym.Keyword)
		at(t, o.Limit, "1:24")
	})
	testShape(t, (*parser).parseOrderByAndPageStatement, "OFFSET 1 LIMIT 2", func(t *testing.T, n ast.OrderByAndPageStatement) {
		t.Helper()
		o, ok := n.(*ast.OffsetAndLimit)
		mustTrue(t, ok, "offset and limit, got %T", n)
		mustTrue(t, o.Limit != nil, "limit is read")
		at(t, o.Limit, "1:10")
	})
	testShape(t, (*parser).parseSortSpecificationList, "a DESCENDING NULLS FIRST, b NULLS LAST", func(t *testing.T, n *ast.SortSpecificationList) {
		t.Helper()
		mustLen(t, n.Specifications, 2)
		first, second := n.Specifications[0], n.Specifications[1]
		mustTrue(t, first.Ordering != nil && first.NullOrdering != nil, "both orderings are read")
		at(t, first.Ordering, "1:3")
		mustEqual(t, "DESCENDING", first.Ordering.Keyword)
		at(t, first.NullOrdering, "1:14")
		mustEqual(t, "FIRST", first.NullOrdering.Keyword)
		at(t, second, "1:27")
		mustTrue(t, second.Ordering == nil && second.NullOrdering != nil, "null ordering alone")
		mustEqual(t, "LAST", second.NullOrdering.Keyword)
	})
	testShape(t, (*parser).parseGroupByClause, "GROUP BY a, b", func(t *testing.T, n *ast.GroupByClause) {
		t.Helper()
		e, ok := n.Elements.(*ast.GroupingElements)
		mustTrue(t, ok, "grouping elements, got %T", n.Elements)
		mustLen(t, e.Elements, 2)
	})
}
