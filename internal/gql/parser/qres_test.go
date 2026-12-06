package parser

import (
	"testing"
)

// Area QRES's tests, and its registration with the ISO production gate
// (gate_test.go). Area QRES owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "QRES", bead: "gqlc-ie2fj.6.6", files: []string{"qres.go"}, absentRatchet: 0})
}

func TestParseAtSchemaClause(t *testing.T) {
	testProduction(t, (*parser).parseAtSchemaClause, []productionCase{
		{name: "schema", src: "AT /s", want: `
			AtSchemaClause @1:1
			  Schema: AbsoluteDirectorySchemaReference @1:4
			    Directory: AbsoluteDirectoryPath @1:4
			    Schema: Identifier @1:5
			      Name: "s"
			      Form: regular
		`},
		{name: "no schema", src: "AT", err: `1:3: syntax error: found end of input, expected <schema reference>`},
		{name: "not at", src: "IN /s", err: `1:1: syntax error: found "IN", expected AT`},
	})
}

func TestParseUseGraphClause(t *testing.T) {
	testProduction(t, (*parser).parseUseGraphClause, []productionCase{
		{name: "graph", src: "use g", want: `
			UseGraphClause @1:1
			  Graph: Identifier @1:5
			    Name: "g"
			    Form: regular
		`},
		{name: "no graph", src: "USE", err: `1:4: syntax error: found end of input, expected <value expression primary>`},
		{name: "not use", src: "AT g", err: `1:1: syntax error: found "AT", expected USE`},
	})
}

