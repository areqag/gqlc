package neo4j_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/codegen/neo4j"
	"github.com/chibidi-io/gqlc/internal/graph"
)

// paramsOf wraps parameter fields in the smallest Prepared conversionUses reads.
// Entities and RowFields are left empty so every flag the rows below assert can
// only have come from the parameter walk.
func paramsOf(params ...codegen.Param) codegen.Prepared {
	return codegen.Prepared{Queries: []codegen.Query{{ParamFields: params}}}
}

// TestTemporalUsesAccumulatesListPtrRegardlessOfParameterOrder pins the OR in
// render_temporal.go's list-parameter arm as an accumulator rather than an
// assignment.
//
// The distinction is invisible to every committed fixture: it needs one carrier
// bound as both a nullable and a non-nullable list parameter in one batch, and
// temporal_list_param binds days (non-nullable Date) beside spans (nullable
// Duration) — different carriers, so the OR never has two inputs to fold. With
// only one input, `u.listPtr = f.Nullable` and `u.listPtr = u.listPtr ||
// f.Nullable` agree.
//
// The mutant is not equivalent. Under last-wins the nullable-first order reads
// listPtr=false, so from<X>ListPtr is never emitted while paramBindExpr still
// calls it, and the generated package does not compile — a failure that would
// surface as a golden mismatch in some other package, or in a user's build.
// Both orders are asserted because only one of them is wrong: nullable-LAST
// scores listPtr=true under the mutant too, so a single-order row would pass
// over it (bd gqlc-1ddo5).
func TestTemporalUsesAccumulatesListPtrRegardlessOfParameterOrder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		params []codegen.Param
	}{
		{
			name: "nullable list parameter first",
			params: []codegen.Param{
				{RawName: "a", Field: "A", GoType: "[]Date", Nullable: true},
				{RawName: "b", Field: "B", GoType: "[]Date", Nullable: false},
			},
		},
		{
			name: "nullable list parameter last",
			params: []codegen.Param{
				{RawName: "a", Field: "A", GoType: "[]Date", Nullable: false},
				{RawName: "b", Field: "B", GoType: "[]Date", Nullable: true},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prepared := paramsOf(tc.params...)

			require.Contains(t, neo4j.TemporalUseNames(prepared, neo4j.TypeMap{}), "Date",
				"Date reached no emission site at all")
			use := neo4j.TemporalUseOf(prepared, "Date", neo4j.TypeMap{})
			require.True(t, use.List, "the list helper is not reached, so there is nothing for listPtr to qualify")
			require.True(t, use.ListPtr,
				"listPtr is false, so from<X>ListPtr is not emitted while paramBindExpr still calls it. "+
					"One nullable list parameter in the batch is enough, wherever it sits in the order")
		})
	}
}

// TestElementNullabilityPicksADisjointListHelper pins that a list whose
// ELEMENTS are nullable marks its own pair of bits and does not mark the plain
// pair, and the reverse.
//
// Disjointness is the claim, not merely that the new bits are reachable. The
// two helpers have incompatible parameter types — []*Date and []Date — so
// whichever one paramBindExpr names, the other one is not called by anything.
// Marking both would therefore leave a dead unexported helper in every batch
// that binds either shape. That compiles; `unused` over the goldens reports it
// (`just check-goldens-unused`, bd gqlc-ukzq) for the fixtures that bind one,
// and these rows say which mark was wrong.
//
// The rows are held apart by carrier, not just by row, because conversionUses
// folds into one map keyed by carrier name: two Date rows in one Prepared would
// score the union and the assertion could not tell which parameter set which
// bit.
func TestElementNullabilityPicksADisjointListHelper(t *testing.T) {
	prepared := paramsOf(
		codegen.Param{RawName: "a", Field: "A", GoType: "[]*Date", Nullable: false},
		codegen.Param{RawName: "b", Field: "B", GoType: "[]*LocalTime", Nullable: true},
		codegen.Param{RawName: "c", Field: "C", GoType: "[]Duration", Nullable: true},
	)

	date := neo4j.TemporalUseOf(prepared, "Date", neo4j.TypeMap{})
	require.True(t, date.ListElem, "a []*Date parameter did not reach the element-nullable helper")
	require.False(t, date.ListElemPtr, "the whole list is not nullable, so no Ptr wrapper is owed")
	require.False(t, date.List, "the plain from<X>List takes []Date and nothing here calls it")
	require.False(t, date.ListPtr, "likewise its wrapper")

	local := neo4j.TemporalUseOf(prepared, "LocalTime", neo4j.TypeMap{})
	require.True(t, local.ListElem, "a nullable []*LocalTime parameter still owes the element-nullable helper it wraps")
	require.True(t, local.ListElemPtr, "a nullable list of nullable elements owes the Ptr wrapper too")
	require.False(t, local.List, "the plain helper is not reached by *[]*LocalTime at either position")

	dur := neo4j.TemporalUseOf(prepared, "Duration", neo4j.TypeMap{})
	require.True(t, dur.List, "the NOT NULL-element control lost the plain helper")
	require.True(t, dur.ListPtr, "the NOT NULL-element control is nullable as a whole and owes the Ptr wrapper")
	require.False(t, dur.ListElem, "a []Duration parameter must not reach the element-nullable helper")
	require.False(t, dur.ListElemPtr, "likewise its wrapper")
}

