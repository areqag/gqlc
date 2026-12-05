package codegen_test

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/queryfile"
	"github.com/chibidi-io/gqlc/internal/resolver"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// stubTypeMap is a TypeMap whose results echo their input, so a plan
// assertion pins the shape the phases commit without pinning any one
// backend's Go-type spelling. graph.TypeDecimal stands in for the
// unrepresentable arm — the phases only ever see the ok=false signal,
// never the width set behind it.
type stubTypeMap struct{}

func (stubTypeMap) Property(pt graph.PropertyType) (string, bool) {
	if pt == graph.TypeDecimal {
		return "", false
	}
	return "property:" + string(pt), true
}

// StorableProperty admits every width. The storage axis is deliberately
// total here so that the eight existing plan assertions keep measuring
// the carrier axis alone; the refusal lives in unstorablePropertyTypeMap,
// which names the width it refuses.
func (stubTypeMap) StorableProperty(graph.PropertyType) bool { return true }

func (stubTypeMap) Temporal(k resolver.Temporal) (string, bool) {
	return "temporal:" + k.String(), true
}

func (stubTypeMap) Scalar(k resolver.Scalar) string { return "scalar:" + k.String() }

// partialTemporalTypeMap refuses exactly one temporal kind and admits
// the other five. This is the shape a real backend takes: agtype has no
// temporal value, so its encodings are committed kind by kind, and the
// spike behind bd gqlc-35yu.11 found faithful ones for some kinds and
// none for a calendar duration — so a table that could only refuse the
// whole enum or admit the whole enum would have nowhere to put that
// answer. Wrapping stubTypeMap keeps the other two axes identical to
// every other plan assertion in this file.
type partialTemporalTypeMap struct {
	stubTypeMap
	refuse resolver.Temporal
}

func (m partialTemporalTypeMap) Temporal(k resolver.Temporal) (string, bool) {
	if k == m.refuse {
		return "", false
	}
	return m.stubTypeMap.Temporal(k)
}

// unstorablePropertyTypeMap refuses exactly one width on the STORAGE
// axis while stubTypeMap's carrier axis still admits it. That split is
// the point: neo4j has a faithful [][]int16 for a nested list and emits
// a working recursive decode for one as a query value, and it is the
// server that will not hold it as a stored property (ADR 0035). A stub
// that refused both axes at once could not tell the two sentinels apart.
type unstorablePropertyTypeMap struct {
	stubTypeMap
	refuse graph.PropertyType
}

func (m unstorablePropertyTypeMap) StorableProperty(pt graph.PropertyType) bool {
	return pt != m.refuse
}

// unknownVariant is a test-local ResolvedType stub satisfying the
// sealed interface by embedding a real ResolvedType (any variant) so
// isResolvedType() promotes through, but wrapping the whole in a
// distinct outer struct that matches no case in the builder's
// type-switch. Used by the mapping-table synthetic-variant row (spec
// §4.1, B6) to prove buildListElemPlan returns a sentinel on an
// unrecognised variant instead of silent success. The embedded value
// is inert — the builder never unwraps because its type-switch cases
// name concrete ResolvedType structs by name, and unknownVariant is
// not among them.
type unknownVariant struct {
	resolver.ResolvedType
}

// listPlanTestFixture builds a minimal schema for the mapping-table
// tests: one Person node (for ResolvedNode), one KNOWS edge
// (Person -[:KNOWS]-> Person, for ResolvedEdge and one edgeUnion
// candidate), and one LIKES edge (Person -[:LIKES]-> Person, second
// edgeUnion candidate). Runs Phase Z to derive the entity cache.
func listPlanTestFixture(t *testing.T) ([]codegen.Entity, map[codegen.EntityLookupKey]int) {
	t.Helper()
	person := graph.LabelSetKey("Person")
	knows := schema.EdgeKey{Source: person, KeyLabels: graph.LabelSetKey("KNOWS"), Target: person}
	likes := schema.EdgeKey{Source: person, KeyLabels: graph.LabelSetKey("LIKES"), Target: person}
	sch := schema.Schema{
		Name: "Test",
		Nodes: map[graph.LabelSetKey]schema.NodeType{
			person: {KeyLabels: person, CompleteLabels: person, Properties: map[string]schema.Property{}},
		},
		Edges: map[schema.EdgeKey]schema.EdgeType{
			knows: {EdgeKey: knows, Properties: map[string]schema.Property{}},
			likes: {EdgeKey: likes, Properties: map[string]schema.Property{}},
		},
	}
	entities, index, err := codegen.PhaseZAdmit(sch, stubTypeMap{})
	require.NoError(t, err)
	return entities, index
}

// listPlanPersonKey returns the Person node's entityLookupKey.
func listPlanPersonKey() codegen.EntityLookupKey {
	return codegen.EntityLookupKey{Kind: codegen.EntityNode, Labels: graph.LabelSetKey("Person")}
}

// listPlanKnowsKey / listPlanLikesKey mirror the two edgeUnion
// candidates.
func listPlanKnowsKey() codegen.EntityLookupKey {
	return codegen.EntityLookupKey{Kind: codegen.EntityEdge, EdgeKey: schema.EdgeKey{
		Source:    graph.LabelSetKey("Person"),
		KeyLabels: graph.LabelSetKey("KNOWS"),
		Target:    graph.LabelSetKey("Person"),
	}}
}

func listPlanLikesKey() codegen.EntityLookupKey {
	return codegen.EntityLookupKey{Kind: codegen.EntityEdge, EdgeKey: schema.EdgeKey{
		Source:    graph.LabelSetKey("Person"),
		KeyLabels: graph.LabelSetKey("LIKES"),
		Target:    graph.LabelSetKey("Person"),
	}}
}

// TestPhaseBCommitsListElemPlan is the mapping-table unit test the
// deepening acceptance criteria call for (spec §4.1, gqlc-ls8.3). 18
// positive rows exercise every arm of the ResolvedType sum: 1 property,
// 6 temporal kinds, 6 scalar kinds (with ScalarNull splitting off to
// ColumnScalarNull), 1 Unknown, 1 Node, 1 Edge, 1 EdgeUnion, 1
// nested-list. 2 negative rows exercise the failure fence: an
// unrepresentable width routing through ErrUnrepresentableWidth, plus a
// synthetic malformed-variant row asserting a foreign ResolvedType
// returns ErrOutOfC6Scope rather than silent success.
func TestPhaseBCommitsListElemPlan(t *testing.T) {
	entities, index := listPlanTestFixture(t)
	knowsKey := schema.EdgeKey{
		Source:    graph.LabelSetKey("Person"),
		KeyLabels: graph.LabelSetKey("KNOWS"),
		Target:    graph.LabelSetKey("Person"),
	}
	likesKey := schema.EdgeKey{
		Source:    graph.LabelSetKey("Person"),
		KeyLabels: graph.LabelSetKey("LIKES"),
		Target:    graph.LabelSetKey("Person"),
	}
	personName := entities[index[listPlanPersonKey()]].Name
	knowsName := entities[index[listPlanKnowsKey()]].Name
	_ = entities[index[listPlanLikesKey()]].Name // fixture presence check; EdgeUnion arm asserts only against the interface name

	tm := stubTypeMap{}

	type wantPlan struct {
		Kind       codegen.ColumnKind
		GoType     string
		EntityName string
		UnionIdx   int
		NestedKind codegen.ColumnKind // zero if Nested nil expected
		NestedGoTy string
	}

	temporalRows := []struct {
		name string
		k    resolver.Temporal
	}{
		{"temporal date", resolver.TemporalDate},
		{"temporal time", resolver.TemporalTime},
		{"temporal localtime", resolver.TemporalLocalTime},
		{"temporal datetime", resolver.TemporalDateTime},
		{"temporal localdatetime", resolver.TemporalLocalDateTime},
		{"temporal duration", resolver.TemporalDuration},
	}

	// 6 scalar kinds. ScalarNull splits to ColumnScalarNull, whose Go
	// type is the phase's own `any` rather than the table's answer.
	scalarRows := []struct {
		name string
		k    resolver.Scalar
		gt   string
		kind codegen.ColumnKind
	}{
		{"scalar bool", resolver.ScalarBool, tm.Scalar(resolver.ScalarBool), codegen.ColumnScalar},
		{"scalar int", resolver.ScalarInt, tm.Scalar(resolver.ScalarInt), codegen.ColumnScalar},
		{"scalar float", resolver.ScalarFloat, tm.Scalar(resolver.ScalarFloat), codegen.ColumnScalar},
		{"scalar string", resolver.ScalarString, tm.Scalar(resolver.ScalarString), codegen.ColumnScalar},
		{"scalar null", resolver.ScalarNull, "any", codegen.ColumnScalarNull},
		{"scalar map", resolver.ScalarMap, tm.Scalar(resolver.ScalarMap), codegen.ColumnScalar},
	}

	type positiveRow struct {
		name string
		in   resolver.ResolvedType
		want wantPlan
	}
	positive := []positiveRow{{
		name: "property",
		in:   resolver.ResolvedProperty{Type: graph.TypeInt32},
		want: wantPlan{Kind: codegen.ColumnProperty, GoType: "property:INT32"},
	}}
	for _, r := range temporalRows {
		goType, ok := tm.Temporal(r.k)
		require.True(t, ok, "the stub table carries every temporal kind")
		positive = append(positive, positiveRow{
			name: r.name,
			in:   resolver.ResolvedTemporal{Kind: r.k},
			want: wantPlan{Kind: codegen.ColumnTemporal, GoType: goType},
		})
	}
	for _, r := range scalarRows {
		positive = append(positive, positiveRow{
			name: r.name,
			in:   resolver.ResolvedScalar{Kind: r.k},
			want: wantPlan{Kind: r.kind, GoType: r.gt},
		})
	}
	positive = append(positive,
		positiveRow{
			name: "unknown", in: resolver.ResolvedUnknown{},
			want: wantPlan{Kind: codegen.ColumnAny, GoType: "any"},
		},
		positiveRow{
			name: "node", in: resolver.ResolvedNode{Labels: graph.LabelSetKey("Person")},
			want: wantPlan{Kind: codegen.ColumnNode, GoType: personName, EntityName: personName},
		},
		positiveRow{
			name: "edge", in: resolver.ResolvedEdge{EdgeKey: knowsKey},
			want: wantPlan{Kind: codegen.ColumnEdge, GoType: knowsName, EntityName: knowsName},
		},
		positiveRow{
			name: "edgeUnion", in: resolver.ResolvedEdgeUnion{EdgeKeys: []schema.EdgeKey{knowsKey, likesKey}},
			want: wantPlan{Kind: codegen.ColumnEdgeUnion, GoType: "PathActionsUnion", UnionIdx: 42},
		},
		positiveRow{
			name: "nested list of scalar",
			in:   resolver.ResolvedList{Element: resolver.ResolvedList{Element: resolver.ResolvedScalar{Kind: resolver.ScalarInt}}},
			want: wantPlan{
				Kind:       codegen.ColumnList,
				GoType:     "[][]" + tm.Scalar(resolver.ScalarInt),
				NestedKind: codegen.ColumnList,
				NestedGoTy: "[]" + tm.Scalar(resolver.ScalarInt),
			},
		},
	)

	require.Len(t, positive, 18, "positive table should cover every ResolvedType arm (§4.1)")

	for _, tt := range positive {
		t.Run("positive/"+tt.name, func(t *testing.T) {
			plan, err := codegen.BuildListElemPlan(tt.in, entities, index, tm, tt.want.UnionIdx, tt.want.GoType)
			require.NoError(t, err)
			require.NotNil(t, plan)
			require.Equal(t, tt.want.Kind, plan.Kind, "Kind")
			require.Equal(t, tt.want.GoType, plan.GoType, "GoType")
			require.Equal(t, tt.want.EntityName, plan.EntityName, "EntityName")
			if tt.want.Kind == codegen.ColumnEdgeUnion {
				require.Equal(t, tt.want.UnionIdx, plan.UnionIdx, "UnionIdx")
			}
			if tt.want.NestedKind != 0 || tt.want.NestedGoTy != "" {
				require.NotNil(t, plan.Nested, "Nested must be non-nil for a list arm")
				require.Equal(t, tt.want.NestedKind, plan.Nested.Kind, "Nested.Kind")
				require.Equal(t, tt.want.NestedGoTy, plan.Nested.GoType, "Nested.GoType")
			}
		})
	}

	t.Run("negative/unrepresentable_width", func(t *testing.T) {
		_, err := codegen.BuildListElemPlan(resolver.ResolvedProperty{Type: graph.TypeDecimal}, entities, index, tm, -1, "")
		require.ErrorIs(t, err, codegen.ErrUnrepresentableWidth)
	})

	t.Run("negative/synthetic_malformed_variant", func(t *testing.T) {
		// Wrap ResolvedUnknown so String() promotes through cleanly;
		// the builder's type-switch cases each match a concrete
		// ResolvedType struct by name, so the outer unknownVariant
		// matches none and falls to the default arm.
		_, err := codegen.BuildListElemPlan(unknownVariant{ResolvedType: resolver.ResolvedUnknown{}}, entities, index, tm, -1, "")
		require.ErrorIs(t, err, codegen.ErrOutOfC6Scope)
	})
}

// TestPreparedListElemMapsToColumnKind asserts every kind value the
// plan-builder can assign is one of the nine known ColumnKind values
// (spec §4.1 companion test). Explicit enumeration: if a tenth
// ColumnKind arrives without extending the plan-builder, this test
// fails.
func TestPreparedListElemMapsToColumnKind(t *testing.T) {
	// The nine ColumnKind values the plan-builder may assign to
	// ListElem.Kind (spec §1.3, §3). ColumnEdgeUnion,
	// ColumnScalarNull, ColumnAny are the arms whose emission-side
	// dispatch is single-value; every other arm shares its top-level
	// meaning.
	allowed := map[codegen.ColumnKind]string{
		codegen.ColumnProperty:   "ColumnProperty",
		codegen.ColumnNode:       "ColumnNode",
		codegen.ColumnEdge:       "ColumnEdge",
		codegen.ColumnTemporal:   "ColumnTemporal",
		codegen.ColumnScalar:     "ColumnScalar",
		codegen.ColumnScalarNull: "ColumnScalarNull",
		codegen.ColumnList:       "ColumnList",
		codegen.ColumnAny:        "ColumnAny",
		codegen.ColumnEdgeUnion:  "ColumnEdgeUnion",
	}
	require.Len(t, allowed, 9)

	// Sample every arm through the builder and check membership.
	entities, index := listPlanTestFixture(t)
	knowsKey := schema.EdgeKey{
		Source:    graph.LabelSetKey("Person"),
		KeyLabels: graph.LabelSetKey("KNOWS"),
		Target:    graph.LabelSetKey("Person"),
	}
	likesKey := schema.EdgeKey{
		Source:    graph.LabelSetKey("Person"),
		KeyLabels: graph.LabelSetKey("LIKES"),
		Target:    graph.LabelSetKey("Person"),
	}
	samples := []resolver.ResolvedType{
		resolver.ResolvedProperty{Type: graph.TypeString},
		resolver.ResolvedNode{Labels: graph.LabelSetKey("Person")},
		resolver.ResolvedEdge{EdgeKey: knowsKey},
		resolver.ResolvedTemporal{Kind: resolver.TemporalDate},
		resolver.ResolvedScalar{Kind: resolver.ScalarInt},
		resolver.ResolvedScalar{Kind: resolver.ScalarNull},
		resolver.ResolvedList{Element: resolver.ResolvedScalar{Kind: resolver.ScalarInt}},
		resolver.ResolvedUnknown{},
		resolver.ResolvedEdgeUnion{EdgeKeys: []schema.EdgeKey{knowsKey, likesKey}},
	}
	seen := map[codegen.ColumnKind]struct{}{}
	for _, s := range samples {
		plan, err := codegen.BuildListElemPlan(s, entities, index, stubTypeMap{}, 0, "PathActionsUnion")
		require.NoError(t, err)
		require.NotNil(t, plan)
		_, ok := allowed[plan.Kind]
		require.True(t, ok, "plan.Kind %d not in allowed set", plan.Kind)
		seen[plan.Kind] = struct{}{}
	}
	require.Len(t, seen, 9, "every ColumnKind value should be reachable via buildListElemPlan; missing arms indicate a plan-builder gap")
}

