package parser

import (
	"strconv"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area VPRE's tests, and its registration with the ISO production gate
// (gate_test.go). Area VPRE owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "VPRE", bead: "gqlc-ie2fj.2.7", files: []string{"vpre.go"}, absentRatchet: 0})
}

func TestParseValueType(t *testing.T) {
	testProduction(t, (*parser).parseValueType, []productionCase{
		{name: "predefined", src: "int", want: `
			SignedBinaryExactNumericType @1:1
			  Name: "INT"
		`},
		{name: "extension UUID", src: "UUID NOT NULL", want: `
			UUIDType @1:1
			  NotNull: NotNull @1:6
		`},
		{name: "identifier", src: "city", err: `1:1: syntax error: found "city", expected <value type>`},
		{name: "integer", src: "1", err: `1:1: syntax error: found "1", expected <value type>`},
		{name: "end of input", src: "", err: `1:1: syntax error: found end of input, expected <value type>`},
	})
}

// valueTypeStartRows has one row per keyword that opens a <predefined type>
// through atPredefinedType's keyword set, plus DURATION and DATE for the
// temporal branch. Each goes through parseValueType, so a keyword dropped from
// the start set fails its row rather than only callers in other areas
// (review of PR #3220, finding 3).
var valueTypeStartRows = []productionCase{
	{name: "BOOL", src: "BOOL", want: `
			BooleanType @1:1
			  Name: "BOOL"
		`},
	{name: "BOOLEAN", src: "BOOLEAN", want: `
			BooleanType @1:1
			  Name: "BOOLEAN"
		`},
	{name: "STRING", src: "STRING", want: `
			CharacterStringType @1:1
			  Name: "STRING"
		`},
	{name: "CHAR", src: "CHAR", want: `
			CharacterStringType @1:1
			  Name: "CHAR"
		`},
	{name: "VARCHAR", src: "VARCHAR", want: `
			CharacterStringType @1:1
			  Name: "VARCHAR"
		`},
	{name: "BYTES", src: "BYTES", want: `
			ByteStringType @1:1
			  Name: "BYTES"
		`},
	{name: "BINARY", src: "BINARY", want: `
			ByteStringType @1:1
			  Name: "BINARY"
		`},
	{name: "VARBINARY", src: "VARBINARY", want: `
			ByteStringType @1:1
			  Name: "VARBINARY"
		`},
	{name: "NULL", src: "NULL", want: `
			NullType @1:1
		`},
	{name: "NOTHING", src: "NOTHING", want: `
			EmptyType @1:1
			  Name: "NOTHING"
		`},
	{name: "UUID", src: "UUID", want: `
			UUIDType @1:1
		`},
	{name: "VECTOR", src: "VECTOR<FLOAT32>(3)", want: `
			VectorType @1:1
			  Element: ApproximateNumericType @1:8
			    Name: "FLOAT32"
			  Dimension: UnsignedInteger @1:17
			    Text: "3"
			    Base: 10
		`},
	{name: "DURATION", src: "DURATION(DAY TO SECOND)", want: `
			TemporalDurationType @1:1
			  Qualifier: TemporalDurationQualifier @1:10
			    Name: "DAY TO SECOND"
		`},
	{name: "DATE", src: "DATE", want: `
			DateType @1:1
		`},
}

func TestValueTypeStartSet(t *testing.T) {
	testProduction(t, (*parser).parseValueType, valueTypeStartRows)
}

// TestValueTypeStartSetCovered holds valueTypeStartRows to naming every
// keyword of predefinedStarts, so a keyword added to the set comes with a row.
func TestValueTypeStartSetCovered(t *testing.T) {
	rows := map[string]bool{}
	for _, c := range valueTypeStartRows {
		rows[c.name] = true
	}
	for kw := range predefinedStarts {
		mustTrue(t, rows[kw], "predefinedStarts keyword %s has no row in valueTypeStartRows", kw)
	}
}