// TestTimestampUsesMarksTheHelperEachBindCalls pins the gate on each helper
// in timestamp_neo4j.go. Every TIMESTAMP bind calls one (bd gqlc-m3ax), and
// each shape calls a different one, so a missing mark is a name the emitted
// package does not declare and an extra one is a helper nothing calls, which
// compiles and which `unused` over the goldens reports by name.
//
// Each row is its own Prepared because conversionUses folds every TIMESTAMP
// position into one answer: two rows in one batch would score the union and
// the assertion could not tell which parameter set which bit.
//
// The union member and the record field are the routes that do not pass
// through a top-level parameter: writeUnionEncode and the record encode body
// bind through paramBindExpr. A member is marked as a NON-nullable parameter
// whatever the position above it was, so it owes the plain helper and never
// the Ptr wrapper; a record field is marked by its own nullability.
func TestTimestampUsesMarksTheHelperEachBindCalls(t *testing.T) {
	tm := neo4j.TargetV5.Types()
	record := graph.RecordOf([]graph.RecordField{
		{Name: "at", Type: graph.TypeTimestamp, NotNull: true},
		{Name: "seen", Type: graph.TypeTimestamp},
	})
	recordText, ok := tm.Property(record)
	require.True(t, ok)
	anyRecord := graph.RecordOf([]graph.RecordField{{Name: "payload", Type: graph.TypeAnyPropertyValue}})
	anyRecordText, ok := tm.Property(anyRecord)
	require.True(t, ok)
	anyValueFlags := neo4j.CarrierUseFlags{Encode: true, EncodePtr: true, List: true, ListElem: true, AnyValue: true}
	tests := []struct {
		name  string
		param codegen.Param
		want  neo4j.CarrierUseFlags
	}{
		{
			"scalar",
			codegen.Param{GoType: "time.Time"},
			neo4j.CarrierUseFlags{Encode: true},
		},
		{
			"nullable scalar",
			codegen.Param{GoType: "time.Time", Nullable: true},
			neo4j.CarrierUseFlags{EncodePtr: true},
		},
		{
			"list",
			codegen.Param{GoType: "[]time.Time"},
			neo4j.CarrierUseFlags{Encode: true, List: true},
		},
		{
			"nullable list",
			codegen.Param{GoType: "[]time.Time", Nullable: true},
			neo4j.CarrierUseFlags{Encode: true, List: true, ListPtr: true},
		},
		{
			"nullable-element list",
			codegen.Param{GoType: "[]*time.Time"},
			neo4j.CarrierUseFlags{Encode: true, ListElem: true},
		},
		{
			"nullable list of nullable elements",
			codegen.Param{GoType: "[]*time.Time", Nullable: true},
			neo4j.CarrierUseFlags{Encode: true, ListElem: true, ListElemPtr: true},
		},
		{
			"union member",
			codegen.Param{
				GoType: codegen.UnionCarrierText, Nullable: true,
				Width: graph.UnionOf([]graph.UnionMember{{Type: graph.TypeTimestamp}, {Type: graph.TypeInt64}}),
			},
			neo4j.CarrierUseFlags{Encode: true},
		},
		{
			"union list member",
			codegen.Param{
				GoType: codegen.UnionCarrierText, Nullable: true,
				Width: graph.UnionOf([]graph.UnionMember{{Type: graph.ListOf(graph.TypeTimestamp, false)}, {Type: graph.TypeInt64}}),
			},
			neo4j.CarrierUseFlags{Encode: true, ListElem: true},
		},
		{
			"record fields",
			codegen.Param{GoType: recordText, Width: record},
			neo4j.CarrierUseFlags{Encode: true, EncodePtr: true},
		},
		// fromAnyValue, for each ANY carrier and for one in a record
		// field. Its TIMESTAMP arms call the plain, Ptr, list and
		// nullable-element list helpers, so all four are owed beside it;
		// the list Ptr wrappers are not, since no arm calls them.
		{
			"any value",
			codegen.Param{GoType: "any", Width: graph.TypeAnyPropertyValue},
			anyValueFlags,
		},
		{
			"nullable any value",
			codegen.Param{GoType: "any", Width: graph.TypeAnyPropertyValue, Nullable: true},
			anyValueFlags,
		},
		{
			"nullable any list",
			codegen.Param{GoType: "[]any", Width: graph.ListOf(graph.TypeAnyPropertyValue, false), Nullable: true},
			anyValueFlags,
		},
		{
			"record any field",
			codegen.Param{GoType: anyRecordText, Width: anyRecord},
			anyValueFlags,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.param.RawName, tt.param.Field = "p", "P"
			require.Equal(t, tt.want, neo4j.TimestampUseOf(paramsOf(tt.param), tm))
		})
	}
}

