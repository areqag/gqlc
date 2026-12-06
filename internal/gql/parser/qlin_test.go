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

func TestCompositeQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseCompositeQueryStatement, []productionCase{
		{name: "one primary", src: "RETURN 1", want: `
			CompositeQueryStatement @1:1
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
		{name: "no linear query", src: "UNION RETURN 1", err: `1:1: syntax error: found "UNION", expected <simple query statement>, <primitive result statement>, <nested query specification>, <use graph clause> or <select statement>`},
	})
}

func TestCompositeQueryExpression(t *testing.T) {
	testProduction(t, (*parser).parseCompositeQueryExpression, []productionCase{
		{name: "left-nested", src: "RETURN 1 UNION RETURN 2 OTHERWISE RETURN 3", want: `
			CompositeQueryExpression @1:1
			  Left: CompositeQueryExpression @1:1
			    Left: CompositeQueryExpression @1:1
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
			    Conjunction: SetOperator @1:10
			      Operator: "UNION"
			    Primary: AmbientLinearQueryAndPrimitiveResult @1:16
			      Result: ReturnResultStatement @1:16
			        Return: ReturnStatement @1:16
			          Body: ReturnStatementBody @1:23
			            Items: ReturnItemList @1:23
			              Items: [1]
			                [0] ReturnItem @1:23
			                  Value: ExactNumericLiteral @1:23
			                    NumberParts: NumberParts
			                      Text: "2"
			                      Base: 10
			                      Mantissa: "2"
			  Conjunction: Otherwise @1:25
			  Primary: AmbientLinearQueryAndPrimitiveResult @1:35
			    Result: ReturnResultStatement @1:35
			      Return: ReturnStatement @1:35
			        Body: ReturnStatementBody @1:42
			          Items: ReturnItemList @1:42
			            Items: [1]
			              [0] ReturnItem @1:42
			                Value: ExactNumericLiteral @1:42
			                  NumberParts: NumberParts
			                    Text: "3"
			                    Base: 10
			                    Mantissa: "3"
		`},
		{name: "set quantifier", src: "{ RETURN 1 } EXCEPT DISTINCT { RETURN 2 }", want: `
			CompositeQueryExpression @1:1
			  Left: CompositeQueryExpression @1:1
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
			  Conjunction: SetOperator @1:14
			    Operator: "EXCEPT"
			    Quantifier: SetQuantifier @1:21
			      Keyword: "DISTINCT"
			  Primary: NestedQuerySpecification @1:30
			    Query: QuerySpecification @1:32
			      Body: ProcedureBody @1:32
			        Statements: StatementBlock @1:32
			          First: CompositeQueryStatement @1:32
			            Expression: CompositeQueryExpression @1:32
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:32
			                Result: ReturnResultStatement @1:32
			                  Return: ReturnStatement @1:32
			                    Body: ReturnStatementBody @1:39
			                      Items: ReturnItemList @1:39
			                        Items: [1]
			                          [0] ReturnItem @1:39
			                            Value: ExactNumericLiteral @1:39
			                              NumberParts: NumberParts
			                                Text: "2"
			                                Base: 10
			                                Mantissa: "2"
		`},
		{name: "focused primary after a conjunction", src: "RETURN 1 INTERSECT USE g RETURN 2", want: `
			CompositeQueryExpression @1:1
			  Left: CompositeQueryExpression @1:1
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
			  Conjunction: SetOperator @1:10
			    Operator: "INTERSECT"
			  Primary: FocusedPrimitiveResultStatement @1:20
			    UseGraph: UseGraphClause @1:20
			      Graph: Identifier @1:24
			        Name: "g"
			        Form: regular
			    Result: ReturnResultStatement @1:26
			      Return: ReturnStatement @1:26
			        Body: ReturnStatementBody @1:33
			          Items: ReturnItemList @1:33
			            Items: [1]
			              [0] ReturnItem @1:33
			                Value: ExactNumericLiteral @1:33
			                  NumberParts: NumberParts
			                    Text: "2"
			                    Base: 10
			                    Mantissa: "2"
		`},
		{name: "conjunction without a primary", src: "MATCH (a) RETURN a UNION", err: `1:25: syntax error: found end of input, expected <simple query statement>, <primitive result statement>, <nested query specification>, <use graph clause> or <select statement>`},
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
		{name: "all", src: "UNION ALL", want: `
			SetOperator @1:1
			  Operator: "UNION"
			  Quantifier: SetQuantifier @1:7
			    Keyword: "ALL"
		`},
		{name: "distinct", src: "INTERSECT DISTINCT", want: `
			SetOperator @1:1
			  Operator: "INTERSECT"
			  Quantifier: SetQuantifier @1:11
			    Keyword: "DISTINCT"
		`},
		{name: "otherwise is a conjunction, not a set operator", src: "OTHERWISE", err: `1:1: syntax error: found "OTHERWISE", expected UNION, EXCEPT or INTERSECT`},
	})
}

func TestCompositeQueryPrimary(t *testing.T) {
	testProduction(t, (*parser).parseCompositeQueryPrimary, []productionCase{
		{name: "ambient", src: "FINISH", want: `
			AmbientLinearQueryAndPrimitiveResult @1:1
			  Result: FinishStatement @1:1
		`},
		{name: "focused", src: "USE g FINISH", want: `
			FocusedPrimitiveResultStatement @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Result: FinishStatement @1:7
		`},
	})
}

func TestLinearQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseLinearQueryStatement, []productionCase{
		{name: "select is focused", src: "SELECT *", want: `
			SelectStatement @1:1
			  Asterisk: true
		`},
		{name: "use is focused", src: "USE g { RETURN 1 }", want: `
			FocusedNestedQuerySpecification @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Query: NestedQuerySpecification @1:7
			    Query: QuerySpecification @1:9
			      Body: ProcedureBody @1:9
			        Statements: StatementBlock @1:9
			          First: CompositeQueryStatement @1:9
			            Expression: CompositeQueryExpression @1:9
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:9
			                Result: ReturnResultStatement @1:9
			                  Return: ReturnStatement @1:9
			                    Body: ReturnStatementBody @1:16
			                      Items: ReturnItemList @1:16
			                        Items: [1]
			                          [0] ReturnItem @1:16
			                            Value: ExactNumericLiteral @1:16
			                              NumberParts: NumberParts
			                                Text: "1"
			                                Base: 10
			                                Mantissa: "1"
		`},
		{name: "brace is ambient", src: "{ RETURN 1 }", want: `
			NestedQuerySpecification @1:1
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
		{name: "match is ambient", src: "MATCH (a) RETURN a", want: `
			AmbientLinearQueryAndPrimitiveResult @1:1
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
			                                Name: "a"
			                                Form: regular
			  Result: ReturnResultStatement @1:11
			    Return: ReturnStatement @1:11
			      Body: ReturnStatementBody @1:18
			        Items: ReturnItemList @1:18
			          Items: [1]
			            [0] ReturnItem @1:18
			              Value: BindingVariableReference @1:18
			                Variable: Identifier @1:18
			                  Name: "a"
			                  Form: regular
		`},
	})
}

func TestFocusedLinearQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseFocusedLinearQueryStatement, []productionCase{
		{name: "parts", src: "USE g MATCH (a) USE h MATCH (b) RETURN b", want: `
			FocusedLinearQueryStatementParts @1:1
			  Parts: [1]
			    [0] FocusedLinearQueryStatementPart @1:1
			      UseGraph: UseGraphClause @1:1
			        Graph: Identifier @1:5
			          Name: "g"
			          Form: regular
			      Statement: SimpleLinearQueryStatement @1:7
			        Statements: [1]
			          [0] SimpleMatchStatement @1:7
			            Pattern: GraphPatternBindingTable @1:13
			              Pattern: GraphPattern @1:13
			                Paths: PathPatternList @1:13
			                  Patterns: [1]
			                    [0] PathPattern @1:13
			                      Expression: PathTerm @1:13
			                        Factors: [1]
			                          [0] PathFactor @1:13
			                            Primary: NodePattern @1:13
			                              Filler: ElementPatternFiller @1:14
			                                Variable: ElementVariableDeclaration @1:14
			                                  Variable: Identifier @1:14
			                                    Name: "a"
			                                    Form: regular
			  Last: FocusedLinearQueryAndPrimitiveResultStatementPart @1:17
			    UseGraph: UseGraphClause @1:17
			      Graph: Identifier @1:21
			        Name: "h"
			        Form: regular
			    Statement: SimpleLinearQueryStatement @1:23
			      Statements: [1]
			        [0] SimpleMatchStatement @1:23
			          Pattern: GraphPatternBindingTable @1:29
			            Pattern: GraphPattern @1:29
			              Paths: PathPatternList @1:29
			                Patterns: [1]
			                  [0] PathPattern @1:29
			                    Expression: PathTerm @1:29
			                      Factors: [1]
			                        [0] PathFactor @1:29
			                          Primary: NodePattern @1:29
			                            Filler: ElementPatternFiller @1:30
			                              Variable: ElementVariableDeclaration @1:30
			                                Variable: Identifier @1:30
			                                  Name: "b"
			                                  Form: regular
			    Result: ReturnResultStatement @1:33
			      Return: ReturnStatement @1:33
			        Body: ReturnStatementBody @1:40
			          Items: ReturnItemList @1:40
			            Items: [1]
			              [0] ReturnItem @1:40
			                Value: BindingVariableReference @1:40
			                  Variable: Identifier @1:40
			                    Name: "b"
			                    Form: regular
		`},
		{name: "one part", src: "USE g LIMIT 1 FINISH", want: `
			FocusedLinearQueryStatementParts @1:1
			  Last: FocusedLinearQueryAndPrimitiveResultStatementPart @1:1
			    UseGraph: UseGraphClause @1:1
			      Graph: Identifier @1:5
			        Name: "g"
			        Form: regular
			    Statement: SimpleLinearQueryStatement @1:7
			      Statements: [1]
			        [0] LimitClause @1:7
			          Count: UnsignedInteger @1:13
			            Text: "1"
			            Base: 10
			    Result: FinishStatement @1:15
		`},
		{name: "primitive result", src: "USE g RETURN 1", want: `
			FocusedPrimitiveResultStatement @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Result: ReturnResultStatement @1:7
			    Return: ReturnStatement @1:7
			      Body: ReturnStatementBody @1:14
			        Items: ReturnItemList @1:14
			          Items: [1]
			            [0] ReturnItem @1:14
			              Value: ExactNumericLiteral @1:14
			                NumberParts: NumberParts
			                  Text: "1"
			                  Base: 10
			                  Mantissa: "1"
		`},
		{name: "nested query", src: "USE g { RETURN 1 }", want: `
			FocusedNestedQuerySpecification @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Query: NestedQuerySpecification @1:7
			    Query: QuerySpecification @1:9
			      Body: ProcedureBody @1:9
			        Statements: StatementBlock @1:9
			          First: CompositeQueryStatement @1:9
			            Expression: CompositeQueryExpression @1:9
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:9
			                Result: ReturnResultStatement @1:9
			                  Return: ReturnStatement @1:9
			                    Body: ReturnStatementBody @1:16
			                      Items: ReturnItemList @1:16
			                        Items: [1]
			                          [0] ReturnItem @1:16
			                            Value: ExactNumericLiteral @1:16
			                              NumberParts: NumberParts
			                                Text: "1"
			                                Base: 10
			                                Mantissa: "1"
		`},
		{name: "select", src: "SELECT 1", want: `
			SelectStatement @1:1
			  Items: SelectItemList @1:8
			    Items: [1]
			      [0] SelectItem @1:8
			        Value: ExactNumericLiteral @1:8
			          NumberParts: NumberParts
			            Text: "1"
			            Base: 10
			            Mantissa: "1"
		`},
		{name: "last part needs a simple linear query", src: "USE g MATCH (a) USE h RETURN a", err: `1:23: syntax error: found "RETURN", expected <simple query statement>`},
		{name: "nested query only after the first use", src: "USE g MATCH (a) USE h { RETURN a }", err: `1:23: syntax error: found "{", expected <simple query statement>`},
		{name: "parts must end in a result", src: "USE g MATCH (a)", err: `1:16: syntax error: found end of input, expected <simple query statement>, <primitive result statement> or <use graph clause>`},
		{name: "nothing after use", src: "USE g", err: `1:6: syntax error: found end of input, expected <simple query statement>, <primitive result statement> or <nested query specification>`},
	})
}