// TestValueTypeDispatch holds parseValueType and parsePredefinedType to the
// alternative they choose for each of area VCON's start sets: each row pins
// the whole tree, so choosing the wrong VCON production shows as another node
// at 1:1.
func TestValueTypeDispatch(t *testing.T) {
	testProduction(t, (*parser).parseValueType, []productionCase{
		{name: "graph", src: "GRAPH", want: `OpenGraphReferenceValueType @1:1`},
		{name: "any property graph", src: "ANY PROPERTY GRAPH", want: `
			OpenGraphReferenceValueType @1:1
			  Any: true
			  Property: true
		`},
		{name: "property graph", src: "PROPERTY GRAPH", want: `
			OpenGraphReferenceValueType @1:1
			  Property: true
		`},
		{name: "node type pattern", src: "()", want: `
			ClosedNodeReferenceValueType @1:1
			  Spec: NodeTypePattern @1:1
		`},
		{name: "binding table", src: "BINDING TABLE {}", want: `
			BindingTableReferenceValueType @1:1
			  Type: BindingTableType @1:1
			    Binding: true
			    Fields: FieldTypesSpecification @1:15
		`},
		{name: "table", src: "TABLE {}", want: `
			BindingTableReferenceValueType @1:1
			  Type: BindingTableType @1:1
			    Fields: FieldTypesSpecification @1:7
		`},
		{name: "node", src: "NODE", want: `
			OpenNodeReferenceValueType @1:1
			  Synonym: NodeSynonym @1:1
		`},
		{name: "any vertex", src: "ANY VERTEX", want: `
			OpenNodeReferenceValueType @1:1
			  Any: true
			  Synonym: NodeSynonym @1:5
			    Vertex: true
		`},
		{name: "any edge", src: "ANY EDGE", want: `
			OpenEdgeReferenceValueType @1:1
			  Any: true
			  Synonym: EdgeSynonym @1:5
		`},
		{name: "relationship", src: "RELATIONSHIP", want: `
			OpenEdgeReferenceValueType @1:1
			  Synonym: EdgeSynonym @1:1
			    Relationship: true
		`},
		{name: "edge kind", src: "UNDIRECTED EDGE e CONNECTING (a ~ b)", want: `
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
		`},
		{name: "path", src: "PATH", want: `PathValueType @1:1`},
		{name: "prefix list", src: "LIST<INT>", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:1
			    Synonym: ListValueTypeNameSynonym @1:1
			      Keyword: "LIST"
			  ElementType: SignedBinaryExactNumericType @1:6
			    Name: "INT"
		`},
		{name: "array", src: "ARRAY", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:1
			    Synonym: ListValueTypeNameSynonym @1:1
			      Keyword: "ARRAY"
		`},
		{name: "group list", src: "GROUP ARRAY", want: `
			ListValueType @1:1
			  Name: ListValueTypeName @1:1
			    Group: true
			    Synonym: ListValueTypeNameSynonym @1:7
			      Keyword: "ARRAY"
		`},
		{name: "record", src: "RECORD", want: `
			RecordType @1:1
			  Record: true
		`},
		{name: "field types", src: "{ a :: INT }", want: `
			RecordType @1:1
			  Fields: FieldTypesSpecification @1:1
			    List: FieldTypeList @1:3
			      Fields: [1]
			        [0] FieldType @1:3
			          Name: Identifier @1:3
			            Name: "a"
			            Form: regular
			          Typed: Typed @1:5
			          Type: SignedBinaryExactNumericType @1:8
			            Name: "INT"
		`},
		{name: "any record", src: "ANY RECORD", want: `
			RecordType @1:1
			  Any: true
			  Record: true
		`},
		{name: "any", src: "ANY", want: `OpenDynamicUnionType @1:1`},
		{name: "any value", src: "ANY VALUE", want: `
			OpenDynamicUnionType @1:1
			  Value: true
		`},
		{name: "any union", src: "ANY <INT>", want: `
			ClosedDynamicUnionType @1:1
			  Angled: true
			  Components: ComponentTypeList @1:6
			    Types: [1]
			      [0] SignedBinaryExactNumericType @1:6
			        Name: "INT"
		`},
		{name: "property value", src: "PROPERTY VALUE", want: `DynamicPropertyValueType @1:1`},
		{name: "any property value", src: "ANY PROPERTY VALUE", want: `
			DynamicPropertyValueType @1:1
			  Any: true
		`},
	})
	testProduction(t, (*parser).parsePredefinedType, []productionCase{
		{name: "reference", src: "VERTEX", want: `
			OpenNodeReferenceValueType @1:1
			  Synonym: NodeSynonym @1:1
			    Vertex: true
		`},
	})
}

// TestValueTypeSuffixes holds parseValueType to its registered suffixes: each
// continues the value type before it, the first matching is taken, and they
// repeat for as long as one matches.
func TestValueTypeSuffixes(t *testing.T) {
	saved := valueTypeSuffixes
	t.Cleanup(func() { valueTypeSuffixes = saved })
	valueTypeSuffixes = nil
	// With no suffix registered, the token that would open one is left to the
	// caller. The registry is emptied first, so area VCON's suffixes do not
	// change this row.
	testProduction(t, (*parser).parseValueType, []productionCase{
		{name: "no suffix registered leaves it to the caller", src: "INT LIST", err: `1:5: syntax error: found "LIST", expected end of input`},
	})
	// A stand-in for area VCON's postfix list: LIST after a value type wraps it
	// in a vector of dimension 0, so the nesting shows in the dump.
	registerValueTypeSuffix(valueTypeSuffix{
		production: "list value type",
		at:         func(p *parser) bool { return p.atKeyword("LIST") },
		parse: func(p *parser, left ast.ValueType) (ast.ValueType, error) {
			t := p.next()
			return &ast.VectorType{Pos: t.pos, Element: left}, nil
		},
	})
	registerValueTypeSuffix(valueTypeSuffix{
		production: "shadowed",
		at:         func(p *parser) bool { return p.atKeyword("LIST") },
		parse: func(*parser, ast.ValueType) (ast.ValueType, error) {
			panic("the first matching suffix is taken")
		},
	})
	// A suffix that consumes nothing must not loop.
	registerValueTypeSuffix(valueTypeSuffix{
		production: "closed dynamic union type",
		at:         func(p *parser) bool { return p.atSymbol("|") },
		parse:      func(_ *parser, left ast.ValueType) (ast.ValueType, error) { return left, nil },
	})
	testProduction(t, (*parser).parseValueType, []productionCase{
		{name: "repeats", src: "BOOL LIST LIST", want: `
			VectorType @1:11
			  Element: VectorType @1:6
			    Element: BooleanType @1:1
			      Name: "BOOL"
		`},
		{name: "inside an extension's element", src: "VECTOR<INT LIST>(2)", want: `
			VectorType @1:1
			  Element: VectorType @1:12
			    Element: SignedBinaryExactNumericType @1:8
			      Name: "INT"
			  Dimension: UnsignedInteger @1:18
			    Text: "2"
			    Base: 10
		`},
		{name: "a suffix that consumes nothing stops", src: "BOOL |", err: `1:6: syntax error: found "|", expected end of input`},
	})
}