func TestParsePrimitiveResultStatement(t *testing.T) {
	testProduction(t, (*parser).parsePrimitiveResultStatement, []productionCase{
		{name: "finish", src: "FINISH", want: "FinishStatement @1:1"},
		{name: "finish any case", src: "finish", want: "FinishStatement @1:1"},
		{name: "return", src: "RETURN *", want: `
			ReturnResultStatement @1:1
			  Return: ReturnStatement @1:1
			    Body: ReturnStatementBody @1:8
			      Asterisk: true
		`},
		{
			name: "order by", src: "RETURN * ORDER BY x",
			want: `
				ReturnResultStatement @1:1
				  Return: ReturnStatement @1:1
				    Body: ReturnStatementBody @1:8
				      Asterisk: true
				  OrderByAndPage: OrderByAndPage @1:10
				    OrderBy: OrderByClause @1:10
				      Specifications: SortSpecificationList @1:19
				        Specifications: [1]
				          [0] SortSpecification @1:19
				            Key: BindingVariableReference @1:19
				              Variable: Identifier @1:19
				                Name: "x"
				                Form: regular
			`,
		},
		{name: "offset", src: "RETURN * OFFSET 1", want: `
			ReturnResultStatement @1:1
			  Return: ReturnStatement @1:1
			    Body: ReturnStatementBody @1:8
			      Asterisk: true
			  OrderByAndPage: OffsetAndLimit @1:10
			    Offset: OffsetClause @1:10
			      Synonym: OffsetSynonym @1:10
			        Keyword: "OFFSET"
			      Count: UnsignedInteger @1:17
			        Text: "1"
			        Base: 10
		`},
		{name: "skip", src: "RETURN * SKIP 1", want: `
			ReturnResultStatement @1:1
			  Return: ReturnStatement @1:1
			    Body: ReturnStatementBody @1:8
			      Asterisk: true
			  OrderByAndPage: OffsetAndLimit @1:10
			    Offset: OffsetClause @1:10
			      Synonym: OffsetSynonym @1:10
			        Keyword: "SKIP"
			      Count: UnsignedInteger @1:15
			        Text: "1"
			        Base: 10
		`},
		{name: "limit", src: "RETURN * LIMIT 1", want: `
			ReturnResultStatement @1:1
			  Return: ReturnStatement @1:1
			    Body: ReturnStatementBody @1:8
			      Asterisk: true
			  OrderByAndPage: LimitClause @1:10
			    Count: UnsignedInteger @1:16
			      Text: "1"
			      Base: 10
		`},
		{name: "neither", src: "MATCH (n)", err: `1:1: syntax error: found "MATCH", expected RETURN or FINISH`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected RETURN or FINISH`},
		{name: "finish takes nothing", src: "FINISH *", err: `1:8: syntax error: found "*", expected end of input`},
		{name: "no order by after finish", src: "FINISH LIMIT 1", err: `1:8: syntax error: found "LIMIT", expected end of input`},
	})
}

func TestParseReturnStatement(t *testing.T) {
	testProduction(t, (*parser).parseReturnStatement, []productionCase{
		{name: "asterisk", src: "RETURN *", want: `
			ReturnStatement @1:1
			  Body: ReturnStatementBody @1:8
			    Asterisk: true
		`},
		{name: "no bindings", src: "return no bindings", want: `
			ReturnStatement @1:1
			  Body: ReturnStatementBody @1:8
			    NoBindings: true
		`},
		{name: "not return", src: "SELECT *", err: `1:1: syntax error: found "SELECT", expected RETURN`},
		{name: "no body", src: "RETURN", err: `1:7: syntax error: found end of input, expected <value expression primary>`},
		{name: "no order by", src: "RETURN * ORDER BY x", err: `1:10: syntax error: found "ORDER", expected end of input`},
	})
}

func TestParseReturnStatementBody(t *testing.T) {
	testProduction(t, (*parser).parseReturnStatementBody, []productionCase{
		{name: "asterisk", src: "*", want: `
			ReturnStatementBody @1:1
			  Asterisk: true
		`},
		{name: "no bindings", src: "NO BINDINGS", want: `
			ReturnStatementBody @1:1
			  NoBindings: true
		`},
		{
			name: "items", src: "x AS y, z",
			want: `
				ReturnStatementBody @1:1
				  Items: ReturnItemList @1:1
				    Items: [2]
				      [0] ReturnItem @1:1
				        Value: BindingVariableReference @1:1
				          Variable: Identifier @1:1
				            Name: "x"
				            Form: regular
				        Alias: Identifier @1:6
				          Name: "y"
				          Form: regular
				      [1] ReturnItem @1:9
				        Value: BindingVariableReference @1:9
				          Variable: Identifier @1:9
				            Name: "z"
				            Form: regular
			`,
		},
		{
			// NO is not reserved: without BINDINGS after it, it is a name.
			name: "no is a name", src: "no",
			want: `
				ReturnStatementBody @1:1
				  Items: ReturnItemList @1:1
				    Items: [1]
				      [0] ReturnItem @1:1
				        Value: BindingVariableReference @1:1
				          Variable: Identifier @1:1
				            Name: "no"
				            Form: regular
			`,
		},
		{
			name: "distinct asterisk", src: "DISTINCT *",
			want: `
				ReturnStatementBody @1:1
				  Quantifier: SetQuantifier @1:1
				    Keyword: "DISTINCT"
				  Asterisk: true
			`,
		},
		{
			name: "all items", src: "ALL x",
			want: `
				ReturnStatementBody @1:1
				  Quantifier: SetQuantifier @1:1
				    Keyword: "ALL"
				  Items: ReturnItemList @1:5
				    Items: [1]
				      [0] ReturnItem @1:5
				        Value: BindingVariableReference @1:5
				          Variable: Identifier @1:5
				            Name: "x"
				            Form: regular
			`,
		},
		{
			name: "group by", src: "* GROUP BY a",
			want: `
				ReturnStatementBody @1:1
				  Asterisk: true
				  GroupBy: GroupByClause @1:3
				    Elements: GroupingElements @1:12
				      Elements: [1]
				        [0] BindingVariableReference @1:12
				          Variable: Identifier @1:12
				            Name: "a"
				            Form: regular
			`,
		},
		{name: "asterisk takes no alias", src: "* AS x", err: `1:3: syntax error: found "AS", expected end of input`},
		{name: "asterisk is alone", src: "*, x", err: `1:2: syntax error: found ",", expected end of input`},
		{name: "no bindings takes no group by", src: "NO BINDINGS GROUP BY a", err: `1:13: syntax error: found "GROUP", expected end of input`},
		{name: "no alone", src: "NO", want: `
			ReturnStatementBody @1:1
			  Items: ReturnItemList @1:1
			    Items: [1]
			      [0] ReturnItem @1:1
			        Value: BindingVariableReference @1:1
			          Variable: Identifier @1:1
			            Name: "NO"
			            Form: regular
		`},
	})
}

func TestParseReturnItemList(t *testing.T) {
	testProduction(t, (*parser).parseReturnItemList, []productionCase{
		{
			name: "items", src: "a, b",
			want: `
				ReturnItemList @1:1
				  Items: [2]
				    [0] ReturnItem @1:1
				      Value: BindingVariableReference @1:1
				        Variable: Identifier @1:1
				          Name: "a"
				          Form: regular
				    [1] ReturnItem @1:4
				      Value: BindingVariableReference @1:4
				        Variable: Identifier @1:4
				          Name: "b"
				          Form: regular
			`,
		},
		{
			name: "trailing comma", src: "a,",
			err: `1:3: syntax error: found end of input, expected <value expression primary>`,
		},
	})
}

func TestParseReturnItem(t *testing.T) {
	testProduction(t, (*parser).parseReturnItem, []productionCase{
		{name: "bare", src: "a", want: `
			ReturnItem @1:1
			  Value: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
		`},
		{name: "alias", src: "a AS b", want: `
			ReturnItem @1:1
			  Value: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Alias: Identifier @1:6
			    Name: "b"
			    Form: regular
		`},
		{
			name: "alias without name", src: "a AS",
			err: `1:5: syntax error: found end of input, expected <identifier>`,
		},
	})
}

func TestParseReturnItemAlias(t *testing.T) {
	testProduction(t, (*parser).parseReturnItemAlias, []productionCase{
		{name: "regular", src: "AS total", want: `
			Identifier @1:4
			  Name: "total"
			  Form: regular
		`},
		{name: "delimited", src: "as `a b`", want: `
			Identifier @1:4
			  Name: "a b"
			  Form: accent-quoted
		`},
		{name: "no as", src: "total", err: `1:1: syntax error: found "total", expected AS`},
		{name: "no name", src: "AS", err: `1:3: syntax error: found end of input, expected <identifier>`},
	})
}

func TestParseSelectStatement(t *testing.T) {
	testProduction(t, (*parser).parseSelectStatement, []productionCase{
		{name: "asterisk", src: "SELECT *", want: `
			SelectStatement @1:1
			  Asterisk: true
		`},
		{
			name: "items", src: "SELECT x AS y, z",
			want: `
				SelectStatement @1:1
				  Items: SelectItemList @1:8
				    Items: [2]
				      [0] SelectItem @1:8
				        Value: BindingVariableReference @1:8
				          Variable: Identifier @1:8
				            Name: "x"
				            Form: regular
				        Alias: Identifier @1:13
				          Name: "y"
				          Form: regular
				      [1] SelectItem @1:16
				        Value: BindingVariableReference @1:16
				          Variable: Identifier @1:16
				            Name: "z"
				            Form: regular
			`,
		},
		{
			name: "distinct", src: "SELECT DISTINCT x",
			want: `
				SelectStatement @1:1
				  Quantifier: SetQuantifier @1:8
				    Keyword: "DISTINCT"
				  Items: SelectItemList @1:17
				    Items: [1]
				      [0] SelectItem @1:17
				        Value: BindingVariableReference @1:17
				          Variable: Identifier @1:17
				            Name: "x"
				            Form: regular
			`,
		},
		{
			name: "from nested query", src: "SELECT * FROM { RETURN * }",
			want: `
				SelectStatement @1:1
				  Asterisk: true
				  Body: SelectStatementBody @1:10
				    Query: NestedQuerySpecification @1:15
				      Query: QuerySpecification @1:17
				        Body: ProcedureBody @1:17
				          Statements: StatementBlock @1:17
				            First: CompositeQueryStatement @1:17
				              Expression: CompositeQueryExpression @1:17
				                Primary: AmbientLinearQueryAndPrimitiveResult @1:17
				                  Result: ReturnResultStatement @1:17
				                    Return: ReturnStatement @1:17
				                      Body: ReturnStatementBody @1:24
				                        Asterisk: true
			`,
		},
		{
			name: "from graph match", src: "SELECT * FROM g MATCH (n)",
			want: `
				SelectStatement @1:1
				  Asterisk: true
				  Body: SelectStatementBody @1:10
				    Matches: SelectGraphMatchList @1:15
				      Matches: [1]
				        [0] SelectGraphMatch @1:15
				          Graph: Identifier @1:15
				            Name: "g"
				            Form: regular
				          Match: SimpleMatchStatement @1:17
				            Pattern: GraphPatternBindingTable @1:23
				              Pattern: GraphPattern @1:23
				                Paths: PathPatternList @1:23
				                  Patterns: [1]
				                    [0] PathPattern @1:23
				                      Expression: PathTerm @1:23
				                        Factors: [1]
				                          [0] PathFactor @1:23
				                            Primary: NodePattern @1:23
				                              Filler: ElementPatternFiller @1:24
				                                Variable: ElementVariableDeclaration @1:24
				                                  Variable: Identifier @1:24
				                                    Name: "n"
				                                    Form: regular
			`,
		},
		{
			// The <graph pattern> of MATCH (n) may end in a <graph pattern
			// where clause>, so it takes WHERE a, and the select statement's
			// own <where clause> stays empty: the BNF allows both readings, and
			// the parser takes the longer pattern. "yield items go on" shows a
			// yield clause closing the pattern, so WHERE is the statement's.
			name: "every clause", src: "SELECT * FROM g MATCH (n) WHERE a GROUP BY a HAVING b ORDER BY a OFFSET 1 LIMIT 2",
			want: `
				SelectStatement @1:1
				  Asterisk: true
				  Body: SelectStatementBody @1:10
				    Matches: SelectGraphMatchList @1:15
				      Matches: [1]
				        [0] SelectGraphMatch @1:15
				          Graph: Identifier @1:15
				            Name: "g"
				            Form: regular
				          Match: SimpleMatchStatement @1:17
				            Pattern: GraphPatternBindingTable @1:23
				              Pattern: GraphPattern @1:23
				                Paths: PathPatternList @1:23
				                  Patterns: [1]
				                    [0] PathPattern @1:23
				                      Expression: PathTerm @1:23
				                        Factors: [1]
				                          [0] PathFactor @1:23
				                            Primary: NodePattern @1:23
				                              Filler: ElementPatternFiller @1:24
				                                Variable: ElementVariableDeclaration @1:24
				                                  Variable: Identifier @1:24
				                                    Name: "n"
				                                    Form: regular
				                Where: GraphPatternWhereClause @1:27
				                  Condition: BindingVariableReference @1:33
				                    Variable: Identifier @1:33
				                      Name: "a"
				                      Form: regular
				  GroupBy: GroupByClause @1:35
				    Elements: GroupingElements @1:44
				      Elements: [1]
				        [0] BindingVariableReference @1:44
				          Variable: Identifier @1:44
				            Name: "a"
				            Form: regular
				  Having: HavingClause @1:46
				    Condition: BindingVariableReference @1:53
				      Variable: Identifier @1:53
				        Name: "b"
				        Form: regular
				  OrderBy: OrderByClause @1:55
				    Specifications: SortSpecificationList @1:64
				      Specifications: [1]
				        [0] SortSpecification @1:64
				          Key: BindingVariableReference @1:64
				            Variable: Identifier @1:64
				              Name: "a"
				              Form: regular
				  Offset: OffsetClause @1:66
				    Synonym: OffsetSynonym @1:66
				      Keyword: "OFFSET"
				    Count: UnsignedInteger @1:73
				      Text: "1"
				      Base: 10
				  Limit: LimitClause @1:75
				    Count: UnsignedInteger @1:81
				      Text: "2"
				      Base: 10
			`,
		},
		{
			name: "skip", src: "SELECT * FROM { RETURN * } SKIP 1",
			want: `
				SelectStatement @1:1
				  Asterisk: true
				  Body: SelectStatementBody @1:10
				    Query: NestedQuerySpecification @1:15
				      Query: QuerySpecification @1:17
				        Body: ProcedureBody @1:17
				          Statements: StatementBlock @1:17
				            First: CompositeQueryStatement @1:17
				              Expression: CompositeQueryExpression @1:17
				                Primary: AmbientLinearQueryAndPrimitiveResult @1:17
				                  Result: ReturnResultStatement @1:17
				                    Return: ReturnStatement @1:17
				                      Body: ReturnStatementBody @1:24
				                        Asterisk: true
				  Offset: OffsetClause @1:28
				    Synonym: OffsetSynonym @1:28
				      Keyword: "SKIP"
				    Count: UnsignedInteger @1:33
				      Text: "1"
				      Base: 10
			`,
		},
		{
			name: "clauses out of order", src: "SELECT * FROM g MATCH (n) LIMIT 1 WHERE a",
			err: `1:35: syntax error: found "WHERE", expected end of input`,
		},
		{
			// m is a yield item: WHERE follows it, which no graph expression
			// does before its match statement.
			name: "yield items go on", src: "SELECT * FROM g MATCH (n) YIELD n, m WHERE m.x = 1",
			want: `
				SelectStatement @1:1
				  Asterisk: true
				  Body: SelectStatementBody @1:10
				    Matches: SelectGraphMatchList @1:15
				      Matches: [1]
				        [0] SelectGraphMatch @1:15
				          Graph: Identifier @1:15
				            Name: "g"
				            Form: regular
				          Match: SimpleMatchStatement @1:17
				            Pattern: GraphPatternBindingTable @1:23
				              Pattern: GraphPattern @1:23
				                Paths: PathPatternList @1:23
				                  Patterns: [1]
				                    [0] PathPattern @1:23
				                      Expression: PathTerm @1:23
				                        Factors: [1]
				                          [0] PathFactor @1:23
				                            Primary: NodePattern @1:23
				                              Filler: ElementPatternFiller @1:24
				                                Variable: ElementVariableDeclaration @1:24
				                                  Variable: Identifier @1:24
				                                    Name: "n"
				                                    Form: regular
				              Yield: GraphPatternYieldClause @1:27
				                Items: GraphPatternYieldItemList @1:33
				                  Items: [2]
				                    [0] ElementVariableReference @1:33
				                      Reference: BindingVariableReference @1:33
				                        Variable: Identifier @1:33
				                          Name: "n"
				                          Form: regular
				                    [1] ElementVariableReference @1:36
				                      Reference: BindingVariableReference @1:36
				                        Variable: Identifier @1:36
				                          Name: "m"
				                          Form: regular
				  Where: WhereClause @1:38
				    Condition: BinaryExpression @1:44
				      Operator: "="
				      Left: PropertyReference @1:44
				        Source: BindingVariableReference @1:44
				          Variable: Identifier @1:44
				            Name: "m"
				            Form: regular
				        Name: Identifier @1:46
				          Name: "x"
				          Form: regular
				      Right: ExactNumericLiteral @1:50
				        NumberParts: NumberParts
				          Text: "1"
				          Base: 10
				          Mantissa: "1"
			`,
		},
		{name: "where needs from", src: "SELECT * WHERE a", err: `1:10: syntax error: found "WHERE", expected end of input`},
		{name: "having needs from", src: "SELECT * HAVING a", err: `1:10: syntax error: found "HAVING", expected end of input`},
		{name: "no items", src: "SELECT", err: `1:7: syntax error: found end of input, expected <value expression primary>`},
		{name: "not select", src: "RETURN *", err: `1:1: syntax error: found "RETURN", expected SELECT`},
	})
}

func TestParseSelectItemList(t *testing.T) {
	testProduction(t, (*parser).parseSelectItemList, []productionCase{
		{
			name: "items", src: "a, b",
			want: `
				SelectItemList @1:1
				  Items: [2]
				    [0] SelectItem @1:1
				      Value: BindingVariableReference @1:1
				        Variable: Identifier @1:1
				          Name: "a"
				          Form: regular
				    [1] SelectItem @1:4
				      Value: BindingVariableReference @1:4
				        Variable: Identifier @1:4
				          Name: "b"
				          Form: regular
			`,
		},
	})
}

func TestParseSelectItem(t *testing.T) {
	testProduction(t, (*parser).parseSelectItem, []productionCase{
		{name: "bare", src: "a", want: `
			SelectItem @1:1
			  Value: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
		`},
		{name: "alias", src: "a AS b", want: `
			SelectItem @1:1
			  Value: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Alias: Identifier @1:6
			    Name: "b"
			    Form: regular
		`},
	})
}

func TestParseSelectItemAlias(t *testing.T) {
	testProduction(t, (*parser).parseSelectItemAlias, []productionCase{
		{name: "regular", src: "AS n", want: `
			Identifier @1:4
			  Name: "n"
			  Form: regular
		`},
		{name: "no as", src: "n", err: `1:1: syntax error: found "n", expected AS`},
		{name: "reserved", src: "AS MATCH", err: `1:4: syntax error: found "MATCH", expected <identifier>`},
	})
}

func TestParseHavingClause(t *testing.T) {
	testProduction(t, (*parser).parseHavingClause, []productionCase{
		{name: "condition", src: "HAVING a", want: `
			HavingClause @1:1
			  Condition: BindingVariableReference @1:8
			    Variable: Identifier @1:8
			      Name: "a"
			      Form: regular
		`},
		{name: "no condition", src: "HAVING", err: `1:7: syntax error: found end of input, expected <value expression primary>`},
		{name: "not having", src: "WHERE a", err: `1:1: syntax error: found "WHERE", expected HAVING`},
	})
}

func TestParseSelectStatementBody(t *testing.T) {
	testProduction(t, (*parser).parseSelectStatementBody, []productionCase{
		{
			name: "nested query", src: "FROM { RETURN * }",
			want: `
				SelectStatementBody @1:1
				  Query: NestedQuerySpecification @1:6
				    Query: QuerySpecification @1:8
				      Body: ProcedureBody @1:8
				        Statements: StatementBlock @1:8
				          First: CompositeQueryStatement @1:8
				            Expression: CompositeQueryExpression @1:8
				              Primary: AmbientLinearQueryAndPrimitiveResult @1:8
				                Result: ReturnResultStatement @1:8
				                  Return: ReturnStatement @1:8
				                    Body: ReturnStatementBody @1:15
				                      Asterisk: true
			`,
		},
		{
			name: "graph and nested query", src: "FROM g { RETURN * }",
			want: `
				SelectStatementBody @1:1
				  Query: GraphQuerySpecification @1:6
				    Graph: Identifier @1:6
				      Name: "g"
				      Form: regular
				    Query: NestedQuerySpecification @1:8
				      Query: QuerySpecification @1:10
				        Body: ProcedureBody @1:10
				          Statements: StatementBlock @1:10
				            First: CompositeQueryStatement @1:10
				              Expression: CompositeQueryExpression @1:10
				                Primary: AmbientLinearQueryAndPrimitiveResult @1:10
				                  Result: ReturnResultStatement @1:10
				                    Return: ReturnStatement @1:10
				                      Body: ReturnStatementBody @1:17
				                        Asterisk: true
			`,
		},
		{
			name: "graph matches", src: "FROM g MATCH (n), h MATCH (m)",
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [2]
				      [0] SelectGraphMatch @1:6
				        Graph: Identifier @1:6
				          Name: "g"
				          Form: regular
				        Match: SimpleMatchStatement @1:8
				          Pattern: GraphPatternBindingTable @1:14
				            Pattern: GraphPattern @1:14
				              Paths: PathPatternList @1:14
				                Patterns: [1]
				                  [0] PathPattern @1:14
				                    Expression: PathTerm @1:14
				                      Factors: [1]
				                        [0] PathFactor @1:14
				                          Primary: NodePattern @1:14
				                            Filler: ElementPatternFiller @1:15
				                              Variable: ElementVariableDeclaration @1:15
				                                Variable: Identifier @1:15
				                                  Name: "n"
				                                  Form: regular
				      [1] SelectGraphMatch @1:19
				        Graph: Identifier @1:19
				          Name: "h"
				          Form: regular
				        Match: SimpleMatchStatement @1:21
				          Pattern: GraphPatternBindingTable @1:27
				            Pattern: GraphPattern @1:27
				              Paths: PathPatternList @1:27
				                Patterns: [1]
				                  [0] PathPattern @1:27
				                    Expression: PathTerm @1:27
				                      Factors: [1]
				                        [0] PathFactor @1:27
				                          Primary: NodePattern @1:27
				                            Filler: ElementPatternFiller @1:28
				                              Variable: ElementVariableDeclaration @1:28
				                                Variable: Identifier @1:28
				                                  Name: "m"
				                                  Form: regular
			`,
		},
		{
			name: "three graph matches", src: "FROM g MATCH (n), h MATCH (m), k MATCH (o)",
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [3]
				      [0] SelectGraphMatch @1:6
				        Graph: Identifier @1:6
				          Name: "g"
				          Form: regular
				        Match: SimpleMatchStatement @1:8
				          Pattern: GraphPatternBindingTable @1:14
				            Pattern: GraphPattern @1:14
				              Paths: PathPatternList @1:14
				                Patterns: [1]
				                  [0] PathPattern @1:14
				                    Expression: PathTerm @1:14
				                      Factors: [1]
				                        [0] PathFactor @1:14
				                          Primary: NodePattern @1:14
				                            Filler: ElementPatternFiller @1:15
				                              Variable: ElementVariableDeclaration @1:15
				                                Variable: Identifier @1:15
				                                  Name: "n"
				                                  Form: regular
				      [1] SelectGraphMatch @1:19
				        Graph: Identifier @1:19
				          Name: "h"
				          Form: regular
				        Match: SimpleMatchStatement @1:21
				          Pattern: GraphPatternBindingTable @1:27
				            Pattern: GraphPattern @1:27
				              Paths: PathPatternList @1:27
				                Patterns: [1]
				                  [0] PathPattern @1:27
				                    Expression: PathTerm @1:27
				                      Factors: [1]
				                        [0] PathFactor @1:27
				                          Primary: NodePattern @1:27
				                            Filler: ElementPatternFiller @1:28
				                              Variable: ElementVariableDeclaration @1:28
				                                Variable: Identifier @1:28
				                                  Name: "m"
				                                  Form: regular
				      [2] SelectGraphMatch @1:32
				        Graph: Identifier @1:32
				          Name: "k"
				          Form: regular
				        Match: SimpleMatchStatement @1:34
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
				                                  Name: "o"
				                                  Form: regular
			`,
		},
		{
			// A record constructor opens with { and a field name and a colon,
			// which no query specification does: the graph expression reads it.
			name: "record graph", src: "FROM {a: 1} MATCH (n)",
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [1]
				      [0] SelectGraphMatch @1:6
				        Graph: RecordConstructor @1:6
				          Fields: FieldsSpecification @1:6
				            Fields: FieldList @1:7
				              Fields: [1]
				                [0] Field @1:7
				                  Name: Identifier @1:7
				                    Name: "a"
				                    Form: regular
				                  Value: ExactNumericLiteral @1:10
				                    NumberParts: NumberParts
				                      Text: "1"
				                      Base: 10
				                      Mantissa: "1"
				        Match: SimpleMatchStatement @1:13
				          Pattern: GraphPatternBindingTable @1:19
				            Pattern: GraphPattern @1:19
				              Paths: PathPatternList @1:19
				                Patterns: [1]
				                  [0] PathPattern @1:19
				                    Expression: PathTerm @1:19
				                      Factors: [1]
				                        [0] PathFactor @1:19
				                          Primary: NodePattern @1:19
				                            Filler: ElementPatternFiller @1:20
				                              Variable: ElementVariableDeclaration @1:20
				                                Variable: Identifier @1:20
				                                  Name: "n"
				                                  Form: regular
			`,
		},
		{
			name: "empty record graph", src: "FROM {} MATCH (n)",
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [1]
				      [0] SelectGraphMatch @1:6
				        Graph: RecordConstructor @1:6
				          Fields: FieldsSpecification @1:6
				        Match: SimpleMatchStatement @1:9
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
				                                  Name: "n"
				                                  Form: regular
			`,
		},
		{
			// The comma after the yield item n opens the next select graph
			// match: h is a graph expression, since MATCH follows it.
			name: "yield comma opens a match", src: "FROM g MATCH (n) YIELD n, h MATCH (m)",
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [2]
				      [0] SelectGraphMatch @1:6
				        Graph: Identifier @1:6
				          Name: "g"
				          Form: regular
				        Match: SimpleMatchStatement @1:8
				          Pattern: GraphPatternBindingTable @1:14
				            Pattern: GraphPattern @1:14
				              Paths: PathPatternList @1:14
				                Patterns: [1]
				                  [0] PathPattern @1:14
				                    Expression: PathTerm @1:14
				                      Factors: [1]
				                        [0] PathFactor @1:14
				                          Primary: NodePattern @1:14
				                            Filler: ElementPatternFiller @1:15
				                              Variable: ElementVariableDeclaration @1:15
				                                Variable: Identifier @1:15
				                                  Name: "n"
				                                  Form: regular
				            Yield: GraphPatternYieldClause @1:18
				              Items: GraphPatternYieldItemList @1:24
				                Items: [1]
				                  [0] ElementVariableReference @1:24
				                    Reference: BindingVariableReference @1:24
				                      Variable: Identifier @1:24
				                        Name: "n"
				                        Form: regular
				      [1] SelectGraphMatch @1:27
				        Graph: Identifier @1:27
				          Name: "h"
				          Form: regular
				        Match: SimpleMatchStatement @1:29
				          Pattern: GraphPatternBindingTable @1:35
				            Pattern: GraphPattern @1:35
				              Paths: PathPatternList @1:35
				                Patterns: [1]
				                  [0] PathPattern @1:35
				                    Expression: PathTerm @1:35
				                      Factors: [1]
				                        [0] PathFactor @1:35
				                          Primary: NodePattern @1:35
				                            Filler: ElementPatternFiller @1:36
				                              Variable: ElementVariableDeclaration @1:36
				                                Variable: Identifier @1:36
				                                  Name: "m"
				                                  Form: regular
			`,
		},
		{
			name: "yield comma opens a match on a parent", src: "FROM g MATCH (n) YIELD n, s.h OPTIONAL MATCH (m)",
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [2]
				      [0] SelectGraphMatch @1:6
				        Graph: Identifier @1:6
				          Name: "g"
				          Form: regular
				        Match: SimpleMatchStatement @1:8
				          Pattern: GraphPatternBindingTable @1:14
				            Pattern: GraphPattern @1:14
				              Paths: PathPatternList @1:14
				                Patterns: [1]
				                  [0] PathPattern @1:14
				                    Expression: PathTerm @1:14
				                      Factors: [1]
				                        [0] PathFactor @1:14
				                          Primary: NodePattern @1:14
				                            Filler: ElementPatternFiller @1:15
				                              Variable: ElementVariableDeclaration @1:15
				                                Variable: Identifier @1:15
				                                  Name: "n"
				                                  Form: regular
				            Yield: GraphPatternYieldClause @1:18
				              Items: GraphPatternYieldItemList @1:24
				                Items: [1]
				                  [0] ElementVariableReference @1:24
				                    Reference: BindingVariableReference @1:24
				                      Variable: Identifier @1:24
				                        Name: "n"
				                        Form: regular
				      [1] SelectGraphMatch @1:27
				        Graph: CatalogGraphParentAndName @1:27
				          Parent: ObjectParentReference @1:27
				            Objects: [1]
				              [0] Identifier @1:27
				                Name: "s"
				                Form: regular
				          Name: Identifier @1:29
				            Name: "h"
				            Form: regular
				        Match: OptionalMatchStatement @1:31
				          Operand: SimpleMatchStatement @1:40
				            Pattern: GraphPatternBindingTable @1:46
				              Pattern: GraphPattern @1:46
				                Paths: PathPatternList @1:46
				                  Patterns: [1]
				                    [0] PathPattern @1:46
				                      Expression: PathTerm @1:46
				                        Factors: [1]
				                          [0] PathFactor @1:46
				                            Primary: NodePattern @1:46
				                              Filler: ElementPatternFiller @1:47
				                                Variable: ElementVariableDeclaration @1:47
				                                  Variable: Identifier @1:47
				                                    Name: "m"
				                                    Form: regular
			`,
		},
		{
			// (h) is a node pattern and a parenthesized graph expression: the
			// second match is a select graph match, so PAT's path pattern list
			// stops before it (bd gqlc-ie2fj.6.7.1).
			name: "path comma opens a match", src: "FROM g MATCH (n), (h) MATCH (m)",
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [2]
				      [0] SelectGraphMatch @1:6
				        Graph: Identifier @1:6
				          Name: "g"
				          Form: regular
				        Match: SimpleMatchStatement @1:8
				          Pattern: GraphPatternBindingTable @1:14
				            Pattern: GraphPattern @1:14
				              Paths: PathPatternList @1:14
				                Patterns: [1]
				                  [0] PathPattern @1:14
				                    Expression: PathTerm @1:14
				                      Factors: [1]
				                        [0] PathFactor @1:14
				                          Primary: NodePattern @1:14
				                            Filler: ElementPatternFiller @1:15
				                              Variable: ElementVariableDeclaration @1:15
				                                Variable: Identifier @1:15
				                                  Name: "n"
				                                  Form: regular
				      [1] SelectGraphMatch @1:19
				        Graph: ParenthesizedObjectExpression @1:19
				          Expression: BindingVariableReference @1:20
				            Variable: Identifier @1:20
				              Name: "h"
				              Form: regular
				        Match: SimpleMatchStatement @1:23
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
				                                  Name: "m"
				                                  Form: regular
			`,
		},
		{
			// A query specification is not a select graph match, so it takes
			// no list.
			name: "query takes no list", src: "FROM { RETURN * }, g MATCH (n)",
			err: `1:18: syntax error: found ",", expected end of input`,
		},
		{name: "no source", src: "FROM", err: `1:5: syntax error: found end of input, expected <value expression primary>`},
		{name: "not from", src: "g MATCH (n)", err: `1:1: syntax error: found "g", expected FROM`},
	})
}

