package age

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/graph"
)

// The annotation AGE suffixes onto every entity it renders. A vertex and
// an edge are the same object otherwise, so this is the only thing on the
// wire that tells them apart.
const (
	vertexAnnotation = "::vertex"
	edgeAnnotation   = "::edge"
)

// The Go type texts this backend's temporals are emitted as, and the
// tokens the render layer dispatches each encoding on — the type table
// is the only thing that decides which resolved types reach them (ADR
// 0025).
//
// goInstant is the standard library's, which is already neutral.
// The rest name the carriers temporal.go declares in the generated
// package itself (ADR 0033), so they are unqualified and cost no import.
const (
	goInstant   = "time.Time"
	goDate      = "Date"
	goLocalTime = "LocalTime"
	goTime      = "Time"
	goDuration  = "Duration"
)

// goUUID is the carrier uuid.go declares in the generated package: an
// alias of the standard library's uuid.UUID (ADR 0047), so it too is
// unqualified at every site that names it. The "uuid" import it costs is
// models.go's alone, for the parse in agtypeUUID.
const goUUID = codegen.UUIDCarrier

// goAnyRecord is the carrier RECORD<ANY> is emitted as — Go's
// unconstrained string-keyed product, which is what a record whose fields
// are undeclared maps to (types.go, spec §3).
//
// Named rather than spelled at each site that tells it apart, because of
// the one property that distinguishes it from every other carrier this
// backend produces: it is NOT A GO IDENTIFIER. Every other text the type
// table answers with is an identifier, a qualified name, or a `[]`/`*`
// composition of one, and listHelperName — the one site that derives an
// identifier from a carrier — rested on that until bd gqlc-9xiz. The
// fence that holds the property rather than asserting it is
// TestEveryAdmittedListCarrierDerivesAGoIdentifier (render_models_test.go).
//
// THE TYPE TABLE ITSELF STILL SPELLS THE LITERAL, in both of the arms
// that answer it, and that is deliberate. typeMap's returns are read by
// an AST walk (typeTableGoTypes, render_queries_test.go) which reads a
// string literal and two named shapes and REFUSES anything else, so a
// carrier returned as a const identifier is not a carrier the census can
// see. The const is for the sites that tell the text apart after the
// table has produced it, which the walk does not read.
const goAnyRecord = "map[string]any"

// offsetSidecar names the property one field's UTC offset in seconds
// rides in, with ok=false for a field whose stored value carries no
// zone. It is the one answer to both halves of the question — whether a
// field derives a sidecar at all, and what that sidecar is called — so
// the decode that reads the property and the gate that refuses a
// collision on it are reading the same name for the same set of fields,
// and a width that gains a zone is taught to both in one edit.
//
// A prepared field carries the Go type it is emitted as and not the
// width that was declared, so the carrier text is what the answer is
// keyed on. time.Time is TIMESTAMP's and Time is TIME's — the two
// admitted widths whose value keeps an offset beside it (ADR 0025, and
// the encoding table on gqlc-35yu.11 which gives both the same sidecar).
//
// What the two do with the offset differs and this does not care: the
// instant is stored as an absolute count and re-zoned by moving its
// Location, whereas a TIME is stored UTC-normalised and re-zoned by
// adding the offset back into the clock reading. Both need the same
// property beside them under the same name, which is the whole of what
// this answers.
//
// Flat rather than a member of a map so the instant stays the property
// itself and an author's ORDER BY over it needs no rewriting.
//
// No sidecar is derived on the write side: gqlc adds no parameter to the
// author's CREATE (ADR 0005), so an instant written and read back
// through one schema round-trips in UTC. What the read finds is whatever
// else wrote the graph, and a second gqlc package is one of those
// things: the name is derived, not declared, so a schema is free to
// declare it as a property of its own and bind a write of it.
// rejectOffsetSidecarCollisions refuses the schema that declares it
// beside the instant it derives from — where one key would have two
// readers — and not the schemas that declare it anywhere else.
func offsetSidecar(f codegen.EntityField) (string, bool) {
	if !carriesZone(f.GoType) {
		return "", false
	}
	return f.PropName + "Offset", true
}

// carriesZone reports whether one emitted carrier keeps a UTC offset
// beside its value, and so needs the sidecar property. It is the single
// answer to that question: offsetSidecar derives a name from it, and
// typeMap.Property refuses a list of one of these because a list has one
// name for all of its elements and so has nowhere to put the second and
// later offsets. Those two are the same rule read in opposite
// directions, and splitting them is how a width gets admitted into a list
// it has no room to be decoded out of.
func carriesZone(goType string) bool {
	return goType == goInstant || goType == goTime
}

// helpers records which agtype encode / decode helpers a batch reaches
// for. Each is emitted only when something calls it.
//
// Both directions of that are gated. A helper referenced but not declared
// fails to compile, which TestGoldenBuild and
// TestEmittedHelpersAreClosedOverWhatTheyCall both catch. A helper nothing
// calls, declared into a golden package, compiles, and is reported by
// `unused` over the goldens (`just check-goldens-unused`, part of the
// required fence, bd gqlc-ukzq).
//
// Entity decoders are gated the same way (bd gqlc-m1dk): forEntities is
// handed only the entities some query decodes, so a schema entity no
// query returns whole marks nothing, and agtypeEntity, agtypeObject,
// agtypeSpan and agtypeString are marked like any other helper.
type helpers struct {
	args bool // agtypeArgs — some query binds at least one parameter

	// fmt — models.go names fmt. Marked by a bound parameter (agtypeArgs)
	// and by any decode at all: every decoder of a column or entity
	// reaches a helper that can fail. A batch that does neither — writes
	// with no parameter and no RETURN — declares structs alone.
	fmt bool

	// entityDecoders holds the name of every entity some query decodes,
	// each of which takes a decode<Name> calling agtypeEntity.
	entityDecoders map[string]bool

	object bool // agtypeObject — an entity, a record or a map is split
	span   bool // agtypeSpan — agtypeObject or agtypeList steps over a value
	str    bool // agtypeString — a string, or a helper that reads one

	boolean bool
	integer bool
	float   bool

	// The checked narrowings, each emitted only where a width narrower
	// than its carrier decodes. They are separate marks rather than one,
	// because an emission that declares only integer widths would
	// otherwise carry agtypeFloat32 and the math import it alone names
	// (bd gqlc-awtb). The unused import does not compile. The function
	// alone compiles, and where nothing calls it is reported by `unused`
	// over the goldens (`just check-goldens-unused`, bd gqlc-ukzq).
	intAs       bool // agtypeIntAs — an integer width narrower than int64 decodes
	narrowFloat bool // agtypeFloat32 — a FLOAT32 decodes

	list bool // agtypeList — something decodes an agtype list

	// agtypeNullableElem — some list has a nullable element, so its
	// element decoder is wrapped in the combinator that answers a nil
	// pointer for the literal null every other element decoder refuses.
	nullableElem bool

	// agtypeIsNull without agtypeNullableElem — some list's elements are
	// closed unions the schema lets be NULL. A union carries as `any`,
	// which holds a null as nil with no star to lift it to, so its list
	// wrapper tests for the null itself ahead of the member dispatch
	// rather than through the combinator (bd gqlc-3jhv).
	nullUnionElem bool

	value    bool // agtypeValue / agtypeMap — something decodes a value of no declared shape
	prop     bool // agtypeProperty — some entity declares a non-nullable property
	nullProp bool // agtypeNullableProperty — some entity declares a nullable property

	instant    bool // agtypeInstant — some column or property decodes an encoded instant
	zone       bool // agtypeZone — an instant property, so the offset sidecar is beside it
	micros     bool // agtypeMicros — some query binds a non-nullable instant parameter
	nullMicros bool // agtypeNullableMicros — some query binds a nullable one

	// agtypeOffset — the sidecar read the two zoned widths share. Marked
	// by either of them, since it is the one place the bound lives.
	offset bool

	structTime bool // time — some entity struct names time.Time, decoded or not

	date      bool // agtypeDate — something decodes a stored DATE
	uuid      bool // agtypeUUID — something decodes a stored UUID
	localTime bool // agtypeLocalTime — something decodes a stored LOCAL TIME
	zonedTime bool // agtypeTime / agtypeTimeAt — something decodes a stored TIME
	timeZone  bool // agtypeTimeZone — one of those is an entity property

	// agtypeWrapDay — the day-interval correction both directions of the
	// TIME encoding take. Marked by decode and by encode independently,
	// because a query binding a TIME parameter reaches it with nothing
	// decoding one, and a helper called but not declared does not compile.
	wrapDay  bool
	duration bool // agtypeDuration — something decodes a stored DURATION

	// The encode direction of the same widths. Each is one helper
	// whatever nullability or nesting the parameter has, because the two
	// combinators below carry those: an encoder that can fail has no
	// expression form inside the args map literal, so the emission binds
	// its result to a local either way and there is nothing for a
	// per-nullability variant to save.
	dateText        bool // agtypeDateText — some query binds a DATE parameter
	localTimeMicros bool // agtypeLocalTimeMicros — some query binds a LOCAL TIME parameter
	timeMicros      bool // agtypeTimeMicros — some query binds a TIME parameter
	durationMicros  bool // agtypeDurationMicros — some query binds a DURATION parameter

	// agtypeUnsigned — some query binds a uint64 or uint parameter. It
	// sits among the encoders above rather than beside agtypeIntAs
	// because it is an encode-direction helper, but what it guards is a
	// range and not a shape: agtype's integer scalar is signed 64-bit,
	// so those two widths are the only ones carrying a value the wire
	// cannot hold (bd gqlc-tzjqu).
	unsigned bool

	encNullable bool // agtypeEncodedNullable — one of those parameters is nullable
	encList     bool // agtypeEncodedList — one of those parameters is a list

	// lists holds every Go slice type the batch decodes into, each of
	// which takes a named wrapper around the generic walk. A nested list
	// registers its element type too, because the outer wrapper's element
	// decoder is the inner wrapper.
	//
	// Each carries the width it was derived from, and not because the
	// wrapper's own name needs it at only one site: writeListHelper
	// names its element's decoder, and a record element's decoder is
	// named from a digest the Go type text cannot yield. This is the one
	// place a width has to be CARRIED rather than passed down a call
	// chain, because the wrappers are emitted from this list long after
	// the value that named them was in hand.
	lists []listPlan

	// records holds every declared record encoding the batch reaches, in
	// first-marked order and deduplicated by canonical encoding. It is
	// what renderModels emits a carrier ALIAS for, whichever direction
	// reached it, so a name decodeFunc or the args map derives resolves to
	// a declaration.
	records []graph.PropertyType

	// recordDecoders and recordEncoders are the subsets of records that
	// are read out of the store and bound as parameters. Two sets and not
	// one bool, because the two directions mark different helpers
	// underneath: a record READ but never bound would still emit an
	// encoder, and that encoder names its fields' encode-side helpers —
	// agtypeDateText for a DATE field — which nothing in a read-only
	// batch marks. The emission then calls a helper it does not declare.
	//
	// Measured by the closure sweep in render_models_test.go, on a record
	// carrying a DATE: that is the field width whose two directions are
	// two different helper names.
	recordDecoders map[graph.PropertyType]bool
	recordEncoders map[graph.PropertyType]bool

	// agtypeRecordField — some decoded record has a field, which is read
	// out of a split map. One mark and one helper for both nullabilities:
	// the helper answers a pointer either way, and what a NOT NULL field
	// does with a nil is fail naming itself and the record it is in,
	// which is an error message the caller has and the helper does not.
	recordField bool

	// unions holds every closed union encoding the batch reaches, in
	// first-marked order and deduplicated by canonical encoding, with
	// unionDecoders and unionEncoders the two direction subsets.
	//
	// The same three fields the records have, for the same reasons and
	// with one difference: there is no carrier ALIAS to emit, a union
	// carrying as `any` (spec §4). So `unions` exists only to keep the two
	// direction maps in a deterministic order — the order the batch
	// reached them — which is what makes the emitted file byte-stable.
	//
	// Two direction sets rather than one bool for the record half's reason
	// exactly: a union READ but never bound would emit an encoder naming
	// its members' encode-side helpers — agtypeDateText for a DATE member
	// — which nothing in a read-only batch marks.
	unions        []graph.PropertyType
	unionDecoders map[graph.PropertyType]bool
	unionEncoders map[graph.PropertyType]bool
}