func TestParsePredefinedType(t *testing.T) {
	testProduction(t, (*parser).parsePredefinedType, []productionCase{
		{name: "boolean", src: "BOOLEAN", want: `
			BooleanType @1:1
			  Name: "BOOLEAN"
		`},
		{name: "character string", src: "VARCHAR", want: `
			CharacterStringType @1:1
			  Name: "VARCHAR"
		`},
		{name: "byte string", src: "BYTES", want: `
			ByteStringType @1:1
			  Name: "BYTES"
		`},
		{name: "numeric", src: "FLOAT64", want: `
			ApproximateNumericType @1:1
			  Name: "FLOAT64"
		`},
		{name: "temporal", src: "DATE", want: `
			DateType @1:1
		`},
		{name: "immaterial", src: "NOTHING", want: `
			EmptyType @1:1
			  Name: "NOTHING"
		`},
		{name: "path is not predefined", src: "PATH", err: `1:1: syntax error: found "PATH", expected <predefined type>`},
	})
}

func TestParseBooleanType(t *testing.T) {
	testProduction(t, (*parser).parseBooleanType, []productionCase{
		{name: "BOOL", src: "bool", want: `
			BooleanType @1:1
			  Name: "BOOL"
		`},
		{name: "BOOLEAN NOT NULL", src: "Boolean not null", want: `
			BooleanType @1:1
			  Name: "BOOLEAN"
			  NotNull: NotNull @1:9
		`},
		{name: "NOT without NULL is left", src: "BOOL NOT", err: `1:6: syntax error: found "NOT", expected end of input`},
		{name: "other", src: "INT", err: `1:1: syntax error: found "INT", expected BOOL or BOOLEAN`},
	})
}

func TestParseCharacterStringType(t *testing.T) {
	testProduction(t, (*parser).parseCharacterStringType, []productionCase{
		{name: "STRING", src: "STRING", want: `
			CharacterStringType @1:1
			  Name: "STRING"
		`},
		{name: "STRING max", src: "STRING(10)", want: `
			CharacterStringType @1:1
			  Name: "STRING"
			  MaxLength: MaxLength @1:8
			    Value: UnsignedInteger @1:8
			      Text: "10"
			      Base: 10
		`},
		{name: "STRING min and max", src: "string ( 1 , 0x10 ) NOT NULL", want: `
			CharacterStringType @1:1
			  Name: "STRING"
			  MinLength: MinLength @1:10
			    Value: UnsignedInteger @1:10
			      Text: "1"
			      Base: 10
			  MaxLength: MaxLength @1:14
			    Value: UnsignedInteger @1:14
			      Text: "0x10"
			      Base: 16
			  NotNull: NotNull @1:21
		`},
		{name: "CHAR fixed", src: "CHAR(3)", want: `
			CharacterStringType @1:1
			  Name: "CHAR"
			  FixedLength: FixedLength @1:6
			    Value: UnsignedInteger @1:6
			      Text: "3"
			      Base: 10
		`},
		{name: "VARCHAR max not null", src: "VARCHAR(255) NOT NULL", want: `
			CharacterStringType @1:1
			  Name: "VARCHAR"
			  MaxLength: MaxLength @1:9
			    Value: UnsignedInteger @1:9
			      Text: "255"
			      Base: 10
			  NotNull: NotNull @1:14
		`},
		{name: "CHAR takes no range", src: "CHAR(1, 2)", err: `1:7: syntax error: found ",", expected ")"`},
		{name: "VARCHAR takes no range", src: "VARCHAR(1, 2)", err: `1:10: syntax error: found ",", expected ")"`},
		{name: "empty parens", src: "STRING()", err: `1:8: syntax error: found ")", expected <unsigned integer>`},
		{name: "unclosed", src: "STRING(1", err: `1:9: syntax error: found end of input, expected ")"`},
		{name: "min without max", src: "STRING(1,)", err: `1:10: syntax error: found ")", expected <unsigned integer>`},
		{name: "other", src: "TEXT", err: `1:1: syntax error: found "TEXT", expected STRING, CHAR or VARCHAR`},
	})
}

func TestParseByteStringType(t *testing.T) {
	testProduction(t, (*parser).parseByteStringType, []productionCase{
		{name: "BYTES min and max", src: "BYTES(0, 8)", want: `
			ByteStringType @1:1
			  Name: "BYTES"
			  MinLength: MinLength @1:7
			    Value: UnsignedInteger @1:7
			      Text: "0"
			      Base: 10
			  MaxLength: MaxLength @1:10
			    Value: UnsignedInteger @1:10
			      Text: "8"
			      Base: 10
		`},
		{name: "BINARY fixed not null", src: "BINARY(16) NOT NULL", want: `
			ByteStringType @1:1
			  Name: "BINARY"
			  FixedLength: FixedLength @1:8
			    Value: UnsignedInteger @1:8
			      Text: "16"
			      Base: 10
			  NotNull: NotNull @1:12
		`},
		{name: "VARBINARY", src: "varbinary", want: `
			ByteStringType @1:1
			  Name: "VARBINARY"
		`},
		{name: "BINARY takes no range", src: "BINARY(1, 2)", err: `1:9: syntax error: found ",", expected ")"`},
		{name: "other", src: "BLOB", err: `1:1: syntax error: found "BLOB", expected BYTES, BINARY or VARBINARY`},
	})
}

