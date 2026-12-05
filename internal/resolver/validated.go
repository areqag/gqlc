package resolver

import (
	"encoding/json"
	"strconv"

	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// ValidatedQuery is the resolver's output: resolved result columns, resolved
// parameters, and the statement kind codegen keys its transaction-mode decision
// on. Provisional through R7; a future ADR — the ADR 0008 analogue — freezes
// the shape once the resolver is feature-complete (ADR 0009). R5 adds the
// folded Distinct axis (RETURN DISTINCT / WITH DISTINCT anywhere OR any
// UnionDistinct combinator), always-emit per §3.2.
type ValidatedQuery struct {
	Columns    []Column            `json:"columns"`
	Parameters []ResolvedParameter `json:"parameters"`
	Statement  StatementKind       `json:"statement"`
	Distinct   bool                `json:"distinct"`

	// Warnings are non-fatal diagnostics about a decision the resolver made
	// that the author cannot see in the generated code (ADR 0032). A query
	// carrying warnings still resolves and still generates; the pipeline
	// carries them to stderr alongside the run rather than failing it.
	//
	// Omitted from JSON when empty, so the corpus goldens of every query that
	// warns about nothing are unchanged. A warning is an event; an
	// always-emitted empty list would put a shape into 200-odd goldens that
	// says nothing.
	Warnings []Warning `json:"warnings,omitempty"`
}

// Warning is one non-fatal resolver diagnostic and the detector that raised it.
//
// The producer tag is here because ADR 0032 ruled that the string lane becomes
// a tagged struct BEFORE a third detector arrives, and the wrong-orientation
// drop is the second. Text alone cannot answer "which detector said this",
// which is what per-project suppression will need to select on; recovering it
// by matching message prose would couple suppression to wording.
//
// Deliberately two strings. No severity (every entry is a warning), no source
// position (the resolver's diagnostics place themselves in the author's own
// query text instead), and no interface — a struct that grows those before a
// caller needs them is the framework ADR 0032 declined to build.
type Warning struct {
	// Producer names the detector, in kebab-case.
	Producer string `json:"producer"`
	// Text is the whole human-facing line, actionable read alone on stderr.
	Text string `json:"text"`
}

// The producer tags. Constants rather than literals at the append sites so two
// detectors cannot drift into two spellings of one tag.
const (
	producerUndeclaredRelationshipType = "undeclared-relationship-type"
	producerWrongOrientationDrop       = "wrong-orientation-drop"
)

// Column is one result column in projection order: its name (an explicit alias
// or the parser's source-text name, verbatim from ReturnItem.Name) and its
// resolved type. R5 adds the per-column GroupingKey axis (§3.2.1), true iff
// the column participates in the openCypher implicit-grouping key set for
// branch 0's final Part (§4.5.2). Uniform-exclude posture: ExprProjection
// residuals are never grouping keys.
type Column struct {
	Name        string       `json:"name"`
	Type        ResolvedType `json:"type"`
	GroupingKey bool         `json:"groupingKey"`
}

// ResolvedParameter is one query parameter in query-wide first-appearance
// order: its name and its resolved type. R2 unifies the type across the
// parameter's Uses per §4.6/§4.8 of the R2 spec; a conflict short-circuits
// with ErrParameterTypeConflict.
type ResolvedParameter struct {
	Name string       `json:"name"`
	Type ResolvedType `json:"type"`
}

// StatementKind mirrors query.StatementKind but is redeclared locally so the
// codegen-facing wire shape of ValidatedQuery does not force consumers to
// import internal/query. Wire tags match query.StatementKind so an
// errors.Is-style equivalence check works when a consumer already holds both.
type StatementKind int

const (
	// StatementRead is a query composed only of reading clauses. Zero-value
	// default.
	StatementRead StatementKind = iota
	// StatementWrite is a query with at least one write clause at outer
	// scope.
	StatementWrite
)

// String is the wire tag ("read" / "write"). Single source the JSON encoding
// derives from.
func (k StatementKind) String() string {
	if k == StatementWrite {
		return "write"
	}
	return "read"
}

// MarshalJSON renders a StatementKind as its wire string.
func (k StatementKind) MarshalJSON() ([]byte, error) {
	return json.Marshal(k.String())
}

// ResolvedType is the sum of resolved types. Each variant carries a
// String() wire tag and a MarshalJSON that emits a tagged-union object with a
// "kind" discriminator, so the golden encoding is stable and readable. R0
// contributes ResolvedNode and ResolvedProperty; R1 adds ResolvedEdge; R2
// adds ResolvedScalar, ResolvedTemporal, ResolvedList, and ResolvedUnknown
// (§3 of the R2 spec); R3 adds ResolvedEdgeUnion.
//
// isResolvedType is unexported, so a method of that name in another package
// does not satisfy this interface and the eight variants are the whole set of
// types that DECLARE the marker. That is narrower than a closed sum. Two
// constructions obtain the marker without declaring it, and they nest, so the
// set of types satisfying ResolvedType has no bound:
//
//   - The pointer form of a variant. Both isResolvedType and String take
//     value receivers, and a pointer's method set contains its value methods,
//     so *ResolvedNode satisfies ResolvedType while `case ResolvedNode:` does
//     not match it.
//   - A struct embedding a variant. Go promotes an embedded type's
//     unexported methods, so `struct{ resolver.ResolvedNode }` satisfies
//     ResolvedType from any package in the module without naming the marker
//     at all.
//
// A type switch whose arms are the eight variants matches neither
// construction, so control reaches its default, or leaves the switch where
// it has none. A default documented as dead on that reasoning is wrong
// rather than merely pessimistic: codegen tagged two branches
// //gqlc:unreachable on it and an assembled Input reached both (gqlc-h4ug).
// A default an earlier check shadows is a different claim, resting on that
// check refusing whatever would reach this one rather than on this set being
// bounded (codegen-sentinel-taxonomy.md §3).
// TestResolvedTypeSumIsNotClosed measures both constructions against all
// eight arms from outside the package. The codegen default arms refuse
// whatever reaches them; their rows stay in §2 permanently
// (codegen-sentinel-taxonomy.md §5.1 step 5).
type ResolvedType interface {
	String() string
	isResolvedType()
}

// ResolvedNode is a whole-entity projection whose Ref names a node binding,
// keyed by the resolved node type's identity. R4 adds Nullable:
// the binding's effective nullability after R4 regime-(a) demotion — true iff
// the binding was first introduced in an OPTIONAL MATCH clause AND no
// non-nullable edge in the pattern proves its existence.
type ResolvedNode struct {
	// Labels is the resolved node type's KEY label set — its identity, and
	// the axis codegen indexes its entity table on. Never the complete one.
	Labels   graph.LabelSetKey `json:"labels"`
	Nullable bool              `json:"nullable"`
}

// String is the wire tag "node".
func (ResolvedNode) String() string { return "node" }

// MarshalJSON emits a tagged-union object with a "kind" discriminator plus
// the R4 nullable bit.
func (n ResolvedNode) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind     string            `json:"kind"`
		Labels   graph.LabelSetKey `json:"labels"`
		Nullable bool              `json:"nullable"`
	}{Kind: n.String(), Labels: n.Labels, Nullable: n.Nullable})
}

