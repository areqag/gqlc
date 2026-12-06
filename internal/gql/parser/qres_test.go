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

// qresStop is the text of the ErrUnimplemented another area's stub returns at
// at ("line:col") for production: a pending stop (productionCase).
func qresStop(at, production string) string {
	return at + ": ISO production <" + production + "> is not implemented"
}

func TestParseAtSchemaClause(t *testing.T) {
	testProduction(t, (*parser).parseAtSchemaClause, []productionCase{
		{name: "schema", src: "AT /s", pending: []string{qresStop("1:4", "schema reference")}, want: "AtSchemaClause @1:1\n"},
		{name: "no schema", src: "AT", pending: []string{qresStop("1:3", "schema reference")}, errAt: "1:3"},
		{name: "not at", src: "IN /s", err: `1:1: syntax error: found "IN", expected AT`},
	})
}

func TestParseUseGraphClause(t *testing.T) {
	testProduction(t, (*parser).parseUseGraphClause, []productionCase{
		{name: "graph", src: "use g", pending: []string{qresStop("1:5", "graph expression")}, want: "UseGraphClause @1:1\n"},
		{name: "no graph", src: "USE", pending: []string{qresStop("1:4", "graph expression")}, errAt: "1:4"},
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
			pending: []string{qresStop("1:10", "order by and page statement")},
			want: `
				ReturnResultStatement @1:1
				  Return: ReturnStatement @1:1
				    Body: ReturnStatementBody @1:8
				      Asterisk: true`,
		},
		{name: "offset", src: "RETURN * OFFSET 1", pending: []string{qresStop("1:10", "order by and page statement")}},
		{name: "skip", src: "RETURN * SKIP 1", pending: []string{qresStop("1:10", "order by and page statement")}},
		{name: "limit", src: "RETURN * LIMIT 1", pending: []string{qresStop("1:10", "order by and page statement")}},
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
		{name: "no body", src: "RETURN", pending: []string{qresStop("1:7", "aggregating value expression")}, errAt: "1:7"},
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
			pending: []string{qresStop("1:1", "aggregating value expression")},
			want: `
				ReturnStatementBody @1:1
				  Items: ReturnItemList @1:1
				    Items: [2]
				      [0] ReturnItem @1:1`,
		},
		{
			// NO is not reserved: without BINDINGS after it, it is a name.
			name: "no is a name", src: "no",
			pending: []string{qresStop("1:1", "aggregating value expression")},
			want: `
				ReturnStatementBody @1:1
				  Items: ReturnItemList @1:1
				    Items: [1]
				      [0] ReturnItem @1:1`,
		},
		{
			name: "distinct asterisk", src: "DISTINCT *",
			pending: []string{qresStop("1:1", "set quantifier")},
			want: `
				ReturnStatementBody @1:1
				  Quantifier: SetQuantifier @1:1`,
		},
		{
			name: "all items", src: "ALL x",
			pending: []string{qresStop("1:1", "set quantifier"), qresStop("1:5", "aggregating value expression")},
		},
		{
			name: "group by", src: "* GROUP BY a",
			pending: []string{qresStop("1:3", "group by clause")},
			want: `
				ReturnStatementBody @1:1
				  Asterisk: true
				  GroupBy: GroupByClause @1:3`,
		},
		{name: "asterisk takes no alias", src: "* AS x", err: `1:3: syntax error: found "AS", expected end of input`},
		{name: "asterisk is alone", src: "*, x", err: `1:2: syntax error: found ",", expected end of input`},
		{name: "no bindings takes no group by", src: "NO BINDINGS GROUP BY a", err: `1:13: syntax error: found "GROUP", expected end of input`},
		{name: "no alone", src: "NO", pending: []string{qresStop("1:1", "aggregating value expression")}},
	})
}

func TestParseReturnItemList(t *testing.T) {
	testProduction(t, (*parser).parseReturnItemList, []productionCase{
		{
			name: "items", src: "a, b",
			pending: []string{qresStop("1:1", "aggregating value expression"), qresStop("1:4", "aggregating value expression")},
			want:    "ReturnItemList @1:1\n  Items: [2]\n    [0] ReturnItem @1:1\n",
		},
		{
			name: "trailing comma", src: "a,",
			pending: []string{qresStop("1:1", "aggregating value expression"), qresStop("1:3", "aggregating value expression")},
			errAt:   "1:3",
		},
	})
}