func TestParseLengths(t *testing.T) {
	testProduction(t, (*parser).parseMinLength, []productionCase{
		{name: "min", src: "0b11", want: `
			MinLength @1:1
			  Value: UnsignedInteger @1:1
			    Text: "0b11"
			    Base: 2
		`},
		{name: "not an integer", src: "x", err: `1:1: syntax error: found "x", expected <unsigned integer>`},
	})
	testProduction(t, (*parser).parseMaxLength, []productionCase{
		{name: "max", src: "1_000", want: `
			MaxLength @1:1
			  Value: UnsignedInteger @1:1
			    Text: "1_000"
			    Base: 10
		`},
		{name: "not an integer", src: "1.5", err: `1:1: syntax error: found "1.5", expected <unsigned integer>`},
	})
	testProduction(t, (*parser).parseFixedLength, []productionCase{
		{name: "fixed", src: "0o7", want: `
			FixedLength @1:1
			  Value: UnsignedInteger @1:1
			    Text: "0o7"
			    Base: 8
		`},
		{name: "signed", src: "-1", err: `1:1: syntax error: found "-", expected <unsigned integer>`},
	})
}

func TestParseNumericType(t *testing.T) {
	testProduction(t, (*parser).parseNumericType, []productionCase{
		{name: "exact", src: "DEC", want: `
			DecimalExactNumericType @1:1
			  Name: "DEC"
		`},
		{name: "approximate", src: "REAL", want: `
			ApproximateNumericType @1:1
			  Name: "REAL"
		`},
		{name: "other", src: "BOOL", err: `1:1: syntax error: found "BOOL", expected <numeric type>`},
	})
	testProduction(t, (*parser).parseExactNumericType, []productionCase{
		{name: "binary", src: "UINT8", want: `
			UnsignedBinaryExactNumericType @1:1
			  Name: "UINT8"
		`},
		{name: "decimal", src: "DECIMAL", want: `
			DecimalExactNumericType @1:1
			  Name: "DECIMAL"
		`},
		{name: "approximate is not exact", src: "FLOAT", err: `1:1: syntax error: found "FLOAT", expected <exact numeric type>`},
	})
	testProduction(t, (*parser).parseBinaryExactNumericType, []productionCase{
		{name: "signed", src: "INT64", want: `
			SignedBinaryExactNumericType @1:1
			  Name: "INT64"
		`},
		{name: "unsigned", src: "UBIGINT", want: `
			UnsignedBinaryExactNumericType @1:1
			  Name: "UBIGINT"
		`},
		{name: "decimal is not binary", src: "DECIMAL", err: `1:1: syntax error: found "DECIMAL", expected <binary exact numeric type>`},
	})
}

func TestParseSignedBinaryExactNumericType(t *testing.T) {
	cases := []productionCase{}
	for _, kw := range []string{"INT8", "INT16", "INT32", "INT64", "INT128", "INT256", "SMALLINT", "BIGINT", "INT"} {
		cases = append(cases, productionCase{name: kw, src: kw + " NOT NULL", want: `
			SignedBinaryExactNumericType @1:1
			  Name: "` + kw + `"
			  NotNull: NotNull @1:` + strconv.Itoa(len(kw)+2) + `
		`})
	}
	cases = append(cases, []productionCase{
		{name: "INT precision", src: "int(32)", want: `
			SignedBinaryExactNumericType @1:1
			  Name: "INT"
			  Precision: Precision @1:5
			    Value: UnsignedInteger @1:5
			      Text: "32"
			      Base: 10
		`},
		{name: "verbose", src: "INTEGER32 NOT NULL", want: `
			SignedBinaryExactNumericType @1:1
			  Verbose: VerboseBinaryExactNumericType @1:1
			    Name: "INTEGER32"
			    NotNull: NotNull @1:11
		`},
		{name: "SIGNED verbose", src: "SIGNED BIG INTEGER", want: `
			SignedBinaryExactNumericType @1:1
			  Signed: true
			  Verbose: VerboseBinaryExactNumericType @1:8
			    Name: "BIG INTEGER"
		`},
		{name: "SIGNED needs the verbose form", src: "SIGNED INT", err: `1:8: syntax error: found "INT", expected <verbose binary exact numeric type>`},
		{name: "INT8 takes no precision", src: "INT8(8)", err: `1:5: syntax error: found "(", expected end of input`},
		{name: "precision is decimal", src: "INT(0x10)", err: `1:5: syntax error: found "0x10", expected <unsigned decimal integer>`},
		{name: "precision unclosed", src: "INT(10 NOT NULL", err: `1:8: syntax error: found "NOT", expected ")"`},
		{name: "unsigned", src: "UINT", err: `1:1: syntax error: found "UINT", expected <signed binary exact numeric type>`},
	}...)
	testProduction(t, (*parser).parseSignedBinaryExactNumericType, cases)
}