func TestFocusedLinearQueryStatementPart(t *testing.T) {
	testProduction(t, (*parser).parseFocusedLinearQueryStatementPart, []productionCase{
		{name: "part", src: "USE g FILTER a", want: `
			FocusedLinearQueryStatementPart @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Statement: SimpleLinearQueryStatement @1:7
			    Statements: [1]
			      [0] FilterStatement @1:7
			        Condition: BindingVariableReference @1:14
			          Variable: Identifier @1:14
			            Name: "a"
			            Form: regular
		`},
		{name: "needs a simple linear query", src: "USE g RETURN 1", err: `1:7: syntax error: found "RETURN", expected <simple query statement>`},
	})
}

func TestFocusedLinearQueryAndPrimitiveResultStatementPart(t *testing.T) {
	testProduction(t, (*parser).parseFocusedLinearQueryAndPrimitiveResultStatementPart, []productionCase{
		{name: "part", src: "USE g LIMIT 1 RETURN 1", want: `
			FocusedLinearQueryAndPrimitiveResultStatementPart @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Statement: SimpleLinearQueryStatement @1:7
			    Statements: [1]
			      [0] LimitClause @1:7
			        Count: UnsignedInteger @1:13
			          Text: "1"
			          Base: 10
			  Result: ReturnResultStatement @1:15
			    Return: ReturnStatement @1:15
			      Body: ReturnStatementBody @1:22
			        Items: ReturnItemList @1:22
			          Items: [1]
			            [0] ReturnItem @1:22
			              Value: ExactNumericLiteral @1:22
			                NumberParts: NumberParts
			                  Text: "1"
			                  Base: 10
			                  Mantissa: "1"
		`},
		{name: "needs a result", src: "USE g LIMIT 1 USE h", err: `1:15: syntax error: found "USE", expected <simple query statement> or <primitive result statement>`},
	})
}

func TestFocusedPrimitiveResultStatement(t *testing.T) {
	testProduction(t, (*parser).parseFocusedPrimitiveResultStatement, []productionCase{
		{name: "finish", src: "USE g FINISH", want: `
			FocusedPrimitiveResultStatement @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Result: FinishStatement @1:7
		`},
		{name: "not a result", src: "USE g MATCH (a)", err: `1:7: syntax error: found "MATCH", expected <primitive result statement>`},
	})
}

func TestFocusedNestedQuerySpecification(t *testing.T) {
	testProduction(t, (*parser).parseFocusedNestedQuerySpecification, []productionCase{
		{name: "nested", src: "USE g { RETURN 1 }", want: `
			FocusedNestedQuerySpecification @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Query: NestedQuerySpecification @1:7
			    Query: QuerySpecification @1:9
			      Body: ProcedureBody @1:9
			        Statements: StatementBlock @1:9
			          First: CompositeQueryStatement @1:9
			            Expression: CompositeQueryExpression @1:9
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:9
			                Result: ReturnResultStatement @1:9
			                  Return: ReturnStatement @1:9
			                    Body: ReturnStatementBody @1:16
			                      Items: ReturnItemList @1:16
			                        Items: [1]
			                          [0] ReturnItem @1:16
			                            Value: ExactNumericLiteral @1:16
			                              NumberParts: NumberParts
			                                Text: "1"
			                                Base: 10
			                                Mantissa: "1"
		`},
	})
}

func TestAmbientLinearQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseAmbientLinearQueryStatement, []productionCase{
		{name: "result alone", src: "RETURN 1", want: `
			AmbientLinearQueryAndPrimitiveResult @1:1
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
		{name: "statements then result", src: "OFFSET 1 RETURN 1", want: `
			AmbientLinearQueryAndPrimitiveResult @1:1
			  Statement: SimpleLinearQueryStatement @1:1
			    Statements: [1]
			      [0] OffsetAndLimit @1:1
			        Offset: OffsetClause @1:1
			          Synonym: OffsetSynonym @1:1
			            Keyword: "OFFSET"
			          Count: UnsignedInteger @1:8
			            Text: "1"
			            Base: 10
			  Result: ReturnResultStatement @1:10
			    Return: ReturnStatement @1:10
			      Body: ReturnStatementBody @1:17
			        Items: ReturnItemList @1:17
			          Items: [1]
			            [0] ReturnItem @1:17
			              Value: ExactNumericLiteral @1:17
			                NumberParts: NumberParts
			                  Text: "1"
			                  Base: 10
			                  Mantissa: "1"
		`},
		{name: "nested query", src: "{ RETURN 1 }", want: `
			NestedQuerySpecification @1:1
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
		{name: "statements without a result", src: "LIMIT 1 INSERT (a)", err: `1:9: syntax error: found "INSERT", expected <simple query statement> or <primitive result statement>`},
		{name: "nothing", src: "DELETE a", err: `1:1: syntax error: found "DELETE", expected <simple query statement>, <primitive result statement> or <nested query specification>`},
		{name: "error inside a statement comes first", src: "OPTIONAL { } RETURN 1", err: `1:12: syntax error: found "}", expected MATCH or OPTIONAL`},
	})
}

func TestSimpleLinearQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleLinearQueryStatement, []productionCase{
		{name: "several", src: "LIMIT 1 FILTER a", want: `
			SimpleLinearQueryStatement @1:1
			  Statements: [2]
			    [0] LimitClause @1:1
			      Count: UnsignedInteger @1:7
			        Text: "1"
			        Base: 10
			    [1] FilterStatement @1:9
			      Condition: BindingVariableReference @1:16
			        Variable: Identifier @1:16
			          Name: "a"
			          Form: regular
		`},
		{name: "none", src: "RETURN 1", err: `1:1: syntax error: found "RETURN", expected <simple query statement>`},
	})
}

func TestSimpleQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleQueryStatement, []productionCase{
		{name: "call", src: "CALL p()", want: `
			CallQueryStatement @1:1
			  Call: CallProcedureStatement @1:1
			    Call: NamedProcedureCall @1:6
			      Procedure: CatalogProcedureParentAndName @1:6
			        Name: Identifier @1:6
			          Name: "p"
			          Form: regular
		`},
		{name: "optional call", src: "OPTIONAL CALL p()", want: `
			CallQueryStatement @1:1
			  Call: CallProcedureStatement @1:1
			    Optional: true
			    Call: NamedProcedureCall @1:15
			      Procedure: CatalogProcedureParentAndName @1:15
			        Name: Identifier @1:15
			          Name: "p"
			          Form: regular
		`},
		{name: "optional match", src: "OPTIONAL MATCH (a)", want: `
			OptionalMatchStatement @1:1
			  Operand: SimpleMatchStatement @1:10
			    Pattern: GraphPatternBindingTable @1:16
			      Pattern: GraphPattern @1:16
			        Paths: PathPatternList @1:16
			          Patterns: [1]
			            [0] PathPattern @1:16
			              Expression: PathTerm @1:16
			                Factors: [1]
			                  [0] PathFactor @1:16
			                    Primary: NodePattern @1:16
			                      Filler: ElementPatternFiller @1:17
			                        Variable: ElementVariableDeclaration @1:17
			                          Variable: Identifier @1:17
			                            Name: "a"
			                            Form: regular
		`},
		{name: "not one", src: "INSERT (a)", err: `1:1: syntax error: found "INSERT", expected <simple query statement>`},
	})
}

func TestPrimitiveQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parsePrimitiveQueryStatement, []productionCase{
		{name: "match", src: "MATCH (a)", want: `
			SimpleMatchStatement @1:1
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
			                          Name: "a"
			                          Form: regular
		`},
		{name: "let", src: "LET a = 1", want: `
			LetStatement @1:1
			  Definitions: LetVariableDefinitionList @1:5
			    Definitions: [1]
			      [0] LetValueAssignment @1:5
			        Variable: Identifier @1:5
			          Name: "a"
			          Form: regular
			        Value: ExactNumericLiteral @1:9
			          NumberParts: NumberParts
			            Text: "1"
			            Base: 10
			            Mantissa: "1"
		`},
		{name: "for", src: "FOR a IN b", want: `
			ForStatement @1:1
			  Item: ForItem @1:5
			    Alias: Identifier @1:5
			      Name: "a"
			      Form: regular
			    Source: BindingVariableReference @1:10
			      Variable: Identifier @1:10
			        Name: "b"
			        Form: regular
		`},
		{name: "filter", src: "FILTER a", want: `
			FilterStatement @1:1
			  Condition: BindingVariableReference @1:8
			    Variable: Identifier @1:8
			      Name: "a"
			      Form: regular
		`},
		{name: "order by", src: "ORDER BY a", want: `
			OrderByAndPage @1:1
			  OrderBy: OrderByClause @1:1
			    Specifications: SortSpecificationList @1:10
			      Specifications: [1]
			        [0] SortSpecification @1:10
			          Key: BindingVariableReference @1:10
			            Variable: Identifier @1:10
			              Name: "a"
			              Form: regular
		`},
		{name: "skip", src: "SKIP 1", want: `
			OffsetAndLimit @1:1
			  Offset: OffsetClause @1:1
			    Synonym: OffsetSynonym @1:1
			      Keyword: "SKIP"
			    Count: UnsignedInteger @1:6
			      Text: "1"
			      Base: 10
		`},
		{name: "call is not primitive", src: "CALL p()", err: `1:1: syntax error: found "CALL", expected <primitive query statement>`},
	})
}

func TestMatchStatement(t *testing.T) {
	testProduction(t, (*parser).parseMatchStatement, []productionCase{
		{name: "simple", src: "MATCH (a)", want: `
			SimpleMatchStatement @1:1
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
			                          Name: "a"
			                          Form: regular
		`},
		{name: "optional", src: "optional match (a)", want: `
			OptionalMatchStatement @1:1
			  Operand: SimpleMatchStatement @1:10
			    Pattern: GraphPatternBindingTable @1:16
			      Pattern: GraphPattern @1:16
			        Paths: PathPatternList @1:16
			          Patterns: [1]
			            [0] PathPattern @1:16
			              Expression: PathTerm @1:16
			                Factors: [1]
			                  [0] PathFactor @1:16
			                    Primary: NodePattern @1:16
			                      Filler: ElementPatternFiller @1:17
			                        Variable: ElementVariableDeclaration @1:17
			                          Variable: Identifier @1:17
			                            Name: "a"
			                            Form: regular
		`},
		{name: "neither", src: "RETURN a", err: `1:1: syntax error: found "RETURN", expected MATCH or OPTIONAL`},
	})
}

func TestSimpleMatchStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleMatchStatement, []productionCase{
		{name: "match", src: "MATCH (a)-[e]->(b)", want: `
			SimpleMatchStatement @1:1
			  Pattern: GraphPatternBindingTable @1:7
			    Pattern: GraphPattern @1:7
			      Paths: PathPatternList @1:7
			        Patterns: [1]
			          [0] PathPattern @1:7
			            Expression: PathTerm @1:7
			              Factors: [3]
			                [0] PathFactor @1:7
			                  Primary: NodePattern @1:7
			                    Filler: ElementPatternFiller @1:8
			                      Variable: ElementVariableDeclaration @1:8
			                        Variable: Identifier @1:8
			                          Name: "a"
			                          Form: regular
			                [1] PathFactor @1:10
			                  Primary: FullEdgePattern @1:10
			                    Direction: pointing right
			                    Filler: ElementPatternFiller @1:12
			                      Variable: ElementVariableDeclaration @1:12
			                        Variable: Identifier @1:12
			                          Name: "e"
			                          Form: regular
			                [2] PathFactor @1:16
			                  Primary: NodePattern @1:16
			                    Filler: ElementPatternFiller @1:17
			                      Variable: ElementVariableDeclaration @1:17
			                        Variable: Identifier @1:17
			                          Name: "b"
			                          Form: regular
		`},
		{name: "not match", src: "OPTIONAL MATCH (a)", err: `1:1: syntax error: found "OPTIONAL", expected MATCH`},
	})
}