func TestParseSelectGraphMatchList(t *testing.T) {
	testProduction(t, (*parser).parseSelectGraphMatchList, []productionCase{
		{
			name: "two", src: "g MATCH (n), h MATCH (m)",
			want: `
				SelectGraphMatchList @1:1
				  Matches: [2]
				    [0] SelectGraphMatch @1:1
				      Graph: Identifier @1:1
				        Name: "g"
				        Form: regular
				      Match: SimpleMatchStatement @1:3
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
				    [1] SelectGraphMatch @1:14
				      Graph: Identifier @1:14
				        Name: "h"
				        Form: regular
				      Match: SimpleMatchStatement @1:16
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
				                                Name: "m"
				                                Form: regular
			`,
		},
		{
			name: "trailing comma", src: "g MATCH (n),",
			err: `1:13: syntax error: found end of input, expected <value expression primary>`,
		},
	})
}

func TestParseSelectGraphMatch(t *testing.T) {
	testProduction(t, (*parser).parseSelectGraphMatch, []productionCase{
		{
			name: "match", src: "g OPTIONAL MATCH (n)",
			want: `
				SelectGraphMatch @1:1
				  Graph: Identifier @1:1
				    Name: "g"
				    Form: regular
				  Match: OptionalMatchStatement @1:3
				    Operand: SimpleMatchStatement @1:12
				      Pattern: GraphPatternBindingTable @1:18
				        Pattern: GraphPattern @1:18
				          Paths: PathPatternList @1:18
				            Patterns: [1]
				              [0] PathPattern @1:18
				                Expression: PathTerm @1:18
				                  Factors: [1]
				                    [0] PathFactor @1:18
				                      Primary: NodePattern @1:18
				                        Filler: ElementPatternFiller @1:19
				                          Variable: ElementVariableDeclaration @1:19
				                            Variable: Identifier @1:19
				                              Name: "n"
				                              Form: regular
			`,
		},
	})
}

