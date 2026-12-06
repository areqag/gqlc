package neo4j_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/codegen/neo4j"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/resolver"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// TestTypeMapProperty pins the driver's Go-type table for the property
// axis (spec §5.1): the representable widths each map to their Go
// carrier, the unrepresentable ones report ok=false so the caller routes
// to ErrUnrepresentableWidth, and a list width recurses element-wise.
//
// Which widths those are is derived, not counted. The two tables below
// used to be held to the literals 21 and 8, and a count is a size rather
// than a membership: it says nothing about which constants are in the
// table, so graph.TypeAnyPropertyValue and graph.TypeList sat outside
// both for as long as the arms answering `any` and `[]any` have existed
// (bd gqlc-2l8v — 29 of internal/graph's 31 constants were named here).
// The obligation is now read off propertyCarriers' own keys by
// propertyRowNames, so a constant that gains a row there arrives owing a
// row here, and one that loses its row stops owing one.
func TestTypeMapProperty(t *testing.T) {
	representable := []struct {
		pt   graph.PropertyType
		want string
	}{
		{graph.TypeString, "string"},
		{graph.TypeBytes, "[]byte"},
		{graph.TypeBool, "bool"},
		{graph.TypeInt, "int"},
		{graph.TypeInt8, "int8"},
		{graph.TypeInt16, "int16"},
		{graph.TypeInt32, "int32"},
		{graph.TypeInt64, "int64"},
		{graph.TypeUint, "uint"},
		{graph.TypeUint8, "uint8"},
		{graph.TypeUint16, "uint16"},
		{graph.TypeUint32, "uint32"},
		{graph.TypeUint64, "uint64"},
		{graph.TypeFloat, "float64"},
		{graph.TypeFloat32, "float32"},
		{graph.TypeFloat64, "float64"},
		{graph.TypeDate, "Date"},
		{graph.TypeTime, "Time"},
		{graph.TypeLocalTime, "LocalTime"},
		{graph.TypeTimestamp, "time.Time"},
		{graph.TypeDuration, "Duration"},
		// An alias of the standard library's uuid.UUID, declared in the
		// emitted uuid.go, and the same answer on both majors (ADR 0047).
		{graph.TypeUUID, "UUID"},
		// A property of no declared shape. `any` is the one answer that
		// rides neither of the driver's constrained generics, which is
		// what ridesADriverCarrier turns on and what routes the decode
		// through the Props map.
		{graph.TypeAnyPropertyValue, "any"},
		// The bare LIST / ARRAY. Its row in propertyCarriers is unreachable —
		// TypeList is spelled "LIST<ANY>", so Kind() reports KindList and
		// the recursion at the top of Property takes it, answering
		// "[]" + Property(TypeAnyPropertyValue). The row is here because
		// what a caller declaring a bare LIST gets is the table's answer
		// however it is reached; the row's own text is pinned by
		// TestTypeMapPropertyListArmIsUnreachable below.
		{graph.TypeList, "[]any"},
		// RECORD<ANY>, whose row is unreachable for the same reason
		// TypeList's is: Kind() reports KindRecord, so the guard at the
		// top of Property answers it and the table is never consulted.
		// The row pins what a caller declaring one gets however it is
		// reached; the table row's own text is pinned by
		// TestTypeMapPropertyAnyRecordArmIsUnreachable below.
		{graph.TypeAnyRecord, "map[string]any"},
	}
	for _, tt := range representable {
		t.Run("representable/"+string(tt.pt), func(t *testing.T) {
			got, ok := neo4j.TypeMap{}.Property(tt.pt)
			require.True(t, ok)
			require.Equal(t, tt.want, got)
		})
	}

	// The rows below all answer ("", false), which is the only thing this
	// table asserts. They are the widths with no Go carrier at all on
	// this driver — the numeric ones the driver has no type for. Until
	// stage 1 of gqlc-x9tg7 TypeAnyRecord sat here too, fail-closed under
	// an unreachable arm; it now has a carrier and has moved above.
	unrepresentable := []graph.PropertyType{
		graph.TypeInt128, graph.TypeInt256,
		graph.TypeUint128, graph.TypeUint256,
		graph.TypeFloat16, graph.TypeFloat128, graph.TypeFloat256,
		graph.TypeDecimal,
	}
	for _, pt := range unrepresentable {
		t.Run("unrepresentable/"+string(pt), func(t *testing.T) {
			got, ok := neo4j.TypeMap{}.Property(pt)
			require.False(t, ok)
			require.Empty(t, got)
		})
	}

	// Every constant propertyCarriers has a row for owes a row above. The
	// two walks read different files — propertyRowNames the map literal's
	// keys in types.go, graphPropertyTypes the const specs in
	// internal/graph — so a name in a table row that no constant declares
	// fails here too, rather than quietly widening the obligation by a
	// spelling nothing upstream holds.
	declared := graphPropertyTypes(t)
	covered := make(map[string]bool)
	for _, tt := range representable {
		name, known := declared[tt.pt]
		require.True(t, known, "the representable table names %s, which %s declares no constant for", tt.pt, graphPropertyTypeSource)
		require.False(t, covered[name], "graph.%s has two rows in this table", name)
		covered[name] = true
	}
	for _, pt := range unrepresentable {
		name, known := declared[pt]
		require.True(t, known, "the unrepresentable table names %s, which %s declares no constant for", pt, graphPropertyTypeSource)
		require.False(t, covered[name], "graph.%s has two rows in this table", name)
		covered[name] = true
	}
	rows := propertyRowNames(t)
	require.NotEmpty(t, rows,
		"the walk read no row key off %s, so the obligation below is satisfied by any table at all", typeTableSource)
	for name := range rows {
		require.True(t, covered[name],
			"propertyCarriers has a row for graph.%s and no row above names it, so what that row answers is "+
				"unswept: add it to the representable table with the Go carrier it holds, or to the "+
				"unrepresentable one", name)
	}
	for name := range covered {
		require.True(t, rows[name],
			"a row above names graph.%s and propertyCarriers has no row for it, so the row is measuring the "+
				"fallthrough rather than a decision the table makes", name)
	}

	t.Run("list recurses element-wise", func(t *testing.T) {
		got, ok := neo4j.TypeMap{}.Property(graph.ListOf(graph.TypeInt32, false))
		require.True(t, ok)
		// Starred because this element is nullable — the recursion's answer
		// carries the element half of the pointer rule (bd gqlc-dxhwp).
		require.Equal(t, "[]*int32", got)
	})

	t.Run("list of unrepresentable element fails", func(t *testing.T) {
		_, ok := neo4j.TypeMap{}.Property(graph.ListOf(graph.TypeDecimal, false))
		require.False(t, ok)
	})

	// A record is spelled field-wise through this same table, so what it
	// admits it admits for the field's own reason and nothing else. The
	// two rows carrying BYTES and TIME are the point: this driver has a
	// carrier for both, so both ride a record — and AGE refuses both
	// inside one, BYTES for having no carrier at all and TIME for being
	// zoned in a container. That disagreement is what makes AGE's refusal
	// contingent and so obliges it to name itself (ADR 0035), which
	// TestAContingentRefusalNamesItsBackend holds from the composition
	// root. Asserting it here would be asserting it in the one package
	// that cannot see the other backend.
	t.Run("record rides its fields' carriers", func(t *testing.T) {
		cases := map[graph.PropertyType]string{
			graph.RecordOf(nil): "struct{}",
			graph.RecordOf([]graph.RecordField{
				{Name: "img", Type: graph.TypeBytes, NotNull: true},
			}): "struct {\n\tImg []byte\n}",
			graph.RecordOf([]graph.RecordField{
				{Name: "t", Type: graph.TypeTime, NotNull: true},
			}): "struct {\n\tT Time\n}",
			graph.RecordOf([]graph.RecordField{
				{Name: "city", Type: graph.TypeString},
				{Name: "zip", Type: graph.TypeInt32, NotNull: true},
			}): "struct {\n\tCity *string\n\tZip int32\n}",
			graph.RecordOf([]graph.RecordField{
				{Name: "at", Type: graph.RecordOf([]graph.RecordField{{Name: "lat", Type: graph.TypeFloat64, NotNull: true}}), NotNull: true},
			}): "struct {\n\tAt struct {\n\tLat float64\n}\n}",
		}
		for pt, want := range cases {
			got, ok := neo4j.TypeMap{}.Property(pt)
			require.True(t, ok, "%s", pt)
			require.Equal(t, want, got, "%s", pt)
		}
	})

	// The refusal a record DOES inherit here, at every container depth: a
	// width this driver has no carrier for refuses the whole record,
	// because a struct with a hole in it is not a carrier.
	t.Run("record of an unrepresentable field width fails", func(t *testing.T) {
		for _, pt := range []graph.PropertyType{
			graph.RecordOf([]graph.RecordField{{Name: "f", Type: graph.TypeDecimal, NotNull: true}}),
			graph.RecordOf([]graph.RecordField{{Name: "f", Type: graph.ListOf(graph.TypeInt128, false), NotNull: true}}),
			graph.RecordOf([]graph.RecordField{{Name: "inner", Type: graph.RecordOf([]graph.RecordField{{Name: "f", Type: graph.TypeFloat16, NotNull: true}}), NotNull: true}}),
			graph.ListOf(graph.RecordOf([]graph.RecordField{{Name: "f", Type: graph.TypeUint256, NotNull: true}}), false),
		} {
			got, ok := neo4j.TypeMap{}.Property(pt)
			require.False(t, ok, "%s", pt)
			require.Empty(t, got)
		}
	})
}