func (ResolvedNode) isResolvedType() {}

// ResolvedProperty is a property-of-entity projection or an inline-map
// parameter use: the schema's normalised property type plus the nullability
// bit. The R0 resolver produces this variant for both a projected property
// column and an inline-map parameter (§4.3).
type ResolvedProperty struct {
	Type     graph.PropertyType `json:"type"`
	Nullable bool               `json:"nullable"`
}

// String is a diagnostic Stringer, composing the property-type family into
// the tag so a reader distinguishes ResolvedProperty{INT32} from
// ResolvedProperty{INT64} at a glance. It is NOT the wire tag — the JSON
// encoding is emitted by MarshalJSON, whose "kind" discriminator is the bare
// string "property".
func (p ResolvedProperty) String() string { return "property:" + string(p.Type) }

// MarshalJSON emits a tagged-union object with a "kind" discriminator plus the
// property type and nullability bit.
func (p ResolvedProperty) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind     string             `json:"kind"`
		Type     graph.PropertyType `json:"type"`
		Nullable bool               `json:"nullable"`
	}{Kind: "property", Type: p.Type, Nullable: p.Nullable})
}

func (ResolvedProperty) isResolvedType() {}

// ResolvedEdge is a whole-entity edge projection: the schema's canonical
// (source, label, target) triple plus (R4) the binding's effective
// nullability. R4 semantics identical to ResolvedNode: true iff the edge
// binding was first introduced in an OPTIONAL MATCH and R4 demotion could
// not prove it non-nullable. R1 introduces the shape; R3 keeps it for
// single-candidate edges; R4 adds Nullable.
type ResolvedEdge struct {
	EdgeKey  schema.EdgeKey `json:"edgeKey"`
	Nullable bool           `json:"nullable"`
}