func TestParseSelectQuerySpecification(t *testing.T) {
	testProduction(t, (*parser).parseSelectQuerySpecification, []productionCase{
		{
			name: "nested", src: "{ RETURN * }",
			want: `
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
				                    Asterisk: true
			`,
		},
		{
			name: "graph and nested", src: "g { RETURN * }",
			want: `
				GraphQuerySpecification @1:1
				  Graph: Identifier @1:1
				    Name: "g"
				    Form: regular
				  Query: NestedQuerySpecification @1:3
				    Query: QuerySpecification @1:5
				      Body: ProcedureBody @1:5
				        Statements: StatementBlock @1:5
				          First: CompositeQueryStatement @1:5
				            Expression: CompositeQueryExpression @1:5
				              Primary: AmbientLinearQueryAndPrimitiveResult @1:5
				                Result: ReturnResultStatement @1:5
				                  Return: ReturnStatement @1:5
				                    Body: ReturnStatementBody @1:12
				                      Asterisk: true
			`,
		},
	})
}

func TestParseCallProcedureStatement(t *testing.T) {
	testProduction(t, (*parser).parseCallProcedureStatement, []productionCase{
		{
			name: "inline", src: "CALL () { RETURN * }",
			want: `
				CallProcedureStatement @1:1
				  Call: InlineProcedureCall @1:6
				    Scope: VariableScopeClause @1:6
				    Procedure: NestedProcedureSpecification @1:9
				      Procedure: ProcedureSpecification @1:11
				        Body: ProcedureBody @1:11
				          Statements: StatementBlock @1:11
				            First: CompositeQueryStatement @1:11
				              Expression: CompositeQueryExpression @1:11
				                Primary: AmbientLinearQueryAndPrimitiveResult @1:11
				                  Result: ReturnResultStatement @1:11
				                    Return: ReturnStatement @1:11
				                      Body: ReturnStatementBody @1:18
				                        Asterisk: true
			`,
		},
		{
			name: "optional", src: "OPTIONAL CALL { RETURN * }",
			want: `
				CallProcedureStatement @1:1
				  Optional: true
				  Call: InlineProcedureCall @1:15
				    Procedure: NestedProcedureSpecification @1:15
				      Procedure: ProcedureSpecification @1:17
				        Body: ProcedureBody @1:17
				          Statements: StatementBlock @1:17
				            First: CompositeQueryStatement @1:17
				              Expression: CompositeQueryExpression @1:17
				                Primary: AmbientLinearQueryAndPrimitiveResult @1:17
				                  Result: ReturnResultStatement @1:17
				                    Return: ReturnStatement @1:17
				                      Body: ReturnStatementBody @1:24
				                        Asterisk: true
			`,
		},
		{
			name: "named", src: "CALL p(1, 2) YIELD a",
			want: `
				CallProcedureStatement @1:1
				  Call: NamedProcedureCall @1:6
				    Procedure: CatalogProcedureParentAndName @1:6
				      Name: Identifier @1:6
				        Name: "p"
				        Form: regular
				    Arguments: ProcedureArgumentList @1:8
				      Arguments: [2]
				        [0] ExactNumericLiteral @1:8
				          NumberParts: NumberParts
				            Text: "1"
				            Base: 10
				            Mantissa: "1"
				        [1] ExactNumericLiteral @1:11
				          NumberParts: NumberParts
				            Text: "2"
				            Base: 10
				            Mantissa: "2"
				    Yield: YieldClause @1:14
				      Items: YieldItemList @1:20
				        Items: [1]
				          [0] YieldItem @1:20
				            Name: Identifier @1:20
				              Name: "a"
				              Form: regular
			`,
		},
		{name: "no procedure", src: "CALL", err: `1:5: syntax error: found end of input, expected <procedure reference>`},
		{name: "optional match", src: "OPTIONAL MATCH (n)", err: `1:10: syntax error: found "MATCH", expected CALL`},
		{name: "not call", src: "RETURN *", err: `1:1: syntax error: found "RETURN", expected CALL`},
	})
}