// listPlan is one named list wrapper: the Go slice type it decodes into
// and the width that type was derived from.
type listPlan struct {
	goType string
	width  graph.PropertyType
}

// importsBytes reports whether models.go names the bytes package: the
// wire splitters, the list walk with agtypeIsNull beside it, and the union
// dispatch. The value vocabulary and the record field read name it too,
// and need no disjunct of their own: both mark object (needValue,
// needRecord). union_column_sole_decode is the fixture whose only bytes
// caller is a union decoder.
func (h helpers) importsBytes() bool {
	return h.object || h.list || len(h.unionDecoders) > 0
}

// importsTime reports whether models.go names the time package, which
// is the whole of what it decides.
//
// It is not "the batch carries a temporal": LOCAL TIME and DURATION both
// ride the integer scalar in either direction and their helpers do
// arithmetic on an int64, so a batch carrying nothing but those two
// spells no time at all. DATE is on the list because both directions of
// its encoding go through the calendar — time.Parse to read the ISO
// string, time.Date to reject a day the calendar does not have.
//
// zone is not a disjunct. It is marked on an entity field whose Go type
// is the instant, which is the same condition that marks instant, so a
// batch reaching the sidecar read has already answered true here.
//
// structTime is the one disjunct no helper answers: an entity struct
// names time.Time for an instant property whether or not anything
// decodes the entity.
func (h helpers) importsTime() bool {
	return h.structTime || h.instant || h.micros || h.nullMicros || h.date || h.dateText
}

// forStructs marks what the entity struct declarations name, which is
// every entity's whatever the batch decodes.
func (h *helpers) forStructs(entities []wiredEntity) {
	for _, e := range entities {
		for _, f := range e.Fields {
			// Contains rather than a leaf match: a list, a nullable
			// element and a record's struct text all spell the instant
			// inside a longer type.
			if strings.Contains(f.GoType, goInstant) {
				h.structTime = true
			}
		}
	}
}

// forEntities marks the helpers the decoders of entities reach. It is
// handed the decoded entities alone (codegen.DecodedEntities).
func (h *helpers) forEntities(entities []wiredEntity) {
	if len(entities) == 0 {
		return
	}
	h.fmt = true
	h.needObject()
	h.entityDecoders = map[string]bool{}
	for _, e := range entities {
		h.entityDecoders[e.Name] = true
		for _, f := range e.Fields {
			h.forEntityField(f)
		}
	}
}

// forEntityField marks the helpers one decoded property's read reaches.
func (h *helpers) forEntityField(f codegen.EntityField) {
	h.need(f.GoType, f.Width)
	// The offset sidecar is a second property of the same vertex, so
	// only an entity decode has it in hand. Which re-zoning helper reads
	// it depends on the carrier: an instant moves its Location, a TIME
	// adds the offset back into the clock reading.
	if _, ok := offsetSidecar(f); ok {
		h.offset = true
		if f.GoType == goTime {
			h.timeZone = true
		} else {
			h.zone = true
		}
	}
	if f.Nullable {
		h.nullProp = true
	} else {
		h.prop = true
	}
}

// forParams marks the helpers one query's bound parameters encode
// through. Only a temporal needs one: every other emitted Go type is
// already a shape the JSON encoder writes as the agtype scalar it rides,
// and a carrier left alone would cross as the JSON object its fields
// spell rather than as the scalar the encoding stores.
//
// Nullability and list nesting are marked on the two combinators rather
// than on a variant of each encoder, and the leaf carrier is what the
// encoder itself is chosen by, so a []Date and a *Date mark the same
// agtypeDateText.
func (h *helpers) forParams(params []codegen.Param) {
	for _, p := range params {
		h.forParam(p)
	}
}

// forParam marks the helpers ONE bound parameter encodes through.
//
// Split out of the loop above rather than inlined in it because the
// per-parameter answer is four cases deep and the loop is one line: the
// complexity gate reads them together, and what it was reading was a
// function whose shape was "walk to the leaf, then decide", where only
// the second half has any branching.
//
// The two declared-encoding arms are marked HERE and not in the leaf
// switch because neither encoder is one of the fixed helper names: both
// are emitted per encoding, and marking one is what puts that encoding on
// the list renderModels emits from. Both are fallible — a record because
// a field's own encoding can fail, a closed union because enforcing the
// declared member set is the whole point of it — so both fall through to
// the combinator marks rather than returning past them.
func (h *helpers) forParam(p codegen.Param) {
	leaf, leafWidth, list, nullElem := paramLeaf(p)
	switch {
	case codegen.IsDeclaredRecord(leaf, leafWidth):
		h.needRecordEncode(leafWidth)
	case codegen.IsDeclaredUnion(leaf, leafWidth):
		h.needUnionEncode(leafWidth)
	case leaf == goInstant:
		// The instant predates the combinators and keeps its own pair:
		// its encode cannot fail, so it stays an expression inside the
		// args map and needs no local bound to it.
		if p.Nullable {
			h.nullMicros = true
		} else {
			h.micros = true
		}
		return
	default:
		if !h.markLeafEncoder(leaf) {
			return
		}
	}
	if p.Nullable || nullElem {
		h.encNullable = true
	}
	if list {
		h.encList = true
	}
}

// markLeafEncoder marks the one fixed encoder a leaf carrier crosses
// through, reporting whether the leaf has one at all. A false is a
// carrier the JSON encoder already writes as the agtype scalar it rides,
// so nothing is marked and the two combinators are not owed either.
func (h *helpers) markLeafEncoder(leaf string) bool {
	switch leaf {
	case goDate:
		h.dateText = true
	case goLocalTime:
		h.localTimeMicros = true
	case goTime:
		h.timeMicros = true
		h.wrapDay = true
	case goDuration:
		h.durationMicros = true
	case "uint64", "uint":
		h.unsigned = true
	default:
		return false
	}
	return true
}

// forQueries marks the helpers a batch's queries decode and bind through:
// the args map for any query with a parameter, each parameter's encoder,
// and each row column's decoder.
func (h *helpers) forQueries(queries []codegen.Query) {
	for _, p := range queries {
		if len(p.ParamFields) > 0 {
			h.args = true
			h.fmt = true
		}
		if len(p.RowFields) > 0 {
			h.fmt = true
		}
		h.forParams(p.ParamFields)
		for _, f := range p.RowFields {
			h.need(f.GoType, rowWidth(f))
		}
	}
}

// paramLeaf walks one bound parameter's carrier text down to its leaf,
// reporting the leaf's text and width and whether a list level or a
// nullable element was crossed on the way.
//
// Counted, not stripped once. A depth-2 list left "[]civil.Date" at the
// leaf, which matches no carrier arm, so the parameter was taken for one
// whose encode cannot fail and neither the leaf encoder nor
// agtypeEncodedList was ever marked — an emission calling helpers it does
// not define (bd gqlc-vhvz7).
//
// A nullable ELEMENT's star is stripped here too, and its flag marks
// agtypeEncodedNullable: paramEncoder wraps the combinator around the
// element encoder, so a batch whose only nullable thing is an element
// still calls it (bd gqlc-dxhwp). The star steps no width — element
// nullability is a fact about the carrier TEXT, and the declared width
// one level in is the same either way.
func paramLeaf(p codegen.Param) (leaf string, leafWidth graph.PropertyType, list, nullElem bool) {
	leaf, leafWidth = p.GoType, p.Width
	for {
		elem, ok := strings.CutPrefix(leaf, "[]")
		if ok {
			leaf, leafWidth, list = elem, elemWidth(leafWidth), true
			continue
		}
		elem, ok = strings.CutPrefix(leaf, "*")
		if !ok {
			break
		}
		leaf, nullElem = elem, true
	}
	return leaf, leafWidth, list, nullElem
}

// need marks the helper one emitted Go type decodes through. Narrow
// integer and float widths ride the wide carrier, so they mark their
// carrier's helper AND the checked narrowing built on it — the
// narrowing is where the declared width is enforced, and it is a helper
// of its own rather than a conversion at the call site so that no
// emission site can reach the width without the check (ADR 0037).
// A slice marks the generic list walk plus a named wrapper
// of its own, and recurses so the element's helper is marked too; a Go
// type of no declared shape marks the agtype value vocabulary.
//
// A declared record marks its own helper pair and then recurses into its
// FIELDS, because a record's decoder calls its fields' decoders and a
// field width the batch reaches nowhere else would otherwise mark
// nothing. The recursion terminates for the reason the list one does:
// graph.RecordOf builds a finite encoding, so the field carriers are
// strictly smaller texts than the struct they sit in.
//
// width is what tells a record from any other struct-shaped carrier and
// what names its helpers; it descends with the text through both the
// list arm and the record arm. A call site with no width in hand marks
// exactly what it marked before records existed.
//
// A leading star here is always an ELEMENT's, never a whole value's: a
// nullable property is carried by EntityField.Nullable and the star is
// written at struct emission, so nothing hands this the starred text.
// That is what lets the star mean "mark the combinator" with no second
// condition — and why the mark is not h.nullProp's. It steps no width,
// for the reason forParams gives: the star is carrier text, and the
// declared width at this level is the same with or without it.
func (h *helpers) need(goType string, width graph.PropertyType) {
	if elem, ok := strings.CutPrefix(goType, "[]"); ok {
		h.list = true
		h.span = true
		// Deduplicated on the wrapper's NAME and not on the Go type text,
		// because the text does not identify the wrapper: every list of a
		// closed union, and LIST<ANY VALUE> too, is `[]any`, and keyed on
		// that text they shared one wrapper bound to the element decoder
		// of whichever was registered first (bd gqlc-3s7q).
		name := listHelperName(goType, width)
		if !slices.ContainsFunc(h.lists, func(p listPlan) bool { return listHelperName(p.goType, p.width) == name }) {
			h.lists = append(h.lists, listPlan{goType: goType, width: width})
		}
		if nullableUnionElem(goType, width) {
			h.nullUnionElem = true
		}
		h.need(elem, elemWidth(width))
		return
	}
	if codegen.IsDeclaredRecord(goType, width) {
		h.needRecord(width)
		return
	}
	if elem, ok := strings.CutPrefix(goType, "*"); ok {
		h.nullableElem = true
		h.need(elem, width)
		return
	}
	// Asked BEFORE the `any` arm below and not folded into it. A union's
	// carrier text IS `any`, so the arm below would take every closed
	// union for a value of no declared shape and mark agtypeValue — which
	// compiles, decodes, and hands the caller the driver's widened int64
	// where an INT32 member was declared. The pair is what tells them
	// apart (codegen.IsDeclaredUnion), and it is asked after the star
	// strip because a nullable ELEMENT reaches here as `*any` with the
	// union width still beside it.
	if codegen.IsDeclaredUnion(goType, width) {
		h.needUnion(width)
		return
	}
	if goType == "any" || goType == goAnyRecord {
		h.needValue()
		return
	}
	h.needCarrier(goType)
}