// TestPhaseBDeriveCommitsRowKinds is the top-level half of the
// mapping-table pair, and the guard the gqlc-69cox ruling asked for.
//
// prepare.go dispatches over the sealed resolver.ResolvedType sum at two
// sites that produce row plans: buildListElemPlan, pinned per-arm by
// TestPhaseBCommitsListElemPlan above, and Phase B's column-assignment
// switch in appendRowField, which until this test had no equivalent.
// Neither site is guarded at build time — Go does not require a switch to
// be exhaustive and golangci-lint's `exhaustive` cannot read a type
// switch at all (its `check` setting rejects `typeswitch`), so a deleted
// arm builds clean and lints green. What caught one was the corpus: every
// arm happens to be executed by some fixture today, and a deleted arm
// routes its executions into the //gqlc:unreachable default, which
// reddens whatever was covering it.
//
// "Happens to" is the whole reason this test exists. Nothing pinned that
// coverage per arm, so a fixture cleanup could orphan one arm with every
// gate still green — the test-time guard for that arm would evaporate
// silently. One row per arm here is what makes the loss loud instead.
//
// This asserts the dispatch fact (Row.Kind) and the carrier text only
// where the text is the arm's point: the entity struct name for the two
// entity arms, the synthesised interface name for edgeUnion, and the two
// arms that both answer ColumnAny, where GoType is the only thing that
// says which of them ran. Pinning an exact GoType on every arm would red
// on refactors that changed nothing this test is about.
//
// Width is asserted on every row rather than the property ones alone,
// because its rule is a cross-arm one (§6): an arm that resolved no
// property type must leave it zero rather than fill it with a plausible
// spelling. Same for EdgeUnions, held at zero on nine rows so that the
// synthesis is pinned to the arm that owns it.
//
// No synthetic foreign-variant negative row is added here, deliberately.
// The Phase B default is tagged //gqlc:unreachable column-type-invariant
// and errors_test.go's reachability fence holds tagged branches
// unexecuted, so driving it would red that fence. Phase A's arm-complete
// admission switch is what refuses a foreign variant reaching prepare,
// and TestPhaseBCommitsListElemPlan's synthetic-variant row already
// covers the one reachable fallthrough of the pair.
func TestPhaseBDeriveCommitsRowKinds(t *testing.T) {
	entities, index := listPlanTestFixture(t)
	knowsKey := schema.EdgeKey{
		Source:    graph.LabelSetKey("Person"),
		KeyLabels: graph.LabelSetKey("KNOWS"),
		Target:    graph.LabelSetKey("Person"),
	}
	likesKey := schema.EdgeKey{
		Source:    graph.LabelSetKey("Person"),
		KeyLabels: graph.LabelSetKey("LIKES"),
		Target:    graph.LabelSetKey("Person"),
	}
	personName := entities[index[listPlanPersonKey()]].Name
	knowsName := entities[index[listPlanKnowsKey()]].Name
	tm := stubTypeMap{}

	listWidth := graph.ListOf(graph.TypeInt32, true)

	type armRow struct {
		name       string
		variant    string // held to the row's own input by %T below
		in         resolver.ResolvedType
		kind       codegen.ColumnKind
		goType     string // asserted only where non-empty
		width      graph.PropertyType
		listElem   bool
		edgeUnions int
	}

	rows := []armRow{{
		name:    "property_scalar_width",
		variant: "resolver.ResolvedProperty",
		in:      resolver.ResolvedProperty{Type: graph.TypeInt32},
		kind:    codegen.ColumnProperty,
		width:   graph.TypeInt32,
	}, {
		// The §4.7 split inside the Property arm: a schema list
		// property commits a ColumnList with an element plan, not a
		// whole-slice ColumnProperty carrier.
		name:     "property_list_width",
		variant:  "resolver.ResolvedProperty",
		in:       resolver.ResolvedProperty{Type: listWidth},
		kind:     codegen.ColumnList,
		width:    listWidth,
		listElem: true,
	}, {
		name:    "node",
		variant: "resolver.ResolvedNode",
		in:      resolver.ResolvedNode{Labels: graph.LabelSetKey("Person")},
		kind:    codegen.ColumnNode,
		goType:  personName,
	}, {
		name:    "edge",
		variant: "resolver.ResolvedEdge",
		in:      resolver.ResolvedEdge{EdgeKey: knowsKey},
		kind:    codegen.ColumnEdge,
		goType:  knowsName,
	}, {
		name:    "temporal",
		variant: "resolver.ResolvedTemporal",
		in:      resolver.ResolvedTemporal{Kind: resolver.TemporalDate},
		kind:    codegen.ColumnTemporal,
	}, {
		name:    "scalar",
		variant: "resolver.ResolvedScalar",
		in:      resolver.ResolvedScalar{Kind: resolver.ScalarInt},
		kind:    codegen.ColumnScalar,
	}, {
		// §5.5: at the TOP level a null scalar shares ColumnAny's
		// untyped lane. Deliberately not ColumnScalarNull — that
		// split is list-element-only (§1.3). The GoType is asserted
		// because it is the only thing distinguishing this arm from
		// the unknown row below, which answers the same Kind.
		name:    "scalar_null",
		variant: "resolver.ResolvedScalar",
		in:      resolver.ResolvedScalar{Kind: resolver.ScalarNull},
		kind:    codegen.ColumnAny,
		goType:  "scalar:null",
	}, {
		name:    "unknown",
		variant: "resolver.ResolvedUnknown",
		in:      resolver.ResolvedUnknown{},
		kind:    codegen.ColumnAny,
		goType:  "any",
	}, {
		name:       "edgeUnion",
		variant:    "resolver.ResolvedEdgeUnion",
		in:         resolver.ResolvedEdgeUnion{EdgeKeys: []schema.EdgeKey{knowsKey, likesKey}},
		kind:       codegen.ColumnEdgeUnion,
		edgeUnions: 1,
	}, {
		name:     "list",
		variant:  "resolver.ResolvedList",
		in:       resolver.ResolvedList{Element: resolver.ResolvedScalar{Kind: resolver.ScalarInt}},
		kind:     codegen.ColumnList,
		listElem: true,
	}}

	// The arm set the table claims to cover. This is what makes a
	// deleted row loud: rows outnumber arms — ResolvedProperty and
	// ResolvedScalar each split into two — so a count of rows cannot
	// tell a dropped arm from a dropped split, and the set can.
	//
	// Each row declares its own variant and is held to it by %T, so
	// relabelling a row to fill a gap it does not exercise reddens
	// rather than passing.
	//
	// This is not a second copy of the sum's size. Whether
	// internal/resolver still declares exactly these eight is owned by
	// TestResolvedTypeSumIsNotClosed/declared_variants, which walks that
	// package's isResolvedType declarations; a ninth variant reddens
	// there, and nothing in this package demands a row for it here.
	wantArms := []string{
		"resolver.ResolvedEdge",
		"resolver.ResolvedEdgeUnion",
		"resolver.ResolvedList",
		"resolver.ResolvedNode",
		"resolver.ResolvedProperty",
		"resolver.ResolvedScalar",
		"resolver.ResolvedTemporal",
		"resolver.ResolvedUnknown",
	}
	covered := make(map[string]struct{}, len(wantArms))
	for _, tt := range rows {
		require.Equal(t, tt.variant, fmt.Sprintf("%T", tt.in),
			"row %q declares an arm it does not exercise", tt.name)
		covered[tt.variant] = struct{}{}
	}
	require.Equal(t, wantArms, slices.Sorted(maps.Keys(covered)),
		"every arm of Phase B's column-assignment switch needs a row here; an arm with none is guarded by corpus coverage alone (gqlc-69cox)")

	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			q := codegen.NamedQuery{
				Name:        "Fetch",
				Cardinality: queryfile.CardinalityMany,
				SourceText:  "MATCH (n) RETURN x AS c",
				Validated: resolver.ValidatedQuery{
					Statement: resolver.StatementRead,
					Columns:   []resolver.Column{{Name: "c", Type: tt.in}},
				},
			}

			out, err := codegen.PhaseBDerive([]codegen.NamedQuery{q}, entities, index, tm)
			require.NoError(t, err)
			require.Len(t, out, 1)
			require.Len(t, out[0].RowFields, 1)
			got := out[0].RowFields[0]

			require.Equal(t, tt.kind, got.Kind, "committed decode arm")
			if tt.goType != "" {
				require.Equal(t, tt.goType, got.GoType, "carrier text")
			}
			require.NotEmpty(t, got.GoType, "every arm commits a carrier text")
			require.Equal(t, tt.width, got.Width,
				"Width is set by the property arms alone; an arm that resolved no property type leaves it zero (§6)")

			if tt.listElem {
				require.NotNil(t, got.ListElem, "a ColumnList row carries its element decode plan (§1.3)")
			} else {
				require.Nil(t, got.ListElem, "ListElem is non-nil only for ColumnList")
			}

			require.Len(t, out[0].EdgeUnions, tt.edgeUnions, "synthesised edgeUnion entries")
			if tt.edgeUnions > 0 {
				require.Equal(t, got.GoType, out[0].EdgeUnions[0].InterfaceName,
					"the edgeUnion row's carrier IS the synthesised interface name")
				require.Equal(t, q.Name+got.Field, out[0].EdgeUnions[0].InterfaceName,
					"§4.10 spells the interface <QueryName><RowFieldName>")
				require.Equal(t, []schema.EdgeKey{knowsKey, likesKey}, got.EdgeKeys,
					"the candidate keys reach the row in resolver-canonical order")
			}
		})
	}
}

// TestPhaseBCommitsIsWrite asserts that phaseBDerive commits the
// StatementWrite axis as a Query.IsWrite bool (spec §1.2). Real
// two-value semantic axis, boolean is the honest type.
func TestPhaseBCommitsIsWrite(t *testing.T) {
	tests := []struct {
		name      string
		statement resolver.StatementKind
		want      bool
	}{
		{"read is not write", resolver.StatementRead, false},
		{"write is write", resolver.StatementWrite, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := codegen.NamedQuery{
				Name:        "Q",
				Cardinality: queryfile.CardinalityExec,
				SourceText:  "MATCH (n) DELETE n",
				Validated: resolver.ValidatedQuery{
					Statement: tt.statement,
				},
			}
			out, err := codegen.PhaseBDerive([]codegen.NamedQuery{q}, nil, nil, stubTypeMap{})
			require.NoError(t, err)
			require.Len(t, out, 1)
			require.Equal(t, tt.want, out[0].IsWrite)
		})
	}
}

// sharedEdgeLabelFixture is a schema whose LikesFwd and LikesRev edge
// types carry one label across two endpoint pairs, alongside a Wrote
// under a label of its own. It returns the keys as (fwd, wrote, rev),
// so a caller passing them straight through gets the two label-sharing
// candidates separated by one that shares with neither.
//
// The explicit Names are load-bearing: Phase Z's Rule 4 refuses an
// unnamed edge type whose label is shared across endpoint pairs, so
// without them nothing here reaches per-column admission.
func sharedEdgeLabelFixture() (schema.Schema, schema.EdgeKey, schema.EdgeKey, schema.EdgeKey) {
	person := graph.LabelSetKey("Person")
	post := graph.LabelSetKey("Post")
	likes := graph.LabelSetKey("LIKES")
	fwd := schema.EdgeKey{Source: person, KeyLabels: likes, Target: post}
	rev := schema.EdgeKey{Source: post, KeyLabels: likes, Target: person}
	wrote := schema.EdgeKey{Source: person, KeyLabels: graph.LabelSetKey("WROTE"), Target: post}
	sch := schema.Schema{
		Name: "Test",
		Nodes: map[graph.LabelSetKey]schema.NodeType{
			person: {KeyLabels: person, CompleteLabels: person, Properties: map[string]schema.Property{}},
			post:   {KeyLabels: post, CompleteLabels: post, Properties: map[string]schema.Property{}},
		},
		Edges: map[schema.EdgeKey]schema.EdgeType{
			fwd:   {EdgeKey: fwd, Name: "LikesFwd", Properties: map[string]schema.Property{}},
			rev:   {EdgeKey: rev, Name: "LikesRev", Properties: map[string]schema.Property{}},
			wrote: {EdgeKey: wrote, Name: "Wrote", Properties: map[string]schema.Property{}},
		},
	}
	return sch, fwd, wrote, rev
}

// TestEdgeUnionCandidatesMustCarryDistinctLabels pins the refusal of an
// edge union two of whose candidates carry one label, at both fail-sites
// and in the words the caller reads. The last row is what holds the gate
// on the column rather than on the schema: one schema serves all three,
// and a candidate set the label tells apart still generates.
func TestEdgeUnionCandidatesMustCarryDistinctLabels(t *testing.T) {
	sch, fwd, wrote, rev := sharedEdgeLabelFixture()

	tests := []struct {
		name    string
		column  resolver.ResolvedType
		wantErr string
	}{
		{
			name:   "column projects two candidates under one label",
			column: resolver.ResolvedEdgeUnion{EdgeKeys: []schema.EdgeKey{fwd, wrote, rev}},
			wantErr: `unrepresentable edge union: query "GetAction" column 0 "r" candidates LikesFwd and LikesRev ` +
				`both carry edge label "LIKES" — an edge value carries its label and its properties, not its ` +
				`endpoint types, so nothing in it tells the two apart; constrain the pattern's endpoints or ` +
				`direction so that at most one candidate carries the label`,
		},
		{
			name:   "list element projects two candidates under one label",
			column: resolver.ResolvedList{Element: resolver.ResolvedEdgeUnion{EdgeKeys: []schema.EdgeKey{fwd, wrote, rev}}},
			wantErr: `query "GetAction" column 0 "r": unrepresentable edge union: list element candidates ` +
				`LikesFwd and LikesRev both carry edge label "LIKES" — an edge value carries its label and its ` +
				`properties, not its endpoint types, so nothing in it tells the two apart; constrain the ` +
				`pattern's endpoints or direction so that at most one candidate carries the label`,
		},
		{
			name:   "candidates under distinct labels are admitted",
			column: resolver.ResolvedEdgeUnion{EdgeKeys: []schema.EdgeKey{fwd, wrote}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := codegen.Input{
				Schema: sch,
				Queries: []codegen.NamedQuery{{
					Name:        "GetAction",
					Cardinality: queryfile.CardinalityOne,
					SourceText:  "MATCH (x:Person)-[r:LIKES|WROTE]-(y:Post) RETURN r",
					Validated:   resolver.ValidatedQuery{Columns: []resolver.Column{{Name: "r", Type: tt.column}}},
				}},
			}
			_, err := codegen.Prepare(in, stubTypeMap{}, "")
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, codegen.ErrUnrepresentableEdgeUnion)
			require.EqualError(t, err, tt.wantErr)
		})
	}
}