// String is the wire tag "edge".
func (ResolvedEdge) String() string { return "edge" }

// MarshalJSON emits a tagged-union object with a "kind" discriminator plus
// the R4 nullable bit.
func (e ResolvedEdge) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind     string         `json:"kind"`
		EdgeKey  schema.EdgeKey `json:"edgeKey"`
		Nullable bool           `json:"nullable"`
	}{Kind: e.String(), EdgeKey: e.EdgeKey, Nullable: e.Nullable})
}

func (ResolvedEdge) isResolvedType() {}

// ResolvedEdgeUnion is a multi-candidate edge whole-entity projection: the
// closed set of schema EdgeKeys the resolver committed for a multi-type edge
// binding whose labels (or the label × orientation cross-product for an
// undirected multi-type edge) resolve to more than one edge in the schema.
// Produced by R3 for a RefProjection whose Ref names an EdgeBinding with a
// multi-candidate committed set. The single-candidate case stays ResolvedEdge.
// EdgeKeys is deterministic (canonical order per R3 spec §4.4) and non-empty
// with len >= 2; the empty case is ErrUnknownEdge, the single case is
// ResolvedEdge.
type ResolvedEdgeUnion struct {
	EdgeKeys []schema.EdgeKey `json:"edgeKeys"`
	Nullable bool             `json:"nullable"`
}

// String is the wire tag "edgeUnion".
func (ResolvedEdgeUnion) String() string { return "edgeUnion" }

// MarshalJSON emits a tagged-union object with a "kind" discriminator plus
// the ordered candidate slice and the R4 nullable bit. Every union member
// shares one Nullable — the axis is on the binding, not the schema side.
func (u ResolvedEdgeUnion) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind     string           `json:"kind"`
		EdgeKeys []schema.EdgeKey `json:"edgeKeys"`
		Nullable bool             `json:"nullable"`
	}{Kind: u.String(), EdgeKeys: u.EdgeKeys, Nullable: u.Nullable})
}

func (ResolvedEdgeUnion) isResolvedType() {}

// ResolvedScalar carries a parser-coarse scalar kind: an openCypher literal
// or an integer clause slot (SKIP / LIMIT). Distinct from ResolvedProperty,
// which carries a bit-width family from the schema (ADR 0002). Introduced at
// R2 (§3.1).
type ResolvedScalar struct {
	Kind Scalar `json:"scalar"`
}

// Scalar is the closed enum of parser-coarse scalar kinds. Mirrors
// query.Type's scalar sub-sum (bool, int, float, string, null, map). The int
// clause-slot witness (ClauseSlotUse -> ScalarInt) is a producer, not a new
// variant.
type Scalar int

const (
	// ScalarBool is the openCypher boolean literal / predicate result.
	ScalarBool Scalar = iota
	// ScalarInt is an integer literal or a SKIP/LIMIT clause slot.
	ScalarInt
	// ScalarFloat is a floating-point literal.
	ScalarFloat
	// ScalarString is a string literal.
	ScalarString
	// ScalarNull is the openCypher NULL literal.
	ScalarNull
	// ScalarMap is a map literal.
	ScalarMap

	// ScalarCount is how many members the vocabulary has, taken from iota
	// one line past the last of them rather than from that member's
	// ordinal, for the reason [TemporalCount] gives at length: a kind
	// appended above leaves the last member's ordinal alone, so
	// `int(ScalarMap)+1` would stay 6 and a sweep sized by it would go on
	// claiming to be whole while missing the new kind. This moves.
	//
	// Typed int rather than Scalar so it is a count and not a value, which
	// also keeps it out of the enum: an exhaustive switch over Scalar
	// neither needs an arm for it nor may have one.
	ScalarCount int = iota
)