func TestOptionalMatchStatement(t *testing.T) {
	testProduction(t, (*parser).parseOptionalMatchStatement, []productionCase{
		{name: "simple", src: "OPTIONAL MATCH (a)", want: `
			OptionalMatchStatement @1:1
			  Operand: SimpleMatchStatement @1:10
			    Pattern: GraphPatternBindingTable @1:16
			      Pattern: GraphPattern @1:16
			        Paths: PathPatternList @1:16
			          Patterns: [1]
			            [0] PathPattern @1:16
			              Expression: PathTerm @1:16
			                Factors: [1]
			                  [0] PathFactor @1:16
			                    Primary: NodePattern @1:16
			                      Filler: ElementPatternFiller @1:17
			                        Variable: ElementVariableDeclaration @1:17
			                          Variable: Identifier @1:17
			                            Name: "a"
			                            Form: regular
		`},
		{name: "not optional", src: "MATCH (a)", err: `1:1: syntax error: found "MATCH", expected OPTIONAL`},
		{name: "call is a call query statement", src: "OPTIONAL CALL p()", err: `1:10: syntax error: found "CALL", expected MATCH, "{" or "("`},
	})
}

func TestOptionalOperand(t *testing.T) {
	testProduction(t, (*parser).parseOptionalOperand, []productionCase{
		{name: "simple", src: "MATCH (a)", want: `
			SimpleMatchStatement @1:1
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
			                          Name: "a"
			                          Form: regular
		`},
		{name: "braces", src: "{ MATCH (a) OPTIONAL MATCH (b) }", want: `
			BracedMatchStatementBlock @1:1
			  Block: MatchStatementBlock @1:3
			    Statements: [2]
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
			                                Name: "a"
			                                Form: regular
			      [1] OptionalMatchStatement @1:13
			        Operand: SimpleMatchStatement @1:22
			          Pattern: GraphPatternBindingTable @1:28
			            Pattern: GraphPattern @1:28
			              Paths: PathPatternList @1:28
			                Patterns: [1]
			                  [0] PathPattern @1:28
			                    Expression: PathTerm @1:28
			                      Factors: [1]
			                        [0] PathFactor @1:28
			                          Primary: NodePattern @1:28
			                            Filler: ElementPatternFiller @1:29
			                              Variable: ElementVariableDeclaration @1:29
			                                Variable: Identifier @1:29
			                                  Name: "b"
			                                  Form: regular
		`},
		{name: "parentheses", src: "( MATCH (a) )", want: `
			ParenthesizedMatchStatementBlock @1:1
			  Block: MatchStatementBlock @1:3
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
			                                Name: "a"
			                                Form: regular
		`},
		{name: "empty block", src: "{ }", err: `1:3: syntax error: found "}", expected MATCH or OPTIONAL`},
		{name: "mismatched bracket", src: "( MATCH (a) }", err: `1:13: syntax error: found "}", expected ")"`},
		{name: "neither", src: "[ MATCH (a) ]", err: `1:1: syntax error: found "[", expected MATCH, "{" or "("`},
		{name: "unclosed", src: "{ OPTIONAL ( OPTIONAL {", err: `1:24: syntax error: found end of input, expected MATCH or OPTIONAL`},
		// Each block opens a bracket, which counts towards MaxDepth.
		{name: "nested blocks count towards MaxDepth", src: "{ OPTIONAL ( OPTIONAL {", opts: []Option{MaxDepth(2)}, err: `1:23: syntax error: brackets nested too deep: found "{"`},
	})
}

func TestMatchStatementBlock(t *testing.T) {
	testProduction(t, (*parser).parseMatchStatementBlock, []productionCase{
		{name: "several", src: "MATCH (a) OPTIONAL { MATCH (b) } MATCH (c)", want: `
			MatchStatementBlock @1:1
			  Statements: [3]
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
			                              Name: "a"
			                              Form: regular
			    [1] OptionalMatchStatement @1:11
			      Operand: BracedMatchStatementBlock @1:20
			        Block: MatchStatementBlock @1:22
			          Statements: [1]
			            [0] SimpleMatchStatement @1:22
			              Pattern: GraphPatternBindingTable @1:28
			                Pattern: GraphPattern @1:28
			                  Paths: PathPatternList @1:28
			                    Patterns: [1]
			                      [0] PathPattern @1:28
			                        Expression: PathTerm @1:28
			                          Factors: [1]
			                            [0] PathFactor @1:28
			                              Primary: NodePattern @1:28
			                                Filler: ElementPatternFiller @1:29
			                                  Variable: ElementVariableDeclaration @1:29
			                                    Variable: Identifier @1:29
			                                      Name: "b"
			                                      Form: regular
			    [2] SimpleMatchStatement @1:34
			      Pattern: GraphPatternBindingTable @1:40
			        Pattern: GraphPattern @1:40
			          Paths: PathPatternList @1:40
			            Patterns: [1]
			              [0] PathPattern @1:40
			                Expression: PathTerm @1:40
			                  Factors: [1]
			                    [0] PathFactor @1:40
			                      Primary: NodePattern @1:40
			                        Filler: ElementPatternFiller @1:41
			                          Variable: ElementVariableDeclaration @1:41
			                            Variable: Identifier @1:41
			                              Name: "c"
			                              Form: regular
		`},
		{name: "none", src: "LET a = 1", err: `1:1: syntax error: found "LET", expected MATCH or OPTIONAL`},
	})
}

func TestCallQueryStatement(t *testing.T) {
	testProduction(t, (*parser).parseCallQueryStatement, []productionCase{
		{name: "call", src: "CALL p() YIELD a", want: `
			CallQueryStatement @1:1
			  Call: CallProcedureStatement @1:1
			    Call: NamedProcedureCall @1:6
			      Procedure: CatalogProcedureParentAndName @1:6
			        Name: Identifier @1:6
			          Name: "p"
			          Form: regular
			      Yield: YieldClause @1:10
			        Items: YieldItemList @1:16
			          Items: [1]
			            [0] YieldItem @1:16
			              Name: Identifier @1:16
			                Name: "a"
			                Form: regular
		`},
	})
}

func TestFilterStatement(t *testing.T) {
	testProduction(t, (*parser).parseFilterStatement, []productionCase{
		{name: "where clause", src: "FILTER WHERE a", want: `
			FilterStatement @1:1
			  Where: WhereClause @1:8
			    Condition: BindingVariableReference @1:14
			      Variable: Identifier @1:14
			        Name: "a"
			        Form: regular
		`},
		{name: "search condition", src: "FILTER a", want: `
			FilterStatement @1:1
			  Condition: BindingVariableReference @1:8
			    Variable: Identifier @1:8
			      Name: "a"
			      Form: regular
		`},
	})
}

