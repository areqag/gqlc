package parser

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area REF's tests, and its registration with the ISO production gate
// (gate_test.go). Area REF owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "REF", bead: "gqlc-ie2fj.2.3", files: []string{"ref.go"}, absentRatchet: 0})
}

func TestSchemaReference(t *testing.T) {
	testProduction(t, (*parser).parseSchemaReference, []productionCase{
		{name: "root", src: "/", want: `
			RootSchemaReference @1:1
		`},
		{name: "schema under the root", src: "/s", want: `
			AbsoluteDirectorySchemaReference @1:1
			  Directory: AbsoluteDirectoryPath @1:1
			  Schema: Identifier @1:2
			    Name: "s"
			    Form: regular
		`},
		{name: "schema under directories", src: `/a/"b c"/s`, want: `
			AbsoluteDirectorySchemaReference @1:1
			  Directory: AbsoluteDirectoryPath @1:1
			    Path: SimpleDirectoryPath @1:2
			      Directories: [2]
			        [0] Identifier @1:2
			          Name: "a"
			          Form: regular
			        [1] Identifier @1:4
			          Name: "b c"
			          Form: double-quoted
			  Schema: Identifier @1:10
			    Name: "s"
			    Form: regular
		`},
		{name: "parent then schema", src: ".. s", want: `
			RelativeDirectorySchemaReference @1:1
			  Directory: RelativeDirectoryPath @1:1
			    Parents: 1
			  Schema: Identifier @1:4
			    Name: "s"
			    Form: regular
		`},
		// gqlc's reading of <relative directory path> (bd gqlc-ie2fj.2.23, see
		// relativeDirectoryPath): a single double period may also end in a
		// solidus, and directories may follow it.
		{name: "parent, solidus, schema", src: "../s", want: `
			RelativeDirectorySchemaReference @1:1
			  Directory: RelativeDirectoryPath @1:1
			    Parents: 1
			    Solidus: true
			  Schema: Identifier @1:4
			    Name: "s"
			    Form: regular
		`},
		{name: "parent, directory, schema", src: "../a/s", want: `
			RelativeDirectorySchemaReference @1:1
			  Directory: RelativeDirectoryPath @1:1
			    Parents: 1
			    Solidus: true
			    Path: SimpleDirectoryPath @1:4
			      Directories: [1]
			        [0] Identifier @1:4
			          Name: "a"
			          Form: regular
			  Schema: Identifier @1:6
			    Name: "s"
			    Form: regular
		`},
		{name: "grandparent then schema", src: "../../s", want: `
			RelativeDirectorySchemaReference @1:1
			  Directory: RelativeDirectoryPath @1:1
			    Parents: 2
			    Solidus: true
			  Schema: Identifier @1:7
			    Name: "s"
			    Form: regular
		`},
		{name: "grandparent, directory, schema", src: "../../a/s", want: `
			RelativeDirectorySchemaReference @1:1
			  Directory: RelativeDirectoryPath @1:1
			    Parents: 2
			    Solidus: true
			    Path: SimpleDirectoryPath @1:7
			      Directories: [1]
			        [0] Identifier @1:7
			          Name: "a"
			          Form: regular
			  Schema: Identifier @1:9
			    Name: "s"
			    Form: regular
		`},
		{name: "home schema", src: "home_schema", want: `
			PredefinedSchemaReference @1:1
			  Schema: HOME_SCHEMA
		`},
		{name: "current schema", src: "CURRENT_SCHEMA", want: `
			PredefinedSchemaReference @1:1
			  Schema: CURRENT_SCHEMA
		`},
		{name: "period", src: ".", want: `
			PredefinedSchemaReference @1:1
			  Schema: .
		`},
		{name: "parameter", src: "$$p", want: `
			ReferenceParameterSpecification @1:1
			  Parameter: SubstitutedParameterReference @1:1
			    Name: Identifier @1:3
			      Name: "p"
			      Form: extended
		`},
		{name: "not a schema reference", src: "s", err: `1:1: syntax error: found "s", expected <schema reference>`},
		{name: "general parameter", src: "$p", err: `1:1: syntax error: found "$p", expected <schema reference>`},
		{name: "directory without schema", src: "/a/", err: `1:4: syntax error: found end of input, expected <schema name>`},
		// A schema reference names no trailing solidus; read greedily, s is a
		// directory.
		{name: "trailing solidus", src: "/a/s/", err: `1:6: syntax error: found end of input, expected <schema name>`},
		{name: "reserved schema name", src: "/a/create", err: `1:4: syntax error: found "create", expected <schema name>`},
		// Past one double period, the solidus that ends the path is not optional.
		{name: "grandparent without solidus", src: "../.. s", err: `1:7: syntax error: found "s", expected "/"`},
		{name: "relative without schema", src: "../../", err: `1:7: syntax error: found end of input, expected <schema name>`},
		{name: "period then name", src: ". s", err: `1:3: syntax error: found "s", expected end of input`},
		{
			name: "path too long", src: "/a/b/s", opts: []Option{MaxPathLength(2)},
			err: `1:5: syntax error: path has too many segments: found "/"`,
		},
		// A double period counts as a separator, as each solidus does.
		{
			name: "relative path too long", src: "../../s", opts: []Option{MaxPathLength(2)},
			err: `1:4: syntax error: path has too many segments: found ".."`,
		},
		// relativeHeadAhead stops looking past 2*MaxPathLength tokens; these
		// rows hold that cutoff past any path the bound lets through (bd
		// gqlc-ie2fj.2.3.2). Four parents and a directory reach further than a
		// cutoff of n > 4 would look, and a cutoff short of the bound misreads
		// the directory as the schema.
		{name: "four parents, directory, schema", src: "../../../../a/s", want: `
			RelativeDirectorySchemaReference @1:1
			  Directory: RelativeDirectoryPath @1:1
			    Parents: 4
			    Solidus: true
			    Path: SimpleDirectoryPath @1:13
			      Directories: [1]
			        [0] Identifier @1:13
			          Name: "a"
			          Form: regular
			  Schema: Identifier @1:15
			    Name: "s"
			    Form: regular
		`},
		{name: "relative path at the bound", src: "../../../a/s", opts: []Option{MaxPathLength(7)}, want: `
			RelativeDirectorySchemaReference @1:1
			  Directory: RelativeDirectoryPath @1:1
			    Parents: 3
			    Solidus: true
			    Path: SimpleDirectoryPath @1:10
			      Directories: [1]
			        [0] Identifier @1:10
			          Name: "a"
			          Form: regular
			  Schema: Identifier @1:12
			    Name: "s"
			    Form: regular
		`},
		{
			name: "relative path past the bound", src: "../../../a/s", opts: []Option{MaxPathLength(6)},
			err: `1:11: syntax error: path has too many segments: found "/"`,
		},
		{name: "path at the bound", src: "/a/b/s", opts: []Option{MaxPathLength(3)}, want: `
			AbsoluteDirectorySchemaReference @1:1
			  Directory: AbsoluteDirectoryPath @1:1
			    Path: SimpleDirectoryPath @1:2
			      Directories: [2]
			        [0] Identifier @1:2
			          Name: "a"
			          Form: regular
			        [1] Identifier @1:4
			          Name: "b"
			          Form: regular
			  Schema: Identifier @1:6
			    Name: "s"
			    Form: regular
		`},
	})
}