func TestParseReturnItem(t *testing.T) {
	testProduction(t, (*parser).parseReturnItem, []productionCase{
		{name: "bare", src: "a", pending: []string{qresStop("1:1", "aggregating value expression")}, want: "ReturnItem @1:1\n"},
		{name: "alias", src: "a AS b", pending: []string{qresStop("1:1", "aggregating value expression")}},
		{
			name: "alias without name", src: "a AS",
			pending: []string{qresStop("1:1", "aggregating value expression")},
			err:     `1:5: syntax error: found end of input, expected <identifier>`,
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
			pending: []string{qresStop("1:8", "aggregating value expression")},
			want: `
				SelectStatement @1:1
				  Items: SelectItemList @1:8
				    Items: [2]
				      [0] SelectItem @1:8`,
		},
		{
			name: "distinct", src: "SELECT DISTINCT x",
			pending: []string{qresStop("1:8", "set quantifier"), qresStop("1:17", "aggregating value expression")},
			want:    "SelectStatement @1:1\n  Quantifier: SetQuantifier @1:8",
		},
		{
			name: "from nested query", src: "SELECT * FROM { RETURN * }",
			pending: []string{qresStop("1:15", "nested query specification")},
			want: `
				SelectStatement @1:1
				  Asterisk: true
				  Body: SelectStatementBody @1:10
				    Query: NestedQuerySpecification @1:15`,
		},
		{
			name: "from graph match", src: "SELECT * FROM g MATCH (n)",
			pending: []string{qresStop("1:15", "graph expression"), qresStop("1:17", "match statement")},
			want: `
				SelectStatement @1:1
				  Asterisk: true
				  Body: SelectStatementBody @1:10
				    Matches: SelectGraphMatchList @1:15
				      Matches: [1]
				        [0] SelectGraphMatch @1:15`,
		},
		{
			name: "every clause", src: "SELECT * FROM g MATCH (n) WHERE a GROUP BY a HAVING b ORDER BY a OFFSET 1 LIMIT 2",
			pending: []string{
				qresStop("1:15", "graph expression"), qresStop("1:17", "match statement"),
				qresStop("1:27", "where clause"), qresStop("1:35", "group by clause"),
				qresStop("1:53", "search condition"), qresStop("1:55", "order by clause"),
				qresStop("1:66", "offset clause"), qresStop("1:75", "limit clause"),
			},
		},
		{
			name: "skip", src: "SELECT * FROM { RETURN * } SKIP 1",
			pending: []string{qresStop("1:15", "nested query specification"), qresStop("1:28", "offset clause")},
		},
		{
			name: "clauses out of order", src: "SELECT * FROM g MATCH (n) LIMIT 1 WHERE a",
			pending: []string{qresStop("1:15", "graph expression"), qresStop("1:17", "match statement"), qresStop("1:27", "limit clause")},
			err:     `1:35: syntax error: found "WHERE", expected end of input`,
		},
		{
			// m is a yield item: WHERE follows it, which no graph expression
			// does before its match statement.
			name: "yield items go on", src: "SELECT * FROM g MATCH (n) YIELD n, m WHERE m.x = 1",
			pending: []string{qresStop("1:17", "match statement")},
		},
		{name: "where needs from", src: "SELECT * WHERE a", err: `1:10: syntax error: found "WHERE", expected end of input`},
		{name: "having needs from", src: "SELECT * HAVING a", err: `1:10: syntax error: found "HAVING", expected end of input`},
		{name: "no items", src: "SELECT", pending: []string{qresStop("1:7", "aggregating value expression")}, errAt: "1:7"},
		{name: "not select", src: "RETURN *", err: `1:1: syntax error: found "RETURN", expected SELECT`},
	})
}

func TestParseSelectItemList(t *testing.T) {
	testProduction(t, (*parser).parseSelectItemList, []productionCase{
		{
			name: "items", src: "a, b",
			pending: []string{qresStop("1:1", "aggregating value expression"), qresStop("1:4", "aggregating value expression")},
			want:    "SelectItemList @1:1\n  Items: [2]\n    [0] SelectItem @1:1\n",
		},
	})
}

func TestParseSelectItem(t *testing.T) {
	testProduction(t, (*parser).parseSelectItem, []productionCase{
		{name: "bare", src: "a", pending: []string{qresStop("1:1", "aggregating value expression")}, want: "SelectItem @1:1\n"},
		{name: "alias", src: "a AS b", pending: []string{qresStop("1:1", "aggregating value expression")}},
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
		{name: "condition", src: "HAVING a", pending: []string{qresStop("1:8", "search condition")}, want: "HavingClause @1:1\n"},
		{name: "no condition", src: "HAVING", pending: []string{qresStop("1:7", "search condition")}, errAt: "1:7"},
		{name: "not having", src: "WHERE a", err: `1:1: syntax error: found "WHERE", expected HAVING`},
	})
}