// needCarrier marks the helper one scalar carrier decodes through, plus
// the checked narrowing where the declared width is narrower than the
// carrier.
func (h *helpers) needCarrier(goType string) {
	switch carrier := agtypeCarrier(goType); carrier {
	case "bool":
		h.boolean = true
	case "int64":
		h.integer = true
		if goType != "int64" {
			h.intAs = true
		}
	case "float64":
		h.float = true
		if goType != "float64" {
			h.narrowFloat = true
		}
	case "string":
		h.str = true
	default:
		h.needTemporalCarrier(carrier)
	}
}

// needTemporalCarrier marks the temporal decoder a carrier rides, and the
// scalar helper that decoder is built on.
func (h *helpers) needTemporalCarrier(carrier string) {
	switch carrier {
	case goInstant:
		// The instant rides the integer scalar, so its helper is built
		// on the integer one.
		h.instant = true
		h.integer = true
	case goDate:
		// The date rides the string scalar.
		h.date = true
		h.str = true
	case goUUID:
		// Not a temporal, and here because this is the switch over the
		// carriers that decode through a helper of their own. It rides
		// the string scalar too.
		h.uuid = true
		h.str = true
	case goLocalTime:
		h.localTime = true
		h.integer = true
	case goTime:
		h.zonedTime = true
		h.wrapDay = true
		h.integer = true
	case goDuration:
		h.duration = true
		h.integer = true
	}
}

// needValue marks agtypeValue and the helpers it dispatches into. A value
// of no declared shape is read through agtype's own vocabulary, so every
// arm of that vocabulary has to be in the file whatever the rest of the
// batch declares.
//
// agtypeMap, emitted beside agtypeValue, splits through agtypeObject.
func (h *helpers) needValue() {
	h.value = true
	h.integer, h.float, h.list, h.span, h.str = true, true, true, true, true
	h.needObject()
}

// needObject marks agtypeObject and the two helpers it is built on.
func (h *helpers) needObject() {
	h.object, h.span, h.str = true, true, true
}

// needRecord marks one declared record's carrier alias and its DECODER,
// then the helpers its fields decode through.
//
// Marked before the recursion, so a record that contains itself would
// terminate here rather than run away. graph.RecordOf cannot build one
// today — the encoding is a finite string and a field's type is written
// inside it — but the mark is free and a guard placed after the
// recursion would be no guard at all.
//
// The fields are asked through typeMap.Property, the same carrier
// function the record's own struct text was built from, so a field whose
// width this backend declines cannot reach here: the whole record would
// have been declined at Property and never admitted.
//
// The WIDTH alone, with no carrier text beside it, matching
// needRecordEncode. Everything below is derived from the encoding —
// the alias, the helper suffix, the field walk — and the struct text
// does not run backwards, so a carrier passed here could only be
// ignored or disagreed with.
func (h *helpers) needRecord(width graph.PropertyType) {
	if h.recordDecoders[width] {
		return
	}
	h.markRecord(width)
	h.recordDecoders[width] = true
	// Every record decoder splits its map, a record of no fields too.
	h.needObject()
	for _, f := range width.Fields() {
		fieldTy, ok := typeMap{}.Property(f.Type)
		if !ok {
			continue
		}
		// Marked per field, because the decoder calls agtypeRecordField
		// once per field and `RECORD { }` has none: marked per record, the
		// helper was declared in a package that never called it (bd
		// gqlc-vvxn).
		h.recordField = true
		h.need(fieldTy, f.Type)
	}
}

// needRecordEncode marks one declared record's carrier alias and its
// ENCODER, then the helpers its fields encode through.
//
// The fields are marked by asking forParams, one synthesised parameter
// per field, because that is literally the question: a record field
// crosses the way a bound parameter of the same width crosses, through
// the same leaf encoder and the same two combinators. Asking it in the
// same words is what keeps the two from drifting into disagreement about
// which helper a width needs — the same reason fieldEncoder composes the
// expression through fallibleParamEncoder rather than its own switch.
//
// The nullability is dropped, matching fieldEncoder: the emission writes
// no key for a nil rather than encoding through agtypeEncodedNullable,
// so a nullable field marks nothing the combinator would need.
func (h *helpers) needRecordEncode(width graph.PropertyType) {
	if h.recordEncoders[width] {
		return
	}
	h.markRecord(width)
	h.recordEncoders[width] = true
	for _, f := range width.Fields() {
		fieldTy, ok := typeMap{}.Property(f.Type)
		if !ok {
			continue
		}
		h.forParams([]codegen.Param{{GoType: fieldTy, Width: f.Type}})
	}
}

// needUnion marks one closed union's DECODER, then the helpers its
// members decode through — including the probes the dispatch itself asks,
// which no member need mark on its own.
//
// Marked before the recursion, for needRecord's reason: a union that
// contained itself would terminate here rather than run away. graph
// cannot build one today, and the mark is free.
//
// The members are asked through unionMemberCarrier, the SAME wrapped
// Property the admission rule was answered with, so a member this backend
// declines cannot reach here — the whole union would have been declined at
// Property and never admitted.
//
// agtypeInt64 and agtypeFloat64 are marked by the FAMILY rather than by
// the member. The numeric arms of the dispatch probe with them before
// narrowing, so a union whose only numeric member is a LOCAL TIME still
// calls agtypeInt64 directly — which h.need would have marked anyway
// through the integer carrier the LOCAL TIME rides — while one whose only
// numeric member is a FLOAT32 calls agtypeFloat64 and would NOT have:
// h.need marks agtypeFloat32 and the float scalar beneath it, and the
// distinction is real enough that the probe is marked here in its own
// right rather than inherited.
func (h *helpers) needUnion(width graph.PropertyType) {
	if h.unionDecoders[width] {
		return
	}
	h.markUnion(width)
	h.unionDecoders[width] = true
	for _, m := range width.Members() {
		memberTy, ok := unionMemberCarrier(m.Type)
		if !ok {
			continue
		}
		switch wireFamily(memberTy) {
		case "integer":
			h.integer = true
		case "float":
			h.float = true
		}
		h.need(memberTy, m.Type)
	}
}

// needUnionEncode marks one closed union's ENCODER, then the helpers its
// members encode through.
//
// The members are marked by asking forParams, one synthesised parameter
// per member, because that is literally the question the emission asks:
// a union member crosses the way a bound parameter of the same width
// crosses, through the same leaf encoder and the same two combinators.
// Asking it in the same words is what keeps the mark from drifting from
// writeUnionEncoders, which composes each arm through the same
// fallibleParamEncoder.
//
// No nullability is carried onto the synthesised parameter, matching the
// arm the encoder emits: the whole value's nullability is the position's
// and is spent before this helper is called, and a member's own NOT NULL
// has no codegen effect (spec §4).
func (h *helpers) needUnionEncode(width graph.PropertyType) {
	if h.unionEncoders[width] {
		return
	}
	h.markUnion(width)
	h.unionEncoders[width] = true
	for _, m := range width.Members() {
		memberTy, ok := unionMemberCarrier(m.Type)
		if !ok {
			continue
		}
		h.forParams([]codegen.Param{{GoType: memberTy, Width: m.Type}})
	}
}

// markUnion registers one encoding and readies the two direction sets.
//
// No alias is emitted from this list, unlike markRecord's: a union's
// carrier is `any`. What the list is for is order — the emitted helpers
// follow the order the batch reached their encodings, which is a function
// of the schema and so byte-stable across runs.
func (h *helpers) markUnion(width graph.PropertyType) {
	if !slices.Contains(h.unions, width) {
		h.unions = append(h.unions, width)
	}
	if h.unionDecoders == nil {
		h.unionDecoders = map[graph.PropertyType]bool{}
		h.unionEncoders = map[graph.PropertyType]bool{}
	}
}

// markRecord registers one encoding for a carrier alias and readies the
// two direction sets. Both directions call it, and the alias is emitted
// once however many of them did: the carrier is what a schema position
// of this width is typed with, not something either helper owns.
func (h *helpers) markRecord(width graph.PropertyType) {
	if !slices.Contains(h.records, width) {
		h.records = append(h.records, width)
	}
	if h.recordDecoders == nil {
		h.recordDecoders = map[graph.PropertyType]bool{}
		h.recordEncoders = map[graph.PropertyType]bool{}
	}
}

// listHelpers is the batch's named list wrappers, shallowest first and
// then by name. The order the batch reaches them is already a function
// of the schema, so this is not what makes the emission deterministic:
// it is what makes it readable, since a wrapper's element decoder is the
// wrapper one level in and reading inner before outer follows the decode.
func (h helpers) listHelpers() []listPlan {
	out := slices.Clone(h.lists)
	slices.SortFunc(out, func(a, b listPlan) int {
		if d := cmp.Compare(listDepth(a.goType), listDepth(b.goType)); d != 0 {
			return d
		}
		if d := cmp.Compare(a.goType, b.goType); d != 0 {
			return d
		}
		return cmp.Compare(listHelperName(a.goType, a.width), listHelperName(b.goType, b.width))
	})
	return out
}

// listDepth counts a Go slice type's nesting. A nullable element carries
// a leading star (bd gqlc-dxhwp), which is a fact about the element and
// not a level, so it is stepped over rather than counted.
func listDepth(goType string) int {
	depth := 0
	for {
		elem, ok := strings.CutPrefix(goType, "[]")
		if !ok {
			return depth
		}
		depth, goType = depth+1, strings.TrimPrefix(elem, "*")
	}
}

// listHelperName is the wrapper emitted for one Go slice type:
// agtypeListOf per level of nesting, then the element named.
//
// The element is named by exporting its Go type text, which every leaf
// the property table produces admits because those leaves are Go
// identifiers — except TWO, and both are named here rather than exported.
// A third leaf is named here for a different reason, below them.
//
// A declared record's leaf carrier is an anonymous struct, and exporting
// its first letter would spell `agtypeListOfStruct {`, which is not an
// identifier at all. That leaf is named from its width's digest instead,
// the same name its own helpers carry, so a list of records reads
// agtypeListOfRecord<digest>.
//
// RECORD<ANY>'s carrier is goAnyRecord, and it is the second (bd
// gqlc-9xiz). Exporting its first letter spells `Map[string]any`, which
// is an identifier followed by an index expression, so the emitted call
// `agtypeProperty(props, "payload", agtypeListOfNullableMap[string]any)`
// parsed as an index inside an argument list and go/format refused the
// whole file — reported to the author as ErrFormatFailure naming a
// template bug, for a LIST<RECORD> property they were entitled to
// declare. It is named AnyRecord, which is what the width is called and
// what tells it apart from the digest-named records above.
//
// A closed union's leaf is an identifier, `any`, and exporting it spells
// a valid name. It is named from its width's digest anyway, because the
// text does not identify the wrapper: every list of a union carries as
// `[]any`, LIST<ANY VALUE> too, and each binds a different element
// decoder. Named from the text, they were one wrapper bound to whichever
// width helpers.need registered first, and every other one decoded
// through that width's dispatcher (bd gqlc-3s7q). So a list of unions
// reads agtypeListOfNullableUnion<digest>, after the name its element
// decoder carries.
//
// KEYED ON THE TEXT rather than on the width, unlike the record arm
// beside it. The text is what gets emitted into the wrapper's signature,
// so it is what has to be an identifier, and the width is optional here
// by contract — see the paragraph below. A caller holding the carrier and
// no width would otherwise reach the export again and re-emit the
// unparseable name.
//
// width descends in step with the text, one Elem per `[]` stripped, and
// is consulted only at the leaf. A width that runs out before the text
// does — an empty one, or a list shallower than its carrier — leaves the
// leaf non-record and the name is built from the text as before; that is
// the pre-record behaviour and it is what a caller with no width in hand
// still gets.
//
// A nullable element's star has to be spelled rather than stripped: it
// is part of the wrapper's return type, so two slice types that differ
// only in it need two names. Spelled literally it yields
// `agtypeListOf*String`, which is not an identifier and gives a package
// that does not parse — so the star mangles to `Nullable`, once per
// level, decided by that level's own qualifier.
//
// A union element has no star to read, `any` holding its own null, so its
// `Nullable` is read off the width instead (nullableUnionElem). The two
// wrappers bind different element decoders — one passes a null through,
// the other refuses it — so they need two names for the reason two
// starred texts do. Only the nullable one is spellable in a schema; the
// NOT NULL one is constructor-only, and is what the bare name is left for.
func listHelperName(goType string, width graph.PropertyType) string {
	name := "agtype"
	for {
		elem, ok := strings.CutPrefix(goType, "[]")
		if !ok {
			break
		}
		nullUnion := nullableUnionElem(goType, width)
		name, goType = name+"ListOf", elem
		width = elemWidth(width)
		if bare, nullable := strings.CutPrefix(goType, "*"); nullable {
			name, goType = name+"Nullable", bare
		} else if nullUnion {
			name += "Nullable"
		}
	}
	if codegen.IsDeclaredRecord(goType, width) {
		return name + codegen.RecordHelperSuffix(width)
	}
	if codegen.IsDeclaredUnion(goType, width) {
		return name + codegen.UnionHelperSuffix(width)
	}
	if goType == goAnyRecord {
		return name + "AnyRecord"
	}
	return name + strings.ToUpper(goType[:1]) + goType[1:]
}

