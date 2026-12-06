package parser

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PROC's tests, and its registration with the ISO production gate
// (gate_test.go). Area PROC owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "PROC", bead: "gqlc-ie2fj.6.2", files: []string{"proc.go"}, absentRatchet: 0})
}

func TestParseProcedureBody(t *testing.T) {
	testProduction(t, (*parser).parseProcedureBody, []productionCase{
		{name: "statement alone", src: "CREATE SCHEMA /s", want: `
			ProcedureBody @1:1
			  Statements: StatementBlock @1:1
		`, pending: []string{`1:1: ISO production <create schema statement> is not implemented`}},
		{name: "at schema", src: "AT /s CREATE SCHEMA /t", want: `
			ProcedureBody @1:1
			  AtSchema: AtSchemaClause @1:1
		`, pending: []string{`1:4: ISO production <schema reference> is not implemented`, `1:7: ISO production <create schema statement> is not implemented`}},
		{name: "binding table variable", src: "TABLE t = x CREATE SCHEMA /s", want: `
			ProcedureBody @1:1
			  Bindings: BindingVariableDefinitionBlock @1:1
			    Definitions: [1]
			      [0] BindingTableVariableDefinition @1:1
			        Variable: Identifier @1:7
			          Name: "t"
			          Form: regular
			        Initializer: OptTypedBindingTableInitializer @1:9
			          Initializer: BindingTableInitializer @1:9
			            Expression: Identifier @1:11
			              Name: "x"
			              Form: regular
			  Statements: StatementBlock @1:13
		`, pending: []string{`1:13: ISO production <create schema statement> is not implemented`}},
		{name: "three definitions", src: "BINDING TABLE t = x\nPROPERTY GRAPH g = CURRENT_GRAPH\nVALUE v = 1\nRETURN v", want: `
			ProcedureBody @1:1
			  Bindings: BindingVariableDefinitionBlock @1:1
			    Definitions: [3]
			      [0] BindingTableVariableDefinition @1:1
			        Binding: true
		`, pending: []string{
			`2:20: ISO production <graph expression> is not implemented`,
			`3:11: ISO production <value expression> is not implemented`,
			`4:1: ISO production <composite query statement> is not implemented`,
		}},
		{name: "definitions and no statement", src: "TABLE t = x", err: `1:12: syntax error: found end of input, expected <statement>`},
		{name: "no statement", src: "COMMIT", err: `1:1: syntax error: found "COMMIT", expected <statement>`},
		{name: "property without graph", src: "PROPERTY TABLE t = x RETURN 1", err: `1:10: syntax error: found "TABLE", expected GRAPH`},
		{name: "binding without table", src: "BINDING GRAPH g = x RETURN 1", err: `1:9: syntax error: found "GRAPH", expected TABLE`},
	})
	testProduction(t, (*parser).parseProcedureSpecification, []productionCase{
		{name: "value variable", src: "VALUE v = 1 RETURN v", want: `
			ProcedureSpecification @1:1
			  Body: ProcedureBody @1:1
			    Bindings: BindingVariableDefinitionBlock @1:1
			      Definitions: [1]
			        [0] ValueVariableDefinition @1:1
			          Variable: Identifier @1:7
			            Name: "v"
			            Form: regular
			          Initializer: OptTypedValueInitializer @1:9
			            Initializer: ValueInitializer @1:9
		`, pending: []string{`1:11: ISO production <value expression> is not implemented`, `1:13: ISO production <composite query statement> is not implemented`}},
	})
}