func TestParseSelectStatementBody(t *testing.T) {
	testProduction(t, (*parser).parseSelectStatementBody, []productionCase{
		{
			name: "nested query", src: "FROM { RETURN * }",
			pending: []string{qresStop("1:6", "nested query specification")},
			want:    "SelectStatementBody @1:1\n  Query: NestedQuerySpecification @1:6",
		},
		{
			name: "graph and nested query", src: "FROM g { RETURN * }",
			pending: []string{qresStop("1:6", "graph expression"), qresStop("1:8", "nested query specification")},
			want: `
				SelectStatementBody @1:1
				  Query: GraphQuerySpecification @1:6`,
		},
		{
			name: "graph matches", src: "FROM g MATCH (n), h MATCH (m)",
			pending: []string{
				qresStop("1:6", "graph expression"), qresStop("1:8", "match statement"),
				qresStop("1:19", "graph expression"), qresStop("1:21", "match statement"),
			},
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [2]
				      [0] SelectGraphMatch @1:6`,
		},
		{
			name: "three graph matches", src: "FROM g MATCH (n), h MATCH (m), k MATCH (o)",
			pending: []string{qresStop("1:8", "match statement")},
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [3]`,
		},
		{
			// A record constructor opens with { and a field name and a colon,
			// which no query specification does: the graph expression reads it.
			name: "record graph", src: "FROM {a: 1} MATCH (n)",
			pending: []string{qresStop("1:6", "object expression primary")},
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [1]`,
		},
		{
			name: "empty record graph", src: "FROM {} MATCH (n)",
			pending: []string{qresStop("1:6", "object expression primary")},
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6`,
		},
		{
			// The comma after the yield item n opens the next select graph
			// match: h is a graph expression, since MATCH follows it.
			name: "yield comma opens a match", src: "FROM g MATCH (n) YIELD n, h MATCH (m)",
			pending: []string{qresStop("1:8", "match statement")},
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [2]`,
		},
		{
			name: "yield comma opens a match on a parent", src: "FROM g MATCH (n) YIELD n, s.h OPTIONAL MATCH (m)",
			pending: []string{qresStop("1:8", "match statement")},
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [2]`,
		},
		{
			// (h) is a node pattern and a parenthesized graph expression: the
			// second match is a select graph match, so PAT's path pattern list
			// stops before it (bd gqlc-ie2fj.6.7.1).
			name: "path comma opens a match", src: "FROM g MATCH (n), (h) MATCH (m)",
			pending: []string{qresStop("1:8", "match statement")},
			want: `
				SelectStatementBody @1:1
				  Matches: SelectGraphMatchList @1:6
				    Matches: [2]`,
		},
		{
			// A query specification is not a select graph match, so it takes
			// no list.
			name: "query takes no list", src: "FROM { RETURN * }, g MATCH (n)",
			pending: []string{qresStop("1:6", "nested query specification")},
			err:     `1:18: syntax error: found ",", expected end of input`,
		},
		{name: "no source", src: "FROM", pending: []string{qresStop("1:5", "graph expression")}, errAt: "1:5"},
		{name: "not from", src: "g MATCH (n)", err: `1:1: syntax error: found "g", expected FROM`},
	})
}

func TestParseSelectGraphMatchList(t *testing.T) {
	testProduction(t, (*parser).parseSelectGraphMatchList, []productionCase{
		{
			name: "two", src: "g MATCH (n), h MATCH (m)",
			pending: []string{
				qresStop("1:1", "graph expression"), qresStop("1:3", "match statement"),
				qresStop("1:14", "graph expression"), qresStop("1:16", "match statement"),
			},
			want: "SelectGraphMatchList @1:1\n  Matches: [2]\n    [0] SelectGraphMatch @1:1\n",
		},
		{
			name: "trailing comma", src: "g MATCH (n),",
			pending: []string{qresStop("1:1", "graph expression"), qresStop("1:3", "match statement"), qresStop("1:13", "graph expression")},
			errAt:   "1:13",
		},
	})
}