// TestListColumnCarriesItsOwnNullability pins the list column's binding
// optionality onto the Row the render layer reads. A var-length edge
// binding under OPTIONAL MATCH is null as a whole when the pattern does
// not match, and the decode path branches on Row.Nullable alone: drop the
// bit here and the emitted body refuses the very null the query asked
// for. The mandatory rows are the control — the same column with the bit
// clear must stay non-nullable.
func TestListColumnCarriesItsOwnNullability(t *testing.T) {
	sch, fwd, wrote, _ := sharedEdgeLabelFixture()

	tests := []struct {
		name   string
		column resolver.ResolvedType
		want   bool
	}{
		{
			name:   "optional list of edge",
			column: resolver.ResolvedList{Element: resolver.ResolvedEdge{EdgeKey: fwd}, Nullable: true},
			want:   true,
		},
		{
			name:   "mandatory list of edge",
			column: resolver.ResolvedList{Element: resolver.ResolvedEdge{EdgeKey: fwd}},
			want:   false,
		},
		{
			name:   "optional list of edge union",
			column: resolver.ResolvedList{Element: resolver.ResolvedEdgeUnion{EdgeKeys: []schema.EdgeKey{fwd, wrote}}, Nullable: true},
			want:   true,
		},
		{
			name:   "mandatory list of edge union",
			column: resolver.ResolvedList{Element: resolver.ResolvedEdgeUnion{EdgeKeys: []schema.EdgeKey{fwd, wrote}}},
			want:   false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := codegen.Input{
				Schema: sch,
				Queries: []codegen.NamedQuery{{
					Name:        "GetAction",
					Cardinality: queryfile.CardinalityOne,
					SourceText:  "MATCH (x:Person) OPTIONAL MATCH (x)-[r:LIKES*1..3]->(y:Post) RETURN r",
					Validated:   resolver.ValidatedQuery{Columns: []resolver.Column{{Name: "r", Type: tt.column}}},
				}},
			}
			prepared, err := codegen.Prepare(in, stubTypeMap{}, "")
			require.NoError(t, err)
			require.Len(t, prepared.Queries, 1)
			require.Len(t, prepared.Queries[0].RowFields, 1)
			require.Equal(t, codegen.ColumnList, prepared.Queries[0].RowFields[0].Kind)
			require.Equal(t, tt.want, prepared.Queries[0].RowFields[0].Nullable, "Row.Nullable")
		})
	}
}

// TestEdgeUnionInterfaceNamesMustNotCoincideAcrossQueries pins source 6
// of the identifier sweep in the words the caller reads. The interface
// name derives from author text on both halves — the query's method name
// and the column's row field — so two queries whose mangles meet emit one
// package-level name twice, and the refusal is what closes the scope.
//
// The pair here is a boundary shift: Get + "userName" and GetUser +
// "name" both mangle to GetUserName. What makes the message worth pinning
// is that neither query is at fault alone, so a message naming one of
// them leaves the reader without the rename to make.
func TestEdgeUnionInterfaceNamesMustNotCoincideAcrossQueries(t *testing.T) {
	sch, fwd, wrote, _ := sharedEdgeLabelFixture()
	column := resolver.ResolvedEdgeUnion{EdgeKeys: []schema.EdgeKey{fwd, wrote}}

	in := codegen.Input{
		Schema: sch,
		Queries: []codegen.NamedQuery{
			{
				Name:        "Get",
				Cardinality: queryfile.CardinalityOne,
				SourceText:  "MATCH (x:Person)-[r:LIKES|WROTE]-(y:Post) RETURN r AS userName",
				Validated:   resolver.ValidatedQuery{Columns: []resolver.Column{{Name: "userName", Type: column}}},
			},
			{
				Name:        "GetUser",
				Cardinality: queryfile.CardinalityOne,
				SourceText:  "MATCH (x:Person)-[r:LIKES|WROTE]-(y:Post) RETURN r AS name",
				Validated:   resolver.ValidatedQuery{Columns: []resolver.Column{{Name: "name", Type: column}}},
			},
		},
	}

	_, err := codegen.Prepare(in, stubTypeMap{}, "")
	require.ErrorIs(t, err, codegen.ErrIdentifierCollision)
	// One ordered substring, not two independent ones: source 6 inserts
	// in Input.Queries order, so which query lands on the message's
	// "first" side is part of the contract. Two unordered contains would
	// read the same either way round.
	require.ErrorContains(t, err,
		`emitted by both edgeUnion interface "GetUserName" for query "Get" column 0 "userName" `+
			`and edgeUnion interface "GetUserName" for query "GetUser" column 0 "name"`)
}

// TestTemporalKindRefusalReachesTheCaller pins the contract the ok=false
// half of the temporal row exists for, at both fail-sites and in the
// words the caller reads. Without it the phase has no way to be told
// "no carrier" and carries the table's answer onto the prepared surface
// whatever it is, so a backend with nothing to say emits a column no
// decoder can fill, at no error.
//
// The admitted rows are the load-bearing half: the type map refuses one
// kind and every other kind still generates, which is what a backend
// committing its encodings one at a time needs (bd gqlc-35yu.11 —
// faithful encodings for some kinds, none for a calendar duration). A
// design refusing the enum whole would pass the first two rows and fail
// these.
func TestTemporalKindRefusalReachesTheCaller(t *testing.T) {
	refused := resolver.TemporalDuration

	tests := []struct {
		name    string
		column  resolver.ResolvedType
		wantErr string
	}{
		{
			name:    "column projects a kind with no carrier",
			column:  resolver.ResolvedTemporal{Kind: refused},
			wantErr: `unrepresentable temporal kind: query "GetWhen" column 0 "t" projects temporal(duration)`,
		},
		{
			name:   "list element projects a kind with no carrier",
			column: resolver.ResolvedList{Element: resolver.ResolvedTemporal{Kind: refused}},
			wantErr: `query "GetWhen" column 0 "t": unrepresentable temporal kind: ` +
				`list element projects temporal(duration)`,
		},
		{
			name:   "nested list element projects a kind with no carrier",
			column: resolver.ResolvedList{Element: resolver.ResolvedList{Element: resolver.ResolvedTemporal{Kind: refused}}},
			wantErr: `query "GetWhen" column 0 "t": unrepresentable temporal kind: ` +
				`list element projects temporal(duration)`,
		},
	}
	for _, k := range []resolver.Temporal{
		resolver.TemporalDate,
		resolver.TemporalTime,
		resolver.TemporalLocalTime,
		resolver.TemporalDateTime,
		resolver.TemporalLocalDateTime,
	} {
		tests = append(tests,
			struct {
				name    string
				column  resolver.ResolvedType
				wantErr string
			}{
				name:   "column projects " + k.String() + ", which has a carrier",
				column: resolver.ResolvedTemporal{Kind: k},
			},
			struct {
				name    string
				column  resolver.ResolvedType
				wantErr string
			}{
				name:   "list element projects " + k.String() + ", which has a carrier",
				column: resolver.ResolvedList{Element: resolver.ResolvedTemporal{Kind: k}},
			},
		)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := codegen.Input{
				Schema: schema.Schema{Name: "Test"},
				Queries: []codegen.NamedQuery{{
					Name:        "GetWhen",
					Cardinality: queryfile.CardinalityOne,
					SourceText:  "MATCH (n) RETURN duration({days: 1}) AS t",
					Validated:   resolver.ValidatedQuery{Columns: []resolver.Column{{Name: "t", Type: tt.column}}},
				}},
			}
			tm := partialTemporalTypeMap{refuse: refused}
			prepared, err := codegen.Prepare(in, tm, "")
			if tt.wantErr == "" {
				require.NoError(t, err)
				require.NotEmpty(t, prepared.Queries[0].RowFields[0].GoType)
				return
			}
			require.ErrorIs(t, err, codegen.ErrUnrepresentableTemporal)
			require.EqualError(t, err, tt.wantErr)
		})
	}
}

// TestStorageRefusalReachesTheCallerAsItsOwnSentinel holds the storage
// axis apart from the carrier axis at the one place both are asked.
//
// Every row runs the SAME width, LIST<LIST<INT16>>, and varies only the
// typeMap and the position the width occupies. That is what makes the
// axes separable: a suite that refused a width no carrier admits would
// not be able to say which question answered.
//
// The admits row is not decoration. Without it the refused row is
// satisfied by a pipeline that refuses a nested list outright, which is
// the over-refusal the design forbids — neo4j has a faithful [][]int16
// and decodes one arriving as a query value.
func TestStorageRefusalReachesTheCallerAsItsOwnSentinel(t *testing.T) {
	nested := graph.ListOf(graph.ListOf(graph.TypeInt16, true), true)
	person := graph.LabelSetKey("Person")
	schemaWith := func(pt graph.PropertyType) schema.Schema {
		return schema.Schema{
			Name: "Test",
			Nodes: map[graph.LabelSetKey]schema.NodeType{
				person: {KeyLabels: person, CompleteLabels: person, Properties: map[string]schema.Property{
					"matrix": {Name: "matrix", Type: pt},
				}},
			},
		}
	}

	t.Run("a stored property the store will not hold", func(t *testing.T) {
		_, _, err := codegen.PhaseZAdmit(schemaWith(nested), unstorablePropertyTypeMap{refuse: nested})
		require.ErrorIs(t, err, codegen.ErrUnstorableProperty)
		require.NotErrorIs(t, err, codegen.ErrUnrepresentableWidth,
			"the carrier admits this width; reporting the carrier sentinel would send the caller to a Go-type gap that is not there")
		require.EqualError(t, err,
			`unstorable property width: entity "Person" property "matrix" has `+string(nested))
	})

	t.Run("the same width where the store holds it", func(t *testing.T) {
		_, _, err := codegen.PhaseZAdmit(schemaWith(nested), stubTypeMap{})
		require.NoError(t, err,
			"nothing else in the pipeline refuses this width, so the row above measured the storage answer and not the width")
	})

	t.Run("the carrier question is asked first", func(t *testing.T) {
		// Refused on BOTH axes. prepareEntityFields asks the carrier
		// first, so the caller is told the narrower thing: a backend
		// with no Go type for a width cannot store it either, and
		// reporting the storage gap would hide that there is no
		// carrier to fall back to.
		_, _, err := codegen.PhaseZAdmit(schemaWith(graph.TypeDecimal), unstorablePropertyTypeMap{refuse: graph.TypeDecimal})
		require.ErrorIs(t, err, codegen.ErrUnrepresentableWidth)
		require.NotErrorIs(t, err, codegen.ErrUnstorableProperty)
	})

	// The storage rule is about what the store keeps, and neither a
	// column nor a parameter keeps anything. These two rows are what
	// would go red if the sweep were folded in beside the column and
	// parameter checks rather than beside the entity ones.
	//
	// Both carry the width as a ResolvedProperty, which is the only
	// column and parameter shape holding a graph.PropertyType and so the
	// only one a storage sweep could be asked about. Measured: written
	// instead as a ResolvedList over a ResolvedScalar — the shape the
	// query text below actually resolves to — the column row passed
	// against a prepare.go that DID ask the question in the column
	// sweep, because that shape reaches no PropertyType to ask about.
	for _, tt := range []struct {
		name    string
		queries []codegen.NamedQuery
	}{
		{"a query column of the same width is not asked", []codegen.NamedQuery{{
			Name:        "Nested",
			Cardinality: queryfile.CardinalityOne,
			SourceText:  "RETURN [[1]] AS xss",
			Validated: resolver.ValidatedQuery{Columns: []resolver.Column{{
				Name: "xss",
				Type: resolver.ResolvedProperty{Type: nested},
			}}},
		}}},
		{"a query parameter of the same width is not asked", []codegen.NamedQuery{{
			Name:        "Nested",
			Cardinality: queryfile.CardinalityOne,
			SourceText:  "MATCH (p:Person) WHERE p.matrix = $xss RETURN p.matrix AS xss",
			Validated: resolver.ValidatedQuery{
				Columns: []resolver.Column{{Name: "xss", Type: resolver.ResolvedScalar{Kind: resolver.ScalarInt}}},
				Parameters: []resolver.ResolvedParameter{{
					Name: "xss",
					Type: resolver.ResolvedProperty{Type: nested},
				}},
			},
		}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := codegen.Input{Schema: schemaWith(graph.TypeInt64), Queries: tt.queries}
			_, err := codegen.Prepare(in, unstorablePropertyTypeMap{refuse: nested}, "")
			require.NoError(t, err)
		})
	}
}

// ageOnlyTargets is the golden target set for the four names only the
// Apache AGE emission declares.
var ageOnlyTargets = []string{"apache-age-pgx-v5"}

// reservedIdentifierRows is the reserved set written out longhand, with
// the scope each name's emitted declaration occupies and the golden
// targets that declare it. Both columns are read off the committed
// goldens: TestReservedScopeMatchesTheEmittedGoldens holds every row to
// what the corpus declares, and fails a row the corpus declares nowhere.
//
// The declaredBy column is where the set stops being symmetric, and it
// bounds what the reservation is worth. Four rows are emitted by Apache
// AGE alone, so refusing `NODE TYPE DBTX` on a neo4j-only batch refuses
// a name neo4j's emission leaves free — a false refusal on that target.
// The set is uniform anyway, per D2 Resolved.
//
// The five temporal carriers are not among the asymmetric rows even
// though the backends admit different temporal widths. temporal.go
// declares all five together whichever width triggered it, so Apache AGE
// declares Time while still refusing a zoned TIME column (gqlc-oeqi):
// what reserves the name is the emission, not the admission.
//
// UUID is the sixth carrier and is symmetric too, for a plainer reason
// than the five: all three targets carry the width (ADR 0047), so each
// declares uuid.go when the surface names it. It was asymmetric while
// Apache AGE refused the width (bd gqlc-ytf9).
var reservedIdentifierRows = []struct {
	name       string
	scope      codegen.IdentifierScope
	declaredBy []string // nil means every target the corpus emits
}{
	{"Queries", codegen.ScopePackage, nil},
	{"New", codegen.ScopePackage, nil},
	{"WithTx", codegen.ScopeMethod, nil},
	{"ReadQuerier", codegen.ScopePackage, nil},
	{"WriteQuerier", codegen.ScopePackage, nil},
	{"Querier", codegen.ScopePackage, nil},
	{"ErrNoRows", codegen.ScopePackage, nil},
	{"ErrMultipleResults", codegen.ScopePackage, nil},
	{"DBTX", codegen.ScopePackage, ageOnlyTargets},
	{"SessionInit", codegen.ScopePackage, ageOnlyTargets},
	{"EnsureGraph", codegen.ScopeMethod, ageOnlyTargets},
	{"DropGraph", codegen.ScopeMethod, ageOnlyTargets},
	{"Tx", codegen.ScopePackage, nil},
	{"ErrTxDone", codegen.ScopePackage, nil},
	{"Begin", codegen.ScopeMethod, nil},
	{"Commit", codegen.ScopeMethod, nil},
	{"Rollback", codegen.ScopeMethod, nil},
	{"Date", codegen.ScopePackage, nil},
	{"Time", codegen.ScopePackage, nil},
	{"LocalTime", codegen.ScopePackage, nil},
	{"LocalDateTime", codegen.ScopePackage, nil},
	{"Duration", codegen.ScopePackage, nil},
	{"UUID", codegen.ScopePackage, nil},
}