func TestParseUnsignedBinaryExactNumericType(t *testing.T) {
	cases := []productionCase{}
	for _, kw := range []string{"UINT8", "UINT16", "UINT32", "UINT64", "UINT128", "UINT256", "USMALLINT", "UBIGINT", "UINT"} {
		cases = append(cases, productionCase{name: kw, src: kw, want: `
			UnsignedBinaryExactNumericType @1:1
			  Name: "` + kw + `"
		`})
	}
	cases = append(cases, []productionCase{
		{name: "UINT precision not null", src: "UINT(8) NOT NULL", want: `
			UnsignedBinaryExactNumericType @1:1
			  Name: "UINT"
			  Precision: Precision @1:6
			    Value: UnsignedInteger @1:6
			      Text: "8"
			      Base: 10
			  NotNull: NotNull @1:9
		`},
		{name: "UNSIGNED verbose", src: "UNSIGNED INTEGER(16) NOT NULL", want: `
			UnsignedBinaryExactNumericType @1:1
			  Verbose: VerboseBinaryExactNumericType @1:10
			    Name: "INTEGER"
			    Precision: Precision @1:18
			      Value: UnsignedInteger @1:18
			        Text: "16"
			        Base: 10
			    NotNull: NotNull @1:22
		`},
		{name: "verbose needs UNSIGNED", src: "INTEGER", err: `1:1: syntax error: found "INTEGER", expected <unsigned binary exact numeric type>`},
		{name: "UNSIGNED alone", src: "UNSIGNED", err: `1:9: syntax error: found end of input, expected <verbose binary exact numeric type>`},
	}...)
	testProduction(t, (*parser).parseUnsignedBinaryExactNumericType, cases)
}

func TestParseVerboseBinaryExactNumericType(t *testing.T) {
	cases := []productionCase{}
	for _, kw := range []string{"INTEGER8", "INTEGER16", "INTEGER32", "INTEGER64", "INTEGER128", "INTEGER256", "INTEGER"} {
		cases = append(cases, productionCase{name: kw, src: kw, want: `
			VerboseBinaryExactNumericType @1:1
			  Name: "` + kw + `"
		`})
	}
	cases = append(cases, []productionCase{
		{name: "SMALL INTEGER", src: "small  integer not null", want: `
			VerboseBinaryExactNumericType @1:1
			  Name: "SMALL INTEGER"
			  NotNull: NotNull @1:16
		`},
		{name: "BIG INTEGER", src: "BIG INTEGER", want: `
			VerboseBinaryExactNumericType @1:1
			  Name: "BIG INTEGER"
		`},
		{name: "INTEGER precision", src: "INTEGER(64)", want: `
			VerboseBinaryExactNumericType @1:1
			  Name: "INTEGER"
			  Precision: Precision @1:9
			    Value: UnsignedInteger @1:9
			      Text: "64"
			      Base: 10
		`},
		{name: "SMALL alone", src: "SMALL INT", err: `1:7: syntax error: found "INT", expected INTEGER`},
		{name: "other", src: "INT", err: `1:1: syntax error: found "INT", expected <verbose binary exact numeric type>`},
	}...)
	testProduction(t, (*parser).parseVerboseBinaryExactNumericType, cases)
}

func TestParseDecimalExactNumericType(t *testing.T) {
	testProduction(t, (*parser).parseDecimalExactNumericType, []productionCase{
		{name: "DECIMAL", src: "DECIMAL", want: `
			DecimalExactNumericType @1:1
			  Name: "DECIMAL"
		`},
		{name: "DEC precision", src: "dec(8)", want: `
			DecimalExactNumericType @1:1
			  Name: "DEC"
			  Precision: Precision @1:5
			    Value: UnsignedInteger @1:5
			      Text: "8"
			      Base: 10
		`},
		{name: "precision scale not null", src: "DECIMAL(10, 2) NOT NULL", want: `
			DecimalExactNumericType @1:1
			  Name: "DECIMAL"
			  Precision: Precision @1:9
			    Value: UnsignedInteger @1:9
			      Text: "10"
			      Base: 10
			  Scale: Scale @1:13
			    Value: UnsignedInteger @1:13
			      Text: "2"
			      Base: 10
			  NotNull: NotNull @1:16
		`},
		// ISO's BNF puts the <not null> inside the optional parenthesis, so it
		// does not follow a bare DECIMAL; GQL.g4 reads it the same way.
		{name: "NOT NULL needs a precision", src: "DECIMAL NOT NULL", err: `1:9: syntax error: found "NOT", expected end of input`},
		{name: "scale is decimal", src: "DECIMAL(10, 0b1)", err: `1:13: syntax error: found "0b1", expected <unsigned decimal integer>`},
		{name: "empty parens", src: "DEC()", err: `1:5: syntax error: found ")", expected <unsigned decimal integer>`},
		{name: "other", src: "NUMERIC", err: `1:1: syntax error: found "NUMERIC", expected DECIMAL or DEC`},
	})
}

func TestParsePrecisionAndScale(t *testing.T) {
	testProduction(t, (*parser).parsePrecision, []productionCase{
		{name: "precision", src: "1_6", want: `
			Precision @1:1
			  Value: UnsignedInteger @1:1
			    Text: "1_6"
			    Base: 10
		`},
		{name: "hexadecimal", src: "0xF", err: `1:1: syntax error: found "0xF", expected <unsigned decimal integer>`},
	})
	testProduction(t, (*parser).parseScale, []productionCase{
		{name: "scale", src: "0", want: `
			Scale @1:1
			  Value: UnsignedInteger @1:1
			    Text: "0"
			    Base: 10
		`},
		{name: "word", src: "s", err: `1:1: syntax error: found "s", expected <unsigned decimal integer>`},
	})
}

