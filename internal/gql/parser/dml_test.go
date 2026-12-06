package parser

import (
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area DML's tests, and its registration with the ISO production gate
// (gate_test.go).
//
// Most of this area's productions hand over to another area's within a token
// or two: a <binding variable reference>, a <value expression>, an <is or
// colon>. Every area has landed, so each row pins the whole tree or the exact
// error, the other areas' part included, and names no pending stub (bd
// gqlc-ie2fj.6.4.1).

func init() {
	registerArea(gateArea{name: "DML", bead: "gqlc-ie2fj.6.4", files: []string{"dml.go"}, absentRatchet: 0})
}

const insertEmptyNode = `
	InsertStatement @1:1
	  Pattern: InsertGraphPattern @1:8
	    Paths: [1]
	      [0] InsertPathPattern @1:8
	        Nodes: [1]
	          [0] InsertNodePattern @1:8
`

func TestParseLinearDataModifyingStatement(t *testing.T) {
	testProduction(t, (*parser).parseLinearDataModifyingStatement, []productionCase{
		{name: "ambient", src: "INSERT ()", want: `
			AmbientLinearDataModifyingStatementBody @1:1
			  Statements: SimpleLinearDataAccessingStatement @1:1
			    Statements: [1]
			      [0] InsertStatement @1:1
			        Pattern: InsertGraphPattern @1:8
			          Paths: [1]
			            [0] InsertPathPattern @1:8
			              Nodes: [1]
			                [0] InsertNodePattern @1:8
		`},
		{
			name: "ambient nested", src: "{ INSERT () }",
			want: `
				NestedDataModifyingProcedureSpecification @1:1
				  Procedure: DataModifyingProcedureSpecification @1:3
				    Body: ProcedureBody @1:3
				      Statements: StatementBlock @1:3
				        First: AmbientLinearDataModifyingStatementBody @1:3
				          Statements: SimpleLinearDataAccessingStatement @1:3
				            Statements: [1]
				              [0] InsertStatement @1:3
				                Pattern: InsertGraphPattern @1:10
				                  Paths: [1]
				                    [0] InsertPathPattern @1:10
				                      Nodes: [1]
				                        [0] InsertNodePattern @1:10
			`,
		},
		{
			name: "focused body", src: "USE g INSERT ()",
			want: `
				FocusedLinearDataModifyingStatementBody @1:1
				  UseGraph: UseGraphClause @1:1
				    Graph: Identifier @1:5
				      Name: "g"
				      Form: regular
				  Statements: SimpleLinearDataAccessingStatement @1:7
				    Statements: [1]
				      [0] InsertStatement @1:7
				        Pattern: InsertGraphPattern @1:14
				          Paths: [1]
				            [0] InsertPathPattern @1:14
				              Nodes: [1]
				                [0] InsertNodePattern @1:14
			`,
		},
		{
			name: "focused nested", src: "USE g { INSERT () }",
			want: `
				FocusedNestedDataModifyingProcedureSpecification @1:1
				  UseGraph: UseGraphClause @1:1
				    Graph: Identifier @1:5
				      Name: "g"
				      Form: regular
				  Procedure: NestedDataModifyingProcedureSpecification @1:7
				    Procedure: DataModifyingProcedureSpecification @1:9
				      Body: ProcedureBody @1:9
				        Statements: StatementBlock @1:9
				          First: AmbientLinearDataModifyingStatementBody @1:9
				            Statements: SimpleLinearDataAccessingStatement @1:9
				              Statements: [1]
				                [0] InsertStatement @1:9
				                  Pattern: InsertGraphPattern @1:16
				                    Paths: [1]
				                      [0] InsertPathPattern @1:16
				                        Nodes: [1]
				                          [0] InsertNodePattern @1:16
			`,
		},
		{name: "nothing", src: "RETURN", err: `1:1: syntax error: found "RETURN", expected <simple data-accessing statement>`},
	})
}

func TestParseFocusedLinearDataModifyingStatement(t *testing.T) {
	testProduction(t, (*parser).parseFocusedLinearDataModifyingStatement, []productionCase{
		{name: "body", src: "USE g INSERT ()", want: `
			FocusedLinearDataModifyingStatementBody @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Statements: SimpleLinearDataAccessingStatement @1:7
			    Statements: [1]
			      [0] InsertStatement @1:7
			        Pattern: InsertGraphPattern @1:14
			          Paths: [1]
			            [0] InsertPathPattern @1:14
			              Nodes: [1]
			                [0] InsertNodePattern @1:14
		`},
		{name: "nested", src: "USE g { INSERT () }", want: `
			FocusedNestedDataModifyingProcedureSpecification @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Procedure: NestedDataModifyingProcedureSpecification @1:7
			    Procedure: DataModifyingProcedureSpecification @1:9
			      Body: ProcedureBody @1:9
			        Statements: StatementBlock @1:9
			          First: AmbientLinearDataModifyingStatementBody @1:9
			            Statements: SimpleLinearDataAccessingStatement @1:9
			              Statements: [1]
			                [0] InsertStatement @1:9
			                  Pattern: InsertGraphPattern @1:16
			                    Paths: [1]
			                      [0] InsertPathPattern @1:16
			                        Nodes: [1]
			                          [0] InsertNodePattern @1:16
		`},
		{name: "no statement", src: "USE g", err: "1:6: syntax error: found end of input, expected <simple data-accessing statement>"},
		{name: "no USE", src: "INSERT ()", err: `1:1: syntax error: found "INSERT", expected USE`},
	})
	testProduction(t, (*parser).parseFocusedLinearDataModifyingStatementBody, []productionCase{
		{name: "insert", src: "USE g INSERT ()", want: `
			FocusedLinearDataModifyingStatementBody @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Statements: SimpleLinearDataAccessingStatement @1:7
			    Statements: [1]
			      [0] InsertStatement @1:7
			        Pattern: InsertGraphPattern @1:14
			          Paths: [1]
			            [0] InsertPathPattern @1:14
			              Nodes: [1]
			                [0] InsertNodePattern @1:14
		`},
		{name: "with result", src: "USE g INSERT () FINISH", want: `
			FocusedLinearDataModifyingStatementBody @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Statements: SimpleLinearDataAccessingStatement @1:7
			    Statements: [1]
			      [0] InsertStatement @1:7
			        Pattern: InsertGraphPattern @1:14
			          Paths: [1]
			            [0] InsertPathPattern @1:14
			              Nodes: [1]
			                [0] InsertNodePattern @1:14
			  Result: FinishStatement @1:17
		`},
		{name: "braces", src: "USE g { INSERT () }", err: `1:7: syntax error: found "{", expected <simple data-accessing statement>`},
	})
	testProduction(t, (*parser).parseFocusedNestedDataModifyingProcedureSpecification, []productionCase{
		{name: "nested", src: "USE g { INSERT () }", want: `
			FocusedNestedDataModifyingProcedureSpecification @1:1
			  UseGraph: UseGraphClause @1:1
			    Graph: Identifier @1:5
			      Name: "g"
			      Form: regular
			  Procedure: NestedDataModifyingProcedureSpecification @1:7
			    Procedure: DataModifyingProcedureSpecification @1:9
			      Body: ProcedureBody @1:9
			        Statements: StatementBlock @1:9
			          First: AmbientLinearDataModifyingStatementBody @1:9
			            Statements: SimpleLinearDataAccessingStatement @1:9
			              Statements: [1]
			                [0] InsertStatement @1:9
			                  Pattern: InsertGraphPattern @1:16
			                    Paths: [1]
			                      [0] InsertPathPattern @1:16
			                        Nodes: [1]
			                          [0] InsertNodePattern @1:16
		`},
		{name: "no braces", src: "USE g INSERT ()", err: `1:7: syntax error: found "INSERT", expected "{"`},
	})
}

func TestParseAmbientLinearDataModifyingStatement(t *testing.T) {
	testProduction(t, (*parser).parseAmbientLinearDataModifyingStatement, []productionCase{
		{name: "body", src: "INSERT ()", want: `
			AmbientLinearDataModifyingStatementBody @1:1
			  Statements: SimpleLinearDataAccessingStatement @1:1
			    Statements: [1]
			      [0] InsertStatement @1:1
			        Pattern: InsertGraphPattern @1:8
			          Paths: [1]
			            [0] InsertPathPattern @1:8
			              Nodes: [1]
			                [0] InsertNodePattern @1:8
		`},
		{
			name: "nested", src: "{ INSERT () }",
			want: `
				NestedDataModifyingProcedureSpecification @1:1
				  Procedure: DataModifyingProcedureSpecification @1:3
				    Body: ProcedureBody @1:3
				      Statements: StatementBlock @1:3
				        First: AmbientLinearDataModifyingStatementBody @1:3
				          Statements: SimpleLinearDataAccessingStatement @1:3
				            Statements: [1]
				              [0] InsertStatement @1:3
				                Pattern: InsertGraphPattern @1:10
				                  Paths: [1]
				                    [0] InsertPathPattern @1:10
				                      Nodes: [1]
				                        [0] InsertNodePattern @1:10
			`,
		},
	})
	testProduction(t, (*parser).parseAmbientLinearDataModifyingStatementBody, []productionCase{
		{name: "two statements", src: "INSERT ()\nINSERT ()", want: `
			AmbientLinearDataModifyingStatementBody @1:1
			  Statements: SimpleLinearDataAccessingStatement @1:1
			    Statements: [2]
			      [0] InsertStatement @1:1
			        Pattern: InsertGraphPattern @1:8
			          Paths: [1]
			            [0] InsertPathPattern @1:8
			              Nodes: [1]
			                [0] InsertNodePattern @1:8
			      [1] InsertStatement @2:1
			        Pattern: InsertGraphPattern @2:8
			          Paths: [1]
			            [0] InsertPathPattern @2:8
			              Nodes: [1]
			                [0] InsertNodePattern @2:8
		`},
		{
			name: "finish", src: "INSERT () FINISH",
			want: `
				AmbientLinearDataModifyingStatementBody @1:1
				  Statements: SimpleLinearDataAccessingStatement @1:1
				    Statements: [1]
				      [0] InsertStatement @1:1
				        Pattern: InsertGraphPattern @1:8
				          Paths: [1]
				            [0] InsertPathPattern @1:8
				              Nodes: [1]
				                [0] InsertNodePattern @1:8
				  Result: FinishStatement @1:11
			`,
		},
		{
			name: "return", src: "INSERT () RETURN *",
			want: `
				AmbientLinearDataModifyingStatementBody @1:1
				  Statements: SimpleLinearDataAccessingStatement @1:1
				    Statements: [1]
				      [0] InsertStatement @1:1
				        Pattern: InsertGraphPattern @1:8
				          Paths: [1]
				            [0] InsertPathPattern @1:8
				              Nodes: [1]
				                [0] InsertNodePattern @1:8
				  Result: ReturnResultStatement @1:11
				    Return: ReturnStatement @1:11
				      Body: ReturnStatementBody @1:18
				        Asterisk: true
			`,
		},
		{name: "result alone", src: "FINISH", err: `1:1: syntax error: found "FINISH", expected <simple data-accessing statement>`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected <simple data-accessing statement>`},
	})
}

func TestParseSimpleLinearDataAccessingStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleLinearDataAccessingStatement, []productionCase{
		{name: "one", src: "INSERT ()", want: `
			SimpleLinearDataAccessingStatement @1:1
			  Statements: [1]
			    [0] InsertStatement @1:1
			      Pattern: InsertGraphPattern @1:8
			        Paths: [1]
			          [0] InsertPathPattern @1:8
			            Nodes: [1]
			              [0] InsertNodePattern @1:8
		`},
		{
			name: "query then insert", src: "MATCH () INSERT ()",
			want: `
				SimpleLinearDataAccessingStatement @1:1
				  Statements: [2]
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
				    [1] InsertStatement @1:10
				      Pattern: InsertGraphPattern @1:17
				        Paths: [1]
				          [0] InsertPathPattern @1:17
				            Nodes: [1]
				              [0] InsertNodePattern @1:17
			`,
		},
		{
			name: "insert then call", src: "INSERT () CALL p()",
			want: `
				SimpleLinearDataAccessingStatement @1:1
				  Statements: [2]
				    [0] InsertStatement @1:1
				      Pattern: InsertGraphPattern @1:8
				        Paths: [1]
				          [0] InsertPathPattern @1:8
				            Nodes: [1]
				              [0] InsertNodePattern @1:8
				    [1] CallDataModifyingProcedureStatement @1:11
				      Call: CallProcedureStatement @1:11
				        Call: NamedProcedureCall @1:16
				          Procedure: CatalogProcedureParentAndName @1:16
				            Name: Identifier @1:16
				              Name: "p"
				              Form: regular
			`,
		},
		{name: "stops at a result", src: "INSERT () FINISH", err: `1:11: syntax error: found "FINISH", expected end of input`},
		{name: "stops at NEXT", src: "INSERT () NEXT INSERT ()", err: `1:11: syntax error: found "NEXT", expected end of input`},
	})
}

func TestParseSimpleDataAccessingStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleDataAccessingStatement, []productionCase{
		{name: "insert", src: "INSERT ()", want: insertEmptyNode},
		{
			name: "call is data-modifying", src: "CALL p()",
			want: `
				CallDataModifyingProcedureStatement @1:1
				  Call: CallProcedureStatement @1:1
				    Call: NamedProcedureCall @1:6
				      Procedure: CatalogProcedureParentAndName @1:6
				        Name: Identifier @1:6
				          Name: "p"
				          Form: regular
			`,
		},
		{
			name: "optional call is data-modifying", src: "OPTIONAL CALL p()",
			want: `
				CallDataModifyingProcedureStatement @1:1
				  Call: CallProcedureStatement @1:1
				    Optional: true
				    Call: NamedProcedureCall @1:15
				      Procedure: CatalogProcedureParentAndName @1:15
				        Name: Identifier @1:15
				          Name: "p"
				          Form: regular
			`,
		},
		{
			name: "query", src: "MATCH ()",
			want: `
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
			`,
		},
		{
			name: "optional match is a query", src: "OPTIONAL MATCH ()",
			want: `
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
			`,
		},
		{name: "result", src: "RETURN 1", err: `1:1: syntax error: found "RETURN", expected <simple data-accessing statement>`},
	})
}

func TestParseSimpleDataModifyingStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleDataModifyingStatement, []productionCase{
		{name: "primitive", src: "INSERT ()", want: insertEmptyNode},
		{
			name: "call", src: "CALL p()",
			want: `
				CallDataModifyingProcedureStatement @1:1
				  Call: CallProcedureStatement @1:1
				    Call: NamedProcedureCall @1:6
				      Procedure: CatalogProcedureParentAndName @1:6
				        Name: Identifier @1:6
				          Name: "p"
				          Form: regular
			`,
		},
		{name: "query", src: "MATCH ()", err: `1:1: syntax error: found "MATCH", expected <simple data-modifying statement>`},
	})
	testProduction(t, (*parser).parsePrimitiveDataModifyingStatement, []productionCase{
		{name: "insert", src: "INSERT ()", want: insertEmptyNode},
		{name: "set", src: "SET n:L", want: `
			SetStatement @1:1
			  Items: SetItemList @1:5
			    Items: [1]
			      [0] SetLabelItem @1:5
			        Variable: BindingVariableReference @1:5
			          Variable: Identifier @1:5
			            Name: "n"
			            Form: regular
			        IsOrColon: IsOrColon @1:6
			        Label: Identifier @1:7
			          Name: "L"
			          Form: regular
		`},
		{name: "remove", src: "REMOVE n:L", want: `
			RemoveStatement @1:1
			  Items: RemoveItemList @1:8
			    Items: [1]
			      [0] RemoveLabelItem @1:8
			        Variable: BindingVariableReference @1:8
			          Variable: Identifier @1:8
			            Name: "n"
			            Form: regular
			        IsOrColon: IsOrColon @1:9
			        Label: Identifier @1:10
			          Name: "L"
			          Form: regular
		`},
		{name: "delete", src: "DELETE n", want: `
			DeleteStatement @1:1
			  Items: DeleteItemList @1:8
			    Items: [1]
			      [0] DeleteItem @1:8
			        Value: BindingVariableReference @1:8
			          Variable: Identifier @1:8
			            Name: "n"
			            Form: regular
		`},
		{name: "detach delete", src: "DETACH DELETE n", want: `
			DeleteStatement @1:1
			  Mode: DETACH
			  Items: DeleteItemList @1:15
			    Items: [1]
			      [0] DeleteItem @1:15
			        Value: BindingVariableReference @1:15
			          Variable: Identifier @1:15
			            Name: "n"
			            Form: regular
		`},
		{name: "nodetach delete", src: "NODETACH DELETE n", want: `
			DeleteStatement @1:1
			  Mode: NODETACH
			  Items: DeleteItemList @1:17
			    Items: [1]
			      [0] DeleteItem @1:17
			        Value: BindingVariableReference @1:17
			          Variable: Identifier @1:17
			            Name: "n"
			            Form: regular
		`},
		{name: "call", src: "CALL p()", err: `1:1: syntax error: found "CALL", expected INSERT, SET, REMOVE, DELETE, DETACH or NODETACH`},
	})
	testProduction(t, (*parser).parseCallDataModifyingProcedureStatement, []productionCase{
		{
			name: "call", src: "CALL p()",
			want: `
				CallDataModifyingProcedureStatement @1:1
				  Call: CallProcedureStatement @1:1
				    Call: NamedProcedureCall @1:6
				      Procedure: CatalogProcedureParentAndName @1:6
				        Name: Identifier @1:6
				          Name: "p"
				          Form: regular
			`,
		},
	})
}

func TestParseInsertStatement(t *testing.T) {
	testProduction(t, (*parser).parseInsertStatement, []productionCase{
		{name: "empty node", src: "INSERT ()", want: insertEmptyNode},
		{name: "every edge, two paths", src: "INSERT ()-[]->()<-[]-()~[]~(), ()", want: `
			InsertStatement @1:1
			  Pattern: InsertGraphPattern @1:8
			    Paths: [2]
			      [0] InsertPathPattern @1:8
			        Nodes: [4]
			          [0] InsertNodePattern @1:8
			          [1] InsertNodePattern @1:15
			          [2] InsertNodePattern @1:22
			          [3] InsertNodePattern @1:28
			        Edges: [3]
			          [0] InsertEdgePointingRight @1:10
			          [1] InsertEdgePointingLeft @1:17
			          [2] InsertEdgeUndirected @1:24
			      [1] InsertPathPattern @1:32
			        Nodes: [1]
			          [0] InsertNodePattern @1:32
		`},
		{name: "keyword in any case", src: "insert ()", want: insertEmptyNode},
		{
			name: "variables, labels and properties", src: "INSERT (a)-[e:R]->(b IS P&Q {k: v})",
			want: `
				InsertStatement @1:1
				  Pattern: InsertGraphPattern @1:8
				    Paths: [1]
				      [0] InsertPathPattern @1:8
				        Nodes: [2]
				          [0] InsertNodePattern @1:8
				            Filler: InsertElementPatternFiller @1:9
				              Variable: ElementVariableDeclaration @1:9
				                Variable: Identifier @1:9
				                  Name: "a"
				                  Form: regular
				          [1] InsertNodePattern @1:19
				            Filler: InsertElementPatternFiller @1:20
				              Variable: ElementVariableDeclaration @1:20
				                Variable: Identifier @1:20
				                  Name: "b"
				                  Form: regular
				              LabelsAndProperties: LabelAndPropertySetSpecification @1:22
				                IsOrColon: IsOrColon @1:22
				                  Keyword: true
				                Labels: LabelSetSpecification @1:25
				                  Names: [2]
				                    [0] Identifier @1:25
				                      Name: "P"
				                      Form: regular
				                    [1] Identifier @1:27
				                      Name: "Q"
				                      Form: regular
				                Properties: ElementPropertySpecification @1:29
				                  Pairs: PropertyKeyValuePairList @1:30
				                    Pairs: [1]
				                      [0] PropertyKeyValuePair @1:30
				                        Name: Identifier @1:30
				                          Name: "k"
				                          Form: regular
				                        Value: BindingVariableReference @1:33
				                          Variable: Identifier @1:33
				                            Name: "v"
				                            Form: regular
				        Edges: [1]
				          [0] InsertEdgePointingRight @1:11
				            Filler: InsertElementPatternFiller @1:13
				              Variable: ElementVariableDeclaration @1:13
				                Variable: Identifier @1:13
				                  Name: "e"
				                  Form: regular
				              LabelsAndProperties: LabelAndPropertySetSpecification @1:14
				                IsOrColon: IsOrColon @1:14
				                Labels: LabelSetSpecification @1:15
				                  Names: [1]
				                    [0] Identifier @1:15
				                      Name: "R"
				                      Form: regular
			`,
		},
		{name: "no pattern", src: "INSERT", err: `1:7: syntax error: found end of input, expected "("`},
		{name: "unclosed node", src: "INSERT (", err: `1:9: syntax error: found end of input, expected <insert element pattern filler> or ")"`},
		{name: "not a filler", src: "INSERT (1)", err: `1:9: syntax error: found "1", expected <insert element pattern filler> or ")"`},
		{name: "edge without brackets", src: "INSERT ()->()", err: `1:10: syntax error: found "->", expected end of input`},
		{name: "any-direction edge", src: "INSERT ()-[]-()", err: `1:12: syntax error: found "]-", expected <insert element pattern filler> or "]->"`},
		{name: "edge without a node", src: "INSERT ()-[]->", err: `1:15: syntax error: found end of input, expected "("`},
		{name: "trailing comma", src: "INSERT (),", err: `1:11: syntax error: found end of input, expected "("`},
		{name: "brackets given back", src: "INSERT ()-[]->(), ()<-[]-()", opts: []Option{MaxDepth(1)}, want: `
			InsertStatement @1:1
			  Pattern: InsertGraphPattern @1:8
			    Paths: [2]
			      [0] InsertPathPattern @1:8
			        Nodes: [2]
			          [0] InsertNodePattern @1:8
			          [1] InsertNodePattern @1:15
			        Edges: [1]
			          [0] InsertEdgePointingRight @1:10
			      [1] InsertPathPattern @1:19
			        Nodes: [2]
			          [0] InsertNodePattern @1:19
			          [1] InsertNodePattern @1:26
			        Edges: [1]
			          [0] InsertEdgePointingLeft @1:21
		`},
	})
}

func TestParseInsertGraphPattern(t *testing.T) {
	testProduction(t, (*parser).parseInsertGraphPattern, []productionCase{
		{name: "two paths", src: "(), ()", want: `
			InsertGraphPattern @1:1
			  Paths: [2]
			    [0] InsertPathPattern @1:1
			      Nodes: [1]
			        [0] InsertNodePattern @1:1
			    [1] InsertPathPattern @1:5
			      Nodes: [1]
			        [0] InsertNodePattern @1:5
		`},
	})
	testProduction(t, (*parser).parseInsertPathPatternList, []productionCase{
		{name: "one path", src: "()", want: `
			InsertGraphPattern @1:1
			  Paths: [1]
			    [0] InsertPathPattern @1:1
			      Nodes: [1]
			        [0] InsertNodePattern @1:1
		`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected "("`},
	})
	testProduction(t, (*parser).parseInsertPathPattern, []productionCase{
		{name: "edge", src: "()~[]~()", want: `
			InsertPathPattern @1:1
			  Nodes: [2]
			    [0] InsertNodePattern @1:1
			    [1] InsertNodePattern @1:7
			  Edges: [1]
			    [0] InsertEdgeUndirected @1:3
		`},
		{name: "stops at a comma", src: "(), ()", err: `1:3: syntax error: found ",", expected end of input`},
		{name: "starts with an edge", src: "-[]->()", err: `1:1: syntax error: found "-[", expected "("`},
	})
	testProduction(t, (*parser).parseInsertNodePattern, []productionCase{
		{name: "empty", src: "()", want: "InsertNodePattern @1:1\n"},
		{name: "variable", src: "(n)", want: `
			InsertNodePattern @1:1
			  Filler: InsertElementPatternFiller @1:2
			    Variable: ElementVariableDeclaration @1:2
			      Variable: Identifier @1:2
			        Name: "n"
			        Form: regular
		`},
		{name: "temp variable", src: "(TEMP n)", want: `
			InsertNodePattern @1:1
			  Filler: InsertElementPatternFiller @1:2
			    Variable: ElementVariableDeclaration @1:2
			      Temp: true
			      Variable: Identifier @1:7
			        Name: "n"
			        Form: regular
		`},
		{name: "two variables", src: "(n m)", err: `1:4: syntax error: found "m", expected ")"`},
		{name: "square", src: "[]", err: `1:1: syntax error: found "[", expected "("`},
	})
}

func TestParseInsertEdgePattern(t *testing.T) {
	testProduction(t, (*parser).parseInsertEdgePattern, []productionCase{
		{name: "left", src: "<-[]-", want: "InsertEdgePointingLeft @1:1\n"},
		{name: "right", src: "-[]->", want: "InsertEdgePointingRight @1:1\n"},
		{name: "undirected", src: "~[]~", want: "InsertEdgeUndirected @1:1\n"},
		{name: "not an edge", src: "()", err: `1:1: syntax error: found "(", expected "<-[", "-[" or "~["`},
	})
	testProduction(t, (*parser).parseInsertEdgePointingLeft, []productionCase{
		{name: "labelled", src: "<-[:R]-", want: `
			InsertEdgePointingLeft @1:1
			  Filler: InsertElementPatternFiller @1:4
			    LabelsAndProperties: LabelAndPropertySetSpecification @1:4
			      IsOrColon: IsOrColon @1:4
			      Labels: LabelSetSpecification @1:5
			        Names: [1]
			          [0] Identifier @1:5
			            Name: "R"
			            Form: regular
		`},
		{name: "wrong close", src: "<-[]->", err: `1:4: syntax error: found "]->", expected <insert element pattern filler> or "]-"`},
	})
	testProduction(t, (*parser).parseInsertEdgePointingRight, []productionCase{
		{name: "variable", src: "-[e]->", want: `
			InsertEdgePointingRight @1:1
			  Filler: InsertElementPatternFiller @1:3
			    Variable: ElementVariableDeclaration @1:3
			      Variable: Identifier @1:3
			        Name: "e"
			        Form: regular
		`},
		{name: "wrong close", src: "-[]~", err: `1:3: syntax error: found "]~", expected <insert element pattern filler> or "]->"`},
	})
	testProduction(t, (*parser).parseInsertEdgeUndirected, []productionCase{
		{name: "properties", src: "~[{k: v}]~", want: `
			InsertEdgeUndirected @1:1
			  Filler: InsertElementPatternFiller @1:3
			    LabelsAndProperties: LabelAndPropertySetSpecification @1:3
			      Properties: ElementPropertySpecification @1:3
			        Pairs: PropertyKeyValuePairList @1:4
			          Pairs: [1]
			            [0] PropertyKeyValuePair @1:4
			              Name: Identifier @1:4
			                Name: "k"
			                Form: regular
			              Value: BindingVariableReference @1:7
			                Variable: Identifier @1:7
			                  Name: "v"
			                  Form: regular
		`},
		{name: "unclosed", src: "~[", err: `1:3: syntax error: found end of input, expected <insert element pattern filler> or "]~"`},
	})
}

func TestParseInsertElementPatternFiller(t *testing.T) {
	testProduction(t, (*parser).parseInsertElementPatternFiller, []productionCase{
		{
			name: "variable", src: "n",
			want: `
				InsertElementPatternFiller @1:1
				  Variable: ElementVariableDeclaration @1:1
				    Variable: Identifier @1:1
				      Name: "n"
				      Form: regular
			`,
		},
		{
			name: "labels", src: "IS L",
			want: `
				InsertElementPatternFiller @1:1
				  LabelsAndProperties: LabelAndPropertySetSpecification @1:1
				    IsOrColon: IsOrColon @1:1
				      Keyword: true
				    Labels: LabelSetSpecification @1:4
				      Names: [1]
				        [0] Identifier @1:4
				          Name: "L"
				          Form: regular
			`,
		},
		{
			name: "variable and labels", src: "n:L",
			want: `
				InsertElementPatternFiller @1:1
				  Variable: ElementVariableDeclaration @1:1
				    Variable: Identifier @1:1
				      Name: "n"
				      Form: regular
				  LabelsAndProperties: LabelAndPropertySetSpecification @1:2
				    IsOrColon: IsOrColon @1:2
				    Labels: LabelSetSpecification @1:3
				      Names: [1]
				        [0] Identifier @1:3
				          Name: "L"
				          Form: regular
			`,
		},
		{name: "neither", src: ")", err: `1:1: syntax error: found ")", expected <element variable declaration> or <label and property set specification>`},
	})
	testProduction(t, (*parser).parseLabelAndPropertySetSpecification, []productionCase{
		{
			name: "labels", src: ":L&M",
			want: `
				LabelAndPropertySetSpecification @1:1
				  IsOrColon: IsOrColon @1:1
				  Labels: LabelSetSpecification @1:2
				    Names: [2]
				      [0] Identifier @1:2
				        Name: "L"
				        Form: regular
				      [1] Identifier @1:4
				        Name: "M"
				        Form: regular
			`,
		},
		{
			name: "labels and properties", src: "IS L {k: v}",
			want: `
				LabelAndPropertySetSpecification @1:1
				  IsOrColon: IsOrColon @1:1
				    Keyword: true
				  Labels: LabelSetSpecification @1:4
				    Names: [1]
				      [0] Identifier @1:4
				        Name: "L"
				        Form: regular
				  Properties: ElementPropertySpecification @1:6
				    Pairs: PropertyKeyValuePairList @1:7
				      Pairs: [1]
				        [0] PropertyKeyValuePair @1:7
				          Name: Identifier @1:7
				            Name: "k"
				            Form: regular
				          Value: BindingVariableReference @1:10
				            Variable: Identifier @1:10
				              Name: "v"
				              Form: regular
			`,
		},
		{
			name: "properties", src: "{k: v}",
			want: `
				LabelAndPropertySetSpecification @1:1
				  Properties: ElementPropertySpecification @1:1
				    Pairs: PropertyKeyValuePairList @1:2
				      Pairs: [1]
				        [0] PropertyKeyValuePair @1:2
				          Name: Identifier @1:2
				            Name: "k"
				            Form: regular
				          Value: BindingVariableReference @1:5
				            Variable: Identifier @1:5
				              Name: "v"
				              Form: regular
			`,
		},
		{name: "neither", src: "n", err: `1:1: syntax error: found "n", expected IS, ":" or "{"`},
	})
}

func TestParseSetStatement(t *testing.T) {
	testProduction(t, (*parser).parseSetStatement, []productionCase{
		{
			name: "property", src: "SET n.p = v",
			want: `
				SetStatement @1:1
				  Items: SetItemList @1:5
				    Items: [1]
				      [0] SetPropertyItem @1:5
				        Variable: BindingVariableReference @1:5
				          Variable: Identifier @1:5
				            Name: "n"
				            Form: regular
				        Property: Identifier @1:7
				          Name: "p"
				          Form: regular
				        Value: BindingVariableReference @1:11
				          Variable: Identifier @1:11
				            Name: "v"
				            Form: regular
			`,
		},
		{
			name: "all properties, empty", src: "SET n = {}",
			want: `
				SetStatement @1:1
				  Items: SetItemList @1:5
				    Items: [1]
				      [0] SetAllPropertiesItem @1:5
				        Variable: BindingVariableReference @1:5
				          Variable: Identifier @1:5
				            Name: "n"
				            Form: regular
			`,
		},
		{
			name: "label, two items", src: "SET n:L, m IS K",
			want: `
				SetStatement @1:1
				  Items: SetItemList @1:5
				    Items: [2]
				      [0] SetLabelItem @1:5
				        Variable: BindingVariableReference @1:5
				          Variable: Identifier @1:5
				            Name: "n"
				            Form: regular
				        IsOrColon: IsOrColon @1:6
				        Label: Identifier @1:7
				          Name: "L"
				          Form: regular
				      [1] SetLabelItem @1:10
				        Variable: BindingVariableReference @1:10
				          Variable: Identifier @1:10
				            Name: "m"
				            Form: regular
				        IsOrColon: IsOrColon @1:12
				          Keyword: true
				        Label: Identifier @1:15
				          Name: "K"
				          Form: regular
			`,
		},
		{name: "no item", src: "SET", err: "1:4: syntax error: found end of input, expected <binding variable>"},
		{
			name: "not an item", src: "SET n + 1",
			err: `1:7: syntax error: found "+", expected ".", "=", IS or ":"`,
		},
	})
	testProduction(t, (*parser).parseSetItemList, []productionCase{
		{
			name: "two", src: "n.p = v, m = {}",
			want: `
				SetItemList @1:1
				  Items: [2]
				    [0] SetPropertyItem @1:1
				      Variable: BindingVariableReference @1:1
				        Variable: Identifier @1:1
				          Name: "n"
				          Form: regular
				      Property: Identifier @1:3
				        Name: "p"
				        Form: regular
				      Value: BindingVariableReference @1:7
				        Variable: Identifier @1:7
				          Name: "v"
				          Form: regular
				    [1] SetAllPropertiesItem @1:10
				      Variable: BindingVariableReference @1:10
				        Variable: Identifier @1:10
				          Name: "m"
				          Form: regular
			`,
		},
		{name: "trailing comma", src: "n = {},", err: "1:8: syntax error: found end of input, expected <binding variable>"},
	})
	testProduction(t, (*parser).parseSetItem, []productionCase{
		{name: "property", src: "n.p = v", want: `
			SetPropertyItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
			  Property: Identifier @1:3
			    Name: "p"
			    Form: regular
			  Value: BindingVariableReference @1:7
			    Variable: Identifier @1:7
			      Name: "v"
			      Form: regular
		`},
		{name: "all properties", src: "n = {}", want: `
			SetAllPropertiesItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
		`},
		{name: "label", src: "n IS L", want: `
			SetLabelItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
			  IsOrColon: IsOrColon @1:3
			    Keyword: true
			  Label: Identifier @1:6
			    Name: "L"
			    Form: regular
		`},
	})
	testProduction(t, (*parser).parseSetPropertyItem, []productionCase{
		{name: "property", src: "n.p = v", want: `
			SetPropertyItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
			  Property: Identifier @1:3
			    Name: "p"
			    Form: regular
			  Value: BindingVariableReference @1:7
			    Variable: Identifier @1:7
			      Name: "v"
			      Form: regular
		`},
		{name: "no period", src: "n = v", err: `1:3: syntax error: found "=", expected "."`},
		{name: "no equals", src: "n.p v", err: `1:5: syntax error: found "v", expected "="`},
		{name: "reserved property name", src: "n.SET = v", err: `1:3: syntax error: found "SET", expected <property name>`},
	})
	testProduction(t, (*parser).parseSetAllPropertiesItem, []productionCase{
		{name: "empty", src: "n = {}", want: `
			SetAllPropertiesItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
		`},
		{
			name: "pairs", src: "n = {k: v}",
			want: `
				SetAllPropertiesItem @1:1
				  Variable: BindingVariableReference @1:1
				    Variable: Identifier @1:1
				      Name: "n"
				      Form: regular
				  Properties: PropertyKeyValuePairList @1:6
				    Pairs: [1]
				      [0] PropertyKeyValuePair @1:6
				        Name: Identifier @1:6
				          Name: "k"
				          Form: regular
				        Value: BindingVariableReference @1:9
				          Variable: Identifier @1:9
				            Name: "v"
				            Form: regular
			`,
		},
		{name: "unclosed", src: "n = {", err: "1:6: syntax error: found end of input, expected <property name>"},
		{name: "no braces", src: "n = v", err: `1:5: syntax error: found "v", expected "{"`},
		{name: "one level deep", src: "n = {}", opts: []Option{MaxDepth(1)}, want: `
			SetAllPropertiesItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
		`},
	})
	testProduction(t, (*parser).parseSetLabelItem, []productionCase{
		{name: "IS", src: "n IS L", want: `
			SetLabelItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
			  IsOrColon: IsOrColon @1:3
			    Keyword: true
			  Label: Identifier @1:6
			    Name: "L"
			    Form: regular
		`},
		{name: "not a label", src: "n.p", err: `1:2: syntax error: found ".", expected IS or ":"`},
	})
}

func TestParseRemoveStatement(t *testing.T) {
	testProduction(t, (*parser).parseRemoveStatement, []productionCase{
		{
			name: "property and label", src: "REMOVE n.p, n:L",
			want: `
				RemoveStatement @1:1
				  Items: RemoveItemList @1:8
				    Items: [2]
				      [0] RemovePropertyItem @1:8
				        Variable: BindingVariableReference @1:8
				          Variable: Identifier @1:8
				            Name: "n"
				            Form: regular
				        Property: Identifier @1:10
				          Name: "p"
				          Form: regular
				      [1] RemoveLabelItem @1:13
				        Variable: BindingVariableReference @1:13
				          Variable: Identifier @1:13
				            Name: "n"
				            Form: regular
				        IsOrColon: IsOrColon @1:14
				        Label: Identifier @1:15
				          Name: "L"
				          Form: regular
			`,
		},
		{name: "no item", src: "REMOVE", err: "1:7: syntax error: found end of input, expected <binding variable>"},
	})
	testProduction(t, (*parser).parseRemoveItemList, []productionCase{
		{name: "one", src: "n.p", want: `
			RemoveItemList @1:1
			  Items: [1]
			    [0] RemovePropertyItem @1:1
			      Variable: BindingVariableReference @1:1
			        Variable: Identifier @1:1
			          Name: "n"
			          Form: regular
			      Property: Identifier @1:3
			        Name: "p"
			        Form: regular
		`},
	})
	testProduction(t, (*parser).parseRemoveItem, []productionCase{
		{name: "property", src: "n.p", want: `
			RemovePropertyItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
			  Property: Identifier @1:3
			    Name: "p"
			    Form: regular
		`},
		{name: "label", src: "n IS L", want: `
			RemoveLabelItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
			  IsOrColon: IsOrColon @1:3
			    Keyword: true
			  Label: Identifier @1:6
			    Name: "L"
			    Form: regular
		`},
		{name: "neither", src: "n = 1", err: `1:3: syntax error: found "=", expected ".", IS or ":"`},
	})
	testProduction(t, (*parser).parseRemovePropertyItem, []productionCase{
		{name: "property", src: "n.p", want: `
			RemovePropertyItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
			  Property: Identifier @1:3
			    Name: "p"
			    Form: regular
		`},
		{name: "no name", src: "n.", err: "1:3: syntax error: found end of input, expected <property name>"},
	})
	testProduction(t, (*parser).parseRemoveLabelItem, []productionCase{
		{name: "colon", src: "n:L", want: `
			RemoveLabelItem @1:1
			  Variable: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "n"
			      Form: regular
			  IsOrColon: IsOrColon @1:2
			  Label: Identifier @1:3
			    Name: "L"
			    Form: regular
		`},
		{name: "not a label", src: "n.p", err: `1:2: syntax error: found ".", expected IS or ":"`},
	})
}

func TestParseDeleteStatement(t *testing.T) {
	testProduction(t, (*parser).parseDeleteStatement, []productionCase{
		{
			name: "detach, two items", src: "DETACH DELETE x, y",
			want: `
				DeleteStatement @1:1
				  Mode: DETACH
				  Items: DeleteItemList @1:15
				    Items: [2]
				      [0] DeleteItem @1:15
				        Value: BindingVariableReference @1:15
				          Variable: Identifier @1:15
				            Name: "x"
				            Form: regular
				      [1] DeleteItem @1:18
				        Value: BindingVariableReference @1:18
				          Variable: Identifier @1:18
				            Name: "y"
				            Form: regular
			`,
		},
		{
			name: "plain", src: "delete x",
			want: `
				DeleteStatement @1:1
				  Items: DeleteItemList @1:8
				    Items: [1]
				      [0] DeleteItem @1:8
				        Value: BindingVariableReference @1:8
				          Variable: Identifier @1:8
				            Name: "x"
				            Form: regular
			`,
		},
		{name: "DETACH alone", src: "DETACH x", err: `1:8: syntax error: found "x", expected DELETE`},
		{name: "both", src: "DETACH NODETACH DELETE x", err: `1:8: syntax error: found "NODETACH", expected DELETE`},
	})
	testProduction(t, (*parser).parseDeleteItemList, []productionCase{
		{name: "one", src: "x", want: `
			DeleteItemList @1:1
			  Items: [1]
			    [0] DeleteItem @1:1
			      Value: BindingVariableReference @1:1
			        Variable: Identifier @1:1
			          Name: "x"
			          Form: regular
		`},
	})
	testProduction(t, (*parser).parseDeleteItem, []productionCase{
		{name: "one", src: "x", want: `
			DeleteItem @1:1
			  Value: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "x"
			      Form: regular
		`},
	})
}

// TestProgramReachesDML parses data-modifying statements through ParseProgram,
// which hands them to this area by their first keyword (area PROC's
// statementStart).
func TestProgramReachesDML(t *testing.T) {
	prog, err := ParseProgram([]byte("INSERT ()-[]->() NEXT INSERT ()"))
	mustNoError(t, err)
	mustEqual(t, 3, strings.Count(ast.Dump(prog), "InsertNodePattern"))
}