func TestAbsoluteCatalogSchemaReference(t *testing.T) {
	testProduction(t, (*parser).parseAbsoluteCatalogSchemaReference, []productionCase{
		{name: "root", src: "/", want: `
			RootSchemaReference @1:1
		`},
		{name: "schema", src: "/a/s", want: `
			AbsoluteDirectorySchemaReference @1:1
			  Directory: AbsoluteDirectoryPath @1:1
			    Path: SimpleDirectoryPath @1:2
			      Directories: [1]
			        [0] Identifier @1:2
			          Name: "a"
			          Form: regular
			  Schema: Identifier @1:4
			    Name: "s"
			    Form: regular
		`},
		{name: "relative", src: "..", err: `1:1: syntax error: found "..", expected <absolute catalog schema reference>`},
	})
}

func TestRelativeCatalogSchemaReference(t *testing.T) {
	testProduction(t, (*parser).parseRelativeCatalogSchemaReference, []productionCase{
		{name: "predefined", src: "HOME_SCHEMA", want: `
			PredefinedSchemaReference @1:1
			  Schema: HOME_SCHEMA
		`},
		{name: "directory and schema", src: "..s", want: `
			RelativeDirectorySchemaReference @1:1
			  Directory: RelativeDirectoryPath @1:1
			    Parents: 1
			  Schema: Identifier @1:3
			    Name: "s"
			    Form: regular
		`},
		{name: "absolute", src: "/s", err: `1:1: syntax error: found "/", expected <relative catalog schema reference>`},
	})
}