func TestParseSelectGraphMatch(t *testing.T) {
	testProduction(t, (*parser).parseSelectGraphMatch, []productionCase{
		{
			name: "match", src: "g OPTIONAL MATCH (n)",
			pending: []string{qresStop("1:1", "graph expression"), qresStop("1:3", "match statement")},
			want:    "SelectGraphMatch @1:1\n",
		},
	})
}

func TestParseSelectQuerySpecification(t *testing.T) {
	testProduction(t, (*parser).parseSelectQuerySpecification, []productionCase{
		{
			name: "nested", src: "{ RETURN * }",
			pending: []string{qresStop("1:1", "nested query specification")},
			want:    "NestedQuerySpecification @1:1",
		},
		{
			name: "graph and nested", src: "g { RETURN * }",
			pending: []string{qresStop("1:1", "graph expression"), qresStop("1:3", "nested query specification")},
			want:    "GraphQuerySpecification @1:1\n",
		},
	})
}

func TestParseCallProcedureStatement(t *testing.T) {
	testProduction(t, (*parser).parseCallProcedureStatement, []productionCase{
		{
			name: "inline", src: "CALL () { RETURN * }",
			pending: []string{qresStop("1:9", "nested procedure specification")},
			want: `
				CallProcedureStatement @1:1
				  Call: InlineProcedureCall @1:6
				    Scope: VariableScopeClause @1:6
				    Procedure: NestedProcedureSpecification @1:9`,
		},
		{
			name: "optional", src: "OPTIONAL CALL { RETURN * }",
			pending: []string{qresStop("1:15", "nested procedure specification")},
			want: `
				CallProcedureStatement @1:1
				  Optional: true
				  Call: InlineProcedureCall @1:15
				    Procedure: NestedProcedureSpecification @1:15`,
		},
		{
			name: "named", src: "CALL p(1, 2) YIELD a",
			pending: []string{
				qresStop("1:6", "procedure reference"), qresStop("1:8", "value expression"),
				qresStop("1:11", "value expression"), qresStop("1:14", "yield clause"),
			},
			want: `
				CallProcedureStatement @1:1
				  Call: NamedProcedureCall @1:6`,
		},
		{name: "no procedure", src: "CALL", pending: []string{qresStop("1:5", "procedure reference")}, errAt: "1:5"},
		{name: "optional match", src: "OPTIONAL MATCH (n)", err: `1:10: syntax error: found "MATCH", expected CALL`},
		{name: "not call", src: "RETURN *", err: `1:1: syntax error: found "RETURN", expected CALL`},
	})
}

func TestParseProcedureCall(t *testing.T) {
	testProduction(t, (*parser).parseProcedureCall, []productionCase{
		{name: "nested", src: "{ RETURN * }", pending: []string{qresStop("1:1", "nested procedure specification")}, want: "InlineProcedureCall @1:1\n"},
		{name: "scoped", src: "(a) { RETURN * }", pending: []string{qresStop("1:2", "binding variable reference"), qresStop("1:5", "nested procedure specification")}, want: "InlineProcedureCall @1:1\n  Scope: VariableScopeClause @1:1\n"},
		{name: "named", src: "p()", pending: []string{qresStop("1:1", "procedure reference")}, want: "NamedProcedureCall @1:1\n"},
	})
}

func TestParseInlineProcedureCall(t *testing.T) {
	testProduction(t, (*parser).parseInlineProcedureCall, []productionCase{
		{
			name: "scoped", src: "(a, b) { RETURN * }",
			pending: []string{qresStop("1:2", "binding variable reference"), qresStop("1:5", "binding variable reference"), qresStop("1:8", "nested procedure specification")},
			want: `
				InlineProcedureCall @1:1
				  Scope: VariableScopeClause @1:1
				    Variables: BindingVariableReferenceList @1:2
				      Variables: [2]`,
		},
		{name: "scope only", src: "()", pending: []string{qresStop("1:3", "nested procedure specification")}, errAt: "1:3"},
	})
}

func TestParseVariableScopeClause(t *testing.T) {
	testProduction(t, (*parser).parseVariableScopeClause, []productionCase{
		{name: "empty", src: "( )", want: "VariableScopeClause @1:1"},
		{name: "variables", src: "(a, b)", pending: []string{qresStop("1:2", "binding variable reference"), qresStop("1:5", "binding variable reference")}},
		{name: "unclosed", src: "(", pending: []string{qresStop("1:2", "binding variable reference")}, errAt: "1:2"},
		{
			name: "no comma", src: "(a b)",
			pending: []string{qresStop("1:2", "binding variable reference")},
			err:     `1:4: syntax error: found "b", expected ")"`,
		},
		{name: "not a paren", src: "{}", err: `1:1: syntax error: found "{", expected "("`},
	})
}

