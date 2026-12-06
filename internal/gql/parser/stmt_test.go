package parser

import "testing"

// Area STMT's tests, and its registration with the ISO production gate
// (gate_test.go). Area STMT owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.
//
// A row that runs on into another area pins that area's tree under its own.
// Which other area's parse function a token leads to is also pinned on
// lookahead alone: TestAtCatalogObjectParentReference (area REF),
// TestGraphExpressionAhead and TestCopyOfGraphTypeAhead.

func init() {
	registerArea(gateArea{name: "STMT", bead: "gqlc-ie2fj.2.2", files: []string{"stmt.go"}, absentRatchet: 0})
}

func TestParseCreateGraphTypeStatement(t *testing.T) {
	testProduction(t, (*parser).parseCreateGraphTypeStatement, []productionCase{
		{name: "like", src: "CREATE GRAPH TYPE t LIKE g", want: `
			CreateGraphTypeStatement @1:1
			  Name: CatalogGraphTypeParentAndName @1:19
			    Name: Identifier @1:19
			      Name: "t"
			      Form: regular
			  Source: GraphTypeSource @1:21
			    Like: GraphTypeLikeGraph @1:21
			      Graph: Identifier @1:26
			        Name: "g"
			        Form: regular
		`},
		{name: "or replace property", src: "create or replace property graph type `T` like g", want: `
			CreateGraphTypeStatement @1:1
			  OrReplace: true
			  Property: true
			  Name: CatalogGraphTypeParentAndName @1:39
			    Name: Identifier @1:39
			      Name: "T"
			      Form: accent-quoted
			  Source: GraphTypeSource @1:43
			    Like: GraphTypeLikeGraph @1:43
			      Graph: Identifier @1:48
			        Name: "g"
			        Form: regular
		`},
		{name: "if not exists", src: "CREATE PROPERTY GRAPH TYPE IF NOT EXISTS t\n  LIKE g", want: `
			CreateGraphTypeStatement @1:1
			  Property: true
			  IfNotExists: true
			  Name: CatalogGraphTypeParentAndName @1:42
			    Name: Identifier @1:42
			      Name: "t"
			      Form: regular
			  Source: GraphTypeSource @2:3
			    Like: GraphTypeLikeGraph @2:3
			      Graph: Identifier @2:8
			        Name: "g"
			        Form: regular
		`},
		{name: "type is a name", src: "CREATE GRAPH TYPE type LIKE type", want: `
			CreateGraphTypeStatement @1:1
			  Name: CatalogGraphTypeParentAndName @1:19
			    Name: Identifier @1:19
			      Name: "type"
			      Form: regular
			  Source: GraphTypeSource @1:24
			    Like: GraphTypeLikeGraph @1:24
			      Graph: Identifier @1:29
			        Name: "type"
			        Form: regular
		`},
		{name: "not create", src: "DROP GRAPH TYPE t", err: `1:1: syntax error: found "DROP", expected CREATE`},
		{name: "or without replace", src: "CREATE OR GRAPH TYPE t LIKE g", err: `1:11: syntax error: found "GRAPH", expected REPLACE`},
		{name: "no graph", src: "CREATE TYPE t LIKE g", err: `1:8: syntax error: found "TYPE", expected GRAPH`},
		{name: "no type", src: "CREATE PROPERTY GRAPH t LIKE g", err: `1:23: syntax error: found "t", expected TYPE`},
		{name: "or replace takes no if not exists", src: "CREATE OR REPLACE GRAPH TYPE IF NOT EXISTS t LIKE g", err: `1:30: syntax error: found "IF", expected <catalog graph type parent and name>`},
		{name: "if without not", src: "CREATE GRAPH TYPE IF EXISTS t LIKE g", err: `1:22: syntax error: found "EXISTS", expected NOT`},
		{name: "if not without exists", src: "CREATE GRAPH TYPE IF NOT t LIKE g", err: `1:26: syntax error: found "t", expected EXISTS`},
		{name: "no name", src: "CREATE GRAPH TYPE LIKE g", err: `1:19: syntax error: found "LIKE", expected <catalog graph type parent and name>`},
		{name: "no source", src: "CREATE GRAPH TYPE t", err: `1:20: syntax error: found end of input, expected AS, COPY, LIKE or "{"`},
		{name: "source fails", src: "CREATE GRAPH TYPE t AS {}", err: `1:25: syntax error: found "}", expected <element type specification>`},
		{name: "parent", src: "CREATE GRAPH TYPE /s/t LIKE g", want: `
			CreateGraphTypeStatement @1:1
			  Name: CatalogGraphTypeParentAndName @1:19
			    Parent: SchemaObjectParentReference @1:19
			      Schema: AbsoluteDirectorySchemaReference @1:19
			        Directory: AbsoluteDirectoryPath @1:19
			        Schema: Identifier @1:20
			          Name: "s"
			          Form: regular
			      Solidus: true
			    Name: Identifier @1:22
			      Name: "t"
			      Form: regular
			  Source: GraphTypeSource @1:24
			    Like: GraphTypeLikeGraph @1:24
			      Graph: Identifier @1:29
			        Name: "g"
			        Form: regular
		`},
		{name: "as copy of", src: "CREATE GRAPH TYPE t AS COPY OF /s/u", want: `
			CreateGraphTypeStatement @1:1
			  Name: CatalogGraphTypeParentAndName @1:19
			    Name: Identifier @1:19
			      Name: "t"
			      Form: regular
			  Source: GraphTypeSource @1:21
			    As: true
			    Copy: CopyOfGraphType @1:24
			      Reference: CatalogGraphTypeParentAndName @1:32
			        Parent: SchemaObjectParentReference @1:32
			          Schema: AbsoluteDirectorySchemaReference @1:32
			            Directory: AbsoluteDirectoryPath @1:32
			            Schema: Identifier @1:33
			              Name: "s"
			              Form: regular
			          Solidus: true
			        Name: Identifier @1:35
			          Name: "u"
			          Form: regular
		`},
		{name: "nested", src: "CREATE GRAPH TYPE t { (a) }", want: `
			CreateGraphTypeStatement @1:1
			  Name: CatalogGraphTypeParentAndName @1:19
			    Name: Identifier @1:19
			      Name: "t"
			      Form: regular
			  Source: GraphTypeSource @1:21
			    Nested: NestedGraphTypeSpecification @1:21
			      Body: ElementTypeList @1:23
			        Elements: [1]
			          [0] NodeTypePattern @1:23
			            Alias: Identifier @1:24
			              Name: "a"
			              Form: regular
		`},
		{name: "trailing", src: "CREATE GRAPH TYPE t LIKE g h", err: `1:28: syntax error: found "h", expected end of input`},
	})
}