func TestParseApproximateNumericType(t *testing.T) {
	cases := []productionCase{}
	for _, kw := range []string{"FLOAT16", "FLOAT32", "FLOAT64", "FLOAT128", "FLOAT256", "FLOAT", "REAL", "DOUBLE"} {
		cases = append(cases, productionCase{name: kw, src: kw, want: `
			ApproximateNumericType @1:1
			  Name: "` + kw + `"
		`})
	}
	cases = append(cases, []productionCase{
		{name: "DOUBLE PRECISION NOT NULL", src: "double precision NOT NULL", want: `
			ApproximateNumericType @1:1
			  Name: "DOUBLE PRECISION"
			  NotNull: NotNull @1:18
		`},
		{name: "FLOAT precision", src: "FLOAT(24)", want: `
			ApproximateNumericType @1:1
			  Name: "FLOAT"
			  Precision: Precision @1:7
			    Value: UnsignedInteger @1:7
			      Text: "24"
			      Base: 10
		`},
		{name: "FLOAT precision scale not null", src: "FLOAT(10,3) NOT NULL", want: `
			ApproximateNumericType @1:1
			  Name: "FLOAT"
			  Precision: Precision @1:7
			    Value: UnsignedInteger @1:7
			      Text: "10"
			      Base: 10
			  Scale: Scale @1:10
			    Value: UnsignedInteger @1:10
			      Text: "3"
			      Base: 10
			  NotNull: NotNull @1:13
		`},
		{name: "REAL takes no precision", src: "REAL(4)", err: `1:5: syntax error: found "(", expected end of input`},
		{name: "FLOAT scale unclosed", src: "FLOAT(10,3", err: `1:11: syntax error: found end of input, expected ")"`},
		{name: "other", src: "DOUBLE_PRECISION", err: `1:1: syntax error: found "DOUBLE_PRECISION", expected <approximate numeric type>`},
	}...)
	testProduction(t, (*parser).parseApproximateNumericType, cases)
}

func TestParseTemporalType(t *testing.T) {
	testProduction(t, (*parser).parseTemporalType, []productionCase{
		{name: "instant", src: "LOCAL TIME", want: `
			LocaltimeType @1:1
			  Name: "LOCAL TIME"
		`},
		{name: "duration", src: "DURATION(DAY TO SECOND)", want: `
			TemporalDurationType @1:1
			  Qualifier: TemporalDurationQualifier @1:10
			    Name: "DAY TO SECOND"
		`},
		{name: "other", src: "INTERVAL", err: `1:1: syntax error: found "INTERVAL", expected <temporal type>`},
	})
}

func TestParseTemporalInstantType(t *testing.T) {
	testProduction(t, (*parser).parseTemporalInstantType, []productionCase{
		{name: "ZONED DATETIME", src: "zoned datetime", want: `
			DatetimeType @1:1
			  Name: "ZONED DATETIME"
		`},
		{name: "TIMESTAMP WITH TIME ZONE", src: "TIMESTAMP WITH TIME ZONE NOT NULL", want: `
			DatetimeType @1:1
			  Name: "TIMESTAMP WITH TIME ZONE"
			  NotNull: NotNull @1:26
		`},
		{name: "LOCAL DATETIME", src: "LOCAL DATETIME", want: `
			LocaldatetimeType @1:1
			  Name: "LOCAL DATETIME"
		`},
		{name: "TIMESTAMP", src: "TIMESTAMP NOT NULL", want: `
			LocaldatetimeType @1:1
			  Name: "TIMESTAMP"
			  NotNull: NotNull @1:11
		`},
		{name: "TIMESTAMP WITHOUT TIME ZONE", src: "timestamp without time zone", want: `
			LocaldatetimeType @1:1
			  Name: "TIMESTAMP WITHOUT TIME ZONE"
		`},
		{name: "DATE", src: "DATE NOT NULL", want: `
			DateType @1:1
			  NotNull: NotNull @1:6
		`},
		{name: "ZONED TIME", src: "ZONED TIME", want: `
			TimeType @1:1
			  Name: "ZONED TIME"
		`},
		{name: "TIME WITH TIME ZONE", src: "TIME WITH TIME ZONE", want: `
			TimeType @1:1
			  Name: "TIME WITH TIME ZONE"
		`},
		{name: "LOCAL TIME", src: "LOCAL TIME NOT NULL", want: `
			LocaltimeType @1:1
			  Name: "LOCAL TIME"
			  NotNull: NotNull @1:12
		`},
		{name: "TIME WITHOUT TIME ZONE", src: "TIME WITHOUT TIME ZONE", want: `
			LocaltimeType @1:1
			  Name: "TIME WITHOUT TIME ZONE"
		`},
		{name: "bare TIME", src: "TIME", err: `1:5: syntax error: found end of input, expected WITH or WITHOUT`},
		{name: "ZONED alone", src: "ZONED DATE", err: `1:7: syntax error: found "DATE", expected DATETIME or TIME`},
		{name: "LOCAL alone", src: "LOCAL", err: `1:6: syntax error: found end of input, expected DATETIME or TIME`},
		{name: "TIMESTAMP WITH needs TIME ZONE", src: "TIMESTAMP WITH ZONE", err: `1:16: syntax error: found "ZONE", expected TIME`},
		{name: "TIMESTAMP WITHOUT needs TIME ZONE", src: "TIMESTAMP WITHOUT TIME", err: `1:23: syntax error: found end of input, expected ZONE`},
		{name: "duration is not an instant", src: "DURATION", err: `1:1: syntax error: found "DURATION", expected <temporal instant type>`},
	})
}