// elemWidth strips one list level off a width, and answers the empty
// width for anything that is not a list.
//
// The empty answer is deliberate rather than a pass-through: a text that
// nests deeper than its width does is a caller that has lost track of
// which value it holds, and carrying the width down unchanged would let
// the leaf match a record it is not. Empty matches nothing.
func elemWidth(width graph.PropertyType) graph.PropertyType {
	if width.Kind() != graph.KindList {
		return ""
	}
	return width.Elem()
}

// agtypeCarrier picks the decode helper's return type for a Go type the
// emission wants to produce. Integer widths widen to int64 and float
// widths to float64, matching agtype's own two numeric scalars; the
// caller narrows with a Go conversion.
func agtypeCarrier(goType string) string {
	switch goType {
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64":
		return "int64"
	case "float32", "float64":
		return "float64"
	default:
		return goType
	}
}

// renderModels emits models.go (spec §5.2): one exported struct per
// schema node and edge type with the decoder that fills it, and the
// agtype helpers those and the query methods are built on.
//
// The entity surface is the same surface every other backend emits for
// the same schema — same struct names, same fields, same nullability.
// Only what the decoders read differs, because only the wire differs.
// The sealed edge-union interfaces those backends also emit have no
// counterpart here: this one refuses the column that would name them.
func renderModels(pkg string, entities []wiredEntity, h helpers) []byte {
	var b strings.Builder
	writeModelsPreamble(&b, pkg, h)

	writeEntities(&b, entities, h.entityDecoders)

	// The carriers sit with the entity structs because they are part of
	// the type surface; their helpers sit below with the other decoders.
	records := recordPlans(h)
	writeRecordCarriers(&b, records)

	plain := make([]codegen.Entity, 0, len(entities))
	for _, e := range entities {
		plain = append(plain, e.Entity)
	}
	writeRecordSiteAliases(&b, codegen.RecordSiteAliases(plain))

	writeScalarDecoders(&b, h)
	writeTemporalDecoders(&b, h)
	writeTemporalEncoders(&b, h)
	writeWireDecoders(&b, h)
	for _, goType := range h.listHelpers() {
		writeListHelper(&b, goType)
	}
	// The field helper is gated on a decoded record having a field to
	// read (needRecord), not on a record decoding: a record of no fields
	// declares no call site, so record_any_and_empty's AGE golden carries
	// no helper. It carried one with no caller until bd gqlc-vvxn, and
	// `just check-goldens-unused` now reports that (bd gqlc-ukzq).
	if h.recordField {
		writeRecordFieldHelper(&b)
	}
	writeRecordDecoders(&b, records)
	writeRecordEncoders(&b, records)
	// The unions follow the records, and their decoders follow the record
	// decoders for a reason beyond layout: a union member may BE a
	// declared record, so this block names helpers the block above
	// declares, and reading them in call order is what a reader of the
	// emitted file gets from the arrangement.
	unions := unionPlans(h)
	writeUnionDecoders(&b, unions)
	writeUnionEncoders(&b, unions)
	writePropertyDecoders(&b, h)
	return []byte(b.String())
}

// The writers below are one contiguous run of the emitted file each, and
// renderModels calls them in the order the file is laid out: a block moved
// between two of them moves in the bytes the goldens are held to.

// writeModelsPreamble emits the header, the package clause and the import
// block.
func writeModelsPreamble(b *strings.Builder, pkg string, h helpers) {
	b.WriteString(codegen.Header())
	b.WriteString("package " + pkg + "\n")

	imports := h.imports()
	if len(imports) == 0 {
		return
	}
	b.WriteString("\nimport (\n")
	for _, path := range imports {
		b.WriteString("\t\"" + path + "\"\n")
	}
	b.WriteString(")\n")
}

// imports is models.go's import paths, in order. Each is gated on what
// names it, since a schema entity no query decodes no longer brings the
// wire splitters with it (bd gqlc-m1dk). A file of entity structs alone
// imports nothing, or time alone for an instant property.
func (h helpers) imports() []string {
	var imports []string
	if h.importsBytes() {
		imports = append(imports, "bytes")
	}
	// agtypeArgs and agtypeString are the two json callers.
	if h.args || h.str {
		imports = append(imports, "encoding/json")
	}
	if h.fmt {
		imports = append(imports, "fmt")
	}
	// agtypeFloat32 is the only thing here that names math, so the import
	// gates on it alone rather than on any narrowing.
	if h.narrowFloat {
		imports = append(imports, "math")
	}
	if h.integer || h.float {
		imports = append(imports, "strconv", "strings")
	}
	if h.importsTime() {
		imports = append(imports, "time")
	}
	if h.uuid {
		imports = append(imports, "uuid")
	}
	return imports
}

// writeScalarDecoders emits the argument encoder and the scalar decoders,
// agtypeArgs through agtypeFloat32.
func writeScalarDecoders(b *strings.Builder, h helpers) {
	if h.args {
		b.WriteString(`
// agtypeArgs renders a query's bound parameters as the single agtype
// argument cypher() takes. The value crosses as a Go string: agtype's
// OID is assigned per database, so pgx holds no registered codec for it
// and sends a string as an untyped literal, which is the form agtype's
// input function reads. JSON is a subset of agtype's own text syntax, so
// what the encoder produces is text AGE parses.
func agtypeArgs(args map[string]any) (string, error) {
	out, err := json.Marshal(args)
	if err != nil {
		return "", fmt.Errorf("gqlc: encode query parameters: %w", err)
	}
	return string(out), nil
}
`)
	}
	if h.str {
		b.WriteString(`
// agtypeString decodes an agtype string scalar. AGE renders one as a
// JSON string, escapes included, so the JSON decoder reads it back
// exactly; it also refuses every other agtype scalar, which is what
// stops a mis-shaped projection arriving as a plausible value.
//
// The target is a pointer because that is what separates the two shapes
// the decoder would otherwise agree on: unmarshalling a JSON null into a
// string succeeds and leaves it empty, so an agtype null would reach a
// non-nullable column as "".
func agtypeString(raw []byte) (string, error) {
	var out *string
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("gqlc: %q is not an agtype string: %w", raw, err)
	}
	if out == nil {
		return "", fmt.Errorf("gqlc: %q is not an agtype string", raw)
	}
	return *out, nil
}
`)
	}
	if h.boolean {
		b.WriteString(`
// agtypeBool decodes an agtype boolean scalar. The two spellings are the
// whole vocabulary, so comparing against them refuses the numeric and
// abbreviated forms a general boolean parser accepts and agtype never
// emits.
func agtypeBool(raw []byte) (bool, error) {
	switch string(raw) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("gqlc: %q is not an agtype boolean", raw)
}
`)
	}
	if h.integer {
		b.WriteString(`
// agtypeInt64 decodes an agtype integer scalar, whose range is Go's
// int64. A value carrying the ::numeric annotation is one AGE evaluated
// in arbitrary precision: it is an integer only if it survives the parse
// as one, so a fractional part fails the decode rather than truncating
// quietly.
func agtypeInt64(raw []byte) (int64, error) {
	out, err := strconv.ParseInt(strings.TrimSuffix(string(raw), "::numeric"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("gqlc: %q is not an agtype integer: %w", raw, err)
	}
	return out, nil
}
`)
	}
	if h.intAs {
		b.WriteString(`
// agtypeIntAs decodes an agtype integer into a width narrower than the
// int64 scalar it rides in, refusing a stored value that width cannot
// hold rather than wrapping it.
//
// Two clauses, and both are load-bearing. The round-trip catches every
// width whose range is a strict subset of int64's. It cannot catch
// uint64, where the conversion is a bijection and int64(uint64(-1)) is
// -1 again; there the sign comparison is the whole of the check. A
// UINT64 property's readable set is therefore [0, MaxInt64], since
// agtype's integer scalar is signed 64-bit and a larger value is
// unstorable rather than unreadable.
func agtypeIntAs[T ~int | ~int8 | ~int16 | ~int32 | ~int64 |
	~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64](raw []byte) (T, error) {
	v, err := agtypeInt64(raw)
	if err != nil {
		return 0, err
	}
	out := T(v)
	if int64(out) != v || (out < T(0)) != (v < 0) {
		return 0, fmt.Errorf("gqlc: value %d does not fit the declared %T width", v, out)
	}
	return out, nil
}
`)
	}
	if h.float {
		b.WriteString(`
// agtypeFloat64 decodes an agtype float scalar. The float parser reads
// it rather than the JSON decoder because agtype's float vocabulary is
// IEEE 754's: NaN, Infinity and -Infinity are values AGE emits and JSON
// has no spelling for. A value carrying the ::numeric annotation is one
// AGE evaluated in arbitrary precision, and lands on the nearest
// float64.
func agtypeFloat64(raw []byte) (float64, error) {
	out, err := strconv.ParseFloat(strings.TrimSuffix(string(raw), "::numeric"), 64)
	if err != nil {
		return 0, fmt.Errorf("gqlc: %q is not an agtype float: %w", raw, err)
	}
	return out, nil
}
`)
	}
	if h.narrowFloat {
		b.WriteString(`
// agtypeFloat32 decodes an agtype float into the narrower width,
// refusing a value that overflows to an infinity the stored value did
// not hold.
//
// Precision loss is NOT refused: FLOAT32 is approximate and every
// in-range float64 rounds to reach it. The test is the invented infinity
// rather than a comparison against math.MaxFloat32, because a float64
// strictly greater than MaxFloat32 can still round DOWN to it — that
// value is representable and a magnitude test would refuse it. An
// infinity or a NaN the store already held passes through unchanged.
func agtypeFloat32(raw []byte) (float32, error) {
	v, err := agtypeFloat64(raw)
	if err != nil {
		return 0, err
	}
	out := float32(v)
	if math.IsInf(float64(out), 0) && !math.IsInf(v, 0) {
		return 0, fmt.Errorf("gqlc: value %g does not fit the declared float32 width", v)
	}
	return out, nil
}
`)
	}
}

