package age

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/resolver"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// ErrUnsupportedQuery is returned when a batch carries a query this
// backend has no emission for. Package-level so callers branch with
// errors.Is; the fail-site wraps it with the offending names — the
// schema/gql convention.
var ErrUnsupportedQuery = errors.New("unsupported query")

// ErrUnsupportedSchema is returned when a schema declares a shape this
// backend has no representation for. Package-level so callers branch
// with errors.Is; the fail-site wraps it with the offending names.
var ErrUnsupportedSchema = errors.New("unsupported schema")

// ErrRelationshipTypeAlternation is returned when a batch carries a
// query whose TEXT spells a relationship-type alternation, which Apache
// AGE 1.7.0's parser has no production for. It is deliberately not
// ErrUnsupportedQuery: that sentinel says this backend has no emission
// for a shape, and here the emission is not the obstacle — the text is,
// and the author's fix is a rewrite of the query rather than a different
// projection. A caller branching on the two gets two different answers
// because there are two.
var ErrRelationshipTypeAlternation = errors.New("relationship type alternation")

// ErrUndefinedFunction is returned when a batch carries a query whose
// TEXT calls a function Apache AGE 1.7.0 does not define. Separate from
// ErrRelationshipTypeAlternation for the same reason that one is
// separate from ErrUnsupportedQuery: the two are different obstacles
// with different fixes — one is rewritten as several queries, the other
// is computed in Go and bound — and a caller told only "the text is
// wrong" has been told less than the gate knows. Which names are refused
// is decided by the probe table in dialect.go, and only by it.
var ErrUndefinedFunction = errors.New("undefined function")

// ErrUndefinedSpatialFunction is returned when a batch carries a query
// whose TEXT calls a spatial constructor Apache AGE 1.7.0 does not
// define. The server answers it in the same error class as the names
// behind ErrUndefinedFunction — SQLSTATE 42883 — and it is a separate
// sentinel all the same, because a sentinel here is chosen by the FIX
// and not by the SQLSTATE. The temporal gap's remedy is to compute the
// value in Go and bind it, or to generate against a neo4j target, and
// neither answers a spatial call; a caller branching on
// ErrUndefinedFunction would be handed a remedy for a question it did
// not ask. Which names are refused is decided by the probe table in
// dialect.go, and only by it.
var ErrUndefinedSpatialFunction = errors.New("undefined spatial function")

// ErrUndefinedNamespace is returned when a batch carries a query whose
// TEXT calls a function under a NAMESPACE Apache AGE 1.7.0 has no schema
// for. It is the one gap in this table whose refusal is not about a
// function at all: PostgreSQL reads an openCypher namespace as a schema
// qualifier and resolves it BEFORE looking for any function, so the
// server answers SQLSTATE 3F000 invalid_schema_name and names the
// NAMESPACE, never the function. That is why it cannot be a name in the
// catalogue behind ErrUndefinedFunction — a row there has to be named by
// its own probe's answer, and this answer names no function — and why
// the remedy prose says "no schema" where the others say "no such
// function".
//
// "Namespace" is the grammar's own word (Cypher.g4 §oC_Namespace).
// "Schema" is one server's reading of it, so it belongs in the
// diagnostic, where it quotes the answer the author will see, and not in
// the sentinel, where it would name the construct after that reading.
//
// Which namespaces are refused is decided by the probe table in
// dialect.go, and only by it.
var ErrUndefinedNamespace = errors.New("undefined namespace")

// Sentinels names this backend's user-reachable refusals for a consumer
// that must not import this package to learn them — the conformance
// corpus, which reaches every backend through the composed registry and
// so has no spelling for a backend-local sentinel unless the name
// travels with the value. The keys are the fully-qualified form a
// fixture manifest's expectedError carries, "<package>.<ExportedVar>".
//
// Every sentinel above is here, and TestSentinelsNamesEveryRefusal reads
// this package's source to hold that true as sentinels are added. A name
// published here is one the corpus is required to witness with an
// invalid fixture, so this map is a promise and not an inventory: a
// refusal no fixture can reach does not belong in it.
func Sentinels() map[string]error {
	return map[string]error{
		"age.ErrUnsupportedQuery":            ErrUnsupportedQuery,
		"age.ErrUnsupportedSchema":           ErrUnsupportedSchema,
		"age.ErrRelationshipTypeAlternation": ErrRelationshipTypeAlternation,
		"age.ErrUndefinedFunction":           ErrUndefinedFunction,
		"age.ErrUndefinedSpatialFunction":    ErrUndefinedSpatialFunction,
		"age.ErrUndefinedNamespace":          ErrUndefinedNamespace,
	}
}

// wireEntities pairs every entity with the form it takes on the wire,
// failing a schema that declares a node or edge type under more than one
// label. The refusal is over the whole entity table rather than over the
// columns the batch projects, and takes the batch's queries with it
// (ADR 0027); queries is how many, which the diagnostic states.
func wireEntities(entities []codegen.Entity, queries int) ([]wiredEntity, error) {
	wired := make([]wiredEntity, 0, len(entities))
	var refused []codegen.Entity
	for _, e := range entities {
		w, ok := wireEntity(e)
		if !ok {
			refused = append(refused, e)
			continue
		}
		wired = append(wired, w)
	}
	if len(refused) == 0 {
		return wired, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrUnsupportedSchema, multiLabelDiagnostic(refused, queries))
}