func TestParseTemporalInstantAlternatives(t *testing.T) {
	testProduction(t, (*parser).parseDatetimeType, []productionCase{
		{name: "ZONED DATETIME", src: "ZONED DATETIME NOT NULL", want: `
			DatetimeType @1:1
			  Name: "ZONED DATETIME"
			  NotNull: NotNull @1:16
		`},
		{name: "local", src: "LOCAL DATETIME", err: `1:1: syntax error: found "LOCAL", expected ZONED or TIMESTAMP`},
		{name: "TIMESTAMP alone", src: "TIMESTAMP", err: `1:10: syntax error: found end of input, expected WITH`},
	})
	testProduction(t, (*parser).parseLocaldatetimeType, []productionCase{
		{name: "LOCAL DATETIME", src: "LOCAL DATETIME", want: `
			LocaldatetimeType @1:1
			  Name: "LOCAL DATETIME"
		`},
		{name: "zoned", src: "ZONED DATETIME", err: `1:1: syntax error: found "ZONED", expected LOCAL or TIMESTAMP`},
	})
	testProduction(t, (*parser).parseDateType, []productionCase{
		{name: "DATE", src: "date", want: `
			DateType @1:1
		`},
		{name: "other", src: "DATETIME", err: `1:1: syntax error: found "DATETIME", expected DATE`},
	})
	testProduction(t, (*parser).parseTimeType, []productionCase{
		{name: "ZONED TIME", src: "ZONED TIME NOT NULL", want: `
			TimeType @1:1
			  Name: "ZONED TIME"
			  NotNull: NotNull @1:12
		`},
		{name: "local", src: "LOCAL TIME", err: `1:1: syntax error: found "LOCAL", expected ZONED or TIME`},
		{name: "TIME WITHOUT", src: "TIME WITHOUT TIME ZONE", err: `1:6: syntax error: found "WITHOUT", expected WITH`},
	})
	testProduction(t, (*parser).parseLocaltimeType, []productionCase{
		{name: "TIME WITHOUT TIME ZONE", src: "TIME WITHOUT TIME ZONE NOT NULL", want: `
			LocaltimeType @1:1
			  Name: "TIME WITHOUT TIME ZONE"
			  NotNull: NotNull @1:24
		`},
		{name: "zoned", src: "ZONED TIME", err: `1:1: syntax error: found "ZONED", expected LOCAL or TIME`},
	})
}

func TestParseTemporalDurationType(t *testing.T) {
	testProduction(t, (*parser).parseTemporalDurationType, []productionCase{
		{name: "year to month not null", src: "duration ( year to month ) not null", want: `
			TemporalDurationType @1:1
			  Qualifier: TemporalDurationQualifier @1:12
			    Name: "YEAR TO MONTH"
			  NotNull: NotNull @1:28
		`},
		{name: "bare DURATION", src: "DURATION", err: `1:9: syntax error: found end of input, expected "("`},
		{name: "unclosed", src: "DURATION(DAY TO SECOND", err: `1:23: syntax error: found end of input, expected ")"`},
		{name: "other", src: "DATE", err: `1:1: syntax error: found "DATE", expected DURATION`},
	})
	testProduction(t, (*parser).parseTemporalDurationQualifier, []productionCase{
		{name: "YEAR TO MONTH", src: "YEAR TO MONTH", want: `
			TemporalDurationQualifier @1:1
			  Name: "YEAR TO MONTH"
		`},
		{name: "DAY TO SECOND", src: "day to second", want: `
			TemporalDurationQualifier @1:1
			  Name: "DAY TO SECOND"
		`},
		{name: "YEAR TO SECOND", src: "YEAR TO SECOND", err: `1:9: syntax error: found "SECOND", expected MONTH`},
		{name: "DAY TO MONTH", src: "DAY TO MONTH", err: `1:8: syntax error: found "MONTH", expected SECOND`},
		{name: "other", src: "HOUR TO SECOND", err: `1:1: syntax error: found "HOUR", expected YEAR or DAY`},
	})
}

func TestParseImmaterialValueType(t *testing.T) {
	testProduction(t, (*parser).parseImmaterialValueType, []productionCase{
		{name: "NULL", src: "NULL", want: `
			NullType @1:1
		`},
		{name: "NULL NOT NULL", src: "null not null", want: `
			EmptyType @1:1
			  Name: "NULL"
			  NotNull: NotNull @1:6
		`},
		{name: "NOTHING", src: "NOTHING", want: `
			EmptyType @1:1
			  Name: "NOTHING"
		`},
		{name: "NULL NOT is a null type", src: "NULL NOT", err: `1:6: syntax error: found "NOT", expected end of input`},
		{name: "NOTHING takes no NOT NULL", src: "NOTHING NOT NULL", err: `1:9: syntax error: found "NOT", expected end of input`},
		{name: "other", src: "NONE", err: `1:1: syntax error: found "NONE", expected NULL or NOTHING`},
	})
	testProduction(t, (*parser).parseNullType, []productionCase{
		{name: "NULL", src: "NULL", want: `
			NullType @1:1
		`},
		{name: "other", src: "NOTHING", err: `1:1: syntax error: found "NOTHING", expected NULL`},
	})
	testProduction(t, (*parser).parseEmptyType, []productionCase{
		{name: "NULL NOT NULL", src: "NULL NOT NULL", want: `
			EmptyType @1:1
			  Name: "NULL"
			  NotNull: NotNull @1:6
		`},
		{name: "bare NULL", src: "NULL", err: `1:5: syntax error: found end of input, expected NOT`},
		{name: "other", src: "VOID", err: `1:1: syntax error: found "VOID", expected NULL or NOTHING`},
	})
}

func TestParseNotNull(t *testing.T) {
	testProduction(t, (*parser).parseNotNull, []productionCase{
		{name: "NOT NULL", src: "not  NULL", want: `
			NotNull @1:1
		`},
		{name: "NOT alone", src: "NOT", err: `1:4: syntax error: found end of input, expected NULL`},
		{name: "NULL alone", src: "NULL", err: `1:1: syntax error: found "NULL", expected NOT`},
	})
}