// TestParseProcedureSpecifications pins the three alternatives of <procedure
// specification>, each a <procedure body>, and their nested forms.
func TestParseProcedureSpecifications(t *testing.T) {
	testProduction(t, (*parser).parseCatalogModifyingProcedureSpecification, []productionCase{
		{name: "create schema", src: "CREATE SCHEMA /s", want: `
			CatalogModifyingProcedureSpecification @1:1
			  Body: ProcedureBody @1:1
			    Statements: StatementBlock @1:1
		`, pending: []string{`1:1: ISO production <create schema statement> is not implemented`}},
		{name: "no statement", src: "", err: `1:1: syntax error: found end of input, expected <statement>`},
	})
	testProduction(t, (*parser).parseDataModifyingProcedureSpecification, []productionCase{
		{name: "insert", src: "INSERT (n)", want: `
			DataModifyingProcedureSpecification @1:1
			  Body: ProcedureBody @1:1
			    Statements: StatementBlock @1:1
		`, pending: []string{`1:1: ISO production <linear data-modifying statement> is not implemented`}},
	})
	testProduction(t, (*parser).parseQuerySpecification, []productionCase{
		{name: "return", src: "RETURN 1", want: `
			QuerySpecification @1:1
			  Body: ProcedureBody @1:1
			    Statements: StatementBlock @1:1
		`, pending: []string{`1:1: ISO production <composite query statement> is not implemented`}},
	})
	testProduction(t, (*parser).parseNestedProcedureSpecification, []productionCase{
		{name: "create schema", src: "{ CREATE SCHEMA /s }", want: `
			NestedProcedureSpecification @1:1
			  Procedure: ProcedureSpecification @1:3
			    Body: ProcedureBody @1:3
			      Statements: StatementBlock @1:3
		`, pending: []string{`1:3: ISO production <create schema statement> is not implemented`}},
		{name: "no brace", src: "CREATE SCHEMA /s", err: `1:1: syntax error: found "CREATE", expected "{"`},
		{name: "empty", src: "{}", err: `1:2: syntax error: found "}", expected <statement>`},
		{name: "unclosed", src: "{ TABLE t = x", err: `1:14: syntax error: found end of input, expected <statement>`},
		{name: "definitions only", src: "{ TABLE t = x }", err: `1:15: syntax error: found "}", expected <statement>`},
	})
	testProduction(t, (*parser).parseNestedDataModifyingProcedureSpecification, []productionCase{
		{name: "insert", src: "{INSERT (n)}", want: `
			NestedDataModifyingProcedureSpecification @1:1
			  Procedure: DataModifyingProcedureSpecification @1:2
			    Body: ProcedureBody @1:2
			      Statements: StatementBlock @1:2
		`, pending: []string{`1:2: ISO production <linear data-modifying statement> is not implemented`}},
		{name: "no brace", src: "INSERT (n)", err: `1:1: syntax error: found "INSERT", expected "{"`},
	})
	testProduction(t, (*parser).parseNestedQuerySpecification, []productionCase{
		{name: "return", src: "{\n  RETURN 1\n}", want: `
			NestedQuerySpecification @1:1
			  Query: QuerySpecification @2:3
			    Body: ProcedureBody @2:3
			      Statements: StatementBlock @2:3
		`, pending: []string{`2:3: ISO production <composite query statement> is not implemented`}},
		{name: "no brace", src: "RETURN 1", err: `1:1: syntax error: found "RETURN", expected "{"`},
		{name: "unclosed", src: "{ RETURN 1", errAt: "1:11", pending: []string{`1:3: ISO production <composite query statement> is not implemented`}},
	})
	testProduction(t, (*parser).parseNestedBindingTableQuerySpecification, []productionCase{
		{name: "match", src: "{ MATCH (n) RETURN n }", want: `
			NestedQuerySpecification @1:1
			  Query: QuerySpecification @1:3
		`, pending: []string{`1:3: ISO production <composite query statement> is not implemented`}},
	})
}

func TestParseStatementBlock(t *testing.T) {
	testProduction(t, (*parser).parseStatementBlock, []productionCase{
		{name: "one", src: "CREATE SCHEMA /s", want: `
			StatementBlock @1:1
			  First: LinearCatalogModifyingStatement @1:1
		`, pending: []string{`1:1: ISO production <create schema statement> is not implemented`}},
		{name: "next", src: "RETURN 1 NEXT RETURN 2", want: `
			StatementBlock @1:1
		`, pending: []string{`1:1: ISO production <composite query statement> is not implemented`}},
		{name: "nothing", src: "", err: `1:1: syntax error: found end of input, expected <statement>`},
	})
	testProduction(t, (*parser).parseStatement, []productionCase{
		{name: "catalog-modifying", src: "DROP SCHEMA /s", want: `
			LinearCatalogModifyingStatement @1:1
		`, pending: []string{`1:1: ISO production <drop schema statement> is not implemented`}},
		{name: "data-modifying", src: "DETACH DELETE n", pending: []string{`1:1: ISO production <linear data-modifying statement> is not implemented`}},
		{name: "query", src: "MATCH (n) RETURN n", pending: []string{`1:1: ISO production <composite query statement> is not implemented`}},
		{name: "nested", src: "{ RETURN 1 }", pending: []string{`1:1: ISO production <composite query statement> is not implemented`}},
		{name: "none", src: "TABLE t = x", err: `1:1: syntax error: found "TABLE", expected <statement>`},
	})
}

// TestStatementBlockChain pins the repetition of <next statement> in a
// <statement block>: every NEXT is read, in order, at its position. Its
// statements are ones that parse in full today (areas STMT and DML), so it
// does not wait on any other area to land, and a prefix of the dump could not
// reach Next past the first statement's subtree anyway.
func TestStatementBlockChain(t *testing.T) {
	p, err := newParser([]byte("DROP GRAPH TYPE t\nNEXT INSERT ()\n  NEXT INSERT ()"), nil)
	mustNoError(t, err)
	block, err := p.parseStatementBlock()
	mustNoError(t, p.finish(err))
	mustTrue(t, p.atEOF(), "the block stops before %s", p.tok().describe())
	mustEqual(t, "1:1", block.First.Position().String())
	mustLen(t, block.Next, 2)
	for i, want := range []struct{ next, statement string }{{"2:1", "2:6"}, {"3:3", "3:8"}} {
		mustEqual(t, want.next, block.Next[i].String(), "NEXT %d", i)
		mustEqual(t, want.statement, block.Next[i].Statement.Position().String(), "statement %d", i)
	}
}