// multiLabelDiagnostic is what an author meets when a schema keys a type
// on more than one label and the target is AGE. It is where the posture
// is recorded for the person hitting it, so it carries four things: which
// types are refused and the labels each is keyed on, why AGE cannot hold
// them, that the refusal is the whole batch's rather than the projecting
// queries', and the two ways out.
//
// It names the refused types and nothing else. A message listing the
// whole entity table would say which types exist, not which need editing.
func multiLabelDiagnostic(refused []codegen.Entity, queries int) string {
	named := make([]string, 0, len(refused))
	for _, e := range refused {
		labels := keyLabels(e)
		named = append(named, fmt.Sprintf("%s type %s, keyed on %d labels (%s)",
			entityKindNoun(e.Kind), e.Name, len(labels), strings.Join(labels, ", ")))
	}
	queryNoun := "queries"
	if queries == 1 {
		queryNoun = "query"
	}
	return fmt.Sprintf(
		"Apache AGE stamps exactly one label on a vertex or an edge and its parser has no syntax for a second: "+
			"`CREATE (x:A:B)` is a syntax error, not a value AGE rejects. "+
			"So a type keyed on more than one label names an element no graph this backend can address ever holds, "+
			"and no value matching such a type can arrive to be decoded. "+
			"This schema declares %d of them: %s. "+
			"Refusing a type refuses the whole schema, and this batch's %d %s with it, "+
			"including every query that projects none of them — gqlc names an entity for every type a schema declares "+
			"and the generated Go surface does not vary by backend, so emitting here would declare each refused type "+
			"with a label check nothing could satisfy. "+
			"Give each a single key label, or generate this schema against a neo4j target.",
		len(refused), strings.Join(named, "; "), queries, queryNoun)
}

// keyLabels is the label set an entity is keyed on, which is the axis
// AGE cannot hold more than one member of.
func keyLabels(e codegen.Entity) []string {
	if e.Kind == codegen.EntityNode {
		return e.Labels.Split()
	}
	return e.EdgeKey.KeyLabels.Split()
}

// entityKindNoun names an entity kind as the schema's own vocabulary
// spells it, so the diagnostic points at a declaration the author wrote.
func entityKindNoun(k codegen.EntityKind) string {
	if k == codegen.EntityNode {
		return "node"
	}
	return "edge"
}

// rejectOffsetSidecarCollisions fails a schema in which the property
// name this backend derives for a field's zone is already a property the
// author declared. The derived name is read out of the same property map
// the declared one is, so a schema holding both gives one key two
// readers: the declared property fills its own struct field and is then
// read a second time as an offset, re-zoning the instant by whatever it
// holds. Where the declared width is not an integer the second read
// fails outright, so a vertex carrying the property does not decode at
// all.
//
// Which fields derive a name, and what that name is, are offsetSidecar's
// answers — the same call the decode makes — so this covers exactly the
// fields whose decode reads a sidecar.
//
// Reported as codegen.ErrPropertyFieldCollision because that is what it
// is — two properties on one entity contending for a single name — even
// though only one of the two appears in the schema text. Fields arrive
// map-key sorted, so the first offender is the same one on every run.
func rejectOffsetSidecarCollisions(entities []codegen.Entity) error {
	for _, e := range entities {
		declared := make(map[string]struct{}, len(e.Fields))
		for _, f := range e.Fields {
			declared[f.PropName] = struct{}{}
		}
		for _, f := range e.Fields {
			sidecar, derived := offsetSidecar(f)
			if !derived {
				continue
			}
			if _, taken := declared[sidecar]; !taken {
				continue
			}
			return fmt.Errorf("%w: entity %q declares property %q, which is where the Apache AGE backend stores property %q's zone — one key with two readers, so an instant would come back re-zoned by the declared value",
				codegen.ErrPropertyFieldCollision, e.Name, sidecar, f.PropName)
		}
	}
	return nil
}

// nameBackend adds this backend's name to a width or a temporal kind the
// shared phases refused. Both refusals come from asking this package's
// type table, so they are this backend's answer and not a property of the
// schema or of the query: a run emitting several targets has to say which
// of them has no carrier. Every other refusal follows from the input
// alone, so wrapping it here would misattribute it.
//
// EXCEPT where the width is one NO backend carries, which is the whole of
// what this function does beyond its neo4j twin. The rule both obey is
// ADR 0035's: a backend names itself exactly when another enrolled
// backend answers the same declaration differently, because attribution
// implicates contingency — naming a backend tells the author "this is
// this backend's answer, and another may differ". This table's refused
// set has two parts and only one of them is contingent. BYTES and a
// list whose element carries a zone are refusals neo4j does not share, and
// the name is owed and load-bearing there. The eight oversized numerics are
// permanently out on every target under spec §9, so the suffix would
// point an author at a search for a target that carries INT128 when the
// only repair is the declared width the message already names.
//
// The counter-argument gqlc-oxgyt filed this under, answered rather than
// dropped: emission short-circuits per target, so an author may see only
// one target's refusal, and naming the target that failed is orienting
// even when every target would fail. What the suffix adds is not "this
// target failed" — the author chose the target and the refusal is the
// only one they are looking at — it is "another target may differ", which
// on these eight is false. The entity, the property and the width are all
// still named, so nothing that localises the defect is lost.
func nameBackend(err error) error {
	if !errors.Is(err, codegen.ErrUnrepresentableWidth) && !errors.Is(err, codegen.ErrUnrepresentableTemporal) {
		return err
	}
	width, known := codegen.RefusedWidth(err)
	if known && carriedByNoBackend(width) {
		return err
	}
	if known && width.Kind() == graph.KindVector {
		return fmt.Errorf("%w, which the Apache AGE backend has no carrier for: %s", err, vectorRefusalReason)
	}
	return fmt.Errorf("%w, which the Apache AGE backend has no carrier for", err)
}