// TestReservedIdentifiersAreUniformAcrossBackends pins the reserved set
// (spec §4.1) as a whole: every exported name a generated package
// declares collides with a query name, whichever backend is selected.
//
// Uniform is not the same as universally colliding, and the difference
// is a cost this test locks in rather than hides. DBTX, SessionInit and
// the graph lifecycle pair are declared only by the Apache AGE emission
// — reservedIdentifierRows carries that as a measured column — so
// refusing them on a neo4j-only batch refuses a name neo4j leaves free.
// The set stays uniform anyway, per D2 Resolved.
func TestReservedIdentifiersAreUniformAcrossBackends(t *testing.T) {
	want := make([]string, 0, len(reservedIdentifierRows))
	for _, row := range reservedIdentifierRows {
		want = append(want, row.name)
	}
	got := make([]string, 0, len(codegen.ReservedIdentifiers))
	for name := range codegen.ReservedIdentifiers {
		got = append(got, name)
	}
	require.ElementsMatch(t, want, got)

	for _, row := range reservedIdentifierRows {
		t.Run(row.name, func(t *testing.T) {
			require.Equal(t, row.scope, codegen.ReservedIdentifiers[row.name])

			in := codegen.Input{
				Schema:  schema.Schema{Name: "Test"},
				Queries: []codegen.NamedQuery{{Name: row.name, Cardinality: queryfile.CardinalityExec, SourceText: "MATCH (n) DELETE n"}},
			}
			_, err := codegen.Prepare(in, stubTypeMap{}, "")
			require.ErrorIs(t, err, codegen.ErrIdentifierCollision)
			require.ErrorContains(t, err, `query "`+row.name+`" at position 0`)
		})
	}
}

// TestQueryNamedLikeAPromotedTxDriverMethodIsRefused holds Phase A to
// refusing a query that takes a name the AGE Tx promotes from its
// embedded pgx.Tx. The emitted package would otherwise fail to compile
// at its own pgx.Tx and Querier pins, with nothing naming the query.
func TestQueryNamedLikeAPromotedTxDriverMethodIsRefused(t *testing.T) {
	require.NotEmpty(t, codegen.TxDriverMethods)
	for _, name := range slices.Sorted(maps.Keys(codegen.TxDriverMethods)) {
		t.Run(name, func(t *testing.T) {
			_, reserved := codegen.ReservedIdentifiers[name]
			require.False(t, reserved, "%s is in both sets, so this row tests the other one", name)
			in := codegen.Input{
				Schema:  schema.Schema{Name: "Test"},
				Queries: []codegen.NamedQuery{{Name: name, Cardinality: queryfile.CardinalityExec, SourceText: "MATCH (n) DELETE n"}},
			}
			_, err := codegen.Prepare(in, stubTypeMap{}, "")
			require.ErrorIs(t, err, codegen.ErrIdentifierCollision)
			require.ErrorContains(t, err, `query "`+name+`" at position 0 collides with a method the apache-age-pgx-v5 Tx promotes`)
		})
	}
}

// TestReservedScopeDecidesWhichEntityNamesCollide runs both halves of
// the scope column over the entity axis, on the node and the edge
// source alike. A schema whose element type names a package-scope
// declaration is refused; one naming a method on *Queries generates,
// and the entity keeps the name it asked for.
//
// The allow half is what holds the gate to the scope it measured: a
// blanket reserve over the whole set refuses three schemas the emitter
// serves.
func TestReservedScopeDecidesWhichEntityNamesCollide(t *testing.T) {
	person := graph.LabelSetKey("Person")

	sources := []struct {
		axis   string
		schema func(name string) schema.Schema
	}{
		{"node", func(name string) schema.Schema {
			label := graph.LabelSetKey(name)
			return schema.Schema{
				Name: "Test",
				Nodes: map[graph.LabelSetKey]schema.NodeType{
					label: {KeyLabels: label, CompleteLabels: label, Properties: map[string]schema.Property{}},
				},
			}
		}},
		// The edge half names its entity explicitly (Rule 1) rather than
		// through the label, because Rule 3 title-cases an ALL-CAPS edge
		// label — so no label mangles to DBTX, and driving this axis
		// through the label would silently stop testing that row. The
		// node half still reaches every row through the label mangle,
		// which is where Rule 2's identity disposition is covered.
		{"edge", func(name string) schema.Schema {
			key := schema.EdgeKey{Source: person, KeyLabels: graph.LabelSetKey(name), Target: person}
			return schema.Schema{
				Name: "Test",
				Nodes: map[graph.LabelSetKey]schema.NodeType{
					person: {KeyLabels: person, CompleteLabels: person, Properties: map[string]schema.Property{}},
				},
				Edges: map[schema.EdgeKey]schema.EdgeType{
					key: {EdgeKey: key, Name: name, Properties: map[string]schema.Property{}},
				},
			}
		}},
	}

	for _, src := range sources {
		for _, row := range reservedIdentifierRows {
			t.Run(src.axis+"/"+row.name, func(t *testing.T) {
				prepared, err := codegen.Prepare(codegen.Input{Schema: src.schema(row.name)}, stubTypeMap{}, "")
				if row.scope == codegen.ScopeMethod {
					require.NoError(t, err)
					names := make([]string, 0, len(prepared.Entities))
					for _, e := range prepared.Entities {
						names = append(names, e.Name)
					}
					require.Contains(t, names, row.name)
					return
				}
				require.ErrorIs(t, err, codegen.ErrIdentifierCollision)
				// One ordered substring, not two independent ones: the
				// seed exists so the fixed declaration lands on the
				// message's "first" side, and two unordered contains
				// would read the same either way round.
				require.ErrorContains(t, err,
					`emitted by both the generated package's fixed declaration "`+row.name+
						`" and entity struct "`+row.name+`"`)
			})
		}
	}
}

// TestQueryTextConstCollidesWithADecodeHelper pins source 7 of the
// identifier sweep. Both colliding names are generator-owned — the const
// is derived from a method name, the helper from a schema label — which
// is why the capture guards do not reach it: those police author-chosen
// identifiers against generator-owned ones, and here there is no author
// identifier on either side to police.
//
// The pair is a boundary shift, like source 6's. A label FooQueryText
// mangles to entity FooQueryText and so to helper decodeFooQueryText; a
// query DecodeFoo takes the const decodeFooQueryText. Neither name is at
// fault alone, so a message naming one of them leaves the reader without
// the rename to make.
//
// Before this source existed the sweep passed and both declarations were
// emitted into one package, so `gqlc generate` exited 0 over Go that
// `go build` then refused with "decodeFooQueryText redeclared in this
// block" (bd gqlc-igs4).
func TestQueryTextConstCollidesWithADecodeHelper(t *testing.T) {
	label := graph.LabelSetKey("FooQueryText")
	in := codegen.Input{
		Schema: schema.Schema{
			Name: "Test",
			Nodes: map[graph.LabelSetKey]schema.NodeType{
				label: {KeyLabels: label, CompleteLabels: label, Properties: map[string]schema.Property{}},
			},
		},
		Queries: []codegen.NamedQuery{
			{Name: "DecodeFoo", Cardinality: queryfile.CardinalityExec, SourceText: "MATCH (n) DELETE n"},
		},
	}

	_, err := codegen.Prepare(in, stubTypeMap{}, "")
	require.ErrorIs(t, err, codegen.ErrIdentifierCollision)
	// One ordered substring, not two independent ones: source 7 inserts
	// after source 2, so which construct lands on the message's "first"
	// side is part of the contract. Two unordered contains would read the
	// same either way round.
	require.ErrorContains(t, err,
		`emitted by both entity decode helper "decodeFooQueryText" for entity struct "FooQueryText" `+
			`and query "DecodeFoo" query-text const "decodeFooQueryText"`)
}

// TestRecordHelperCollidesWithADecodeHelper pins source 8 of the
// identifier sweep, and it is source 7's situation exactly one namespace
// over: both colliding names are generator-owned, so no capture guard can
// reach the pair.
//
// A record's helpers are named from a digest of its canonical encoding,
// "decode" + "Record" + eight hex digits. An entity's decode helper is
// named "decode" + the entity struct name, and that struct name comes
// from a schema label the author writes. So a label spelled exactly
// Record<the digest of some record the same batch reaches> produces the
// two declarations under one name — and neither declaration is at fault
// alone, which is why the message has to name both.
//
// The digest is read from RecordHelperSuffix rather than written down.
// A literal would pin today's hash of today's encoding, so a change to
// either would leave the label naming nothing and the test passing while
// witnessing no collision at all — green because the premise evaporated.
func TestRecordHelperCollidesWithADecodeHelper(t *testing.T) {
	rec := graph.RecordOf([]graph.RecordField{
		{Name: "zip", Type: graph.TypeInt32, NotNull: true},
	})
	collide := graph.LabelSetKey(codegen.RecordHelperSuffix(rec))
	carrier := graph.LabelSetKey("Person")

	in := codegen.Input{
		Schema: schema.Schema{
			Name: "Test",
			Nodes: map[graph.LabelSetKey]schema.NodeType{
				carrier: {KeyLabels: carrier, CompleteLabels: carrier, Properties: map[string]schema.Property{
					"home": {Name: "home", Type: rec, Nullable: false},
				}},
				collide: {KeyLabels: collide, CompleteLabels: collide, Properties: map[string]schema.Property{}},
			},
		},
	}

	_, err := codegen.Prepare(in, stubTypeMap{}, "")
	require.ErrorIs(t, err, codegen.ErrIdentifierCollision)
	require.ErrorContains(t, err,
		`emitted by both entity decode helper "decode`+string(collide)+`" for entity struct "`+string(collide)+`" `+
			`and record `+string(rec)+` decode helper "decode`+string(collide)+`"`)
}

// TestRecordSiteAliasCollidesWithAnEntityStruct pins source 9, the
// site-named record alias, against source 1.
//
// The site-named alias is the one emitted name derived from TWO pieces
// of author text at once — an entity's labels and a property's name — so
// it is the source whose collisions an author can provoke without
// writing either colliding name. Here a node labelled PlaceAddr and a
// node Place carrying a record property addr are both ordinary
// declarations, and nothing in either one spells the identifier they
// both produce.
//
// The capture guards cannot reach it, for the mirror of the reason they
// cannot reach sources 7 and 8: those police an author-chosen identifier
// against a generator-owned one, and here BOTH sides are author-chosen.
func TestRecordSiteAliasCollidesWithAnEntityStruct(t *testing.T) {
	rec := graph.RecordOf([]graph.RecordField{
		{Name: "zip", Type: graph.TypeInt32, NotNull: true},
	})
	carrier := graph.LabelSetKey("Place")
	collide := graph.LabelSetKey("PlaceAddr")

	in := codegen.Input{
		Schema: schema.Schema{
			Name: "Test",
			Nodes: map[graph.LabelSetKey]schema.NodeType{
				carrier: {KeyLabels: carrier, CompleteLabels: carrier, Properties: map[string]schema.Property{
					"addr": {Name: "addr", Type: rec, Nullable: false},
				}},
				collide: {KeyLabels: collide, CompleteLabels: collide, Properties: map[string]schema.Property{}},
			},
		},
	}

	_, err := codegen.Prepare(in, stubTypeMap{}, "")
	require.ErrorIs(t, err, codegen.ErrIdentifierCollision)
	require.ErrorContains(t, err,
		`emitted by both entity struct "PlaceAddr" (schema labels "PlaceAddr") `+
			`and record site alias "PlaceAddr" for entity "Place" property "addr"`)
}

// TestUnionHelperCollidesWithADecodeHelper pins source 10, and it is
// source 8's situation exactly one namespace over: both colliding names
// are generator-owned, so no capture guard can reach the pair.
//
// A union's helpers are named from a digest of its canonical encoding,
// "decode" + "Union" + eight hex digits. An entity's decode helper is
// "decode" + the entity struct name, and that name comes from a schema
// label the author writes. So a label spelled exactly Union<the digest of
// some union the same batch reaches> produces two declarations under one
// name, and neither is at fault alone — which is why the message names
// both.
//
// Driven through sweepIdentifiers rather than Prepare, for the reason
// export_test.go exists: a union property is still refused by Phase A
// today, so Prepare cannot be handed a batch that reaches this source.
// When that refusal lifts, this row keeps measuring the sweep rather than
// the front end that fed it.
//
// The digest is read from UnionHelperSuffix rather than written down. A
// literal would pin today's hash of today's encoding, so a change to
// either would leave the label naming nothing and the test passing while
// witnessing no collision at all — green because the premise evaporated.
func TestUnionHelperCollidesWithADecodeHelper(t *testing.T) {
	union := graph.UnionOf([]graph.UnionMember{
		{Type: graph.TypeString}, {Type: graph.TypeInt32},
	})
	collide := codegen.UnionHelperSuffix(union)

	carrier := codegen.Entity{
		Name:   "Person",
		Fields: []codegen.EntityField{{PropName: "attr", Field: "Attr", GoType: "any", Width: union}},
	}

	require.NoError(t, codegen.SweepIdentifiers([]codegen.Entity{carrier}, nil),
		"the control: the union group alone collides with nothing, so the row below witnesses a collision rather than a sweep that refuses every batch")

	err := codegen.SweepIdentifiers([]codegen.Entity{carrier, {Name: collide}}, nil)
	require.ErrorIs(t, err, codegen.ErrIdentifierCollision)
	require.ErrorContains(t, err,
		`emitted by both entity decode helper "decode`+collide+`" for entity struct "`+collide+`" `+
			`and union `+string(union)+` decode helper "decode`+collide+`"`)
}

// TestEveryUnionHelperNameIsEnrolled holds the other three names of the
// group. The collision row above can only witness the DECODE helper,
// because "decode"+<entity struct> is the one other unexported
// generator-owned name in that namespace — so without this row the three
// encode names could go unenrolled and nothing would notice until `go
// build` of the EMITTED package reported a redeclaration, with no line in
// the author's schema to point at.
//
// Held against a query METHOD name, which is source 3 — the one source
// that emits an arbitrary identifier rather than a derived one, so it can
// be spelled as each of the four in turn. Every other unexported source
// carries a fixed affix ("decode"+entity, bare+"QueryText") and so cannot
// reach the three encode names at all.
//
// Driven off UnionHelperNames rather than a list repeated here, so a
// fifth name added to the group arrives in this test with it, and the
// empty-group control is what stops the loop passing by not running.
func TestEveryUnionHelperNameIsEnrolled(t *testing.T) {
	union := graph.UnionOf([]graph.UnionMember{
		{Type: graph.TypeString}, {Type: graph.TypeInt32},
	})
	carrier := codegen.Entity{
		Name:   "Person",
		Fields: []codegen.EntityField{{PropName: "attr", Field: "Attr", GoType: "any", Width: union}},
	}

	names := codegen.UnionHelperNames(union)
	require.NotEmpty(t, names, "the group is empty, so every row below is vacuous")
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			twin := codegen.Query{MethodName: name}
			require.NoError(t, codegen.SweepIdentifiers(nil, []codegen.Query{twin}),
				"the per-row control: %q collides with nothing when the union is absent", name)

			err := codegen.SweepIdentifiers([]codegen.Entity{carrier}, []codegen.Query{twin})
			require.ErrorIs(t, err, codegen.ErrIdentifierCollision,
				"%q is emitted by the union group and by a query method, and the sweep did not notice", name)
			require.ErrorContains(t, err, `union `+string(union))
			require.ErrorContains(t, err, strconv.Quote(name))
		})
	}
}

// goldenCorpusGlob reaches the committed golden trees from this package.
// The conformance suite reads the same corpus through its own root, which
// an env var can redirect at a copy; this sweep wants the tracked trees
// specifically, because what it measures is what the repo ships.
const goldenCorpusGlob = "../../test/data/codegen/valid/*/golden/*/*.go"

