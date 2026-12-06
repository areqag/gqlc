package parser

import (
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area CAT's tests, and its registration with the ISO production gate
// (gate_test.go). Area CAT owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "CAT", bead: "gqlc-ie2fj.6.3", files: []string{"cat.go"}, absentRatchet: 0})
}

func TestParseLinearCatalogModifyingStatement(t *testing.T) {
	testProduction(t, (*parser).parseLinearCatalogModifyingStatement, []productionCase{
		{name: "one", src: "DROP GRAPH g", want: `
			LinearCatalogModifyingStatement @1:1
			  Statements: [1]
			    [0] DropGraphStatement @1:1
			      Graph: CatalogGraphParentAndName @1:12
			        Name: Identifier @1:12
			          Name: "g"
			          Form: regular
		`},
		{name: "two", src: "CREATE GRAPH g ANY\nDROP GRAPH h", want: `
			LinearCatalogModifyingStatement @1:1
			  Statements: [2]
			    [0] CreateGraphStatement @1:1
			      Graph: CatalogGraphParentAndName @1:14
			        Name: Identifier @1:14
			          Name: "g"
			          Form: regular
			      Open: OpenGraphType @1:16
			    [1] DropGraphStatement @2:1
			      Graph: CatalogGraphParentAndName @2:12
			        Name: Identifier @2:12
			          Name: "h"
			          Form: regular
		`},
		{name: "stops before a query", src: "DROP GRAPH g MATCH", err: `1:14: syntax error: found "MATCH", expected end of input`},
		{name: "second fails", src: "DROP GRAPH g DROP", err: `1:18: syntax error: found end of input, expected SCHEMA, PROPERTY or GRAPH`},
	})
	testProduction(t, (*parser).parseLinearCatalogModifyingStatement, []productionCase{
		{name: "then call", src: "DROP GRAPH g CALL p()", want: `
			LinearCatalogModifyingStatement @1:1
			  Statements: [2]
			    [0] DropGraphStatement @1:1
			      Graph: CatalogGraphParentAndName @1:12
			        Name: Identifier @1:12
			          Name: "g"
			          Form: regular
			    [1] CallCatalogModifyingProcedureStatement @1:14
			      Call: CallProcedureStatement @1:14
			        Call: NamedProcedureCall @1:19
			          Procedure: CatalogProcedureParentAndName @1:19
			            Name: Identifier @1:19
			              Name: "p"
			              Form: regular
		`},
	})
}

func TestParseSimpleCatalogModifyingStatement(t *testing.T) {
	testProduction(t, (*parser).parseSimpleCatalogModifyingStatement, []productionCase{
		{name: "primitive", src: "DROP GRAPH g", want: `
			DropGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:12
			    Name: Identifier @1:12
			      Name: "g"
			      Form: regular
		`},
		{name: "neither", src: "DROP TABLE t", err: `1:6: syntax error: found "TABLE", expected SCHEMA, PROPERTY or GRAPH`},
	})
	testProduction(t, (*parser).parseSimpleCatalogModifyingStatement, []productionCase{
		{name: "call", src: "CALL p()", want: `
			CallCatalogModifyingProcedureStatement @1:1
			  Call: CallProcedureStatement @1:1
			    Call: NamedProcedureCall @1:6
			      Procedure: CatalogProcedureParentAndName @1:6
			        Name: Identifier @1:6
			          Name: "p"
			          Form: regular
		`},
		{name: "optional call", src: "OPTIONAL CALL p()", want: `
			CallCatalogModifyingProcedureStatement @1:1
			  Call: CallProcedureStatement @1:1
			    Optional: true
			    Call: NamedProcedureCall @1:15
			      Procedure: CatalogProcedureParentAndName @1:15
			        Name: Identifier @1:15
			          Name: "p"
			          Form: regular
		`},
	})
}

func TestParseCallCatalogModifyingProcedureStatement(t *testing.T) {
	testProduction(t, (*parser).parseCallCatalogModifyingProcedureStatement, []productionCase{
		{name: "call", src: "CALL p()", want: `
			CallCatalogModifyingProcedureStatement @1:1
			  Call: CallProcedureStatement @1:1
			    Call: NamedProcedureCall @1:6
			      Procedure: CatalogProcedureParentAndName @1:6
			        Name: Identifier @1:6
			          Name: "p"
			          Form: regular
		`},
	})
}