// TestTemporalUsesIgnoresNonCarrierParameters pins the other half of the
// parameter walk: leafType strips the slice, and a leaf that is not one of
// codegen.TemporalCarriers reaches no site. []string and []byte stand for it
// — both are slices, so both take the list arm and would mark a carrier if
// the arm marked unconditionally (raised while reviewing PR #2287). []any
// was the third row until bd gqlc-nvb4: an ANY carrier now marks every
// carrier on purpose (TestAnyValueMarksEveryNeutralCarrier).
//
// Asserted as an empty map rather than by looking up a name: naming a key here
// would only prove that ONE spelling was ignored, and the claim is that neither
// reaches anything.
func TestTemporalUsesIgnoresNonCarrierParameters(t *testing.T) {
	require.Empty(t, neo4j.TemporalUseNames(paramsOf(
		codegen.Param{RawName: "a", Field: "A", GoType: "[]string", Nullable: true},
		codegen.Param{RawName: "b", Field: "B", GoType: "[]byte", Nullable: false},
	), neo4j.TypeMap{}), "a non-carrier leaf reached an emission site")
}

// TestAnyValueMarksEveryNeutralCarrier pins what an ANY parameter owes the
// neutral carriers' bridge files: fromAnyValue has an arm for each carrier
// the package declares, calling its plain, Ptr, list and nullable-element
// list helpers (bd gqlc-nvb4). The walk cannot see which carriers the
// package declares, so it marks all six; a bridge file the package does
// not emit reads none of them.
func TestAnyValueMarksEveryNeutralCarrier(t *testing.T) {
	want := neo4j.CarrierUseFlags{Encode: true, EncodePtr: true, List: true, ListElem: true}
	for _, goType := range []string{"any", "[]any"} {
		prepared := paramsOf(codegen.Param{RawName: "p", Field: "P", GoType: goType})
		for _, name := range append(slices.Clone(codegen.TemporalCarriers), codegen.UUIDCarrier) {
			require.Equal(t, want, neo4j.TemporalUseOf(prepared, name, neo4j.TypeMap{}), "%s parameter, carrier %s", goType, name)
		}
	}
}

// TestAnyValueWalkNamesOnlyTheDeclaredCarriers pins the other half: an arm
// for a carrier the package does not declare names a type that does not
// exist, and the package does not compile. TIMESTAMP's arms are always
// there, since time.Time needs no declaration.
func TestAnyValueWalkNamesOnlyTheDeclaredCarriers(t *testing.T) {
	none := neo4j.RenderAnyValueWalk(nil)
	require.Contains(t, none, "\tcase time.Time:\n\t\treturn fromTimestamp(t)\n")
	for _, name := range append(slices.Clone(codegen.TemporalCarriers), codegen.UUIDCarrier) {
		require.NotContains(t, none, "case "+name+":", "no carrier is declared, so no arm may name %s", name)
	}

	uuidOnly := neo4j.RenderAnyValueWalk([]string{codegen.UUIDCarrier})
	require.Contains(t, uuidOnly, "\tcase []*UUID:\n\t\treturn fromNullableUUIDList(t)\n")
	require.NotContains(t, uuidOnly, "case Date:")
}