// goldenTarget is the backend a golden Go file was emitted for, read off
// the path: test/data/codegen/valid/<fixture>/golden/<target>/<file>.go.
func goldenTarget(t *testing.T, path string) string {
	t.Helper()
	target := filepath.Base(filepath.Dir(path))
	require.Equal(t, "golden", filepath.Base(filepath.Dir(filepath.Dir(path))),
		"%s does not sit under a golden/<target>/ directory, so its target cannot be read off the path", path)
	return target
}

// scopeName renders an identifierScope for a fail message, so that a
// reader does not have to know which iota is which.
func scopeName(s codegen.IdentifierScope) string {
	switch s {
	case codegen.ScopeMethod:
		return "scopeMethod"
	case codegen.ScopePackage:
		return "scopePackage"
	default:
		panic("scopeName: unknown identifierScope " + strconv.Itoa(int(s)))
	}
}

// TestScopeNameRefusesUnknownScope holds scopeName's default arm to the
// fail-closed shape the diagnostics need: a scope the switch does not
// know panics in test instead of rendering as one of the two it does.
func TestScopeNameRefusesUnknownScope(t *testing.T) {
	require.Panics(t, func() { scopeName(codegen.IdentifierScope(2)) })
}

// goldenFixture is the fixture a golden Go file was emitted from, read
// off the path beside goldenTarget:
// test/data/codegen/valid/<fixture>/golden/<target>/<file>.go.
//
// The target is not part of the key, so a fixture enrolled in three
// targets is one fixture here rather than three.
func goldenFixture(t *testing.T, path string) string {
	t.Helper()
	require.Equal(t, "golden", filepath.Base(filepath.Dir(filepath.Dir(path))),
		"%s does not sit under a golden/<target>/ directory, so its fixture cannot be read off the path", path)
	return filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(path))))
}

// eachDecl calls record for every named declaration of file with the
// scope it occupies. A func with a receiver is scopeMethod; a type, a
// var, a const and a plain func are all package-level.
func eachDecl(file *ast.File, record func(name string, scope codegen.IdentifierScope)) {
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					record(s.Name.Name, codegen.ScopePackage)
				case *ast.ValueSpec:
					for _, n := range s.Names {
						record(n.Name, codegen.ScopePackage)
					}
				}
			}
		case *ast.FuncDecl:
			scope := codegen.ScopeMethod
			if d.Recv == nil {
				scope = codegen.ScopePackage
			}
			record(d.Name.Name, scope)
		}
	}
}

// TestReservedScopeMatchesTheEmittedGoldens holds both table columns to
// the corpus. Three checks:
//
//  1. a reserved name is recorded scopePackage exactly when some golden
//     declares it package-level;
//  2. the targets declaring it are exactly the ones the table records,
//     which is what keeps the four Apache AGE-only rows from reading as
//     symmetric with the other eight;
//  3. every row is declared by at least one golden — a name the corpus
//     never declares would agree with either scope and with any target
//     set, so without this half a row that had silently stopped being
//     emitted would still pass.
//
// A nil declaredBy claims every target in the corpus, which is the
// strict end: a row added without the column fails unless every target
// really does declare it.
//
// A method occupies no package block whatever its receiver, so the
// receiver type is not consulted. The scope this pins is what
// sweepIdentifiers reads to seed source 0; a query taking a method-scope
// name is refused at Phase A on membership, which does not read scope.
//
// Check 1 is an equality over every declaration, in both directions: a
// scopePackage row is declared package-level and nowhere as a method, a
// scopeMethod row nowhere package-level. PR #1489 relaxed the first half
// to a biconditional for the one corpus declaration that needed it,
// (*Tx).Queries — the handle accessor it introduced — and gqlc-f4hf then
// removed that accessor, which reservedIdentifiers' comment on the
// Queries row records. No corpus name is declared at both scopes today,
// so the relaxation permits nothing and costs a direction.
//
// The two halves catch opposite faults, and only one of them is about
// miscompilation. A scopeMethod row declared package-level lets sources
// 1-6 take a name the package block holds. A scopePackage row declared
// as a method compiles and collides correctly — Phase A reads membership
// — but it means the emitter grew an exported method reusing a reserved
// name, and no other guard over these goldens reports that: txsurface
// skips non-Begin *Queries methods by design, and the fixed-declaration
// sweep does not force a name that is already a row (gqlc-5ask).
func TestReservedScopeMatchesTheEmittedGoldens(t *testing.T) {
	paths, err := filepath.Glob(goldenCorpusGlob)
	require.NoError(t, err)
	require.NotEmpty(t, paths, "no golden Go under %s, so this sweep holds nothing", goldenCorpusGlob)

	corpusTargets := map[string]struct{}{}
	// name -> scope -> one path declaring it that way, for the fail message.
	declared := make(map[string]map[codegen.IdentifierScope]string)
	// name -> set of targets declaring it.
	declaredBy := make(map[string]map[string]struct{})
	record := func(name, path string, scope codegen.IdentifierScope) {
		if _, reserved := codegen.ReservedIdentifiers[name]; !reserved {
			return
		}
		if declared[name] == nil {
			declared[name] = make(map[codegen.IdentifierScope]string)
			declaredBy[name] = make(map[string]struct{})
		}
		if _, seen := declared[name][scope]; !seen {
			declared[name][scope] = path
		}
		declaredBy[name][goldenTarget(t, path)] = struct{}{}
	}

	fset := token.NewFileSet()
	for _, path := range paths {
		corpusTargets[goldenTarget(t, path)] = struct{}{}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		require.NoError(t, err, "parsing %s", path)
		eachDecl(file, func(name string, scope codegen.IdentifierScope) { record(name, path, scope) })
	}

	everyTarget := make([]string, 0, len(corpusTargets))
	for target := range corpusTargets {
		everyTarget = append(everyTarget, target)
	}
	require.NotEmpty(t, everyTarget)

	for _, row := range reservedIdentifierRows {
		t.Run(row.name, func(t *testing.T) {
			at := declared[row.name]
			require.NotEmpty(t, at,
				"no golden declares %q, so its columns rest on nothing; either the corpus lost the fixture that emitted it or the name is no longer emitter-fixed and belongs out of reservedIdentifiers",
				row.name)
			pkgPath, atPackage := at[codegen.ScopePackage]
			methPath, atMethod := at[codegen.ScopeMethod]
			if row.scope == codegen.ScopePackage {
				require.True(t, atPackage,
					"the reserved set records %q at scopePackage, but no golden declares it package-level — %s declares it as a method; seeding source 0 with it reserves the package block against a name that does not hold it",
					row.name, at[codegen.ScopeMethod])
				require.False(t, atMethod,
					"%s declares %q as a method while the reserved set records it scopePackage; the name stays reserved, so nothing collides and nothing else over these goldens reports it — decide here whether the emitter should be reusing a package-scope reserved name at method scope",
					methPath, row.name)
			} else {
				require.False(t, atPackage,
					"%s declares %q package-level, but the reserved set records it %s, which lets sources 1-6 take a name the package block already holds",
					pkgPath, row.name, scopeName(row.scope))
			}

			wantTargets := row.declaredBy
			if wantTargets == nil {
				wantTargets = everyTarget
			}
			gotTargets := make([]string, 0, len(declaredBy[row.name]))
			for target := range declaredBy[row.name] {
				gotTargets = append(gotTargets, target)
			}
			require.ElementsMatch(t, wantTargets, gotTargets,
				"%q is declared by a different target set than the reserved set records; a name that changed which backends emit it changes whether reserving it on the others is a false refusal",
				row.name)
		})
	}
}

// scopeConstDocNames lifts, from one identifierScope constant's doc
// comment, every reservedIdentifiers key the comment offers as an
// example of that scope.
//
// A name written with a leading `*` is a receiver type, not a
// declaration the constant is claiming — "WithTx and Begin on *Queries"
// names two methods and the handle they hang off — so those are skipped.
// That leaves this reading the enumeration alone. Whether the receiver
// types themselves still exist is a different claim, held by the golden
// sweep above rather than here.
func scopeConstDocNames(doc string) []string {
	identRune := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

	var out []string
	runes := []rune(doc)
	for i := 0; i < len(runes); {
		if !identRune(runes[i]) {
			i++
			continue
		}
		start := i
		for i < len(runes) && identRune(runes[i]) {
			i++
		}
		if start > 0 && runes[start-1] == '*' {
			continue
		}
		if word := string(runes[start:i]); isReservedIdentifier(word) {
			out = append(out, word)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// isReservedIdentifier reports membership in the reserved set, which is
// the filter that keeps scopeConstDocNames off the ordinary English in
// the same sentence — "Apache" and "AGE" are capitalised words, not
// names the table has an opinion about.
func isReservedIdentifier(name string) bool {
	_, ok := codegen.ReservedIdentifiers[name]
	return ok
}

// TestScopeConstantDocsMatchTheReservedSet holds each identifierScope
// constant's doc comment to the map declared below it: a reserved name
// the comment offers as an example of that scope must be recorded at
// that scope.
//
// Nothing else in this package reads a doc comment, so this drift is
// otherwise unreportable. gqlc-f4hf removed the (*Tx).Queries accessor
// and updated the map's own prose, but scopeMethod's comment went on
// offering Queries as a method example while the map recorded it
// scopePackage — so a reader who met the constant first was told the
// opposite of the table, and every gate stayed green (gqlc-3peuo).
//
// Each constant is asserted on its own and required to name at least one
// reserved identifier. A comment rewritten into prose that enumerates
// nothing would otherwise pass by asserting nothing, and a count taken
// over both constants together would let one go silent behind the other.
func TestScopeConstantDocsMatchTheReservedSet(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "prepare.go", nil, parser.ParseComments)
	require.NoError(t, err, "prepare.go is the file this pins; without it there is no claim to check")

	want := map[string]codegen.IdentifierScope{
		"scopePackage": codegen.ScopePackage,
		"scopeMethod":  codegen.ScopeMethod,
	}
	seen := map[string]bool{}

	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 {
				continue
			}
			constName := value.Names[0].Name
			scope, ours := want[constName]
			if !ours {
				continue
			}
			seen[constName] = true

			named := scopeConstDocNames(value.Doc.Text())
			require.NotEmpty(t, named,
				"%s's doc comment names no reserved identifier, so it enumerates nothing and this check passes over it without asserting anything",
				constName)
			for _, name := range named {
				require.Equal(t, scope, codegen.ReservedIdentifiers[name],
					"%s's doc comment offers %q as an example of %s, but the reserved set records it %s; the comment sits on the declaration a reader meets first, so it is the half that gets believed",
					constName, name, scopeName(scope), scopeName(codegen.ReservedIdentifiers[name]))
			}
		}
	}

	for _, constName := range slices.Sorted(maps.Keys(want)) {
		require.True(t, seen[constName],
			"prepare.go declares no const %s, so this check silently stopped covering it; a renamed scope constant takes its guard with it",
			constName)
	}
}

// fixedDeclarationFiles names the emitted files whose exported
// declarations are the emitter's own rather than derived from the
// batch's names: the handle and its seam in db.go, the Apache AGE graph
// lifecycle in graph.go, the three interfaces in querier.go. Whether a
// given one is emitted can still turn on the batch — db.go carries
// ErrNoRows and ErrMultipleResults only for a batch with a `:one` query
// — which is why the measurement below reads names declared by every
// fixture and not names declared by some.
var fixedDeclarationFiles = map[string]bool{
	"db.go": true, "graph.go": true, "querier.go": true,
	// The five neutral temporal carriers in temporal.go and the
	// unexported driver bridge in temporal_neo4j.go (ADR 0033). Both are
	// emitter-fixed: which of them a batch emits turns on the widths the
	// surface names, but never on a name the batch chose. The bridge
	// exports nothing today, and classifying it here rather than as
	// input-derived is what would force a reserved row if it ever did.
	"temporal.go": true, "temporal_neo4j.go": true,
	// The UUID carrier in uuid.go and its string conversions in
	// uuid_neo4j.go, on exactly the terms of the temporal pair above. The
	// carrier is the emitter's own name, not a name any batch chose — what
	// the batch decides is whether the pair is emitted at all, which is the
	// same thing the temporal trigger decides and not what this partition
	// asks. The bridge exports nothing today, and classifying it here
	// rather than as input-derived is what would force a reserved row if
	// it ever did.
	//
	// One fixture emits them, so the everywhere-name loop below skips the
	// pair and the classification stands on this declaration alone. What
	// holds it anyway is the backwards half: UUID is a reserved row, and a
	// reserved row no swept file declares fails there.
	"uuid.go": true, "uuid_neo4j.go": true,
	// The nullable-element TIMESTAMP list helpers (bd gqlc-gk6q), on the
	// bridges' terms: the batch decides whether the file is emitted, never
	// a name in it. It exports nothing today.
	"timestamp_neo4j.go": true,
	// VECTOR's bridge to dbtype.Vector[T] (ADR 0051), on the same terms:
	// three generic helpers whose names are the emitter's, emitted when the
	// batch reaches a vector and exporting nothing.
	"vector_neo4j.go": true,
}

// inputDerivedFiles names the emitted files whose exported declarations
// follow from the batch instead: entity structs and their decode
// helpers in models.go, and the query surface in each queryFileSuffix
// file. Those are sources 1-6 of the sweep, not source 0.
//
// union_neo4j.go joins them rather than the fixed side because its whole
// contents follow from the batch: one validation and one dispatch helper
// per closed-union ENCODING the batch reaches, named from that encoding's
// own hash. It exports nothing today — every name in it is a
// decodeUnion/encodeUnion suffix — and classifying it here rather than
// as emitter-fixed is what would force a reserved row if it ever did.
// Its record sibling record_neo4j.go has the same shape and is absent
// deliberately: the loop below refuses a name no golden emits, and the
// corpus's record fixtures are AGE-only because neo4j will not store a
// map in a property, so nothing emits it to classify.
var inputDerivedFiles = map[string]bool{"models.go": true, "union_neo4j.go": true}

// queryFileSuffix ends every emitted per-source query file. The stem
// before it is the query source's own basename, so that side of the
// partition is a suffix rather than a set of names (§5.5).
const queryFileSuffix = ".cypher.go"

// querySourceOf is the query source a per-source query golden was
// emitted from: the emitter names the file after the source's own
// basename, so `people.cypher` yields `people.cypher.go`. The source is
// read from the emitting fixture's own directory, beside its
// manifest.json, which is where every one of the corpus's query sources
// sits.
//
// The second result is false for a golden that is not per-source shaped
// at all, which is how db.go and models.go leave this arm before the
// filesystem is consulted.
func querySourceOf(path string) (string, bool) {
	base := filepath.Base(path)
	if !strings.HasSuffix(base, queryFileSuffix) {
		return "", false
	}
	fixtureDir := filepath.Dir(filepath.Dir(filepath.Dir(path)))
	return filepath.Join(fixtureDir, strings.TrimSuffix(base, ".go")), true
}

// justifiedByQuerySource reports whether src, the query source
// querySourceOf named, is one a per-source golden may be admitted on.
// Only a regular file is. Mere existence is not enough: a DIRECTORY of
// that name enrols no query, so a golden admitted on one owes no
// reserved row and never enters the sweep, which reopens gqlc-laoy
// through a dirent (gqlc-lb472).
//
// An absent source is likewise unjustified, and that is the arm the
// sweep already relied on.
//
// It does not demand the source be enrolled in its fixture's
// manifest.json queryFiles, so an unenrolled stray .cypher still
// justifies a golden here. That is charged in the same CI run by
// TestConformanceSuite/TestValid, which reds with `golden
// "helpers.cypher.go" has no emitted counterpart` — any golden reaching
// this hole is one a fresh emitter run does not emit. Parsing the
// manifest to close it here was weighed and declined: it would add
// manifest reading to a test that has done without it, to re-charge a
// case that is already charged.
func justifiedByQuerySource(src string) bool {
	info, err := os.Stat(src)
	return err == nil && !info.IsDir()
}