func TestParseDropGraphTypeStatement(t *testing.T) {
	testProduction(t, (*parser).parseDropGraphTypeStatement, []productionCase{
		{name: "plain", src: "DROP GRAPH TYPE t", want: `
			DropGraphTypeStatement @1:1
			  Name: CatalogGraphTypeParentAndName @1:17
			    Name: Identifier @1:17
			      Name: "t"
			      Form: regular
		`},
		{name: "property if exists", src: "drop property graph type if exists \"t\"", want: `
			DropGraphTypeStatement @1:1
			  Property: true
			  IfExists: true
			  Name: CatalogGraphTypeParentAndName @1:36
			    Name: Identifier @1:36
			      Name: "t"
			      Form: double-quoted
		`},
		{name: "parent", src: "DROP GRAPH TYPE /s/t", want: `
			DropGraphTypeStatement @1:1
			  Name: CatalogGraphTypeParentAndName @1:17
			    Parent: SchemaObjectParentReference @1:17
			      Schema: AbsoluteDirectorySchemaReference @1:17
			        Directory: AbsoluteDirectoryPath @1:17
			        Schema: Identifier @1:18
			          Name: "s"
			          Form: regular
			      Solidus: true
			    Name: Identifier @1:20
			      Name: "t"
			      Form: regular
		`},
		{name: "not drop", src: "CREATE GRAPH TYPE t", err: `1:1: syntax error: found "CREATE", expected DROP`},
		{name: "drop takes no or replace", src: "DROP OR REPLACE GRAPH TYPE t", err: `1:6: syntax error: found "OR", expected GRAPH`},
		{name: "no type", src: "DROP GRAPH t", err: `1:12: syntax error: found "t", expected TYPE`},
		{name: "drop takes no if not exists", src: "DROP GRAPH TYPE IF NOT EXISTS t", err: `1:20: syntax error: found "NOT", expected EXISTS`},
		{name: "no name", src: "DROP GRAPH TYPE", err: `1:16: syntax error: found end of input, expected <catalog graph type parent and name>`},
		{name: "a source is not dropped", src: "DROP GRAPH TYPE t LIKE g", err: `1:19: syntax error: found "LIKE", expected end of input`},
	})
}

