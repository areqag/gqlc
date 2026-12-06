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
// colon>. A row that does so names the stubs it may stop at in pending, at
// their positions, and states its eventual result (productionCase). The rows
// whose input stays inside this area, the bare insert patterns, pin the whole
// tree.

func init() {
	registerArea(gateArea{name: "DML", bead: "gqlc-ie2fj.6.4", files: []string{"dml.go"}, absentRatchet: 0})
}

// stop is the text of the ErrUnimplemented for production at the position
// at, "line:col", for a row's pending list.
func stop(at, production string) string {
	return at + ": ISO production <" + production + "> is not implemented"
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
	useG := []string{stop("1:1", "use graph clause")}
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
			pending: []string{stop("1:1", "nested data-modifying procedure specification")},
			want:    "NestedDataModifyingProcedureSpecification @1:1\n",
		},
		{
			name: "focused body", src: "USE g INSERT ()", pending: useG,
			want: "FocusedLinearDataModifyingStatementBody @1:1\n  UseGraph: UseGraphClause @1:1\n",
		},
		{
			name: "focused nested", src: "USE g { INSERT () }",
			pending: append(useG[:1:1], stop("1:7", "nested data-modifying procedure specification")),
			want:    "FocusedNestedDataModifyingProcedureSpecification @1:1\n  UseGraph: UseGraphClause @1:1\n",
		},
		{name: "nothing", src: "RETURN", err: `1:1: syntax error: found "RETURN", expected <simple data-accessing statement>`},
	})
}

func TestParseFocusedLinearDataModifyingStatement(t *testing.T) {
	useG := []string{stop("1:1", "use graph clause")}
	nested := []string{useG[0], stop("1:7", "nested data-modifying procedure specification")}
	testProduction(t, (*parser).parseFocusedLinearDataModifyingStatement, []productionCase{
		{name: "body", src: "USE g INSERT ()", pending: useG, want: "FocusedLinearDataModifyingStatementBody @1:1\n"},
		{name: "nested", src: "USE g { INSERT () }", pending: nested, want: "FocusedNestedDataModifyingProcedureSpecification @1:1\n"},
		{name: "no statement", src: "USE g", pending: useG, err: `1:6: syntax error: found end of input, expected <simple data-accessing statement>`},
		{name: "no USE", src: "INSERT ()", pending: []string{stop("1:1", "use graph clause")}, errAt: "1:1"},
	})
	testProduction(t, (*parser).parseFocusedLinearDataModifyingStatementBody, []productionCase{
		{name: "insert", src: "USE g INSERT ()", pending: useG, want: `
			FocusedLinearDataModifyingStatementBody @1:1
			  UseGraph: UseGraphClause @1:1
		`},
		{name: "with result", src: "USE g INSERT () FINISH", pending: append(useG[:1:1], stop("1:17", "primitive result statement"))},
		{name: "braces", src: "USE g { INSERT () }", pending: useG, err: `1:7: syntax error: found "{", expected <simple data-accessing statement>`},
	})
	testProduction(t, (*parser).parseFocusedNestedDataModifyingProcedureSpecification, []productionCase{
		{name: "nested", src: "USE g { INSERT () }", pending: nested, want: `
			FocusedNestedDataModifyingProcedureSpecification @1:1
			  UseGraph: UseGraphClause @1:1
		`},
		{name: "no braces", src: "USE g INSERT ()", pending: append(useG[:1:1], stop("1:7", "nested data-modifying procedure specification")), errAt: "1:7"},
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
			pending: []string{stop("1:1", "nested data-modifying procedure specification")},
			want:    "NestedDataModifyingProcedureSpecification @1:1\n",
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
			pending: []string{stop("1:11", "primitive result statement")},
			want:    "AmbientLinearDataModifyingStatementBody @1:1\n",
		},
		{
			name: "return", src: "INSERT () RETURN *",
			pending: []string{stop("1:11", "primitive result statement")},
			want:    "AmbientLinearDataModifyingStatementBody @1:1\n",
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
			pending: []string{stop("1:1", "simple query statement")},
			want:    "SimpleLinearDataAccessingStatement @1:1\n  Statements: [2]\n",
		},
		{
			name: "insert then call", src: "INSERT () CALL p()",
			pending: []string{stop("1:11", "call procedure statement")},
			want:    "SimpleLinearDataAccessingStatement @1:1\n  Statements: [2]\n",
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
			pending: []string{stop("1:1", "call procedure statement")},
			want:    "CallDataModifyingProcedureStatement @1:1\n  Call: CallProcedureStatement @1:1\n",
		},
		{
			name: "optional call is data-modifying", src: "OPTIONAL CALL p()",
			pending: []string{stop("1:1", "call procedure statement")},
			want:    "CallDataModifyingProcedureStatement @1:1\n",
		},
		{
			name: "query", src: "MATCH ()",
			pending: []string{stop("1:1", "simple query statement")},
		},
		{
			name: "optional match is a query", src: "OPTIONAL MATCH ()",
			pending: []string{stop("1:1", "simple query statement")},
		},
		{name: "result", src: "RETURN 1", err: `1:1: syntax error: found "RETURN", expected <simple data-accessing statement>`},
	})
}

func TestParseSimpleDataModifyingStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleDataModifyingStatement, []productionCase{
		{name: "primitive", src: "INSERT ()", want: insertEmptyNode},
		{
			name: "call", src: "CALL p()",
			pending: []string{stop("1:1", "call procedure statement")},
			want:    "CallDataModifyingProcedureStatement @1:1\n",
		},
		{name: "query", src: "MATCH ()", err: `1:1: syntax error: found "MATCH", expected <simple data-modifying statement>`},
	})
	testProduction(t, (*parser).parsePrimitiveDataModifyingStatement, []productionCase{
		{name: "insert", src: "INSERT ()", want: insertEmptyNode},
		{name: "set", src: "SET n:L", pending: []string{stop("1:5", "binding variable reference"), stop("1:6", "is or colon")}, want: "SetStatement @1:1\n"},
		{name: "remove", src: "REMOVE n:L", pending: []string{stop("1:8", "binding variable reference"), stop("1:9", "is or colon")}, want: "RemoveStatement @1:1\n"},
		{name: "delete", src: "DELETE n", pending: []string{stop("1:8", "value expression"), stop("1:8", "binding variable reference")}, want: "DeleteStatement @1:1\n"},
		{name: "detach delete", src: "DETACH DELETE n", pending: []string{stop("1:15", "value expression"), stop("1:15", "binding variable reference")}, want: "DeleteStatement @1:1\n  Mode: DETACH\n"},
		{name: "nodetach delete", src: "NODETACH DELETE n", pending: []string{stop("1:17", "value expression"), stop("1:17", "binding variable reference")}, want: "DeleteStatement @1:1\n  Mode: NODETACH\n"},
		{name: "call", src: "CALL p()", err: `1:1: syntax error: found "CALL", expected INSERT, SET, REMOVE, DELETE, DETACH or NODETACH`},
	})
	testProduction(t, (*parser).parseCallDataModifyingProcedureStatement, []productionCase{
		{
			name: "call", src: "CALL p()",
			pending: []string{stop("1:1", "call procedure statement")},
			want:    "CallDataModifyingProcedureStatement @1:1\n  Call: CallProcedureStatement @1:1\n",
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
			pending: []string{
				stop("1:9", "element variable declaration"), stop("1:13", "element variable declaration"),
				stop("1:14", "is or colon"), stop("1:15", "label set specification"),
				stop("1:20", "element variable declaration"), stop("1:22", "is or colon"),
				stop("1:25", "label set specification"), stop("1:29", "element property specification"),
				stop("1:33", "value expression"), stop("1:33", "binding variable reference"),
			},
			want: `
				InsertStatement @1:1
				  Pattern: InsertGraphPattern @1:8
				    Paths: [1]
				      [0] InsertPathPattern @1:8
				        Nodes: [2]
				          [0] InsertNodePattern @1:8
				            Filler: InsertElementPatternFiller @1:9
				              Variable: ElementVariableDeclaration @1:9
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
		{name: "variable", src: "(n)", pending: []string{stop("1:2", "element variable declaration")}, want: "InsertNodePattern @1:1\n  Filler: InsertElementPatternFiller @1:2\n"},
		{name: "temp variable", src: "(TEMP n)", pending: []string{stop("1:2", "element variable declaration")}, want: "InsertNodePattern @1:1\n  Filler: InsertElementPatternFiller @1:2\n"},
		{name: "two variables", src: "(n m)", pending: []string{stop("1:2", "element variable declaration")}, err: `1:4: syntax error: found "m", expected ")"`},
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
		{name: "labelled", src: "<-[:R]-", pending: []string{stop("1:4", "is or colon"), stop("1:5", "label set specification")}, want: "InsertEdgePointingLeft @1:1\n  Filler: InsertElementPatternFiller @1:4\n"},
		{name: "wrong close", src: "<-[]->", err: `1:4: syntax error: found "]->", expected <insert element pattern filler> or "]-"`},
	})
	testProduction(t, (*parser).parseInsertEdgePointingRight, []productionCase{
		{name: "variable", src: "-[e]->", pending: []string{stop("1:3", "element variable declaration")}, want: "InsertEdgePointingRight @1:1\n  Filler: InsertElementPatternFiller @1:3\n"},
		{name: "wrong close", src: "-[]~", err: `1:3: syntax error: found "]~", expected <insert element pattern filler> or "]->"`},
	})
	testProduction(t, (*parser).parseInsertEdgeUndirected, []productionCase{
		{name: "properties", src: "~[{k: v}]~", pending: []string{stop("1:3", "element property specification"), stop("1:7", "value expression"), stop("1:7", "binding variable reference")}, want: "InsertEdgeUndirected @1:1\n  Filler: InsertElementPatternFiller @1:3\n"},
		{name: "unclosed", src: "~[", err: `1:3: syntax error: found end of input, expected <insert element pattern filler> or "]~"`},
	})
}

func TestParseInsertElementPatternFiller(t *testing.T) {
	testProduction(t, (*parser).parseInsertElementPatternFiller, []productionCase{
		{
			name: "variable", src: "n",
			pending: []string{stop("1:1", "element variable declaration")},
			want:    "InsertElementPatternFiller @1:1\n  Variable: ElementVariableDeclaration @1:1\n",
		},
		{
			name: "labels", src: "IS L",
			pending: []string{stop("1:1", "is or colon"), stop("1:4", "label set specification")},
			want:    "InsertElementPatternFiller @1:1\n  LabelsAndProperties: LabelAndPropertySetSpecification @1:1\n",
		},
		{
			name: "variable and labels", src: "n:L",
			pending: []string{stop("1:1", "element variable declaration"), stop("1:2", "is or colon"), stop("1:3", "label set specification")},
		},
		{name: "neither", src: ")", err: `1:1: syntax error: found ")", expected <element variable declaration> or <label and property set specification>`},
	})
	testProduction(t, (*parser).parseLabelAndPropertySetSpecification, []productionCase{
		{
			name: "labels", src: ":L&M",
			pending: []string{stop("1:1", "is or colon"), stop("1:2", "label set specification")},
			want:    "LabelAndPropertySetSpecification @1:1\n  IsOrColon: IsOrColon @1:1\n",
		},
		{
			name: "labels and properties", src: "IS L {k: v}",
			pending: []string{stop("1:1", "is or colon"), stop("1:4", "label set specification"), stop("1:6", "element property specification"), stop("1:10", "value expression"), stop("1:10", "binding variable reference")},
		},
		{
			name: "properties", src: "{k: v}",
			pending: []string{stop("1:1", "element property specification"), stop("1:5", "value expression"), stop("1:5", "binding variable reference")},
			want:    "LabelAndPropertySetSpecification @1:1\n  Properties: ElementPropertySpecification @1:1\n",
		},
		{name: "neither", src: "n", err: `1:1: syntax error: found "n", expected IS, ":" or "{"`},
	})
}

func TestParseSetStatement(t *testing.T) {
	testProduction(t, (*parser).parseSetStatement, []productionCase{
		{
			name: "property", src: "SET n.p = v",
			pending: []string{stop("1:5", "binding variable reference"), stop("1:11", "value expression"), stop("1:11", "binding variable reference")},
			want: `
				SetStatement @1:1
				  Items: SetItemList @1:5
				    Items: [1]
				      [0] SetPropertyItem @1:5
				        Variable: BindingVariableReference @1:5
			`,
		},
		{
			name: "all properties, empty", src: "SET n = {}",
			pending: []string{stop("1:5", "binding variable reference")},
			want:    "SetStatement @1:1\n  Items: SetItemList @1:5\n    Items: [1]\n      [0] SetAllPropertiesItem @1:5\n",
		},
		{
			name: "label, two items", src: "SET n:L, m IS K",
			pending: []string{stop("1:5", "binding variable reference"), stop("1:6", "is or colon"), stop("1:10", "binding variable reference"), stop("1:12", "is or colon")},
			want:    "SetStatement @1:1\n  Items: SetItemList @1:5\n    Items: [2]\n      [0] SetLabelItem @1:5\n",
		},
		{name: "no item", src: "SET", pending: []string{stop("1:4", "binding variable reference")}, errAt: "1:4"},
		{
			name: "not an item", src: "SET n + 1",
			pending: []string{stop("1:5", "binding variable reference")},
			err:     `1:7: syntax error: found "+", expected ".", "=", IS or ":"`,
		},
	})
	testProduction(t, (*parser).parseSetItemList, []productionCase{
		{
			name: "two", src: "n.p = v, m = {}",
			pending: []string{stop("1:1", "binding variable reference"), stop("1:7", "value expression"), stop("1:7", "binding variable reference"), stop("1:10", "binding variable reference")},
		},
		{name: "trailing comma", src: "n = {},", pending: []string{stop("1:1", "binding variable reference"), stop("1:8", "binding variable reference")}, errAt: "1:8"},
	})
	testProduction(t, (*parser).parseSetItem, []productionCase{
		{name: "property", src: "n.p = v", pending: []string{stop("1:1", "binding variable reference"), stop("1:7", "value expression"), stop("1:7", "binding variable reference")}, want: "SetPropertyItem @1:1\n"},
		{name: "all properties", src: "n = {}", pending: []string{stop("1:1", "binding variable reference")}, want: "SetAllPropertiesItem @1:1\n"},
		{name: "label", src: "n IS L", pending: []string{stop("1:1", "binding variable reference"), stop("1:3", "is or colon")}, want: "SetLabelItem @1:1\n"},
	})
	testProduction(t, (*parser).parseSetPropertyItem, []productionCase{
		{name: "property", src: "n.p = v", pending: []string{stop("1:1", "binding variable reference"), stop("1:7", "value expression"), stop("1:7", "binding variable reference")}, want: `
			SetPropertyItem @1:1
			  Variable: BindingVariableReference @1:1
		`},
		{name: "no period", src: "n = v", pending: []string{stop("1:1", "binding variable reference")}, err: `1:3: syntax error: found "=", expected "."`},
		{name: "no equals", src: "n.p v", pending: []string{stop("1:1", "binding variable reference")}, err: `1:5: syntax error: found "v", expected "="`},
		{name: "reserved property name", src: "n.SET = v", pending: []string{stop("1:1", "binding variable reference")}, err: `1:3: syntax error: found "SET", expected <property name>`},
	})
	testProduction(t, (*parser).parseSetAllPropertiesItem, []productionCase{
		{name: "empty", src: "n = {}", pending: []string{stop("1:1", "binding variable reference")}, want: `
			SetAllPropertiesItem @1:1
			  Variable: BindingVariableReference @1:1
		`},
		{
			name: "pairs", src: "n = {k: v}",
			pending: []string{stop("1:1", "binding variable reference"), stop("1:6", "property key value pair list"), stop("1:9", "value expression"), stop("1:9", "binding variable reference")},
		},
		{name: "unclosed", src: "n = {", pending: []string{stop("1:1", "binding variable reference"), stop("1:6", "property key value pair list")}, errAt: "1:6"},
		{name: "no braces", src: "n = v", pending: []string{stop("1:1", "binding variable reference")}, err: `1:5: syntax error: found "v", expected "{"`},
		{name: "one level deep", src: "n = {}", opts: []Option{MaxDepth(1)}, pending: []string{stop("1:1", "binding variable reference")}},
	})
	testProduction(t, (*parser).parseSetLabelItem, []productionCase{
		{name: "IS", src: "n IS L", pending: []string{stop("1:1", "binding variable reference"), stop("1:3", "is or colon")}, want: `
			SetLabelItem @1:1
			  Variable: BindingVariableReference @1:1
		`},
		{name: "not a label", src: "n.p", pending: []string{stop("1:1", "binding variable reference")}, err: `1:2: syntax error: found ".", expected IS or ":"`},
	})
}

func TestParseRemoveStatement(t *testing.T) {
	testProduction(t, (*parser).parseRemoveStatement, []productionCase{
		{
			name: "property and label", src: "REMOVE n.p, n:L",
			pending: []string{stop("1:8", "binding variable reference"), stop("1:13", "binding variable reference"), stop("1:14", "is or colon")},
			want: `
				RemoveStatement @1:1
				  Items: RemoveItemList @1:8
				    Items: [2]
				      [0] RemovePropertyItem @1:8
				        Variable: BindingVariableReference @1:8
			`,
		},
		{name: "no item", src: "REMOVE", pending: []string{stop("1:7", "binding variable reference")}, errAt: "1:7"},
	})
	testProduction(t, (*parser).parseRemoveItemList, []productionCase{
		{name: "one", src: "n.p", pending: []string{stop("1:1", "binding variable reference")}, want: "RemoveItemList @1:1\n  Items: [1]\n    [0] RemovePropertyItem @1:1\n"},
	})
	testProduction(t, (*parser).parseRemoveItem, []productionCase{
		{name: "property", src: "n.p", pending: []string{stop("1:1", "binding variable reference")}, want: "RemovePropertyItem @1:1\n"},
		{name: "label", src: "n IS L", pending: []string{stop("1:1", "binding variable reference"), stop("1:3", "is or colon")}, want: "RemoveLabelItem @1:1\n"},
		{name: "neither", src: "n = 1", pending: []string{stop("1:1", "binding variable reference")}, err: `1:3: syntax error: found "=", expected ".", IS or ":"`},
	})
	testProduction(t, (*parser).parseRemovePropertyItem, []productionCase{
		{name: "property", src: "n.p", pending: []string{stop("1:1", "binding variable reference")}, want: "RemovePropertyItem @1:1\n  Variable: BindingVariableReference @1:1\n"},
		{name: "no name", src: "n.", pending: []string{stop("1:1", "binding variable reference")}, err: `1:3: syntax error: found end of input, expected <property name>`},
	})
	testProduction(t, (*parser).parseRemoveLabelItem, []productionCase{
		{name: "colon", src: "n:L", pending: []string{stop("1:1", "binding variable reference"), stop("1:2", "is or colon")}, want: "RemoveLabelItem @1:1\n  Variable: BindingVariableReference @1:1\n"},
		{name: "not a label", src: "n.p", pending: []string{stop("1:1", "binding variable reference")}, err: `1:2: syntax error: found ".", expected IS or ":"`},
	})
}

func TestParseDeleteStatement(t *testing.T) {
	testProduction(t, (*parser).parseDeleteStatement, []productionCase{
		{
			name: "detach, two items", src: "DETACH DELETE x, y",
			pending: []string{stop("1:15", "value expression"), stop("1:15", "binding variable reference"), stop("1:18", "value expression"), stop("1:18", "binding variable reference")},
			want: `
				DeleteStatement @1:1
				  Mode: DETACH
				  Items: DeleteItemList @1:15
				    Items: [2]
				      [0] DeleteItem @1:15
			`,
		},
		{
			name: "plain", src: "delete x",
			pending: []string{stop("1:8", "value expression"), stop("1:8", "binding variable reference")},
			want:    "DeleteStatement @1:1\n  Items: DeleteItemList @1:8\n",
		},
		{name: "DETACH alone", src: "DETACH x", err: `1:8: syntax error: found "x", expected DELETE`},
		{name: "both", src: "DETACH NODETACH DELETE x", err: `1:8: syntax error: found "NODETACH", expected DELETE`},
	})
	testProduction(t, (*parser).parseDeleteItemList, []productionCase{
		{name: "one", src: "x", pending: []string{stop("1:1", "value expression"), stop("1:1", "binding variable reference")}, want: "DeleteItemList @1:1\n  Items: [1]\n    [0] DeleteItem @1:1\n"},
	})
	testProduction(t, (*parser).parseDeleteItem, []productionCase{
		{name: "one", src: "x", pending: []string{stop("1:1", "value expression"), stop("1:1", "binding variable reference")}, want: "DeleteItem @1:1\n"},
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