// TestFixedDeclarationSweepEqualsTheReservedSet reads the exported
// declarations of the goldens fixedDeclarationFiles names and holds that
// set equal to reservedIdentifiers, in both directions.
//
// Forwards is against reopening by addition the defect gqlc-e6mh closed
// by edit: an emitter that grows a new exported declaration with no
// matching row leaves every other guard here green, and `NODE TYPE
// <thatName>` then emits a package that does not compile. Backwards is
// against the sweep going dark: a reserved name no swept file declares
// means the file declaring it left fixedDeclarationFiles.
// TestReservedScopeMatchesTheEmittedGoldens does not report that — it
// globs the whole corpus with no file filter, so it still finds the name
// in the file this sweep stopped reading.
//
// Membership is all this asserts. The scope column is held by the sweep
// above, which covers any name once it is a row. An exported method is
// recorded whatever its receiver, so one on a receiver other than
// *Queries is forced into reservedIdentifiers, where Phase A refuses a
// query on membership alone. Two are, both on *Tx: Commit and Rollback.
// That is correct rather than tolerated — a query taking one of those
// names is emitted on the core and promotes into *Tx, where the depth-0
// method shadows it silently (spec codegen-tx-embedded-querier.md §5).
// So for a receiver that embeds the core, redeclaration was never the
// ground and the receiver is not what the reservation turns on.
// TestSweptMethodReceiversEmbedTheQueryCore fences that antecedent. The
// one exception is a receiver that embeds no core by decision, listed
// in unpromotedReceivers: a query neither promotes into it nor is
// shadowed by it, so its methods (pgxSentinel's Unwrap) are dropped
// before the sweep rather than reserved. The run methods the neo4j
// targets' db.go declares on driverDB and on txDB are dropped by the
// filter below for being unexported, not for their receiver.
//
// Which side of the partition a file sits on is measured, not only
// declared, and the queryFileSuffix arm is measured twice over. The
// suffix says only what SHAPE a file has; what admits it is a query
// source FILE of that name in its own fixture (querySourceOf, then
// justifiedByQuerySource). So an emitted file that merely ends in the
// suffix is unclassified — which is what closes gqlc-laoy. That
// evidence is per file rather than counted across fixtures, so a file
// one fixture alone emits is held to it like any other.
//
// What the arm admits is bounded by a dirent, not by the manifest: it
// does not reach enrollment in queryFiles, so an unenrolled stray
// .cypher still justifies a golden here. See justifiedByQuerySource for
// what charges that case instead and why closing it here was declined.
//
// The second measurement is the older one and still earns its place on
// what the first does not cover: a basename more than one fixture emits,
// and an exported name every one of those fixtures declares, is a name
// that does not follow from the batch however well the FILE is
// justified, so it belongs in fixedDeclarationFiles. A basename a single
// fixture emits carries no such evidence and is skipped there — today
// the two per-source query files of multi_source_files. One fixture is
// one fixture directory across every target — see goldenFixture — so
// qualifying that key by target puts each of those two at two fixtures
// with an everywhere-name apiece, and that loop then demands they enter
// fixedDeclarationFiles though both are genuinely input-derived. Closing
// gqlc-laoy does not make that key safe to change; it removes the reason
// to want to.
//
// It reads the committed goldens, not the emitter. A target with no
// enrolled fixture declares nothing here, and a rename in a template
// reaches this sweep only once the goldens are regenerated.
func TestFixedDeclarationSweepEqualsTheReservedSet(t *testing.T) {
	paths, err := filepath.Glob(goldenCorpusGlob)
	require.NoError(t, err)
	require.NotEmpty(t, paths, "no golden Go under %s, so this sweep holds nothing", goldenCorpusGlob)

	// basename -> fixtures emitting it, and basename -> exported name ->
	// fixtures declaring it, so the partition can be read off the corpus.
	emittedBy := map[string]map[string]bool{}
	declaredBy := map[string]map[string]map[string]bool{}
	// name -> one swept path declaring it, for the fail message.
	found := map[string]string{}
	// basename -> one emitting path whose own fixture carries no query
	// source of that name, and the source it looked for. A basename absent
	// here is one every emitting fixture justifies, so a file justified
	// under one fixture and not another is still reported.
	unjustified := map[string][2]string{}
	perSource := 0
	fset := token.NewFileSet()
	for _, path := range paths {
		base, fixture := filepath.Base(path), goldenFixture(t, path)
		if src, isQueryFile := querySourceOf(path); isQueryFile {
			if justifiedByQuerySource(src) {
				perSource++
			} else if _, seen := unjustified[base]; !seen {
				unjustified[base] = [2]string{path, src}
			}
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		require.NoError(t, err, "parsing %s", path)
		if emittedBy[base] == nil {
			emittedBy[base] = map[string]bool{}
			declaredBy[base] = map[string]map[string]bool{}
		}
		emittedBy[base][fixture] = true
		eachDecl(withoutUnpromotedMethods(file), func(name string, _ codegen.IdentifierScope) {
			if !ast.IsExported(name) {
				return
			}
			if declaredBy[base][name] == nil {
				declaredBy[base][name] = map[string]bool{}
			}
			declaredBy[base][name][fixture] = true
			if _, seen := found[name]; !seen && fixedDeclarationFiles[base] {
				found[name] = path
			}
		})
	}

	for _, base := range slices.Sorted(maps.Keys(emittedBy)) {
		require.True(t,
			fixedDeclarationFiles[base] || inputDerivedFiles[base] || strings.HasSuffix(base, queryFileSuffix),
			"the corpus emits %s, which neither fixedDeclarationFiles nor inputDerivedFiles classifies; an unclassified file is one this sweep never reads, so every exported name it declares owes no reserved row",
			base)
		at := unjustified[base]
		require.Emptyf(t, at[0],
			"%s is emitted, but its fixture carries no query source at %s, so no source in the batch justifies that file; the %s suffix alone admits any emitted file whose name ends in it, and every exported name this one declares would then owe no reserved row (gqlc-laoy)",
			at[0], at[1], queryFileSuffix)
	}
	require.NotZero(t, perSource,
		"no golden under %s is the emitted counterpart of a query source in its own fixture, so this arm of the partition admits nothing; the emitter renamed the per-source query file, or the fixtures moved their query sources out of the fixture directory",
		goldenCorpusGlob)
	for _, base := range slices.Sorted(maps.Keys(fixedDeclarationFiles)) {
		require.NotEmpty(t, emittedBy[base],
			"no golden under %s is named %s, so every exported declaration that file emits went unread; the emitter renamed it and this set kept the old name, or the corpus lost every fixture emitting it",
			goldenCorpusGlob, base)
	}
	for _, base := range slices.Sorted(maps.Keys(inputDerivedFiles)) {
		require.NotEmpty(t, emittedBy[base],
			"no golden under %s is named %s, so classifying it input-derived excludes nothing; the name is stale, and a file that is emitted under some other name is now unclassified",
			goldenCorpusGlob, base)
	}

	for _, base := range slices.Sorted(maps.Keys(emittedBy)) {
		if len(emittedBy[base]) < 2 {
			continue
		}
		var everywhere []string
		for name, fixtures := range declaredBy[base] {
			if len(fixtures) == len(emittedBy[base]) {
				everywhere = append(everywhere, name)
			}
		}
		if len(everywhere) == 0 {
			continue
		}
		slices.Sort(everywhere)
		require.True(t, fixedDeclarationFiles[base],
			"every one of the %d fixtures emitting %s declares %v, so those names do not follow from the batch, but %s is classified out of fixedDeclarationFiles and this sweep never reads it",
			len(emittedBy[base]), base, everywhere, base)
	}

	for name, path := range found {
		_, reserved := codegen.ReservedIdentifiers[name]
		require.True(t, reserved,
			"%s declares exported %q, which reservedIdentifiers does not hold; a schema element deriving that name would redeclare it and the emitted package would not compile",
			path, name)
	}
	for _, name := range slices.Sorted(maps.Keys(codegen.ReservedIdentifiers)) {
		_, swept := found[name]
		require.True(t, swept,
			"no golden this sweep read declares reserved %q, so the file declaring it is classified out of fixedDeclarationFiles and owes nothing here",
			name)
	}
}

// TestOnlyAQuerySourceFileJustifiesAPerSourceGolden holds the predicate
// the sweep above admits per-source goldens on. The sweep tested mere
// dirent existence until gqlc-lb472, so a DIRECTORY named people.cypher
// justified a golden named people.cypher.go — and that golden's exported
// names then owed no reserved row, which is the gqlc-laoy escape reached
// through a dirent rather than through the suffix.
//
// It pins the predicate, not the wiring. A rewrite that stops calling
// justifiedByQuerySource and stats inline again leaves this green; the
// re-runnable falsifier on gqlc-lb472 — plant a golden, then a directory
// of the source's name, and watch the named sweep go green — is what
// charges that, and no test here replaces it, because the sweep globs
// the committed corpus and a test must not plant in it.
func TestOnlyAQuerySourceFileJustifiesAPerSourceGolden(t *testing.T) {
	// A nil create is the absent-source arm: nothing is written, so the
	// path names no dirent at all.
	cases := []struct {
		name    string
		create  func(src string) error
		want    bool
		because string
	}{{
		name:    "a regular file is the query source the golden is named after",
		create:  func(src string) error { return os.WriteFile(src, []byte("MATCH (n) RETURN n;\n"), 0o600) },
		want:    true,
		because: "a query source file justifies the per-source golden emitted from it; refusing one empties this arm of the partition",
	}, {
		name:    "a directory of the source's name enrols no query",
		create:  func(src string) error { return os.Mkdir(src, 0o700) },
		want:    false,
		because: "a directory satisfies mere existence and justifies nothing, so a golden admitted on one owes no reserved row (gqlc-laoy, reopened through a dirent by gqlc-lb472)",
	}, {
		name:    "an absent source justifies nothing",
		want:    false,
		because: "this is the arm the sweep already held, and it must survive the directory arm being added beside it",
	}}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "people.cypher")
			if tc.create != nil {
				require.NoError(t, tc.create(src))
			}
			require.Equal(t, tc.want, justifiedByQuerySource(src), tc.because)
		})
	}
}

// queryCoreType is the unexported struct carrying the emitted query
// methods. Both exported handles embed it, which is the whole mechanism
// §5 rests on.
const queryCoreType = "queries"

// namedType reads the type name out of a receiver or an embedded field,
// through a pointer and through type parameters. The second result is
// false for a shape that names no single type, which no emitted receiver
// is today.
func namedType(expr ast.Expr) (string, bool) {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name, true
		default:
			return "", false
		}
	}
}

// unpromotedReceivers are the emitted types that carry exported methods
// and do not embed queryCoreType, by decision. A query on the core
// neither promotes into one nor is shadowed by it, so its methods owe no
// reservedIdentifiers row and the fixed-declaration sweep skips them.
//
// pgxSentinel is apache-age-pgx-v5's: its Unwrap is the errors-package
// protocol that lets ErrNoRows and ErrTxDone match pgx's sentinels
// (bd gqlc-w5del), and the name is fixed by that protocol, not chosen.
var unpromotedReceivers = map[string]bool{"pgxSentinel": true}

// withoutUnpromotedMethods is file without the methods declared on an
// unpromotedReceivers type. The copy is shallow; file is not modified.
func withoutUnpromotedMethods(file *ast.File) *ast.File {
	out := *file
	out.Decls = slices.DeleteFunc(slices.Clone(file.Decls), func(decl ast.Decl) bool {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
			return false
		}
		recv, ok := namedType(fn.Recv.List[0].Type)
		return ok && unpromotedReceivers[recv]
	})
	return &out
}

// TestSweptMethodReceiversEmbedTheQueryCore fences the antecedent that
// makes the sweep above correct.
//
// That sweep demands a reservedIdentifiers row for every exported
// declaration in fixedDeclarationFiles, methods included, whatever the
// receiver — and Phase A refuses a query on membership alone. The
// refusal is right only because every receiver carrying an exported
// fixed method embeds queryCoreType: a user query is emitted on the core
// and promotes into that receiver's method set, where the fixed method
// at depth 0 shadows it with no diagnostic (spec
// codegen-tx-embedded-querier.md §5). An exported method on a receiver
// that does NOT embed the core promotes nothing and shadows nothing, so
// the row the sweep would demand for it buys a refusal of a query name
// that generates fine.
//
// Nothing enforced that until this test: the limit was stated in prose
// and a new receiver type would have arrived as a row someone added
// rather than a decision someone made (gqlc-tisj).
//
// The embedding is read per emitted package directory rather than per
// file, because the receiver's type declaration and its methods need not
// share a file. Unexported methods are out of scope for the same reason
// the sweep skips them — they occupy no name a schema element can
// derive.
func TestSweptMethodReceiversEmbedTheQueryCore(t *testing.T) {
	paths, err := filepath.Glob(goldenCorpusGlob)
	require.NoError(t, err)
	require.NotEmpty(t, paths, "no golden Go under %s, so this fence holds nothing", goldenCorpusGlob)

	// package dir -> type name -> embeds the core.
	embedsCore := map[string]map[string]bool{}
	// package dir -> receiver type name -> one exported method it carries.
	receivers := map[string]map[string]string{}
	fset := token.NewFileSet()
	for _, path := range paths {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		require.NoError(t, err, "parsing %s", path)
		dir := filepath.Dir(path)
		if embedsCore[dir] == nil {
			embedsCore[dir] = map[string]bool{}
			receivers[dir] = map[string]string{}
		}

		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				for _, f := range st.Fields.List {
					// An embedded field is the one with no name of its own.
					if len(f.Names) > 0 {
						continue
					}
					if name, ok := namedType(f.Type); ok && name == queryCoreType {
						embedsCore[dir][ts.Name.Name] = true
					}
				}
			}
		}

		if !fixedDeclarationFiles[filepath.Base(path)] {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 || !ast.IsExported(fn.Name.Name) {
				continue
			}
			recv, ok := namedType(fn.Recv.List[0].Type)
			require.Truef(t, ok,
				"%s declares exported method %s on a receiver naming no single type, which this fence cannot classify; teach it that shape or the receiver goes unchecked",
				path, fn.Name.Name)
			receivers[dir][recv] = fn.Name.Name
		}
	}

	checked := 0
	unpromotedSeen := map[string]bool{}
	for _, dir := range slices.Sorted(maps.Keys(receivers)) {
		for _, recv := range slices.Sorted(maps.Keys(receivers[dir])) {
			if unpromotedReceivers[recv] {
				require.Falsef(t, embedsCore[dir][recv],
					"%s: %s embeds %s, so its methods are promoted query-surface and belong in the sweep; remove it from unpromotedReceivers",
					dir, recv, queryCoreType)
				unpromotedSeen[recv] = true
				continue
			}
			checked++
			require.Truef(t, embedsCore[dir][recv],
				"%s declares exported method %s on %s, which does not embed %s. The fixed-declaration sweep will demand a reservedIdentifiers row for %s, and Phase A then refuses any query of that name — but a query emitted on the core neither promotes into %s nor is shadowed by it, so that refusal rejects a name which generates fine. Either %s embeds the core, or %s must be excluded from the sweep rather than reserved",
				dir, receivers[dir][recv], recv, queryCoreType, receivers[dir][recv], recv, recv, receivers[dir][recv])
		}
	}
	require.NotZero(t, checked,
		"no golden under %s declares an exported method in a fixedDeclarationFiles file, so this fence excluded nothing; the emitter stopped emitting the fixed method surface, or fixedDeclarationFiles no longer names the file carrying it",
		goldenCorpusGlob)
	for _, recv := range slices.Sorted(maps.Keys(unpromotedReceivers)) {
		require.Truef(t, unpromotedSeen[recv],
			"no golden under %s declares an exported method on %s, so excluding it from the sweep excludes nothing; the name is stale",
			goldenCorpusGlob, recv)
	}
}