func TestParseGraphTypeSource(t *testing.T) {
	testProduction(t, (*parser).parseGraphTypeSource, []productionCase{
		{name: "like", src: "LIKE g", want: `
			GraphTypeSource @1:1
			  Like: GraphTypeLikeGraph @1:1
			    Graph: Identifier @1:6
			      Name: "g"
			      Form: regular
		`},
		{name: "like takes no as", src: "AS LIKE g", err: `1:4: syntax error: found "LIKE", expected COPY or "{"`},
		{name: "as alone", src: "AS", err: `1:3: syntax error: found end of input, expected COPY or "{"`},
		{name: "nested", src: "{ }", err: `1:3: syntax error: found "}", expected <element type specification>`},
		{name: "as nested", src: "as {,}", err: `1:5: syntax error: found ",", expected <element type specification>`},
		{name: "neither", src: "OF g", err: `1:1: syntax error: found "OF", expected AS, COPY, LIKE or "{"`},
		{name: "copy without of", src: "AS COPY g", err: `1:9: syntax error: found "g", expected OF`},
	})
}

func TestParseCopyOfGraphType(t *testing.T) {
	testProduction(t, (*parser).parseCopyOfGraphType, []productionCase{
		{name: "no copy", src: "OF g", err: `1:1: syntax error: found "OF", expected COPY`},
		{name: "no of", src: "COPY g", err: `1:6: syntax error: found "g", expected OF`},
		// The else-branch: what cannot open a graph type reference goes to
		// <external object reference>, which area REF reads as having no
		// syntax, so it refuses (bd gqlc-ie2fj.2.9).
		{
			name: "external object reference", src: "COPY OF 'http://example.com/t'",
			err: `1:9: syntax error: found "'http://example.com/t'", expected <external object reference>`,
		},
		{name: "graph type reference", src: "COPY OF $$p", want: `
			CopyOfGraphType @1:1
			  Reference: ReferenceParameterSpecification @1:9
			    Parameter: SubstitutedParameterReference @1:9
			      Name: Identifier @1:11
			        Name: "p"
			        Form: extended
		`},
	})
}

// TestCopyOfGraphTypeAhead pins which reference COPY OF goes on to: a graph
// type reference, area REF's, wherever a catalog graph type parent and name or a
// $$ parameter opens, and an external object reference, also area REF's,
// anywhere else.
func TestCopyOfGraphTypeAhead(t *testing.T) {
	for src, want := range map[string]bool{
		"t": true, "`t`": true, `"t"`: true, "$$p": true, "/s/t": true, "../t": true, ".t": true,
		"HOME_SCHEMA/t": true, "CURRENT_SCHEMA/t": true, "a.t": true,
		"$$p(": true, "$$p.": true,
		"'http://example.com/t'": false, "LIKE": false, "MATCH": false, "": false,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustEqual(t, want, p.atGraphTypeReference(), "%q", src)
	}
}