// vectorRefusalReason is why this backend refuses VECTOR rather than storing
// it as the agtype list it could round-trip as (owner ruling, ADR 0051). The
// refusal carries it because the obvious objection — AGE stores lists — is
// true, and an author reading a bare "no carrier" would reach for it.
const vectorRefusalReason = "AGE has no vector type and no vector functions (no similarity search, " +
	"no dimension enforcement), so a vector stored as an agtype list would round-trip but lose its " +
	"query semantics, and VECTOR would mean different things on different backends"

// carriedByNoBackend reports whether a width is one spec §9 puts out of
// reach of every enrolled target rather than of this one —
// uncarriedEverywhere, at any container depth.
//
// This is a claim about backends this package cannot see, which is why it
// is not asserted here: TestAContingentRefusalNamesItsBackend
// (internal/cli/backends) is the composition root, the only layer holding
// the enrolled roster, and it reddens both ways — the day one of these
// widths gains a carrier somewhere, and the day a width refused here
// without a name turns out to be accepted elsewhere. neo4j's twin rests
// on the same measurement (see its nameBackend).
//
// A CONTAINER is universal exactly when it holds a universal width
// anywhere inside it, which is the direction that keeps the claim true: a
// list of INT128 is refused by every target because INT128 is, whatever
// else the list arm would have said, and a record with one such field is
// refused whole. The converse does not hold and is not claimed — a
// container refused for a reason of this backend's own, LIST<TIME> being
// the standing example, holds no universal width and keeps its name.
func carriedByNoBackend(pt graph.PropertyType) bool {
	if nestsAVector(pt) {
		return true
	}
	if pt.Kind() == graph.KindList {
		return carriedByNoBackend(pt.Elem())
	}
	if pt.Kind() == graph.KindRecord {
		return slices.ContainsFunc(pt.Fields(), func(f graph.RecordField) bool {
			return carriedByNoBackend(f.Type)
		})
	}
	return slices.Contains(uncarriedEverywhere, pt)
}

// nestsAVector reports whether a vector sits INSIDE a container of pt — a
// list element, a record field or a union member, at any depth. That is
// refused by every enrolled target: AGE refuses a vector anywhere, and
// neo4j refuses one inside a container on both majors (its typeMap's
// contained, ADR 0051). A bare vector is not here; neo4j-go-v6 carries it,
// so a refusal of one owes this backend's name.
func nestsAVector(pt graph.PropertyType) bool {
	inside := func(inner graph.PropertyType) bool {
		return inner.Kind() == graph.KindVector || nestsAVector(inner)
	}
	switch pt.Kind() {
	case graph.KindList:
		return inside(pt.Elem())
	case graph.KindRecord:
		return slices.ContainsFunc(pt.Fields(), func(f graph.RecordField) bool { return inside(f.Type) })
	case graph.KindUnion:
		return slices.ContainsFunc(pt.Members(), func(m graph.UnionMember) bool { return inside(m.Type) })
	case graph.KindScalar, graph.KindVector:
	}
	return false
}

// uncarriedEverywhere is the set carriedByNoBackend answers true for: the
// widths no enrolled target carries, so that a refusal of one withholds
// this backend's name.
//
// It is oversizedNumerics and nothing else. It held graph.TypeUUID too
// until neo4j gained a carrier for the width; the entry was removed in
// that same change, because it had gone from true to false and a stale
// one is AGE withholding a name it owes — the composition root reds on
// exactly that (TestAContingentRefusalNamesItsBackend). This table
// carries UUID itself since bd gqlc-ytf9, so the width is no longer a
// refusal of anyone's and has no place on either list.
//
// The remaining eight are of a different durability, which is why the
// two were separate lists while there were two: they are permanent under
// spec §9 — no Go builtin is that wide and none is coming.
var uncarriedEverywhere = slices.Clone(oversizedNumerics)

// oversizedNumerics are the eight widths of spec §9 — the numerics wider
// than any Go builtin, and the arbitrary-precision decimal. They are
// named again here rather than read off typeMap.Property's reject arm
// because that arm answers a different question: it names every width
// THIS table has no carrier for, BYTES among them, and BYTES is the
// contingent half this function exists to keep apart. What holds the two
// in step is TestAUniversallyUncarriedWidthIsRefusedWithoutTheBackendName, which is
// the cheap half of the claim; the expensive half — that no OTHER target
// carries them — is the composition root's.
var oversizedNumerics = []graph.PropertyType{
	graph.TypeInt128, graph.TypeInt256,
	graph.TypeUint128, graph.TypeUint256,
	graph.TypeFloat16, graph.TypeFloat128, graph.TypeFloat256,
	graph.TypeDecimal,
}