// allCapsNameFixture builds a one-node schema, optionally with one edge
// from that node to itself, and returns the derived entity names by
// lookup key. Phase Z derives every entity eagerly (§4.5 Rule 4), so no
// query is needed to reach the naming rules.
func allCapsNameFixture(t *testing.T, nodeLabel, edgeLabel string) map[codegen.EntityLookupKey]string {
	t.Helper()
	node := graph.LabelSetKey(nodeLabel)
	sch := schema.Schema{
		Name: "Test",
		Nodes: map[graph.LabelSetKey]schema.NodeType{
			node: {KeyLabels: node, CompleteLabels: node, Properties: map[string]schema.Property{}},
		},
		Edges: map[schema.EdgeKey]schema.EdgeType{},
	}
	if edgeLabel != "" {
		key := schema.EdgeKey{Source: node, KeyLabels: graph.LabelSetKey(edgeLabel), Target: node}
		sch.Edges[key] = schema.EdgeType{EdgeKey: key, Properties: map[string]schema.Property{}}
	}
	entities, index, err := codegen.PhaseZAdmit(sch, stubTypeMap{})
	require.NoError(t, err)
	names := make(map[codegen.EntityLookupKey]string, len(index))
	for key, i := range index {
		names[key] = entities[i].Name
	}
	return names
}

// TestAllCapsEdgeLabelTitleCasesPerRule3 pins spec §4.5 Rule 3's worked
// examples for an ALL-CAPS edge label — `ACTED_IN` -> `ActedIn`,
// `KNOWS` -> `Knows`. Neo4j's own convention is SCREAMING_SNAKE
// relationship types, so this is the shape a real schema hits first.
//
// The node rows are not decoration: Rule 2 pins the OPPOSITE disposition
// for a node label (`PERSON` -> `PERSON`), because a node label runs
// through §4.2's parameter mangle where preserving an acronym is the
// point ($ID, $URL). They are the regression guard for that shared
// function — the fix must reach edge labels without touching it.
func TestAllCapsEdgeLabelTitleCasesPerRule3(t *testing.T) {
	edgeCases := []struct{ label, want string }{
		{label: "KNOWS", want: "Knows"},
		{label: "ACTED_IN", want: "ActedIn"},
		{label: "LINKED", want: "Linked"},
		{label: "WORKS_FOR_NOW", want: "WorksForNow"},
		{label: "Follows", want: "Follows"},
		{label: "acted_in", want: "ActedIn"},
	}
	for _, tc := range edgeCases {
		t.Run("edge/"+tc.label, func(t *testing.T) {
			names := allCapsNameFixture(t, "Person", tc.label)
			key := codegen.EntityLookupKey{Kind: codegen.EntityEdge, EdgeKey: schema.EdgeKey{
				Source:    graph.LabelSetKey("Person"),
				KeyLabels: graph.LabelSetKey(tc.label),
				Target:    graph.LabelSetKey("Person"),
			}}
			require.Equal(t, tc.want, names[key],
				"§4.5 Rule 3: edge label %q must derive the entity struct name %q", tc.label, tc.want)
		})
	}

	nodeCases := []struct{ label, want string }{
		{label: "PERSON", want: "PERSON"},
		{label: "Person", want: "Person"},
		{label: "Person_type", want: "PersonType"},
	}
	for _, tc := range nodeCases {
		t.Run("node/"+tc.label, func(t *testing.T) {
			names := allCapsNameFixture(t, tc.label, "")
			key := codegen.EntityLookupKey{Kind: codegen.EntityNode, Labels: graph.LabelSetKey(tc.label)}
			require.Equal(t, tc.want, names[key],
				"§4.5 Rule 2: node label %q must derive the entity struct name %q", tc.label, tc.want)
		})
	}
}

// TestPhaseAAdmitNamesTheByteItRefuses pins each refusal's MESSAGE, which the
// fence below cannot: that test sorts a candidate into a bucket and then asks
// only for ErrOutOfC6Scope, so a refusal naming the wrong byte — or one arm's
// message emitted from another arm — passes it unchanged.
//
// The message is the whole of the remedy for the two unparseable bytes. What
// the user is told without one is a go/format failure against a file they did
// not write: `format failure: q.cypher.go: 14:8: illegal character NUL`,
// measured 2026-09-03 by driving cmd/gqlc over a query carrying one. That
// names a line in the GENERATED file and neither the query, the source byte,
// nor where in the .cypher file it came from.
func TestPhaseAAdmitNamesTheByteItRefuses(t *testing.T) {
	for _, tc := range []struct {
		name string
		mid  string
		want string
	}{
		{"backtick", "`", `has a backtick in its source text`},
		{"carriage return", "\r", `has a carriage return in its source text`},
		{"NUL", "\x00", `has a NUL in its source text`},
		{"lone invalid byte", "\xff", `is not valid UTF-8`},
		{"truncated UTF-8 sequence", "\xc3(", `is not valid UTF-8`},
		{"form feed", "\f", `has a form feed in its source text`},
		{"byte order mark", "\uFEFF", `has a byte order mark (U+FEFF) in its source text`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := codegen.Prepare(codegen.Input{
				Queries: []codegen.NamedQuery{{
					Name:        "Q",
					Cardinality: queryfile.CardinalityExec,
					SourceText:  "MATCH (p:Person)" + tc.mid + "RETURN 1",
				}},
			}, stubTypeMap{}, "p")

			require.ErrorIs(t, err, codegen.ErrOutOfC6Scope)
			require.EqualError(t, err, `out of C6 scope: query "Q" at position 0 `+tc.want)
		})
	}
}

// TestARawStringLiteralChangesNoTextPrepareAdmits is the fence over the
// refusals above it. Both backends emit SourceText through a Go RAW string
// literal, and the byte that hurts is not the one such a literal cannot hold
// but the one it holds DIFFERENTLY: a carriage return is dropped from the
// literal's VALUE, so the emission compiles and the constant is not the query
// that was parsed and resolved (bd gqlc-7f9a). Naming bytes in phaseAAdmit is
// a claim about a SET, so the set is what this measures — a third such byte
// would pass the guard and every fixture alike, because no fixture can be
// written for a byte nobody has thought of.
//
// Each candidate is emitted into a raw literal and read back the way the
// compiler would, which sorts it into exactly one bucket:
//
//	carried  — parses and round-trips. Prepare must ADMIT it, or the guard
//	           refuses texts nothing justifies refusing.
//	changed  — parses, and the value differs. Prepare must REFUSE it, or a
//	           corrupt query ships silently. \r is the only member, and this
//	           is the bucket it was admitted from.
//	unparsed — the emission is not Go at all. Nothing ships, so this is loud
//	           rather than wrong and the refusal is a courtesy: every member
//	           now gets one (bd gqlc-32n53). Pinned by name AND by that
//	           answer, so both a byte joining the bucket and a refusal
//	           leaving one already in it fail here.
//	unstable — parses and round-trips, but go/format is not a fixpoint on
//	           the emission, so the generated file is not gofmt-clean.
//	           Prepare must REFUSE it. \f is the only member, and only
//	           in a run of two (bd gqlc-jjot2.41); Prepare refuses any.
func TestARawStringLiteralChangesNoTextPrepareAdmits(t *testing.T) {
	// Emission does not parse → whether Prepare refuses it. NUL is a
	// documented implementation restriction on Go source; the last two are a
	// lone invalid byte and a truncated sequence, since Go source must be
	// UTF-8. All four are refused, so this map no longer distinguishes
	// members — it is the roster the sweep checks it reached, and the
	// per-byte MESSAGES are pinned by the test above.
	unparseable := map[string]bool{"`": true, "\x00": true, "\xff": true, "\xc3(": true, "\uFEFF": true}

	var carried, changed, unparsed, unstable int
	for _, mid := range rawLiteralCandidates() {
		// Each candidate twice: one form feed leaves go/format stable and
		// two in a row do not (measured 2026-12-03), so a run is the shape
		// that finds a byte whose harm needs company.
		text := "MATCH (p:Person)" + mid + mid + "RETURN 1"

		emitted, parses := rawLiteralValue(text)
		_, err := codegen.Prepare(codegen.Input{
			Queries: []codegen.NamedQuery{{
				Name:        "Q",
				Cardinality: queryfile.CardinalityExec,
				SourceText:  text,
			}},
		}, stubTypeMap{}, "p")

		switch {
		case !parses:
			unparsed++
			refused, pinned := unparseable[mid]
			require.True(t, pinned,
				"emitting %q yields Go the parser rejects and this test does not name it — refuse it in "+
					"phaseAAdmit, or pin it here with a bead (bd gqlc-32n53)", mid)
			if refused {
				require.ErrorIs(t, err, codegen.ErrOutOfC6Scope, "%q is pinned as refused but Prepare admits it", mid)
			} else {
				require.NoError(t, err, "%q is pinned as admitted but Prepare refuses it; move it in the map (bd gqlc-32n53)", mid)
			}
		case emitted != text:
			changed++
			require.ErrorIs(t, err, codegen.ErrOutOfC6Scope,
				"a raw string literal silently changes %q, so the emitted constant would not be the query that "+
					"was parsed and resolved, yet Prepare admits it", mid)
		case !gofmtStable(text):
			unstable++
			require.ErrorIs(t, err, codegen.ErrOutOfC6Scope,
				"emitting %q leaves a file go/format is not a fixpoint on, so the output is not gofmt-clean, "+
					"yet Prepare admits it", mid)
		default:
			carried++
			require.NoError(t, err, "a raw string literal carries %q unchanged, so nothing justifies refusing it", mid)
		}
	}

	// A degenerate sweep — every candidate in one bucket — asserts nothing
	// while passing, so each bucket is pinned occupied.
	require.NotZero(t, carried, "no candidate round-tripped; the harness is not reaching the emission")
	require.Equal(t, 1, changed, "the carriage return should be the only byte a raw literal silently changes")
	require.Equal(t, 1, unstable, "the form feed should be the only byte go/format is unstable on")
	require.Len(t, unparseable, unparsed, "every pinned unparseable byte should have been reached")
}

// rawLiteralCandidates is every ASCII rune plus the non-ASCII shapes a raw
// literal or the Go source encoding could treat specially: an invalid byte, a
// truncated UTF-8 sequence, an accented rune, an astral rune, a zero-width
// space, a byte order mark, and the three Unicode line breaks.
func rawLiteralCandidates() []string {
	out := make([]string, 0, 0x80+9)
	for r := rune(0); r < 0x80; r++ {
		out = append(out, string(r))
	}
	return append(out, "\xff", "\xc3(", "é", "\U0001F600", "\u200b", "\uFEFF", "\u0085", "\u2028", "\u2029")
}

// gofmtStable emits text the way both backends do, into a raw string constant
// and into the doc comment of the method after it, and reports whether
// go/format is a fixpoint on its own output there. Two form feeds in a row in
// the literal are the case it exists for: format's first pass glues the
// following comment onto the const line and its second moves it back.
func gofmtStable(text string) bool {
	var b strings.Builder
	b.WriteString("package p\n\nconst x = `" + text + "`\n\n// F executes the F query.\n//\n")
	for _, line := range strings.Split(text, "\n") {
		b.WriteString("//   " + line + "\n")
	}
	b.WriteString("func F() {}\n")
	once, err := format.Source([]byte(b.String()))
	if err != nil {
		return false
	}
	twice, err := format.Source(once)
	return err == nil && bytes.Equal(once, twice)
}

// rawLiteralValue emits text into a raw string literal, parses the result, and
// returns the constant's value together with whether the emission was Go at
// all. It reads the literal back through go/parser rather than by string
// surgery so the answer is the one the compiler would give.
func rawLiteralValue(text string) (string, bool) {
	src := "package p\n\nconst x = `" + text + "`\n"
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		return "", false
	}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		lit, ok := g.Specs[0].(*ast.ValueSpec).Values[0].(*ast.BasicLit)
		if !ok {
			return "", false
		}
		val, err := strconv.Unquote(lit.Value)
		if err != nil {
			return "", false
		}
		return val, true
	}
	return "", false
}

// unknownWidthTypeMap refuses one width outright and admits the rest,
// which is what a real dialect table does with a width it has no case
// for: neo4j's Property falls off the end of its switch and returns
// ok=false (typeMap.Property in internal/codegen/neo4j/types.go).
// stubTypeMap admits every width but DECIMAL, so without this wrapper
// the rows below could only measure the permissive answer, and the
// ordering claim — that the kind question is asked BEFORE the carrier
// question — would have nothing to bite on.
type unknownWidthTypeMap struct {
	stubTypeMap
	refuse graph.PropertyType
}

func (m unknownWidthTypeMap) Property(pt graph.PropertyType) (string, bool) {
	if pt == m.refuse {
		return "", false
	}
	return m.stubTypeMap.Property(pt)
}