func TestParseNextStatement(t *testing.T) {
	testProduction(t, (*parser).parseNextStatement, []productionCase{
		{name: "statement", src: "NEXT CREATE SCHEMA /s", want: `
			NextStatement @1:1
			  Statement: LinearCatalogModifyingStatement @1:6
		`, pending: []string{`1:6: ISO production <create schema statement> is not implemented`}},
		{name: "yield", src: "NEXT YIELD a RETURN a", want: `
			NextStatement @1:1
			  Yield: YieldClause @1:6
		`, pending: []string{`1:6: ISO production <yield clause> is not implemented`, `1:14: ISO production <composite query statement> is not implemented`}},
		{name: "nothing", src: "NEXT", err: `1:5: syntax error: found end of input, expected <statement>`},
		{name: "not next", src: "YIELD", err: `1:1: syntax error: found "YIELD", expected NEXT`},
	})
}

func TestParseBindingVariableDefinitions(t *testing.T) {
	testProduction(t, (*parser).parseBindingVariableDefinitionBlock, []productionCase{
		{name: "two tables", src: "TABLE t = x BINDING TABLE u = y", want: `
			BindingVariableDefinitionBlock @1:1
			  Definitions: [2]
			    [0] BindingTableVariableDefinition @1:1
			      Variable: Identifier @1:7
			        Name: "t"
			        Form: regular
			      Initializer: OptTypedBindingTableInitializer @1:9
			        Initializer: BindingTableInitializer @1:9
			          Expression: Identifier @1:11
			            Name: "x"
			            Form: regular
			    [1] BindingTableVariableDefinition @1:13
			      Binding: true
			      Variable: Identifier @1:27
			        Name: "u"
			        Form: regular
			      Initializer: OptTypedBindingTableInitializer @1:29
			        Initializer: BindingTableInitializer @1:29
			          Expression: Identifier @1:31
			            Name: "y"
			            Form: regular
		`},
		{name: "none", src: "RETURN 1", err: `1:1: syntax error: found "RETURN", expected <binding variable definition>`},
	})
	testProduction(t, (*parser).parseBindingVariableDefinition, []productionCase{
		{name: "graph", src: "GRAPH g = h", want: `
			GraphVariableDefinition @1:1
			  Variable: Identifier @1:7
			    Name: "g"
			    Form: regular
			  Initializer: OptTypedGraphInitializer @1:9
			    Initializer: GraphInitializer @1:9
			      Expression: Identifier @1:11
			        Name: "h"
			        Form: regular
		`},
		{name: "value", src: "value v = 1", want: `
			ValueVariableDefinition @1:1
			  Variable: Identifier @1:7
			    Name: "v"
			    Form: regular
			  Initializer: OptTypedValueInitializer @1:9
			    Initializer: ValueInitializer @1:9
			      Expression: ExactNumericLiteral @1:11
			        NumberParts: NumberParts
			          Text: "1"
			          Base: 10
			          Mantissa: "1"
		`},
	})
	testProduction(t, (*parser).parseGraphVariableDefinition, []productionCase{
		{name: "property graph", src: "PROPERTY GRAPH g = CURRENT_GRAPH", want: `
			GraphVariableDefinition @1:1
			  Property: true
			  Variable: Identifier @1:16
			    Name: "g"
			    Form: regular
			  Initializer: OptTypedGraphInitializer @1:18
			    Initializer: GraphInitializer @1:18
			      Expression: CurrentGraph @1:20
		`},
		{name: "typed", src: "GRAPH g :: ANY GRAPH = h", want: `
			GraphVariableDefinition @1:1
			  Variable: Identifier @1:7
			    Name: "g"
			    Form: regular
			  Initializer: OptTypedGraphInitializer @1:9
			    Typed: Typed @1:9
			    Type: OpenGraphReferenceValueType @1:12
			      Any: true
			    Initializer: GraphInitializer @1:22
			      Expression: Identifier @1:24
			        Name: "h"
			        Form: regular
		`},
		{name: "typed keyword", src: "GRAPH g TYPED ANY GRAPH = h", want: `
			GraphVariableDefinition @1:1
			  Variable: Identifier @1:7
			    Name: "g"
			    Form: regular
			  Initializer: OptTypedGraphInitializer @1:9
			    Typed: Typed @1:9
			      Keyword: true
			    Type: OpenGraphReferenceValueType @1:15
			      Any: true
			    Initializer: GraphInitializer @1:25
			      Expression: Identifier @1:27
			        Name: "h"
			        Form: regular
		`},
		{name: "untyped type", src: "GRAPH g ANY GRAPH = h", want: `
			GraphVariableDefinition @1:1
			  Variable: Identifier @1:7
			    Name: "g"
			    Form: regular
			  Initializer: OptTypedGraphInitializer @1:9
			    Type: OpenGraphReferenceValueType @1:9
			      Any: true
			    Initializer: GraphInitializer @1:19
			      Expression: Identifier @1:21
			        Name: "h"
			        Form: regular
		`},
		{name: "no type", src: "GRAPH g h", err: `1:9: syntax error: found "h", expected GRAPH`},
		{name: "no variable", src: "GRAPH = h", err: `1:7: syntax error: found "=", expected <binding variable>`},
		{name: "reserved variable", src: "GRAPH CREATE = h", err: `1:7: syntax error: found "CREATE", expected <binding variable>`},
		{name: "delimited variable", src: `GRAPH "g" = h`, err: `1:7: syntax error: found "\"g\"", expected <binding variable>`},
		{name: "no graph", src: "PROPERTY g = h", err: `1:10: syntax error: found "g", expected GRAPH`},
	})
	testProduction(t, (*parser).parseBindingTableVariableDefinition, []productionCase{
		{name: "typed", src: "TABLE t :: TABLE {a INT} = x", want: `
			BindingTableVariableDefinition @1:1
			  Variable: Identifier @1:7
			    Name: "t"
			    Form: regular
			  Initializer: OptTypedBindingTableInitializer @1:9
			    Typed: Typed @1:9
			    Type: BindingTableReferenceValueType @1:12
			      Type: BindingTableType @1:12
			        Fields: FieldTypesSpecification @1:18
			          List: FieldTypeList @1:19
			            Fields: [1]
			              [0] FieldType @1:19
			                Name: Identifier @1:19
			                  Name: "a"
			                  Form: regular
			                Type: SignedBinaryExactNumericType @1:21
			                  Name: "INT"
			    Initializer: BindingTableInitializer @1:26
			      Expression: Identifier @1:28
			        Name: "x"
			        Form: regular
		`},
		{name: "no initializer", src: "TABLE t", err: "1:8: syntax error: found end of input, expected TABLE"},
		{name: "no expression", src: "TABLE t =", err: "1:10: syntax error: found end of input, expected <value expression primary>"},
		{name: "no table", src: "BINDING t = x", err: `1:9: syntax error: found "t", expected TABLE`},
	})
	testProduction(t, (*parser).parseValueVariableDefinition, []productionCase{
		{name: "typed", src: "VALUE v :: INT = 1", want: `
			ValueVariableDefinition @1:1
			  Variable: Identifier @1:7
			    Name: "v"
			    Form: regular
			  Initializer: OptTypedValueInitializer @1:9
			    Typed: Typed @1:9
			    Type: SignedBinaryExactNumericType @1:12
			      Name: "INT"
			    Initializer: ValueInitializer @1:16
			      Expression: ExactNumericLiteral @1:18
			        NumberParts: NumberParts
			          Text: "1"
			          Base: 10
			          Mantissa: "1"
		`},
		{name: "untyped type", src: "VALUE v INT = 1", want: `
			ValueVariableDefinition @1:1
			  Variable: Identifier @1:7
			    Name: "v"
			    Form: regular
			  Initializer: OptTypedValueInitializer @1:9
			    Type: SignedBinaryExactNumericType @1:9
			      Name: "INT"
			    Initializer: ValueInitializer @1:13
			      Expression: ExactNumericLiteral @1:15
			        NumberParts: NumberParts
			          Text: "1"
			          Base: 10
			          Mantissa: "1"
		`},
		{name: "no value", src: "v = 1", err: `1:1: syntax error: found "v", expected VALUE`},
		{name: "no variable", src: "VALUE = 1", err: `1:7: syntax error: found "=", expected <binding variable>`},
	})
	testProduction(t, (*parser).parseGraphInitializer, []productionCase{
		{name: "no equals", src: "h", err: `1:1: syntax error: found "h", expected "="`},
	})
	testProduction(t, (*parser).parseBindingTableInitializer, []productionCase{
		{name: "identifier", src: "= x", want: `
			BindingTableInitializer @1:1
			  Expression: Identifier @1:3
			    Name: "x"
			    Form: regular
		`},
		{name: "no equals", src: "x", err: `1:1: syntax error: found "x", expected "="`},
	})
	testProduction(t, (*parser).parseValueInitializer, []productionCase{
		{name: "no equals", src: "1", err: `1:1: syntax error: found "1", expected "="`},
	})
	testProduction(t, (*parser).parseOptTypedGraphInitializer, []productionCase{
		{name: "initializer alone", src: "= h", want: `
			OptTypedGraphInitializer @1:1
			  Initializer: GraphInitializer @1:1
			    Expression: Identifier @1:3
			      Name: "h"
			      Form: regular
		`},
	})
	testProduction(t, (*parser).parseOptTypedBindingTableInitializer, []productionCase{
		{name: "initializer alone", src: "= x", want: `
			OptTypedBindingTableInitializer @1:1
			  Initializer: BindingTableInitializer @1:1
			    Expression: Identifier @1:3
			      Name: "x"
			      Form: regular
		`},
	})
	testProduction(t, (*parser).parseOptTypedValueInitializer, []productionCase{
		{name: "initializer alone", src: "= 1", want: `
			OptTypedValueInitializer @1:1
			  Initializer: ValueInitializer @1:1
			    Expression: ExactNumericLiteral @1:3
			      NumberParts: NumberParts
			        Text: "1"
			        Base: 10
			        Mantissa: "1"
		`},
	})
}