func TestParseProcedureCall(t *testing.T) {
	testProduction(t, (*parser).parseProcedureCall, []productionCase{
		{name: "nested", src: "{ RETURN * }", want: `
			InlineProcedureCall @1:1
			  Procedure: NestedProcedureSpecification @1:1
			    Procedure: ProcedureSpecification @1:3
			      Body: ProcedureBody @1:3
			        Statements: StatementBlock @1:3
			          First: CompositeQueryStatement @1:3
			            Expression: CompositeQueryExpression @1:3
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:3
			                Result: ReturnResultStatement @1:3
			                  Return: ReturnStatement @1:3
			                    Body: ReturnStatementBody @1:10
			                      Asterisk: true
		`},
		{name: "scoped", src: "(a) { RETURN * }", want: `
			InlineProcedureCall @1:1
			  Scope: VariableScopeClause @1:1
			    Variables: BindingVariableReferenceList @1:2
			      Variables: [1]
			        [0] BindingVariableReference @1:2
			          Variable: Identifier @1:2
			            Name: "a"
			            Form: regular
			  Procedure: NestedProcedureSpecification @1:5
			    Procedure: ProcedureSpecification @1:7
			      Body: ProcedureBody @1:7
			        Statements: StatementBlock @1:7
			          First: CompositeQueryStatement @1:7
			            Expression: CompositeQueryExpression @1:7
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:7
			                Result: ReturnResultStatement @1:7
			                  Return: ReturnStatement @1:7
			                    Body: ReturnStatementBody @1:14
			                      Asterisk: true
		`},
		{name: "named", src: "p()", want: `
			NamedProcedureCall @1:1
			  Procedure: CatalogProcedureParentAndName @1:1
			    Name: Identifier @1:1
			      Name: "p"
			      Form: regular
		`},
	})
}