func TestPredefinedSchemaReference(t *testing.T) {
	testProduction(t, (*parser).parsePredefinedSchemaReference, []productionCase{
		{name: "home schema", src: "Home_Schema", want: `
			PredefinedSchemaReference @1:1
			  Schema: HOME_SCHEMA
		`},
		{name: "current schema", src: "current_schema", want: `
			PredefinedSchemaReference @1:1
			  Schema: CURRENT_SCHEMA
		`},
		{name: "period", src: " .", want: `
			PredefinedSchemaReference @1:2
			  Schema: .
		`},
		{name: "double period", src: "..", err: `1:1: syntax error: found "..", expected <predefined schema reference>`},
		{name: "home graph", src: "HOME_GRAPH", err: `1:1: syntax error: found "HOME_GRAPH", expected <predefined schema reference>`},
	})
}

func TestAbsoluteDirectoryPath(t *testing.T) {
	testProduction(t, (*parser).parseAbsoluteDirectoryPath, []productionCase{
		{name: "root", src: "/", want: `
			AbsoluteDirectoryPath @1:1
		`},
		{name: "directories", src: "/a/b/", want: `
			AbsoluteDirectoryPath @1:1
			  Path: SimpleDirectoryPath @1:2
			    Directories: [2]
			      [0] Identifier @1:2
			        Name: "a"
			        Form: regular
			      [1] Identifier @1:4
			        Name: "b"
			        Form: regular
		`},
		// A name with no solidus after it is not a directory: the path ends
		// before it.
		{name: "name without solidus", src: "/a", err: `1:2: syntax error: found "a", expected end of input`},
		{name: "no solidus", src: "a/", err: `1:1: syntax error: found "a", expected "/"`},
	})
}

func TestRelativeDirectoryPath(t *testing.T) {
	testProduction(t, (*parser).parseRelativeDirectoryPath, []productionCase{
		{name: "parent", src: "..", want: `
			RelativeDirectoryPath @1:1
			  Parents: 1
		`},
		{name: "grandparent", src: "../../", want: `
			RelativeDirectoryPath @1:1
			  Parents: 2
			  Solidus: true
		`},
		{name: "great-grandparent and directories", src: "../../../a/b/", want: `
			RelativeDirectoryPath @1:1
			  Parents: 3
			  Solidus: true
			  Path: SimpleDirectoryPath @1:10
			    Directories: [2]
			      [0] Identifier @1:10
			        Name: "a"
			        Form: regular
			      [1] Identifier @1:12
			        Name: "b"
			        Form: regular
		`},
		{name: "grandparent without solidus", src: "../..", err: `1:6: syntax error: found end of input, expected "/"`},
		// ISO's BNF, read literally, allows a solidus after a single double
		// period only before another double period. gqlc reads it as allowing
		// the solidus, and directories after it, after one double period too
		// (bd gqlc-ie2fj.2.23, see relativeDirectoryPath). Solidus marks it, so
		// ../ is told from .., ISO's spelling (bd gqlc-ie2fj.2.25).
		{name: "parent and solidus", src: "../", want: `
			RelativeDirectoryPath @1:1
			  Parents: 1
			  Solidus: true
		`},
		{name: "parent then directory", src: "../a/", want: `
			RelativeDirectoryPath @1:1
			  Parents: 1
			  Solidus: true
			  Path: SimpleDirectoryPath @1:4
			    Directories: [1]
			      [0] Identifier @1:4
			        Name: "a"
			        Form: regular
		`},
		{name: "period", src: ".", err: `1:1: syntax error: found ".", expected ".."`},
	})
}