func TestParsePrimitiveCatalogModifyingStatement(t *testing.T) {
	testProduction(t, (*parser).parsePrimitiveCatalogModifyingStatement, []productionCase{
		{name: "create graph", src: "CREATE GRAPH g ANY", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:16
		`},
		{name: "drop graph", src: "DROP GRAPH g", want: `
			DropGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:12
			    Name: Identifier @1:12
			      Name: "g"
			      Form: regular
		`},
		{name: "create schema needs a directory", src: "CREATE SCHEMA s", err: `1:15: syntax error: found "s", expected "/"`},
		{name: "neither", src: "MATCH", err: `1:1: syntax error: found "MATCH", expected CREATE or DROP`},
	})
	testProduction(t, (*parser).parsePrimitiveCatalogModifyingStatement, []productionCase{
		{name: "create schema", src: "CREATE SCHEMA /s", want: `
			CreateSchemaStatement @1:1
			  Schema: CatalogSchemaParentAndName @1:15
			    Directory: AbsoluteDirectoryPath @1:15
			    Name: Identifier @1:16
			      Name: "s"
			      Form: regular
		`},
		{name: "drop schema", src: "DROP SCHEMA /s", want: `
			DropSchemaStatement @1:1
			  Schema: CatalogSchemaParentAndName @1:13
			    Directory: AbsoluteDirectoryPath @1:13
			    Name: Identifier @1:14
			      Name: "s"
			      Form: regular
		`},
		{name: "create graph type", src: "CREATE GRAPH TYPE t { NODE a }", want: `
			CreateGraphTypeStatement @1:1
			  Name: CatalogGraphTypeParentAndName @1:19
			    Name: Identifier @1:19
			      Name: "t"
			      Form: regular
			  Source: GraphTypeSource @1:21
			    Nested: NestedGraphTypeSpecification @1:21
			      Body: ElementTypeList @1:23
			        Elements: [1]
			          [0] NodeTypePhrase @1:23
			            Synonym: NodeSynonym @1:23
			            Filler: NodeTypePhraseFillerName @1:28
			              Name: Identifier @1:28
			                Name: "a"
			                Form: regular
		`},
		{name: "drop graph type", src: "DROP GRAPH TYPE t", want: `
			DropGraphTypeStatement @1:1
			  Name: CatalogGraphTypeParentAndName @1:17
			    Name: Identifier @1:17
			      Name: "t"
			      Form: regular
		`},
	})
}

func TestParseCreateSchemaStatement(t *testing.T) {
	testProduction(t, (*parser).parseCreateSchemaStatement, []productionCase{
		{name: "no directory", src: "CREATE SCHEMA s", err: `1:15: syntax error: found "s", expected "/"`},
		{name: "if exists", src: "CREATE SCHEMA IF EXISTS /s", err: `1:18: syntax error: found "EXISTS", expected NOT`},
		{name: "if not", src: "CREATE SCHEMA IF NOT /s", err: `1:22: syntax error: found "/", expected EXISTS`},
		{name: "no schema", src: "CREATE GRAPH g", err: `1:8: syntax error: found "GRAPH", expected SCHEMA`},
		{name: "not create", src: "DROP SCHEMA /s", err: `1:1: syntax error: found "DROP", expected CREATE`},
	})
	testProduction(t, (*parser).parseCreateSchemaStatement, []productionCase{
		{name: "root", src: "CREATE SCHEMA /s", want: `
			CreateSchemaStatement @1:1
			  Schema: CatalogSchemaParentAndName @1:15
			    Directory: AbsoluteDirectoryPath @1:15
			    Name: Identifier @1:16
			      Name: "s"
			      Form: regular
		`},
		{name: "if not exists", src: "create schema if not exists /a/b/s", want: `
			CreateSchemaStatement @1:1
			  IfNotExists: true
			  Schema: CatalogSchemaParentAndName @1:29
			    Directory: AbsoluteDirectoryPath @1:29
			      Path: SimpleDirectoryPath @1:30
			        Directories: [2]
			          [0] Identifier @1:30
			            Name: "a"
			            Form: regular
			          [1] Identifier @1:32
			            Name: "b"
			            Form: regular
			    Name: Identifier @1:34
			      Name: "s"
			      Form: regular
		`},
		{name: "no name", src: "CREATE SCHEMA /", err: `1:16: syntax error: found end of input, expected <schema name>`},
		{name: "directory only", src: "CREATE SCHEMA /a/", err: `1:18: syntax error: found end of input, expected <schema name>`},
	})
}

func TestParseDropSchemaStatement(t *testing.T) {
	testProduction(t, (*parser).parseDropSchemaStatement, []productionCase{
		{name: "no directory", src: "DROP SCHEMA s", err: `1:13: syntax error: found "s", expected "/"`},
		{name: "if not exists", src: "DROP SCHEMA IF NOT EXISTS /s", err: `1:16: syntax error: found "NOT", expected EXISTS`},
		{name: "not drop", src: "CREATE SCHEMA /s", err: `1:1: syntax error: found "CREATE", expected DROP`},
	})
	testProduction(t, (*parser).parseDropSchemaStatement, []productionCase{
		{name: "root", src: "DROP SCHEMA /s", want: `
			DropSchemaStatement @1:1
			  Schema: CatalogSchemaParentAndName @1:13
			    Directory: AbsoluteDirectoryPath @1:13
			    Name: Identifier @1:14
			      Name: "s"
			      Form: regular
		`},
		{name: "if exists", src: "DROP SCHEMA IF EXISTS /a/s", want: `
			DropSchemaStatement @1:1
			  IfExists: true
			  Schema: CatalogSchemaParentAndName @1:23
			    Directory: AbsoluteDirectoryPath @1:23
			      Path: SimpleDirectoryPath @1:24
			        Directories: [1]
			          [0] Identifier @1:24
			            Name: "a"
			            Form: regular
			    Name: Identifier @1:26
			      Name: "s"
			      Form: regular
		`},
	})
}

func TestParseCatalogSchemaParentAndName(t *testing.T) {
	testProduction(t, (*parser).parseCatalogSchemaParentAndName, []productionCase{
		{name: "relative", src: "../s", err: `1:1: syntax error: found "..", expected "/"`},
		{name: "bare name", src: "s", err: `1:1: syntax error: found "s", expected "/"`},
	})
	testProduction(t, (*parser).parseCatalogSchemaParentAndName, []productionCase{
		{name: "root", src: "/s", want: `
			CatalogSchemaParentAndName @1:1
			  Directory: AbsoluteDirectoryPath @1:1
			  Name: Identifier @1:2
			    Name: "s"
			    Form: regular
		`},
		{name: "nested", src: "/a/b/s", want: `
			CatalogSchemaParentAndName @1:1
			  Directory: AbsoluteDirectoryPath @1:1
			    Path: SimpleDirectoryPath @1:2
			      Directories: [2]
			        [0] Identifier @1:2
			          Name: "a"
			          Form: regular
			        [1] Identifier @1:4
			          Name: "b"
			          Form: regular
			  Name: Identifier @1:6
			    Name: "s"
			    Form: regular
		`},
		{name: "delimited", src: "/`a`/\"s\"", want: `
			CatalogSchemaParentAndName @1:1
			  Directory: AbsoluteDirectoryPath @1:1
			    Path: SimpleDirectoryPath @1:2
			      Directories: [1]
			        [0] Identifier @1:2
			          Name: "a"
			          Form: accent-quoted
			  Name: Identifier @1:6
			    Name: "s"
			    Form: double-quoted
		`},
		{name: "reserved name", src: "/a/MATCH", err: `1:4: syntax error: found "MATCH", expected <schema name>`},
	})
}

func TestParseCreateGraphStatement(t *testing.T) {
	testProduction(t, (*parser).parseCreateGraphStatement, []productionCase{
		{name: "any", src: "CREATE GRAPH g ANY", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:16
		`},
		{name: "property if not exists", src: "CREATE PROPERTY GRAPH IF NOT EXISTS g ANY PROPERTY GRAPH", want: `
			CreateGraphStatement @1:1
			  Property: true
			  IfNotExists: true
			  Graph: CatalogGraphParentAndName @1:37
			    Name: Identifier @1:37
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:39
			    Graph: true
			    Property: true
		`},
		{name: "or replace", src: "create or replace graph `g` any graph", want: `
			CreateGraphStatement @1:1
			  OrReplace: true
			  Graph: CatalogGraphParentAndName @1:25
			    Name: Identifier @1:25
			      Name: "g"
			      Form: accent-quoted
			  Open: OpenGraphType @1:29
			    Graph: true
		`},
		{name: "or replace property", src: "CREATE OR REPLACE PROPERTY GRAPH g ANY", want: `
			CreateGraphStatement @1:1
			  OrReplace: true
			  Property: true
			  Graph: CatalogGraphParentAndName @1:34
			    Name: Identifier @1:34
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:36
		`},
		{name: "a graph named TYPE", src: "CREATE GRAPH TYPE ANY", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "TYPE"
			      Form: regular
			  Open: OpenGraphType @1:19
		`},
		{
			name: "or replace takes no if", src: "CREATE OR REPLACE GRAPH IF NOT EXISTS g ANY",
			err: `1:25: syntax error: found "IF", expected <catalog graph parent and name>`,
		},
		{name: "or without replace", src: "CREATE OR GRAPH g ANY", err: `1:11: syntax error: found "GRAPH", expected REPLACE`},
		{name: "no graph keyword", src: "CREATE PROPERTY g ANY", err: `1:17: syntax error: found "g", expected GRAPH`},
		{name: "if exists", src: "CREATE GRAPH IF EXISTS g ANY", err: `1:17: syntax error: found "EXISTS", expected NOT`},
		{name: "no name", src: "CREATE GRAPH ANY", err: `1:14: syntax error: found "ANY", expected <catalog graph parent and name>`},
		{name: "no type", src: "CREATE GRAPH g", err: `1:15: syntax error: found end of input, expected <open graph type> or <of graph type>`},
		{name: "not a type", src: "CREATE GRAPH g AS COPY OF h", err: `1:16: syntax error: found "AS", expected <open graph type> or <of graph type>`},
		{name: "any property alone", src: "CREATE GRAPH g ANY PROPERTY", err: `1:28: syntax error: found end of input, expected GRAPH`},
		{name: "as without copy", src: "CREATE GRAPH g ANY AS h", err: `1:23: syntax error: found "h", expected COPY`},
		{name: "copy without of", src: "CREATE GRAPH g ANY AS COPY h", err: `1:28: syntax error: found "h", expected OF`},
		{name: "not create", src: "DROP GRAPH g", err: `1:1: syntax error: found "DROP", expected CREATE`},
	})
	testProduction(t, (*parser).parseCreateGraphStatement, []productionCase{
		{name: "typed any", src: "CREATE GRAPH g TYPED ANY", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:16
			    Typed: Typed @1:16
			      Keyword: true
		`},
		{name: "double colon any graph", src: "CREATE GRAPH g ::ANY GRAPH", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:16
			    Typed: Typed @1:16
			    Graph: true
		`},
		{name: "like", src: "CREATE GRAPH g LIKE h", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: GraphTypeLikeGraph @1:16
			    Graph: Identifier @1:21
			      Name: "h"
			      Form: regular
		`},
		{name: "graph type reference", src: "CREATE GRAPH g gt", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: TypedGraphTypeReference @1:16
			    Reference: CatalogGraphTypeParentAndName @1:16
			      Name: Identifier @1:16
			        Name: "gt"
			        Form: regular
		`},
		{name: "graph type named GRAPH", src: "CREATE GRAPH g GRAPH", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: TypedGraphTypeReference @1:16
			    Reference: CatalogGraphTypeParentAndName @1:16
			      Name: Identifier @1:16
			        Name: "GRAPH"
			        Form: regular
		`},
		{name: "graph type in a schema", src: "CREATE GRAPH g /s/gt", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: TypedGraphTypeReference @1:16
			    Reference: CatalogGraphTypeParentAndName @1:16
			      Parent: SchemaObjectParentReference @1:16
			        Schema: AbsoluteDirectorySchemaReference @1:16
			          Directory: AbsoluteDirectoryPath @1:16
			          Schema: Identifier @1:17
			            Name: "s"
			            Form: regular
			        Solidus: true
			      Name: Identifier @1:19
			        Name: "gt"
			        Form: regular
		`},
		{name: "graph type parameter", src: "CREATE GRAPH g $$gt", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: TypedGraphTypeReference @1:16
			    Reference: ReferenceParameterSpecification @1:16
			      Parameter: SubstitutedParameterReference @1:16
			        Name: Identifier @1:18
			          Name: "gt"
			          Form: extended
		`},
		{name: "typed graph type reference", src: "CREATE GRAPH g :: gt", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: TypedGraphTypeReference @1:16
			    Typed: Typed @1:16
			    Reference: CatalogGraphTypeParentAndName @1:19
			      Name: Identifier @1:19
			        Name: "gt"
			        Form: regular
		`},
		{name: "nested", src: "CREATE GRAPH g { NODE a }", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: TypedNestedGraphTypeSpecification @1:16
			    Specification: NestedGraphTypeSpecification @1:16
			      Body: ElementTypeList @1:18
			        Elements: [1]
			          [0] NodeTypePhrase @1:18
			            Synonym: NodeSynonym @1:18
			            Filler: NodeTypePhraseFillerName @1:23
			              Name: Identifier @1:23
			                Name: "a"
			                Form: regular
		`},
		{name: "graph nested", src: "CREATE GRAPH g GRAPH { NODE a }", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: TypedNestedGraphTypeSpecification @1:16
			    Graph: true
			    Specification: NestedGraphTypeSpecification @1:22
			      Body: ElementTypeList @1:24
			        Elements: [1]
			          [0] NodeTypePhrase @1:24
			            Synonym: NodeSynonym @1:24
			            Filler: NodeTypePhraseFillerName @1:29
			              Name: Identifier @1:29
			                Name: "a"
			                Form: regular
		`},
		{name: "property graph nested", src: "CREATE GRAPH g PROPERTY GRAPH { NODE a }", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: TypedNestedGraphTypeSpecification @1:16
			    Graph: true
			    Property: true
			    Specification: NestedGraphTypeSpecification @1:31
			      Body: ElementTypeList @1:33
			        Elements: [1]
			          [0] NodeTypePhrase @1:33
			            Synonym: NodeSynonym @1:33
			            Filler: NodeTypePhraseFillerName @1:38
			              Name: Identifier @1:38
			                Name: "a"
			                Form: regular
		`},
		{name: "typed property graph nested", src: "CREATE GRAPH g TYPED PROPERTY GRAPH { NODE a }", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: TypedNestedGraphTypeSpecification @1:16
			    Typed: Typed @1:16
			      Keyword: true
			    Graph: true
			    Property: true
			    Specification: NestedGraphTypeSpecification @1:37
			      Body: ElementTypeList @1:39
			        Elements: [1]
			          [0] NodeTypePhrase @1:39
			            Synonym: NodeSynonym @1:39
			            Filler: NodeTypePhraseFillerName @1:44
			              Name: Identifier @1:44
			                Name: "a"
			                Form: regular
		`},
		{name: "typed like", src: "CREATE GRAPH g :: LIKE h", err: `1:19: syntax error: found "LIKE", expected ANY, PROPERTY, GRAPH, "{" or <graph type reference>`},
		{name: "typed alone", src: "CREATE GRAPH g TYPED", err: `1:21: syntax error: found end of input, expected ANY, PROPERTY, GRAPH, "{" or <graph type reference>`},
		{name: "copy of", src: "CREATE GRAPH g ANY AS COPY OF h", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:16
			  Source: GraphSource @1:20
			    Graph: Identifier @1:31
			      Name: "h"
			      Form: regular
		`},
		{name: "like and copy", src: "CREATE GRAPH g LIKE h AS COPY OF h", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
			  Of: GraphTypeLikeGraph @1:16
			    Graph: Identifier @1:21
			      Name: "h"
			      Form: regular
			  Source: GraphSource @1:23
			    Graph: Identifier @1:34
			      Name: "h"
			      Form: regular
		`},
		{name: "in a schema", src: "CREATE GRAPH /s/g ANY", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: AbsoluteDirectorySchemaReference @1:14
			        Directory: AbsoluteDirectoryPath @1:14
			        Schema: Identifier @1:15
			          Name: "s"
			          Form: regular
			      Solidus: true
			    Name: Identifier @1:17
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:19
		`},
		{name: "under an object", src: "CREATE GRAPH a.g ANY", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: ObjectParentReference @1:14
			      Objects: [1]
			        [0] Identifier @1:14
			          Name: "a"
			          Form: regular
			    Name: Identifier @1:16
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:18
		`},
		{name: "if not exists in a schema", src: "CREATE GRAPH IF NOT EXISTS HOME_SCHEMA/g ANY", want: `
			CreateGraphStatement @1:1
			  IfNotExists: true
			  Graph: CatalogGraphParentAndName @1:28
			    Parent: SchemaObjectParentReference @1:28
			      Schema: PredefinedSchemaReference @1:28
			        Schema: HOME_SCHEMA
			      Solidus: true
			    Name: Identifier @1:40
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:42
		`},
	})
}

// TestCreateGraphParentEndsBeforeTheType pins gqlc's reading of a <create graph
// statement> whose graph's parent reference ISO's grammar lets end in two
// places (bd gqlc-ie2fj.2.13, see createdGraphName). TYPED is optional in an
// <of graph type>, so in /g gt the parent is the root, the graph g and its type
// gt; read as long as it can be, as elsewhere, the parent would take g for a
// schema and leave the graph gt without a type. The longer parent is still
// taken wherever the created graph's type can follow it.
func TestCreateGraphParentEndsBeforeTheType(t *testing.T) {
	testProduction(t, (*parser).parseCreateGraphStatement, []productionCase{
		{name: "root, graph, type", src: "CREATE GRAPH /g gt", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: RootSchemaReference @1:14
			    Name: Identifier @1:15
			      Name: "g"
			      Form: regular
			  Of: TypedGraphTypeReference @1:17
			    Reference: CatalogGraphTypeParentAndName @1:17
			      Name: Identifier @1:17
			        Name: "gt"
			        Form: regular
		`},
		{name: "schema, graph, type", src: "CREATE GRAPH /s g gt", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: AbsoluteDirectorySchemaReference @1:14
			        Directory: AbsoluteDirectoryPath @1:14
			        Schema: Identifier @1:15
			          Name: "s"
			          Form: regular
			    Name: Identifier @1:17
			      Name: "g"
			      Form: regular
			  Of: TypedGraphTypeReference @1:19
			    Reference: CatalogGraphTypeParentAndName @1:19
			      Name: Identifier @1:19
			        Name: "gt"
			        Form: regular
		`},
		{name: "directory as schema, graph, type", src: "CREATE GRAPH /s/g gt", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: AbsoluteDirectorySchemaReference @1:14
			        Directory: AbsoluteDirectoryPath @1:14
			        Schema: Identifier @1:15
			          Name: "s"
			          Form: regular
			      Solidus: true
			    Name: Identifier @1:17
			      Name: "g"
			      Form: regular
			  Of: TypedGraphTypeReference @1:19
			    Reference: CatalogGraphTypeParentAndName @1:19
			      Name: Identifier @1:19
			        Name: "gt"
			        Form: regular
		`},
		{name: "root, graph, type under an object", src: "CREATE GRAPH /g a.gt", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: RootSchemaReference @1:14
			    Name: Identifier @1:15
			      Name: "g"
			      Form: regular
			  Of: TypedGraphTypeReference @1:17
			    Reference: CatalogGraphTypeParentAndName @1:17
			      Parent: ObjectParentReference @1:17
			        Objects: [1]
			          [0] Identifier @1:17
			            Name: "a"
			            Form: regular
			      Name: Identifier @1:19
			        Name: "gt"
			        Form: regular
		`},
		{name: "schema, graph, open type", src: "CREATE GRAPH /s g ANY", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: AbsoluteDirectorySchemaReference @1:14
			        Directory: AbsoluteDirectoryPath @1:14
			        Schema: Identifier @1:15
			          Name: "s"
			          Form: regular
			    Name: Identifier @1:17
			      Name: "g"
			      Form: regular
			  Open: OpenGraphType @1:19
		`},
		{name: "schema, graph named PROPERTY, open type", src: "CREATE GRAPH /s PROPERTY ANY", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: AbsoluteDirectorySchemaReference @1:14
			        Directory: AbsoluteDirectoryPath @1:14
			        Schema: Identifier @1:15
			          Name: "s"
			          Form: regular
			    Name: Identifier @1:17
			      Name: "PROPERTY"
			      Form: regular
			  Open: OpenGraphType @1:26
		`},
		{name: "schema, graph, typed type", src: "CREATE GRAPH /s g TYPED gt", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: AbsoluteDirectorySchemaReference @1:14
			        Directory: AbsoluteDirectoryPath @1:14
			        Schema: Identifier @1:15
			          Name: "s"
			          Form: regular
			    Name: Identifier @1:17
			      Name: "g"
			      Form: regular
			  Of: TypedGraphTypeReference @1:19
			    Typed: Typed @1:19
			      Keyword: true
			    Reference: CatalogGraphTypeParentAndName @1:25
			      Name: Identifier @1:25
			        Name: "gt"
			        Form: regular
		`},
		// The longer parent stands before each other way the created graph's
		// type opens: LIKE, and a nested specification with no keywords.
		{name: "schema, graph, like type", src: "CREATE GRAPH /s g LIKE h", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: AbsoluteDirectorySchemaReference @1:14
			        Directory: AbsoluteDirectoryPath @1:14
			        Schema: Identifier @1:15
			          Name: "s"
			          Form: regular
			    Name: Identifier @1:17
			      Name: "g"
			      Form: regular
			  Of: GraphTypeLikeGraph @1:19
			    Graph: Identifier @1:24
			      Name: "h"
			      Form: regular
		`},
		{name: "schema, graph, nested type", src: "CREATE GRAPH /s g {(a)}", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: AbsoluteDirectorySchemaReference @1:14
			        Directory: AbsoluteDirectoryPath @1:14
			        Schema: Identifier @1:15
			          Name: "s"
			          Form: regular
			    Name: Identifier @1:17
			      Name: "g"
			      Form: regular
			  Of: TypedNestedGraphTypeSpecification @1:19
			    Specification: NestedGraphTypeSpecification @1:19
			      Body: ElementTypeList @1:20
			        Elements: [1]
			          [0] NodeTypePattern @1:20
			            Alias: Identifier @1:21
			              Name: "a"
			              Form: regular
		`},
		// Both readings parse here. [PROPERTY] GRAPH and a brace are the
		// keywords of a nested graph type specification, not a graph named
		// PROPERTY or GRAPH.
		{name: "root, graph, nested type", src: "CREATE GRAPH /g PROPERTY GRAPH {(a)}", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: RootSchemaReference @1:14
			    Name: Identifier @1:15
			      Name: "g"
			      Form: regular
			  Of: TypedNestedGraphTypeSpecification @1:17
			    Graph: true
			    Property: true
			    Specification: NestedGraphTypeSpecification @1:32
			      Body: ElementTypeList @1:33
			        Elements: [1]
			          [0] NodeTypePattern @1:33
			            Alias: Identifier @1:34
			              Name: "a"
			              Form: regular
		`},
		// Where the type follows the second name, the longer parent stands.
		{name: "schema g, graph gt, type gt", src: "CREATE GRAPH /g gt gt", want: `
			CreateGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:14
			    Parent: SchemaObjectParentReference @1:14
			      Schema: AbsoluteDirectorySchemaReference @1:14
			        Directory: AbsoluteDirectoryPath @1:14
			        Schema: Identifier @1:15
			          Name: "g"
			          Form: regular
			    Name: Identifier @1:17
			      Name: "gt"
			      Form: regular
			  Of: TypedGraphTypeReference @1:20
			    Reference: CatalogGraphTypeParentAndName @1:20
			      Name: Identifier @1:20
			        Name: "gt"
			        Form: regular
		`},
		{name: "root and graph, no type", src: "CREATE GRAPH /g", err: `1:16: syntax error: found end of input, expected <open graph type> or <of graph type>`},
	})
}

func TestParseOpenGraphType(t *testing.T) {
	testProduction(t, (*parser).parseOpenGraphType, []productionCase{
		{name: "any", src: "ANY", want: `OpenGraphType @1:1`},
		{name: "any graph", src: "ANY GRAPH", want: `
			OpenGraphType @1:1
			  Graph: true
		`},
		{name: "any property graph", src: "any property graph", want: `
			OpenGraphType @1:1
			  Graph: true
			  Property: true
		`},
		{name: "property alone", src: "ANY PROPERTY", err: `1:13: syntax error: found end of input, expected GRAPH`},
		{name: "not any", src: "GRAPH", err: `1:1: syntax error: found "GRAPH", expected "::", TYPED or ANY`},
	})
	testProduction(t, (*parser).parseOpenGraphType, []productionCase{
		{name: "typed", src: "TYPED ANY", want: `
			OpenGraphType @1:1
			  Typed: Typed @1:1
			    Keyword: true
		`},
		{name: "double colon", src: ":: ANY PROPERTY GRAPH", want: `
			OpenGraphType @1:1
			  Typed: Typed @1:1
			  Graph: true
			  Property: true
		`},
		{name: "typed not any", src: ":: g", err: `1:4: syntax error: found "g", expected ANY`},
	})
}

func TestParseOfGraphType(t *testing.T) {
	testProduction(t, (*parser).parseOfGraphType, []productionCase{
		{name: "any", src: "ANY", err: `1:1: syntax error: found "ANY", expected <of graph type>`},
		{name: "nothing", src: "", err: `1:1: syntax error: found end of input, expected <of graph type>`},
	})
	testProduction(t, (*parser).parseOfGraphType, []productionCase{
		{name: "like", src: "LIKE g", want: `
			GraphTypeLikeGraph @1:1
			  Graph: Identifier @1:6
			    Name: "g"
			    Form: regular
		`},
		{name: "reference", src: "gt", want: `
			TypedGraphTypeReference @1:1
			  Reference: CatalogGraphTypeParentAndName @1:1
			    Name: Identifier @1:1
			      Name: "gt"
			      Form: regular
		`},
		{name: "reference in a schema", src: "CURRENT_SCHEMA/gt", want: `
			TypedGraphTypeReference @1:1
			  Reference: CatalogGraphTypeParentAndName @1:1
			    Parent: SchemaObjectParentReference @1:1
			      Schema: PredefinedSchemaReference @1:1
			        Schema: CURRENT_SCHEMA
			      Solidus: true
			    Name: Identifier @1:16
			      Name: "gt"
			      Form: regular
		`},
		{name: "typed reference", src: "TYPED gt", want: `
			TypedGraphTypeReference @1:1
			  Typed: Typed @1:1
			    Keyword: true
			  Reference: CatalogGraphTypeParentAndName @1:7
			    Name: Identifier @1:7
			      Name: "gt"
			      Form: regular
		`},
		{name: "nested", src: "{ NODE a }", want: `
			TypedNestedGraphTypeSpecification @1:1
			  Specification: NestedGraphTypeSpecification @1:1
			    Body: ElementTypeList @1:3
			      Elements: [1]
			        [0] NodeTypePhrase @1:3
			          Synonym: NodeSynonym @1:3
			          Filler: NodeTypePhraseFillerName @1:8
			            Name: Identifier @1:8
			              Name: "a"
			              Form: regular
		`},
		{name: "graph nested", src: "GRAPH { NODE a }", want: `
			TypedNestedGraphTypeSpecification @1:1
			  Graph: true
			  Specification: NestedGraphTypeSpecification @1:7
			    Body: ElementTypeList @1:9
			      Elements: [1]
			        [0] NodeTypePhrase @1:9
			          Synonym: NodeSynonym @1:9
			          Filler: NodeTypePhraseFillerName @1:14
			            Name: Identifier @1:14
			              Name: "a"
			              Form: regular
		`},
		{name: "property graph nested", src: "PROPERTY GRAPH { NODE a }", want: `
			TypedNestedGraphTypeSpecification @1:1
			  Graph: true
			  Property: true
			  Specification: NestedGraphTypeSpecification @1:16
			    Body: ElementTypeList @1:18
			      Elements: [1]
			        [0] NodeTypePhrase @1:18
			          Synonym: NodeSynonym @1:18
			          Filler: NodeTypePhraseFillerName @1:23
			            Name: Identifier @1:23
			              Name: "a"
			              Form: regular
		`},
		{name: "typed nested", src: ":: { NODE a }", want: `
			TypedNestedGraphTypeSpecification @1:1
			  Typed: Typed @1:1
			  Specification: NestedGraphTypeSpecification @1:4
			    Body: ElementTypeList @1:6
			      Elements: [1]
			        [0] NodeTypePhrase @1:6
			          Synonym: NodeSynonym @1:6
			          Filler: NodeTypePhraseFillerName @1:11
			            Name: Identifier @1:11
			              Name: "a"
			              Form: regular
		`},
		{name: "typed any", src: ":: ANY", err: `1:4: syntax error: found "ANY", expected PROPERTY, GRAPH, "{" or <graph type reference>`},
		// <graph type like graph> takes no <typed>: LIKE after one is refused
		// where it stands, not read as a graph type reference (bd gqlc-ie2fj.6.28).
		{name: "double colon like", src: ":: LIKE g", err: `1:4: syntax error: found "LIKE", expected PROPERTY, GRAPH, "{" or <graph type reference>`},
		{name: "typed like", src: "TYPED LIKE g", err: `1:7: syntax error: found "LIKE", expected PROPERTY, GRAPH, "{" or <graph type reference>`},
	})
}

func TestParseGraphSource(t *testing.T) {
	testProduction(t, (*parser).parseGraphSource, []productionCase{
		{name: "no as", src: "COPY OF g", err: `1:1: syntax error: found "COPY", expected AS`},
		{name: "no copy", src: "AS OF g", err: `1:4: syntax error: found "OF", expected COPY`},
	})
	testProduction(t, (*parser).parseGraphSource, []productionCase{
		{name: "graph", src: "AS COPY OF g", want: `
			GraphSource @1:1
			  Graph: Identifier @1:12
			    Name: "g"
			    Form: regular
		`},
		{name: "home graph", src: "as copy of home_graph", want: `
			GraphSource @1:1
			  Graph: HomeGraph @1:12
		`},
	})
}

func TestParseDropGraphStatement(t *testing.T) {
	testProduction(t, (*parser).parseDropGraphStatement, []productionCase{
		{name: "graph", src: "DROP GRAPH g", want: `
			DropGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:12
			    Name: Identifier @1:12
			      Name: "g"
			      Form: regular
		`},
		{name: "property if exists", src: `drop property graph if exists "g"`, want: `
			DropGraphStatement @1:1
			  Property: true
			  IfExists: true
			  Graph: CatalogGraphParentAndName @1:31
			    Name: Identifier @1:31
			      Name: "g"
			      Form: double-quoted
		`},
		{name: "a graph named TYPE", src: "DROP GRAPH TYPE", want: `
			DropGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:12
			    Name: Identifier @1:12
			      Name: "TYPE"
			      Form: regular
		`},
		{name: "if not exists", src: "DROP GRAPH IF NOT EXISTS g", err: `1:15: syntax error: found "NOT", expected EXISTS`},
		{name: "no name", src: "DROP GRAPH", err: `1:11: syntax error: found end of input, expected <catalog graph parent and name>`},
		{name: "property alone", src: "DROP PROPERTY g", err: `1:15: syntax error: found "g", expected GRAPH`},
		{name: "not drop", src: "CREATE GRAPH g ANY", err: `1:1: syntax error: found "CREATE", expected DROP`},
	})
	testProduction(t, (*parser).parseDropGraphStatement, []productionCase{
		{name: "in a schema", src: "DROP GRAPH /s/g", want: `
			DropGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:12
			    Parent: SchemaObjectParentReference @1:12
			      Schema: AbsoluteDirectorySchemaReference @1:12
			        Directory: AbsoluteDirectoryPath @1:12
			        Schema: Identifier @1:13
			          Name: "s"
			          Form: regular
			      Solidus: true
			    Name: Identifier @1:15
			      Name: "g"
			      Form: regular
		`},
		{name: "relative", src: "DROP GRAPH ./g", want: `
			DropGraphStatement @1:1
			  Graph: CatalogGraphParentAndName @1:12
			    Parent: SchemaObjectParentReference @1:12
			      Schema: PredefinedSchemaReference @1:12
			        Schema: .
			      Solidus: true
			    Name: Identifier @1:14
			      Name: "g"
			      Form: regular
		`},
	})
}

func TestParseCatalogGraphParentAndName(t *testing.T) {
	testProduction(t, (*parser).parseCatalogGraphParentAndName, []productionCase{
		{name: "name", src: "g", want: `
			CatalogGraphParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "g"
			    Form: regular
		`},
		{name: "delimited", src: `"g"`, want: `
			CatalogGraphParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "g"
			    Form: double-quoted
		`},
		{name: "reserved", src: "MATCH", err: `1:1: syntax error: found "MATCH", expected <catalog graph parent and name>`},
	})
	testProduction(t, (*parser).parseCatalogGraphParentAndName, catalogParentRows("CatalogGraphParentAndName", "graph name"))
}

// catalogParentRows are the rows of a <catalog ... parent and name>, whose
// node is node, where the parent is there, the name of the object being a
// name, called name. A row that parses pins the whole tree: the parent under
// node is the same for every <catalog ... parent and name>.
func catalogParentRows(node, name string) []productionCase {
	rows := []productionCase{
		{name: "root", src: "/x", want: `
			NODE @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: RootSchemaReference @1:1
			  Name: Identifier @1:2
			    Name: "x"
			    Form: regular
		`},
		{name: "schema", src: "/s/x", want: `
			NODE @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:1
			      Directory: AbsoluteDirectoryPath @1:1
			      Schema: Identifier @1:2
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:4
			    Name: "x"
			    Form: regular
		`},
		{name: "schema and solidus", src: "/a/s/x", want: `
			NODE @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:1
			      Directory: AbsoluteDirectoryPath @1:1
			        Path: SimpleDirectoryPath @1:2
			          Directories: [1]
			            [0] Identifier @1:2
			              Name: "a"
			              Form: regular
			      Schema: Identifier @1:4
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:6
			    Name: "x"
			    Form: regular
		`},
		{name: "relative", src: "../../s/x", want: `
			NODE @1:1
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
			    Name: "x"
			    Form: regular
		`},
		{name: "home schema", src: "HOME_SCHEMA/x", want: `
			NODE @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: HOME_SCHEMA
			    Solidus: true
			  Name: Identifier @1:13
			    Name: "x"
			    Form: regular
		`},
		{name: "current schema", src: "current_schema/x", want: `
			NODE @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: CURRENT_SCHEMA
			    Solidus: true
			  Name: Identifier @1:16
			    Name: "x"
			    Form: regular
		`},
		{name: "period", src: "./x", want: `
			NODE @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: .
			    Solidus: true
			  Name: Identifier @1:3
			    Name: "x"
			    Form: regular
		`},
		{name: "objects", src: "a.b.x", want: `
			NODE @1:1
			  Parent: ObjectParentReference @1:1
			    Objects: [2]
			      [0] Identifier @1:1
			        Name: "a"
			        Form: regular
			      [1] Identifier @1:3
			        Name: "b"
			        Form: regular
			  Name: Identifier @1:5
			    Name: "x"
			    Form: regular
		`},
		{name: "delimited object", src: "`a`.x", want: `
			NODE @1:1
			  Parent: ObjectParentReference @1:1
			    Objects: [1]
			      [0] Identifier @1:1
			        Name: "a"
			        Form: accent-quoted
			  Name: Identifier @1:5
			    Name: "x"
			    Form: regular
		`},
		{name: "schema and objects", src: "/s/a.x", want: `
			NODE @1:1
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
			    Name: "x"
			    Form: regular
		`},
		{name: "parameter schema", src: "$$s/x", want: `
			NODE @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: ReferenceParameterSpecification @1:1
			      Parameter: SubstitutedParameterReference @1:1
			        Name: Identifier @1:3
			          Name: "s"
			          Form: extended
			    Solidus: true
			  Name: Identifier @1:5
			    Name: "x"
			    Form: regular
		`},
		{name: "parameter schema and objects", src: "$$s a.x", want: `
			NODE @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: ReferenceParameterSpecification @1:1
			      Parameter: SubstitutedParameterReference @1:1
			        Name: Identifier @1:3
			          Name: "s"
			          Form: extended
			    Objects: [1]
			      [0] Identifier @1:5
			        Name: "a"
			        Form: regular
			  Name: Identifier @1:7
			    Name: "x"
			    Form: regular
		`},
		{name: "root alone", src: "/", err: `1:2: syntax error: found end of input, expected <` + name + `>`},
		{name: "object alone", src: "a.", err: `1:3: syntax error: found end of input, expected <` + name + `>`},
	}
	for i := range rows {
		rows[i].want = strings.ReplaceAll(rows[i].want, "NODE", node)
	}
	return rows
}

func TestParseGraphReference(t *testing.T) {
	testProduction(t, (*parser).parseGraphReference, []productionCase{
		{name: "home graph", src: "HOME_GRAPH", want: `HomeGraph @1:1`},
		{name: "home property graph", src: "home_property_graph", want: `
			HomeGraph @1:1
			  Property: true
		`},
		{name: "delimited graph name", src: "`g`", want: `
			CatalogGraphParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "g"
			    Form: accent-quoted
		`},
		{name: "regular name alone", src: "g", err: `1:1: syntax error: found "g", expected <graph reference>`},
		{name: "reserved", src: "CURRENT_GRAPH", err: `1:1: syntax error: found "CURRENT_GRAPH", expected <graph reference>`},
		{name: "nothing", src: "", err: `1:1: syntax error: found end of input, expected <graph reference>`},
	})
	testProduction(t, (*parser).parseGraphReference, append(catalogParentRows("CatalogGraphParentAndName", "graph name"),
		productionCase{name: "parameter", src: "$$g", want: `
			ReferenceParameterSpecification @1:1
			  Parameter: SubstitutedParameterReference @1:1
			    Name: Identifier @1:3
			      Name: "g"
			      Form: extended
		`},
	))
}

func TestParseHomeGraph(t *testing.T) {
	testProduction(t, (*parser).parseHomeGraph, []productionCase{
		{name: "home graph", src: "home_graph", want: `HomeGraph @1:1`},
		{name: "home property graph", src: "HOME_PROPERTY_GRAPH", want: `
			HomeGraph @1:1
			  Property: true
		`},
		{name: "home schema", src: "HOME_SCHEMA", err: `1:1: syntax error: found "HOME_SCHEMA", expected HOME_GRAPH or HOME_PROPERTY_GRAPH`},
	})
}

func TestParseBindingTableReference(t *testing.T) {
	testProduction(t, (*parser).parseBindingTableReference, []productionCase{
		{name: "delimited binding table name", src: `"t"`, want: `
			CatalogBindingTableParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "t"
			    Form: double-quoted
		`},
		{name: "regular name alone", src: "t", err: `1:1: syntax error: found "t", expected <binding table reference>`},
		{name: "home graph", src: "HOME_GRAPH", err: `1:1: syntax error: found "HOME_GRAPH", expected <binding table reference>`},
	})
	testProduction(t, (*parser).parseBindingTableReference, append(catalogParentRows("CatalogBindingTableParentAndName", "binding table name"),
		productionCase{name: "parameter", src: "$$t", want: `
			ReferenceParameterSpecification @1:1
			  Parameter: SubstitutedParameterReference @1:1
			    Name: Identifier @1:3
			      Name: "t"
			      Form: extended
		`},
	))
}

func TestParseCatalogBindingTableParentAndName(t *testing.T) {
	testProduction(t, (*parser).parseCatalogBindingTableParentAndName, []productionCase{
		{name: "name", src: "t", want: `
			CatalogBindingTableParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "t"
			    Form: regular
		`},
		{name: "reserved", src: "SELECT", err: `1:1: syntax error: found "SELECT", expected <catalog binding table parent and name>`},
	})
	testProduction(t, (*parser).parseCatalogBindingTableParentAndName, catalogParentRows("CatalogBindingTableParentAndName", "binding table name"))
}

func TestParseProcedureReference(t *testing.T) {
	testProduction(t, (*parser).parseProcedureReference, []productionCase{
		{name: "name", src: "p", want: `
			CatalogProcedureParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "p"
			    Form: regular
		`},
		{name: "delimited", src: "`p`", want: `
			CatalogProcedureParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "p"
			    Form: accent-quoted
		`},
		{name: "reserved", src: "CALL", err: `1:1: syntax error: found "CALL", expected <procedure reference>`},
	})
	testProduction(t, (*parser).parseProcedureReference, append(catalogParentRows("CatalogProcedureParentAndName", "procedure name"),
		productionCase{name: "parameter", src: "$$p", want: `
			ReferenceParameterSpecification @1:1
			  Parameter: SubstitutedParameterReference @1:1
			    Name: Identifier @1:3
			      Name: "p"
			      Form: extended
		`},
	))
	// A $$ parameter before a parenthesis is the whole reference: the
	// parenthesis opens the call's arguments.
	p, err := newParser([]byte("$$p()"), nil)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := p.parseProcedureReference()
	if _, ok := ref.(*ast.ReferenceParameterSpecification); err != nil || !ok || !p.atSymbol("(") {
		t.Fatalf("$$p(): got %T, %v, stopped at %v", ref, err, p.tok().describe())
	}
}

func TestParseCatalogProcedureParentAndName(t *testing.T) {
	testProduction(t, (*parser).parseCatalogProcedureParentAndName, []productionCase{
		{name: "name", src: "p", want: `
			CatalogProcedureParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "p"
			    Form: regular
		`},
		{name: "reserved", src: "CALL", err: `1:1: syntax error: found "CALL", expected <catalog procedure parent and name>`},
	})
	testProduction(t, (*parser).parseCatalogProcedureParentAndName, catalogParentRows("CatalogProcedureParentAndName", "procedure name"))
}

// TestCatalogParentAndNameFields holds the fields of the parent-and-name nodes
// for every source of catalogParentRows and a few schema ones: each parse must
// keep its parent or directory, and name the object that stands last in src.
func TestCatalogParentAndNameFields(t *testing.T) {
	type parsed struct {
		parent bool
		name   *ast.Identifier
	}
	parses := map[string]func(*parser) (parsed, error){
		"catalog graph parent and name": func(p *parser) (parsed, error) {
			n, err := p.parseCatalogGraphParentAndName()
			if err != nil {
				return parsed{}, err
			}
			return parsed{n.Parent != nil, n.Name}, nil
		},
		"catalog binding table parent and name": func(p *parser) (parsed, error) {
			n, err := p.parseCatalogBindingTableParentAndName()
			if err != nil {
				return parsed{}, err
			}
			return parsed{n.Parent != nil, n.Name}, nil
		},
		"catalog procedure parent and name": func(p *parser) (parsed, error) {
			n, err := p.parseCatalogProcedureParentAndName()
			if err != nil {
				return parsed{}, err
			}
			return parsed{n.Parent != nil, n.Name}, nil
		},
		"catalog schema parent and name": func(p *parser) (parsed, error) {
			n, err := p.parseCatalogSchemaParentAndName()
			if err != nil {
				return parsed{}, err
			}
			return parsed{n.Directory != nil, n.Name}, nil
		},
	}
	srcs := map[string][]string{"catalog schema parent and name": {"/x", "/a/x", "/a/b/x", "/`a`/x"}}
	for _, c := range catalogParentRows("", "") {
		if c.err == "" {
			for _, prod := range []string{"catalog graph parent and name", "catalog binding table parent and name", "catalog procedure parent and name"} {
				srcs[prod] = append(srcs[prod], c.src)
			}
		}
	}
	for prod, list := range srcs {
		for _, src := range list {
			p, err := newParser([]byte(src), nil)
			mustNoError(t, err)
			got, err := parses[prod](p)
			mustNoError(t, err, "<%s> %q", prod, src)
			mustTrue(t, got.parent, "<%s> %q keeps its parent", prod, src)
			at := ast.Pos{Offset: len(src) - 1, Line: 1, Column: len(src)}
			mustEqual(t, "x", got.name.Name, "<%s> %q names x", prod, src)
			mustEqual(t, at, got.name.Pos, "<%s> %q: the name stands last", prod, src)
		}
	}
}

// TestPrimitiveAhead pins which statement each CREATE and DROP opens, and so
// which area's parse function it goes to.
func TestPrimitiveAhead(t *testing.T) {
	for _, c := range []struct{ src, want, err string }{
		{src: "CREATE SCHEMA /s", want: "create schema statement"},
		{src: "DROP SCHEMA /s", want: "drop schema statement"},
		{src: "CREATE GRAPH g ANY", want: "create graph statement"},
		{src: "CREATE PROPERTY GRAPH g ANY", want: "create graph statement"},
		{src: "CREATE OR REPLACE GRAPH g ANY", want: "create graph statement"},
		{src: "CREATE GRAPH IF NOT EXISTS TYPE ANY", want: "create graph statement"},
		{src: "CREATE GRAPH TYPE g {}", want: "create graph type statement"},
		{src: "create or replace property graph type g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE IF NOT EXISTS g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE `t` {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE /s/g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE ../g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE .g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE HOME_SCHEMA/g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE CURRENT_SCHEMA/g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE $$p/g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE g AS COPY OF h", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE ANY", want: "create graph statement"},
		{src: "CREATE GRAPH TYPE :: ANY", want: "create graph statement"},
		{src: "CREATE GRAPH TYPE TYPED g", want: "create graph statement"},
		{src: "CREATE GRAPH TYPE {}", want: "create graph statement"},
		{src: "CREATE GRAPH TYPE LIKE g", want: "create graph statement"},
		{src: "DROP GRAPH TYPE t", want: "drop graph type statement"},
		{src: "DROP PROPERTY GRAPH TYPE IF EXISTS t", want: "drop graph type statement"},
		{src: "DROP GRAPH TYPE", want: "drop graph statement"},
		{src: "DROP GRAPH TYPE NEXT DROP GRAPH g", want: "drop graph statement"},
		{src: "DROP PROPERTY GRAPH g", want: "drop graph statement"},
		{src: "DROP OR REPLACE GRAPH g", err: `1:6: syntax error: found "OR", expected SCHEMA, PROPERTY or GRAPH`},
		{src: "CREATE TABLE t", err: `1:8: syntax error: found "TABLE", expected SCHEMA, PROPERTY, GRAPH or OR`},
		{src: "CREATE OR GRAPH", err: `1:8: syntax error: found "OR", expected SCHEMA, PROPERTY, GRAPH or OR`},
		{src: "CREATE", err: `1:7: syntax error: found end of input, expected SCHEMA, PROPERTY, GRAPH or OR`},
		{src: "CREATE PROPERTY #", err: `1:17: syntax error: character cannot begin a token: found "#"`},
		{src: "MATCH", err: `1:1: syntax error: found "MATCH", expected CREATE or DROP`},
	} {
		p, err := newParser([]byte(c.src), nil)
		mustNoError(t, err)
		got, err := p.primitiveAhead()
		if c.err != "" {
			mustErrorText(t, err, c.err, "%q", c.src)
			continue
		}
		mustNoError(t, err, "%q", c.src)
		mustEqual(t, c.want, got, "%q", c.src)
		mustEqual(t, 1, p.pos().Column, "%q: primitiveAhead consumes nothing", c.src)
	}
}

// TestCreateGraphParentReadsNoFurtherThanTheBound pins longerParent's bound on
// the <object name> and period pairs it looks past (bd gqlc-ie2fj.2.26). The
// parse refuses a parent of more than MaxPathLength separators at the bound,
// so looking further would only lex and buffer input it never reads: with the
// bound gone the lexer reads all 100 KB here, with it 84 bytes.
func TestCreateGraphParentReadsNoFurtherThanTheBound(t *testing.T) {
	src := "CREATE GRAPH /s " + strings.Repeat("o.", 50_000) + "g gt"
	p, err := newParser([]byte(src), nil)
	mustNoError(t, err)
	_, err = p.parseCreateGraphStatement()
	err = p.finish(err)
	mustErrorIs(t, err, ErrPathTooLong)
	mustEqual(t, `1:80: syntax error: path has too many segments: found "."`, err.Error())
	mustTrue(t, p.lx.off < 4<<10, "the lexer read %d bytes of %d", p.lx.off, len(src))
}

// TestGraphNameThenTypeMatchesCreatedGraphType holds CREATE GRAPH's parent
// split to the type parser (bd gqlc-ie2fj.2.26): graphNameThenTypeAhead must
// accept a type after the graph's name exactly where createdGraphType reads
// one, since both decide from createdGraphTypeAhead.
func TestGraphNameThenTypeMatchesCreatedGraphType(t *testing.T) {
	for _, typ := range []string{
		"ANY", "ANY GRAPH", "ANY PROPERTY GRAPH", "::ANY", "TYPED ANY",
		"LIKE g", ":: LIKE g", "TYPED LIKE g",
		"gt", "::gt", "TYPED gt", "/s/gt", ":: /s/gt", "../s/gt", "$$gt", "HOME_SCHEMA/gt", "CURRENT_SCHEMA/gt", "s.gt",
		"{(:A)}", "GRAPH {(:A)}", "PROPERTY GRAPH {(:A)}", ":: {(:A)}", "TYPED GRAPH {(:A)}",
		"", "1", ":: 1", "TYPED", "AS COPY OF g", "::", "TYPED TYPED gt",
	} {
		p, err := newParser([]byte("g "+typ), nil)
		mustNoError(t, err)
		ahead := p.graphNameThenTypeAhead(0)
		q, err := newParser([]byte(typ), nil)
		mustNoError(t, err)
		_, _, err = q.createdGraphType()
		reads := q.finish(err) == nil && q.atEOF()
		mustEqual(t, reads, ahead, "%q", typ)
	}
}