func TestParseGraphTypeLikeGraph(t *testing.T) {
	testProduction(t, (*parser).parseGraphTypeLikeGraph, []productionCase{
		{name: "binding variable", src: "LIKE g", want: `
			GraphTypeLikeGraph @1:1
			  Graph: Identifier @1:6
			    Name: "g"
			    Form: regular
		`},
		{name: "current graph", src: "LIKE CURRENT_GRAPH", want: `
			GraphTypeLikeGraph @1:1
			  Graph: CurrentGraph @1:6
		`},
		{name: "no like", src: "g", err: `1:1: syntax error: found "g", expected LIKE`},
	})
}

func TestParseCatalogGraphTypeParentAndName(t *testing.T) {
	testProduction(t, (*parser).parseCatalogGraphTypeParentAndName, []productionCase{
		{name: "regular", src: "t", want: `
			CatalogGraphTypeParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "t"
			    Form: regular
		`},
		{name: "delimited", src: " `my type`", want: `
			CatalogGraphTypeParentAndName @1:2
			  Name: Identifier @1:2
			    Name: "my type"
			    Form: accent-quoted
		`},
		{name: "reserved", src: "SELECT", err: `1:1: syntax error: found "SELECT", expected <catalog graph type parent and name>`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected <catalog graph type parent and name>`},
		{name: "one name only", src: "t u", err: `1:3: syntax error: found "u", expected end of input`},
	})
}

func TestParseGraphExpression(t *testing.T) {
	testProduction(t, (*parser).parseGraphExpression, []productionCase{
		{name: "object name or binding variable", src: "g", want: `
			Identifier @1:1
			  Name: "g"
			  Form: regular
		`},
		{name: "non-reserved word", src: "type", want: `
			Identifier @1:1
			  Name: "type"
			  Form: regular
		`},
		{name: "home graph", src: "HOME_GRAPH", want: `HomeGraph @1:1`},
		{name: "delimited graph name", src: "`g`", want: `
			CatalogGraphParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "g"
			    Form: accent-quoted
		`},
		{name: "catalog graph", src: "/s/g", want: `
			CatalogGraphParentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:1
			      Directory: AbsoluteDirectoryPath @1:1
			      Schema: Identifier @1:2
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:4
			    Name: "g"
			    Form: regular
		`},
		{name: "current graph", src: "current_property_graph", want: `
			CurrentGraph @1:1
			  Property: true
		`},
	})
}

// TestGraphExpressionAhead pins which <graph expression> alternative each
// token opens, and so which area's parse function it goes to: <current graph>
// and <object expression primary> are area PROC's, <graph reference> area
// CAT's, and <object name or binding variable> the foundation's.
func TestGraphExpressionAhead(t *testing.T) {
	for src, want := range map[string]string{
		"CURRENT_GRAPH":          "current graph",
		"current_property_graph": "current graph",
		"HOME_GRAPH":             "graph reference",
		"home_property_graph":    "graph reference",
		"`g`":                    "graph reference",
		`"g"`:                    "graph reference",
		"$$g":                    "graph reference",
		"/s/g":                   "graph reference",
		"../g":                   "graph reference",
		".g":                     "graph reference",
		"HOME_SCHEMA/g":          "graph reference",
		"CURRENT_SCHEMA/g":       "graph reference",
		"x.g":                    "graph reference",
		"g":                      "object name or binding variable",
		"g }":                    "object name or binding variable",
		"VARIABLE x.p":           "object expression primary",
		"(x.p)":                  "object expression primary",
		"$g":                     "object expression primary",
		"CAST(x AS STRING)":      "object expression primary",
		"[1]":                    "object expression primary",
		"1":                      "object expression primary",
		"":                       "object expression primary",
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustEqual(t, want, p.graphExpressionAhead(), "%q", src)
		mustEqual(t, 1, p.pos().Column, "%q: graphExpressionAhead consumes nothing", src)
	}
}

func TestParseTyped(t *testing.T) {
	testProduction(t, (*parser).parseTyped, []productionCase{
		{name: "double colon", src: "::", want: `
			Typed @1:1
		`},
		{name: "keyword", src: " typed", want: `
			Typed @1:2
			  Keyword: true
		`},
		{name: "single colon", src: ":", err: `1:1: syntax error: found ":", expected "::" or TYPED`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected "::" or TYPED`},
	})
}