func TestParseInlineProcedureCall(t *testing.T) {
	testProduction(t, (*parser).parseInlineProcedureCall, []productionCase{
		{
			name: "scoped", src: "(a, b) { RETURN * }",
			want: `
				InlineProcedureCall @1:1
				  Scope: VariableScopeClause @1:1
				    Variables: BindingVariableReferenceList @1:2
				      Variables: [2]
				        [0] BindingVariableReference @1:2
				          Variable: Identifier @1:2
				            Name: "a"
				            Form: regular
				        [1] BindingVariableReference @1:5
				          Variable: Identifier @1:5
				            Name: "b"
				            Form: regular
				  Procedure: NestedProcedureSpecification @1:8
				    Procedure: ProcedureSpecification @1:10
				      Body: ProcedureBody @1:10
				        Statements: StatementBlock @1:10
				          First: CompositeQueryStatement @1:10
				            Expression: CompositeQueryExpression @1:10
				              Primary: AmbientLinearQueryAndPrimitiveResult @1:10
				                Result: ReturnResultStatement @1:10
				                  Return: ReturnStatement @1:10
				                    Body: ReturnStatementBody @1:17
				                      Asterisk: true
			`,
		},
		{name: "scope only", src: "()", err: `1:3: syntax error: found end of input, expected "{"`},
	})
}