// rejectUnservedQueries fails a batch whose queries this backend cannot
// emit methods for, naming each one and the axis that dropped it. A
// generated package accounts for every query in its batch, and a query
// with no emission is one it cannot account for.
//
// The predicate keys on the backend's capability, not on the stage: the
// served set is exactly what the emitted decode and encode arms cover,
// so an arm added here widens it and an arm removed narrows it.
//
// It yields to rejectDialectGaps on a query whose text spells any of the
// constructs that gate reads, EXCEPT where the reason is the edge-union
// column. The exception is what the gate order is for: edgeUnionReason
// names the candidates the SCHEMA declares for the pattern, which the
// text cannot say, so it is the more informative of two answers to the
// same defect. Every OTHER reason answers a different defect — a list
// property, a map column, a list parameter — and printing it first costs
// the author a whole round: they fix the projection, regenerate, and
// only then learn the statement never parsed on this backend. The text
// is the obstacle underneath, because it has to be rewritten before any
// column question can be put to this server at all, so it goes first.
//
// Yielding is per query, not per batch: a sibling query whose reason
// this gate still owns is named here in the same run.
func rejectUnservedQueries(queries []codegen.NamedQuery) error {
	var dropped []string
	for _, q := range queries {
		reason, edgeUnion := unservedReason(q)
		if reason == "" {
			continue
		}
		if !edgeUnion && dialectGapFires(q.SourceText) {
			continue
		}
		dropped = append(dropped, q.Name+" ("+reason+")")
	}
	if len(dropped) == 0 {
		return nil
	}
	noun := "queries"
	if len(dropped) == 1 {
		noun = "query"
	}
	return fmt.Errorf("%w: the Apache AGE backend serves scalar and entity columns, so %d %s would be dropped: %s",
		ErrUnsupportedQuery, len(dropped), noun, strings.Join(dropped, ", "))
}

// unservedReason names the axis on which a query falls outside what this
// backend emits, or "" when every axis is served. Reading and writing
// both have an emission, and so does every cardinality either of them
// carries, so what is left to ask about is what the query carries across
// its columns and its parameters. Reported in the resolver's own type
// vocabulary, so the reason names the shape the author will find in
// their query.
//
// edgeUnion reports whether the reason came from an edge-union column,
// which is the one axis whose answer outranks the text gate's — see
// rejectUnservedQueries. It is read off the column's resolved type
// rather than off the reason string, because a reason is prose and
// matching prose would make the gate order turn on the wording.
// edgeUnionReason returns "" wherever it stands aside, so a non-empty
// reason from a ResolvedEdgeUnion column can only be its own.
//
// The assertion names the VALUE form only, and that is the answer this
// flag's contract wants rather than a form it forgets. What earns the rank
// is edgeUnionReason's text, which names the candidates the schema
// declares; unservedColumn reaches it from `case
// resolver.ResolvedEdgeUnion:`, which matches the value form and nothing
// else, so the assertion recognises exactly the arm that calls
// edgeUnionReason and no reason that function did not write.
//
// A pointer or embedded edge union satisfies resolver.ResolvedType without
// matching any arm, so it is refused at unservedColumn's fall-through
// instead. A pointer to the variant, and a struct embedding it and
// declaring no String, both leave the variant's own String shallowest in
// the method set, so their reason reads "projects edgeUnion": no candidate
// named, less than the alternation the text gate quotes back, so yielding
// to the text costs the author nothing the exception below is there to
// protect. Both forms are held to that exact reason by
// TestEdgeUnionRankingFlagNamesTheValueFormOnly, whose two rows redden if
// the assertion is widened to match them.
//
// A shallower String shadows the promoted one, and the fall-through then
// returns that method's text — an embedder can answer with the candidate
// names themselves and reach this function with the flag false and
// edgeUnionReason never called. So the reason's wording is not evidence of
// where it came from, and taking the rank off the column's type is what
// confines it to answers edgeUnionReason actually gave. The same test pins
// that shape.
//
// The parameter arm answers false without asking: a parameter is a schema
// property or it is nothing this backend encodes, and neither is an edge
// union, so a reason from that arm is always one the text outranks.
//
// The columns are read BEFORE the parameters, and that order is a
// decision, not a reading order. One reason is reported per query (ADR
// 0025), so a query unserved on both axes reports one of them — and only
// the column axis can carry the edge union, the single reason that
// outranks the text. Reading the parameters first would hand such a query
// its parameter's reason with edgeUnion=false, which makes the query yield
// to the text, and the author would get the alternation quoted back where
// the candidates the schema declares for the pattern were available:
// strictly less about the very same fix, which is the one trade the
// exception to the yield exists to avoid. The parameter's reason is not
// lost, only deferred — it is what the author is told once the column is
// repaired.
//
// Both halves are pinned by what the author is told:
// TestRejectsRelationshipTypeAlternation's "an edge-union column outranks
// an unserved parameter" for the order, and "an unserved parameter yields
// to the text" for the arm's false.
func unservedReason(q codegen.NamedQuery) (reason string, edgeUnion bool) {
	for _, col := range q.Validated.Columns {
		if r := unservedColumn(col.Type); r != "" {
			_, union := col.Type.(resolver.ResolvedEdgeUnion)
			return fmt.Sprintf("column %q %s", col.Name, r), union
		}
	}
	for _, param := range q.Validated.Parameters {
		if r := unservedParam(param.Type); r != "" {
			return "parameter $" + param.Name + " " + r, false
		}
	}
	return "", false
}