func TestLetStatement(t *testing.T) {
	testProduction(t, (*parser).parseLetStatement, []productionCase{
		{name: "let", src: "LET a = 1", want: `
			LetStatement @1:1
			  Definitions: LetVariableDefinitionList @1:5
			    Definitions: [1]
			      [0] LetValueAssignment @1:5
			        Variable: Identifier @1:5
			          Name: "a"
			          Form: regular
			        Value: ExactNumericLiteral @1:9
			          NumberParts: NumberParts
			            Text: "1"
			            Base: 10
			            Mantissa: "1"
		`},
		{name: "no definition", src: "LET RETURN", err: `1:5: syntax error: found "RETURN", expected VALUE or <binding variable>`},
	})
}

func TestLetVariableDefinitionList(t *testing.T) {
	testProduction(t, (*parser).parseLetVariableDefinitionList, []productionCase{
		{name: "two", src: "a = 1, VALUE b = 2", want: `
			LetVariableDefinitionList @1:1
			  Definitions: [2]
			    [0] LetValueAssignment @1:1
			      Variable: Identifier @1:1
			        Name: "a"
			        Form: regular
			      Value: ExactNumericLiteral @1:5
			        NumberParts: NumberParts
			          Text: "1"
			          Base: 10
			          Mantissa: "1"
			    [1] ValueVariableDefinition @1:8
			      Variable: Identifier @1:14
			        Name: "b"
			        Form: regular
			      Initializer: OptTypedValueInitializer @1:16
			        Initializer: ValueInitializer @1:16
			          Expression: ExactNumericLiteral @1:18
			            NumberParts: NumberParts
			              Text: "2"
			              Base: 10
			              Mantissa: "2"
		`},
		{name: "trailing comma", src: "VALUE a = 1,", err: `1:13: syntax error: found end of input, expected VALUE or <binding variable>`},
	})
}