// writeTemporalDecoders emits the temporal decoders, agtypeInstant through
// agtypeZone.
func writeTemporalDecoders(b *strings.Builder, h helpers) {
	if h.instant {
		b.WriteString(`
// agtypeInstant decodes an encoded instant: agtype has no temporal
// value, so gqlc stores one as the integer scalar, counting
// microseconds since the Unix epoch. Microseconds are the finest
// resolution that spans the range without overflowing an int64, and the
// count is the whole of the instant — the offset sidecar beside a
// stored property decides only how it prints.
//
// The zone is UTC because that is what the count alone determines.
//
// The count is bounded to the four-digit calendar — year 1 through year
// 9999 inclusive — before the instant is built. gqlc's own encode writes
// the micros, but it writes them to an ordinary agtype integer property
// on a vertex any writer can touch, so the count read back is whatever
// the graph holds, on the same argument that bounds the offset sidecar
// below. Unbounded, an int64's far end is a year near 294247, and that
// is not a date any wire format beside this one spells: RFC 3339 has
// four year digits, and so does every timestamp text a SQL client
// prints. A caller who formats such an instant gets a string no other
// system reads back. The bound is the widest four-digit range rather
// than anything narrower, so every instant this encoding was designed
// to carry — pre-epoch dates included — survives the read.
func agtypeInstant(raw []byte) (time.Time, error) {
	micros, err := agtypeInt64(raw)
	if err != nil {
		return time.Time{}, err
	}
	// Year 1 midnight UTC and the last microsecond of year 9999, as
	// counts. Written as literals because they are the encoding, and a
	// derivation from time.Date would put the bound behind the same
	// calendar arithmetic it is checking.
	if micros < -62135596800000000 || micros > 253402300799999999 {
		return time.Time{}, fmt.Errorf(
			"gqlc: %d microseconds since the epoch is outside the year 1 to year 9999 range this encoding admits", micros)
	}
	return time.UnixMicro(micros).UTC(), nil
}
`)
	}
	if h.date || h.dateText {
		b.WriteString(`
// agtypeDateLayout is the stored form of a DATE, in the reference time
// every Go layout is written in. Zero-padded and four-digit: both halves
// are load-bearing, because they are the whole of why the stored strings
// sort chronologically.
const agtypeDateLayout = "2006-01-02"
`)
	}
	if h.date {
		b.WriteString(`
// agtypeDate decodes a stored DATE. agtype has no temporal value, so
// gqlc stores one as the string scalar in zero-padded ISO YYYY-MM-DD:
// the one temporal spelling whose lexical order is its chronological
// order, so an author's ORDER BY n.dob is answered by the database's own
// string comparison with nothing for gqlc to rewrite.
//
// That ordering holds across [0001-01-01, 9999-12-31] and nowhere else,
// which is why the padding and the bound are read back here rather than
// assumed. A year needing a fifth digit sorts under every four-digit year
// because '1' < '2', and a proleptic year before 1 CE needs a sign, which
// sorts under every digit and files the whole era at the front,
// ascending. gqlc's own encode produces neither — it refuses them — but
// it writes to an ordinary agtype string property on a vertex any writer
// can touch, so what is read back is whatever the graph holds.
//
// The padding is enforced by the layout and not by a check beside it.
// time.Parse reads each field at a fixed width, so '2024-1-2' fails at
// the month, '24-01-02' at the year, and a signed or five-digit year at
// the first byte that is not a digit where one belongs — every spelling
// that would sort in the wrong place is refused before a Date is built.
//
// That leaves the range bounded at one end only, which is measured
// rather than an oversight. A year over 9999 needs a fifth digit and a
// year before 1 CE needs a sign, and the layout refuses both; year 0 is
// the one out-of-range year spelled with four unsigned digits, so it is
// the only one that reaches here, and it is what this bound is for.
func agtypeDate(raw []byte) (Date, error) {
	text, err := agtypeString(raw)
	if err != nil {
		return Date{}, err
	}
	at, err := time.Parse(agtypeDateLayout, text)
	if err != nil {
		return Date{}, fmt.Errorf("gqlc: %q is not a date in zero-padded ISO YYYY-MM-DD form: %w", text, err)
	}
	if at.Year() < 1 {
		return Date{}, fmt.Errorf("gqlc: %q is outside the year 1 to year 9999 range this encoding admits", text)
	}
	return Date{Year: at.Year(), Month: int(at.Month()), Day: at.Day()}, nil
}
`)
	}
	if h.uuid {
		b.WriteString(`
// agtypeUUID decodes a stored UUID. agtype has no 128-bit value, so gqlc
// stores one as the string scalar in its RFC 9562 text. The slot is an
// ordinary agtype string on a vertex any writer can touch, so what is
// read back is whatever the graph holds: text that is not a UUID fails
// the read rather than arriving as the zero UUID.
//
// There is no encoder beside this. A UUID parameter crosses through the
// JSON encoder every argument does, and uuid.UUID marshals itself as the
// lowercase hyphenated text this reads — bare, behind a pointer, and as
// a list element alike.
func agtypeUUID(raw []byte) (UUID, error) {
	text, err := agtypeString(raw)
	if err != nil {
		return UUID{}, err
	}
	id, err := uuid.Parse(text)
	if err != nil {
		return UUID{}, fmt.Errorf("gqlc: %q is not a UUID: %w", text, err)
	}
	return id, nil
}
`)
	}
	if h.localTime {
		b.WriteString(`
// agtypeLocalTime decodes a stored LOCAL TIME: the integer scalar,
// counting microseconds since midnight. The same argument as the
// instant, one width down — the count is non-negative and fixed-range,
// so agtype's integer ordering is chronological order within the day and
// an author's ORDER BY needs no rewriting.
//
// The count is bounded to [0, 86400000000) before the reading is built,
// because a count outside it names no clock reading at all and gqlc's
// encode is not the only writer of the property. Sub-microsecond
// precision is not in the count: it truncated at encode, which is this
// backend's one policy for every temporal it stores.
func agtypeLocalTime(raw []byte) (LocalTime, error) {
	micros, err := agtypeInt64(raw)
	if err != nil {
		return LocalTime{}, err
	}
	if micros < 0 || micros >= 86400000000 {
		return LocalTime{}, fmt.Errorf(
			"gqlc: %d microseconds since midnight is outside the [0, 86400000000) interval a clock reading occupies", micros)
	}
	return LocalTime{
		Hour:       int(micros / 3600000000),
		Minute:     int(micros / 60000000 % 60),
		Second:     int(micros / 1000000 % 60),
		Nanosecond: int(micros % 1000000 * 1000),
	}, nil
}
`)
	}
	if h.zonedTime {
		b.WriteString(`
// agtypeTime decodes a stored TIME: the integer scalar, counting
// microseconds since midnight UTC-NORMALISED — the reading the writer saw
// minus the offset it was read at, wrapped into the day. Normalising is
// what makes the count comparable across offsets, so agtype's integer
// ordering is instant order and an author's ORDER BY needs no rewriting;
// a raw local reading would sort 23:00+02:00 after 22:30+00:00 when the
// first is the earlier instant.
//
// What comes back here is therefore the UTC reading, with OffsetSeconds
// left zero. Where the value is an entity property, agtypeTimeZone reads
// the sidecar beside it and puts the reading back in its own zone; where
// it is a projected column there is no sidecar to read, and UTC is the
// whole of what the count carries.
//
// The count is bounded to [0, 86400000000) before the reading is built,
// because a count outside it names no clock reading at all and gqlc's
// encode is not the only writer of the property. Sub-microsecond
// precision is not in the count: it truncated at encode, which is this
// backend's one policy for every temporal it stores.
func agtypeTime(raw []byte) (Time, error) {
	micros, err := agtypeInt64(raw)
	if err != nil {
		return Time{}, err
	}
	if micros < 0 || micros >= 86400000000 {
		return Time{}, fmt.Errorf(
			"gqlc: %d microseconds since midnight is outside the [0, 86400000000) interval a clock reading occupies", micros)
	}
	return agtypeTimeAt(micros, 0), nil
}

// agtypeTimeAt builds a clock reading from a microsecond count already
// known to be in [0, 86400000000), recording the offset it is a reading
// at. The component arithmetic is here rather than at its two call sites
// so decode and re-zoning cannot drift apart in it.
func agtypeTimeAt(micros int64, offset int) Time {
	return Time{
		Hour:          int(micros / 3600000000),
		Minute:        int(micros / 60000000 % 60),
		Second:        int(micros / 1000000 % 60),
		Nanosecond:    int(micros % 1000000 * 1000),
		OffsetSeconds: offset,
	}
}

`)
	}
	if h.wrapDay {
		b.WriteString(`
// agtypeWrapDay reduces a microsecond count into the [0, 86400000000)
// interval a clock reading occupies, which shifting a reading by an
// offset can leave it outside in either direction. Both directions of the
// TIME encoding go through it: encode subtracts the offset, decode adds
// it back.
//
// The explicit correction is load-bearing. Go's % follows the sign of its
// left operand, so -1 % 86400000000 is -1 and not the 86399999999 the
// day-before reading actually is: taking the remainder alone leaves a
// negative count that then builds a reading with negative components, or
// stores one no decode will accept.
func agtypeWrapDay(micros int64) int64 {
	micros %= 86400000000
	if micros < 0 {
		micros += 86400000000
	}
	return micros
}
`)
	}
	if h.timeZone {
		b.WriteString(`
// agtypeTimeZone puts a decoded TIME back in the zone it was written in,
// reading the offset-seconds sidecar stored beside it. Where the instant
// re-zones by moving a Location and leaving the moment alone, this one
// rebuilds the clock reading: the stored count is UTC-normalised, so the
// reading the writer saw is that count plus the offset, wrapped back into
// the day.
//
// An absent sidecar leaves the UTC reading as it is, which is the same
// instant with OffsetSeconds zero.
func agtypeTimeZone(props map[string][]byte, key string, t Time) (Time, error) {
	offset, ok, err := agtypeOffset(props, key)
	if err != nil {
		return Time{}, err
	}
	if !ok {
		return t, nil
	}
	micros := int64(t.Hour)*3600000000 + int64(t.Minute)*60000000 +
		int64(t.Second)*1000000 + int64(t.Nanosecond)/1000
	return agtypeTimeAt(agtypeWrapDay(micros+int64(offset)*1000000), offset), nil
}
`)
	}
	writeDurationAndSidecarDecoders(b, h)
}