// edgeUnionReason is why an edge column with more than one candidate is
// not served, or "" when the reason is not this backend's to give. It is
// the one refusal here that is not about the wire: an agtype edge carries
// its label spelled exactly as the schema spells it, so a dispatch on
// that label would pick the right candidate. What fails is the
// statement, before any value exists to decode.
//
// Which half applies is read off the candidates, because a refusal has
// to describe the column in front of it, and a single sentence about '|'
// printed over both halves was false of the second.
//
// Candidates carrying DISTINCT labels can only have come from a pattern
// naming more than one relationship type, and openCypher writes that
// exactly one way. Cypher.g4's oC_RelationshipTypes admits a second type
// only after '|', and a re-bound relationship variable's occurrences
// intersect rather than accumulate (internal/query/cypher/pattern.go), so
// no run of single-type occurrences widens one either. Apache AGE 1.7.0
// has no '|' in its relationship detail — it answers such a pattern with
// `ERROR: syntax error at or near "|"`, SQLSTATE 42601, whatever
// surrounds it (verified against the image test/data/codegen pins;
// TestAGERefusesRelationshipTypeAlternation re-measures it on every run
// of the AGE live half and fails when it stops holding). Generated code
// runs the author's query text verbatim (ADR 0005), so emitting for the
// column would produce a package that compiles and whose every call is a
// server-side syntax error. Refusing here turns that into an answer the
// author gets from `gqlc generate` — for this column shape. The text
// shapes that reach no such column belong to the alternation gap in
// dialectGaps, which rejectDialectGaps runs (dialect.go).
//
// The labels are named as what they are — the candidates the schema
// declares for the pattern — and no alternation is quoted back, because
// the candidate set is a SUBSET of the types the pattern names: a type
// the schema does not declare is dropped during resolution
// (internal/resolver, edgeCandidates) and never reaches here (gqlc-1dmu
// is the missing diagnostic for that). Reconstructing ":A|B" from the
// survivors and calling it the author's alternation printed a query
// nobody wrote — the same defect as the sentence above, one layer in.
//
// A DUPLICATE label is a different failure and not this backend's. Two
// candidates under one label leave the emitted dispatch nothing to tell
// them apart, because an edge value carries its label and its properties
// and never its endpoint types; that is true on every backend alike and
// is what codegen.ErrUnrepresentableEdgeUnion says, so standing aside
// lets the portable answer through. What it stands aside on is the
// duplicate, and the duplicate is reachable with no alternation at all —
// one relationship type over a plural endpoint (ADR 0022), which is
// invalid/plural_endpoint_edge_union_shared_label, enrolled for this
// backend. A repeated label under a pattern that DOES spell one is
// answered by rejectDialectGaps instead — by its alternation gap — and
// rightly: the text has to be rewritten before the column question can
// even be asked of this server.
//
// The split here is read off the resolved candidates rather than off the
// query text, because a bare '|' is not a witness to anything: Cypher.g4
// spells it in three productions — oC_RelationshipTypes (line 255), the
// list/filter comprehension (395) and the pattern comprehension (398) —
// so `[x IN xs | x.n]` carries one and names no relationship type.
// Candidate labels are downstream of the parse and say which production
// ran; so is the parse the alternation gap's find runs —
// cypher.RelationshipTypeAlternations, reached through rejectDialectGaps
// — which asks the same question of the text the emission will ship.
//
// Nothing after this point catches a re-admission. Loosening the gate
// compile-validly leaves `gqlc generate` exiting 0 over Go that does not
// build: this package emits no sealed interface and no marker method for
// the column (render_models.go, writeEntities), so the querier references
// a type nothing declares. The corpus cannot see it either — the fence
// module compiles goldens, and with AGE un-enrolled from every
// edge_union_* fixture there is no AGE golden here to compile. What
// holds the refusal instead is the refusal itself, asserted at three
// seams: TestRejectsEdgeUnionColumns and TestRejectsQueriesItCannotServe
// on the gate, and TestRunApacheAgeRefusesEdgeUnions through the CLI.
// Restoring the emission means restoring a golden with it, or the
// compile fence stays out of reach.
func edgeUnionReason(u resolver.ResolvedEdgeUnion) string {
	labels := distinctEdgeLabels(u.EdgeKeys)
	// A duplicate label, or a candidate count the resolver never emits,
	// belongs to shared admission: it refuses both and names the pair or
	// the invariant, which this gate has nothing to add to.
	if len(u.EdgeKeys) < 2 || len(labels) != len(u.EdgeKeys) {
		return ""
	}
	return fmt.Sprintf(
		`binds more than one relationship type — %s, the candidates the schema declares for `+
			`its pattern — which openCypher spells only as an alternation, and Apache AGE `+
			`1.7.0's parser has no "|" in a relationship pattern: it answers one with %q `+
			`(SQLSTATE 42601)`,
		formatLabelList(labels[0], labels[1], labels[2:]...), `syntax error at or near "|"`)
}

// distinctEdgeLabels is the candidates' edge labels in candidate order —
// which is probe order, which is the order the pattern names them (R3
// §4.4) — with repeats dropped so the caller can compare the count
// against the candidate count.
func distinctEdgeLabels(keys []schema.EdgeKey) []string {
	out := make([]string, 0, len(keys))
	seen := make(map[graph.LabelSetKey]struct{}, len(keys))
	for _, k := range keys {
		if _, dup := seen[k.KeyLabels]; dup {
			continue
		}
		seen[k.KeyLabels] = struct{}{}
		out = append(out, string(k.KeyLabels))
	}
	return out
}