func TestParseVariableScopeClause(t *testing.T) {
	testProduction(t, (*parser).parseVariableScopeClause, []productionCase{
		{name: "empty", src: "( )", want: "VariableScopeClause @1:1"},
		{name: "variables", src: "(a, b)", want: `
			VariableScopeClause @1:1
			  Variables: BindingVariableReferenceList @1:2
			    Variables: [2]
			      [0] BindingVariableReference @1:2
			        Variable: Identifier @1:2
			          Name: "a"
			          Form: regular
			      [1] BindingVariableReference @1:5
			        Variable: Identifier @1:5
			          Name: "b"
			          Form: regular
		`},
		{name: "unclosed", src: "(", err: `1:2: syntax error: found end of input, expected <binding variable>`},
		{
			name: "no comma", src: "(a b)",
			err: `1:4: syntax error: found "b", expected ")"`,
		},
		{name: "not a paren", src: "{}", err: `1:1: syntax error: found "{", expected "("`},
	})
}

func TestParseBindingVariableReferenceList(t *testing.T) {
	testProduction(t, (*parser).parseBindingVariableReferenceList, []productionCase{
		{
			name: "two", src: "a, b",
			want: `
				BindingVariableReferenceList @1:1
				  Variables: [2]
				    [0] BindingVariableReference @1:1
				      Variable: Identifier @1:1
				        Name: "a"
				        Form: regular
				    [1] BindingVariableReference @1:4
				      Variable: Identifier @1:4
				        Name: "b"
				        Form: regular
			`,
		},
	})
}

func TestParseNamedProcedureCall(t *testing.T) {
	testProduction(t, (*parser).parseNamedProcedureCall, []productionCase{
		{name: "no arguments", src: "p()", want: `
			NamedProcedureCall @1:1
			  Procedure: CatalogProcedureParentAndName @1:1
			    Name: Identifier @1:1
			      Name: "p"
			      Form: regular
		`},
		{
			name: "yield", src: "p() YIELD a",
			want: `
				NamedProcedureCall @1:1
				  Procedure: CatalogProcedureParentAndName @1:1
				    Name: Identifier @1:1
				      Name: "p"
				      Form: regular
				  Yield: YieldClause @1:5
				    Items: YieldItemList @1:11
				      Items: [1]
				        [0] YieldItem @1:11
				          Name: Identifier @1:11
				            Name: "a"
				            Form: regular
			`,
		},
		{
			name: "no parens", src: "p",
			err: `1:2: syntax error: found end of input, expected "("`,
		},
		{
			name: "unclosed", src: "p(1",
			err: `1:4: syntax error: found end of input, expected ")"`,
		},
	})
}

func TestParseProcedureArgumentList(t *testing.T) {
	testProduction(t, (*parser).parseProcedureArgumentList, []productionCase{
		{
			name: "two", src: "1, $x",
			want: `
				ProcedureArgumentList @1:1
				  Arguments: [2]
				    [0] ExactNumericLiteral @1:1
				      NumberParts: NumberParts
				        Text: "1"
				        Base: 10
				        Mantissa: "1"
				    [1] DynamicParameterSpecification @1:4
				      Reference: GeneralParameterReference @1:4
				        Name: Identifier @1:5
				          Name: "x"
				          Form: extended
			`,
		},
	})
}