// writeDurationAndSidecarDecoders emits agtypeDuration and the two
// sidecar readers, agtypeOffset and agtypeZone.
func writeDurationAndSidecarDecoders(b *strings.Builder, h helpers) {
	if h.duration {
		b.WriteString(`
// agtypeDuration decodes a stored DURATION: the integer scalar, counting
// total microseconds. Signed, so a negative count is a duration
// backwards and orders below every positive one.
//
// What comes back is normalised, and cannot be otherwise: the stored
// count is one number, so the Months and Days a Duration can hold have
// nothing to be filled from and stay zero. A value written as 90 days
// reads back as 7776000 seconds. Months is zero rather than derived
// because no fixed count of microseconds is faithful to a month — which
// is the same reason the encode direction refuses a Duration carrying
// one instead of storing an approximation of it.
//
// The division floors rather than truncating, so Nanos is never
// negative and a duration backwards borrows from Seconds: -1500000
// microseconds is Seconds -2 and Nanos 500000000, not Seconds -1 and
// Nanos -500000000. Go's / and % truncate toward zero and would
// produce the second, which no neo4j value ever takes — the driver
// renders a Duration by borrowing from a negative Seconds against a
// positive Nanos, so a negative Nanos is a shape its own String method
// has no reading for. The two are the same amount of time either way;
// what floor division buys is that the components a caller reads off
// this carrier do not change meaning when the target does.
func agtypeDuration(raw []byte) (Duration, error) {
	micros, err := agtypeInt64(raw)
	if err != nil {
		return Duration{}, err
	}
	seconds := micros / 1000000
	rem := micros % 1000000
	if rem < 0 {
		seconds--
		rem += 1000000
	}
	return Duration{Seconds: seconds, Nanos: int(rem * 1000)}, nil
}
`)
	}
	if h.offset {
		b.WriteString(`
// agtypeOffset reads the offset-seconds sidecar stored beside a zoned
// value, with ok=false where the graph holds no such property. An absent
// sidecar is not an error: the stored count is complete without it, so
// the property stays readable by anything that never wrote one —
// including this package, which binds the value alone. Where a sidecar
// goes is the author's query text, and gqlc runs that text as written.
//
// Flat rather than a member of a map so the value stays the property
// itself: ORDER BY n.at and WHERE n.at > $since are then answered by
// agtype's integer ordering, with nothing for gqlc to rewrite.
//
// The offset is bounded at a day either way, exclusive, before it is
// taken. gqlc derives no sidecar to bind — a parameter crosses as the
// value alone — so the integer read here is whatever the graph holds: a
// query that names the key binds it like any other property, whether or
// not gqlc generated that query. Unbounded it names a zone no clock
// keeps, and the wall clock the caller then reads is arbitrarily far
// from the value stored beside it. The bound is a day rather than the
// narrower range zone databases populate today, so a graph a future zone
// database would accept is not refused here.
//
// Both zoned widths read their sidecar through this, so the bound is one
// policy and not two agreeing by inspection.
func agtypeOffset(props map[string][]byte, key string) (int, bool, error) {
	raw, ok := props[key]
	if !ok {
		return 0, false, nil
	}
	offset, err := agtypeInt64(raw)
	if err != nil {
		return 0, false, fmt.Errorf("gqlc: offset %q: %w", key, err)
	}
	if offset <= -86400 || offset >= 86400 {
		return 0, false, fmt.Errorf("gqlc: offset %q is %d seconds, which is not within a day of UTC", key, offset)
	}
	return int(offset), true, nil
}
`)
	}
	if h.zone {
		b.WriteString(`
// agtypeZone puts a decoded instant back in the zone it was written in.
// An absent sidecar leaves it in UTC, which is the instant it was stored
// at either way: the count is absolute, so the zone moves the wall clock
// the caller reads and never the moment it names.
func agtypeZone(props map[string][]byte, key string, at time.Time) (time.Time, error) {
	offset, ok, err := agtypeOffset(props, key)
	if err != nil {
		return time.Time{}, err
	}
	if !ok {
		return at, nil
	}
	return at.In(time.FixedZone("", offset)), nil
}
`)
	}
}

// writeTemporalEncoders emits the bind-side encoders, agtypeMicros through
// agtypeEncodedList.
func writeTemporalEncoders(b *strings.Builder, h helpers) {
	if h.micros {
		b.WriteString(`
// agtypeMicros encodes an instant into the integer a query binds it as,
// the same count agtypeInstant reads back. The parameter crosses as the
// bare integer rather than as a structure holding the offset too, which
// is what lets a comparison an author writes against the property be
// answered by agtype's own integer ordering.
//
// The zone does not cross with it. A value stored through a parameter
// therefore reads back in UTC, at the same instant it was written; a
// graph that wants the original zone back carries it in the sidecar
// agtypeZone reads, which is a property the query text has to name.
func agtypeMicros(at time.Time) int64 {
	return at.UnixMicro()
}
`)
	}
	if h.nullMicros {
		b.WriteString(`
// agtypeNullableMicros is agtypeMicros over an absent instant, which
// crosses as the agtype null a nullable property holds.
func agtypeNullableMicros(at *time.Time) *int64 {
	if at == nil {
		return nil
	}
	micros := at.UnixMicro()
	return &micros
}
`)
	}
	if h.dateText {
		b.WriteString(`
// agtypeDateText encodes a DATE into the string a query binds it as, the
// same text agtypeDate reads back.
//
// It fails rather than encodes twice over. A year outside
// [0001, 9999] has no zero-padded four-digit spelling, and the string it
// would get instead sorts in the wrong place — which is the one property
// the whole encoding rests on, so storing it would put a value in the
// column that silently breaks every ORDER BY over it. A Year, Month and
// Day naming no day on the calendar fails for the narrower reason that
// agtypeDate would refuse to read it back: time.Date rolls February 30th
// forward to March 2nd, and a round trip that returns a different date
// than it stored is not one.
func agtypeDateText(d Date) (string, error) {
	if d.Year < 1 || d.Year > 9999 {
		return "", fmt.Errorf(
			"gqlc: year %d is outside the year 1 to year 9999 range this encoding admits", d.Year)
	}
	at := time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.UTC)
	if (Date{Year: at.Year(), Month: int(at.Month()), Day: at.Day()}) != d {
		return "", fmt.Errorf(
			"gqlc: year %d month %d day %d is not a date on the calendar", d.Year, d.Month, d.Day)
	}
	return at.Format(agtypeDateLayout), nil
}
`)
	}
	if h.localTimeMicros {
		b.WriteString(`
// agtypeLocalTimeMicros encodes a LOCAL TIME into the integer a query
// binds it as, the same count agtypeLocalTime reads back.
//
// Each component is bounded on its own rather than the sum being bounded
// once. The two are not the same check: an Hour of -1 beside a Minute of
// 60 sums into the interval and would encode as midnight, which is a
// reading the caller never wrote. Bounding the components refuses it and
// makes the [0, 86400000000) interval the decode enforces a consequence
// rather than a second rule.
//
// Sub-microsecond precision truncates, which is this backend's policy for
// every temporal it stores and not a decision taken here.
func agtypeLocalTimeMicros(t LocalTime) (int64, error) {
	if t.Hour < 0 || t.Hour > 23 || t.Minute < 0 || t.Minute > 59 ||
		t.Second < 0 || t.Second > 59 || t.Nanosecond < 0 || t.Nanosecond > 999999999 {
		return 0, fmt.Errorf(
			"gqlc: hour %d minute %d second %d nanosecond %d is not a clock reading",
			t.Hour, t.Minute, t.Second, t.Nanosecond)
	}
	return int64(t.Hour)*3600000000 + int64(t.Minute)*60000000 +
		int64(t.Second)*1000000 + int64(t.Nanosecond)/1000, nil
}
`)
	}
	if h.timeMicros {
		b.WriteString(`
// agtypeTimeMicros encodes a TIME into the integer a query binds it as,
// the same count agtypeTime reads back: the clock reading UTC-NORMALISED,
// which is the reading minus its offset wrapped into the day.
//
// Normalising here is what the stored ordering rests on. Two readings at
// different offsets compare as instants because both counts are on one
// scale; storing the local reading instead would sort 23:00+02:00 after
// 22:30+00:00 when it is the earlier instant by half an hour.
//
// The offset does not cross beside it. gqlc adds no parameter to the
// author's query (ADR 0005), so a value bound here and read back through
// this package returns at the same instant with OffsetSeconds zero — the
// original zone comes back only from a sidecar the author's own query
// text writes. That is the instant's arrangement exactly, one width down.
//
// Each component is bounded on its own, and the offset with the bound
// agtypeOffset applies on the way in, so what is stored is a count some
// clock somewhere actually read. Sub-microsecond precision truncates,
// this backend's policy for every temporal it stores.
func agtypeTimeMicros(t Time) (int64, error) {
	if t.Hour < 0 || t.Hour > 23 || t.Minute < 0 || t.Minute > 59 ||
		t.Second < 0 || t.Second > 59 || t.Nanosecond < 0 || t.Nanosecond > 999999999 {
		return 0, fmt.Errorf(
			"gqlc: hour %d minute %d second %d nanosecond %d is not a clock reading",
			t.Hour, t.Minute, t.Second, t.Nanosecond)
	}
	if t.OffsetSeconds <= -86400 || t.OffsetSeconds >= 86400 {
		return 0, fmt.Errorf(
			"gqlc: offset %d seconds is not within a day of UTC", t.OffsetSeconds)
	}
	local := int64(t.Hour)*3600000000 + int64(t.Minute)*60000000 +
		int64(t.Second)*1000000 + int64(t.Nanosecond)/1000
	return agtypeWrapDay(local - int64(t.OffsetSeconds)*1000000), nil
}
`)
	}
	if h.durationMicros {
		b.WriteString(`
// agtypeDurationMicros encodes a DURATION into the integer a query binds
// it as, the same count agtypeDuration reads back.
//
// A Duration carrying months is refused rather than approximated. A month
// is not a fixed count of microseconds — it is 28, 29, 30 or 31 days
// depending on where it lands — so any count this could return would be
// one the caller did not write, and a comparison against it would be
// answered wrongly rather than refused. ADR 0002 collapsed the
// (YEAR TO MONTH) and (DAY TO SECOND) qualifiers onto one carrier, so
// which of the two a value holds is not knowable until it is in hand:
// this is a run-time refusal because there is no generate-time question
// to ask.
//
// Days are not months. A day is fixed at 86400 seconds in this encoding,
// which carries no zone and so has no daylight-saving transition to fall
// on, and it folds into the count.
//
// Sub-microsecond precision truncates, as everywhere else here.
func agtypeDurationMicros(d Duration) (int64, error) {
	if d.Months != 0 {
		return 0, fmt.Errorf(
			"gqlc: a duration of %d months has no faithful encoding here, because a month is not a fixed count of microseconds", d.Months)
	}
	return (d.Days*86400+d.Seconds)*1000000 + int64(d.Nanos)/1000, nil
}
`)
	}
	if h.unsigned {
		b.WriteString(`
// agtypeUnsigned encodes an unsigned value into the signed 64-bit integer
// an agtype scalar carries, refusing one above that range rather than
// letting it cross as the negative it would wrap to.
//
// This is the encode side of the readable set agtypeIntAs names: a UINT64
// value above MaxInt64 is unstorable, so refusing it here is refusing to
// write a value no read could ever return. uint8, uint16 and uint32 are
// absent because every one of their values fits, and uint is here because
// on a 64-bit platform it is uint64 (bd gqlc-tzjqu).
func agtypeUnsigned[T ~uint | ~uint64](v T) (int64, error) {
	const maxInt64 = 1<<63 - 1
	if uint64(v) > maxInt64 {
		return 0, fmt.Errorf(
			"gqlc: value %d does not fit the signed 64-bit integer an agtype scalar carries", v)
	}
	return int64(v), nil
}
`)
	}
	if h.encNullable {
		b.WriteString(`
// agtypeEncodedNullable runs a fallible encoder over an absent value,
// which crosses as the agtype null a nullable parameter holds.
func agtypeEncodedNullable[T, E any](in *T, encode func(T) (E, error)) (*E, error) {
	if in == nil {
		return nil, nil
	}
	out, err := encode(*in)
	if err != nil {
		return nil, err
	}
	return &out, nil
}
`)
	}
	if h.encList {
		b.WriteString(`
// agtypeEncodedList runs a fallible encoder over every element of a bound
// list. The index is named on failure: the elements share one parameter
// name, so it is the only thing that says which value was refused.
func agtypeEncodedList[T, E any](in []T, encode func(T) (E, error)) ([]E, error) {
	out := make([]E, len(in))
	for i, v := range in {
		encoded, err := encode(v)
		if err != nil {
			return nil, fmt.Errorf("gqlc: element %d: %w", i, err)
		}
		out[i] = encoded
	}
	return out, nil
}
`)
	}
}