func TestSimpleDirectoryPath(t *testing.T) {
	testProduction(t, (*parser).parseSimpleDirectoryPath, []productionCase{
		{name: "one", src: "a/", want: `
			SimpleDirectoryPath @1:1
			  Directories: [1]
			    [0] Identifier @1:1
			      Name: "a"
			      Form: regular
		`},
		{name: "accent-quoted", src: "`a/b`/c/", want: `
			SimpleDirectoryPath @1:1
			  Directories: [2]
			    [0] Identifier @1:1
			      Name: "a/b"
			      Form: accent-quoted
			    [1] Identifier @1:7
			      Name: "c"
			      Form: regular
		`},
		{name: "no solidus", src: "a", err: `1:2: syntax error: found end of input, expected "/"`},
		{name: "empty", src: "/", err: `1:1: syntax error: found "/", expected <directory name>`},
		{name: "reserved", src: "match/", err: `1:1: syntax error: found "match", expected <directory name>`},
	})
}

// parentAndName is a <catalog object parent reference> and the name after it,
// as the productions that call it read them: [ parent ] name.
type parentAndName struct {
	ast.Pos
	Parent ast.CatalogObjectParentReference
	Name   *ast.Identifier
}

// parseParentAndName reads an optional parent reference and then an <object
// name>, as <catalog graph type parent and name> and its kin do.
func parseParentAndName(p *parser) (*parentAndName, error) {
	n := &parentAndName{Pos: p.pos()}
	if p.atCatalogObjectParentReference() {
		parent, err := p.parseCatalogObjectParentReference()
		if err != nil {
			return nil, err
		}
		n.Parent = parent
	}
	name, err := p.parseObjectName()
	if err != nil {
		return nil, err
	}
	n.Name = name
	return n, nil
}