// formatLabelList renders two or more labels as English prose: "A and
// B", "A, B and C", "A, B, C and D". The first two are named parameters
// because one label is the input this has no rendering for and the
// refusal it serves has no meaning for.
//
// The signature refuses a caller holding no labels at all; it does not
// refuse one holding a single-element slice, which spreads into the
// first parameter and panics on the second. What keeps that away is
// edgeUnionReason's own `len(u.EdgeKeys) < 2` arm, and the subtest that
// exercises it is TestRejectsEdgeUnionColumns/a_single_candidate.
func formatLabelList(first, second string, rest ...string) string {
	all := append([]string{first, second}, rest...)
	return strings.Join(all[:len(all)-1], ", ") + " and " + all[len(all)-1]
}

// unservedScalar names why a scalar expression column has no decode arm,
// or "" for the four scalar kinds with an agtype scalar.
func unservedScalar(ct resolver.ResolvedScalar) string {
	switch ct.Kind {
	case resolver.ScalarBool, resolver.ScalarInt, resolver.ScalarFloat, resolver.ScalarString:
		return ""
	case resolver.ScalarNull, resolver.ScalarMap:
		return "projects " + ct.String()
	}
	return "projects " + ct.String()
}

// unservedColumn names why a resolved column type has no decode arm, or
// "" when it has one. Served are a schema property of any width the type
// table carries — which is every scalar width with an agtype scalar, a
// list of one at whatever depth, and a property of no declared shape — a
// bool / integer / float / string expression, a whole vertex or edge —
// the last of these because its label and its properties are together
// enough to fill the entity struct the schema declares — and a list
// expression whose every element is served, which unservedListElement
// decides, and a value of unknown type, read through agtype's own value
// vocabulary as neo4j reads it through the driver's. What remains is a
// width no emitted helper can fill, an expression the resolver typed as
// something other than a property, or — for the edge union — a column
// that could only arrive in answer to a statement this server will not
// parse.
func unservedColumn(t resolver.ResolvedType) string {
	switch ct := t.(type) {
	case resolver.ResolvedProperty:
		if !carriedWidth(ct.Type) {
			return "projects " + ct.String()
		}
		return ""
	case resolver.ResolvedScalar:
		return unservedScalar(ct)
	case resolver.ResolvedNode, resolver.ResolvedEdge:
		return ""
	case resolver.ResolvedEdgeUnion:
		return edgeUnionReason(ct)
	case resolver.ResolvedTemporal:
		// Answered by the type table instead: the shared phase asks it and
		// refuses with ErrUnrepresentableTemporal naming the kind, which
		// this gate cannot do — it reports one reason per query (ADR 0025).
		return ""
	case resolver.ResolvedList:
		// A list EXPRESSION column, judged by its element rather than by
		// its kind — see unservedListElement for why the unconditional
		// refusal that stood here was outlived by the decode path.
		if elem := unservedListElement(ct.Element); elem != "" {
			return "projects a list of " + elem
		}
		return ""
	case resolver.ResolvedUnknown:
		// Served as `any`, decoded through agtypeValue — the arm a property
		// of no declared shape and an unknown list element already take.
		// codegen.Prepare plans the row field as ColumnAny with Go type
		// "any", and decodeFunc answers that text with agtypeValue. The
		// refusal that stood here dated from the scalar-only read path
		// (#657), whose decoder had no arm for a value of unknown shape
		// (bd gqlc-2omj, GH #2997).
		//
		// "Unknown" is the resolver's word for the TYPE, not a promise
		// that the value is a scalar: head(collect(p)), startNode(k) and
		// coalesce(p, q) are typed unknown and hold a whole vertex or
		// edge, which AGE sends with its ::vertex / ::edge annotation.
		// agtypeValue reads those too, as the map[string]any the object
		// carries, so the value reaches the caller in agtype's vocabulary
		// rather than as the entity struct a typed column would get. The
		// dynamic type differs by backend — neo4j hands back a
		// dbtype.Node — which ADR 0025 records. Fixture
		// unknown_entity_value and TestAgtypeValueReadsAnAnnotatedEntity
		// are the witnesses.
		return ""
	}
	// Reached without a ninth variant. resolver.ResolvedType's unexported
	// marker stops another package DECLARING an implementation from
	// scratch, which is narrower than a closed sum, because the marker is
	// PROMOTED as well as declared. A pointer to a variant carries it:
	// every marker and String on the variants takes a value receiver
	// (internal/resolver/validated.go), and a pointer's method set contains
	// its value methods, so *resolver.ResolvedEdgeUnion satisfies the
	// interface while `case resolver.ResolvedEdgeUnion:` does not match it.
	// A struct embedding something that already satisfies the interface
	// carries it too — Go promotes an embedded type's unexported methods,
	// so `struct{ resolver.ResolvedNode }` declared anywhere satisfies the
	// interface without naming the marker, and so does
	// `struct{ resolver.ResolvedType }`, which embeds the interface itself
	// and no variant at all. These compose with each other, so this line is
	// reached by shapes the arms do not enumerate. Callers reach them:
	// codegen.Input, codegen.NamedQuery, resolver.ValidatedQuery and
	// resolver.Column are exported types a package outside the resolver
	// composes directly, so what the resolver builds does not bound what a
	// caller hands over (internal/codegen/errors.go, gqlc-h4ug).
	//
	// So the arms are not the interface's membership, and this line is not
	// a default for a ninth variant. What refusing here buys is the
	// diagnostic, not the prevention of a wrong emission: with this line
	// returning "" instead, *resolver.ResolvedNode and
	// `struct{ resolver.ResolvedNode }` both came back from
	// age.New().Generate as `out of C6 scope: query "Actions" column 0 "r"
	// resolved as node` — no file emitted, and this backend not named in
	// it. That answer is codegen.Prepare's: phaseAAdmit's column switch
	// names the same variants these arms do, so a shape matching no arm
	// here matches none there and takes phaseAAdmit's default
	// (internal/codegen/prepare.go). phaseBDerive's switch names them too,
	// but its default is labelled for a Phase A miss and Prepare returns on
	// Phase A first, so it is a second net rather than the answering one.
	// How a reason returned from here reaches the author
	// instead, yield to the text gate included, is rejectUnservedQueries'
	// business.
	//
	// The render asks t for its own name, and that `t.String()` dispatches
	// to the shallowest String in the arriving
	// type's method set. For a pointer to a variant, or a struct embedding
	// a variant and declaring no String, that is the variant's own
	// diagnostic Stringer — which for ResolvedProperty, ResolvedScalar and
	// ResolvedTemporal composes the family into the tag rather than being
	// the wire tag (internal/resolver/validated.go). A String declared
	// shallower shadows it, and the text after "projects " is then the
	// caller's, candidate names included: shadowEdgeUnion in
	// sealedsum_test.go puts "AUTHORED and LIKES" there with
	// edgeUnionReason never called. So nothing downstream may read this
	// string for where it came from — the ranking in unservedReason turns
	// on the column's TYPE for exactly that reason.
	//
	// Asking is a call into code this package does not own, made on a
	// value chosen because no arm matched it, and some of the values that
	// reach here have no answer to give. Four are witnessed at this line
	// through age.New().Generate, each panicking before this render went
	// through codegen.ResolvedTypeName: a resolver.Column whose Type is
	// nil; a `struct{ resolver.ResolvedType }{}`, which holds a nil
	// interface; a struct whose embedded pointer to a variant is nil; and
	// a typed-nil pointer to a variant, since Go emits a nil check before
	// a value method reached through a pointer.
	//
	// Two of those four are neither a nil interface nor a nil pointer to
	// look at: the struct embedding the interface and the struct holding a
	// nil embedded pointer both arrive as a non-nil struct value whose
	// reflect.Kind is Struct. So neither a `t == nil` test nor a reflect
	// nil-pointer check covers the four, which is why the render asks and
	// recovers instead of inspecting.
	//
	// Four is what is witnessed and not what the set holds. Whether a
	// value faults is a fact about the String() it ends up dispatching,
	// and the paragraphs above are why no enumeration written here closes
	// the shapes that arrive. codegen.ResolvedTypeName enumerates none: it
	// asks under a recover and answers with the dynamic type name where
	// asking failed, so an unwitnessed faulting shape renders by the same
	// route. It is the same helper internal/codegen's own unmatched-type
	// refusals render through, and it is exported so that the two name a
	// type alike rather than each inventing a spelling (gqlc-aefe, GH
	// #961). Prepare's guard is not what covers this line: this gate runs
	// ahead of Prepare (generate.go), so this is the first render of an
	// arriving type in a run, not the second.
	//
	// What that bounds is the panic, not every way an implementation can
	// decline to return: a String() that blocks, or that calls
	// runtime.Goexit, still takes the caller with it.
	//
	// TestUnservedColumnFallThroughIsNotANinthVariant is the witness, for
	// the pointer and the embedded form of every variant the arms name and
	// for shadowing embedders. The four faulting shapes are
	// unserved_nil_type_test.go's, which reddens by panic if this render
	// goes back to a direct t.String().
	return "projects " + codegen.ResolvedTypeName(t)
}

