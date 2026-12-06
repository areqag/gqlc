package parser

import (
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area VCON's tests, and its registration with the ISO production gate
// (gate_test.go). Area VCON owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal
// to the count of its productions still absent, which the gate prints.
//
// A row that reaches area NODE, EDGE, NEST or STMT pins the whole tree, so
// the node under this area's says which branch its code took (decision 4 in
// particular).

func init() {
	registerArea(gateArea{name: "VCON", bead: "gqlc-ie2fj.2.8", files: []string{"vcon.go"}, absentRatchet: 0})
}

func parseVT(p *parser) (ast.ValueType, error) { return p.parseValueType() }

func TestPathValueType(t *testing.T) {
	testProduction(t, (*parser).parsePathValueType, []productionCase{
		{name: "path", src: "PATH", want: `PathValueType @1:1`},
		{name: "any case", src: "path not null", want: `
			PathValueType @1:1
			  NotNull: NotNull @1:6`},
		{name: "NOT alone is left", src: "PATH NOT", err: `1:6: syntax error: found "NOT", expected end of input`},
		{name: "not PATH", src: "LIST", err: `1:1: syntax error: found "LIST", expected PATH`},
	})
}

func TestConstructedValueType(t *testing.T) {
	testProduction(t, (*parser).parseConstructedValueType, []productionCase{
		{name: "path", src: "PATH", want: `PathValueType @1:1`},
		{name: "list", src: "ARRAY", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:1
			    Synonym: ListValueTypeNameSynonym @1:1
			      Keyword: "ARRAY"`},
		{name: "group list", src: "GROUP LIST", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:1
			    Group: true
			    Synonym: ListValueTypeNameSynonym @1:7
			      Keyword: "LIST"`},
		{name: "record", src: "RECORD", want: `
			RecordType @1:1
			  Record: true`},
		{name: "any record", src: "ANY RECORD", want: `
			RecordType @1:1
			  Any: true
			  Record: true`},
		{name: "braced record", src: "{}", want: `
			RecordType @1:1
			  Fields: FieldTypesSpecification @1:1`},
		{name: "GROUP alone opens nothing", src: "GROUP BY", err: `1:1: syntax error: found "GROUP", expected <constructed value type>`},
		{name: "ANY alone opens nothing", src: "ANY", err: `1:1: syntax error: found "ANY", expected <constructed value type>`},
	})
}

func TestListValueType(t *testing.T) {
	testProduction(t, (*parser).parseListValueType, []productionCase{
		{name: "bare", src: "LIST", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:1
			    Synonym: ListValueTypeNameSynonym @1:1
			      Keyword: "LIST"`},
		{name: "angled, max length, not null", src: "GROUP LIST<PATH>[5] NOT NULL", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:1
			    Group: true
			    Synonym: ListValueTypeNameSynonym @1:7
			      Keyword: "LIST"
			  ElementType: PathValueType @1:12
			  MaxLength: MaxLength @1:18
			    Value: UnsignedInteger @1:18
			      Text: "5"
			      Base: 10
			  NotNull: NotNull @1:21`},
		{name: "bare with max length", src: "array[0x10]", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:1
			    Synonym: ListValueTypeNameSynonym @1:1
			      Keyword: "ARRAY"
			  MaxLength: MaxLength @1:7
			    Value: UnsignedInteger @1:7
			      Text: "0x10"
			      Base: 16`},
		{name: "nested angles", src: "LIST<LIST<PATH>>", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:1
			    Synonym: ListValueTypeNameSynonym @1:1
			      Keyword: "LIST"
			  ElementType: ListValueType @1:6
			    Name: ListValueTypeName @1:6
			      Synonym: ListValueTypeNameSynonym @1:6
			        Keyword: "LIST"
			    ElementType: PathValueType @1:11`},
		{name: "postfix", src: "PATH ARRAY[3] NOT NULL", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:6
			    Synonym: ListValueTypeNameSynonym @1:6
			      Keyword: "ARRAY"
			  ElementType: PathValueType @1:1
			  Postfix: true
			  MaxLength: MaxLength @1:12
			    Value: UnsignedInteger @1:12
			      Text: "3"
			      Base: 10
			  NotNull: NotNull @1:15`},
		{name: "postfix after NOT NULL", src: "PATH NOT NULL LIST", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:15
			    Synonym: ListValueTypeNameSynonym @1:15
			      Keyword: "LIST"
			  ElementType: PathValueType @1:1
			    NotNull: NotNull @1:6
			  Postfix: true`},
		{name: "postfix chain nests leftwards", src: "PATH ARRAY GROUP LIST", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:12
			    Group: true
			    Synonym: ListValueTypeNameSynonym @1:18
			      Keyword: "LIST"
			  ElementType: ListValueType @1:1
			    Name: ListValueTypeName @1:6
			      Synonym: ListValueTypeNameSynonym @1:6
			        Keyword: "ARRAY"
			    ElementType: PathValueType @1:1
			    Postfix: true
			  Postfix: true`},
		{name: "LIST LIST is a list of lists", src: "LIST LIST", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:6
			    Synonym: ListValueTypeNameSynonym @1:6
			      Keyword: "LIST"
			  ElementType: ListValueType @1:1
			    Name: ListValueTypeName @1:1
			      Synonym: ListValueTypeNameSynonym @1:1
			        Keyword: "LIST"
			  Postfix: true`},
		{name: "angled list continued", src: "LIST<PATH> ARRAY", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:12
			    Synonym: ListValueTypeNameSynonym @1:12
			      Keyword: "ARRAY"
			  ElementType: ListValueType @1:1
			    Name: ListValueTypeName @1:1
			      Synonym: ListValueTypeNameSynonym @1:1
			        Keyword: "LIST"
			    ElementType: PathValueType @1:6
			  Postfix: true`},
		{name: "angle unclosed", src: "LIST<PATH", err: `1:10: syntax error: found end of input, expected ">"`},
		{name: "bracket unclosed", src: "LIST[5", err: `1:7: syntax error: found end of input, expected "]"`},
		{name: "a value type that is no list", src: "PATH", err: `1:5: syntax error: found end of input, expected <list value type name>`},
		{name: "union is no list", src: "PATH | PATH LIST", err: `1:17: syntax error: found end of input, expected <list value type name>`},
		{
			name: "angle depth counts", src: "LIST<LIST<PATH>>", opts: []Option{MaxDepth(1)},
			err: `1:10: syntax error: brackets nested too deep: found "<"`,
		},
		{
			name: "max length bracket counts", src: "LIST<PATH ARRAY[2]>", opts: []Option{MaxDepth(1)},
			err: `1:16: syntax error: brackets nested too deep: found "["`,
		},
	})
}

func TestListValueTypeName(t *testing.T) {
	testProduction(t, (*parser).parseListValueTypeName, []productionCase{
		{name: "group array", src: "group array", want: `
			ListValueTypeName @1:1
			  Group: true
			  Synonym: ListValueTypeNameSynonym @1:7
			    Keyword: "ARRAY"`},
		{name: "GROUP alone", src: "GROUP", err: `1:6: syntax error: found end of input, expected LIST or ARRAY`},
	})
	testProduction(t, (*parser).parseListValueTypeNameSynonym, []productionCase{
		{name: "list", src: "List", want: `
			ListValueTypeNameSynonym @1:1
			  Keyword: "LIST"`},
		{name: "neither", src: "SET", err: `1:1: syntax error: found "SET", expected LIST or ARRAY`},
	})
}

func TestRecordType(t *testing.T) {
	testProduction(t, (*parser).parseRecordType, []productionCase{
		{name: "open", src: "RECORD NOT NULL", want: `
			RecordType @1:1
			  Record: true
			  NotNull: NotNull @1:8`},
		{name: "RECORD before braces is closed", src: "RECORD {a PATH}", want: `
			RecordType @1:1
			  Record: true
			  Fields: FieldTypesSpecification @1:8
			    List: FieldTypeList @1:9
			      Fields: [1]
			        [0] FieldType @1:9
			          Name: Identifier @1:9
			            Name: "a"
			            Form: regular
			          Type: PathValueType @1:11`},
		{name: "braces alone", src: "{} NOT NULL", want: `
			RecordType @1:1
			  Fields: FieldTypesSpecification @1:1
			  NotNull: NotNull @1:4`},
		{name: "ANY RECORD takes no fields", src: "ANY RECORD {}", err: `1:12: syntax error: found "{", expected end of input`},
		{name: "ANY alone", src: "ANY", err: `1:4: syntax error: found end of input, expected RECORD`},
	})
}

func TestFieldTypes(t *testing.T) {
	testProduction(t, (*parser).parseFieldTypesSpecification, []productionCase{
		{name: "empty", src: "{ }", want: `FieldTypesSpecification @1:1`},
		{name: "two", src: `{a PATH, "b c" ANY RECORD}`, want: `
			FieldTypesSpecification @1:1
			  List: FieldTypeList @1:2
			    Fields: [2]
			      [0] FieldType @1:2
			        Name: Identifier @1:2
			          Name: "a"
			          Form: regular
			        Type: PathValueType @1:4
			      [1] FieldType @1:10
			        Name: Identifier @1:10
			          Name: "b c"
			          Form: double-quoted
			        Type: RecordType @1:16
			          Any: true
			          Record: true`},
		{name: "unclosed after a field", src: "{a PATH", err: `1:8: syntax error: found end of input, expected "," or "}"`},
		{name: "trailing comma", src: "{a PATH,}", err: `1:9: syntax error: found "}", expected <field name>`},
		{name: "reserved name", src: "{PATH PATH}", err: `1:2: syntax error: found "PATH", expected <field name>`},
		{name: "no brace", src: "a PATH", err: `1:1: syntax error: found "a", expected "{"`},
		{
			name: "brace depth counts", src: "{a {b PATH}}", opts: []Option{MaxDepth(1)},
			err: `1:4: syntax error: brackets nested too deep: found "{"`,
		},
		{name: "braces give their level back", src: "{a {}, b {}}", opts: []Option{MaxDepth(2)}, want: `
			FieldTypesSpecification @1:1
			  List: FieldTypeList @1:2
			    Fields: [2]
			      [0] FieldType @1:2
			        Name: Identifier @1:2
			          Name: "a"
			          Form: regular
			        Type: RecordType @1:4
			          Fields: FieldTypesSpecification @1:4
			      [1] FieldType @1:8
			        Name: Identifier @1:8
			          Name: "b"
			          Form: regular
			        Type: RecordType @1:10
			          Fields: FieldTypesSpecification @1:10`},
		{name: "a bar gives its level back", src: "{a PATH | PATH, b {c {}}}", opts: []Option{MaxDepth(3)}, want: `
			FieldTypesSpecification @1:1
			  List: FieldTypeList @1:2
			    Fields: [2]
			      [0] FieldType @1:2
			        Name: Identifier @1:2
			          Name: "a"
			          Form: regular
			        Type: ClosedDynamicUnionType @1:4
			          Components: ComponentTypeList @1:4
			            Types: [2]
			              [0] PathValueType @1:4
			              [1] PathValueType @1:11
			      [1] FieldType @1:17
			        Name: Identifier @1:17
			          Name: "b"
			          Form: regular
			        Type: RecordType @1:19
			          Fields: FieldTypesSpecification @1:19
			            List: FieldTypeList @1:20
			              Fields: [1]
			                [0] FieldType @1:20
			                  Name: Identifier @1:20
			                    Name: "c"
			                    Form: regular
			                  Type: RecordType @1:22
			                    Fields: FieldTypesSpecification @1:22`},
	})
	testProduction(t, (*parser).parseFieldTypeList, []productionCase{
		{name: "one", src: "a PATH", want: `
			FieldTypeList @1:1
			  Fields: [1]
			    [0] FieldType @1:1
			      Name: Identifier @1:1
			        Name: "a"
			        Form: regular
			      Type: PathValueType @1:3`},
	})
	testProduction(t, (*parser).parseFieldType, []productionCase{
		{name: "double colon", src: "a :: PATH", want: `
			FieldType @1:1
			  Name: Identifier @1:1
			    Name: "a"
			    Form: regular
			  Typed: Typed @1:3
			  Type: PathValueType @1:6
		`},
		{name: "TYPED", src: "a TYPED PATH", want: `
			FieldType @1:1
			  Name: Identifier @1:1
			    Name: "a"
			    Form: regular
			  Typed: Typed @1:3
			    Keyword: true
			  Type: PathValueType @1:9
		`},
		{name: "list field", src: "tags PATH ARRAY", want: `
			FieldType @1:1
			  Name: Identifier @1:1
			    Name: "tags"
			    Form: regular
			  Type: ListValueType @1:6
			    Name: ListValueTypeName @1:11
			      Synonym: ListValueTypeNameSynonym @1:11
			        Keyword: "ARRAY"
			    ElementType: PathValueType @1:6
			    Postfix: true`},
	})
}

func TestDynamicUnionType(t *testing.T) {
	testProduction(t, (*parser).parseDynamicUnionType, []productionCase{
		{name: "open", src: "ANY", want: `OpenDynamicUnionType @1:1`},
		{name: "open value not null", src: "ANY VALUE NOT NULL", want: `
			OpenDynamicUnionType @1:1
			  Value: true
			  NotNull: NotNull @1:11`},
		{name: "property value", src: "PROPERTY VALUE", want: `DynamicPropertyValueType @1:1`},
		{name: "any property value", src: "ANY PROPERTY VALUE NOT NULL", want: `
			DynamicPropertyValueType @1:1
			  Any: true
			  NotNull: NotNull @1:20`},
		{name: "angled", src: "ANY<PATH | RECORD>", want: `
			ClosedDynamicUnionType @1:1
			  Angled: true
			  Components: ComponentTypeList @1:5
			    Types: [2]
			      [0] PathValueType @1:5
			      [1] RecordType @1:12
			        Record: true`},
		{name: "angled value, one component", src: "ANY VALUE <PATH>", want: `
			ClosedDynamicUnionType @1:1
			  Angled: true
			  Value: true
			  Components: ComponentTypeList @1:12
			    Types: [1]
			      [0] PathValueType @1:12`},
		{name: "bare", src: "PATH | RECORD", want: `
			ClosedDynamicUnionType @1:1
			  Components: ComponentTypeList @1:1
			    Types: [2]
			      [0] PathValueType @1:1
			      [1] RecordType @1:8
			        Record: true`},
		{name: "PROPERTY alone", src: "PROPERTY", err: `1:9: syntax error: found end of input, expected VALUE`},
		{name: "angled unclosed", src: "ANY<PATH", err: `1:9: syntax error: found end of input, expected ">"`},
		{name: "angled union takes no NOT NULL", src: "ANY<PATH> NOT NULL", err: `1:11: syntax error: found "NOT", expected end of input`},
	})
	testProduction(t, (*parser).parseOpenDynamicUnionType, []productionCase{
		{name: "any value", src: "any value", want: `
			OpenDynamicUnionType @1:1
			  Value: true`},
	})
	testProduction(t, (*parser).parseDynamicPropertyValueType, []productionCase{
		{name: "ANY PROPERTY alone", src: "ANY PROPERTY", err: `1:13: syntax error: found end of input, expected VALUE`},
	})
	testProduction(t, (*parser).parseClosedDynamicUnionType, []productionCase{
		{name: "one bare component", src: "PATH", want: `
			ClosedDynamicUnionType @1:1
			  Components: ComponentTypeList @1:1
			    Types: [1]
			      [0] PathValueType @1:1`},
	})
	testProduction(t, (*parser).parseComponentTypeList, []productionCase{
		{name: "three", src: "PATH | LIST | RECORD", want: `
			ComponentTypeList @1:1
			  Types: [3]
			    [0] PathValueType @1:1
			    [1] ListValueType @1:8
			      Name: ListValueTypeName @1:8
			        Synonym: ListValueTypeNameSynonym @1:8
			          Keyword: "LIST"
			    [2] RecordType @1:15
			      Record: true`},
		{name: "dangling bar", src: "PATH |", err: `1:7: syntax error: found end of input, expected <value type>`},
	})
	testProduction(t, (*parser).parseComponentType, []productionCase{
		{name: "a value type", src: "PATH", want: `PathValueType @1:1`},
	})
}

// TestValueTypeSuffixDecisions pins decisions 1 to 3 of vcon.go, as the
// suffixes this area registers continue a <value type>.
func TestValueTypeSuffixDecisions(t *testing.T) {
	testProduction(t, parseVT, []productionCase{
		{name: "1: a list suffix binds tighter than a bar", src: "PATH | RECORD LIST | ANY", want: `
			ClosedDynamicUnionType @1:1
			  Components: ComponentTypeList @1:1
			    Types: [3]
			      [0] PathValueType @1:1
			      [1] ListValueType @1:8
			        Name: ListValueTypeName @1:15
			          Synonym: ListValueTypeNameSynonym @1:15
			            Keyword: "LIST"
			        ElementType: RecordType @1:8
			          Record: true
			        Postfix: true
			      [2] OpenDynamicUnionType @1:22`},
		{name: "1: a list before the first bar", src: "PATH LIST | PATH", want: `
			ClosedDynamicUnionType @1:1
			  Components: ComponentTypeList @1:1
			    Types: [2]
			      [0] ListValueType @1:1
			        Name: ListValueTypeName @1:6
			          Synonym: ListValueTypeNameSynonym @1:6
			            Keyword: "LIST"
			        ElementType: PathValueType @1:1
			        Postfix: true
			      [1] PathValueType @1:13`},
		{name: "1: a list of a union is angled", src: "LIST<PATH | ANY>", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:1
			    Synonym: ListValueTypeNameSynonym @1:1
			      Keyword: "LIST"
			  ElementType: ClosedDynamicUnionType @1:6
			    Components: ComponentTypeList @1:6
			      Types: [2]
			        [0] PathValueType @1:6
			        [1] OpenDynamicUnionType @1:13`},
		{name: "2: a bare union is flat", src: "PATH | RECORD | ANY", want: `
			ClosedDynamicUnionType @1:1
			  Components: ComponentTypeList @1:1
			    Types: [3]
			      [0] PathValueType @1:1
			      [1] RecordType @1:8
			        Record: true
			      [2] OpenDynamicUnionType @1:17`},
		{name: "2: an angled union is a component", src: "ANY<PATH | RECORD> | ANY VALUE", want: `
			ClosedDynamicUnionType @1:1
			  Components: ComponentTypeList @1:1
			    Types: [2]
			      [0] ClosedDynamicUnionType @1:1
			        Angled: true
			        Components: ComponentTypeList @1:5
			          Types: [2]
			            [0] PathValueType @1:5
			            [1] RecordType @1:12
			              Record: true
			      [1] OpenDynamicUnionType @1:22
			        Value: true`},
		{name: "2: a union inside angles is flat too", src: "ANY<PATH | PATH | PATH>", want: `
			ClosedDynamicUnionType @1:1
			  Angled: true
			  Components: ComponentTypeList @1:5
			    Types: [3]
			      [0] PathValueType @1:5
			      [1] PathValueType @1:12
			      [2] PathValueType @1:19`},
		{name: "3: GROUP BY is left to the caller", src: "PATH GROUP BY", err: `1:6: syntax error: found "GROUP", expected end of input`},
		{name: "3: GROUP LIST continues", src: "PATH GROUP ARRAY", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:6
			    Group: true
			    Synonym: ListValueTypeNameSynonym @1:12
			      Keyword: "ARRAY"
			  ElementType: PathValueType @1:1
			  Postfix: true`},
		{
			name: "a bar counts one level", src: "PATH | PATH | PATH", opts: []Option{MaxDepth(1)},
			err: `1:13: syntax error: brackets nested too deep: found "|"`,
		},
		{name: "max length bracket gives its level back", src: "LIST<PATH ARRAY[2]> | LIST<PATH>", opts: []Option{MaxDepth(2)}, want: `
			ClosedDynamicUnionType @1:1
			  Components: ComponentTypeList @1:1
			    Types: [2]
			      [0] ListValueType @1:1
			        Name: ListValueTypeName @1:1
			          Synonym: ListValueTypeNameSynonym @1:1
			            Keyword: "LIST"
			        ElementType: ListValueType @1:6
			          Name: ListValueTypeName @1:11
			            Synonym: ListValueTypeNameSynonym @1:11
			              Keyword: "ARRAY"
			          ElementType: PathValueType @1:6
			          Postfix: true
			          MaxLength: MaxLength @1:17
			            Value: UnsignedInteger @1:17
			              Text: "2"
			              Base: 10
			      [1] ListValueType @1:23
			        Name: ListValueTypeName @1:23
			          Synonym: ListValueTypeNameSynonym @1:23
			            Keyword: "LIST"
			        ElementType: PathValueType @1:28`},
		{name: "as many components as levels", src: "PATH | PATH | PATH", opts: []Option{MaxDepth(2)}, want: `
			ClosedDynamicUnionType @1:1
			  Components: ComponentTypeList @1:1
			    Types: [3]
			      [0] PathValueType @1:1
			      [1] PathValueType @1:8
			      [2] PathValueType @1:15`},
		{
			name: "the default bound holds", src: strings.Repeat("PATH | ", DefaultMaxDepth+1) + "PATH",
			err: `1:902: syntax error: brackets nested too deep: found "|"`,
		},
	})
}

func TestReferenceValueType(t *testing.T) {
	testProduction(t, (*parser).parseReferenceValueType, []productionCase{
		{name: "graph", src: "GRAPH", want: `OpenGraphReferenceValueType @1:1`},
		{name: "any property graph not null", src: "ANY PROPERTY GRAPH NOT NULL", want: `
			OpenGraphReferenceValueType @1:1
			  Any: true
			  Property: true
			  NotNull: NotNull @1:20`},
		{name: "binding table", src: "TABLE {}", want: `
			BindingTableReferenceValueType @1:1
			  Type: BindingTableType @1:1
			    Fields: FieldTypesSpecification @1:7`},
		{name: "open node", src: "NODE", want: `
			OpenNodeReferenceValueType @1:1
			  Synonym: NodeSynonym @1:1
		`},
		{name: "open edge", src: "ANY RELATIONSHIP", want: `
			OpenEdgeReferenceValueType @1:1
			  Any: true
			  Synonym: EdgeSynonym @1:5
			    Relationship: true
		`},
		{name: "closed node pattern", src: "(:Person)", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePattern @1:1
			    Filler: NodeTypeLabelSet @1:2
			      LabelSet: LabelSetPhraseIsOrColon @1:2
			        IsOrColon: IsOrColon @1:2
			        Labels: LabelSetSpecification @1:3
			          Names: [1]
			            [0] Identifier @1:3
			              Name: "Person"
			              Form: regular
		`},
		{name: "closed edge pattern", src: "(a)-[:Knows]->(b)", want: `
			ClosedEdgeReferenceValueType @1:1
			  Spec: EdgeTypePattern @1:1
			    Endpoints: EdgeTypePatternPointingRight @1:1
			      Source: NodeTypeReferenceAlias @1:1
			        Alias: Identifier @1:2
			          Name: "a"
			          Form: regular
			      Arc: ArcTypePointingRight @1:4
			        Filler: EdgeTypeLabelSet @1:6
			          LabelSet: LabelSetPhraseIsOrColon @1:6
			            IsOrColon: IsOrColon @1:6
			            Labels: LabelSetSpecification @1:7
			              Names: [1]
			                [0] Identifier @1:7
			                  Name: "Knows"
			                  Form: regular
			      Destination: NodeTypeReferenceAlias @1:15
			        Alias: Identifier @1:16
			          Name: "b"
			          Form: regular
		`},
		{name: "closed edge phrase", src: "DIRECTED EDGE Knows CONNECTING (a -> b)", want: `
			ClosedEdgeReferenceValueType @1:1
			  Spec: EdgeTypePhrase @1:1
			    Kind: EdgeKind @1:1
			    Synonym: EdgeSynonym @1:10
			    Filler: EdgeTypePhraseFillerName @1:15
			      Name: Identifier @1:15
			        Name: "Knows"
			        Form: regular
			    Endpoints: EndpointPairPhrase @1:21
			      Pair: EndpointPairPointingRight @1:32
			        Source: Identifier @1:33
			          Name: "a"
			          Form: regular
			        Connector: ConnectorPointingRight @1:35
			        Destination: Identifier @1:38
			          Name: "b"
			          Form: regular
		`},
		{name: "ANY TABLE is nothing", src: "ANY TABLE", err: `1:5: syntax error: found "TABLE", expected <reference value type>`},
		{name: "nothing", src: "PATH", err: `1:1: syntax error: found "PATH", expected <reference value type>`},
	})
}

// TestReferenceSynonymDecision pins decision 4 of vcon.go: the node a row's
// tree holds, open or closed, node or edge, says which branch it took.
func TestReferenceSynonymDecision(t *testing.T) {
	testProduction(t, (*parser).parseReferenceValueType, []productionCase{
		{name: "synonym then NOT NULL is open", src: "VERTEX NOT NULL", want: `
			OpenNodeReferenceValueType @1:1
			  Synonym: NodeSynonym @1:1
			    Vertex: true
			  NotNull: NotNull @1:8
		`},
		{name: "synonym then a name is closed", src: "NODE Person", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePhrase @1:1
			    Synonym: NodeSynonym @1:1
			    Filler: NodeTypePhraseFillerName @1:6
			      Name: Identifier @1:6
			        Name: "Person"
			        Form: regular
		`},
		{name: "synonym then TYPE is closed", src: "NODE TYPE Person (p)", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePattern @1:1
			    Synonym: NodeSynonym @1:1
			    Type: true
			    Name: Identifier @1:11
			      Name: "Person"
			      Form: regular
			    Alias: Identifier @1:19
			      Name: "p"
			      Form: regular
		`},
		{name: "synonym then a delimited name is closed", src: `EDGE "knows" (a)-[:knows]->(b)`, want: `
			ClosedEdgeReferenceValueType @1:1
			  Spec: EdgeTypePattern @1:1
			    Synonym: EdgeSynonym @1:1
			    Name: Identifier @1:6
			      Name: "knows"
			      Form: double-quoted
			    Endpoints: EdgeTypePatternPointingRight @1:14
			      Source: NodeTypeReferenceAlias @1:14
			        Alias: Identifier @1:15
			          Name: "a"
			          Form: regular
			      Arc: ArcTypePointingRight @1:17
			        Filler: EdgeTypeLabelSet @1:19
			          LabelSet: LabelSetPhraseIsOrColon @1:19
			            IsOrColon: IsOrColon @1:19
			            Labels: LabelSetSpecification @1:20
			              Names: [1]
			                [0] Identifier @1:20
			                  Name: "knows"
			                  Form: regular
			      Destination: NodeTypeReferenceAlias @1:28
			        Alias: Identifier @1:29
			          Name: "b"
			          Form: regular
		`},
		{name: "synonym then a colon is closed", src: "NODE :Person", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePhrase @1:1
			    Synonym: NodeSynonym @1:1
			    Filler: NodeTypeLabelSet @1:6
			      LabelSet: LabelSetPhraseIsOrColon @1:6
			        IsOrColon: IsOrColon @1:6
			        Labels: LabelSetSpecification @1:7
			          Names: [1]
			            [0] Identifier @1:7
			              Name: "Person"
			              Form: regular
		`},
		{name: "synonym then LABEL is closed", src: "NODE LABEL Person", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePhrase @1:1
			    Synonym: NodeSynonym @1:1
			    Filler: NodeTypeLabelSet @1:6
			      LabelSet: LabelSetPhraseLabel @1:6
			        Name: Identifier @1:12
			          Name: "Person"
			          Form: regular
		`},
		{name: "synonym then a brace is closed", src: "NODE {name STRING}", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePhrase @1:1
			    Synonym: NodeSynonym @1:1
			    Filler: NodeTypePropertyTypes @1:6
			      PropertyTypes: PropertyTypesSpecification @1:6
			        List: PropertyTypeList @1:7
			          Types: [1]
			            [0] PropertyType @1:7
			              Name: Identifier @1:7
			                Name: "name"
			                Form: regular
			              Type: CharacterStringType @1:12
			                Name: "STRING"
		`},
		{name: "synonym then implies is closed", src: "NODE => :Person", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePhrase @1:1
			    Synonym: NodeSynonym @1:1
			    Filler: NodeTypeFillerKeyLabelSet @1:6
			      Key: NodeTypeKeyLabelSet @1:6
			        Implies: Implies @1:6
			      ImpliedContent: NodeTypeLabelSet @1:9
			        LabelSet: LabelSetPhraseIsOrColon @1:9
			          IsOrColon: IsOrColon @1:9
			          Labels: LabelSetSpecification @1:10
			            Names: [1]
			              [0] Identifier @1:10
			                Name: "Person"
			                Form: regular
		`},
		{name: "synonym then IMPLIES is closed", src: "NODE IMPLIES :Person", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePhrase @1:1
			    Synonym: NodeSynonym @1:1
			    Filler: NodeTypeFillerKeyLabelSet @1:6
			      Key: NodeTypeKeyLabelSet @1:6
			        Implies: Implies @1:6
			          Keyword: true
			      ImpliedContent: NodeTypeLabelSet @1:14
			        LabelSet: LabelSetPhraseIsOrColon @1:14
			          IsOrColon: IsOrColon @1:14
			          Labels: LabelSetSpecification @1:15
			            Names: [1]
			              [0] Identifier @1:15
			                Name: "Person"
			                Form: regular`},
		{
			name: "edge synonym then a colon is closed, and fails there", src: "EDGE :L",
			err: `1:6: syntax error: found ":", expected <edge type name>`,
		},
		{
			name: "edge synonym then a brace is closed, and fails there", src: "RELATIONSHIP {p INT}",
			err: `1:14: syntax error: found "{", expected <edge type name>`,
		},
		{
			name: "edge synonym then implies is closed, and fails there", src: "EDGE => :L",
			err: `1:6: syntax error: found "=>", expected <edge type name>`,
		},
		{
			name: "edge synonym then LABEL takes LABEL as the edge type name", src: "EDGE LABEL Knows",
			err: `1:12: syntax error: found "Knows", expected "("`,
		},
		{name: "synonym then IS and a name is closed", src: "NODE IS Person", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePhrase @1:1
			    Synonym: NodeSynonym @1:1
			    Filler: NodeTypeLabelSet @1:6
			      LabelSet: LabelSetPhraseIsOrColon @1:6
			        IsOrColon: IsOrColon @1:6
			          Keyword: true
			        Labels: LabelSetSpecification @1:9
			          Names: [1]
			            [0] Identifier @1:9
			              Name: "Person"
			              Form: regular
		`},
		{name: "synonym then IS NULL is open", src: "NODE IS NULL", err: `1:6: syntax error: found "IS", expected end of input`},
		{name: "ANY is never closed", src: "ANY NODE Person", err: `1:10: syntax error: found "Person", expected end of input`},
		{name: "a parenthesis then an arc is an edge", src: "(:L {p STRING(10)})<-[:e]-(b)", want: `
			ClosedEdgeReferenceValueType @1:1
			  Spec: EdgeTypePattern @1:1
			    Endpoints: EdgeTypePatternPointingLeft @1:1
			      Destination: NodeTypeReferenceFiller @1:1
			        Filler: NodeTypeImpliedContentLabelSet @1:2
			          LabelSet: NodeTypeLabelSet @1:2
			            LabelSet: LabelSetPhraseIsOrColon @1:2
			              IsOrColon: IsOrColon @1:2
			              Labels: LabelSetSpecification @1:3
			                Names: [1]
			                  [0] Identifier @1:3
			                    Name: "L"
			                    Form: regular
			          PropertyTypes: NodeTypePropertyTypes @1:5
			            PropertyTypes: PropertyTypesSpecification @1:5
			              List: PropertyTypeList @1:6
			                Types: [1]
			                  [0] PropertyType @1:6
			                    Name: Identifier @1:6
			                      Name: "p"
			                      Form: regular
			                    Type: CharacterStringType @1:8
			                      Name: "STRING"
			                      MaxLength: MaxLength @1:15
			                        Value: UnsignedInteger @1:15
			                          Text: "10"
			                          Base: 10
			      Arc: ArcTypePointingLeft @1:20
			        Filler: EdgeTypeLabelSet @1:23
			          LabelSet: LabelSetPhraseIsOrColon @1:23
			            IsOrColon: IsOrColon @1:23
			            Labels: LabelSetSpecification @1:24
			              Names: [1]
			                [0] Identifier @1:24
			                  Name: "e"
			                  Form: regular
			      Source: NodeTypeReferenceAlias @1:27
			        Alias: Identifier @1:28
			          Name: "b"
			          Form: regular
		`},
		{name: "an undirected arc is an edge", src: "(a)~[:e]~(b)", want: `
			ClosedEdgeReferenceValueType @1:1
			  Spec: EdgeTypePattern @1:1
			    Endpoints: EdgeTypePatternUndirected @1:1
			      Source: NodeTypeReferenceAlias @1:1
			        Alias: Identifier @1:2
			          Name: "a"
			          Form: regular
			      Arc: ArcTypeUndirected @1:4
			        Filler: EdgeTypeLabelSet @1:6
			          LabelSet: LabelSetPhraseIsOrColon @1:6
			            IsOrColon: IsOrColon @1:6
			            Labels: LabelSetSpecification @1:7
			              Names: [1]
			                [0] Identifier @1:7
			                  Name: "e"
			                  Form: regular
			      Destination: NodeTypeReferenceAlias @1:10
			        Alias: Identifier @1:11
			          Name: "b"
			          Form: regular
		`},
		{name: "a parenthesis then anything else is a node", src: "(a) | (b)", err: `1:5: syntax error: found "|", expected end of input`},
	})
}

func TestGraphReferenceValueType(t *testing.T) {
	testProduction(t, (*parser).parseGraphReferenceValueType, []productionCase{
		{name: "property graph", src: "property graph", want: `
			OpenGraphReferenceValueType @1:1
			  Property: true`},
		{name: "closed", src: "GRAPH { NODE Person }", want: `
			ClosedGraphReferenceValueType @1:1
			  Spec: NestedGraphTypeSpecification @1:7
			    Body: ElementTypeList @1:9
			      Elements: [1]
			        [0] NodeTypePhrase @1:9
			          Synonym: NodeSynonym @1:9
			          Filler: NodeTypePhraseFillerName @1:14
			            Name: Identifier @1:14
			              Name: "Person"
			              Form: regular
		`},
		{name: "closed property not null", src: "PROPERTY GRAPH {NODE Person} NOT NULL", want: `
			ClosedGraphReferenceValueType @1:1
			  Property: true
			  Spec: NestedGraphTypeSpecification @1:16
			    Body: ElementTypeList @1:17
			      Elements: [1]
			        [0] NodeTypePhrase @1:17
			          Synonym: NodeSynonym @1:17
			          Filler: NodeTypePhraseFillerName @1:22
			            Name: Identifier @1:22
			              Name: "Person"
			              Form: regular
			  NotNull: NotNull @1:30
		`},
		{name: "ANY GRAPH is open", src: "ANY GRAPH {}", err: `1:11: syntax error: found "{", expected end of input`},
		{name: "PROPERTY alone", src: "PROPERTY", err: `1:9: syntax error: found end of input, expected GRAPH`},
	})
	testProduction(t, (*parser).parseOpenGraphReferenceValueType, []productionCase{
		{name: "any graph", src: "ANY GRAPH", want: `
			OpenGraphReferenceValueType @1:1
			  Any: true`},
	})
	testProduction(t, (*parser).parseClosedGraphReferenceValueType, []productionCase{
		{name: "graph", src: "GRAPH {(a)}", want: `
			ClosedGraphReferenceValueType @1:1
			  Spec: NestedGraphTypeSpecification @1:7
			    Body: ElementTypeList @1:8
			      Elements: [1]
			        [0] NodeTypePattern @1:8
			          Alias: Identifier @1:9
			            Name: "a"
			            Form: regular
		`},
	})
}

func TestBindingTable(t *testing.T) {
	testProduction(t, (*parser).parseBindingTableReferenceValueType, []productionCase{
		{name: "binding table not null", src: "BINDING TABLE {x PATH} NOT NULL", want: `
			BindingTableReferenceValueType @1:1
			  Type: BindingTableType @1:1
			    Binding: true
			    Fields: FieldTypesSpecification @1:15
			      List: FieldTypeList @1:16
			        Fields: [1]
			          [0] FieldType @1:16
			            Name: Identifier @1:16
			              Name: "x"
			              Form: regular
			            Type: PathValueType @1:18
			  NotNull: NotNull @1:24`},
	})
	testProduction(t, (*parser).parseBindingTableType, []productionCase{
		{name: "table", src: "table {}", want: `
			BindingTableType @1:1
			  Fields: FieldTypesSpecification @1:7`},
		{name: "BINDING alone", src: "BINDING", err: `1:8: syntax error: found end of input, expected TABLE`},
		{name: "TABLE alone", src: "TABLE", err: `1:6: syntax error: found end of input, expected "{"`},
	})
}

func TestNodeReferenceValueType(t *testing.T) {
	testProduction(t, (*parser).parseNodeReferenceValueType, []productionCase{
		{name: "open", src: "ANY VERTEX NOT NULL", want: `
			OpenNodeReferenceValueType @1:1
			  Any: true
			  Synonym: NodeSynonym @1:5
			    Vertex: true
			  NotNull: NotNull @1:12
		`},
		{name: "closed", src: "(n :Person) NOT NULL", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePattern @1:1
			    Alias: Identifier @1:2
			      Name: "n"
			      Form: regular
			    Filler: NodeTypeLabelSet @1:4
			      LabelSet: LabelSetPhraseIsOrColon @1:4
			        IsOrColon: IsOrColon @1:4
			        Labels: LabelSetSpecification @1:5
			          Names: [1]
			            [0] Identifier @1:5
			              Name: "Person"
			              Form: regular
			  NotNull: NotNull @1:13
		`},
	})
	testProduction(t, (*parser).parseOpenNodeReferenceValueType, []productionCase{
		{name: "node", src: "NODE", want: `
			OpenNodeReferenceValueType @1:1
			  Synonym: NodeSynonym @1:1
		`},
	})
	testProduction(t, (*parser).parseClosedNodeReferenceValueType, []productionCase{
		{name: "pattern", src: "()", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePattern @1:1
		`},
	})
}

func TestEdgeReferenceValueType(t *testing.T) {
	testProduction(t, (*parser).parseEdgeReferenceValueType, []productionCase{
		{name: "open", src: "EDGE NOT NULL", want: `
			OpenEdgeReferenceValueType @1:1
			  Synonym: EdgeSynonym @1:1
			  NotNull: NotNull @1:6
		`},
		{name: "closed", src: "UNDIRECTED EDGE e CONNECTING (a ~ b) NOT NULL", want: `
			ClosedEdgeReferenceValueType @1:1
			  Spec: EdgeTypePhrase @1:1
			    Kind: EdgeKind @1:1
			      Undirected: true
			    Synonym: EdgeSynonym @1:12
			    Filler: EdgeTypePhraseFillerName @1:17
			      Name: Identifier @1:17
			        Name: "e"
			        Form: regular
			    Endpoints: EndpointPairPhrase @1:19
			      Pair: EndpointPairUndirected @1:30
			        Source: Identifier @1:31
			          Name: "a"
			          Form: regular
			        Connector: ConnectorUndirected @1:33
			        Destination: Identifier @1:35
			          Name: "b"
			          Form: regular
			  NotNull: NotNull @1:38
		`},
	})
	testProduction(t, (*parser).parseOpenEdgeReferenceValueType, []productionCase{
		{name: "any edge", src: "ANY EDGE", want: `
			OpenEdgeReferenceValueType @1:1
			  Any: true
			  Synonym: EdgeSynonym @1:5
		`},
	})
	testProduction(t, (*parser).parseClosedEdgeReferenceValueType, []productionCase{
		{name: "pattern", src: "()-[:E]->()", want: `
			ClosedEdgeReferenceValueType @1:1
			  Spec: EdgeTypePattern @1:1
			    Endpoints: EdgeTypePatternPointingRight @1:1
			      Source: NodeTypeReferenceFiller @1:1
			      Arc: ArcTypePointingRight @1:3
			        Filler: EdgeTypeLabelSet @1:5
			          LabelSet: LabelSetPhraseIsOrColon @1:5
			            IsOrColon: IsOrColon @1:5
			            Labels: LabelSetSpecification @1:6
			              Names: [1]
			                [0] Identifier @1:6
			                  Name: "E"
			                  Form: regular
			      Destination: NodeTypeReferenceFiller @1:10
		`},
	})
}