// TestExtensionTypes pins gqlc's UUID and VECTOR (ADR 0052 decision 3):
// accepted with no option, marked as extensions in the tree, and non-reserved.
func TestExtensionTypes(t *testing.T) {
	testProduction(t, (*parser).parseValueType, []productionCase{
		{name: "UUID", src: "uuid", want: `
			UUIDType @1:1
		`},
		{name: "VECTOR", src: "VECTOR<FLOAT32>(1024) NOT NULL", want: `
			VectorType @1:1
			  Element: ApproximateNumericType @1:8
			    Name: "FLOAT32"
			  Dimension: UnsignedInteger @1:17
			    Text: "1024"
			    Base: 10
			  NotNull: NotNull @1:23
		`},
		{name: "VECTOR element of any value type", src: "vector < STRING > ( 3 )", want: `
			VectorType @1:1
			  Element: CharacterStringType @1:10
			    Name: "STRING"
			  Dimension: UnsignedInteger @1:21
			    Text: "3"
			    Base: 10
		`},
		{name: "VECTOR element NOT NULL is the tree's to keep", src: "VECTOR<INT8 NOT NULL>(16)", want: `
			VectorType @1:1
			  Element: SignedBinaryExactNumericType @1:8
			    Name: "INT8"
			    NotNull: NotNull @1:13
			  Dimension: UnsignedInteger @1:23
			    Text: "16"
			    Base: 10
		`},
		{name: "nested VECTOR", src: "VECTOR<VECTOR<INT>(2)>(3)", want: `
			VectorType @1:1
			  Element: VectorType @1:8
			    Element: SignedBinaryExactNumericType @1:15
			      Name: "INT"
			    Dimension: UnsignedInteger @1:20
			      Text: "2"
			      Base: 10
			  Dimension: UnsignedInteger @1:24
			    Text: "3"
			    Base: 10
		`},
		{name: "VECTOR needs its element", src: "VECTOR(3)", err: `1:7: syntax error: found "(", expected "<"`},
		{name: "VECTOR needs its dimension", src: "VECTOR<INT8>", err: `1:13: syntax error: found end of input, expected "("`},
		{name: "VECTOR dimension is an integer", src: "VECTOR<INT8>(n)", err: `1:14: syntax error: found "n", expected <unsigned integer>`},
		{name: "VECTOR unclosed element", src: "VECTOR<INT8(3)", err: `1:12: syntax error: found "(", expected ">"`},
		{name: "VECTOR empty element", src: "VECTOR<>(3)", err: `1:7: syntax error: found "<>", expected "<"`},
		{name: "VECTOR nesting counts toward MaxDepth", src: "VECTOR<VECTOR<VECTOR<INT>(1)>(1)>(1)", opts: []Option{MaxDepth(2)}, err: `1:21: syntax error: brackets nested too deep: found "<"`},
		{name: "a precision's parenthesis counts toward MaxDepth", src: "VECTOR<INT(8)>(1)", opts: []Option{MaxDepth(1)}, err: `1:11: syntax error: brackets nested too deep: found "("`},
		{name: "brackets closed give their depth back", src: "VECTOR<INT(8)>(1)", opts: []Option{MaxDepth(2)}, want: `
			VectorType @1:1
			  Element: SignedBinaryExactNumericType @1:8
			    Name: "INT"
			    Precision: Precision @1:12
			      Value: UnsignedInteger @1:12
			        Text: "8"
			        Base: 10
			  Dimension: UnsignedInteger @1:16
			    Text: "1"
			    Base: 10
		`},
		{name: "UUID takes no parameters", src: "UUID(16)", err: `1:5: syntax error: found "(", expected end of input`},
	})

	for _, src := range []string{"UUID", "VECTOR<INT8>(1)"} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		vt, err := p.parseValueType()
		mustNoError(t, err)
		_, ok := vt.(ast.GQLCExtension)
		mustTrue(t, ok, "%s is an extension", src)
	}
	for _, src := range []string{"INT", "STRING", "BOOL", "NULL", "DATE"} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		vt, err := p.parseValueType()
		mustNoError(t, err)
		_, ok := vt.(ast.GQLCExtension)
		mustFalse(t, ok, "%s is an ISO type, not an extension", src)
	}
	mustFalse(t, isReserved("UUID"), "UUID is non-reserved")
	mustFalse(t, isReserved("VECTOR"), "VECTOR is non-reserved")
}

// TestValueTypeDelimits holds a value type to stopping where its production
// ends, so that the caller reads what follows: a property type list's comma, a
// closing brace, angle bracket or parenthesis. No row ends in a token that
// opens a value type suffix (LIST, ARRAY, GROUP, |), so area VCON's suffixes
// do not change these rows.
func TestValueTypeDelimits(t *testing.T) {
	for _, c := range []struct{ src, next string }{
		{"INT, b", ","},
		{"STRING(10) NOT NULL }", "}"},
		{"DECIMAL(10,2) NOT NULL >", ">"},
		{"FLOAT NOT X", "NOT"},
		{"TIMESTAMP )", ")"},
	} {
		p, err := newParser([]byte(c.src), nil)
		mustNoError(t, err)
		_, err = p.parseValueType()
		mustNoError(t, err, c.src)
		mustEqual(t, c.next, p.tok().text, c.src)
	}
}