// unservedListElement names the element of a list EXPRESSION column this
// backend has no decode arm for, or "" when every element in the chain
// has one. The caller renders it as "projects a list of <name>", so the
// author is told which element has no carrier rather than that they
// wrote a list.
//
// resolver.ResolvedList used to be an unconditional entry in
// unservedColumn, and that was right while this backend had no list
// decode path at all. It has one: agtype carries an array natively, so a
// schema property of list width is served at whatever nesting depth its
// element width is served at, and the emitted column reads through the
// named slice wrapper writeListHelper emits around agtypeList
// (render_models.go). A list expression column reaches emission by a
// different provenance — resolver.ResolvedList, built from a collect()
// or a list literal, where a list property arrives as a
// resolver.ResolvedProperty whose width is a list — and decodes through
// the very same wrapper. So the refusal outlived its reason, and what
// replaces it narrows rather than disappears (bd gqlc-p6cb, GH #711).
//
// The narrowing is the element vocabulary an expression list can hold
// that a property list cannot, because a property's element width comes
// from the schema and is therefore a width, whereas an expression's
// element is any resolved type at all:
//
//   - A whole vertex or edge is served as a TOP-LEVEL column and refused
//     here. columnDecoder answers a top-level entity column with the
//     entity's own decoder, which is where the label check lives; a list
//     element reaches no such arm, because writeListHelper hands the
//     element's Go type to decodeFunc, which panics on a carrier the type
//     table never produced. Refusing keeps that panic unreachable.
//
//   - An edge union is refused for the reason the top-level arm refuses
//     one it can answer for, one level in: a list with an edge union at
//     its leaf makes Phase B synthesise a sealed interface for the column
//     (prepare.go, findEdgeUnionLeaf), and this package emits no sealed
//     interface and no marker method (render_models.go, writeEntities).
//     Admitting it would exit 0 over Go that references a type nothing
//     declares. It is named as the element rather than routed through
//     edgeUnionReason, whose whole subject is the STATEMENT a top-level
//     edge-union column could only arrive in answer to.
//
//   - An instant is served as a property and refused as an element, at
//     every depth. The zone rides a flat <f>Offset sidecar named after
//     the property; a list has one name for all of its elements, so there
//     is nowhere to put the zone of any element but the first. That is
//     the same argument typeMap.Property makes for refusing a
//     LIST<TIMESTAMP> property (types.go), reached by the other
//     provenance, so the two agree.
//
//   - A null or map scalar element is refused because the top-level arm
//     refuses the same scalar kinds. Both have a decodeFunc arm, so this
//     is not a missing carrier; keeping the two arms in step is what stops
//     `RETURN [null]` from being served on a backend that refuses `RETURN
//     null`.
//
// A temporal element yields, answering "". The shared phase asks the type
// table and refuses with ErrUnrepresentableTemporal naming the KIND,
// which this gate cannot do because it reports one reason per query (ADR
// 0025) — the same standing-aside unservedColumn's own temporal arm does.
//
// A nested list recurses and reports the offending element, not the outer
// list: a list of lists of vertices is refused for the vertex, which is
// the type the author has to change.
//
// TestListExpressionColumnIsJudgedByItsElement is the row-per-element
// witness, and TestListExpressionColumnDecodesThroughTheSliceWrapper is
// the other half — that a served row reaches the wrapper rather than
// merely passing the gate.
func unservedListElement(t resolver.ResolvedType) string {
	switch et := t.(type) {
	case resolver.ResolvedProperty:
		goType, ok := typeMap{}.Property(et.Type)
		if !ok {
			return et.String()
		}
		if goType == goInstant {
			return et.String() + ", whose zone has no sidecar to ride in"
		}
		return ""
	case resolver.ResolvedScalar:
		// Exhaustive over resolver.Scalar with no default, so a kind added
		// to that sum fails this switch rather than falling into whichever
		// side happened to be the fall-through. The two refused kinds are
		// spelled out for that reason and not because a default would give
		// a different answer today.
		switch et.Kind {
		case resolver.ScalarBool, resolver.ScalarInt, resolver.ScalarFloat, resolver.ScalarString:
			return ""
		case resolver.ScalarNull, resolver.ScalarMap:
			return et.String()
		}
		return et.String()
	case resolver.ResolvedTemporal:
		return ""
	case resolver.ResolvedUnknown:
		// Decodes through agtype's own value vocabulary, the same arm a
		// property of no declared shape and a top-level unknown column
		// take: the element rides the "any" carrier the list wrapper is
		// built around. A whole vertex or edge typed unknown —
		// [startNode(k)] — is read as agtypeValue reads one at the top
		// level; see unservedColumn's unknown arm.
		return ""
	case resolver.ResolvedList:
		return unservedListElement(et.Element)
	}
	// Every remaining variant is refused by name: ResolvedNode,
	// ResolvedEdge and ResolvedEdgeUnion above, plus whatever composed
	// shape reaches here without matching an arm. The render takes the
	// same guard unservedColumn's fall-through takes, and for the same
	// reason — see that comment: a value chosen because no arm matched it
	// may have no String() to give.
	return codegen.ResolvedTypeName(t)
}