func TestParseBindingVariableReferenceList(t *testing.T) {
	testProduction(t, (*parser).parseBindingVariableReferenceList, []productionCase{
		{
			name: "two", src: "a, b",
			pending: []string{qresStop("1:1", "binding variable reference"), qresStop("1:4", "binding variable reference")},
			want:    "BindingVariableReferenceList @1:1\n  Variables: [2]\n",
		},
	})
}

func TestParseNamedProcedureCall(t *testing.T) {
	testProduction(t, (*parser).parseNamedProcedureCall, []productionCase{
		{name: "no arguments", src: "p()", pending: []string{qresStop("1:1", "procedure reference")}, want: "NamedProcedureCall @1:1\n"},
		{
			name: "yield", src: "p() YIELD a",
			pending: []string{qresStop("1:1", "procedure reference"), qresStop("1:5", "yield clause")},
		},
		{
			name: "no parens", src: "p",
			pending: []string{qresStop("1:1", "procedure reference")},
			err:     `1:2: syntax error: found end of input, expected "("`,
		},
		{
			name: "unclosed", src: "p(1",
			pending: []string{qresStop("1:1", "procedure reference"), qresStop("1:3", "value expression")},
			err:     `1:4: syntax error: found end of input, expected ")"`,
		},
	})
}

func TestParseProcedureArgumentList(t *testing.T) {
	testProduction(t, (*parser).parseProcedureArgumentList, []productionCase{
		{
			name: "two", src: "1, $x",
			pending: []string{qresStop("1:1", "value expression"), qresStop("1:4", "value expression")},
			want:    "ProcedureArgumentList @1:1\n  Arguments: [2]\n",
		},
	})
}

func TestParseProcedureArgument(t *testing.T) {
	testProduction(t, (*parser).parseProcedureArgument, []productionCase{
		{name: "value", src: "1 + 2", pending: []string{qresStop("1:1", "value expression")}},
	})
}

func TestParseGraphPatternBindingTable(t *testing.T) {
	testProduction(t, (*parser).parseGraphPatternBindingTable, []productionCase{
		{
			name: "pattern", src: "(n)",
			pending: []string{qresStop("1:1", "graph pattern")},
			want:    "GraphPatternBindingTable @1:1\n  Pattern: GraphPattern @1:1",
		},
		{
			name: "yield", src: "(n) YIELD n",
			pending: []string{qresStop("1:1", "graph pattern"), qresStop("1:11", "element variable reference")},
		},
		{
			name: "yield no bindings", src: "(n) YIELD NO BINDINGS",
			pending: []string{qresStop("1:1", "graph pattern")},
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
			pending: []string{qresStop("1:7", "element variable reference"), qresStop("1:10", "element variable reference")},
			want: `
				GraphPatternYieldClause @1:1
				  Items: GraphPatternYieldItemList @1:7
				    Items: [2]
				      [0] ElementVariableReference @1:7`,
		},
		{name: "no items", src: "YIELD", pending: []string{qresStop("1:6", "element variable reference")}, errAt: "1:6"},
		{name: "not yield", src: "NO BINDINGS", err: `1:1: syntax error: found "NO", expected YIELD`},
	})
}

func TestParseGraphPatternYieldItemList(t *testing.T) {
	testProduction(t, (*parser).parseGraphPatternYieldItemList, []productionCase{
		{name: "no bindings", src: "no bindings", want: "GraphPatternYieldItemList @1:1\n  NoBindings: true"},
		{
			// NO is not reserved: without BINDINGS after it, it is a name.
			name: "no is a name", src: "no",
			pending: []string{qresStop("1:1", "element variable reference")},
			want:    "GraphPatternYieldItemList @1:1\n  Items: [1]\n    [0] ElementVariableReference @1:1",
		},
		{name: "no bindings is alone", src: "NO BINDINGS, a", err: `1:12: syntax error: found ",", expected end of input`},
	})
}

// TestParseGraphPatternYieldItem pins the decision the file comment of qres.go
// states: an item is read as an element variable reference, never a path
// variable reference, since the two are spelled alike.
func TestParseGraphPatternYieldItem(t *testing.T) {
	testProduction(t, (*parser).parseGraphPatternYieldItem, []productionCase{
		{name: "variable", src: "p", pending: []string{qresStop("1:1", "element variable reference")}, want: "ElementVariableReference @1:1"},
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
