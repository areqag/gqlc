package parser

import "testing"

// Area VEXP's tests, and its registration with the ISO production gate
// (gate_test.go). Area VEXP owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.
//
// Most rows use this area's own primaries, $name and SESSION_USER, rather than
// area AGGL's variables or area LIT's literals.

func init() {
	registerArea(gateArea{name: "VEXP", bead: "gqlc-ie2fj.6.10", files: []string{"vexp.go"}, absentRatchet: 0})
}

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
			BinaryExpression @1:1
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
		{
			name: "PROPERTY GRAPH", src: "PROPERTY GRAPH CURRENT_GRAPH",
			want: `
				GraphReferenceValueExpression @1:1
				  Property: true
				  Graph: CurrentGraph @1:16
			`,
		},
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
		{name: "graph reference added to", src: "$a + GRAPH g", err: `1:12: syntax error: found "g", expected end of input`},
		{name: "graph reference negated", src: "NOT GRAPH g", err: `1:12: syntax error: found end of input`},
		{
			name: "graph catalog path", src: "GRAPH /g",
			want: `
				GraphReferenceValueExpression @1:1
				  Graph: CatalogGraphParentAndName @1:7
				    Parent: SchemaObjectParentReference @1:7
				      Schema: RootSchemaReference @1:7
				    Name: Identifier @1:8
				      Name: "g"
				      Form: regular
			`,
		},
		// GRAPH / x is the keyword and a catalog path, not a division
		// (referenceOperandAt); GRAPH / $x is a division.
		{
			name: "graph slash name", src: "graph / x",
			want: `
				GraphReferenceValueExpression @1:1
				  Graph: CatalogGraphParentAndName @1:7
				    Parent: SchemaObjectParentReference @1:7
				      Schema: RootSchemaReference @1:7
				    Name: Identifier @1:9
				      Name: "x"
				      Form: regular
			`,
		},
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
		{
			name: "BINDING TABLE query", src: "BINDING TABLE {MATCH (n) RETURN n}",
			want: `
				BindingTableReferenceValueExpression @1:1
				  Binding: true
				  Table: NestedQuerySpecification @1:15
				    Query: QuerySpecification @1:16
				      Body: ProcedureBody @1:16
				        Statements: StatementBlock @1:16
				          First: CompositeQueryStatement @1:16
				            Expression: CompositeQueryExpression @1:16
				              Primary: AmbientLinearQueryAndPrimitiveResult @1:16
				                Statement: SimpleLinearQueryStatement @1:16
				                  Statements: [1]
				                    [0] SimpleMatchStatement @1:16
				                      Pattern: GraphPatternBindingTable @1:22
				                        Pattern: GraphPattern @1:22
				                          Paths: PathPatternList @1:22
				                            Patterns: [1]
				                              [0] PathPattern @1:22
				                                Expression: PathTerm @1:22
				                                  Factors: [1]
				                                    [0] PathFactor @1:22
				                                      Primary: NodePattern @1:22
				                                        Filler: ElementPatternFiller @1:23
				                                          Variable: ElementVariableDeclaration @1:23
				                                            Variable: Identifier @1:23
				                                              Name: "n"
				                                              Form: regular
				                Result: ReturnResultStatement @1:26
				                  Return: ReturnStatement @1:26
				                    Body: ReturnStatementBody @1:33
				                      Items: ReturnItemList @1:33
				                        Items: [1]
				                          [0] ReturnItem @1:33
				                            Value: BindingVariableReference @1:33
				                              Variable: Identifier @1:33
				                                Name: "n"
				                                Form: regular
			`,
		},
		// Each token that makes GRAPH or TABLE the keyword
		// (referenceOperandAt). Read as a variable instead, each row would
		// fail at the token after GRAPH or TABLE, or dump no reference value
		// expression.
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
		{name: "GRAPH VALUE", src: "GRAPH VALUE {RETURN 1}", want: `
			GraphReferenceValueExpression @1:1
			  Graph: ValueQueryExpression @1:7
			    Query: NestedQuerySpecification @1:13
			      Query: QuerySpecification @1:14
			        Body: ProcedureBody @1:14
			          Statements: StatementBlock @1:14
			            First: CompositeQueryStatement @1:14
			              Expression: CompositeQueryExpression @1:14
			                Primary: AmbientLinearQueryAndPrimitiveResult @1:14
			                  Result: ReturnResultStatement @1:14
			                    Return: ReturnStatement @1:14
			                      Body: ReturnStatementBody @1:21
			                        Items: ReturnItemList @1:21
			                          Items: [1]
			                            [0] ReturnItem @1:21
			                              Value: ExactNumericLiteral @1:21
			                                NumberParts: NumberParts
			                                  Text: "1"
			                                  Base: 10
			                                  Mantissa: "1"
		`},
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
		{name: "GRAPH ./", src: "GRAPH ./g", want: `
			GraphReferenceValueExpression @1:1
			  Graph: CatalogGraphParentAndName @1:7
			    Parent: SchemaObjectParentReference @1:7
			      Schema: PredefinedSchemaReference @1:7
			        Schema: .
			      Solidus: true
			    Name: Identifier @1:9
			      Name: "g"
			      Form: regular
		`},
		{name: "GRAPH substituted parameter", src: "GRAPH $$g", want: `
			GraphReferenceValueExpression @1:1
			  Graph: ReferenceParameterSpecification @1:7
			    Parameter: SubstitutedParameterReference @1:7
			      Name: Identifier @1:9
			        Name: "g"
			        Form: extended
		`},
		{name: "GRAPH delimited", src: `GRAPH "g"`, want: `
			GraphReferenceValueExpression @1:1
			  Graph: CatalogGraphParentAndName @1:7
			    Name: Identifier @1:7
			      Name: "g"
			      Form: double-quoted
		`},
		{name: "GRAPH / delimited", src: `GRAPH /"g"`, want: `
			GraphReferenceValueExpression @1:1
			  Graph: CatalogGraphParentAndName @1:7
			    Parent: SchemaObjectParentReference @1:7
			      Schema: RootSchemaReference @1:7
			    Name: Identifier @1:8
			      Name: "g"
			      Form: double-quoted
		`},
		{name: "GRAPH parenthesized", src: "GRAPH ($g)", want: `
			GraphReferenceValueExpression @1:1
			  Graph: ParenthesizedObjectExpression @1:7
			    Expression: DynamicParameterSpecification @1:8
			      Reference: GeneralParameterReference @1:8
			        Name: Identifier @1:9
			          Name: "g"
			          Form: extended
		`},
		{name: "TABLE ELEMENT_ID", src: "TABLE ELEMENT_ID(n)", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: ElementIDFunction @1:7
			    Variable: ElementVariableReference @1:18
			      Reference: BindingVariableReference @1:18
			        Variable: Identifier @1:18
			          Name: "n"
			          Form: regular
		`},
		{name: "GRAPH COUNT", src: "GRAPH COUNT(*)", want: `
			GraphReferenceValueExpression @1:1
			  Graph: CountAll @1:7
		`},
		{name: "GRAPH list", src: "GRAPH [1]", want: `
			GraphReferenceValueExpression @1:1
			  Graph: ListValueConstructor @1:7
			    ByEnumeration: ListValueConstructorByEnumeration @1:7
			      Elements: ListElementList @1:8
			        Elements: [1]
			          [0] ExactNumericLiteral @1:8
			            NumberParts: NumberParts
			              Text: "1"
			              Base: 10
			              Mantissa: "1"
		`},
		{name: "GRAPH LIST", src: "GRAPH LIST [1]", want: `
			GraphReferenceValueExpression @1:1
			  Graph: ListValueConstructor @1:7
			    ByEnumeration: ListValueConstructorByEnumeration @1:7
			      TypeName: ListValueTypeName @1:7
			        Synonym: ListValueTypeNameSynonym @1:7
			          Keyword: "LIST"
			      Elements: ListElementList @1:13
			        Elements: [1]
			          [0] ExactNumericLiteral @1:13
			            NumberParts: NumberParts
			              Text: "1"
			              Base: 10
			              Mantissa: "1"
		`},
		{name: "GRAPH record", src: "GRAPH {a: 1}", want: `
			GraphReferenceValueExpression @1:1
			  Graph: RecordConstructor @1:7
			    Fields: FieldsSpecification @1:7
			      Fields: FieldList @1:8
			        Fields: [1]
			          [0] Field @1:8
			            Name: Identifier @1:8
			              Name: "a"
			              Form: regular
			            Value: ExactNumericLiteral @1:11
			              NumberParts: NumberParts
			                Text: "1"
			                Base: 10
			                Mantissa: "1"
		`},
		{name: "GRAPH PATH", src: "GRAPH PATH [n]", want: `
			GraphReferenceValueExpression @1:1
			  Graph: PathValueConstructor @1:7
			    ByEnumeration: PathValueConstructorByEnumeration @1:7
			      Elements: PathElementList @1:13
			        Start: BindingVariableReference @1:13
			          Variable: Identifier @1:13
			            Name: "n"
			            Form: regular
		`},
		{name: "TABLE string", src: "TABLE 'x'", want: `
			BindingTableReferenceValueExpression @1:1
			  Table: CharacterStringLiteral @1:7
			    Value: "x"
			    Quote: single-quoted
		`},
		{name: "GRAPH integer", src: "GRAPH 1", want: `
			GraphReferenceValueExpression @1:1
			  Graph: ExactNumericLiteral @1:7
			    NumberParts: NumberParts
			      Text: "1"
			      Base: 10
			      Mantissa: "1"
		`},
		{name: "GRAPH TRUE", src: "GRAPH TRUE", want: `
			GraphReferenceValueExpression @1:1
			  Graph: BooleanLiteral @1:7
			    Value: "TRUE"
		`},
		{name: "GRAPH DATE", src: "GRAPH DATE '2024-01-01'", want: `
			GraphReferenceValueExpression @1:1
			  Graph: DateLiteral @1:7
			    String: DateString @1:12
			      Literal: CharacterStringLiteral @1:12
			        Value: "2024-01-01"
			        Quote: single-quoted
		`},
		// LET may open the next statement after a value expression, so GRAPH
		// LET is a variable named graph (referenceOperandKeywords).
		{name: "graph LET", src: "graph LET x = 1 IN x END", err: `1:7: syntax error: found "LET", expected end of input`},
		// GRAPH and TABLE are non-reserved, so variables may be named so.
		{name: "variable graph", src: "graph.x", want: `
			PropertyReference @1:1
			  Source: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "graph"
			      Form: regular
			  Name: Identifier @1:7
			    Name: "x"
			    Form: regular
		`},
		{name: "variable graph divided", src: "graph / $x", want: `
			BinaryExpression @1:1
			  Operator: "/"
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "graph"
			      Form: regular
			  Right: DynamicParameterSpecification @1:9
			    Reference: GeneralParameterReference @1:9
			      Name: Identifier @1:10
			        Name: "x"
			        Form: extended
		`},
		{name: "variable table compared", src: "table = $x", want: `
			BinaryExpression @1:1
			  Operator: "="
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "table"
			      Form: regular
			  Right: DynamicParameterSpecification @1:9
			    Reference: GeneralParameterReference @1:9
			      Name: Identifier @1:10
			        Name: "x"
			        Form: extended
		`},
		// The alternatives areas AGGL and LIT own, reached through this
		// area's dispatch.
		{name: "variable", src: "a", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "a"
			    Form: regular
		`},
		{name: "integer", src: "1", want: `
			ExactNumericLiteral @1:1
			  NumberParts: NumberParts
			    Text: "1"
			    Base: 10
			    Mantissa: "1"
		`},
		{name: "NULL", src: "NULL", want: `NullLiteral @1:1`},
		{name: "string", src: "'s' || $a", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: CharacterStringLiteral @1:1
			    Value: "s"
			    Quote: single-quoted
			  Right: DynamicParameterSpecification @1:8
			    Reference: GeneralParameterReference @1:8
			      Name: Identifier @1:9
			        Name: "a"
			        Form: extended
		`},
		{name: "LET", src: "LET x = 1 IN x END", want: `
			LetValueExpression @1:1
			  Definitions: LetVariableDefinitionList @1:5
			    Definitions: [1]
			      [0] LetValueAssignment @1:5
			        Variable: Identifier @1:5
			          Name: "x"
			          Form: regular
			        Value: ExactNumericLiteral @1:9
			          NumberParts: NumberParts
			            Text: "1"
			            Base: 10
			            Mantissa: "1"
			  Expression: BindingVariableReference @1:14
			    Variable: Identifier @1:14
			      Name: "x"
			      Form: regular
		`},
		{name: "searched CASE too deep", src: "(CASE WHEN $a THEN $b END)", opts: []Option{MaxDepth(1)}, err: `1:2: syntax error: brackets nested too deep: found "CASE"`},
		{name: "UNKNOWN", src: "UNKNOWN", want: `
			BooleanLiteral @1:1
			  Value: "UNKNOWN"
		`},
		{name: "LET too deep", src: "(LET x = 1 IN $a END)", opts: []Option{MaxDepth(1)}, err: `1:2: syntax error: brackets nested too deep: found "LET"`},
		{name: "VALUE", src: "VALUE {RETURN 1}", want: `
			ValueQueryExpression @1:1
			  Query: NestedQuerySpecification @1:7
			    Query: QuerySpecification @1:8
			      Body: ProcedureBody @1:8
			        Statements: StatementBlock @1:8
			          First: CompositeQueryStatement @1:8
			            Expression: CompositeQueryExpression @1:8
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:8
			                Result: ReturnResultStatement @1:8
			                  Return: ReturnStatement @1:8
			                    Body: ReturnStatementBody @1:15
			                      Items: ReturnItemList @1:15
			                        Items: [1]
			                          [0] ReturnItem @1:15
			                            Value: ExactNumericLiteral @1:15
			                              NumberParts: NumberParts
			                                Text: "1"
			                                Base: 10
			                                Mantissa: "1"
		`},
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
		{
			name: "keyword", src: "GRAPH HOME_GRAPH",
			want: `
				GraphReferenceValueExpression @1:1
				  Graph: HomeGraph @1:7
			`,
		},
		{name: "primary", src: "($g)", want: `
			DynamicParameterSpecification @1:2
			  Reference: GeneralParameterReference @1:2
			    Name: Identifier @1:3
			      Name: "g"
			      Form: extended
		`},
		{name: "PROPERTY alone", src: "PROPERTY g", err: `1:10: syntax error: found "g", expected end of input`},
		{name: "table keyword", src: "TABLE t", err: `1:7: syntax error: found "t", expected end of input`},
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
		{name: "graph keyword", src: "GRAPH g", err: `1:7: syntax error: found "g", expected end of input`},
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
		{name: "variable", src: "n", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "n"
			    Form: regular
		`},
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
		{name: "graph reference", src: "GRAPH g", err: `1:7: syntax error: found "g", expected end of input`},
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
		{name: "variable", src: "x", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "x"
			    Form: regular
		`},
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
		{name: "variable", src: "x", err: `1:1: syntax error: found "x", expected <non-parenthesized value expression primary special case>`},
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
		{name: "literal", src: "-1", want: `
			SignedNumericLiteral @1:1
			  Sign: Sign @1:1
			    Minus: true
			  Number: ExactNumericLiteral @1:2
			    NumberParts: NumberParts
			      Text: "1"
			      Base: 10
			      Mantissa: "1"
		`},
	})
}

func TestParseUnsignedValueSpecification(t *testing.T) {
	testProduction(t, (*parser).parseUnsignedValueSpecification, []productionCase{
		{name: "SESSION_USER", src: "SESSION_USER", want: `
			SessionUser @1:1
		`},
		{name: "literal", src: "1", want: `
			ExactNumericLiteral @1:1
			  NumberParts: NumberParts
			    Text: "1"
			    Base: 10
			    Mantissa: "1"
		`},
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
		{name: "let", src: "LET x = $a IN x END", want: `
			LetValueExpression @1:1
			  Definitions: LetVariableDefinitionList @1:5
			    Definitions: [1]
			      [0] LetValueAssignment @1:5
			        Variable: Identifier @1:5
			          Name: "x"
			          Form: regular
			        Value: DynamicParameterSpecification @1:9
			          Reference: GeneralParameterReference @1:9
			            Name: Identifier @1:10
			              Name: "a"
			              Form: extended
			  Expression: BindingVariableReference @1:15
			    Variable: Identifier @1:15
			      Name: "x"
			      Form: regular
		`},
		{name: "not LET", src: "$a", err: `1:1: syntax error: found "$a", expected LET`},
	})
}

func TestParseValueQueryExpression(t *testing.T) {
	testProduction(t, (*parser).parseValueQueryExpression, []productionCase{
		{name: "value", src: "VALUE {RETURN $a}", want: `
			ValueQueryExpression @1:1
			  Query: NestedQuerySpecification @1:7
			    Query: QuerySpecification @1:8
			      Body: ProcedureBody @1:8
			        Statements: StatementBlock @1:8
			          First: CompositeQueryStatement @1:8
			            Expression: CompositeQueryExpression @1:8
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:8
			                Result: ReturnResultStatement @1:8
			                  Return: ReturnStatement @1:8
			                    Body: ReturnStatementBody @1:15
			                      Items: ReturnItemList @1:15
			                        Items: [1]
			                          [0] ReturnItem @1:15
			                            Value: DynamicParameterSpecification @1:15
			                              Reference: GeneralParameterReference @1:15
			                                Name: Identifier @1:16
			                                  Name: "a"
			                                  Form: extended
		`},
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
		{name: "searched", src: "CASE WHEN $a THEN $b END", want: `
			SearchedCase @1:1
			  Whens: [1]
			    [0] SearchedWhenClause @1:6
			      Condition: DynamicParameterSpecification @1:11
			        Reference: GeneralParameterReference @1:11
			          Name: Identifier @1:12
			            Name: "a"
			            Form: extended
			      Result: DynamicParameterSpecification @1:19
			        Reference: GeneralParameterReference @1:19
			          Name: Identifier @1:20
			            Name: "b"
			            Form: extended
		`},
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
		{name: "searched", src: "CASE WHEN $a THEN $b ELSE $c END", want: `
			SearchedCase @1:1
			  Whens: [1]
			    [0] SearchedWhenClause @1:6
			      Condition: DynamicParameterSpecification @1:11
			        Reference: GeneralParameterReference @1:11
			          Name: Identifier @1:12
			            Name: "a"
			            Form: extended
			      Result: DynamicParameterSpecification @1:19
			        Reference: GeneralParameterReference @1:19
			          Name: Identifier @1:20
			            Name: "b"
			            Form: extended
			  Else: ElseClause @1:22
			    Result: DynamicParameterSpecification @1:27
			      Reference: GeneralParameterReference @1:27
			        Name: Identifier @1:28
			          Name: "c"
			          Form: extended
		`},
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
		{name: "variable operand", src: "CASE x WHEN $a THEN $b END", want: `
			SimpleCase @1:1
			  Operand: BindingVariableReference @1:6
			    Variable: Identifier @1:6
			      Name: "x"
			      Form: regular
			  Whens: [1]
			    [0] SimpleWhenClause @1:8
			      Operands: WhenOperandList @1:13
			        Operands: [1]
			          [0] PrimaryWhenOperand @1:13
			            Primary: DynamicParameterSpecification @1:13
			              Reference: GeneralParameterReference @1:13
			                Name: Identifier @1:14
			                  Name: "a"
			                  Form: extended
			      Result: DynamicParameterSpecification @1:21
			        Reference: GeneralParameterReference @1:21
			          Name: Identifier @1:22
			            Name: "b"
			            Form: extended
		`},
		{name: "comparison when", src: "CASE $a WHEN > $b THEN $c END", want: `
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
			          [0] ComparisonPredicatePart2 @1:14
			            Op: CompOp @1:14
			              Operator: ">"
			            Right: DynamicParameterSpecification @1:16
			              Reference: GeneralParameterReference @1:16
			                Name: Identifier @1:17
			                  Name: "b"
			                  Form: extended
			      Result: DynamicParameterSpecification @1:24
			        Reference: GeneralParameterReference @1:24
			          Name: Identifier @1:25
			            Name: "c"
			            Form: extended
		`},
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
		{name: "searched", src: "CASE WHEN $a = $b THEN $c END", want: `
			SearchedCase @1:1
			  Whens: [1]
			    [0] SearchedWhenClause @1:6
			      Condition: BinaryExpression @1:11
			        Operator: "="
			        Left: DynamicParameterSpecification @1:11
			          Reference: GeneralParameterReference @1:11
			            Name: Identifier @1:12
			              Name: "a"
			              Form: extended
			        Right: DynamicParameterSpecification @1:16
			          Reference: GeneralParameterReference @1:16
			            Name: Identifier @1:17
			              Name: "b"
			              Form: extended
			      Result: DynamicParameterSpecification @1:24
			        Reference: GeneralParameterReference @1:24
			          Name: Identifier @1:25
			            Name: "c"
			            Form: extended
		`},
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
		{name: "NULL result", src: "WHEN $a THEN NULL", want: `
			SimpleWhenClause @1:1
			  Operands: WhenOperandList @1:6
			    Operands: [1]
			      [0] PrimaryWhenOperand @1:6
			        Primary: DynamicParameterSpecification @1:6
			          Reference: GeneralParameterReference @1:6
			            Name: Identifier @1:7
			              Name: "a"
			              Form: extended
			  Result: NullLiteral @1:14
		`},
	})
}

func TestParseSearchedWhenClause(t *testing.T) {
	testProduction(t, (*parser).parseSearchedWhenClause, []productionCase{
		{name: "condition", src: "WHEN $a IS NULL THEN $b", want: `
			SearchedWhenClause @1:1
			  Condition: NullPredicate @1:6
			    Operand: DynamicParameterSpecification @1:6
			      Reference: GeneralParameterReference @1:6
			        Name: Identifier @1:7
			          Name: "a"
			          Form: extended
			    Part2: NullPredicatePart2 @1:9
			  Result: DynamicParameterSpecification @1:22
			    Reference: GeneralParameterReference @1:22
			      Name: Identifier @1:23
			        Name: "b"
			        Form: extended
		`},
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
		{name: "element variable", src: "e", want: `
			BindingVariableReference @1:1
			  Variable: Identifier @1:1
			    Name: "e"
			    Form: regular
		`},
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
		{name: "second part after a primary", src: "$a, IS NULL", want: `
			WhenOperandList @1:1
			  Operands: [2]
			    [0] PrimaryWhenOperand @1:1
			      Primary: DynamicParameterSpecification @1:1
			        Reference: GeneralParameterReference @1:1
			          Name: Identifier @1:2
			            Name: "a"
			            Form: extended
			    [1] NullPredicatePart2 @1:5
		`},
	})
}

// TestParseWhenOperand holds the dispatch to each predicate's second part:
// the dump names the part a row chose.
func TestParseWhenOperand(t *testing.T) {
	testProduction(t, (*parser).parseWhenOperand, []productionCase{
		{name: "primary", src: "$a", want: `
			PrimaryWhenOperand @1:1
			  Primary: DynamicParameterSpecification @1:1
			    Reference: GeneralParameterReference @1:1
			      Name: Identifier @1:2
			        Name: "a"
			        Form: extended
		`},
		{name: "=", src: "= $a", want: `
			ComparisonPredicatePart2 @1:1
			  Op: CompOp @1:1
			    Operator: "="
			  Right: DynamicParameterSpecification @1:3
			    Reference: GeneralParameterReference @1:3
			      Name: Identifier @1:4
			        Name: "a"
			        Form: extended
		`},
		{name: "<>", src: "<> $a", want: `
			ComparisonPredicatePart2 @1:1
			  Op: CompOp @1:1
			    Operator: "<>"
			  Right: DynamicParameterSpecification @1:4
			    Reference: GeneralParameterReference @1:4
			      Name: Identifier @1:5
			        Name: "a"
			        Form: extended
		`},
		{name: "<", src: "< $a", want: `
			ComparisonPredicatePart2 @1:1
			  Op: CompOp @1:1
			    Operator: "<"
			  Right: DynamicParameterSpecification @1:3
			    Reference: GeneralParameterReference @1:3
			      Name: Identifier @1:4
			        Name: "a"
			        Form: extended
		`},
		{name: ">", src: "> $a", want: `
			ComparisonPredicatePart2 @1:1
			  Op: CompOp @1:1
			    Operator: ">"
			  Right: DynamicParameterSpecification @1:3
			    Reference: GeneralParameterReference @1:3
			      Name: Identifier @1:4
			        Name: "a"
			        Form: extended
		`},
		{name: "<=", src: "<= $a", want: `
			ComparisonPredicatePart2 @1:1
			  Op: CompOp @1:1
			    Operator: "<="
			  Right: DynamicParameterSpecification @1:4
			    Reference: GeneralParameterReference @1:4
			      Name: Identifier @1:5
			        Name: "a"
			        Form: extended
		`},
		{name: ">=", src: ">= $a", want: `
			ComparisonPredicatePart2 @1:1
			  Op: CompOp @1:1
			    Operator: ">="
			  Right: DynamicParameterSpecification @1:4
			    Reference: GeneralParameterReference @1:4
			      Name: Identifier @1:5
			        Name: "a"
			        Form: extended
		`},
		{name: "IS NULL", src: "IS NULL", want: `NullPredicatePart2 @1:1`},
		{name: "IS NOT NULL", src: "IS NOT NULL", want: `
			NullPredicatePart2 @1:1
			  Not: true
		`},
		{name: "IS TYPED", src: "IS TYPED INT", want: `
			ValueTypePredicatePart2 @1:1
			  Typed: Typed @1:4
			    Keyword: true
			  Type: SignedBinaryExactNumericType @1:10
			    Name: "INT"
		`},
		{name: "IS ::", src: "IS NOT :: INT", want: `
			ValueTypePredicatePart2 @1:1
			  Not: true
			  Typed: Typed @1:8
			  Type: SignedBinaryExactNumericType @1:11
			    Name: "INT"
		`},
		{name: "bare ::", src: ":: INT", err: `1:1: syntax error: found "::", expected <value expression primary>`},
		{name: "IS NORMALIZED", src: "IS NORMALIZED", want: `NormalizedPredicatePart2 @1:1`},
		{name: "IS NFKC NORMALIZED", src: "IS NOT NFKC NORMALIZED", want: `
			NormalizedPredicatePart2 @1:1
			  Not: true
			  NormalForm: NormalForm @1:8
			    Form: "NFKC"
		`},
		{name: "IS NFC", src: "IS NFC NORMALIZED", want: `
			NormalizedPredicatePart2 @1:1
			  NormalForm: NormalForm @1:4
			    Form: "NFC"
		`},
		{name: "IS NFD", src: "IS NFD NORMALIZED", want: `
			NormalizedPredicatePart2 @1:1
			  NormalForm: NormalForm @1:4
			    Form: "NFD"
		`},
		{name: "IS NFKD", src: "IS NFKD NORMALIZED", want: `
			NormalizedPredicatePart2 @1:1
			  NormalForm: NormalForm @1:4
			    Form: "NFKD"
		`},
		{name: "IS DIRECTED", src: "IS DIRECTED", want: `DirectedPredicatePart2 @1:1`},
		{name: "IS LABELED", src: "IS NOT LABELED L", want: `
			LabeledPredicatePart2 @1:1
			  IsLabeledOrColon: IsLabeledOrColon @1:1
			    Not: true
			  Label: Identifier @1:16
			    Name: "L"
			    Form: regular
		`},
		{name: ":", src: ": L", want: `
			LabeledPredicatePart2 @1:1
			  IsLabeledOrColon: IsLabeledOrColon @1:1
			    Colon: true
			  Label: Identifier @1:3
			    Name: "L"
			    Form: regular
		`},
		{name: "IS SOURCE OF", src: "IS SOURCE OF e", want: `
			SourcePredicatePart2 @1:1
			  Edge: ElementVariableReference @1:14
			    Reference: BindingVariableReference @1:14
			      Variable: Identifier @1:14
			        Name: "e"
			        Form: regular
		`},
		{name: "IS DESTINATION OF", src: "IS NOT DESTINATION OF e", want: `
			DestinationPredicatePart2 @1:1
			  Not: true
			  Edge: ElementVariableReference @1:23
			    Reference: BindingVariableReference @1:23
			      Variable: Identifier @1:23
			        Name: "e"
			        Form: regular
		`},
		{name: "IS TRUE", src: "IS TRUE", err: `1:4: syntax error: found "TRUE", expected NULL, TYPED, "::", NORMALIZED, NFC, NFD, NFKC, NFKD, DIRECTED, LABELED, SOURCE or DESTINATION`},
		{name: "IS NOT end", src: "IS NOT", err: `1:7: syntax error: found end of input, expected NULL, TYPED, "::", NORMALIZED, NFC, NFD, NFKC, NFKD, DIRECTED, LABELED, SOURCE or DESTINATION`},
		{name: "parenthesized", src: "($a)", err: `1:1: syntax error: found "(", expected <non-parenthesized value expression primary>`},
	})
}

func TestParseResult(t *testing.T) {
	cases := []productionCase{
		{name: "sum", src: "$a + 1", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: DynamicParameterSpecification @1:1
			    Reference: GeneralParameterReference @1:1
			      Name: Identifier @1:2
			        Name: "a"
			        Form: extended
			  Right: ExactNumericLiteral @1:6
			    NumberParts: NumberParts
			      Text: "1"
			      Base: 10
			      Mantissa: "1"
		`},
		{name: "NULL", src: "NULL", want: `NullLiteral @1:1`},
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
		{name: "NULL", src: "CAST(NULL AS STRING)", want: `
			CastSpecification @1:1
			  Operand: NullLiteral @1:6
			  Target: CharacterStringType @1:14
			    Name: "STRING"
		`},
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
		{name: "NULL", src: "NULL", want: `NullLiteral @1:1`},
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
// nesting with descend, give it back whatever their parse ends in: the first
// three succeed, and the last fails at the end of input after ELSE.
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