// TestStorablePropertyRefusesANestedList pins the refusal that is not
// about a Go carrier (ADR 0035, bd gqlc-v0gk). [][]float32 is a
// perfectly good Go type; what refuses it is the neo4j server, which
// stores a property value only if it is a scalar or a flat list of
// scalars — measured 2026-08-29 against the pinned image, which answers
// a nested write with "Collections containing collections can not be
// stored in properties". Generating for a property no writer can ever
// fill emits a decoder that can never see data, so the refusal moves to
// generation time where it can name the property.
//
// EVERY ROW ASSERTS BOTH AXES, and that is the point of the test rather
// than a flourish. This refusal lives on StorableProperty precisely
// because Property still answers "[][]float32" and is right to: the same
// backend emits a working recursive decode for a nested list arriving as
// a QUERY VALUE. A row asserting only StorableProperty==false would go
// on passing if someone later moved the refusal back onto the carrier
// axis, which is the mistake this mechanism was revised to undo — it
// would put a carrier-absence claim on a width whose carrier is
// exercised. Pinning Property==true beside it is what makes the split
// real rather than nominal.
//
// The refused rows are chosen for the ways the check could be written
// too narrowly rather than for coverage of the width table:
//
//   - the NOT NULL row is here because Elem() strips the qualifier, so
//     a check reading the raw text instead would miss it;
//   - the depth-3 row is here because the refusal is at the outer level
//     and does not recurse to find the nesting;
//   - LIST<LIST<ANY>> is here because a bare LIST is spelled "LIST<ANY>"
//     upstream, so it reaches the guard as an element whose Kind() is
//     KindList like any other.
//
// The admitted rows are the other half, and they are what says this is
// a refusal of NESTING rather than of lists: a flat list of any
// representable width is stored, LIST<ANY> included. Over-refusing here
// would be the expensive mistake — the server SERVES nested lists as
// query values even though it will not store them, which is why the
// scope is the storage axis and not the plan walker.
func TestStorablePropertyRefusesANestedList(t *testing.T) {
	refused := []graph.PropertyType{
		graph.ListOf(graph.ListOf(graph.TypeInt16, false), false),
		graph.ListOf(graph.ListOf(graph.TypeFloat32, false), false),
		// LIST<LIST<INT16> NOT NULL> — the qualifier sits on the outer
		// list's element, which Elem() strips.
		graph.ListOf(graph.ListOf(graph.TypeInt16, false), true),
		graph.ListOf(graph.ListOf(graph.ListOf(graph.TypeInt, false), false), false),
		// The schema language spells this LIST<LIST<ANY VALUE>>;
		// graph.TypeAnyPropertyValue normalises to "ANY".
		graph.ListOf(graph.ListOf(graph.TypeAnyPropertyValue, false), false),
	}
	for _, pt := range refused {
		t.Run("refused/"+string(pt), func(t *testing.T) {
			require.Equal(t, graph.KindList, pt.Elem().Kind(),
				"this row's element is not itself a list, so it is not the shape this test is about")
			require.False(t, neo4j.TypeMap{}.StorableProperty(pt),
				"the neo4j server cannot store %s as a property value, so the table must refuse it "+
					"rather than emit a decoder no writer can ever fill (ADR 0035)", pt)

			got, ok := neo4j.TypeMap{}.Property(pt)
			require.Truef(t, ok,
				"%s must stay CARRIED: this backend emits a recursive decode for one as a query value, "+
					"and putting the refusal on the carrier axis would claim a carrier that exists does not", pt)
			require.NotEmpty(t, got)
		})
	}

	admitted := []struct {
		pt   graph.PropertyType
		want string
	}{
		{graph.ListOf(graph.TypeInt16, false), "[]*int16"},
		{graph.ListOf(graph.TypeString, true), "[]string"},
		{graph.ListOf(graph.TypeAnyPropertyValue, false), "[]any"},
	}
	for _, tt := range admitted {
		t.Run("admitted/"+string(tt.pt), func(t *testing.T) {
			require.Truef(t, neo4j.TypeMap{}.StorableProperty(tt.pt),
				"%s is a flat list of a representable width, which the server stores; refusing it here "+
					"means the nested-list check is reading the outer list rather than its element", tt.pt)
			got, ok := neo4j.TypeMap{}.Property(tt.pt)
			require.True(t, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

// TestStorablePropertyRefusesARecord is the nested-list test's sibling one
// kind over, and it rests on the same kind of evidence rather than on the
// symmetry: TestNeo4jRefusesAMapValuedStoredProperty measured the pinned
// image, which answered a map-valued property write with
//
//	Neo.ClientError.Statement.TypeError (Property values can only be of
//	primitive types or arrays thereof. Encountered: Map{…}.)
//
// and did so with two controls green in the same run — a scalar property
// on the same session was stored, and the identical map came back as a
// projected column. So the refusal is about the property SLOT, not about
// the server's ability to handle a map.
//
// EVERY ROW ASSERTS BOTH AXES, for the reason the nested-list test states
// and one more that is specific to records: §6 of the carrier design turns
// on a record arriving as a query VALUE still decoding, and the four
// positions it enumerates collapse to zero on this backend precisely
// because the refusal is the storage axis alone. A row asserting only
// StorableProperty==false would stay green if someone moved the refusal
// onto Property, which would take the query-value positions with it.
//
// THE LIST ROWS ARE NOT THE BARE ROW RESTATED. The rule the server states
// admits "arrays thereof", and a flat list of scalars IS stored — that is
// ADR 0035's premise — so an array of maps had to be asked about
// separately. It was, in the same live run, and takes the same refusal.
// Without those rows a LIST<RECORD<…>> would reach the server through the
// list arm, which asks only whether the element is itself a list.
func TestStorablePropertyRefusesARecord(t *testing.T) {
	declared := graph.RecordOf([]graph.RecordField{
		{Name: "city", Type: graph.TypeString, NotNull: true},
		{Name: "zip", Type: graph.TypeInt32},
	})
	refused := []graph.PropertyType{
		// The braceless RECORD, whose fields are undeclared.
		graph.TypeAnyRecord,
		// RECORD<>, which declares that it has none. A guard keyed on
		// Fields() being non-empty rather than on Kind() would miss it.
		graph.RecordOf(nil),
		declared,
		graph.ListOf(graph.TypeAnyRecord, false),
		graph.ListOf(declared, false),
		// The qualifier sits on the list's element, which Elem() strips —
		// the same shape the nested-list test carries a row for.
		graph.ListOf(declared, true),
	}
	for _, pt := range refused {
		t.Run("refused/"+string(pt), func(t *testing.T) {
			require.False(t, neo4j.TypeMap{}.StorableProperty(pt),
				"the neo4j server answers a map-valued property write with \"Property values can only be "+
					"of primitive types or arrays thereof\", so the table must refuse %s rather than emit "+
					"a struct field no write could ever fill", pt)

			got, ok := neo4j.TypeMap{}.Property(pt)
			require.Truef(t, ok,
				"%s must stay CARRIED: a record arriving as a query VALUE decodes on this backend, and "+
					"putting the refusal on the carrier axis would take that decode with it", pt)
			require.NotEmpty(t, got)
		})
	}
}

// TestStorablePropertyRefusesAUnionValuedList is the record test's sibling
// one kind over, and like it rests on its own measurement rather than on the
// symmetry. TestNeo4jRefusesAHeterogeneousArrayStoredProperty measured the
// pinned image — Neo4j Kernel 5.26.28 community — which answered a
// heterogeneous array property write with
//
//	Neo4j only supports a subset of Cypher types for storage as singleton
//	or array properties.
//
// and did so with three controls green in the same run: homogeneous BOOL and
// INT arrays were both stored on that session, and the identical mixed list
// came back as a projected column. So the refusal is the property slot's.
//
// EVERY ROW ASSERTS BOTH AXES, for the reason the record test states. A
// LIST<UNION<…>> arriving as a query VALUE decodes fine on this backend —
// render_queries.go emits the dispatch for exactly that — so a row asserting
// only StorableProperty==false would stay green if someone moved the refusal
// onto Property and took the query-value positions with it.
//
// THE ADMITTED ROWS ARE NOT DECORATION. They are what stops the arm from
// being written one level too high. The bare union is STORED by the server
// (the live probe has a row for it), so an arm keyed on KindUnion at the top
// of StorableProperty would refuse a width the server demonstrably keeps, and
// no refused row above could tell. LIST<INT32> is the flat-list control ADR
// 0035 turns on, here to say the union arm did not widen into "no lists".
func TestStorablePropertyRefusesAUnionValuedList(t *testing.T) {
	union := graph.UnionOf([]graph.UnionMember{
		{Type: graph.TypeBool},
		{Type: graph.TypeInt64},
	})
	// A second family crossing, measured beside the first on the server:
	// the arm is scoped to the WIDTH, not to one member pairing.
	stringy := graph.UnionOf([]graph.UnionMember{
		{Type: graph.TypeInt32},
		{Type: graph.TypeString},
	})
	// The numeric pairing, and the row this arm is most easily got wrong at.
	// The server ACCEPTS [1, 1.5] — it is the one heterogeneous array it does
	// not refuse — but stores it by widening the long to a double, measured
	// as ["FLOAT NOT NULL", "FLOAT NOT NULL"] on read-back. So this width
	// fails SILENTLY rather than loudly, and it must be refused with the
	// rest. An arm keyed on "the pairs the server rejects out loud" would
	// admit exactly this one and leave the other two rows green.
	numeric := graph.UnionOf([]graph.UnionMember{
		{Type: graph.TypeInt64},
		{Type: graph.TypeFloat64},
	})
	refused := []graph.PropertyType{
		graph.ListOf(union, false),
		graph.ListOf(stringy, false),
		graph.ListOf(numeric, false),
		// The qualifier sits on the list's element, which Elem() strips —
		// the same shape the nested-list and record tests carry a row for.
		graph.ListOf(union, true),
	}
	for _, pt := range refused {
		t.Run("refused/"+string(pt), func(t *testing.T) {
			require.Falsef(t, neo4j.TypeMap{}.StorableProperty(pt),
				"the neo4j server answers a heterogeneous array property write with \"only supports a "+
					"subset of Cypher types for storage\", and every union gqlc admits is heterogeneous "+
					"by construction, so the table must refuse %s rather than emit a struct field no "+
					"write could faithfully fill", pt)

			got, ok := neo4j.TypeMap{}.Property(pt)
			require.Truef(t, ok,
				"%s must stay CARRIED: a union-valued list arriving as a query VALUE decodes on this "+
					"backend, and putting the refusal on the carrier axis would take that decode with it", pt)
			require.NotEmpty(t, got)
		})
	}

	admitted := []graph.PropertyType{
		// The bare union. The server stores one, so the arm belongs in the
		// list branch and not at the top of StorableProperty.
		union,
		numeric,
		// The flat-list control, so "refuses a union-valued list" cannot
		// quietly become "refuses lists".
		graph.ListOf(graph.TypeInt32, false),
	}
	for _, pt := range admitted {
		t.Run("admitted/"+string(pt), func(t *testing.T) {
			require.Truef(t, neo4j.TypeMap{}.StorableProperty(pt),
				"%s is stored by the server — the live probe writes a bare union value and a flat "+
					"array on the same session — so refusing it here would refuse a width neo4j keeps", pt)
		})
	}
}

// TestStorablePropertyRefusesAUnionWithAnUnstorableMember is the bare-union
// arm (bd gqlc-jt5u). A bare union is stored — the server keeps whichever
// member value is written — so the question is per MEMBER: a union is
// storable only if every member is. TestNeo4jRefusesAMapValuedStoredProperty
// measured it on the pinned image, Neo4j Kernel 5.26.28 community: a key
// holding an INT64 on one node and a BOOL on another refused a map SET onto
// the INT64 node with "Property values can only be of primitive types or
// arrays thereof", and a nested list with "Collections containing
// collections can not be stored in properties". A neo4j property key has
// no declared type, so the other members' values do not make the slot hold
// a record.
//
// EVERY REFUSED ROW ASSERTS BOTH AXES, for the reason the record test
// states: a union with a record member arriving as a query VALUE decodes.
//
// The member rows are one per arm the bare widths already take, because
// the arm recurses rather than re-listing them: a RECORD member, the
// braceless RECORD, a nested list, a list of records and a union-valued
// list. The admitted rows stop the arm refusing a union for merely HAVING a
// parameterised member — a flat list member is stored as an array.
func TestStorablePropertyRefusesAUnionWithAnUnstorableMember(t *testing.T) {
	record := graph.RecordOf([]graph.RecordField{{Name: "opened_on", Type: graph.TypeDate, NotNull: true}})
	refused := []graph.PropertyType{
		// The bead's own width: ANY<RECORD { opened_on :: DATE NOT NULL } | INT64>.
		graph.UnionOf([]graph.UnionMember{{Type: record}, {Type: graph.TypeInt64}}),
		graph.UnionOf([]graph.UnionMember{{Type: graph.TypeAnyRecord}, {Type: graph.TypeBool}}),
		graph.UnionOf([]graph.UnionMember{{Type: graph.ListOf(graph.ListOf(graph.TypeInt32, false), false)}, {Type: graph.TypeString}}),
		graph.UnionOf([]graph.UnionMember{{Type: graph.ListOf(record, true)}, {Type: graph.TypeInt64}}),
		graph.UnionOf([]graph.UnionMember{
			{Type: graph.ListOf(graph.UnionOf([]graph.UnionMember{{Type: graph.TypeBool}, {Type: graph.TypeInt64}}), false)},
			{Type: graph.TypeString},
		}),
		// NOT NULL on the offending member must not hide it.
		graph.UnionOf([]graph.UnionMember{{Type: record, NotNull: true}, {Type: graph.TypeInt64}}),
	}
	for _, pt := range refused {
		t.Run("refused/"+string(pt), func(t *testing.T) {
			require.Falsef(t, neo4j.TypeMap{}.StorableProperty(pt),
				"the neo4j server refuses a map or a nested collection written into a property key "+
					"whatever that key holds on other nodes, so %s has a member no write could store", pt)

			got, ok := neo4j.TypeMap{}.Property(pt)
			require.Truef(t, ok,
				"%s must stay CARRIED: a union arriving as a query VALUE decodes on this backend, and "+
					"putting the refusal on the carrier axis would take that decode with it", pt)
			require.NotEmpty(t, got)
		})
	}

	// A member that is itself a union, which the arm must recurse into
	// rather than pass. graph.UnionOf splices an unqualified nested union
	// into its parent, so only a NOT NULL one stays nested, and schema text
	// cannot produce that: neither closed-union alternative admits an outer
	// NOT NULL (<closed dynamic union type>) and resolveUnionMembers lowers every
	// nested union nullable. The row is constructor-built for that reason
	// and holds the recursion for StorableProperty's direct callers (bd
	// gqlc-hpp6). It asserts only one axis: the nested union carries as
	// `any`, which is wire-indistinct and collides with its sibling, so
	// Property refuses the width before generation could ask this one.
	nested := graph.UnionOf([]graph.UnionMember{
		{Type: graph.UnionOf([]graph.UnionMember{{Type: record}, {Type: graph.TypeInt64}}), NotNull: true},
		{Type: graph.TypeBool},
	})
	t.Run("refused/"+string(nested), func(t *testing.T) {
		require.Falsef(t, neo4j.TypeMap{}.StorableProperty(nested),
			"%s nests a union with a RECORD member, which no write could store", nested)

		_, ok := neo4j.TypeMap{}.Property(nested)
		require.Falsef(t, ok,
			"%s carries its nested union as wire-indistinct `any`; if this ever carries, assert the "+
				"carrier axis here as the rows above do", nested)
	})

	admitted := []graph.PropertyType{
		graph.UnionOf([]graph.UnionMember{{Type: graph.TypeBool}, {Type: graph.TypeInt64}}),
		graph.UnionOf([]graph.UnionMember{{Type: graph.ListOf(graph.TypeInt32, false)}, {Type: graph.TypeString}}),
	}
	for _, pt := range admitted {
		t.Run("admitted/"+string(pt), func(t *testing.T) {
			require.Truef(t, neo4j.TypeMap{}.StorableProperty(pt),
				"every member of %s is a width the server stores, so the union must stay storable", pt)
		})
	}
}

// TestUnionMemberPropertyRejectionReachesTheCaller is the caller half of the
// arm above: the refusal leaves generation on the storage sentinel, naming
// the property and the declared union, and not on the carrier channel.
func TestUnionMemberPropertyRejectionReachesTheCaller(t *testing.T) {
	record := graph.RecordOf([]graph.RecordField{{Name: "opened_on", Type: graph.TypeDate, NotNull: true}})
	union := graph.UnionOf([]graph.UnionMember{{Type: record}, {Type: graph.TypeInt64}})
	files, err := neo4j.New().Generate(codegen.Input{Schema: schemaWithPayload(union)})

	require.ErrorIs(t, err, codegen.ErrUnstorableProperty,
		"a union whose RECORD member the server will not store is a STORAGE refusal")
	require.NotErrorIs(t, err, codegen.ErrUnrepresentableWidth,
		"RECORD and INT64 are distinct wire families and both carry, so the carrier channel would be false")
	require.ErrorContains(t, err,
		`entity "Blob" property "payload" has `+string(union)+
			`, which the neo4j backend cannot store as a property`)
	require.Nil(t, files)
}

// TestUnionListPropertyRejectionReachesTheCaller is the record and
// nested-list obligation for this width: a table returning false is only
// useful if the failure travels out of generation naming the entity, the
// property, the declared type and the backend that refused.
//
// It is not either of those tests with a type substituted in. All three
// refusals ride ErrUnstorableProperty, so what this adds is that the union
// width reaches that sentinel AT ALL — a union travels a different route,
// through UnionCarrier's wire-family admission rule, and a mistake that
// routed it to the carrier channel instead would leave both siblings green.
//
// The NotErrorIs carries that. ErrUnrepresentableWidth is the channel a
// union with a colliding member pair takes, which is a real refusal of a
// real union and would be the wrong one here: BOOL and INT64 are
// wire-distinct on this backend, so this union is admitted by that rule and
// refused only by the storage one.
func TestUnionListPropertyRejectionReachesTheCaller(t *testing.T) {
	union := graph.UnionOf([]graph.UnionMember{
		{Type: graph.TypeBool},
		{Type: graph.TypeInt64},
	})
	listed := graph.ListOf(union, false)
	files, err := neo4j.New().Generate(codegen.Input{Schema: schemaWithPayload(listed)})

	require.ErrorIs(t, err, codegen.ErrUnstorableProperty,
		"the heterogeneous-array refusal is a STORAGE refusal and rides the sentinel the nested "+
			"list and the record ride; prepare.go's entity sweep routes it and names the property")
	require.NotErrorIs(t, err, codegen.ErrUnrepresentableWidth,
		"BOOL and INT64 are distinct wire families on this backend, so UnionCarrier ADMITS this "+
			"union; claiming the carrier channel would report the wrong mechanism and would stay "+
			"green if the admission rule started refusing wire-distinct pairs")
	require.ErrorContains(t, err,
		`entity "Blob" property "payload" has `+string(listed)+
			`, which the neo4j backend cannot store as a property`)
	require.Nil(t, files)
}

// TestNestedListPropertyRejectionReachesTheCaller pins what an author
// actually sees, which is the half of the refusal that has to be right:
// a table returning ok=false is only useful if the failure travels out
// of generation naming the entity, the property, the declared type, and
// the backend that refused.
//
// The backend name is the part this test exists for. The refusal is
// this backend's answer and not a property of the schema — AGE stores
// the same nested list happily — so a run emitting both targets fails
// on one of them, and only the name says which. The wording is
// deliberately NOT AGE's "has no carrier for": [][]float32 is a carrier
// and Go has it. What refuses is the server's storage rule, which is
// why this rides its own sentinel and its own words.
//
// The NotErrorIs is load-bearing and is not the ErrorIs restated. The
// two sentinels are both refusals of a declared property, and an
// assertion that only names the one expected cannot tell a width this
// axis DECLINED from a width no axis takes — if the storage clause were
// deleted and Property's list arm made to refuse nesting again, the
// caller would still see a refusal naming this entity and this property,
// and an ErrorIs-only test would report success for the mechanism the
// design amendment withdrew.
func TestNestedListPropertyRejectionReachesTheCaller(t *testing.T) {
	nested := graph.ListOf(graph.ListOf(graph.TypeFloat32, false), false)
	files, err := neo4j.New().Generate(codegen.Input{Schema: schemaWithPayload(nested)})

	require.ErrorIs(t, err, codegen.ErrUnstorableProperty,
		"the nested-list refusal is a STORAGE refusal and rides its own sentinel; prepare.go's entity "+
			"sweep routes it and already names the property on")
	require.NotErrorIs(t, err, codegen.ErrUnrepresentableWidth,
		"this width has a faithful Go carrier ([][]float32) that render_queries.go exercises for a "+
			"query-valued nested list, so claiming the carrier channel here would be false")
	require.ErrorContains(t, err,
		`entity "Blob" property "payload" has `+string(nested)+
			`, which the neo4j backend cannot store as a property`)
	require.Nil(t, files)
}

// TestRecordPropertyRejectionReachesTheCaller is the same obligation for
// the record widths, and it is not the nested-list test with a different
// type substituted in. Both refusals ride ErrUnstorableProperty, so what
// this adds is that the record widths reach that sentinel AT ALL: they
// travel a different route to it — Property answers before
// StorableProperty is asked (prepare.go), and a record's carrier is built
// by a recursive walk over its fields rather than looked up — so a
// mistake that routed a record to the carrier channel instead would leave
// the nested-list test green.
//
// The NotErrorIs carries that: ErrUnrepresentableWidth is the channel a
// record with an unrepresentable FIELD takes, which is a real refusal of a
// real record and would be the wrong one here.
func TestRecordPropertyRejectionReachesTheCaller(t *testing.T) {
	declared := graph.RecordOf([]graph.RecordField{{Name: "city", Type: graph.TypeString, NotNull: true}})
	for _, pt := range []graph.PropertyType{graph.TypeAnyRecord, declared, graph.ListOf(declared, false)} {
		t.Run(string(pt), func(t *testing.T) {
			files, err := neo4j.New().Generate(codegen.Input{Schema: schemaWithPayload(pt)})

			require.ErrorIs(t, err, codegen.ErrUnstorableProperty,
				"a record-valued stored property is refused by the neo4j SERVER's property-value rule, "+
					"so it rides the storage sentinel the nested list rides")
			require.NotErrorIs(t, err, codegen.ErrUnrepresentableWidth,
				"every field of %s has a faithful Go carrier and the record itself carries as a struct "+
					"this backend emits, so claiming the carrier channel would be false", pt)
			require.ErrorContains(t, err,
				`entity "Blob" property "payload" has `+string(pt)+
					`, which the neo4j backend cannot store as a property`)
			require.Nil(t, files)
		})
	}
}

// schemaWithPayload is a one-node schema whose single property carries
// pt, so the entity width sweep is the only thing that can fail.
func schemaWithPayload(pt graph.PropertyType) schema.Schema {
	labels := graph.LabelSetKey("Blob")
	return schema.Schema{
		Name: "Widths",
		Nodes: map[graph.LabelSetKey]schema.NodeType{
			labels: {
				KeyLabels:      labels,
				CompleteLabels: labels,
				Name:           "Blob",
				Properties: map[string]schema.Property{
					"payload": {Name: "payload", Type: pt},
				},
			},
		},
	}
}

// TestTypeMapPropertyListArmIsUnreachable pins the claim types.go makes
// about its own graph.TypeList arm — "intercepted by the Kind() guard
// above; unreachable here" — which rests on one fact upstream: TypeList
// is spelled "LIST<ANY>", so Kind() reports KindList and the recursion
// takes it before the table is consulted.
//
// It is worth pinning because the row and the recursion answer the same
// text today, so respelling the constant would move which of the two
// runs without moving the result, and the comment would be false with
// nothing red. The row in TestTypeMapProperty's table cannot catch it:
// it asks what a caller gets, and both paths give "[]any".
func TestTypeMapPropertyListArmIsUnreachable(t *testing.T) {
	require.Equal(t, graph.KindList, graph.TypeList.Kind(),
		"graph.TypeList no longer reports KindList, so typeMap.Property's recursion no longer intercepts it "+
			"and the propertyCarriers row types.go documents as unreachable is now the one that answers")
	require.Equal(t, graph.TypeAnyPropertyValue, graph.TypeList.Elem(),
		"a bare LIST's element type is no longer the open property-value union, so the recursion answers "+
			"through some other row than the one this table's row was written against")
}

// TestTypeMapPropertyAnyRecordArmIsUnreachable is the same claim one
// kind over, and it needs its own test for a reason the list arm does
// not have: the Kind() guard answers TypeAnyRecord in a BRANCH OF ITS
// OWN rather than by recursing, so the two paths could drift apart
// without either one disappearing.
//
// The row in TestTypeMapProperty's table asks what a caller gets and
// both paths give "map[string]any", so it cannot see which one ran. What
// this pins is the upstream fact the row's comment rests on — that
// TypeAnyRecord reports KindRecord and so never reaches the table — and
// that the row still agrees with the guard, so the arrangement stays the
// one graph.TypeList already has rather than a stale second answer.
func TestTypeMapPropertyAnyRecordArmIsUnreachable(t *testing.T) {
	require.Equal(t, graph.KindRecord, graph.TypeAnyRecord.Kind(),
		"graph.TypeAnyRecord no longer reports KindRecord, so typeMap.Property's guard no longer intercepts "+
			"it and the propertyCarriers row types.go documents as unreachable is now the one that answers")
	require.Nil(t, graph.TypeAnyRecord.Fields(),
		"RECORD<ANY> now declares fields, so the guard's TypeAnyRecord branch is no longer the reason it "+
			"answers map[string]any — it would build a struct from those fields instead")
}

// TestTypeMapTemporal pins the temporal column-shape row of the table
// (spec §5.1): five dbtype carriers plus time.Time for the zoned
// datetime, each answering ok=true. The driver ships a carrier per kind,
// so this backend never takes the refusal channel — a fact about this
// driver rather than about the table, pinned here so it stays one that
// was checked rather than one that was assumed.
func TestTypeMapTemporal(t *testing.T) {
	tests := []struct {
		k    resolver.Temporal
		want string
	}{
		{resolver.TemporalDate, "Date"},
		{resolver.TemporalTime, "Time"},
		{resolver.TemporalLocalTime, "LocalTime"},
		{resolver.TemporalDateTime, "time.Time"},
		{resolver.TemporalLocalDateTime, "LocalDateTime"},
		{resolver.TemporalDuration, "Duration"},
	}
	// Membership, not size. This assertion used to be
	// require.Len(tests, resolver.TemporalCount), which passes on a table
	// naming one kind twice and another not at all — the shape a
	// hand-edited table actually takes — and when it does fire it names
	// nothing about which kind was lost. ElementsMatch against the
	// vocabulary answers that by name, and is a multiset compare, so the
	// duplicate is caught too (bd gqlc-fb4a).
	swept := make([]resolver.Temporal, 0, len(tests))
	for _, tt := range tests {
		swept = append(swept, tt.k)
	}
	require.ElementsMatch(t, resolver.TemporalValues(), swept,
		"the sweep must cover the resolver's whole temporal vocabulary, once each")

	for _, tt := range tests {
		t.Run(tt.k.String(), func(t *testing.T) {
			got, ok := neo4j.TypeMap{}.Temporal(tt.k)
			require.True(t, ok)
			require.Equal(t, tt.want, got)
		})
	}

	// The compiler requires a return past the last arm of a closed-enum
	// switch. It refuses rather than naming a carrier, so a kind added
	// upstream and left without an arm here fails generation instead of
	// arriving as some other kind's dbtype.
	t.Run("kind outside the vocabulary is refused", func(t *testing.T) {
		got, ok := neo4j.TypeMap{}.Temporal(resolver.Temporal(resolver.TemporalCount))
		require.False(t, ok)
		require.Empty(t, got)
	})
}

// TestTypeMapScalar pins the scalar column-shape row of the table
// (spec §5.1).
func TestTypeMapScalar(t *testing.T) {
	tests := []struct {
		k    resolver.Scalar
		want string
	}{
		{resolver.ScalarBool, "bool"},
		{resolver.ScalarInt, "int64"},
		{resolver.ScalarFloat, "float64"},
		{resolver.ScalarString, "string"},
		{resolver.ScalarNull, "any"},
		{resolver.ScalarMap, "map[string]any"},
	}
	// Membership, not size; see TestTypeMapTemporal above for why. This
	// one was worse than its temporal twin — the literal 6 was counted by
	// hand, so it did not even move when the vocabulary did.
	swept := make([]resolver.Scalar, 0, len(tests))
	for _, tt := range tests {
		swept = append(swept, tt.k)
	}
	require.ElementsMatch(t, resolver.ScalarValues(), swept,
		"the sweep must cover the resolver's whole scalar vocabulary, once each")

	for _, tt := range tests {
		t.Run(tt.k.String(), func(t *testing.T) {
			require.Equal(t, tt.want, neo4j.TypeMap{}.Scalar(tt.k))
		})
	}

	// The compiler requires a return past the last arm of a closed-enum
	// switch, so the backstop exists whether or not the resolver can
	// reach it. Pinned so its value is a decision and not an accident.
	t.Run("kind outside the vocabulary projects undecoded", func(t *testing.T) {
		require.Equal(t, "any", neo4j.TypeMap{}.Scalar(resolver.ScalarMap+1))
	})
}

// TestDriverCarrier pins the widen-on-decode contract: every integer
// family widens to int64, every float family to float64, and every
// other emitted Go type passes through unchanged (so the emission
// sites elide the narrowing conversion).
func TestDriverCarrier(t *testing.T) {
	tests := []struct {
		goType string
		want   string
	}{
		{"int", "int64"},
		{"int8", "int64"},
		{"int16", "int64"},
		{"int32", "int64"},
		{"int64", "int64"},
		{"uint", "int64"},
		{"uint8", "int64"},
		{"uint16", "int64"},
		{"uint32", "int64"},
		{"uint64", "int64"},
		{"float32", "float64"},
		{"float64", "float64"},
		{"string", "string"},
		{"bool", "bool"},
		{"any", "any"},
		{"map[string]any", "map[string]any"},
		{"time.Time", "time.Time"},
		// The five neutral temporal carriers (ADR 0033). Unlike every
		// other narrowing row here, the carrier and the emitted type
		// are not conversion-compatible: narrowExpr / widenExpr route
		// them through the emitted to<X> / from<X> helpers.
		{"Date", "dbtype.Date"},
		{"Time", "dbtype.Time"},
		{"LocalTime", "dbtype.LocalTime"},
		{"LocalDateTime", "dbtype.LocalDateTime"},
		{"Duration", "dbtype.Duration"},
		// A UUID is its RFC 9562 text on the wire, so it is fetched as the
		// string it is stored as and no dbtype is involved (ADR 0047).
		{"UUID", "string"},

		// The two slice shapes neo4j.PropertyValue admits, which
		// isSliceType excludes so each arrives as itself. Their
		// exclusion is documented on isSliceType as load-bearing rather
		// than an optimisation — walking a []any would fail the whole
		// decode on the null element that width exists to carry — and
		// until the obligation below existed neither had a row here.
		{"[]byte", "[]byte"},
		{"[]any", "[]any"},

		// Every other emitted slice, which is the branch that runs
		// BEFORE the switch above and had no row at all. The element
		// widths are not on the wire to be asserted: a Bolt driver hands
		// back every array but the byte array as []any, so the answer is
		// []any whatever the schema declared the elements to be.
		{"[]bool", "[]any"},
		{"[]string", "[]any"},
		{"[]int", "[]any"},
		{"[]int8", "[]any"},
		{"[]int16", "[]any"},
		{"[]int32", "[]any"},
		{"[]int64", "[]any"},
		{"[]uint", "[]any"},
		{"[]uint8", "[]any"},
		{"[]uint16", "[]any"},
		{"[]uint32", "[]any"},
		{"[]uint64", "[]any"},
		{"[]float32", "[]any"},
		{"[]float64", "[]any"},
		{"[]time.Time", "[]any"},
		{"[]Date", "[]any"},
		{"[]Time", "[]any"},
		{"[]LocalTime", "[]any"},
		{"[]Duration", "[]any"},
		{"[]UUID", "[]any"},
		// A list of a width that is itself a slice. Both reach the same
		// answer, and they are here because the check is on the "[]"
		// prefix rather than on the element: a guard written to look at
		// what the element is would answer these two differently.
		{"[][]byte", "[]any"},
		{"[][]any", "[]any"},

		// The record family. A DECLARED record carries as the anonymous
		// struct and widens to map[string]any, which is the shape the
		// driver hands a Cypher map back as — the same relationship
		// every slice above has to []any, and for the same reason: the
		// driver has no narrower carrier, so the declared shape is the
		// emission's to build.
		//
		// RECORD<ANY> is the pair to it and reaches the DEFAULT arm
		// instead: map[string]any is already what it carries as, so its
		// carrier is itself and every decode site assigns it bare. Its
		// row is up with the pass-through carriers rather than repeated
		// here, because it is not a record decision — the default arm
		// answers it, and it would answer a MAP scalar the same way.
		// What makes the pair worth naming is that the two are one
		// keystroke apart in a schema and isRecordStruct is the whole of
		// what separates them.
		{"struct {\n\tF *string\n}", "map[string]any"},
		// Both in a list, where the "[]" prefix outranks everything: a
		// list is walked per element, so what the elements were is not a
		// carrier question here.
		{"[]struct {\n\tF *string\n}", "[]any"},
		{"[]map[string]any", "[]any"},

		// The same family with a NULLABLE element (bd gqlc-dxhwp). The
		// star is a fact about the Go field, not about the wire: the
		// driver hands every non-byte array back as []any whether or not
		// the schema permits its elements to be NULL, so the carrier is
		// unmoved and the nil arm the decode grows is the walk's business
		// rather than this table's. They are rows because isSliceType's
		// two exclusions are exact-equality tests — "[]*[]byte" is neither
		// "[]byte" nor "[]any" — so a star reaching the wrong one of them
		// would be visible here and nowhere else in this file.
		{"[]*bool", "[]any"},
		{"[]*string", "[]any"},
		{"[]*int", "[]any"},
		{"[]*int8", "[]any"},
		{"[]*int16", "[]any"},
		{"[]*int32", "[]any"},
		{"[]*int64", "[]any"},
		{"[]*uint", "[]any"},
		{"[]*uint8", "[]any"},
		{"[]*uint16", "[]any"},
		{"[]*uint32", "[]any"},
		{"[]*uint64", "[]any"},
		{"[]*float32", "[]any"},
		{"[]*float64", "[]any"},
		{"[]*time.Time", "[]any"},
		{"[]*Date", "[]any"},
		{"[]*Time", "[]any"},
		{"[]*LocalTime", "[]any"},
		{"[]*Duration", "[]any"},
		{"[]*UUID", "[]any"},
		{"[]*[]byte", "[]any"},
		{"[]*[]any", "[]any"},
		{"[]*struct {\n\tF *string\n}", "[]any"},
		{"[]*map[string]any", "[]any"},
	}

	// The obligation is membership over what the TABLE can emit, not a
	// count. This was require.Len(tests, 23), and 23 was right about the
	// rows written above it while saying nothing about which Go types
	// they were: the whole isSliceType branch — the first thing
	// driverCarrier does — had no row, and neither did either of the two
	// exclusions its own doc comment calls load-bearing. A count cannot
	// notice an absence it was counted from (bd gqlc-fb4a).
	//
	// The expected side is derived by asking the type table what it
	// answers, so a width that gains a carrier arrives here owing a row.
	// The want column stays hand-written, which is what keeps this from
	// asserting driverCarrier against itself.
	swept := make([]string, 0, len(tests))
	for _, tt := range tests {
		swept = append(swept, tt.goType)
	}
	require.ElementsMatch(t, emittedGoTypes(t), swept,
		"every Go type the type table can put on an emitted surface owes a row here, once each")

	for _, tt := range tests {
		t.Run(tt.goType, func(t *testing.T) {
			require.Equal(t, tt.want, neo4j.DriverCarrier(tt.goType))
		})
	}
}

// emittedGoTypes is every Go type this backend's type table can put on an
// emitted surface, and so every type driverCarrier can be handed.
//
// It is derived by asking the table rather than by listing, over all three
// axes it answers on: the property widths internal/graph declares, the
// one-level list of each — which is what graph.ListOf builds and the only
// way the slice family enters at all — and the resolver's scalar and
// temporal vocabularies. Unrepresentable widths contribute nothing,
// because the caller routes them to ErrUnrepresentableWidth instead of to
// a carrier.
//
// Deeper nesting is not enumerated and does not need to be: driverCarrier
// dispatches on the "[]" prefix, so [][]byte and [][]any settle the
// recursion question that a third level would ask again. Both are rows.
//
// The property walk reuses graphPropertyTypes, the AST read of
// internal/graph's own const specs (decoder_test.go), so a width declared
// upstream reaches this obligation without anyone adding it here.
//
// A DECLARED record is the one axis that walk cannot reach, and it is
// added by hand below. graph.RecordOf builds a width at run time out of
// fields an author wrote, so there is no const spec to read and no
// vocabulary to enumerate — a table over every declared record is a
// table over every schema anyone will ever write. One record is enough
// for what this obligation is for: driverCarrier answers records on the
// SHAPE of the carrier text (isRecordStruct) and not on the fields, so
// a second record with different fields would exercise the same branch
// and owe a second hand-written row for it.
//
// RECORD<ANY> is not here because it needs no help: it is a graph const,
// so the walk above already reaches it, and its carrier is
// map[string]any either way.
func emittedGoTypes(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{}
	add := func(s string, ok bool) {
		if ok {
			seen[s] = true
		}
	}
	for pt := range graphPropertyTypes(t) {
		add(neo4j.TypeMap{}.Property(pt))
		// BOTH element polarities, because they are two different emitted
		// texts: a nullable element carries a star and a NOT NULL one does
		// not (bd gqlc-dxhwp). Sweeping one polarity would leave the other
		// family's carrier unmeasured — and it was the bare family that
		// went unmeasured when this walk asked only for `false`.
		add(neo4j.TypeMap{}.Property(graph.ListOf(pt, false)))
		add(neo4j.TypeMap{}.Property(graph.ListOf(pt, true)))
	}
	for _, k := range resolver.ScalarValues() {
		add(neo4j.TypeMap{}.Scalar(k), true)
	}
	for _, k := range resolver.TemporalValues() {
		add(neo4j.TypeMap{}.Temporal(k))
	}
	// The declared-record axis, one row, for the reason in the doc
	// comment above: there is no vocabulary of declared records to walk.
	sweptRecord := graph.RecordOf([]graph.RecordField{{Name: "f", Type: graph.TypeString}})
	add(neo4j.TypeMap{}.Property(sweptRecord))
	add(neo4j.TypeMap{}.Property(graph.ListOf(sweptRecord, false)))
	add(neo4j.TypeMap{}.Property(graph.ListOf(sweptRecord, true)))
	require.NotEmpty(t, seen,
		"the derivation read no carrier off the type table, so the obligation it feeds is satisfied by any table at all")
	out := make([]string, 0, len(seen))
	for s := range seen {
		out = append(out, s)
	}
	return out
}

// TestAccessModeText asserts the run-call's fourth argument follows the
// committed IsWrite axis (spec §1.1). One row per value; the dispatch
// must never consult the resolver's StatementKind directly.
func TestAccessModeText(t *testing.T) {
	tests := []struct {
		name    string
		isWrite bool
		want    string
	}{
		{"read maps to AccessModeRead", false, "neo4j.AccessModeRead"},
		{"write maps to AccessModeWrite", true, "neo4j.AccessModeWrite"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, neo4j.AccessModeText(tt.isWrite))
		})
	}
}