func TestParseProcedureArgument(t *testing.T) {
	testProduction(t, (*parser).parseProcedureArgument, []productionCase{
		{name: "value", src: "1 + 2", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: ExactNumericLiteral @1:1
			    NumberParts: NumberParts
			      Text: "1"
			      Base: 10
			      Mantissa: "1"
			  Right: ExactNumericLiteral @1:5
			    NumberParts: NumberParts
			      Text: "2"
			      Base: 10
			      Mantissa: "2"
		`},
	})
}

func TestParseGraphPatternBindingTable(t *testing.T) {
	testProduction(t, (*parser).parseGraphPatternBindingTable, []productionCase{
		{
			name: "pattern", src: "(n)",
			want: `
				GraphPatternBindingTable @1:1
				  Pattern: GraphPattern @1:1
				    Paths: PathPatternList @1:1
				      Patterns: [1]
				        [0] PathPattern @1:1
				          Expression: PathTerm @1:1
				            Factors: [1]
				              [0] PathFactor @1:1
				                Primary: NodePattern @1:1
				                  Filler: ElementPatternFiller @1:2
				                    Variable: ElementVariableDeclaration @1:2
				                      Variable: Identifier @1:2
				                        Name: "n"
				                        Form: regular
			`,
		},
		{
			name: "yield", src: "(n) YIELD n",
			want: `
				GraphPatternBindingTable @1:1
				  Pattern: GraphPattern @1:1
				    Paths: PathPatternList @1:1
				      Patterns: [1]
				        [0] PathPattern @1:1
				          Expression: PathTerm @1:1
				            Factors: [1]
				              [0] PathFactor @1:1
				                Primary: NodePattern @1:1
				                  Filler: ElementPatternFiller @1:2
				                    Variable: ElementVariableDeclaration @1:2
				                      Variable: Identifier @1:2
				                        Name: "n"
				                        Form: regular
				  Yield: GraphPatternYieldClause @1:5
				    Items: GraphPatternYieldItemList @1:11
				      Items: [1]
				        [0] ElementVariableReference @1:11
				          Reference: BindingVariableReference @1:11
				            Variable: Identifier @1:11
				              Name: "n"
				              Form: regular
			`,
		},
		{
			name: "yield no bindings", src: "(n) YIELD NO BINDINGS",
			want: `
				GraphPatternBindingTable @1:1
				  Pattern: GraphPattern @1:1
				    Paths: PathPatternList @1:1
				      Patterns: [1]
				        [0] PathPattern @1:1
				          Expression: PathTerm @1:1
				            Factors: [1]
				              [0] PathFactor @1:1
				                Primary: NodePattern @1:1
				                  Filler: ElementPatternFiller @1:2
				                    Variable: ElementVariableDeclaration @1:2
				                      Variable: Identifier @1:2
				                        Name: "n"
				                        Form: regular
				  Yield: GraphPatternYieldClause @1:5
				    Items: GraphPatternYieldItemList @1:11
				      NoBindings: true
			`,
		},
	})
}

func TestParseGraphPatternYieldClause(t *testing.T) {
	testProduction(t, (*parser).parseGraphPatternYieldClause, []productionCase{
		{name: "no bindings", src: "YIELD NO BINDINGS", want: `
			GraphPatternYieldClause @1:1
			  Items: GraphPatternYieldItemList @1:7
			    NoBindings: true
		`},
		{
			name: "items", src: "YIELD a, p",
			want: `
				GraphPatternYieldClause @1:1
				  Items: GraphPatternYieldItemList @1:7
				    Items: [2]
				      [0] ElementVariableReference @1:7
				        Reference: BindingVariableReference @1:7
				          Variable: Identifier @1:7
				            Name: "a"
				            Form: regular
				      [1] ElementVariableReference @1:10
				        Reference: BindingVariableReference @1:10
				          Variable: Identifier @1:10
				            Name: "p"
				            Form: regular
			`,
		},
		{name: "no items", src: "YIELD", err: `1:6: syntax error: found end of input, expected <binding variable>`},
		{name: "not yield", src: "NO BINDINGS", err: `1:1: syntax error: found "NO", expected YIELD`},
	})
}

func TestParseGraphPatternYieldItemList(t *testing.T) {
	testProduction(t, (*parser).parseGraphPatternYieldItemList, []productionCase{
		{name: "no bindings", src: "no bindings", want: "GraphPatternYieldItemList @1:1\n  NoBindings: true"},
		{
			// NO is not reserved: without BINDINGS after it, it is a name.
			name: "no is a name", src: "no",
			want: `
				GraphPatternYieldItemList @1:1
				  Items: [1]
				    [0] ElementVariableReference @1:1
				      Reference: BindingVariableReference @1:1
				        Variable: Identifier @1:1
				          Name: "no"
				          Form: regular
			`,
		},
		{name: "no bindings is alone", src: "NO BINDINGS, a", err: `1:12: syntax error: found ",", expected end of input`},
	})
}

// TestParseGraphPatternYieldItem pins the decision the file comment of qres.go
// states: an item is read as an element variable reference, never a path
// variable reference, since the two are spelled alike.
func TestParseGraphPatternYieldItem(t *testing.T) {
	testProduction(t, (*parser).parseGraphPatternYieldItem, []productionCase{
		{name: "variable", src: "p", want: `
			ElementVariableReference @1:1
			  Reference: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "p"
			      Form: regular
		`},
	})
}

// TestQRESBrackets pins how the variable scope clause counts its parentheses
// towards MaxDepth: one level while open, given back when closed.
func TestQRESBrackets(t *testing.T) {
	p, err := newParser([]byte("()"), []Option{MaxDepth(1)})
	mustNoError(t, err)
	p.depth = 1
	_, err = p.parseVariableScopeClause()
	mustErrorText(t, err, `1:1: syntax error: brackets nested too deep: found "("`)
	mustErrorIs(t, err, ErrTooDeep)

	p, err = newParser([]byte("()"), []Option{MaxDepth(1)})
	mustNoError(t, err)
	_, err = p.parseVariableScopeClause()
	mustNoError(t, err)
	mustEqual(t, 0, p.depth)
}

// TestQRESYieldItemAfterComma pins the third choice of qres.go's file comment:
// directly inside a select graph match, a comma after a yield item opens the
// next select graph match when what follows it is not a lone identifier.
func TestQRESYieldItemAfterComma(t *testing.T) {
	cases := []struct {
		src           string
		selectMatch   bool
		bracketsAbove int
		want          bool
	}{
		{src: ", m", selectMatch: true, want: true},
		{src: ", m WHERE", selectMatch: true, want: true},
		{src: ", `m`", selectMatch: true, want: true},
		{src: ", h MATCH", selectMatch: true, want: false},
		{src: ", h OPTIONAL", selectMatch: true, want: false},
		{src: ", s.h MATCH", selectMatch: true, want: false},
		{src: ", (h) MATCH", selectMatch: true, want: false},
		{src: ", /g MATCH", selectMatch: true, want: false},
		{src: ", CURRENT_GRAPH MATCH", selectMatch: true, want: false},
		// Outside a select graph match, a match statement may follow a yield
		// list with no comma, so the comma always goes on to an item.
		{src: ", h MATCH", want: true},
		// Inside a bracket the select graph match opened, as in an OPTIONAL
		// { ... } block, the same holds.
		{src: ", h MATCH", selectMatch: true, bracketsAbove: 1, want: true},
	}
	for _, c := range cases {
		p, err := newParser([]byte(c.src), nil)
		mustNoError(t, err)
		if c.selectMatch {
			p.selectMatchDepth = p.depth + 1
		}
		p.depth += c.bracketsAbove
		mustEqual(t, c.want, p.yieldItemAfterComma(), "%q, select match %v, brackets above %d", c.src, c.selectMatch, c.bracketsAbove)
	}
}

// TestQRESAtNestedQuerySpecification pins the second choice of qres.go's file
// comment: after FROM, { opens a nested query specification unless } or a
// field name and a colon follow it.
func TestQRESAtNestedQuerySpecification(t *testing.T) {
	for src, want := range map[string]bool{
		"{ RETURN * }":   true,
		"{ MATCH (n) }":  true,
		"{ AT /s RETURN": true,
		"{ x }":          true,
		"{ }":            false,
		"{a: 1}":         false,
		"{ `a b` : 1 }":  false,
		"RECORD {a: 1}":  false,
		"g { RETURN * }": false,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustEqual(t, want, p.atNestedQuerySpecification(), "%q", src)
	}
}