func TestLetVariableDefinition(t *testing.T) {
	testProduction(t, (*parser).parseLetVariableDefinition, []productionCase{
		{name: "value variable definition", src: "VALUE v :: INT = 1", want: `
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
		{name: "assignment", src: "v = w", want: `
			LetValueAssignment @1:1
			  Variable: Identifier @1:1
			    Name: "v"
			    Form: regular
			  Value: BindingVariableReference @1:5
			    Variable: Identifier @1:5
			      Name: "w"
			      Form: regular
		`},
		{name: "missing equals", src: "v 1", err: `1:3: syntax error: found "1", expected "="`},
		{name: "delimited is not a binding variable", src: `"v" = 1`, err: `1:1: syntax error: found "\"v\"", expected VALUE or <binding variable>`},
	})
}

func TestForStatement(t *testing.T) {
	testProduction(t, (*parser).parseForStatement, []productionCase{
		{name: "with ordinality", src: "FOR x IN xs WITH ORDINALITY i", want: `
			ForStatement @1:1
			  Item: ForItem @1:5
			    Alias: Identifier @1:5
			      Name: "x"
			      Form: regular
			    Source: BindingVariableReference @1:10
			      Variable: Identifier @1:10
			        Name: "xs"
			        Form: regular
			  OrdinalityOrOffset: ForOrdinalityOrOffset @1:13
			    Keyword: "ORDINALITY"
			    Variable: Identifier @1:29
			      Name: "i"
			      Form: regular
		`},
		{name: "no item", src: "FOR IN xs", err: `1:5: syntax error: found "IN", expected <binding variable>`},
	})
}

func TestForItem(t *testing.T) {
	testProduction(t, (*parser).parseForItem, []productionCase{
		{name: "item", src: "x IN [1, 2]", want: `
			ForItem @1:1
			  Alias: Identifier @1:1
			    Name: "x"
			    Form: regular
			  Source: ListValueConstructor @1:6
			    ByEnumeration: ListValueConstructorByEnumeration @1:6
			      Elements: ListElementList @1:7
			        Elements: [2]
			          [0] ExactNumericLiteral @1:7
			            NumberParts: NumberParts
			              Text: "1"
			              Base: 10
			              Mantissa: "1"
			          [1] ExactNumericLiteral @1:10
			            NumberParts: NumberParts
			              Text: "2"
			              Base: 10
			              Mantissa: "2"
		`},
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

// TestForItemSource pins how parseForItemSource tells its alternatives apart:
// BINDING TABLE, and TABLE before any token a variable named table cannot be
// followed by, go to the binding table reference value expression; everything
// else, a variable named table included, goes to the list value expression.
func TestForItemSource(t *testing.T) {
	testProduction(t, (*parser).parseForItemSource, []productionCase{
		{name: "list", src: "xs", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "xs"
			    Form: regular
		`},
		{name: "table", src: "TABLE t", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: Identifier @1:7
			    Name: "t"
			    Form: regular
		`},
		{name: "binding table", src: "BINDING TABLE t", want: `
			BindingTableReferenceValueExpression @1:1
			  Binding: true
			  Table: Identifier @1:15
			    Name: "t"
			    Form: regular
		`},
		{name: "table braces", src: "TABLE { MATCH (a) RETURN a }", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: NestedQuerySpecification @1:7
			    Query: QuerySpecification @1:9
			      Body: ProcedureBody @1:9
			        Statements: StatementBlock @1:9
			          First: CompositeQueryStatement @1:9
			            Expression: CompositeQueryExpression @1:9
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:9
			                Statement: SimpleLinearQueryStatement @1:9
			                  Statements: [1]
			                    [0] SimpleMatchStatement @1:9
			                      Pattern: GraphPatternBindingTable @1:15
			                        Pattern: GraphPattern @1:15
			                          Paths: PathPatternList @1:15
			                            Patterns: [1]
			                              [0] PathPattern @1:15
			                                Expression: PathTerm @1:15
			                                  Factors: [1]
			                                    [0] PathFactor @1:15
			                                      Primary: NodePattern @1:15
			                                        Filler: ElementPatternFiller @1:16
			                                          Variable: ElementVariableDeclaration @1:16
			                                            Variable: Identifier @1:16
			                                              Name: "a"
			                                              Form: regular
			                Result: ReturnResultStatement @1:19
			                  Return: ReturnStatement @1:19
			                    Body: ReturnStatementBody @1:26
			                      Items: ReturnItemList @1:26
			                        Items: [1]
			                          [0] ReturnItem @1:26
			                            Value: BindingVariableReference @1:26
			                              Variable: Identifier @1:26
			                                Name: "a"
			                                Form: regular
		`},
		{name: "table parameter", src: "TABLE $t", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: DynamicParameterSpecification @1:7
			    Reference: GeneralParameterReference @1:7
			      Name: Identifier @1:8
			        Name: "t"
			        Form: extended
		`},
		{name: "table delimited", src: "TABLE `t`", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: CatalogBindingTableParentAndName @1:7
			    Name: Identifier @1:7
			      Name: "t"
			      Form: accent-quoted
		`},
		{name: "table absolute catalog path", src: "TABLE /cat/t", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: CatalogBindingTableParentAndName @1:7
			    Parent: SchemaObjectParentReference @1:7
			      Schema: AbsoluteDirectorySchemaReference @1:7
			        Directory: AbsoluteDirectoryPath @1:7
			        Schema: Identifier @1:8
			          Name: "cat"
			          Form: regular
			      Solidus: true
			    Name: Identifier @1:12
			      Name: "t"
			      Form: regular
		`},
		{name: "table relative catalog path", src: "TABLE ../../s/t", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: CatalogBindingTableParentAndName @1:7
			    Parent: SchemaObjectParentReference @1:7
			      Schema: RelativeDirectorySchemaReference @1:7
			        Directory: RelativeDirectoryPath @1:7
			          Parents: 2
			          Solidus: true
			        Schema: Identifier @1:13
			          Name: "s"
			          Form: regular
			      Solidus: true
			    Name: Identifier @1:15
			      Name: "t"
			      Form: regular
		`},
		{name: "table home schema", src: "TABLE HOME_SCHEMA/t", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: CatalogBindingTableParentAndName @1:7
			    Parent: SchemaObjectParentReference @1:7
			      Schema: PredefinedSchemaReference @1:7
			        Schema: HOME_SCHEMA
			      Solidus: true
			    Name: Identifier @1:19
			      Name: "t"
			      Form: regular
		`},
		{name: "table current schema", src: "TABLE CURRENT_SCHEMA/t", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: CatalogBindingTableParentAndName @1:7
			    Parent: SchemaObjectParentReference @1:7
			      Schema: PredefinedSchemaReference @1:7
			        Schema: CURRENT_SCHEMA
			      Solidus: true
			    Name: Identifier @1:22
			      Name: "t"
			      Form: regular
		`},
		{name: "table current schema period and solidus", src: "TABLE ./t", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: CatalogBindingTableParentAndName @1:7
			    Parent: SchemaObjectParentReference @1:7
			      Schema: PredefinedSchemaReference @1:7
			        Schema: .
			      Solidus: true
			    Name: Identifier @1:9
			      Name: "t"
			      Form: regular
		`},
		{name: "table variable expression", src: "TABLE VARIABLE v", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: VariablePrimary @1:7
			    Primary: BindingVariableReference @1:16
			      Variable: Identifier @1:16
			        Name: "v"
			        Form: regular
		`},
		{name: "table list constructor", src: "TABLE [1]", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: ListValueConstructor @1:7
			    ByEnumeration: ListValueConstructorByEnumeration @1:7
			      Elements: ListElementList @1:8
			        Elements: [1]
			          [0] ExactNumericLiteral @1:8
			            NumberParts: NumberParts
			              Text: "1"
			              Base: 10
			              Mantissa: "1"
		`},
		{name: "table case", src: "TABLE CASE WHEN a THEN b END", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: SearchedCase @1:7
			    Whens: [1]
			      [0] SearchedWhenClause @1:12
			        Condition: BindingVariableReference @1:17
			          Variable: Identifier @1:17
			            Name: "a"
			            Form: regular
			        Result: BindingVariableReference @1:24
			          Variable: Identifier @1:24
			            Name: "b"
			            Form: regular
		`},
		{name: "variable named table", src: "table", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "table"
			    Form: regular
		`},
		{name: "variable named table, concatenated", src: "table || [1]", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "table"
			      Form: regular
			  Right: ListValueConstructor @1:10
			    ByEnumeration: ListValueConstructorByEnumeration @1:10
			      Elements: ListElementList @1:11
			        Elements: [1]
			          [0] ExactNumericLiteral @1:11
			            NumberParts: NumberParts
			              Text: "1"
			              Base: 10
			              Mantissa: "1"
		`},
		{name: "variable named table, property reference", src: "table.items", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "table"
			      Form: regular
			  Name: Identifier @1:7
			    Name: "items"
			    Form: regular
		`},
		// ISO's one ambiguity here: also a binding table reference whose schema
		// is the period. gqlc reads the property reference (tableIsVariable).
		{name: "table period name is a property reference", src: "TABLE .items", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "TABLE"
			      Form: regular
			  Name: Identifier @1:8
			    Name: "items"
			    Form: regular
		`},
		{name: "variable named binding", src: "binding", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "binding"
			    Form: regular
		`},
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
		{name: "order by", src: "ORDER BY a DESC SKIP 1 LIMIT 2", want: `
			OrderByAndPage @1:1
			  OrderBy: OrderByClause @1:1
			    Specifications: SortSpecificationList @1:10
			      Specifications: [1]
			        [0] SortSpecification @1:10
			          Key: BindingVariableReference @1:10
			            Variable: Identifier @1:10
			              Name: "a"
			              Form: regular
			          Ordering: OrderingSpecification @1:12
			            Keyword: "DESC"
			  Offset: OffsetClause @1:17
			    Synonym: OffsetSynonym @1:17
			      Keyword: "SKIP"
			    Count: UnsignedInteger @1:22
			      Text: "1"
			      Base: 10
			  Limit: LimitClause @1:24
			    Count: UnsignedInteger @1:30
			      Text: "2"
			      Base: 10
		`},
		{name: "offset and limit", src: "OFFSET 1 LIMIT 2", want: `
			OffsetAndLimit @1:1
			  Offset: OffsetClause @1:1
			    Synonym: OffsetSynonym @1:1
			      Keyword: "OFFSET"
			    Count: UnsignedInteger @1:8
			      Text: "1"
			      Base: 10
			  Limit: LimitClause @1:10
			    Count: UnsignedInteger @1:16
			      Text: "2"
			      Base: 10
		`},
		{name: "limit", src: "LIMIT 2", want: `
			LimitClause @1:1
			  Count: UnsignedInteger @1:7
			    Text: "2"
			    Base: 10
		`},
		{name: "limit before offset", src: "LIMIT 2 OFFSET 1", err: `1:9: syntax error: found "OFFSET", expected end of input`},
		{name: "none", src: "GROUP BY a", err: `1:1: syntax error: found "GROUP", expected ORDER, OFFSET, SKIP or LIMIT`},
	})
}

func TestWhereClause(t *testing.T) {
	testProduction(t, (*parser).parseWhereClause, []productionCase{
		{name: "where", src: "WHERE a.x > 1", want: `
			WhereClause @1:1
			  Condition: BinaryExpression @1:7
			    Operator: ">"
			    Left: PropertyReference @1:7
			      Source: BindingVariableReference @1:7
			        Variable: Identifier @1:7
			          Name: "a"
			          Form: regular
			      Name: Identifier @1:9
			        Name: "x"
			        Form: regular
			    Right: ExactNumericLiteral @1:13
			      NumberParts: NumberParts
			        Text: "1"
			        Base: 10
			        Mantissa: "1"
		`},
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
		{name: "elements", src: "GROUP BY a, b", want: `
			GroupByClause @1:1
			  Elements: GroupingElements @1:10
			    Elements: [2]
			      [0] BindingVariableReference @1:10
			        Variable: Identifier @1:10
			          Name: "a"
			          Form: regular
			      [1] BindingVariableReference @1:13
			        Variable: Identifier @1:13
			          Name: "b"
			          Form: regular
		`},
		{name: "no by", src: "GROUP a", err: `1:7: syntax error: found "a", expected BY`},
	})
}

func TestGroupingElementList(t *testing.T) {
	testProduction(t, (*parser).parseGroupingElementList, []productionCase{
		{name: "empty", src: "()", want: `
			EmptyGroupingSet @1:1
		`},
		{name: "empty set is not a list element", src: "(), a", err: `1:3: syntax error: found ",", expected end of input`},
		{name: "one", src: "a", want: `
			GroupingElements @1:1
			  Elements: [1]
			    [0] BindingVariableReference @1:1
			      Variable: Identifier @1:1
			        Name: "a"
			        Form: regular
		`},
	})
}

func TestGroupingElement(t *testing.T) {
	testProduction(t, (*parser).parseGroupingElement, []productionCase{
		{name: "reference", src: "a", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "a"
			    Form: regular
		`},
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
		{name: "order by", src: "ORDER BY a ASC, b", want: `
			OrderByClause @1:1
			  Specifications: SortSpecificationList @1:10
			    Specifications: [2]
			      [0] SortSpecification @1:10
			        Key: BindingVariableReference @1:10
			          Variable: Identifier @1:10
			            Name: "a"
			            Form: regular
			        Ordering: OrderingSpecification @1:12
			          Keyword: "ASC"
			      [1] SortSpecification @1:17
			        Key: BindingVariableReference @1:17
			          Variable: Identifier @1:17
			            Name: "b"
			            Form: regular
		`},
		{name: "no by", src: "ORDER a", err: `1:7: syntax error: found "a", expected BY`},
	})
}