// writeWireDecoders emits the agtype wire readers the typed decoders are
// built on, agtypeSpan through agtypeIsNull.
func writeWireDecoders(b *strings.Builder, h helpers) {
	if h.span {
		b.WriteString(`
// agtypeSpan reports where the value at the front of b ends: the offset
// of the first stop byte outside any nested structure, or len(b) when
// there is none. A string, a nested map and a nested list are each
// stepped over whole, so a delimiter one of them contains ends nothing.
func agtypeSpan(b []byte, stop byte) (int, error) {
	depth := 0
	for i := 0; i < len(b); i++ {
		if b[i] == '"' {
			for i++; i < len(b) && b[i] != '"'; i++ {
				if b[i] == '\\' {
					i++
				}
			}
			if i >= len(b) {
				return 0, fmt.Errorf("gqlc: %q leaves a string unterminated", b)
			}
			continue
		}
		if depth == 0 && b[i] == stop {
			return i, nil
		}
		switch b[i] {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth < 0 {
				return 0, fmt.Errorf("gqlc: %q closes a structure it never opened", b)
			}
		}
	}
	if depth != 0 {
		return 0, fmt.Errorf("gqlc: %q leaves a structure open", b)
	}
	return len(b), nil
}
`)
	}
	if h.object {
		b.WriteString(`
// agtypeObject splits an agtype map into its members, each key holding
// the undecoded text of its value. A map carries more than the schema
// declares: AGE stores whatever a writer wrote, so a value here may be of
// a shape no helper in this package reads, and only the ones a field asks
// for are ever decoded.
func agtypeObject(raw []byte) (map[string][]byte, error) {
	body := bytes.TrimSpace(raw)
	if len(body) < 2 || body[0] != '{' || body[len(body)-1] != '}' {
		return nil, fmt.Errorf("gqlc: %q is not an agtype map", raw)
	}
	body = bytes.TrimSpace(body[1 : len(body)-1])
	out := make(map[string][]byte)
	for len(body) > 0 {
		end, err := agtypeSpan(body, ',')
		if err != nil {
			return nil, err
		}
		member := bytes.TrimSpace(body[:end])
		body = bytes.TrimSpace(body[min(end+1, len(body)):])

		at, err := agtypeSpan(member, ':')
		if err != nil {
			return nil, err
		}
		if at == len(member) {
			return nil, fmt.Errorf("gqlc: %q is not a key and a value", member)
		}
		key, err := agtypeString(bytes.TrimSpace(member[:at]))
		if err != nil {
			return nil, err
		}
		out[key] = bytes.TrimSpace(member[at+1:])
	}
	return out, nil
}
`)
	}
	if len(h.entityDecoders) > 0 {
		b.WriteString(`
// agtypeEntity splits an agtype vertex or edge into the label it carries
// and the undecoded text of each of its properties. A vertex and an edge
// are the same object but for the annotation, so requiring the one the
// caller named is what stands between an edge's decoder and a vertex
// whose label happens to match it.
func agtypeEntity(raw []byte, annotation string) (string, map[string][]byte, error) {
	body, ok := bytes.CutSuffix(bytes.TrimSpace(raw), []byte(annotation))
	if !ok {
		return "", nil, fmt.Errorf("gqlc: %q does not carry the %s annotation", raw, annotation)
	}
	fields, err := agtypeObject(body)
	if err != nil {
		return "", nil, err
	}
	rawLabel, ok := fields["label"]
	if !ok {
		return "", nil, fmt.Errorf("gqlc: %q carries no label", raw)
	}
	label, err := agtypeString(rawLabel)
	if err != nil {
		return "", nil, err
	}
	rawProps, ok := fields["properties"]
	if !ok {
		return "", nil, fmt.Errorf("gqlc: %q carries no properties", raw)
	}
	props, err := agtypeObject(rawProps)
	if err != nil {
		return "", nil, err
	}
	return label, props, nil
}
`)
	}
	if h.list {
		b.WriteString(`
// agtypeList decodes an agtype list, reading each element through the
// decoder the caller supplies. The split steps over a nested string, map
// or list whole, so a comma inside one separates nothing; an element the
// decoder refuses fails the whole list rather than being dropped or
// zeroed, because a slice one element short is not the value the graph
// holds.
//
// The empty list decodes to a slice of length zero and not to nil: AGE
// stores it as a value, and a nil slice is what an absent property
// reaches the caller as.
func agtypeList[T any](raw []byte, decode func([]byte) (T, error)) ([]T, error) {
	body := bytes.TrimSpace(raw)
	if len(body) < 2 || body[0] != '[' || body[len(body)-1] != ']' {
		return nil, fmt.Errorf("gqlc: %q is not an agtype list", raw)
	}
	body = bytes.TrimSpace(body[1 : len(body)-1])
	out := make([]T, 0)
	for len(body) > 0 {
		end, err := agtypeSpan(body, ',')
		if err != nil {
			return nil, err
		}
		elem := bytes.TrimSpace(body[:end])
		body = bytes.TrimSpace(body[min(end+1, len(body)):])
		value, err := decode(elem)
		if err != nil {
			return nil, fmt.Errorf("gqlc: element %d of %q: %w", len(out), raw, err)
		}
		out = append(out, value)
	}
	return out, nil
}
`)
	}
	if h.nullableElem {
		b.WriteString(`
// agtypeNullableElem lifts an element decoder over the null a list whose
// element type is nullable may hold. Every decoder agtypeList is given
// refuses the literal null, which is what the NOT NULL element wants;
// this is the one place that answer changes, and it answers with the nil
// pointer rather than the Go zero, because a null read as "" or 0 is a
// value the graph does not hold.
//
// The whole-value position has no need of this: a null property is
// absent from the entity's map entirely, and agtypeNullableProperty
// reads that absence. Inside a list the null is present as a token, so
// it has to be recognised here.
func agtypeNullableElem[T any](decode func([]byte) (T, error)) func([]byte) (*T, error) {
	return func(raw []byte) (*T, error) {
		if agtypeIsNull(raw) {
			return nil, nil
		}
		out, err := decode(raw)
		if err != nil {
			return nil, err
		}
		return &out, nil
	}
}
`)
	}
	if h.nullableElem || h.nullUnionElem {
		b.WriteString(`
// agtypeIsNull reports whether a raw span is agtype's null. It is a
// named helper rather than a comparison inside the closures that read it
// so that the spelling the wire uses is one thing with one name.
func agtypeIsNull(raw []byte) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}
`)
	}
}

// writePropertyDecoders emits agtypeValue and the property lookups.
//
// Both lookups below key on ABSENCE and neither recognises an explicit
// null, unlike agtypeRecordField, which reads one as absence. Since bd
// gqlc-3ohpo that divergence is measured rather than assumed, and the
// measurement is in two halves.
//
// TestAGENeverHandsBackANullValuedProperty (bd gqlc-wc5j) enumerates the
// routes a null can take onto a property and finds each of them dropping
// the key.
// TestAGEKeepsAnExplicitNullAtARecordFieldButNotAtAProperty closes the
// two routes that enumeration cannot walk, because the server refuses
// them: CREATE (z:L $props) and SET n += $props are the only spellings
// that would put a whole caller-built map at a property slot, and both
// are declined.
//
// So the emitted claim below, that an absent key is how a null arrives,
// is the whole of the wire rather than a narrow reading of it, and
// widening these to accept a null token would add an arm no input can
// reach. The asymmetry with agtypeRecordField is reachability, not two
// readings: a record is stored as one map value, and a map arriving as a
// PARAMETER keeps its explicit nulls, because what drops a null member
// is Cypher's map literal constructor rather than the storage format.
// See writeRecordFieldHelper for that side.
func writePropertyDecoders(b *strings.Builder, h helpers) {
	if h.value {
		b.WriteString(`
// agtypeValue decodes a value of no declared shape through agtype's own
// vocabulary: its string, integer, float, boolean, list and map land on
// Go's string, int64, float64, bool, []any and map[string]any, and the
// null it carries inline lands on nil. The first byte chooses the arm,
// which is enough because agtype's structured values are self-delimiting
// and its scalars share no opening byte.
//
// A whole vertex, edge or path is a value too, suffixed with the
// annotation naming it. Under ::vertex or ::edge is a map — id, label,
// properties, and an edge's start_id and end_id — and it lands on
// map[string]any; under ::path is the list of the entities it walks, each
// annotated in turn, and it lands on []any. An annotation over any other
// body is refused rather than read as that body.
//
// Text outside that vocabulary is refused rather than carried through as
// a string: a value of unknown shape is still a value, and reading
// something that is not one as a value would put a fabricated Go value
// in a caller's hands.
func agtypeValue(raw []byte) (any, error) {
	body := bytes.TrimSpace(raw)
	for _, annotated := range [...]struct {
		name string
		open byte
	}{{"vertex", '{'}, {"edge", '{'}, {"path", '['}} {
		if entity, ok := bytes.CutSuffix(body, []byte("::"+annotated.name)); ok {
			body = bytes.TrimSpace(entity)
			if len(body) == 0 || body[0] != annotated.open {
				return nil, fmt.Errorf("gqlc: %q is not an agtype %s", raw, annotated.name)
			}
			break
		}
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("gqlc: %q is not an agtype value", raw)
	}
	switch body[0] {
	case '"':
		out, err := agtypeString(body)
		if err != nil {
			return nil, err
		}
		return out, nil
	case '[':
		out, err := agtypeList(body, agtypeValue)
		if err != nil {
			return nil, err
		}
		return out, nil
	case '{':
		out, err := agtypeMap(body)
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	switch string(body) {
	case "null":
		return nil, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	// An integer is tried first and a float second, so a value AGE wrote
	// without a fractional part keeps the width agtype held it at. A value
	// outside int64's range is one AGE evaluated as a float, and reaches
	// the caller as the float it is.
	if out, err := agtypeInt64(body); err == nil {
		return out, nil
	}
	out, err := agtypeFloat64(body)
	if err != nil {
		return nil, fmt.Errorf("gqlc: %q is not an agtype value", raw)
	}
	return out, nil
}

// agtypeMap decodes an agtype map whose members are of no declared
// shape, each read through agtypeValue.
func agtypeMap(raw []byte) (map[string]any, error) {
	members, err := agtypeObject(raw)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(members))
	for key, member := range members {
		value, err := agtypeValue(member)
		if err != nil {
			return nil, fmt.Errorf("gqlc: member %q: %w", key, err)
		}
		out[key] = value
	}
	return out, nil
}
`)
	}
	if h.prop {
		b.WriteString(`
// agtypeProperty reads one property the schema declares NOT NULL out of a
// split entity. AGE drops a property whose value is null, so an absent
// key is how a null arrives, and taking the Go zero for one would report
// absence as a value the graph holds.
func agtypeProperty[T any](props map[string][]byte, key string, decode func([]byte) (T, error)) (T, error) {
	raw, ok := props[key]
	if !ok {
		var zero T
		return zero, fmt.Errorf("gqlc: property %q is absent", key)
	}
	return decode(raw)
}
`)
	}
	if h.nullProp {
		b.WriteString(`
// agtypeNullableProperty reads one nullable property out of a split
// entity, where the absence agtypeProperty refuses is the schema's null
// and reaches the caller as the nil pointer.
func agtypeNullableProperty[T any](props map[string][]byte, key string, decode func([]byte) (T, error)) (*T, error) {
	raw, ok := props[key]
	if !ok {
		return nil, nil
	}
	out, err := decode(raw)
	if err != nil {
		return nil, err
	}
	return &out, nil
}
`)
	}
}