// TestEveryDeclaredKindReachesTheCarrierQuestion is what
// TestUnimplementedKindRefusedBeforeTheCarrierQuestion became when
// gqlc-x2uy deleted ErrUnimplementedTypeKind, and the inversion is the
// point: the rows that used to assert a union was refused BEFORE the
// table now assert it reaches the table, at all four positions that ask
// one for a carrier.
//
// The table is still the two tables, because the claim still has two
// halves and one typeMap cannot make both.
//
// Under a permissive table every kind is ADMITTED. That is the deletion's
// deliverable: a width the walk used to stop now travels the whole way to
// the carrier question, and a walk left in the tree at any of the four
// sites reds every row of this half.
//
// Under a table with no case for the width the answer is
// ErrUnrepresentableWidth — the carrier channel, which is the ONLY thing
// a kind can be refused through now. That half is not redundant with the
// first: a residual walk that refused unions unconditionally would red
// the permissive half alone, while one that refused them only where the
// table also did would red this half alone, by answering a sentinel this
// package no longer declares.
//
// The list and record rows are the shallow-walk falsifier read in the new
// direction: an admission that asks Kind() at the top and stops would
// still admit LIST<UNION<…>> here, so the nesting rows are what hold the
// claim that the DESCENT reaches the table too — a carrier built for the
// outer width and not for the member inside it emits a field no decoder
// can fill.
func TestEveryDeclaredKindReachesTheCarrierQuestion(t *testing.T) {
	entities, index := listPlanTestFixture(t)
	person := graph.LabelSetKey("Person")

	record := graph.RecordOf([]graph.RecordField{{Name: "a", Type: graph.TypeInt32}})
	union := graph.UnionOf([]graph.UnionMember{
		{Type: graph.TypeInt32},
		{Type: graph.TypeString},
	})

	// Every position that asks a TypeMap for a property carrier. The
	// four are prepare.go's entity-property, query-column,
	// query-parameter and list-element sweeps; a fifth appearing later
	// with no row here is a hole this test cannot see, so a new
	// tm.Property call site owes this table an entry.
	positions := []struct {
		name string
		run  func(pt graph.PropertyType, tm codegen.TypeMap) error
	}{{
		name: "entity property",
		run: func(pt graph.PropertyType, tm codegen.TypeMap) error {
			_, _, err := codegen.PhaseZAdmit(schema.Schema{
				Name: "Test",
				Nodes: map[graph.LabelSetKey]schema.NodeType{
					person: {KeyLabels: person, CompleteLabels: person, Properties: map[string]schema.Property{
						"p": {Name: "p", Type: pt},
					}},
				},
			}, tm)
			return err
		},
	}, {
		name: "query column",
		run: func(pt graph.PropertyType, tm codegen.TypeMap) error {
			_, err := codegen.Prepare(codegen.Input{
				Schema: schema.Schema{Name: "Test"},
				Queries: []codegen.NamedQuery{{
					Name:        "GetP",
					Cardinality: queryfile.CardinalityOne,
					SourceText:  "MATCH (n) RETURN n.p AS p",
					Validated: resolver.ValidatedQuery{
						Columns: []resolver.Column{{Name: "p", Type: resolver.ResolvedProperty{Type: pt}}},
					},
				}},
			}, tm, "")
			return err
		},
	}, {
		name: "query parameter",
		run: func(pt graph.PropertyType, tm codegen.TypeMap) error {
			_, err := codegen.Prepare(codegen.Input{
				Schema: schema.Schema{Name: "Test"},
				Queries: []codegen.NamedQuery{{
					Name:        "GetP",
					Cardinality: queryfile.CardinalityOne,
					SourceText:  "MATCH (n) WHERE n.p = $p RETURN n.q AS q",
					Validated: resolver.ValidatedQuery{
						Columns:    []resolver.Column{{Name: "q", Type: resolver.ResolvedProperty{Type: graph.TypeInt32}}},
						Parameters: []resolver.ResolvedParameter{{Name: "p", Type: resolver.ResolvedProperty{Type: pt}}},
					},
				}},
			}, tm, "")
			return err
		},
	}, {
		name: "list element",
		run: func(pt graph.PropertyType, tm codegen.TypeMap) error {
			_, err := codegen.BuildListElemPlan(resolver.ResolvedProperty{Type: pt}, entities, index, tm, -1, "")
			return err
		},
	}}

	// Every kind the schema front end resolves, at every position that
	// asks a TypeMap for a carrier. The union rows were the `refused`
	// table until gqlc-x2uy deleted the walk, and they are here now for
	// the same reason the record rows arrived at stage 1: the kind has an
	// emission, so the position's job is to reach the carrier question
	// rather than to stop short of it.
	//
	// The nesting rows are what hold the DESCENT. A union inside a record
	// is admitted only if the record's carrier was built by asking the
	// member's; an admission that answered on the outer Kind() alone
	// passes every bare row here and emits a struct field nothing fills.
	//
	// All four positions rather than a test of its own, because spec §6
	// binds the carrier question at every one of them and a kind admitted
	// at three of four is a hole nothing looks at.
	admitted := []struct {
		name string
		pt   graph.PropertyType
	}{
		{"a scalar", graph.TypeInt32},
		{"a list of scalars", graph.ListOf(graph.TypeInt32, true)},
		{"a list of lists of scalars", graph.ListOf(graph.ListOf(graph.TypeInt32, true), true)},
		{"a record with fields", record},
		{"a record whose fields are undeclared", graph.TypeAnyRecord},
		{"a record with no fields", graph.RecordOf(nil)},
		{"a record under a list", graph.ListOf(record, true)},
		{"a record under two lists", graph.ListOf(graph.ListOf(record, true), true)},
		{"a record inside a record", graph.RecordOf([]graph.RecordField{{Name: "at", Type: record}})},
		{"a list inside a record", graph.RecordOf([]graph.RecordField{{Name: "xs", Type: graph.ListOf(graph.TypeInt32, true)}})},
		{"a union", union},
		{"a union under a list", graph.ListOf(union, true)},
		{"a union inside a record", graph.RecordOf([]graph.RecordField{{Name: "u", Type: union}})},
		{"a union under a list inside a record", graph.RecordOf([]graph.RecordField{{Name: "u", Type: graph.ListOf(union, true)}})},
		{"a union inside a record inside a record", graph.RecordOf([]graph.RecordField{
			{Name: "at", Type: graph.RecordOf([]graph.RecordField{{Name: "u", Type: union}})},
		})},
		{"a union inside a record under a list", graph.ListOf(graph.RecordOf([]graph.RecordField{{Name: "u", Type: union}}), true)},
	}
	for _, pos := range positions {
		for _, a := range admitted {
			t.Run(pos.name+"/admitted/"+a.name, func(t *testing.T) {
				require.NoError(t, pos.run(a.pt, stubTypeMap{}))
			})
		}
	}

	// The other half: with the table refusing the width, the answer is
	// the carrier channel and nothing else. ErrUnrepresentableWidth is
	// the only sentinel a kind can be refused through now, and asserting
	// it here is what catches a residual kind walk that fires only where
	// the table also refuses — which the permissive half above cannot
	// see, both halves answering an error either way.
	for _, pos := range positions {
		for _, a := range admitted {
			t.Run(pos.name+"/refused by the table/"+a.name, func(t *testing.T) {
				err := pos.run(a.pt, unknownWidthTypeMap{refuse: a.pt})
				require.ErrorIs(t, err, codegen.ErrUnrepresentableWidth)
			})
		}
	}
}

// TestRecordFieldLegalityAnswersARecordCarryingAUnion is what
// TestUnimplementedKindOutranksRecordFieldLegality became when gqlc-x2uy
// deleted the kind walk that used to outrank it.
//
// The order it fixed has no second refusal to order against any more, so
// what is left to hold is that the mangle refusal still fires on a record
// whose fields include a union — a record that used to be answered one
// check earlier and could have been made unreachable by the deletion
// without anything else going red.
//
// The union is not decoration in the first row. recordFieldLegality
// descends through MEMBERS since gqlc-n1tzz, so a record carrying one is
// a strictly longer walk to the same collision, and a descent that
// stopped at a union member would return "legal" here and emit a struct
// declaring MinAge twice.
func TestRecordFieldLegalityAnswersARecordCarryingAUnion(t *testing.T) {
	person := graph.LabelSetKey("Person")
	union := graph.UnionOf([]graph.UnionMember{{Type: graph.TypeInt32}, {Type: graph.TypeString}})

	// "minAge"/"min_age" mangle together, beside a field carrying a kind
	// that is now emitted rather than refused.
	both := graph.RecordOf([]graph.RecordField{
		{Name: "min_age", Type: graph.TypeInt32},
		{Name: "minAge", Type: graph.TypeInt32},
		{Name: "u", Type: union},
	})

	admit := func(pt graph.PropertyType) error {
		_, _, err := codegen.PhaseZAdmit(schema.Schema{
			Name: "Test",
			Nodes: map[graph.LabelSetKey]schema.NodeType{
				person: {KeyLabels: person, CompleteLabels: person, Properties: map[string]schema.Property{
					"p": {Name: "p", Type: pt},
				}},
			},
		}, stubTypeMap{})
		return err
	}

	err := admit(both)
	require.ErrorIs(t, err, codegen.ErrRecordFieldCollision)
	require.EqualError(t, err,
		`record field collision: entity "Person" property "p" has `+string(both)+
			`, whose fields "minAge" and "min_age" both mangle to "MinAge"`)

	// The control, and it is what stops the row above passing on a build
	// where the union field was what made the record illegal rather than
	// the mangle: the same record with the union taken away is refused
	// for the fields, with the same message but its own width named.
	legalKinds := graph.RecordOf([]graph.RecordField{
		{Name: "min_age", Type: graph.TypeInt32},
		{Name: "minAge", Type: graph.TypeInt32},
	})
	err = admit(legalKinds)
	require.ErrorIs(t, err, codegen.ErrRecordFieldCollision)
	require.EqualError(t, err,
		`record field collision: entity "Person" property "p" has `+string(legalKinds)+
			`, whose fields "minAge" and "min_age" both mangle to "MinAge"`)
}

// TestPreparedWidthReachesEveryPropertyPosition holds the one prepared-
// surface change stage 1 of gqlc-x9tg7 makes (spec §6): EntityField,
// Param, Row and ListElem each carry the resolved graph.PropertyType
// they were derived from, so the render layer dispatches on
// Width.Kind() instead of growing a parallel enum beside ColumnKind.
//
// Why a field and not a new ColumnKind: a record-valued column is still
// a property value, and the thing that changed about it is its WIDTH.
// Minting ColumnRecord would put the same fact in two places and oblige
// every switch over ColumnKind to answer a question about widths.
//
// The GoType rows beside each Width row are what stops this passing on a
// surface that carries the width and derives nothing from it: GoType is
// the stub's echo of the same PropertyType, so a Width wired to the
// wrong position would still have to disagree with the GoType beside it.
//
// The four positions are asserted in ONE prepared batch rather than four
// tests, because the claim is that no position was missed — four
// separate greens cannot say that, and a fifth position added later
// fails here only if this one sweeps them together.
func TestPreparedWidthReachesEveryPropertyPosition(t *testing.T) {
	rec := graph.RecordOf([]graph.RecordField{
		{Name: "city", Type: graph.TypeString},
		{Name: "zip", Type: graph.TypeInt32, NotNull: true},
	})
	person := graph.LabelSetKey("Person")

	in := codegen.Input{
		Schema: schema.Schema{
			Name: "Test",
			Nodes: map[graph.LabelSetKey]schema.NodeType{
				person: {KeyLabels: person, CompleteLabels: person, Name: "Person", Properties: map[string]schema.Property{
					"addr": {Name: "addr", Type: rec},
				}},
			},
		},
		Queries: []codegen.NamedQuery{{
			Name:        "Fetch",
			Cardinality: queryfile.CardinalityMany,
			SourceText:  "MATCH (n) RETURN n.addr AS addr, n.addrs AS addrs",
			Validated: resolver.ValidatedQuery{
				Statement:  resolver.StatementRead,
				Parameters: []resolver.ResolvedParameter{{Name: "p", Type: resolver.ResolvedProperty{Type: rec}}},
				Columns: []resolver.Column{
					{Name: "addr", Type: resolver.ResolvedProperty{Type: rec}},
					{Name: "addrs", Type: resolver.ResolvedProperty{Type: graph.ListOf(rec, true)}},
				},
			},
		}},
	}

	prepared, err := codegen.Prepare(in, stubTypeMap{}, "")
	require.NoError(t, err)

	entityField := prepared.Entities[0].Fields[0]
	require.Equal(t, "addr", entityField.PropName)
	require.Equal(t, rec, entityField.Width, "the entity-property position drops the width")
	require.Equal(t, "property:"+string(rec), entityField.GoType)

	param := prepared.Queries[0].ParamFields[0]
	require.Equal(t, "p", param.RawName)
	require.Equal(t, rec, param.Width, "the query-parameter position drops the width")
	require.Equal(t, "property:"+string(rec), param.GoType)

	column := prepared.Queries[0].RowFields[0]
	require.Equal(t, "addr", column.ColumnName)
	require.Equal(t, codegen.ColumnProperty, column.Kind,
		"a record column is still a property value; no new ColumnKind is minted for it (spec §6)")
	require.Equal(t, rec, column.Width, "the query-column position drops the width")
	require.Equal(t, "property:"+string(rec), column.GoType)

	listCol := prepared.Queries[0].RowFields[1]
	require.Equal(t, codegen.ColumnList, listCol.Kind)
	require.Equal(t, graph.ListOf(rec, true), listCol.Width,
		"a list column carries the width the AUTHOR declared, not its element's — the element's is on ListElem")
	require.NotNil(t, listCol.ListElem)
	require.Equal(t, rec, listCol.ListElem.Width, "the list-element position drops the width")
	require.Equal(t, "property:"+string(rec), listCol.ListElem.GoType)
}

// TestPreparedWidthIsEmptyWhereNoPropertyTypeWasResolved is the negative
// half, and it is the one that decides what render may READ off Width.
// A whole-node column, a temporal expression and an unknown-typed
// projection are not property values: no graph.PropertyType was ever
// resolved for them, so Width is the zero PropertyType and a render arm
// dispatching on Width.Kind() must not be reached for one.
//
// Without this, the natural mistake is to fill Width with something
// plausible at those positions — the entity struct name, or a scalar
// spelling — and a Kind() over that answers KindScalar, which is a
// silent wrong answer rather than an absent one.
func TestPreparedWidthIsEmptyWhereNoPropertyTypeWasResolved(t *testing.T) {
	person := graph.LabelSetKey("Person")
	in := codegen.Input{
		Schema: schema.Schema{
			Name: "Test",
			Nodes: map[graph.LabelSetKey]schema.NodeType{
				person: {KeyLabels: person, CompleteLabels: person, Name: "Person", Properties: map[string]schema.Property{
					"name": {Name: "name", Type: graph.TypeString},
				}},
			},
		},
		Queries: []codegen.NamedQuery{{
			Name:        "Fetch",
			Cardinality: queryfile.CardinalityMany,
			SourceText:  "MATCH (n) RETURN n AS n, date() AS d, x AS u",
			Validated: resolver.ValidatedQuery{
				Statement: resolver.StatementRead,
				Columns: []resolver.Column{
					{Name: "n", Type: resolver.ResolvedNode{Labels: person}},
					{Name: "d", Type: resolver.ResolvedTemporal{Kind: resolver.TemporalDate}},
					{Name: "u", Type: resolver.ResolvedUnknown{}},
				},
			},
		}},
	}

	prepared, err := codegen.Prepare(in, stubTypeMap{}, "")
	require.NoError(t, err)

	for _, row := range prepared.Queries[0].RowFields {
		require.Empty(t, row.Width,
			"column %q has Kind %v, which resolved no property type, so Width must stay the zero value rather "+
				"than carry a spelling Kind() would answer KindScalar for", row.ColumnName, row.Kind)
		require.NotEmpty(t, row.GoType, "column %q lost its carrier text", row.ColumnName)
	}
}

// An unknown column carries no NOT NULL for a null gate to enforce:
// a.dates[0] over a node with no dates is a null the graph holds (bd
// gqlc-14u0l), and a literal null holds nothing else (bd gqlc-gem1p), so
// both row fields are nullable on every target. A string scalar stays
// non-nullable, so the null arm is the only scalar that moved.
func TestAnUntypedColumnIsPlannedNullable(t *testing.T) {
	in := codegen.Input{
		Schema: schema.Schema{Name: "Test"},
		Queries: []codegen.NamedQuery{{
			Name:        "Fetch",
			Cardinality: queryfile.CardinalityOne,
			SourceText:  "RETURN foo(1) AS u, null AS n, 's' AS s",
			Validated: resolver.ValidatedQuery{
				Statement: resolver.StatementRead,
				Columns: []resolver.Column{
					{Name: "u", Type: resolver.ResolvedUnknown{}},
					{Name: "n", Type: resolver.ResolvedScalar{Kind: resolver.ScalarNull}},
					{Name: "s", Type: resolver.ResolvedScalar{Kind: resolver.ScalarString}},
				},
			},
		}},
	}

	prepared, err := codegen.Prepare(in, stubTypeMap{}, "")
	require.NoError(t, err)
	rows := prepared.Queries[0].RowFields
	require.Len(t, rows, 3)
	for _, row := range rows[:2] {
		require.Equal(t, codegen.ColumnAny, row.Kind, "column %q", row.ColumnName)
		require.True(t, row.Nullable, "column %q: a non-nullable untyped column fails the row on a null the graph holds", row.ColumnName)
	}
	require.Equal(t, "any", rows[0].GoType)
	require.Equal(t, "scalar:null", rows[1].GoType, "the null scalar's carrier comes from the type map")
	require.Equal(t, codegen.ColumnScalar, rows[2].Kind)
	require.False(t, rows[2].Nullable, "a literal string is never null")
}
