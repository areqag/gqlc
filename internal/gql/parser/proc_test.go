package parser

import (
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
			    First: LinearCatalogModifyingStatement @1:1
			      Statements: [1]
			        [0] CreateSchemaStatement @1:1
			          Schema: CatalogSchemaParentAndName @1:15
			            Directory: AbsoluteDirectoryPath @1:15
			            Name: Identifier @1:16
			              Name: "s"
			              Form: regular
		`},
		{name: "at schema", src: "AT /s CREATE SCHEMA /t", want: `
			ProcedureBody @1:1
			  AtSchema: AtSchemaClause @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:4
			      Directory: AbsoluteDirectoryPath @1:4
			      Schema: Identifier @1:5
			        Name: "s"
			        Form: regular
			  Statements: StatementBlock @1:7
			    First: LinearCatalogModifyingStatement @1:7
			      Statements: [1]
			        [0] CreateSchemaStatement @1:7
			          Schema: CatalogSchemaParentAndName @1:21
			            Directory: AbsoluteDirectoryPath @1:21
			            Name: Identifier @1:22
			              Name: "t"
			              Form: regular
		`},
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
			    First: LinearCatalogModifyingStatement @1:13
			      Statements: [1]
			        [0] CreateSchemaStatement @1:13
			          Schema: CatalogSchemaParentAndName @1:27
			            Directory: AbsoluteDirectoryPath @1:27
			            Name: Identifier @1:28
			              Name: "s"
			              Form: regular
		`},
		{name: "three definitions", src: "BINDING TABLE t = x\nPROPERTY GRAPH g = CURRENT_GRAPH\nVALUE v = 1\nRETURN v", want: `
			ProcedureBody @1:1
			  Bindings: BindingVariableDefinitionBlock @1:1
			    Definitions: [3]
			      [0] BindingTableVariableDefinition @1:1
			        Binding: true
			        Variable: Identifier @1:15
			          Name: "t"
			          Form: regular
			        Initializer: OptTypedBindingTableInitializer @1:17
			          Initializer: BindingTableInitializer @1:17
			            Expression: Identifier @1:19
			              Name: "x"
			              Form: regular
			      [1] GraphVariableDefinition @2:1
			        Property: true
			        Variable: Identifier @2:16
			          Name: "g"
			          Form: regular
			        Initializer: OptTypedGraphInitializer @2:18
			          Initializer: GraphInitializer @2:18
			            Expression: CurrentGraph @2:20
			      [2] ValueVariableDefinition @3:1
			        Variable: Identifier @3:7
			          Name: "v"
			          Form: regular
			        Initializer: OptTypedValueInitializer @3:9
			          Initializer: ValueInitializer @3:9
			            Expression: ExactNumericLiteral @3:11
			              NumberParts: NumberParts
			                Text: "1"
			                Base: 10
			                Mantissa: "1"
			  Statements: StatementBlock @4:1
			    First: CompositeQueryStatement @4:1
			      Expression: CompositeQueryExpression @4:1
			        Primary: AmbientLinearQueryAndPrimitiveResult @4:1
			          Result: ReturnResultStatement @4:1
			            Return: ReturnStatement @4:1
			              Body: ReturnStatementBody @4:8
			                Items: ReturnItemList @4:8
			                  Items: [1]
			                    [0] ReturnItem @4:8
			                      Value: BindingVariableReference @4:8
			                        Variable: Identifier @4:8
			                          Name: "v"
			                          Form: regular
		`},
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
			              Expression: ExactNumericLiteral @1:11
			                NumberParts: NumberParts
			                  Text: "1"
			                  Base: 10
			                  Mantissa: "1"
			    Statements: StatementBlock @1:13
			      First: CompositeQueryStatement @1:13
			        Expression: CompositeQueryExpression @1:13
			          Primary: AmbientLinearQueryAndPrimitiveResult @1:13
			            Result: ReturnResultStatement @1:13
			              Return: ReturnStatement @1:13
			                Body: ReturnStatementBody @1:20
			                  Items: ReturnItemList @1:20
			                    Items: [1]
			                      [0] ReturnItem @1:20
			                        Value: BindingVariableReference @1:20
			                          Variable: Identifier @1:20
			                            Name: "v"
			                            Form: regular
		`},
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
			      First: LinearCatalogModifyingStatement @1:1
			        Statements: [1]
			          [0] CreateSchemaStatement @1:1
			            Schema: CatalogSchemaParentAndName @1:15
			              Directory: AbsoluteDirectoryPath @1:15
			              Name: Identifier @1:16
			                Name: "s"
			                Form: regular
		`},
		{name: "no statement", src: "", err: `1:1: syntax error: found end of input, expected <statement>`},
	})
	testProduction(t, (*parser).parseDataModifyingProcedureSpecification, []productionCase{
		{name: "insert", src: "INSERT (n)", want: `
			DataModifyingProcedureSpecification @1:1
			  Body: ProcedureBody @1:1
			    Statements: StatementBlock @1:1
			      First: AmbientLinearDataModifyingStatementBody @1:1
			        Statements: SimpleLinearDataAccessingStatement @1:1
			          Statements: [1]
			            [0] InsertStatement @1:1
			              Pattern: InsertGraphPattern @1:8
			                Paths: [1]
			                  [0] InsertPathPattern @1:8
			                    Nodes: [1]
			                      [0] InsertNodePattern @1:8
			                        Filler: InsertElementPatternFiller @1:9
			                          Variable: ElementVariableDeclaration @1:9
			                            Variable: Identifier @1:9
			                              Name: "n"
			                              Form: regular
		`},
	})
	testProduction(t, (*parser).parseQuerySpecification, []productionCase{
		{name: "return", src: "RETURN 1", want: `
			QuerySpecification @1:1
			  Body: ProcedureBody @1:1
			    Statements: StatementBlock @1:1
			      First: CompositeQueryStatement @1:1
			        Expression: CompositeQueryExpression @1:1
			          Primary: AmbientLinearQueryAndPrimitiveResult @1:1
			            Result: ReturnResultStatement @1:1
			              Return: ReturnStatement @1:1
			                Body: ReturnStatementBody @1:8
			                  Items: ReturnItemList @1:8
			                    Items: [1]
			                      [0] ReturnItem @1:8
			                        Value: ExactNumericLiteral @1:8
			                          NumberParts: NumberParts
			                            Text: "1"
			                            Base: 10
			                            Mantissa: "1"
		`},
	})
	testProduction(t, (*parser).parseNestedProcedureSpecification, []productionCase{
		{name: "create schema", src: "{ CREATE SCHEMA /s }", want: `
			NestedProcedureSpecification @1:1
			  Procedure: ProcedureSpecification @1:3
			    Body: ProcedureBody @1:3
			      Statements: StatementBlock @1:3
			        First: LinearCatalogModifyingStatement @1:3
			          Statements: [1]
			            [0] CreateSchemaStatement @1:3
			              Schema: CatalogSchemaParentAndName @1:17
			                Directory: AbsoluteDirectoryPath @1:17
			                Name: Identifier @1:18
			                  Name: "s"
			                  Form: regular
		`},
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
			        First: AmbientLinearDataModifyingStatementBody @1:2
			          Statements: SimpleLinearDataAccessingStatement @1:2
			            Statements: [1]
			              [0] InsertStatement @1:2
			                Pattern: InsertGraphPattern @1:9
			                  Paths: [1]
			                    [0] InsertPathPattern @1:9
			                      Nodes: [1]
			                        [0] InsertNodePattern @1:9
			                          Filler: InsertElementPatternFiller @1:10
			                            Variable: ElementVariableDeclaration @1:10
			                              Variable: Identifier @1:10
			                                Name: "n"
			                                Form: regular
		`},
		{name: "no brace", src: "INSERT (n)", err: `1:1: syntax error: found "INSERT", expected "{"`},
	})
	testProduction(t, (*parser).parseNestedQuerySpecification, []productionCase{
		{name: "return", src: "{\n  RETURN 1\n}", want: `
			NestedQuerySpecification @1:1
			  Query: QuerySpecification @2:3
			    Body: ProcedureBody @2:3
			      Statements: StatementBlock @2:3
			        First: CompositeQueryStatement @2:3
			          Expression: CompositeQueryExpression @2:3
			            Primary: AmbientLinearQueryAndPrimitiveResult @2:3
			              Result: ReturnResultStatement @2:3
			                Return: ReturnStatement @2:3
			                  Body: ReturnStatementBody @2:10
			                    Items: ReturnItemList @2:10
			                      Items: [1]
			                        [0] ReturnItem @2:10
			                          Value: ExactNumericLiteral @2:10
			                            NumberParts: NumberParts
			                              Text: "1"
			                              Base: 10
			                              Mantissa: "1"
		`},
		{name: "no brace", src: "RETURN 1", err: `1:1: syntax error: found "RETURN", expected "{"`},
		{name: "unclosed", src: "{ RETURN 1", err: `1:11: syntax error: found end of input, expected "}"`},
	})
	testProduction(t, (*parser).parseNestedBindingTableQuerySpecification, []productionCase{
		{name: "match", src: "{ MATCH (n) RETURN n }", want: `
			NestedQuerySpecification @1:1
			  Query: QuerySpecification @1:3
			    Body: ProcedureBody @1:3
			      Statements: StatementBlock @1:3
			        First: CompositeQueryStatement @1:3
			          Expression: CompositeQueryExpression @1:3
			            Primary: AmbientLinearQueryAndPrimitiveResult @1:3
			              Statement: SimpleLinearQueryStatement @1:3
			                Statements: [1]
			                  [0] SimpleMatchStatement @1:3
			                    Pattern: GraphPatternBindingTable @1:9
			                      Pattern: GraphPattern @1:9
			                        Paths: PathPatternList @1:9
			                          Patterns: [1]
			                            [0] PathPattern @1:9
			                              Expression: PathTerm @1:9
			                                Factors: [1]
			                                  [0] PathFactor @1:9
			                                    Primary: NodePattern @1:9
			                                      Filler: ElementPatternFiller @1:10
			                                        Variable: ElementVariableDeclaration @1:10
			                                          Variable: Identifier @1:10
			                                            Name: "n"
			                                            Form: regular
			              Result: ReturnResultStatement @1:13
			                Return: ReturnStatement @1:13
			                  Body: ReturnStatementBody @1:20
			                    Items: ReturnItemList @1:20
			                      Items: [1]
			                        [0] ReturnItem @1:20
			                          Value: BindingVariableReference @1:20
			                            Variable: Identifier @1:20
			                              Name: "n"
			                              Form: regular
		`},
	})
}

func TestParseStatementBlock(t *testing.T) {
	testProduction(t, (*parser).parseStatementBlock, []productionCase{
		{name: "one", src: "CREATE SCHEMA /s", want: `
			StatementBlock @1:1
			  First: LinearCatalogModifyingStatement @1:1
			    Statements: [1]
			      [0] CreateSchemaStatement @1:1
			        Schema: CatalogSchemaParentAndName @1:15
			          Directory: AbsoluteDirectoryPath @1:15
			          Name: Identifier @1:16
			            Name: "s"
			            Form: regular
		`},
		{name: "next", src: "RETURN 1 NEXT RETURN 2", want: `
			StatementBlock @1:1
			  First: CompositeQueryStatement @1:1
			    Expression: CompositeQueryExpression @1:1
			      Primary: AmbientLinearQueryAndPrimitiveResult @1:1
			        Result: ReturnResultStatement @1:1
			          Return: ReturnStatement @1:1
			            Body: ReturnStatementBody @1:8
			              Items: ReturnItemList @1:8
			                Items: [1]
			                  [0] ReturnItem @1:8
			                    Value: ExactNumericLiteral @1:8
			                      NumberParts: NumberParts
			                        Text: "1"
			                        Base: 10
			                        Mantissa: "1"
			  Next: [1]
			    [0] NextStatement @1:10
			      Statement: CompositeQueryStatement @1:15
			        Expression: CompositeQueryExpression @1:15
			          Primary: AmbientLinearQueryAndPrimitiveResult @1:15
			            Result: ReturnResultStatement @1:15
			              Return: ReturnStatement @1:15
			                Body: ReturnStatementBody @1:22
			                  Items: ReturnItemList @1:22
			                    Items: [1]
			                      [0] ReturnItem @1:22
			                        Value: ExactNumericLiteral @1:22
			                          NumberParts: NumberParts
			                            Text: "2"
			                            Base: 10
			                            Mantissa: "2"
		`},
		{name: "nothing", src: "", err: `1:1: syntax error: found end of input, expected <statement>`},
	})
	testProduction(t, (*parser).parseStatement, []productionCase{
		{name: "catalog-modifying", src: "DROP SCHEMA /s", want: `
			LinearCatalogModifyingStatement @1:1
			  Statements: [1]
			    [0] DropSchemaStatement @1:1
			      Schema: CatalogSchemaParentAndName @1:13
			        Directory: AbsoluteDirectoryPath @1:13
			        Name: Identifier @1:14
			          Name: "s"
			          Form: regular
		`},
		{name: "data-modifying", src: "DETACH DELETE n", want: `
			AmbientLinearDataModifyingStatementBody @1:1
			  Statements: SimpleLinearDataAccessingStatement @1:1
			    Statements: [1]
			      [0] DeleteStatement @1:1
			        Mode: DETACH
			        Items: DeleteItemList @1:15
			          Items: [1]
			            [0] DeleteItem @1:15
			              Value: BindingVariableReference @1:15
			                Variable: Identifier @1:15
			                  Name: "n"
			                  Form: regular
		`},
		{name: "query", src: "MATCH (n) RETURN n", want: `
			CompositeQueryStatement @1:1
			  Expression: CompositeQueryExpression @1:1
			    Primary: AmbientLinearQueryAndPrimitiveResult @1:1
			      Statement: SimpleLinearQueryStatement @1:1
			        Statements: [1]
			          [0] SimpleMatchStatement @1:1
			            Pattern: GraphPatternBindingTable @1:7
			              Pattern: GraphPattern @1:7
			                Paths: PathPatternList @1:7
			                  Patterns: [1]
			                    [0] PathPattern @1:7
			                      Expression: PathTerm @1:7
			                        Factors: [1]
			                          [0] PathFactor @1:7
			                            Primary: NodePattern @1:7
			                              Filler: ElementPatternFiller @1:8
			                                Variable: ElementVariableDeclaration @1:8
			                                  Variable: Identifier @1:8
			                                    Name: "n"
			                                    Form: regular
			      Result: ReturnResultStatement @1:11
			        Return: ReturnStatement @1:11
			          Body: ReturnStatementBody @1:18
			            Items: ReturnItemList @1:18
			              Items: [1]
			                [0] ReturnItem @1:18
			                  Value: BindingVariableReference @1:18
			                    Variable: Identifier @1:18
			                      Name: "n"
			                      Form: regular
		`},
		{name: "nested", src: "{ RETURN 1 }", want: `
			CompositeQueryStatement @1:1
			  Expression: CompositeQueryExpression @1:1
			    Primary: NestedQuerySpecification @1:1
			      Query: QuerySpecification @1:3
			        Body: ProcedureBody @1:3
			          Statements: StatementBlock @1:3
			            First: CompositeQueryStatement @1:3
			              Expression: CompositeQueryExpression @1:3
			                Primary: AmbientLinearQueryAndPrimitiveResult @1:3
			                  Result: ReturnResultStatement @1:3
			                    Return: ReturnStatement @1:3
			                      Body: ReturnStatementBody @1:10
			                        Items: ReturnItemList @1:10
			                          Items: [1]
			                            [0] ReturnItem @1:10
			                              Value: ExactNumericLiteral @1:10
			                                NumberParts: NumberParts
			                                  Text: "1"
			                                  Base: 10
			                                  Mantissa: "1"
		`},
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
			    Statements: [1]
			      [0] CreateSchemaStatement @1:6
			        Schema: CatalogSchemaParentAndName @1:20
			          Directory: AbsoluteDirectoryPath @1:20
			          Name: Identifier @1:21
			            Name: "s"
			            Form: regular
		`},
		{name: "yield", src: "NEXT YIELD a RETURN a", want: `
			NextStatement @1:1
			  Yield: YieldClause @1:6
			    Items: YieldItemList @1:12
			      Items: [1]
			        [0] YieldItem @1:12
			          Name: Identifier @1:12
			            Name: "a"
			            Form: regular
			  Statement: CompositeQueryStatement @1:14
			    Expression: CompositeQueryExpression @1:14
			      Primary: AmbientLinearQueryAndPrimitiveResult @1:14
			        Result: ReturnResultStatement @1:14
			          Return: ReturnStatement @1:14
			            Body: ReturnStatementBody @1:21
			              Items: ReturnItemList @1:21
			                Items: [1]
			                  [0] ReturnItem @1:21
			                    Value: BindingVariableReference @1:21
			                      Variable: Identifier @1:21
			                        Name: "a"
			                        Form: regular
		`},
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
		{name: "no type", src: "GRAPH g h", err: `1:9: syntax error: found "h", expected "=", "::", TYPED, ANY, PROPERTY or GRAPH`},
		{name: "no variable", src: "GRAPH = h", err: `1:7: syntax error: found "=", expected <binding variable>`},
		{name: "reserved variable", src: "GRAPH CREATE = h", err: `1:7: syntax error: found "CREATE", expected <binding variable>`},
		{name: "delimited variable", src: `GRAPH "g" = h`, err: `1:7: syntax error: found "\"g\"", expected <binding variable>`},
		{name: "no graph", src: "PROPERTY g = h", err: `1:10: syntax error: found "g", expected GRAPH`},
		{name: "typed without a type", src: "GRAPH g :: = h", err: `1:12: syntax error: found "=", expected ANY, PROPERTY or GRAPH`},
		{name: "ANY without GRAPH", src: "GRAPH g ANY h", err: `1:13: syntax error: found "h", expected PROPERTY or GRAPH`},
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
		{name: "no initializer", src: "TABLE t", err: `1:8: syntax error: found end of input, expected "=", "::", TYPED, BINDING or TABLE`},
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
		// bd gqlc-ie2fj.6.30: where the type may start, = and <typed> may too.
		{name: "neither type nor initializer", src: "VALUE v x", err: `1:9: syntax error: found "x", expected "=", "::", TYPED or <value type>`},
		{name: "nothing after the variable", src: "VALUE v", err: `1:8: syntax error: found end of input, expected "=", "::", TYPED or <value type>`},
		// After a <typed> only the type may follow.
		{name: "typed without a type", src: "VALUE v :: = 1", err: `1:12: syntax error: found "=", expected <value type>`},
		// Past the type's first token the type's own error stands.
		{name: "type broken after its first token", src: "VALUE v INT x", err: `1:13: syntax error: found "x", expected "="`},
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
			    Body: ProcedureBody @1:3
			      Statements: StatementBlock @1:3
			        First: CompositeQueryStatement @1:3
			          Expression: CompositeQueryExpression @1:3
			            Primary: AmbientLinearQueryAndPrimitiveResult @1:3
			              Statement: SimpleLinearQueryStatement @1:3
			                Statements: [1]
			                  [0] SimpleMatchStatement @1:3
			                    Pattern: GraphPatternBindingTable @1:9
			                      Pattern: GraphPattern @1:9
			                        Paths: PathPatternList @1:9
			                          Patterns: [1]
			                            [0] PathPattern @1:9
			                              Expression: PathTerm @1:9
			                                Factors: [1]
			                                  [0] PathFactor @1:9
			                                    Primary: NodePattern @1:9
			                                      Filler: ElementPatternFiller @1:10
			                                        Variable: ElementVariableDeclaration @1:10
			                                          Variable: Identifier @1:10
			                                            Name: "n"
			                                            Form: regular
			              Result: ReturnResultStatement @1:13
			                Return: ReturnStatement @1:13
			                  Body: ReturnStatementBody @1:20
			                    Items: ReturnItemList @1:20
			                      Items: [1]
			                        [0] ReturnItem @1:20
			                          Value: BindingVariableReference @1:20
			                            Variable: Identifier @1:20
			                              Name: "n"
			                              Form: regular
		`},
		{name: "nested with a definition", src: "{ TABLE t = x RETURN t }", want: `
			NestedQuerySpecification @1:1
			  Query: QuerySpecification @1:3
			    Body: ProcedureBody @1:3
			      Bindings: BindingVariableDefinitionBlock @1:3
			        Definitions: [1]
			          [0] BindingTableVariableDefinition @1:3
			            Variable: Identifier @1:9
			              Name: "t"
			              Form: regular
			            Initializer: OptTypedBindingTableInitializer @1:11
			              Initializer: BindingTableInitializer @1:11
			                Expression: Identifier @1:13
			                  Name: "x"
			                  Form: regular
			      Statements: StatementBlock @1:15
			        First: CompositeQueryStatement @1:15
			          Expression: CompositeQueryExpression @1:15
			            Primary: AmbientLinearQueryAndPrimitiveResult @1:15
			              Result: ReturnResultStatement @1:15
			                Return: ReturnStatement @1:15
			                  Body: ReturnStatementBody @1:22
			                    Items: ReturnItemList @1:22
			                      Items: [1]
			                        [0] ReturnItem @1:22
			                          Value: BindingVariableReference @1:22
			                            Variable: Identifier @1:22
			                              Name: "t"
			                              Form: regular
		`},
		{name: "object name in a catalog object", src: "a.b", want: `
			CatalogBindingTableParentAndName @1:1
			  Parent: ObjectParentReference @1:1
			    Objects: [1]
			      [0] Identifier @1:1
			        Name: "a"
			        Form: regular
			  Name: Identifier @1:3
			    Name: "b"
			    Form: regular
		`},
		{name: "object names in a schema", src: "/s/a.b", want: `
			CatalogBindingTableParentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:1
			      Directory: AbsoluteDirectoryPath @1:1
			      Schema: Identifier @1:2
			        Name: "s"
			        Form: regular
			    Solidus: true
			    Objects: [1]
			      [0] Identifier @1:4
			        Name: "a"
			        Form: regular
			  Name: Identifier @1:6
			    Name: "b"
			    Form: regular
		`},
		{name: "current schema", src: "CURRENT_SCHEMA/t", want: `
			CatalogBindingTableParentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: CURRENT_SCHEMA
			    Solidus: true
			  Name: Identifier @1:16
			    Name: "t"
			    Form: regular
		`},
		{name: "home schema", src: "HOME_SCHEMA/t", want: `
			CatalogBindingTableParentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: HOME_SCHEMA
			    Solidus: true
			  Name: Identifier @1:13
			    Name: "t"
			    Form: regular
		`},
		{name: "relative", src: "../../s/t", want: `
			CatalogBindingTableParentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: RelativeDirectorySchemaReference @1:1
			      Directory: RelativeDirectoryPath @1:1
			        Parents: 2
			        Solidus: true
			      Schema: Identifier @1:7
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:9
			    Name: "t"
			    Form: regular
		`},
		{name: "period", src: "./t", want: `
			CatalogBindingTableParentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: .
			    Solidus: true
			  Name: Identifier @1:3
			    Name: "t"
			    Form: regular
		`},
		{name: "delimited", src: `"t"`, want: `
			CatalogBindingTableParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "t"
			    Form: double-quoted
		`},
		{name: "substituted parameter", src: "$$t", want: `
			ReferenceParameterSpecification @1:1
			  Parameter: SubstitutedParameterReference @1:1
			    Name: Identifier @1:3
			      Name: "t"
			      Form: extended
		`},
		{name: "empty record", src: "{}", want: `
			RecordConstructor @1:1
			  Fields: FieldsSpecification @1:1
		`},
		{name: "record", src: "{a: 1}", want: `
			RecordConstructor @1:1
			  Fields: FieldsSpecification @1:1
			    Fields: FieldList @1:2
			      Fields: [1]
			        [0] Field @1:2
			          Name: Identifier @1:2
			            Name: "a"
			            Form: regular
			          Value: ExactNumericLiteral @1:5
			            NumberParts: NumberParts
			              Text: "1"
			              Base: 10
			              Mantissa: "1"
		`},
		{name: "record with a delimited field", src: `{"a": 1}`, want: `
			RecordConstructor @1:1
			  Fields: FieldsSpecification @1:1
			    Fields: FieldList @1:2
			      Fields: [1]
			        [0] Field @1:2
			          Name: Identifier @1:2
			            Name: "a"
			            Form: double-quoted
			          Value: ExactNumericLiteral @1:7
			            NumberParts: NumberParts
			              Text: "1"
			              Base: 10
			              Mantissa: "1"
		`},
		{name: "record keyword", src: "RECORD {a: 1}", want: `
			RecordConstructor @1:1
			  Record: true
			  Fields: FieldsSpecification @1:8
			    Fields: FieldList @1:9
			      Fields: [1]
			        [0] Field @1:9
			          Name: Identifier @1:9
			            Name: "a"
			            Form: regular
			          Value: ExactNumericLiteral @1:12
			            NumberParts: NumberParts
			              Text: "1"
			              Base: 10
			              Mantissa: "1"
		`},
		{name: "dynamic parameter", src: "$p", want: `
			DynamicParameterSpecification @1:1
			  Reference: GeneralParameterReference @1:1
			    Name: Identifier @1:2
			      Name: "p"
			      Form: extended
		`},
		{name: "literal", src: "1", want: `
			ExactNumericLiteral @1:1
			  NumberParts: NumberParts
			    Text: "1"
			    Base: 10
			    Mantissa: "1"
		`},
		{name: "variable", src: "VARIABLE a.b", want: `
			VariablePrimary @1:1
			  Primary: PropertyReference @1:10
			    Source: BindingVariableReference @1:10
			      Variable: Identifier @1:10
			        Name: "a"
			        Form: regular
			    Name: Identifier @1:12
			      Name: "b"
			      Form: regular
		`},
		{name: "parenthesized", src: "(a)", want: `
			ParenthesizedObjectExpression @1:1
			  Expression: BindingVariableReference @1:2
			    Variable: Identifier @1:2
			      Name: "a"
			      Form: regular
		`},
		{name: "nothing", src: "", err: `1:1: syntax error: found end of input, expected <value expression primary>`},
		{name: "reserved word", src: "CREATE", err: `1:1: syntax error: found "CREATE", expected <value expression primary>`},
	})
}

func TestParseObjectExpressionPrimary(t *testing.T) {
	testProduction(t, (*parser).parseObjectExpressionPrimary, []productionCase{
		{name: "variable", src: "VARIABLE x", want: `
			VariablePrimary @1:1
			  Primary: BindingVariableReference @1:10
			    Variable: Identifier @1:10
			      Name: "x"
			      Form: regular
		`},
		{name: "variable alone", src: "VARIABLE", err: `1:9: syntax error: found end of input, expected <value expression primary>`},
		{name: "parenthesized", src: "(1 + 2)", want: `
			ParenthesizedObjectExpression @1:1
			  Expression: BinaryExpression @1:2
			    Operator: "+"
			    Left: ExactNumericLiteral @1:2
			      NumberParts: NumberParts
			        Text: "1"
			        Base: 10
			        Mantissa: "1"
			    Right: ExactNumericLiteral @1:6
			      NumberParts: NumberParts
			        Text: "2"
			        Base: 10
			        Mantissa: "2"
		`},
		{name: "special case", src: "CAST(x AS INT)", want: `
			CastSpecification @1:1
			  Operand: BindingVariableReference @1:6
			    Variable: Identifier @1:6
			      Name: "x"
			      Form: regular
			  Target: SignedBinaryExactNumericType @1:11
			    Name: "INT"
		`},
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

// TestAtRootSchemaThenDefinition pins how the <schema reference> of an <at
// schema clause> ends when a solidus is followed by a word that opens a
// <binding variable definition> (rootThenBindingVariableDefinition, bd
// gqlc-ie2fj.5.10): the root alone when only that reading parses, the schema
// named by the word when only that one does, and the schema, as gqlc decides,
// when both do.
func TestAtRootSchemaThenDefinition(t *testing.T) {
	testProduction(t, (*parser).parseProcedureBody, []productionCase{
		{name: "the root, then a graph definition", src: "AT / GRAPH b = g FINISH", want: `
			ProcedureBody @1:1
			  AtSchema: AtSchemaClause @1:1
			    Schema: RootSchemaReference @1:4
			  Bindings: BindingVariableDefinitionBlock @1:6
			    Definitions: [1]
			      [0] GraphVariableDefinition @1:6
			        Variable: Identifier @1:12
			          Name: "b"
			          Form: regular
			        Initializer: OptTypedGraphInitializer @1:14
			          Initializer: GraphInitializer @1:14
			            Expression: Identifier @1:16
			              Name: "g"
			              Form: regular
			  Statements: StatementBlock @1:18
			    First: CompositeQueryStatement @1:18
			      Expression: CompositeQueryExpression @1:18
			        Primary: AmbientLinearQueryAndPrimitiveResult @1:18
			          Result: FinishStatement @1:18
		`},
		{name: "the root, then a value definition", src: "AT / VALUE v = 1 FINISH", want: `
			ProcedureBody @1:1
			  AtSchema: AtSchemaClause @1:1
			    Schema: RootSchemaReference @1:4
			  Bindings: BindingVariableDefinitionBlock @1:6
			    Definitions: [1]
			      [0] ValueVariableDefinition @1:6
			        Variable: Identifier @1:12
			          Name: "v"
			          Form: regular
			        Initializer: OptTypedValueInitializer @1:14
			          Initializer: ValueInitializer @1:14
			            Expression: ExactNumericLiteral @1:16
			              NumberParts: NumberParts
			                Text: "1"
			                Base: 10
			                Mantissa: "1"
			  Statements: StatementBlock @1:18
			    First: CompositeQueryStatement @1:18
			      Expression: CompositeQueryExpression @1:18
			        Primary: AmbientLinearQueryAndPrimitiveResult @1:18
			          Result: FinishStatement @1:18
		`},
		{name: "the root, then a graph definition of a variable named GRAPH", src: "AT / GRAPH GRAPH = g FINISH", want: `
			ProcedureBody @1:1
			  AtSchema: AtSchemaClause @1:1
			    Schema: RootSchemaReference @1:4
			  Bindings: BindingVariableDefinitionBlock @1:6
			    Definitions: [1]
			      [0] GraphVariableDefinition @1:6
			        Variable: Identifier @1:12
			          Name: "GRAPH"
			          Form: regular
			        Initializer: OptTypedGraphInitializer @1:18
			          Initializer: GraphInitializer @1:18
			            Expression: Identifier @1:20
			              Name: "g"
			              Form: regular
			  Statements: StatementBlock @1:22
			    First: CompositeQueryStatement @1:22
			      Expression: CompositeQueryExpression @1:22
			        Primary: AmbientLinearQueryAndPrimitiveResult @1:22
			          Result: FinishStatement @1:22
		`},
		{name: "a schema named GRAPH, then a statement", src: "AT /GRAPH FINISH", want: `
			ProcedureBody @1:1
			  AtSchema: AtSchemaClause @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:4
			      Directory: AbsoluteDirectoryPath @1:4
			      Schema: Identifier @1:5
			        Name: "GRAPH"
			        Form: regular
			  Statements: StatementBlock @1:11
			    First: CompositeQueryStatement @1:11
			      Expression: CompositeQueryExpression @1:11
			        Primary: AmbientLinearQueryAndPrimitiveResult @1:11
			          Result: FinishStatement @1:11
		`},
		{name: "a schema named TABLE, then a table definition", src: "AT / TABLE TABLE t = x FINISH", want: `
			ProcedureBody @1:1
			  AtSchema: AtSchemaClause @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:4
			      Directory: AbsoluteDirectoryPath @1:4
			      Schema: Identifier @1:6
			        Name: "TABLE"
			        Form: regular
			  Bindings: BindingVariableDefinitionBlock @1:12
			    Definitions: [1]
			      [0] BindingTableVariableDefinition @1:12
			        Variable: Identifier @1:18
			          Name: "t"
			          Form: regular
			        Initializer: OptTypedBindingTableInitializer @1:20
			          Initializer: BindingTableInitializer @1:20
			            Expression: Identifier @1:22
			              Name: "x"
			              Form: regular
			  Statements: StatementBlock @1:24
			    First: CompositeQueryStatement @1:24
			      Expression: CompositeQueryExpression @1:24
			        Primary: AmbientLinearQueryAndPrimitiveResult @1:24
			          Result: FinishStatement @1:24
		`},
		{name: "both parse: a schema named PROPERTY, then a graph definition", src: "AT / PROPERTY GRAPH g = h FINISH", want: `
			ProcedureBody @1:1
			  AtSchema: AtSchemaClause @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:4
			      Directory: AbsoluteDirectoryPath @1:4
			      Schema: Identifier @1:6
			        Name: "PROPERTY"
			        Form: regular
			  Bindings: BindingVariableDefinitionBlock @1:15
			    Definitions: [1]
			      [0] GraphVariableDefinition @1:15
			        Variable: Identifier @1:21
			          Name: "g"
			          Form: regular
			        Initializer: OptTypedGraphInitializer @1:23
			          Initializer: GraphInitializer @1:23
			            Expression: Identifier @1:25
			              Name: "h"
			              Form: regular
			  Statements: StatementBlock @1:27
			    First: CompositeQueryStatement @1:27
			      Expression: CompositeQueryExpression @1:27
			        Primary: AmbientLinearQueryAndPrimitiveResult @1:27
			          Result: FinishStatement @1:27
		`},
		{name: "both parse: a schema named BINDING, then a table definition", src: "AT / BINDING TABLE t = x FINISH", want: `
			ProcedureBody @1:1
			  AtSchema: AtSchemaClause @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:4
			      Directory: AbsoluteDirectoryPath @1:4
			      Schema: Identifier @1:6
			        Name: "BINDING"
			        Form: regular
			  Bindings: BindingVariableDefinitionBlock @1:14
			    Definitions: [1]
			      [0] BindingTableVariableDefinition @1:14
			        Variable: Identifier @1:20
			          Name: "t"
			          Form: regular
			        Initializer: OptTypedBindingTableInitializer @1:22
			          Initializer: BindingTableInitializer @1:22
			            Expression: Identifier @1:24
			              Name: "x"
			              Form: regular
			  Statements: StatementBlock @1:26
			    First: CompositeQueryStatement @1:26
			      Expression: CompositeQueryExpression @1:26
			        Primary: AmbientLinearQueryAndPrimitiveResult @1:26
			          Result: FinishStatement @1:26
		`},
		{name: "the root, then a definition without a variable", src: "AT / GRAPH = g FINISH", err: `1:12: syntax error: found "=", expected <statement>`},
	})
}

// TestBindingTableNestingDepth pins that a <nested binding table query
// specification> counts its brace towards MaxDepth, so a run of nested table
// definitions, which recurse through area PROC alone, fails at the brace past
// the bound rather than exhausting the stack.
func TestBindingTableNestingDepth(t *testing.T) {
	const opener = "{TABLE t = "
	twoLevels := `
				NestedQuerySpecification @1:1
				  Query: QuerySpecification @1:2
				    Body: ProcedureBody @1:2
				      Bindings: BindingVariableDefinitionBlock @1:2
				        Definitions: [1]
				          [0] BindingTableVariableDefinition @1:2
				            Variable: Identifier @1:8
				              Name: "t"
				              Form: regular
				            Initializer: OptTypedBindingTableInitializer @1:10
				              Initializer: BindingTableInitializer @1:10
				                Expression: NestedQuerySpecification @1:12
				                  Query: QuerySpecification @1:13
				                    Body: ProcedureBody @1:13
				                      Bindings: BindingVariableDefinitionBlock @1:13
				                        Definitions: [1]
				                          [0] BindingTableVariableDefinition @1:13
				                            Variable: Identifier @1:19
				                              Name: "t"
				                              Form: regular
				                            Initializer: OptTypedBindingTableInitializer @1:21
				                              Initializer: BindingTableInitializer @1:21
				                                Expression: Identifier @1:23
				                                  Name: "x"
				                                  Form: regular
				                      Statements: StatementBlock @1:25
				                        First: CompositeQueryStatement @1:25
				                          Expression: CompositeQueryExpression @1:25
				                            Primary: AmbientLinearQueryAndPrimitiveResult @1:25
				                              Result: ReturnResultStatement @1:25
				                                Return: ReturnStatement @1:25
				                                  Body: ReturnStatementBody @1:32
				                                    Items: ReturnItemList @1:32
				                                      Items: [1]
				                                        [0] ReturnItem @1:32
				                                          Value: ExactNumericLiteral @1:32
				                                            NumberParts: NumberParts
				                                              Text: "1"
				                                              Base: 10
				                                              Mantissa: "1"
				      Statements: StatementBlock @1:35
				        First: CompositeQueryStatement @1:35
				          Expression: CompositeQueryExpression @1:35
				            Primary: AmbientLinearQueryAndPrimitiveResult @1:35
				              Result: ReturnResultStatement @1:35
				                Return: ReturnStatement @1:35
				                  Body: ReturnStatementBody @1:42
				                    Items: ReturnItemList @1:42
				                      Items: [1]
				                        [0] ReturnItem @1:42
				                          Value: ExactNumericLiteral @1:42
				                            NumberParts: NumberParts
				                              Text: "1"
				                              Base: 10
				                              Mantissa: "1"
			`
	mustEqual(t, dedent(twoLevels), nestedTableDump(2), "nestedTableDump against two levels written out")
	testProduction(t, (*parser).parseBindingTableExpression, []productionCase{
		{
			name: "two levels",
			src:  strings.Repeat(opener, 2) + "x" + strings.Repeat(" RETURN 1}", 2),
			want: twoLevels,
		},
		{
			name: "past the bound",
			src:  strings.Repeat(opener, 5000) + "x",
			err:  `1:1409: syntax error: brackets nested too deep: found "{"`,
		},
		{
			name: "at the bound",
			src:  strings.Repeat(opener, DefaultMaxDepth) + "x" + strings.Repeat(" RETURN 1}", DefaultMaxDepth),
			want: nestedTableDump(DefaultMaxDepth),
		},
		{
			name: "a lower bound",
			src:  strings.Repeat(opener, 3) + "x",
			opts: []Option{MaxDepth(2)},
			err:  `1:23: syntax error: brackets nested too deep: found "{"`,
		},
	})
}

// nestedTableDump is the dump of depth nested binding table definitions,
// strings.Repeat("{TABLE t = ", depth) + "x" + strings.Repeat(" RETURN 1}",
// depth): each level a <nested binding table query specification> whose
// <procedure body> defines t as the next level and returns 1, the innermost
// defining t as x, an <object name or binding variable>. Written out it is too
// deep to read; nestedTableDump(2) is pinned whole by a row of its own.
func nestedTableDump(depth int) string {
	const width = len("{TABLE t = ")
	x := width*depth + 1
	var b strings.Builder
	var level func(i int, indent, label string)
	level = func(i int, indent, label string) {
		line := func(rel int, format string, args ...any) {
			fmt.Fprintf(&b, "%s%s"+format+"\n", append([]any{indent, strings.Repeat("  ", rel)}, args...)...)
		}
		if i == depth {
			line(0, "%sIdentifier @1:%d", label, x)
			line(1, `Name: "x"`)
			line(1, "Form: regular")
			return
		}
		brace := 1 + width*i
		ret := x + 2 + len(" RETURN 1}")*(depth-1-i)
		line(0, "%sNestedQuerySpecification @1:%d", label, brace)
		line(1, "Query: QuerySpecification @1:%d", brace+1)
		line(2, "Body: ProcedureBody @1:%d", brace+1)
		line(3, "Bindings: BindingVariableDefinitionBlock @1:%d", brace+1)
		line(4, "Definitions: [1]")
		line(5, "[0] BindingTableVariableDefinition @1:%d", brace+1)
		line(6, "Variable: Identifier @1:%d", brace+7)
		line(7, `Name: "t"`)
		line(7, "Form: regular")
		line(6, "Initializer: OptTypedBindingTableInitializer @1:%d", brace+9)
		line(7, "Initializer: BindingTableInitializer @1:%d", brace+9)
		level(i+1, indent+strings.Repeat("  ", 8), "Expression: ")
		line(3, "Statements: StatementBlock @1:%d", ret)
		line(4, "First: CompositeQueryStatement @1:%d", ret)
		line(5, "Expression: CompositeQueryExpression @1:%d", ret)
		line(6, "Primary: AmbientLinearQueryAndPrimitiveResult @1:%d", ret)
		line(7, "Result: ReturnResultStatement @1:%d", ret)
		line(8, "Return: ReturnStatement @1:%d", ret)
		line(9, "Body: ReturnStatementBody @1:%d", ret+7)
		line(10, "Items: ReturnItemList @1:%d", ret+7)
		line(11, "Items: [1]")
		line(12, "[0] ReturnItem @1:%d", ret+7)
		line(13, "Value: ExactNumericLiteral @1:%d", ret+7)
		line(14, "NumberParts: NumberParts")
		line(15, `Text: "1"`)
		line(15, "Base: 10")
		line(15, `Mantissa: "1"`)
	}
	level(0, "", "")
	return b.String()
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
	}{
		// The bead's three rows, as written.
		{"CALL p() RETURN x", "query[ambient[call]+result]"},
		{"{ INSERT (n) }", "nested data"},
		{"MATCH (n) SET n.x = 1", "data[query primitive]"},
		// CALL: a query with a result, else catalog-modifying when only CALLs
		// and catalog-modifying statements follow, else data-modifying.
		{"CALL p() RETURN *", "query[ambient[call]+result]"},
		{"OPTIONAL CALL p() FINISH", "query[ambient[call]+result]"},
		{"CALL p()", "catalog[call]"},
		{"CALL p() CALL q()", "catalog[call call]"},
		{"CALL p() CREATE SCHEMA /s", "catalog[call primitive]"},
		{"CALL p() INSERT (n)", "data[call primitive]"},
		{"CALL p() MATCH (n)", "data[call query]"},
		{"CALL p() RETURN * UNION CALL q() RETURN *", "query[ambient[call]+result union ambient[call]+result]"},
		// A left brace: data-modifying when its body holds a data-modifying
		// statement, else a query.
		{"{ MATCH (n) INSERT (m) }", "nested data"},
		{"{ RETURN * NEXT INSERT (n) }", "nested data"},
		{"{ RETURN * }", "query[nested]"},
		{"{ RETURN * } UNION { FINISH }", "query[nested union nested]"},
		// The shared openers: data-modifying when a primitive data-modifying
		// statement is among them, else a query.
		{"MATCH (n) INSERT (m)", "data[query primitive]"},
		{"MATCH (n) INSERT (m) RETURN *", "data[query primitive]+result"},
		{"OPTIONAL MATCH (n) INSERT (m)", "data[query primitive]"},
		{"MATCH (n) CALL p()", "data[query call]"},
		{"MATCH (n) CALL p() RETURN *", "query[ambient[query call]+result]"},
		{"MATCH (n) RETURN *", "query[ambient[query]+result]"},
		{"MATCH (n) RETURN * UNION MATCH (m) RETURN *", "query[ambient[query]+result union ambient[query]+result]"},
		// Every opener bd gqlc-ie2fj.6.19 lists, followed by a data-modifying
		// statement.
		{"OPTIONAL MATCH (n) INSERT (m)", "data[query primitive]"},
		{"LET x = 1 INSERT (n)", "data[query primitive]"},
		{"FOR x IN [1] INSERT (n)", "data[query primitive]"},
		{"FILTER true INSERT (n)", "data[query primitive]"},
		{"ORDER BY x INSERT (n)", "data[query primitive]"},
		{"LIMIT 1 INSERT (n)", "data[query primitive]"},
		{"OFFSET 1 INSERT (n)", "data[query primitive]"},
		{"SKIP 1 INSERT (n)", "data[query primitive]"},
		// USE: the same, after the use graph clause.
		{"USE g INSERT (n)", "focused data[primitive]"},
		{"USE g MATCH (n) INSERT (m)", "focused data[query primitive]"},
		{"USE g MATCH (n) INSERT (m) RETURN *", "focused data[query primitive]+result"},
		{"USE g MATCH (n) CALL p()", "focused data[query call]"},
		{"USE g { INSERT (n) }", "focused nested data"},
		{"USE g MATCH (n) RETURN *", "query[focused parts[query]]"},
		{"USE g CALL p() RETURN *", "query[focused parts[call]]"},
		{"USE g MATCH (n) USE h MATCH (m) RETURN *", "query[focused parts[query][query]]"},
		{"USE g CALL p() USE h MATCH (m) RETURN *", "query[focused parts[call][query]]"},
		{"USE g RETURN *", "query[focused result]"},
		{"USE g { RETURN * }", "query[focused nested]"},
		{"USE g { RETURN * } UNION USE h RETURN *", "query[focused nested union focused result]"},
		{"INSERT (n)", "data[primitive]"},
		{"RETURN *", "query[ambient[]+result]"},
	} {
		p, err := newParser([]byte(c.src), nil)
		mustNoError(t, err)
		stmt, err := p.parseStatement()
		err = p.finish(err)
		if err == nil && !p.atEOF() {
			err = p.unexpected("end of input")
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