func TestSortSpecificationList(t *testing.T) {
	testProduction(t, (*parser).parseSortSpecificationList, []productionCase{
		{name: "two", src: "a, b DESC", want: `
			SortSpecificationList @1:1
			  Specifications: [2]
			    [0] SortSpecification @1:1
			      Key: BindingVariableReference @1:1
			        Variable: Identifier @1:1
			          Name: "a"
			          Form: regular
			    [1] SortSpecification @1:4
			      Key: BindingVariableReference @1:4
			        Variable: Identifier @1:4
			          Name: "b"
			          Form: regular
			      Ordering: OrderingSpecification @1:6
			        Keyword: "DESC"
		`},
	})
}

func TestSortSpecification(t *testing.T) {
	testProduction(t, (*parser).parseSortSpecification, []productionCase{
		{name: "key alone", src: "a", want: `
			SortSpecification @1:1
			  Key: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
		`},
		{name: "ordering and null ordering", src: "a DESCENDING NULLS FIRST", want: `
			SortSpecification @1:1
			  Key: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Ordering: OrderingSpecification @1:3
			    Keyword: "DESCENDING"
			  NullOrdering: NullOrdering @1:14
			    Keyword: "FIRST"
		`},
		{name: "null ordering alone", src: "a NULLS LAST", want: `
			SortSpecification @1:1
			  Key: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  NullOrdering: NullOrdering @1:3
			    Keyword: "LAST"
		`},
		{name: "null ordering before ordering", src: "a NULLS LAST ASC", err: `1:14: syntax error: found "ASC", expected end of input`},
	})
}

func TestSortKey(t *testing.T) {
	testProduction(t, (*parser).parseSortKey, []productionCase{
		{name: "key", src: "count(*)", want: `
			CountAll @1:1
		`},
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
		{name: "limit", src: "LIMIT 10", want: `
			LimitClause @1:1
			  Count: UnsignedInteger @1:7
			    Text: "10"
			    Base: 10
		`},
		{name: "not limit", src: "TOP 10", err: `1:1: syntax error: found "TOP", expected LIMIT`},
	})
}

func TestOffsetClause(t *testing.T) {
	testProduction(t, (*parser).parseOffsetClause, []productionCase{
		{name: "skip", src: "SKIP $n", want: `
			OffsetClause @1:1
			  Synonym: OffsetSynonym @1:1
			    Keyword: "SKIP"
			  Count: DynamicParameterSpecification @1:6
			    Reference: GeneralParameterReference @1:6
			      Name: Identifier @1:7
			        Name: "n"
			        Form: extended
		`},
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
// statement>, the test that ends a <simple linear query statement>.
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

// testShape parses src with parse and runs check on the node, which must parse
// whole.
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
		mustNoError(t, err)
		check(t, n)
	})
}

// TestQLINShapes states the area's own fields of a few trees directly. It was
// written while the rows pinned only dump prefixes, which could not reach them
// (review round 1 of PR #3218, finding 2); the rows are whole now, and these
// checks stay as a second reading of the same fields.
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