// ScalarValues is the whole scalar vocabulary in declaration order.
//
// It exists so a sweep can state MEMBERSHIP rather than size. A test
// holding its table to len(table) == ScalarCount passes on a table that
// names one kind twice and another not at all, which is the shape a
// hand-edited table actually takes; comparing against this answers which
// kinds are missing by name (bd gqlc-fb4a).
//
// Built from the [ScalarCount] sentinel rather than from a written-out
// list, so it cannot fall behind the constant block the way a second
// enumeration would.
func ScalarValues() []Scalar {
	vs := make([]Scalar, ScalarCount)
	for i := range vs {
		vs[i] = Scalar(i)
	}
	return vs
}

// String is the wire tag ("bool" / "int" / "float" / "string" / "null" /
// "map"). Single source the JSON encoding derives from.
//
// A value the constant block does not name renders as Scalar(<n>), the form
// stringer emits, rather than falling through to a member's own tag. It used
// to answer "bool" — ScalarBool's tag, and ScalarBool is the zero value, so it
// had no arm of its own either; the reasoning [Temporal.String] gives applies
// here unchanged, and this is that fix applied to the member that did not get
// it. Every declared member now has its own arm, so the default answers for
// the undeclared alone.
func (s Scalar) String() string {
	//gqlc:default-ok it answers for undeclared values alone, and the arm every declared member needs is checked by name in TestScalarStringAnswersForDeclaredKindsAlone rather than by exhaustive
	switch s {
	case ScalarBool:
		return "bool"
	case ScalarInt:
		return "int"
	case ScalarFloat:
		return "float"
	case ScalarString:
		return "string"
	case ScalarNull:
		return "null"
	case ScalarMap:
		return "map"
	default:
		return "Scalar(" + strconv.Itoa(int(s)) + ")"
	}
}

// MarshalJSON renders a Scalar as its wire string.
func (s Scalar) MarshalJSON() ([]byte, error) { return json.Marshal(s.String()) }

// String includes the scalar kind so conflict messages name the exact subtype.
func (r ResolvedScalar) String() string { return "scalar(" + r.Kind.String() + ")" }

// MarshalJSON emits a tagged-union object with a "kind" discriminator plus the
// scalar kind.
func (r ResolvedScalar) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind   string `json:"kind"`
		Scalar Scalar `json:"scalar"`
	}{Kind: "scalar", Scalar: r.Kind})
}

func (ResolvedScalar) isResolvedType() {}

// ResolvedTemporal carries an openCypher temporal kind — the full temporal
// set (date, time, localtime, datetime, localdatetime, duration), distinct
// from ResolvedProperty's DATE / TIMESTAMP bit-width families (ADR 0002).
// R2 draws the storage-vs-expression line (§3.2).
type ResolvedTemporal struct {
	Kind Temporal `json:"temporal"`
}

// Temporal is the closed enum of openCypher temporals.
type Temporal int

const (
	// TemporalDate is the openCypher DATE.
	TemporalDate Temporal = iota
	// TemporalTime is the openCypher TIME (zoned).
	TemporalTime
	// TemporalLocalTime is the openCypher LOCAL TIME.
	TemporalLocalTime
	// TemporalDateTime is the openCypher DATETIME (zoned).
	TemporalDateTime
	// TemporalLocalDateTime is the openCypher LOCAL DATETIME.
	TemporalLocalDateTime
	// TemporalDuration is the openCypher DURATION.
	TemporalDuration

	// TemporalCount is how many members the vocabulary has, taken from
	// iota one line past the last of them rather than from that member's
	// ordinal. The difference is the whole point: a kind appended above
	// leaves the last member's ordinal alone, so `int(TemporalDuration)+1`
	// stays 6 and a sweep sized by it goes on claiming to be whole while
	// missing the new kind. This moves.
	//
	// Typed int rather than Temporal so it is a count and not a value: an
	// untyped constant here would be assignable to Temporal, which is the
	// one thing a successor sentinel must never be. It is also therefore
	// not a member of the enum, so an exhaustive switch over Temporal
	// neither needs an arm for it nor may have one.
	TemporalCount int = iota
)