func TestParseCurrentGraph(t *testing.T) {
	testProduction(t, (*parser).parseCurrentGraph, []productionCase{
		{name: "current graph", src: "CURRENT_GRAPH", want: `
			CurrentGraph @1:1
		`},
		{name: "current property graph", src: " current_property_graph", want: `
			CurrentGraph @1:2
			  Property: true
		`},
		{name: "home graph", src: "HOME_GRAPH", err: `1:1: syntax error: found "HOME_GRAPH", expected CURRENT_PROPERTY_GRAPH or CURRENT_GRAPH`},
	})
}

func TestParseBindingTableExpression(t *testing.T) {
	refStop := func(at string) []string {
		return []string{at + `: ISO production <binding table reference> is not implemented`}
	}
	specialStop := func(at string) []string {
		return []string{at + `: ISO production <non-parenthesized value expression primary special case> is not implemented`}
	}
	testProduction(t, (*parser).parseBindingTableExpression, []productionCase{
		{name: "binding variable", src: "x", want: `
			Identifier @1:1
			  Name: "x"
			  Form: regular
		`},
		{name: "non-reserved word", src: "table", want: `
			Identifier @1:1
			  Name: "table"
			  Form: regular
		`},
		{name: "nested query", src: "{ MATCH (n) RETURN n }", want: `
			NestedQuerySpecification @1:1
			  Query: QuerySpecification @1:3
		`, pending: []string{`1:3: ISO production <composite query statement> is not implemented`}},
		{name: "nested with a definition", src: "{ TABLE t = x RETURN t }", want: `
			NestedQuerySpecification @1:1
			  Query: QuerySpecification @1:3
			    Body: ProcedureBody @1:3
			      Bindings: BindingVariableDefinitionBlock @1:3
		`, pending: []string{`1:15: ISO production <composite query statement> is not implemented`}},
		{name: "object name in a catalog object", src: "a.b", pending: refStop("1:1")},
		{name: "object names in a schema", src: "/s/a.b", pending: refStop("1:1")},
		{name: "current schema", src: "CURRENT_SCHEMA/t", pending: refStop("1:1")},
		{name: "home schema", src: "HOME_SCHEMA/t", pending: refStop("1:1")},
		{name: "relative", src: "../../s/t", pending: refStop("1:1")},
		{name: "period", src: "./t", pending: refStop("1:1")},
		{name: "delimited", src: `"t"`, pending: refStop("1:1")},
		{name: "substituted parameter", src: "$$t", pending: refStop("1:1")},
		{name: "empty record", src: "{}", pending: specialStop("1:1")},
		{name: "record", src: "{a: 1}", pending: specialStop("1:1")},
		{name: "record with a delimited field", src: `{"a": 1}`, pending: specialStop("1:1")},
		{name: "record keyword", src: "RECORD {a: 1}", pending: specialStop("1:1")},
		{name: "dynamic parameter", src: "$p", pending: specialStop("1:1")},
		{name: "literal", src: "1", pending: specialStop("1:1")},
		{name: "variable", src: "VARIABLE a.b", want: `
			VariablePrimary @1:1
			  Primary: PropertyReference @1:10
		`, pending: []string{`1:10: ISO production <value expression primary> is not implemented`}},
		{name: "parenthesized", src: "(a)", want: `
			ParenthesizedObjectExpression @1:1
			  Expression: BindingVariableReference @1:2
		`, pending: []string{`1:1: ISO production <parenthesized value expression> is not implemented`}},
		{name: "nothing", src: "", errAt: "1:1", pending: specialStop("1:1")},
		{name: "reserved word", src: "CREATE", errAt: "1:1", pending: specialStop("1:1")},
	})
}