// unservedParam names why a resolved parameter type cannot be encoded
// into the agtype argument, or "" when it can. Parameters reach here as
// schema properties only — the shared admission phase rejects every
// other resolved type before emission — so width is the whole question.
// The argument object is JSON, whose syntax agtype's input function
// reads, so a width with a Go carrier has an encoding: a slice crosses
// as an agtype list and a value of no declared shape as whatever shape
// it holds.
//
// "reach here as schema properties only" is what shared admission is for
// and not what this arm may assume: rejectUnservedQueries runs ahead of
// Prepare (generate.go), so a batch handed straight to a backend reaches
// this arm with whatever a caller composed. Its render therefore takes
// the same guard as unservedColumn's fall-through, for the same reason
// and against the same four witnessed shapes — see that comment. All
// four were measured faulting at THIS arm too, through
// age.New().Generate (unserved_nil_type_test.go's parameter rows), so
// the twin was live rather than shadowed by the column loop: the column
// loop returns on the first refusal, and a query whose columns are all
// served reaches this one.
func unservedParam(t resolver.ResolvedType) string {
	prop, ok := t.(resolver.ResolvedProperty)
	if !ok {
		return "is " + codegen.ResolvedTypeName(t)
	}
	if !carriedWidth(prop.Type) {
		return "is " + prop.String()
	}
	return ""
}

// carriedWidth reports whether a property width lands on a Go type the
// emitted helpers encode and decode. The type table admits exactly those
// widths, so asking it is the whole check, and asking it here is what
// keeps the two answers from drifting apart.
func carriedWidth(pt graph.PropertyType) bool {
	_, ok := typeMap{}.Property(pt)
	return ok
}