// TestCatalogObjectParentReference reads parent references the way their
// callers do, followed by the name of the object, which the parent reference
// must leave (the top of ref.go).
func TestCatalogObjectParentReference(t *testing.T) {
	testProduction(t, parseParentAndName, []productionCase{
		{name: "no parent", src: "g", want: `
			parentAndName @1:1
			  Name: Identifier @1:1
			    Name: "g"
			    Form: regular
		`},
		{name: "root", src: "/g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: RootSchemaReference @1:1
			  Name: Identifier @1:2
			    Name: "g"
			    Form: regular
		`},
		{name: "schema under the root", src: "/s/g", want: `
			parentAndName @1:1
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
		{name: "schema under directories", src: "/a/b/s/g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:1
			      Directory: AbsoluteDirectoryPath @1:1
			        Path: SimpleDirectoryPath @1:2
			          Directories: [2]
			            [0] Identifier @1:2
			              Name: "a"
			              Form: regular
			            [1] Identifier @1:4
			              Name: "b"
			              Form: regular
			      Schema: Identifier @1:6
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:8
			    Name: "g"
			    Form: regular
		`},
		// Both readings are ISO's: schema s and name g, or the root and name s
		// followed by g. The longer parent is taken.
		{name: "schema then name without solidus", src: "/s g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:1
			      Directory: AbsoluteDirectoryPath @1:1
			      Schema: Identifier @1:2
			        Name: "s"
			        Form: regular
			  Name: Identifier @1:4
			    Name: "g"
			    Form: regular
		`},
		{name: "objects under the root", src: "/o.g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: RootSchemaReference @1:1
			    Objects: [1]
			      [0] Identifier @1:2
			        Name: "o"
			        Form: regular
			  Name: Identifier @1:4
			    Name: "g"
			    Form: regular
		`},
		{name: "objects under a schema", src: "/a/s/o.p.g", want: `
			parentAndName @1:1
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
			    Objects: [2]
			      [0] Identifier @1:6
			        Name: "o"
			        Form: regular
			      [1] Identifier @1:8
			        Name: "p"
			        Form: regular
			  Name: Identifier @1:10
			    Name: "g"
			    Form: regular
		`},
		{name: "objects after a schema without solidus", src: "/a/s o.g", want: `
			parentAndName @1:1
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
			    Objects: [1]
			      [0] Identifier @1:6
			        Name: "o"
			        Form: regular
			  Name: Identifier @1:8
			    Name: "g"
			    Form: regular
		`},
		{name: "home schema and solidus", src: "HOME_SCHEMA/g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: HOME_SCHEMA
			    Solidus: true
			  Name: Identifier @1:13
			    Name: "g"
			    Form: regular
		`},
		{name: "current schema then name", src: "CURRENT_SCHEMA g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: CURRENT_SCHEMA
			  Name: Identifier @1:16
			    Name: "g"
			    Form: regular
		`},
		{name: "period and solidus", src: "./g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: .
			    Solidus: true
			  Name: Identifier @1:3
			    Name: "g"
			    Form: regular
		`},
		{name: "period then object", src: ".o.g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: .
			    Objects: [1]
			      [0] Identifier @1:2
			        Name: "o"
			        Form: regular
			  Name: Identifier @1:4
			    Name: "g"
			    Form: regular
		`},
		{name: "parent, schema, solidus", src: "..s/g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: RelativeDirectorySchemaReference @1:1
			      Directory: RelativeDirectoryPath @1:1
			        Parents: 1
			      Schema: Identifier @1:3
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:5
			    Name: "g"
			    Form: regular
		`},
		{name: "parent, solidus, schema, solidus", src: "../s/g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: RelativeDirectorySchemaReference @1:1
			      Directory: RelativeDirectoryPath @1:1
			        Parents: 1
			        Solidus: true
			      Schema: Identifier @1:4
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:6
			    Name: "g"
			    Form: regular
		`},
		{name: "parent, directory, schema", src: "../a/s/g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: RelativeDirectorySchemaReference @1:1
			      Directory: RelativeDirectoryPath @1:1
			        Parents: 1
			        Solidus: true
			        Path: SimpleDirectoryPath @1:4
			          Directories: [1]
			            [0] Identifier @1:4
			              Name: "a"
			              Form: regular
			      Schema: Identifier @1:6
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:8
			    Name: "g"
			    Form: regular
		`},
		{name: "grandparent, schema, solidus", src: "../../s/g", want: `
			parentAndName @1:1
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
			    Name: "g"
			    Form: regular
		`},
		{name: "grandparent, directory, schema", src: "../../a/s/g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: RelativeDirectorySchemaReference @1:1
			      Directory: RelativeDirectoryPath @1:1
			        Parents: 2
			        Solidus: true
			        Path: SimpleDirectoryPath @1:7
			          Directories: [1]
			            [0] Identifier @1:7
			              Name: "a"
			              Form: regular
			      Schema: Identifier @1:9
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:11
			    Name: "g"
			    Form: regular
		`},
		{name: "four parents, directory, schema", src: "../../../../a/s/g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: RelativeDirectorySchemaReference @1:1
			      Directory: RelativeDirectoryPath @1:1
			        Parents: 4
			        Solidus: true
			        Path: SimpleDirectoryPath @1:13
			          Directories: [1]
			            [0] Identifier @1:13
			              Name: "a"
			              Form: regular
			      Schema: Identifier @1:15
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:17
			    Name: "g"
			    Form: regular
		`},
		{name: "grandparent, schema, name", src: "../../s g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: RelativeDirectorySchemaReference @1:1
			      Directory: RelativeDirectoryPath @1:1
			        Parents: 2
			        Solidus: true
			      Schema: Identifier @1:7
			        Name: "s"
			        Form: regular
			  Name: Identifier @1:9
			    Name: "g"
			    Form: regular
		`},
		{name: "parameter and solidus", src: "$$p/g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: ReferenceParameterSpecification @1:1
			      Parameter: SubstitutedParameterReference @1:1
			        Name: Identifier @1:3
			          Name: "p"
			          Form: extended
			    Solidus: true
			  Name: Identifier @1:5
			    Name: "g"
			    Form: regular
		`},
		{name: "parameter then object", src: "$$p o.g", want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: ReferenceParameterSpecification @1:1
			      Parameter: SubstitutedParameterReference @1:1
			        Name: Identifier @1:3
			          Name: "p"
			          Form: extended
			    Objects: [1]
			      [0] Identifier @1:5
			        Name: "o"
			        Form: regular
			  Name: Identifier @1:7
			    Name: "g"
			    Form: regular
		`},
		{name: "objects only", src: `a."b".g`, want: `
			parentAndName @1:1
			  Parent: ObjectParentReference @1:1
			    Objects: [2]
			      [0] Identifier @1:1
			        Name: "a"
			        Form: regular
			      [1] Identifier @1:3
			        Name: "b"
			        Form: double-quoted
			  Name: Identifier @1:7
			    Name: "g"
			    Form: regular
		`},
		// A relative catalog schema reference always names a schema, so in
		// ../../g there is no name left for the object.
		{name: "relative path leaves no name", src: "../../g", err: `1:8: syntax error: found end of input, expected <object name>`},
		{name: "one-level relative path leaves no name", src: "../g", err: `1:5: syntax error: found end of input, expected <object name>`},
		{name: "schema leaves no name", src: "/a/", err: `1:4: syntax error: found end of input, expected <object name>`},
		{name: "trailing period", src: "/s/o.", err: `1:6: syntax error: found end of input, expected <object name>`},
		{name: "reserved name", src: "/s/match", err: `1:4: syntax error: found "match", expected <object name>`},
		{
			name: "path too long", src: "/a/b/s/g", opts: []Option{MaxPathLength(3)},
			err: `1:7: syntax error: path has too many segments: found "/"`,
		},
		// The parent reference is one path: the periods after its object names
		// count with its solidi.
		{
			name: "objects make the path too long", src: "/a/s/o.p.g", opts: []Option{MaxPathLength(4)},
			err: `1:9: syntax error: path has too many segments: found "."`,
		},
		// The period of a <predefined schema reference> is a name, not a
		// separator.
		{name: "period is not a separator", src: "./g", opts: []Option{MaxPathLength(1)}, want: `
			parentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: PredefinedSchemaReference @1:1
			      Schema: .
			    Solidus: true
			  Name: Identifier @1:3
			    Name: "g"
			    Form: regular
		`},
	})
}

func TestCatalogObjectParentReferenceAlone(t *testing.T) {
	testProduction(t, (*parser).parseCatalogObjectParentReference, []productionCase{
		{name: "objects", src: "a.", want: `
			ObjectParentReference @1:1
			  Objects: [1]
			    [0] Identifier @1:1
			      Name: "a"
			      Form: regular
		`},
		{name: "name alone", src: "g", err: `1:1: syntax error: found "g", expected <catalog object parent reference>`},
		{name: "symbol", src: "(", err: `1:1: syntax error: found "(", expected <catalog object parent reference>`},
	})
}

// TestAtCatalogObjectParentReference pins the one lookahead for where a
// <catalog object parent reference> opens before an object's name. Areas CAT
// and STMT call it rather than keep copies of the set (bd gqlc-ie2fj.6.16,
// gqlc-ie2fj.2.3.1): the rows are the union of the three tables those copies
// had, so a source on which two of them would have disagreed ($$p alone, $$p(,
// $$p.) is pinned here once.
func TestAtCatalogObjectParentReference(t *testing.T) {
	for src, want := range map[string]bool{
		// A <schema reference> other than a parameter opens one.
		"/": true, "/g": true, "/s/g": true, "..": true, "..s/g": true, "../g": true,
		".": true, "./g": true, ".g": true, "HOME_SCHEMA/g": true, "current_schema/g": true,
		"CURRENT_SCHEMA g": true,
		// A $$ parameter opens one only before a solidus or a name.
		"$$p/g": true, "$$p g": true, "$$p `g`": true, "$$p o.g": true,
		"$$p": false, "$$p(": false, "$$p.": false, "$$p MATCH": false,
		// An <object name> opens one only before a period.
		"a.g": true, "a.": true, "`a`.g": true, `"a".g`: true,
		"g": false, "`g`": false, "g g": false, "g/u": false, "a/": false, "g LIKE h": false,
		"match.": false, "SELECT.g": false, "HOME_GRAPH": false, "IF": false,
		"$p": false, "(": false, "": false,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err, "%q", src)
		mustEqual(t, want, p.atCatalogObjectParentReference(), "%q", src)
		mustEqual(t, 1, p.pos().Column, "%q: the lookahead consumes nothing", src)
	}
}

// TestGraphTypeReference pins both alternatives: the <reference parameter
// specification> area REF reads, and area STMT's <catalog graph type parent and
// name>, whose parent reference is REF's again.
func TestGraphTypeReference(t *testing.T) {
	testProduction(t, (*parser).parseGraphTypeReference, []productionCase{
		{name: "name", src: "gt", want: `
			CatalogGraphTypeParentAndName @1:1
			  Name: Identifier @1:1
			    Name: "gt"
			    Form: regular
		`},
		{name: "schema and name", src: "/s/gt", want: `
			CatalogGraphTypeParentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: AbsoluteDirectorySchemaReference @1:1
			      Directory: AbsoluteDirectoryPath @1:1
			      Schema: Identifier @1:2
			        Name: "s"
			        Form: regular
			    Solidus: true
			  Name: Identifier @1:4
			    Name: "gt"
			    Form: regular
		`},
		{name: "parameter schema and name", src: "$$p/gt", want: `
			CatalogGraphTypeParentAndName @1:1
			  Parent: SchemaObjectParentReference @1:1
			    Schema: ReferenceParameterSpecification @1:1
			      Parameter: SubstitutedParameterReference @1:1
			        Name: Identifier @1:3
			          Name: "p"
			          Form: extended
			    Solidus: true
			  Name: Identifier @1:5
			    Name: "gt"
			    Form: regular
		`},
		{name: "objects and name", src: "a.b.gt", want: `
			CatalogGraphTypeParentAndName @1:1
			  Parent: ObjectParentReference @1:1
			    Objects: [2]
			      [0] Identifier @1:1
			        Name: "a"
			        Form: regular
			      [1] Identifier @1:3
			        Name: "b"
			        Form: regular
			  Name: Identifier @1:5
			    Name: "gt"
			    Form: regular
		`},
		{name: "parameter", src: "$$gt", want: `
			ReferenceParameterSpecification @1:1
			  Parameter: SubstitutedParameterReference @1:1
			    Name: Identifier @1:3
			      Name: "gt"
			      Form: extended
		`},
	})
}

// TestGraphTypeReferenceDispatch checks that a $$ parameter followed by a
// solidus or a name is not read as a <reference parameter specification>: it
// is the schema of area STMT's <catalog graph type parent and name>.
func TestGraphTypeReferenceDispatch(t *testing.T) {
	for _, src := range []string{"$$p/g", "$$p g", "$$p o.g", "g", "/s/g"} {
		p, err := newParser([]byte(src), nil)
		if err != nil {
			t.Fatal(err)
		}
		n, err := p.parseGraphTypeReference()
		if _, ok := n.(*ast.ReferenceParameterSpecification); ok && err == nil {
			t.Errorf("%q: read as a <reference parameter specification>", src)
		}
	}
}

func TestReferenceParameterSpecification(t *testing.T) {
	testProduction(t, (*parser).parseReferenceParameterSpecification, []productionCase{
		{name: "parameter", src: " $$p", want: `
			ReferenceParameterSpecification @1:2
			  Parameter: SubstitutedParameterReference @1:2
			    Name: Identifier @1:4
			      Name: "p"
			      Form: extended
		`},
		{name: "general parameter", src: "$p", err: `1:1: syntax error: found "$p", expected <reference parameter specification>`},
		{name: "name", src: "p", err: `1:1: syntax error: found "p", expected <reference parameter specification>`},
	})
}

func TestSubstitutedParameterReference(t *testing.T) {
	testProduction(t, (*parser).parseSubstitutedParameterReference, []productionCase{
		{name: "extended", src: "$$1a", want: `
			SubstitutedParameterReference @1:1
			  Name: Identifier @1:3
			    Name: "1a"
			    Form: extended
		`},
		{name: "accent-quoted", src: "$$`a b`", want: `
			SubstitutedParameterReference @1:1
			  Name: Identifier @1:3
			    Name: "a b"
			    Form: accent-quoted
		`},
		{name: "general parameter", src: "$p", err: `1:1: syntax error: found "$p", expected <substituted parameter reference>`},
		{name: "end of input", src: "", err: `1:1: syntax error: found end of input, expected <substituted parameter reference>`},
	})
}

// TestExternalObjectReference pins the reading of <external object reference>
// registered in ref.go: it has no syntax, so every token is refused, expecting
// the production.
func TestExternalObjectReference(t *testing.T) {
	testProduction(t, (*parser).parseExternalObjectReference, []productionCase{
		{name: "name", src: "g", err: `1:1: syntax error: found "g", expected <external object reference>`},
		{name: "string", src: `'http://example.com/g'`, err: `1:1: syntax error: found "'http://example.com/g'", expected <external object reference>`},
		{name: "path", src: "/s/g", err: `1:1: syntax error: found "/", expected <external object reference>`},
		{name: "end of input", src: "", err: `1:1: syntax error: found end of input, expected <external object reference>`},
	})
	for _, r := range readings {
		if r.production == "external object reference" {
			if r.file != "ref.go" || r.pin != "TestExternalObjectReference" {
				t.Errorf("reading registered from %s with pin %s", r.file, r.pin)
			}
			return
		}
	}
	t.Error("no reading of <external object reference> is registered")
}

// TestREFSyntaxErrors checks that the area's refusals are *SyntaxErrors, so
// that callers can tell them from ErrUnimplemented.
func TestREFSyntaxErrors(t *testing.T) {
	p, err := newParser([]byte("/a/"), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.parseSchemaReference()
	var se *SyntaxError
	mustErrorAs(t, err, &se)
}

// TestREFLookaheadIsBounded holds the lookahead of a reference to the path
// bound (review of PR #3207, finding 1): a chain of directories far past
// MaxPathLength is refused at the bound having buffered only about as many
// tokens as the bound allows, not the whole chain.
func TestREFLookaheadIsBounded(t *testing.T) {
	src := "/" + strings.Repeat("a/", 100_000) + "s"
	for name, parse := range map[string]func(*parser) error{
		"schema reference": func(p *parser) error { _, err := p.parseSchemaReference(); return err },
		"parent reference": func(p *parser) error { _, err := p.parseCatalogObjectParentReference(); return err },
	} {
		p := mustParser(t, src)
		err := parse(p)
		mustErrorText(t, err, `1:65: syntax error: path has too many segments: found "/"`)
		if limit := 2*DefaultMaxPathLength + 8; len(p.buf) > limit {
			t.Errorf("%s: %d tokens buffered, want at most %d", name, len(p.buf), limit)
		}
	}
	rel := strings.Repeat("../", 100_000) + "s"
	p := mustParser(t, rel)
	_, err := p.parseSchemaReference()
	mustErrorIs(t, err, ErrPathTooLong)
	if limit := 2*DefaultMaxPathLength + 8; len(p.buf) > limit {
		t.Errorf("relative: %d tokens buffered, want at most %d", len(p.buf), limit)
	}
}

// TestREFLookaheadIsLinear reads a long chain under a bound raised out of the
// way. Each directory must be looked at a bounded number of times: reading the
// rest of the chain again for every directory, as simpleDirectoryPath once did,
// takes minutes here where a linear read takes milliseconds.
func TestREFLookaheadIsLinear(t *testing.T) {
	const pairs = 50_000
	src := "/" + strings.Repeat("a/", pairs) + "s/g"
	done := make(chan error, 1)
	go func() {
		p, err := newParser([]byte(src), []Option{MaxPathLength(1 << 30)})
		if err == nil {
			var ref ast.CatalogObjectParentReference
			ref, err = p.parseCatalogObjectParentReference()
			if err == nil {
				parent, isSchema := ref.(*ast.SchemaObjectParentReference)
				var abs *ast.AbsoluteDirectorySchemaReference
				if isSchema {
					abs, isSchema = parent.Schema.(*ast.AbsoluteDirectorySchemaReference)
				}
				switch {
				case !isSchema:
					err = fmt.Errorf("parent is %s, want an absolute directory path and name", ast.Dump(ref))
				case len(abs.Directory.Path.Directories) != pairs:
					err = fmt.Errorf("%d directories, want %d", len(abs.Directory.Path.Directories), pairs)
				}
			}
		}
		done <- err
	}()
	select {
	case err := <-done:
		mustNoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatalf("%d directories took over 10s: the lookahead is not linear", pairs)
	}
}