// listElemDocName is how a list wrapper's doc line names its element:
// the Go text, with a record leaf named by its carrier alias and a union
// leaf by its width.
//
// A record's carrier is a multi-line anonymous struct, and pasted into a
// // comment it splits the line into lines that are not comments at all,
// so the file does not parse. The stars and list levels in front of the
// leaf are walked off first and put back after, because a nullable
// record element is `*struct {…}` and a nested one `[]*struct {…}`, and
// IsDeclaredRecord answers no for both (bd gqlc-dxhwp for the star; the
// list level reached the comment raw until bd gqlc-k1dg).
//
// A union leaf is named by its width because its text is `any`, and so
// is every other union's and ANY VALUE's: the doc lines of two wrappers
// would otherwise read the same.
func listElemDocName(goType string, width graph.PropertyType) string {
	var prefix string
	for {
		if elem, ok := strings.CutPrefix(goType, "[]"); ok {
			prefix, goType, width = prefix+"[]", elem, elemWidth(width)
			continue
		}
		if elem, ok := strings.CutPrefix(goType, "*"); ok {
			prefix, goType = prefix+"*", elem
			continue
		}
		break
	}
	switch {
	case codegen.IsDeclaredRecord(goType, width):
		return prefix + codegen.RecordAliasName(width)
	case codegen.IsDeclaredUnion(goType, width):
		return prefix + string(width)
	}
	return prefix + goType
}

// writeListHelper emits the named wrapper for one Go slice type: the
// generic walk with this type's element decoder bound in. A named
// wrapper rather than the generic at each call site because a nested
// list's element decoder is the wrapper one level in, and a function
// value is what agtypeList takes.
func writeListHelper(b *strings.Builder, p listPlan) {
	elem := strings.TrimPrefix(p.goType, "[]")
	elemW := elemWidth(p.width)
	name := listHelperName(p.goType, p.width)

	shown := listElemDocName(elem, elemW)
	fmt.Fprintf(b, "\n// %s decodes an agtype list of %s elements.\n", name, shown)
	fmt.Fprintf(b, "func %s(raw []byte) (%s, error) {\n", name, p.goType)
	if nullableUnionElem(p.goType, p.width) {
		// The null is tested here and not by the union's decoder, which
		// refuses it, because a NOT NULL union position must go on
		// refusing it and the decoder is shared with those.
		fmt.Fprintf(b, "\treturn agtypeList(raw, func(elem []byte) (any, error) {\n\t\tif agtypeIsNull(elem) {\n\t\t\treturn nil, nil\n\t\t}\n\t\treturn %s(elem)\n\t})\n}\n",
			decodeFunc(elem, elemW))
		return
	}
	fmt.Fprintf(b, "\treturn agtypeList(raw, %s)\n}\n", decodeFunc(elem, elemW))
}

// nullableUnionElem reports whether a list's elements are closed unions the
// schema lets be NULL, which is every list of unions a schema can spell:
// the closed-union alternatives take no NOT NULL. Read off the width,
// because the element carries no star to say so — `any` holds its own null
// and typeMap.Property deliberately does not star it (ADR 0041).
//
// A nil element belongs to no member, so both directions pass it through
// as nil ahead of the member dispatch, which would refuse it (bd
// gqlc-3jhv). neo4j's record-field walk asks the same question for the
// same reason (unionElementIsNullable).
func nullableUnionElem(goType string, width graph.PropertyType) bool {
	elem, ok := strings.CutPrefix(goType, "[]")
	return ok && width.Kind() == graph.KindList && !width.ElemNotNull() &&
		codegen.IsDeclaredUnion(elem, width.Elem())
}

// writeEntities emits the schema's entity surface: one exported struct
// per node and edge type in Phase Z order, each followed by the decoder
// that fills it where some query decodes it (bd gqlc-m1dk).
//
// No sealed edge-union interface comes out here, and no marker method.
// Those belong to a column binding more than one candidate edge type,
// which this backend refuses ahead of Prepare (edgeUnionReason), so a
// batch reaching emission carries none: a prepared query's EdgeUnions
// is filled only from a ResolvedEdgeUnion column or from a list with
// one at its leaf, and unservedColumn refuses both.
func writeEntities(b *strings.Builder, entities []wiredEntity, decoded map[string]bool) {
	for _, e := range entities {
		b.WriteString("\n")
		writeEntityStruct(b, e.Entity)
		if decoded[e.Name] {
			b.WriteString("\n")
			writeEntityDecoder(b, e)
		}
	}
}

// decodedEntities is the subset of entities, in their order, that some
// query of prepared decodes (codegen.DecodedEntities).
func decodedEntities(entities []wiredEntity, prepared codegen.Prepared) []wiredEntity {
	decoded := codegen.DecodedEntities(prepared)
	var out []wiredEntity
	for _, e := range entities {
		if slices.ContainsFunc(decoded, func(d codegen.Entity) bool { return d.Name == e.Name }) {
			out = append(out, e)
		}
	}
	return out
}

// writeEntityStruct emits one entity's exported struct declaration. A
// nullable property is a pointer field, which is what carries the
// difference between a property the graph holds and one it does not.
func writeEntityStruct(b *strings.Builder, e codegen.Entity) {
	if e.Kind == codegen.EntityNode {
		fmt.Fprintf(b, "// %s corresponds to the %s node type.\n", e.Name, e.DocAxis)
	} else {
		fmt.Fprintf(b, "// %s corresponds to the %s.\n", e.Name, e.DocAxis)
	}
	fmt.Fprintf(b, "type %s struct {\n", e.Name)
	for _, f := range e.Fields {
		b.WriteString("\t" + f.Field + " ")
		if f.Nullable {
			b.WriteString("*")
		}
		b.WriteString(f.GoType + "\n")
	}
	b.WriteString("}\n")
}

// writeEntityDecoder emits one entity's decode<Name> helper. It takes the
// undecoded column text a query method scanned, and holds the label check
// every call site goes through.
func writeEntityDecoder(b *strings.Builder, e wiredEntity) {
	// A zero-property entity reads nothing out of the map, and an
	// unused local does not compile.
	props := "props"
	if len(e.Fields) == 0 {
		props = "_"
	}
	fmt.Fprintf(b, "// decode%s decodes an agtype %s into a %s struct, enforcing\n", e.Name, strings.TrimPrefix(e.annotation, "::"), e.Name)
	b.WriteString("// the label and the per-property nullability the schema declares.\n")
	fmt.Fprintf(b, "func decode%s(raw []byte) (%s, error) {\n", e.Name, e.Name)
	fmt.Fprintf(b, "\tlabel, %s, err := agtypeEntity(raw, %q)\n", props, e.annotation)
	fmt.Fprintf(b, "\tif err != nil {\n\t\treturn %s{}, fmt.Errorf(%q, err)\n\t}\n", e.Name, "decode "+e.Name+": %w")
	fmt.Fprintf(b, "\tif label != %q {\n", e.label)
	fmt.Fprintf(b, "\t\treturn %s{}, fmt.Errorf(%q, %q, label)\n\t}\n",
		e.Name, "decode "+e.Name+": expected label %q, got %q", e.label)
	fmt.Fprintf(b, "\tvar out %s\n", e.Name)
	for i, f := range e.Fields {
		writeEntityFieldDecode(b, e.Entity, i, f)
	}
	b.WriteString("\treturn out, nil\n}\n")
}

// writeEntityFieldDecode emits the read of the property at index i. A
// width narrower than the agtype scalar it rides in is produced by the
// decoder itself rather than converted here, so the struct carries the
// width the schema declared and a value that width cannot hold fails the
// read instead of wrapping (ADR 0037).
func writeEntityFieldDecode(b *strings.Builder, e codegen.Entity, i int, f codegen.EntityField) {
	value := valueName(i)
	reader := "agtypeProperty"
	if f.Nullable {
		reader = "agtypeNullableProperty"
	}
	fmt.Fprintf(b, "\t%s, err := %s(props, %q, %s)\n", value, reader, f.PropName, decodeFunc(f.GoType, f.Width))
	fmt.Fprintf(b, "\tif err != nil {\n\t\treturn %s{}, fmt.Errorf(%q, err)\n\t}\n",
		e.Name, "decode "+e.Name+"."+f.Field+": %w")
	if sidecar, ok := offsetSidecar(f); ok {
		// Both zoned carriers read the same property; which helper reads
		// it is the carrier's, since an instant re-zones by moving its
		// Location and a TIME by rebuilding its clock reading.
		zoner := "agtypeZone"
		if f.GoType == goTime {
			zoner = "agtypeTimeZone"
		}
		writeZoning(b, e, i, f, sidecar, zoner)
		return
	}
	fmt.Fprintf(b, "\tout.%s = %s\n", f.Field, value)
}

// writeZoning emits the read of one zoned property's offset sidecar and
// the assignment of the zoned value. It runs only inside an entity
// decoder: the sidecar is a second property of the same vertex, which a
// projection of the value alone does not carry.
//
// sidecar is offsetSidecar's answer for f: the key this reads is the key
// the collision gate refuses. zoner is the helper that takes the offset,
// which differs by carrier while the shape of the call does not — both
// take (props, key, value) and answer (value, error), so the nullable
// composition below is written once.
func writeZoning(b *strings.Builder, e codegen.Entity, i int, f codegen.EntityField, sidecar, zoner string) {
	value := valueName(i)
	fail := fmt.Sprintf("\t\treturn %s{}, fmt.Errorf(%q, err)\n", e.Name, "decode "+e.Name+"."+f.Field+": %w")
	if !f.Nullable {
		fmt.Fprintf(b, "\tout.%s, err = %s(props, %q, %s)\n", f.Field, zoner, sidecar, value)
		fmt.Fprintf(b, "\tif err != nil {\n%s\t}\n", fail)
		return
	}
	fmt.Fprintf(b, "\tif %s != nil {\n", value)
	fmt.Fprintf(b, "\t\tzoned, err := %s(props, %q, *%s)\n", zoner, sidecar, value)
	fmt.Fprintf(b, "\t\tif err != nil {\n\t%s\t\t}\n", fail)
	fmt.Fprintf(b, "\t\t%s = &zoned\n\t}\n", value)
	fmt.Fprintf(b, "\tout.%s = %s\n", f.Field, value)
}

// wiredEntity is an entity together with the form it takes on the wire:
// the single label AGE stamps on every vertex and edge, and the
// annotation that says which of the two it is. The two fields are
// unexported and wireEntity is the only thing that fills them, so a
// populated value has been past the single-label check; the zero value
// carries no label to check against and belongs to no entity.
type wiredEntity struct {
	codegen.Entity

	label      string
	annotation string
}

// wireEntity is an entity's wire form, with ok=false for a node or edge
// type declared under any number of labels but one.
func wireEntity(e codegen.Entity) (wiredEntity, bool) {
	labels, annotation := e.EdgeKey.KeyLabels, edgeAnnotation
	if e.Kind == codegen.EntityNode {
		labels, annotation = e.Labels, vertexAnnotation
	}
	label, ok := single(labels)
	if !ok {
		return wiredEntity{}, false
	}
	return wiredEntity{Entity: e, label: label, annotation: annotation}, true
}

// single is the one label a key label set holds, with ok=false for any
// other number.
func single(k graph.LabelSetKey) (string, bool) {
	parts := k.Split()
	if len(parts) != 1 {
		return "", false
	}
	return parts[0], true
}