func TestParseObjectExpressionPrimary(t *testing.T) {
	testProduction(t, (*parser).parseObjectExpressionPrimary, []productionCase{
		{name: "variable", src: "VARIABLE x", want: `
			VariablePrimary @1:1
			  Primary: BindingVariableReference @1:10
		`, pending: []string{`1:10: ISO production <value expression primary> is not implemented`}},
		{name: "variable alone", src: "VARIABLE", errAt: "1:9", pending: []string{`1:9: ISO production <value expression primary> is not implemented`}},
		{name: "parenthesized", src: "(1 + 2)", want: `
			ParenthesizedObjectExpression @1:1
			  Expression: BinaryExpression @1:2
		`, pending: []string{`1:1: ISO production <parenthesized value expression> is not implemented`}},
		{name: "special case", src: "CAST(x AS INT)", pending: []string{`1:1: ISO production <non-parenthesized value expression primary special case> is not implemented`}},
		// A property reference whose source is parenthesized opens with a left
		// parenthesis too, and is the special case (bd gqlc-ie2fj.6.17).
		{name: "property of a parenthesized source", src: "(a).b", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:2
			    Variable: Identifier @1:2
			      Name: "a"
			      Form: regular
			  Name: Identifier @1:5
			    Name: "b"
			    Form: regular
		`},
		{name: "property chain of a parenthesized source", src: "(a).b.c", want: `
			PropertyReference @1:1
			  Source: PropertyReference @1:1
			    Source: BindingVariableReference @1:2
			      Variable: Identifier @1:2
			        Name: "a"
			        Form: regular
			    Name: Identifier @1:5
			      Name: "b"
			      Form: regular
			  Name: Identifier @1:7
			    Name: "c"
			    Form: regular
		`},
		{name: "parenthesized, then no property name", src: "(a).", err: `1:5: syntax error: found end of input, expected <property name>`},
		{name: "parenthesized, then an operator", src: "(a) + b", err: `1:5: syntax error: found "+", expected end of input`},
	})
	// The binding table expression and the graph expression read it alike.
	testProduction(t, (*parser).parseBindingTableExpression, []productionCase{
		{name: "binding table property of a parenthesized source", src: "(a).b", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:2
			    Variable: Identifier @1:2
			      Name: "a"
			      Form: regular
			  Name: Identifier @1:5
			    Name: "b"
			    Form: regular
		`},
	})
	testProduction(t, (*parser).parseGraphExpression, []productionCase{
		{name: "graph property of a parenthesized source", src: "(a).b", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:2
			    Variable: Identifier @1:2
			      Name: "a"
			      Form: regular
			  Name: Identifier @1:5
			    Name: "b"
			    Form: regular
		`},
	})
}

// TestBindingTableNestingDepth pins that a <nested binding table query
// specification> counts its brace towards MaxDepth, so a run of nested table
// definitions, which recurse through area PROC alone, fails at the brace past
// the bound rather than exhausting the stack.
func TestBindingTableNestingDepth(t *testing.T) {
	const opener = "{TABLE t = "
	testProduction(t, (*parser).parseBindingTableExpression, []productionCase{
		{
			name: "past the bound",
			src:  strings.Repeat(opener, 5000) + "x",
			err:  `1:1409: syntax error: brackets nested too deep: found "{"`,
		},
		{
			name:    "at the bound",
			src:     strings.Repeat(opener, DefaultMaxDepth) + "x" + strings.Repeat(" RETURN 1}", DefaultMaxDepth),
			pending: []string{`1:1411: ISO production <composite query statement> is not implemented`},
		},
		{
			name: "a lower bound",
			src:  strings.Repeat(opener, 3) + "x",
			opts: []Option{MaxDepth(2)},
			err:  `1:23: syntax error: brackets nested too deep: found "{"`,
		},
	})
}

// TestStatementStart pins which area each statement goes to.
func TestStatementStart(t *testing.T) {
	for src, want := range map[string]string{
		"CREATE":         "linear catalog-modifying statement",
		"drop":           "linear catalog-modifying statement",
		"CALL":           "linear catalog-modifying statement",
		"OPTIONAL CALL":  "linear catalog-modifying statement",
		"OPTIONAL MATCH": "composite query statement",
		"MATCH":          "composite query statement",
		"USE g":          "composite query statement",
		"RETURN":         "composite query statement",
		"FINISH":         "composite query statement",
		"{":              "composite query statement",
		"INSERT":         "linear data-modifying statement",
		"DETACH DELETE":  "linear data-modifying statement",
		"SET":            "linear data-modifying statement",
		"COMMIT":         "",
		"TABLE":          "",
		"x":              "",
		"":               "",
		// One row per opener of dataModifyingOpeners and queryOpeners, so
		// none can be dropped from its list unseen (bd gqlc-ie2fj.6.2.1).
		"REMOVE":   "linear data-modifying statement",
		"DELETE":   "linear data-modifying statement",
		"NODETACH": "linear data-modifying statement",
		"LET":      "composite query statement",
		"FOR":      "composite query statement",
		"FILTER":   "composite query statement",
		"ORDER":    "composite query statement",
		"LIMIT":    "composite query statement",
		"OFFSET":   "composite query statement",
		"SKIP":     "composite query statement",
		"SELECT":   "composite query statement",
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustEqual(t, want, p.statementStart(), "%q", src)
	}
}

// TestStatementDispatch pins how parseStatement settles the openers that stand
// in more than one <statement> alternative (bd gqlc-ie2fj.6.18): CALL, a left
// brace, and the openers a query and a data-modifying statement share. Each
// row names the alternative read and, in brackets, the statements it read.
func TestStatementDispatch(t *testing.T) {
	for _, c := range []struct {
		src, want string
		past      int
	}{
		// The bead's three rows, as written. Each may stop at another area's
		// absent stub, but only past column past, where a wrong dispatch fails
		// (CALL p() read as catalog-modifying fails at RETURN, MATCH (n) read
		// as a query fails at SET): a stop beyond it shows the dispatch was
		// right. The whole row must parse once those areas land.
		{"CALL p() RETURN x", "query[ambient[call]+result]", 10},
		{"{ INSERT (n) }", "nested data", 0},
		{"MATCH (n) SET n.x = 1", "data[query primitive]", 11},
		// CALL: a query with a result, else catalog-modifying when only CALLs
		// and catalog-modifying statements follow, else data-modifying.
		{"CALL p() RETURN *", "query[ambient[call]+result]", 0},
		{"OPTIONAL CALL p() FINISH", "query[ambient[call]+result]", 0},
		{"CALL p()", "catalog[call]", 0},
		{"CALL p() CALL q()", "catalog[call call]", 0},
		{"CALL p() CREATE SCHEMA /s", "catalog[call primitive]", 0},
		{"CALL p() INSERT (n)", "data[call primitive]", 0},
		{"CALL p() MATCH (n)", "data[call query]", 0},
		{"CALL p() RETURN * UNION CALL q() RETURN *", "query[ambient[call]+result union ambient[call]+result]", 0},
		// A left brace: data-modifying when its body holds a data-modifying
		// statement, else a query.
		{"{ MATCH (n) INSERT (m) }", "nested data", 0},
		{"{ RETURN * NEXT INSERT (n) }", "nested data", 0},
		{"{ RETURN * }", "query[nested]", 0},
		{"{ RETURN * } UNION { FINISH }", "query[nested union nested]", 0},
		// The shared openers: data-modifying when a primitive data-modifying
		// statement is among them, else a query.
		{"MATCH (n) INSERT (m)", "data[query primitive]", 0},
		{"MATCH (n) INSERT (m) RETURN *", "data[query primitive]+result", 0},
		{"OPTIONAL MATCH (n) INSERT (m)", "data[query primitive]", 0},
		{"MATCH (n) CALL p()", "data[query call]", 0},
		{"MATCH (n) CALL p() RETURN *", "query[ambient[query call]+result]", 0},
		{"MATCH (n) RETURN *", "query[ambient[query]+result]", 0},
		{"MATCH (n) RETURN * UNION MATCH (m) RETURN *", "query[ambient[query]+result union ambient[query]+result]", 0},
		// Every opener bd gqlc-ie2fj.6.19 lists, followed by a data-modifying
		// statement. A past of -1 lets the row stop at any absent stub, where
		// the parse has not reached INSERT yet; TestStatementDispatchOpeners
		// shows today that those openers take the same path.
		{"OPTIONAL MATCH (n) INSERT (m)", "data[query primitive]", 0},
		{"LET x = 1 INSERT (n)", "data[query primitive]", -1},
		{"FOR x IN [1] INSERT (n)", "data[query primitive]", -1},
		{"FILTER true INSERT (n)", "data[query primitive]", -1},
		{"ORDER BY x INSERT (n)", "data[query primitive]", -1},
		{"LIMIT 1 INSERT (n)", "data[query primitive]", -1},
		{"OFFSET 1 INSERT (n)", "data[query primitive]", -1},
		{"SKIP 1 INSERT (n)", "data[query primitive]", -1},
		// USE: the same, after the use graph clause.
		{"USE g INSERT (n)", "focused data[primitive]", 0},
		{"USE g MATCH (n) INSERT (m)", "focused data[query primitive]", 0},
		{"USE g MATCH (n) INSERT (m) RETURN *", "focused data[query primitive]+result", 0},
		{"USE g MATCH (n) CALL p()", "focused data[query call]", 0},
		{"USE g { INSERT (n) }", "focused nested data", 0},
		{"USE g MATCH (n) RETURN *", "query[focused parts[query]]", 0},
		{"USE g CALL p() RETURN *", "query[focused parts[call]]", 0},
		{"USE g MATCH (n) USE h MATCH (m) RETURN *", "query[focused parts[query][query]]", 0},
		{"USE g CALL p() USE h MATCH (m) RETURN *", "query[focused parts[call][query]]", 0},
		{"USE g RETURN *", "query[focused result]", 0},
		{"USE g { RETURN * }", "query[focused nested]", 0},
		{"USE g { RETURN * } UNION USE h RETURN *", "query[focused nested union focused result]", 0},
		{"INSERT (n)", "data[primitive]", 0},
		{"RETURN *", "query[ambient[]+result]", 0},
	} {
		p, err := newParser([]byte(c.src), nil)
		mustNoError(t, err)
		stmt, err := p.parseStatement()
		err = p.finish(err)
		if err == nil && !p.atEOF() {
			err = p.unexpected("end of input")
		}
		if u := (ErrUnimplemented{}); c.past != 0 && errors.As(err, &u) {
			mustTrue(t, c.past < 0 || u.Pos.Column > c.past, "%q stopped at <%s> at %s, not past column %d", c.src, u.Production, u.Pos, c.past)
			in, loadErr := loadGate()
			mustNoError(t, loadErr)
			mustTrue(t, readPartition(t)[u.Production] != "PROC", "%q stopped at area PROC's own stub <%s>", c.src, u.Production)
			mustFalse(t, implemented(in, u.Production), "<%s> has landed, so %q must parse whole, not %q", u.Production, c.src, err)
			t.Logf("%q: the rest of the check waits for <%s>", c.src, u.Production)
			continue
		}
		mustNoError(t, err, "%q", c.src)
		mustEqual(t, c.want, describeStatement(stmt), "%q", c.src)
	}
	for src, want := range map[string]string{
		"MATCH (n)":                `1:10: syntax error: found end of input, expected <simple query statement> or <primitive result statement>`,
		"CALL p() UNION":           `1:10: syntax error: found "UNION", expected end of input`,
		"MATCH (n) CALL p() UNION": `1:20: syntax error: found "UNION", expected end of input`,
		"{ INSERT (n) } UNION":     `1:16: syntax error: found "UNION", expected end of input`,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		_, err = p.parseStatement()
		err = p.finish(err)
		if err == nil && !p.atEOF() {
			err = p.unexpected("end of input")
		}
		if err == nil || err.Error() != want {
			t.Errorf("%q: got error %v, want %s", src, err, want)
		}
	}
}

// describeStatement names a statement's alternative and the kinds of the
// statements it read, for TestStatementDispatch.
func describeStatement(stmt ast.Statement) string {
	kinds := func(stmts []string) string { return "[" + strings.Join(stmts, " ") + "]" }
	accessing := func(s ast.SimpleDataAccessingStatement) string {
		switch s.(type) {
		case *ast.CallDataModifyingProcedureStatement, *ast.CallQueryStatement:
			return "call"
		case ast.SimpleQueryStatement:
			return "query"
		}
		return "primitive"
	}
	switch s := stmt.(type) {
	case *ast.LinearCatalogModifyingStatement:
		var got []string
		for _, c := range s.Statements {
			if _, ok := c.(*ast.CallCatalogModifyingProcedureStatement); ok {
				got = append(got, "call")
			} else {
				got = append(got, "primitive")
			}
		}
		return "catalog" + kinds(got)
	case *ast.AmbientLinearDataModifyingStatementBody:
		var got []string
		for _, a := range s.Statements.Statements {
			got = append(got, accessing(a))
		}
		if s.Result != nil {
			return "data" + kinds(got) + "+result"
		}
		return "data" + kinds(got)
	case *ast.NestedDataModifyingProcedureSpecification:
		return "nested data"
	case *ast.FocusedLinearDataModifyingStatementBody:
		var got []string
		for _, a := range s.Statements.Statements {
			got = append(got, accessing(a))
		}
		if s.Result != nil {
			return "focused data" + kinds(got) + "+result"
		}
		return "focused data" + kinds(got)
	case *ast.FocusedNestedDataModifyingProcedureSpecification:
		return "focused nested data"
	case *ast.CompositeQueryStatement:
		return "query" + kinds(queryParts(s.Expression, accessing, kinds))
	}
	return fmt.Sprintf("%T", stmt)
}

// queryParts names the primaries of a composite query expression in order,
// with "union" between them, for describeStatement.
func queryParts(e *ast.CompositeQueryExpression, accessing func(ast.SimpleDataAccessingStatement) string, kinds func([]string) string) []string {
	var parts []string
	if e.Left != nil {
		parts = append(queryParts(e.Left, accessing, kinds), "union")
	}
	switch q := e.Primary.(type) {
	case *ast.NestedQuerySpecification:
		return append(parts, "nested")
	case *ast.AmbientLinearQueryAndPrimitiveResult:
		var got []string
		if q.Statement != nil {
			for _, a := range q.Statement.Statements {
				got = append(got, accessing(a))
			}
		}
		return append(parts, "ambient"+kinds(got)+"+result")
	case *ast.FocusedNestedQuerySpecification:
		return append(parts, "focused nested")
	case *ast.FocusedPrimitiveResultStatement:
		return append(parts, "focused result")
	case *ast.FocusedLinearQueryStatementParts:
		part := "focused parts"
		for _, p := range q.Parts {
			part += kinds(statementKinds(p.Statement, accessing))
		}
		return append(parts, part+kinds(statementKinds(q.Last.Statement, accessing)))
	}
	return append(parts, fmt.Sprintf("%T", e.Primary))
}

// statementKinds names the kinds of a simple linear query statement's
// statements, for queryParts.
func statementKinds(s *ast.SimpleLinearQueryStatement, accessing func(ast.SimpleDataAccessingStatement) string) []string {
	var got []string
	for _, a := range s.Statements {
		got = append(got, accessing(a))
	}
	return got
}

// TestStatementDispatchOpeners pins that every opener of a simple
// data-accessing statement, the ones bd gqlc-ie2fj.6.19 lists included, sends
// a statement to dataAccessingStatement, which reads the shared prefix before
// it decides, and that USE and a left brace are read once too.
func TestStatementDispatchOpeners(t *testing.T) {
	for _, src := range []string{
		"MATCH", "OPTIONAL MATCH", "OPTIONAL {", "OPTIONAL (", "OPTIONAL CALL", "CALL",
		"LET", "FOR", "FILTER", "ORDER", "LIMIT", "OFFSET", "SKIP",
		"INSERT", "SET", "REMOVE", "DELETE", "DETACH", "NODETACH",
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustTrue(t, p.atSimpleDataAccessing(), "%q does not open a simple data-accessing statement", src)
	}
	for _, src := range []string{"USE", "{", "RETURN", "FINISH", "SELECT", "CREATE", "DROP"} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustFalse(t, p.atSimpleDataAccessing(), "%q opens a simple data-accessing statement", src)
	}
}