// TestTemporalUsesSeesACarrierHidingInsideARecord is a reproduction, and
// it fails today.
//
// temporalUses marks on the emitted Go type TEXT, through
// leafType, which strips "[]" prefixes and nothing else. A declared
// record's carrier text is an anonymous struct, so leafType hands back
// the whole struct and isNeutralCarrier says no — the DATE field inside
// it is never marked.
//
// The consequence is not a missing optimisation. renderModels emits the
// record's decode helper with a toDate call in it, and
// renderTemporalConversions is handed a use set that never asked for
// toDate, so the emitted package names a function it does not declare and
// `go build` of generated code fails with no line in the schema to point
// at. The encode direction fails the same way through fromDate and
// fromDatePtr.
//
// RECORD<ANY> is the control: its fields are undeclared, so no carrier
// can be hiding in one and nothing should be marked for it.
func TestTemporalUsesSeesACarrierHidingInsideARecord(t *testing.T) {
	// Both nullabilities, because they owe DIFFERENT helpers: the record's
	// encode body spells its fields by the parameter rules, so the NOT
	// NULL field calls fromDate and the nullable one calls fromDatePtr. A
	// record with only one of them could not tell a walk that marks the
	// right direction from one that marks whichever it happens to.
	width := graph.RecordOf([]graph.RecordField{
		{Name: "at", Type: graph.TypeDate, NotNull: true},
		{Name: "seen", Type: graph.TypeDate},
	})
	structText, ok := neo4j.TypeMap{}.Property(width)
	require.True(t, ok)
	require.Contains(t, structText, "Date", "the premise: the carrier really is inside the emitted text")

	place := []codegen.Entity{{Name: "Place", Fields: []codegen.EntityField{
		{PropName: "addr", Field: "Addr", GoType: structText, Width: width},
	}}}
	decodingPlace := []codegen.Query{{RowFields: []codegen.Row{
		{ColumnName: "p", Field: "P", GoType: "Place", Kind: codegen.ColumnNode},
	}}}

	t.Run("a record property owes the decode direction", func(t *testing.T) {
		use := neo4j.TemporalUseOf(codegen.Prepared{Entities: place, Queries: decodingPlace}, "Date", neo4j.TypeMap{})
		require.True(t, use.Decode,
			"the record's decode helper calls toDate, so the bridge file owes it")
	})

	t.Run("a record property of an entity no query decodes owes nothing", func(t *testing.T) {
		// decodePlace is not emitted (bd gqlc-m1dk), so neither is
		// anything only it calls.
		require.Empty(t, neo4j.TemporalUseNames(codegen.Prepared{Entities: place}, neo4j.TypeMap{}),
			"no query decodes Place, so nothing calls the record's decode helper or the toDate inside it")
	})

	t.Run("a record parameter owes the encode direction", func(t *testing.T) {
		use := neo4j.TemporalUseOf(codegen.Prepared{
			Queries: []codegen.Query{{ParamFields: []codegen.Param{
				{RawName: "p", Field: "P", GoType: structText, Width: width},
			}}},
		}, "Date", neo4j.TypeMap{})
		require.True(t, use.Encode, "the NOT NULL field calls fromDate, so the bridge file owes it")
		require.True(t, use.EncodePtr, "the nullable field calls fromDatePtr, which is a separate declaration")
	})

	t.Run("a LIST of records reaches its fields too", func(t *testing.T) {
		// The list level owes no temporal helper of its own — the record's
		// encode<X>List is what walks it — but each element is encoded by
		// encode<X>, which calls the field conversions by name. So a walk
		// that tested the OUTER width would see KindList, descend into
		// nothing, and emit a package naming fromDate undeclared.
		listWidth := graph.ListOf(width, false)
		listText, ok := neo4j.TypeMap{}.Property(listWidth)
		require.True(t, ok)
		use := neo4j.TemporalUseOf(codegen.Prepared{
			Queries: []codegen.Query{{ParamFields: []codegen.Param{
				{RawName: "p", Field: "P", GoType: listText, Width: listWidth},
			}}},
		}, "Date", neo4j.TypeMap{})
		require.True(t, use.Encode, "encode<X>List calls encode<X> per element, which calls fromDate")
		require.True(t, use.EncodePtr, "and fromDatePtr for the nullable field")
		require.False(t, use.List,
			"from<X>List is NOT owed: it is the record's list helper that walks the elements, not a temporal one")
	})

	t.Run("the undeclared record hides nothing", func(t *testing.T) {
		require.Empty(t, neo4j.TemporalUseNames(codegen.Prepared{
			Entities: []codegen.Entity{{Name: "Place", Fields: []codegen.EntityField{
				{PropName: "addr", Field: "Addr", GoType: "map[string]any", Width: graph.TypeAnyRecord},
			}}},
			Queries: decodingPlace,
		}, neo4j.TypeMap{}), "RECORD<ANY> declares no fields, so no carrier can be hiding in one")
	})
}