// TemporalValues is the whole temporal vocabulary in declaration order,
// and exists for the reason [ScalarValues] does: a sweep states which
// kinds it covers, not how many.
func TemporalValues() []Temporal {
	vs := make([]Temporal, TemporalCount)
	for i := range vs {
		vs[i] = Temporal(i)
	}
	return vs
}

// String is the wire tag ("date" / "time" / "localtime" / "datetime" /
// "localdatetime" / "duration"). Single source the JSON encoding derives
// from.
//
// A value the constant block does not name renders as Temporal(<n>), the
// form stringer emits, rather than falling through to a member's own tag.
// It used to answer "date" — TemporalDate's tag, and TemporalDate is the
// zero value, so it had no arm of its own either. An unnamed kind was
// therefore indistinguishable from a named one in an error message, in
// JSON, and to any caller trying to establish where the enum ends: adding
// a seventh member without an arm here changed nothing observable. Every
// declared member now has its own arm, so the default answers for the
// undeclared alone.
func (t Temporal) String() string {
	//gqlc:default-ok it answers for undeclared values alone, and the arm every declared member needs is checked by name in TestTemporalStringerAnswersForDeclaredKindsAlone rather than by exhaustive
	switch t {
	case TemporalDate:
		return "date"
	case TemporalTime:
		return "time"
	case TemporalLocalTime:
		return "localtime"
	case TemporalDateTime:
		return "datetime"
	case TemporalLocalDateTime:
		return "localdatetime"
	case TemporalDuration:
		return "duration"
	default:
		return "Temporal(" + strconv.Itoa(int(t)) + ")"
	}
}

// MarshalJSON renders a Temporal as its wire string.
func (t Temporal) MarshalJSON() ([]byte, error) { return json.Marshal(t.String()) }

// String includes the temporal kind so conflict messages name the exact subtype.
func (r ResolvedTemporal) String() string { return "temporal(" + r.Kind.String() + ")" }

// MarshalJSON emits a tagged-union object with a "kind" discriminator plus the
// temporal kind.
func (r ResolvedTemporal) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind     string   `json:"kind"`
		Temporal Temporal `json:"temporal"`
	}{Kind: "temporal", Temporal: r.Kind})
}

func (ResolvedTemporal) isResolvedType() {}

// ResolvedList is a list of elements. Element is the recursive resolved type
// of the list's element position. Introduced at R2 (§3.3); R3 widens the
// element vocabulary when the schema gains list-typed columns.
//
// Nullable is the LIST's own nullability and never its elements'. The two
// are independent positions: an unmatched OPTIONAL MATCH binds a whole
// var-length edge binding to null, while the elements of a path that did
// match are edges and are never individually null.
type ResolvedList struct {
	Element  ResolvedType `json:"element"`
	Nullable bool         `json:"nullable"`
}

// String is the wire tag "list".
func (ResolvedList) String() string { return "list" }

// MarshalJSON emits a tagged-union object with a "kind" discriminator plus
// the element type (itself tagged-union) and the R4 nullable bit.
func (r ResolvedList) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind     string       `json:"kind"`
		Element  ResolvedType `json:"element"`
		Nullable bool         `json:"nullable"`
	}{Kind: r.String(), Element: r.Element, Nullable: r.Nullable})
}

func (ResolvedList) isResolvedType() {}

// ResolvedUnknown is the resolver's honest posture when the parser was
// already TypeUnknown and no schema witness commits: a rich expression whose
// result type the parser could not compute (property-participating
// arithmetic, NULL propagation), a non-aggregate function call's result
// (function identity below the type-interface boundary, ADR 0005), a list
// literal whose element type the parser did not commit. Introduced at R2
// (§3.4).
type ResolvedUnknown struct{}

// String is the wire tag "unknown".
func (ResolvedUnknown) String() string { return "unknown" }

// MarshalJSON emits a tagged-union object with a "kind" discriminator; no
// extra fields.
func (r ResolvedUnknown) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind string `json:"kind"`
	}{Kind: r.String()})
}

func (ResolvedUnknown) isResolvedType() {}
