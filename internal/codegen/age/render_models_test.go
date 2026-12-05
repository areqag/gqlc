package age_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/codegen/age"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/queryfile"
)

// propertyCarriers is every Go type text the property table names, read
// out of the package's AST rather than written out here — so a carrier
// the table gains is a row the sweeps below gain, with no edit to this
// file.
//
// It was a hand-written list of eleven graph.PropertyType values until bd
// gqlc-4lkv, under a doc comment that claimed this derivation and did not
// have it. Those eleven reached nine of the twenty-one carriers the table
// names. TIME was among the twelve with no row, and it is the second of
// the two carriers that keep a zone — the subject of the first sweep
// below.
//
// The sweeps range over CARRIERS and not over widths because a carrier is
// the whole of what any of them uses a width for: each maps its width
// through the table and then names only the Go type that came back.
// Ranging over the carrier is that same population one step shorter, and
// it is the population typeTableGoTypes can derive; a width is not, since
// graph.PropertyType is an open string type with no set to walk.
//
// What this inherits is that walk's reach, which is narrower than the
// table's output: the texts are the ones the table returns as string
// LITERALS, so the list arm's composed `"[]" + elem` contributes nothing
// and LIST<ANY>'s own literal is the only list carrier here. That is why
// the two hand-written list rows are gone rather than carried over.
// Nothing is lost to these three invariants by that: helpers.need peels a
// slice to its element before marking anything, so what a []Date row
// asserted about the time import is what the Date row asserts.
func propertyCarriers(t *testing.T) []string {
	t.Helper()

	carriers := typeTableGoTypes(t)["Property"]
	require.NotEmpty(t, carriers,
		"the walk read no Go type out of typeMap.Property, so every sweep keyed on this ranges over "+
			"nothing and passes having asserted nothing")
	return carriers
}

// propertyRow is one row of the three sweeps below: a carrier and the
// width it came from. The width is what helpers.need dispatches the
// record arm on, and it is the zero value for every derived row —
// which is what those rows carried implicitly before records existed,
// since a zero width is neither a list nor a record.
type propertyRow struct {
	goType string
	width  graph.PropertyType
}

// propertyRows is propertyCarriers plus the record rows that walk cannot
// reach.
//
// The derivation reads the texts typeMap.Property returns as string
// LITERALS. A record's carrier is not one: it is composed per encoding
// from the field list, exactly as the list arm's `"[]" + elem` is, so no
// record row can appear in the derived population however many records
// the table learns to carry. Hand-writing the record rows here is the
// same concession the doc above records for lists — and unlike a list,
// it is not covered by peeling to an element, because what a record row
// asserts is about helpers named from the ENCODING.
//
// The carriers are asked of the table rather than spelled, so a row is
// dropped rather than faked if this backend stops carrying the width.
func propertyRows(t *testing.T) []propertyRow {
	t.Helper()

	var rows []propertyRow
	for _, goType := range propertyCarriers(t) {
		rows = append(rows, propertyRow{goType: goType})
	}
	for _, width := range []graph.PropertyType{
		recordWidth, graph.ListOf(recordWidth, false), graph.TypeAnyRecord,
	} {
		goType, ok := age.TypeMap{}.Property(width)
		require.True(t, ok, "this backend no longer carries %s, so the record rows are stale", width)
		rows = append(rows, propertyRow{goType: goType, width: width})
	}
	return rows
}

// recordWidth is the record these sweeps carry. Its fields are chosen so
// that the row is not a restatement of the scalar rows above it:
//
//   - the DATE marks a helper the record's own decoder names, so a
//     record that marked nothing but itself renders a file naming
//     agtypeDate without declaring it, and the closure sweep says so;
//   - the nullable field is the arm that writes no key on the encode
//     side and reads absence as null on the decode side, and it is the
//     only one of the two arms a record of all-NOT NULL fields reaches;
//   - the field names are not the Go field names they mangle to, so an
//     emission that spelled the Go name on the wire is visible.
//
// It is a package-level var rather than a literal in each sweep because
// two spellings of "the record" would be two encodings, and the helper
// suffix is derived from the encoding.
var recordWidth = graph.RecordOf([]graph.RecordField{
	{Name: "zip_code", Type: graph.TypeInt32, NotNull: true},
	{Name: "seen_on", Type: graph.TypeDate, NotNull: true},
	{Name: "note", Type: graph.TypeString},
})

// TestZoneIsMarkedOnlyBesideTheInstant pins the invariant importsTime
// leans on. The sidecar read is marked on an entity field whose Go type
// is the instant, and that same field marks the instant decode; a zone
// marked without one would answer importsTime false and leave models.go
// naming time with no import for it.
//
// The rows are propertyRows, so a carrier the property table gains is a
// row this sweep gains.
func TestZoneIsMarkedOnlyBesideTheInstant(t *testing.T) {
	sawInstant := false
	for _, row := range propertyRows(t) {
		var h age.Helpers
		h.ForEntities([]age.WiredEntity{{Entity: codegen.Entity{
			Name:   "E",
			Fields: []codegen.EntityField{{PropName: "p", Field: "P", GoType: row.goType, Width: row.width}},
		}}})

		if h.Zone() {
			require.True(t, h.Instant(), "%s marks the sidecar read with no instant beside it", row.goType)
			sawInstant = true
		}
	}
	require.True(t, sawInstant, "no carrier in the sweep marked the sidecar read, so the invariant went untested")
}

// TestImportsTimeAgreesWithTheEmittedFile is the check that keeps the
// time import honest against the helpers themselves rather than against
// a list of widths written beside them. models.go is rendered for a batch
// carrying one width, and the answer importsTime gave is required to
// match whether the rendered bytes actually spell a time qualifier.
//
// Both directions matter and both are cheap to get wrong. A width that
// marks a helper naming time without marking importsTime emits a file
// that does not compile; one that marks importsTime without needing it
// emits an unused import, which does not compile either. LOCAL TIME and
// DURATION are the widths that make this more than a restatement: they
// are temporals whose helpers do int64 arithmetic and name no time at
// all, so a gate written as "the batch carries a temporal" is red here.
func TestImportsTimeAgreesWithTheEmittedFile(t *testing.T) {
	for _, row := range propertyRows(t) {
		t.Run(row.goType, func(t *testing.T) {
			entities := []age.WiredEntity{age.WiredEntity{
				Entity: codegen.Entity{Name: "E", Fields: []codegen.EntityField{{PropName: "p", Field: "P", GoType: row.goType, Width: row.width}}},
			}.WithLabels("E", age.VertexAnnotation)}
			var h age.Helpers
			h.ForEntities(entities)

			src := string(age.RenderModels("m", entities, h))
			// The import line itself is what importsTime writes, so the
			// witness has to be a use of the package and not that line.
			names := strings.Contains(src, "time.Time") || strings.Contains(src, "time.Parse") ||
				strings.Contains(src, "time.Date") || strings.Contains(src, "time.UnixMicro") ||
				strings.Contains(src, "time.FixedZone")
			require.Equal(t, names, h.ImportsTime(),
				"importsTime()=%v but the rendered models.go %s time", h.ImportsTime(),
				map[bool]string{true: "names", false: "does not name"}[names])
		})
	}
}

// TestTheWireLabelsReachTheEmittedDecoder pins that the two labels an
// entity is wired with are the two the generated decoder enforces: the
// annotation is what agtypeEntity strips, and the wire label is what the
// equality check beneath it demands.
//
// It exists as the positive control for the WithLabels bridge. Every
// other test that wires an entity asserts on what its FIELDS render to,
// so a WithLabels that dropped both labels on the floor left those tests
// green — the emitted decoder then strips the empty annotation and
// demands the empty label, and nothing in the package noticed. The label
// here is deliberately not the entity's name, so a decoder that echoed
// the name instead of the label would not satisfy it either.
func TestTheWireLabelsReachTheEmittedDecoder(t *testing.T) {
	goType, ok := age.TypeMap{}.Property(graph.TypeString)
	require.True(t, ok)

	e := age.WiredEntity{Entity: codegen.Entity{
		Name:   "E",
		Kind:   codegen.EntityNode,
		Fields: []codegen.EntityField{{PropName: "p", Field: "P", GoType: goType}},
	}}.WithLabels("Widget", age.VertexAnnotation)

	var h age.Helpers
	h.ForEntities([]age.WiredEntity{e})
	src := string(age.RenderModels("models", []age.WiredEntity{e}, h))

	require.Contains(t, src, strconv.Quote(age.VertexAnnotation),
		"the emitted decoder does not strip the annotation the entity was wired with")
	require.Contains(t, src, strconv.Quote("Widget"),
		"the emitted decoder does not demand the wire label the entity was wired with")
}

// TestEmittedHelpersAreClosedOverWhatTheyCall renders models.go for a
// batch carrying one width and nothing else, and requires every agtype
// helper the file names to be one the file declares.
//
// A helper is emitted only when the batch marks it, and one helper is
// allowed to be written in terms of another — agtypeInstant reads its
// micros through agtypeInt64 — so a width that marks the caller without
// also marking the callee emits a package that does not compile. Every
// schema fixture in this package carries several widths at once, so each
// of them supplies the callee by some other route and none of them can
// see that hole; a batch of exactly one width is what exposes it.
//
// The two DIRECTIONS are separate batches for the same reason the widths
// are. A batch that both reads and binds the width supplies each
// direction's helpers to the other, so it cannot see an emission that
// writes one direction's helper on the other direction's evidence — which
// is precisely the hole a record opened: a record READ but never bound
// emitted an encoder naming agtypeDateText, a helper only the bind path
// marks. Read-only and bind-only are the batches a real schema has, and
// they are the two that expose it.
func TestEmittedHelpersAreClosedOverWhatTheyCall(t *testing.T) {
	for _, row := range propertyRows(t) {
		for _, nullable := range []bool{false, true} {
			e := age.WiredEntity{
				Entity: codegen.Entity{
					Name:   "E",
					Kind:   codegen.EntityNode,
					Fields: []codegen.EntityField{{PropName: "p", Field: "P", GoType: row.goType, Width: row.width, Nullable: nullable}},
				},
			}.WithLabels("E", age.VertexAnnotation)
			param := codegen.Param{RawName: "p", Field: "P", GoType: row.goType, Width: row.width, Nullable: nullable}

			for _, d := range []struct {
				name string
				read bool
				bind bool
			}{
				{"read only", true, false},
				{"bind only", false, true},
				{"both", true, true},
			} {
				var h age.Helpers
				var entities []age.WiredEntity
				if d.read {
					entities = []age.WiredEntity{e}
					h.ForEntities(entities)
				}
				if d.bind {
					age.HelpersForParams(&h, []codegen.Param{param})
				}

				src := age.RenderModels("models", entities, h)
				require.Empty(t, undeclaredHelperIdents(t, src),
					"a %s batch of one %s property (nullable=%t) names an agtype helper it does not declare, so the emitted package does not compile",
					d.name, row.goType, nullable)
			}
		}
	}
}

// undeclaredHelperIdents parses one emitted models.go and returns every
// generated helper it names without declaring. A helper reaches the list
// whether it is called outright or passed by value as a decoder
// argument, because either one is a reference the compiler resolves.
//
// The helper families are named rather than "every undeclared identifier"
// because the file legitimately names identifiers it does not declare —
// fmt, json, the language's own builtins — and resolving those is the
// compiler's job, not this walk's.
func undeclaredHelperIdents(t *testing.T, src []byte) []string {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), "models.go", src, parser.SkipObjectResolution)
	require.NoError(t, err, "the emitted models.go does not parse:\n%s", src)

	declared := map[string]struct{}{}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				declared[d.Name.Name] = struct{}{}
			}
		case *ast.GenDecl:
			// A helper's constants are declarations the compiler resolves
			// just as it resolves the helpers — the date layout is one —
			// so a walk that reads only funcs reports them all missing.
			for _, spec := range d.Specs {
				switch spec := spec.(type) {
				case *ast.ValueSpec:
					for _, name := range spec.Names {
						declared[name.Name] = struct{}{}
					}
				case *ast.TypeSpec:
					// A record's carrier is an ALIAS, so it is a type
					// declaration and not a func. A walk reading only funcs
					// reports every alias the helper signatures name as
					// missing.
					declared[spec.Name.Name] = struct{}{}
				}
			}
		}
	}

	var missing []string
	seen := map[string]struct{}{}
	record := func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		// An identifier is a leaf, so the walk stops here either way.
		if _, isDeclared := declared[id.Name]; isDeclared || !isEmittedHelper(id.Name) {
			return false
		}
		if _, dup := seen[id.Name]; !dup {
			seen[id.Name] = struct{}{}
			missing = append(missing, id.Name)
		}
		return false
	}
	ast.Inspect(file, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok {
			return true
		}
		// A declaration's own name is not a reference to it, so the walk
		// skips the name and descends into the signature and the body.
		ast.Inspect(fn.Type, record)
		if fn.Body != nil {
			ast.Inspect(fn.Body, record)
		}
		return false
	})
	return missing
}

// isEmittedHelper reports whether a name belongs to one of the families
// renderModels emits on demand, which are exactly the names that can go
// missing: everything else the file spells is either declared beside its
// use or is the standard library's.
//
// The record families are here and not only "agtype" because a record's
// carrier and its helper pair are named from the ENCODING's digest —
// record<h>, decodeRecord<h>, encodeRecord<h> — so a walk keyed on the
// agtype prefix alone cannot see a record helper the emission names and
// does not declare. Measured: mutating the width descent in helpers.need
// so a list element's record went unmarked left the emission naming
// decodeRecord<h> with no declaration, and this sweep called it a pass.
//
// An ENTITY decoder is decode<Entity>, which collides with this family
// only for an entity actually named Record-something — and that one is
// declared by writeEntities, so it never reaches the test.
func isEmittedHelper(name string) bool {
	for _, prefix := range []string{"agtype", "record", "decodeRecord", "encodeRecord"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// TestTheRecordFieldHelperIsDeclaredOnlyWhereARecordReadsAField is the
// converse of the closure sweep above, for the one helper whose mark sat
// on the wrong evidence (bd gqlc-vvxn): agtypeRecordField declared means
// agtypeRecordField called.
//
// The closure sweep cannot see this direction. A helper declared with no
// caller is Go, so the package compiles, and the only other thing holding
// it was the golden that recorded it. needRecord marked the helper for
// every record that decodes; the call sites are one per FIELD, so
// `RECORD { }` marked it and called nothing.
//
// The record with fields is the control: a fix that stopped emitting the
// helper altogether passes the field-less rows and fails there, on the
// closure sweep as well.
//
// The rows after the first four each hold a mutant of the mark that the
// first four pass and that only a golden, or nothing, held (bd gqlc-52p2):
//
//   - a field-less record BEFORE one with fields, in one batch. A mark
//     taken only for the first record decoded (`len(h.recordDecoders) ==
//     1`) reads the field-less one, marks nothing, and the second record's
//     decoder calls a helper the file does not declare. No fixture has
//     that order, so the whole age and conformance packages passed it;
//   - the reverse order, which holds the mirror image: the mark written
//     as an ASSIGNMENT above the loop, `h.recordField = len(Fields) > 0`,
//     so the LAST record decoded decides. That one passes the row above
//     and fails here, and it too passed both packages. Each row passes
//     under the other's mutant, so it takes the pair to hold that
//     the mark is a disjunction over the batch's records and not a
//     function of any one of them;
//   - a record of a single NULLABLE field. recordWidth has three fields,
//     two of them NOT NULL, so a mark taken only when `len(Fields) > 1`,
//     or only for a NOT NULL field, still marked it. Only goldens caught
//     those — union_only_carrier_under_record both, and
//     union_only_carrier_record_member the first — and no row here did;
//   - a record whose ONLY field is a field-less record. The outer decoder
//     reads its one field through the helper and the inner decoder reads
//     none, so a mark withheld where the field is itself a declared
//     record leaves nothing to mark it. The row after it puts a field on
//     the inner record and PASSES under that mutant, because the inner
//     record's own walk marks: it is there to say which of the two
//     shapes the mutant shows on.
func TestTheRecordFieldHelperIsDeclaredOnlyWhereARecordReadsAField(t *testing.T) {
	const helper = "agtypeRecordField"
	empty := graph.RecordOf(nil)
	oneNullable := graph.RecordOf([]graph.RecordField{{Name: "note", Type: graph.TypeString}})
	onlyARecord := graph.RecordOf([]graph.RecordField{{Name: "inner", Type: empty, NotNull: true}})
	onlyAFieldedRecord := graph.RecordOf([]graph.RecordField{{Name: "inner", Type: oneNullable, NotNull: true}})

	for _, row := range []struct {
		widths []graph.PropertyType
		calls  bool
	}{
		{[]graph.PropertyType{empty}, false},
		{[]graph.PropertyType{graph.ListOf(empty, true)}, false},
		{[]graph.PropertyType{recordWidth}, true},
		{[]graph.PropertyType{graph.ListOf(recordWidth, true)}, true},
		{[]graph.PropertyType{empty, recordWidth}, true},
		{[]graph.PropertyType{recordWidth, empty}, true},
		{[]graph.PropertyType{oneNullable}, true},
		{[]graph.PropertyType{onlyARecord}, true},
		{[]graph.PropertyType{onlyAFieldedRecord}, true},
	} {
		t.Run(widthsName(row.widths), func(t *testing.T) {
			entities := entityOfWidths(t, row.widths)
			var h age.Helpers
			h.ForEntities(entities)

			declared, called := helperDeclaredAndCalled(t, age.RenderModels("models", entities, h), helper)
			require.Equal(t, row.calls, called,
				"the row's own premise is off: decoding %s was expected to call %s %t",
				widthsName(row.widths), helper, row.calls)
			require.Equal(t, called, declared,
				"a read-only batch of one entity with the properties %s declares %s = %t and calls it = %t. "+
					"Declared with no caller is an unexported function nothing reaches, which compiles and "+
					"which only the golden would record; called with no declaration does not compile",
				widthsName(row.widths), helper, declared, called)
		})
	}
}

// widthsName names a row by its property widths in declaration order,
// which for a row of one is the width itself.
func widthsName(widths []graph.PropertyType) string {
	names := make([]string, len(widths))
	for i, w := range widths {
		names[i] = string(w)
	}
	return strings.Join(names, " then ")
}

// entityOfWidths is one node entity with a property per width, in the
// order given. The order is the point for the rows that carry two:
// helpers.ForEntities walks the fields in it.
func entityOfWidths(t *testing.T, widths []graph.PropertyType) []age.WiredEntity {
	t.Helper()

	fields := make([]codegen.EntityField, len(widths))
	for i, width := range widths {
		goType, ok := age.TypeMap{}.Property(width)
		require.True(t, ok, "this backend no longer carries %s, so the row is stale", width)
		fields[i] = codegen.EntityField{
			PropName: "p" + strconv.Itoa(i), Field: "P" + strconv.Itoa(i), GoType: goType, Width: width,
		}
	}
	return []age.WiredEntity{age.WiredEntity{Entity: codegen.Entity{
		Name:   "E",
		Kind:   codegen.EntityNode,
		Fields: fields,
	}}.WithLabels("E", age.VertexAnnotation)}
}

// helperDeclaredAndCalled parses one emitted models.go and reports whether
// it declares the named func and whether any OTHER func's body names it.
func helperDeclaredAndCalled(t *testing.T, src []byte, name string) (declared, called bool) {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), "models.go", src, parser.SkipObjectResolution)
	require.NoError(t, err, "the emitted models.go does not parse:\n%s", src)

	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if fn.Recv == nil && fn.Name.Name == name {
			declared = true
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == name {
				called = true
			}
			return true
		})
	}
	return declared, called
}

// TestEveryBoundRecordsEncoderIsDeclaredAndEveryDeclaredOneIsCalled is
// TestTheRecordFieldHelperIsDeclaredOnlyWhereARecordReadsAField turned to
// the ENCODE direction, where the helper is not one name behind one bool
// but one name PER RECORD behind a set: for each of
// encodeRecord<h> and decodeRecord<h>, the names the emission calls are
// the names models.go declares, record by record and counted.
//
// The call sites are in two files. A bound parameter's encoder is named
// in the query file and a record field's in the encoder of the record it
// sits in, so the batch is rendered whole and both files are walked; the
// closure sweep above reads models.go alone and cannot see the first.
// Each bind site is held to naming its OWN record's encoder as well,
// because two sites that swap encoders leave both name sets as they were.
//
// What each row holds, each measured as a mutant of the mark (bd
// gqlc-oqvz):
//
//   - two different records bound in one batch. A mark taken only for the
//     first record bound (`len(h.recordEncoders) == 0`) leaves the second
//     one's encoder called and undeclared, and the whole age and
//     conformance packages passed it: no fixture binds two. The mirror
//     image, the set REPLACED at each mark so that only the last record
//     bound is in it, fails this same row on the first record. The check
//     is per record, so both of those fail under any row binding two;
//   - the same two in the other order, because an ORDER-DEPENDENT mark
//     needs both orders and the row above is one. A record marked only
//     if its encoding sorts after every one already marked passes every
//     other row binding two except the field-less row and the
//     one-Go-type row, which happen to descend as well: recordWidth's
//     encoding sorts before small's. Its mirror fails on the row above
//     and passes here;
//   - a field-less record between two others. A mark that RESETS the set
//     when the record has no field drops the one bound before it, and no
//     other row binds one. It descends from its first bind to its second,
//     so it fails under the ascending-only mark too;
//   - one record bound twice declares ONE encoder. The walk keeps repeats,
//     so a record planned once per bind shows as one name declared twice,
//     which parses and does not compile. It takes BOTH dedupes gone to
//     show here — needRecordEncode's early return and markRecord's
//     Contains — because for a repeated bind each covers for the other;
//   - one record read and bound is where markRecord's Contains shows
//     alone, since the two directions reach it past two different early
//     returns. It also holds an encode mark that returns early on the
//     shared h.records list rather than on its own direction's set: that
//     one sees the read, marks nothing, and the bind calls an undeclared
//     encoder;
//   - read only and bind only are the two leaks. An encoder marked on a
//     READ is declared with no caller, and so is a decoder marked on a
//     bind. Marked bare, either one names a field helper nothing declares
//     and the closure sweep says so; marked together with its fields'
//     helpers it is closed and compiles, and the sweep passes it;
//   - a record bound only as another's FIELD. Its call site is in
//     models.go, and it fails under the first row's two mutants with one
//     parameter and no second bind;
//   - a record bound inside a LIST beside a different one bound NULLABLE.
//     A mark withheld from a list's element, or from a nullable
//     parameter, leaves that record's encoder named by the combinator
//     around it and undeclared. No other test in the age or conformance
//     packages failed under either, and no other row here under the
//     second;
//   - a list of NULLABLE records. forParam peels the element's star into
//     a variable of its own, and a mark withheld when it is set passes the
//     row above, whose list elements are NOT NULL;
//   - two records of one Go type: `zip_code` and `zipCode` both carry as
//     the same struct text and are two encodings, so two encoders. Records
//     dedupe on the encoding today and this passes; a dedupe keyed on the
//     Go type text, which is how the list wrappers dedupe (bd gqlc-3s7q),
//     declares one and calls two. `zipCode` sorts before `zip_code`, so
//     this row descends and fails under the ascending-only mark as well.
func TestEveryBoundRecordsEncoderIsDeclaredAndEveryDeclaredOneIsCalled(t *testing.T) {
	small := graph.RecordOf([]graph.RecordField{{Name: "x", Type: graph.TypeInt32, NotNull: true}})
	around := graph.RecordOf([]graph.RecordField{{Name: "inner", Type: small, NotNull: true}})
	empty := graph.RecordOf(nil)
	snake := graph.RecordOf([]graph.RecordField{{Name: "zip_code", Type: graph.TypeInt32, NotNull: true}})
	camel := graph.RecordOf([]graph.RecordField{{Name: "zipCode", Type: graph.TypeInt32, NotNull: true}})
	snakeTy, _ := age.TypeMap{}.Property(snake)
	camelTy, _ := age.TypeMap{}.Property(camel)
	require.Equal(t, snakeTy, camelTy,
		"the two field names no longer mangle to one Go field, so the row binding both is two records of two Go types")

	for _, row := range []struct {
		name     string
		reads    []graph.PropertyType
		binds    []boundWidth
		encoders []graph.PropertyType
		decoders []graph.PropertyType
	}{
		{
			name: "two records bound", binds: []boundWidth{{width: recordWidth}, {width: small}},
			encoders: []graph.PropertyType{recordWidth, small},
		},
		{
			name: "the same two in the other order", binds: []boundWidth{{width: small}, {width: recordWidth}},
			encoders: []graph.PropertyType{recordWidth, small},
		},
		{
			name: "a field-less record between two others", binds: []boundWidth{{width: recordWidth}, {width: empty}, {width: small}},
			encoders: []graph.PropertyType{recordWidth, empty, small},
		},
		{
			name: "one record bound twice", binds: []boundWidth{{width: small}, {width: small}},
			encoders: []graph.PropertyType{small},
		},
		{
			name: "one record read and bound", reads: []graph.PropertyType{recordWidth}, binds: []boundWidth{{width: recordWidth}},
			encoders: []graph.PropertyType{recordWidth}, decoders: []graph.PropertyType{recordWidth},
		},
		{
			name: "read only", reads: []graph.PropertyType{recordWidth},
			decoders: []graph.PropertyType{recordWidth},
		},
		{
			name: "bind only", binds: []boundWidth{{width: recordWidth}},
			encoders: []graph.PropertyType{recordWidth},
		},
		{
			name: "a record bound as a field", binds: []boundWidth{{width: around}},
			encoders: []graph.PropertyType{around, small},
		},
		{
			name: "a list of one and a nullable other", binds: []boundWidth{{width: graph.ListOf(recordWidth, true)}, {width: small, nullable: true}},
			encoders: []graph.PropertyType{recordWidth, small},
		},
		{
			name: "a list of nullable records", binds: []boundWidth{{width: graph.ListOf(recordWidth, false)}},
			encoders: []graph.PropertyType{recordWidth},
		},
		{
			name: "two records of one Go type", binds: []boundWidth{{width: snake}, {width: camel}},
			encoders: []graph.PropertyType{snake, camel},
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			files := renderBoundBatch(t, row.reads, row.binds)
			requireEachBindSiteNamesItsOwnEncoder(t, files[1], row.binds)
			requireDeclaredIffCalled(t, files, row.encoders, row.decoders)
		})
	}
}

// TestEveryBoundUnionsEncoderIsDeclaredAndEveryDeclaredOneIsCalled is the
// test above for closed unions, whose two direction sets are the record
// ones over again: for each of encodeUnion<h> and decodeUnion<h>, the
// names the emission calls are the names models.go declares, union by
// union and counted (bd gqlc-rz8m).
//
// One thing is not the record side over again. Every closed union carries
// as `any`, so two unions of one Go type text is not a contrived row here
// but every row binding two, and a mark or a bind site keyed on the Go
// type text where it should be keyed on the encoding is the ordinary way
// for this to go wrong — it is how the list DECODE wrappers dedupe (bd
// gqlc-3s7q). The encode side does not have that hole: each bind site
// composes its own closure over its own union's encoder and no named list
// wrapper is shared. These rows are what would notice if it grew one.
//
// What each row holds, each measured as a mutant:
//
//   - two different unions bound in one batch. A mark taken only for the
//     first union bound leaves the second one's encoder called and
//     undeclared, and the whole age and conformance packages passed it: no
//     fixture binds two. So did the set REPLACED at each mark, and so did
//     an early return on any marked union of the same Go type text. All
//     three fail every row here that reaches two unions;
//   - the same two in the other order, because an ORDER-DEPENDENT mark
//     needs both orders. A union marked only if its encoding sorts after
//     every one already marked fails this row and no other, since every
//     other row reaching two happens to ascend; its mirror fails those
//     and passes here;
//   - a lone-member union between two others. `ANY<INT32 NOT NULL>` is the
//     one union whose member walk is a single step, and a mark that
//     RESETS the set on meeting it drops the union bound before it. No
//     other row binds one, and this one ascends throughout, so the
//     ascending-only mark passes it;
//   - one union bound twice declares ONE encoder. It takes both dedupes
//     gone to show here — needUnionEncode's early return and markUnion's
//     Contains — because for a repeated bind each covers for the other.
//     The early return alone removed fails nothing anywhere: the map
//     write is idempotent and the list still dedupes;
//   - one union read and bound is where markUnion's Contains shows alone,
//     and it holds an encode mark that returns early on the shared
//     h.unions list rather than on its own direction's set;
//   - read only and bind only are the two leaks: an encoder marked on a
//     READ and a decoder marked on a bind are each declared with no
//     caller, which compiles. The decoder leak, marked together with its
//     members' helpers, failed nothing else in either package;
//   - a union bound only as a FIELD of a bound record. It is the only
//     union in its batch, so the first-only family passes it; what it
//     holds is the record's field walk stepping over a union, which the
//     two rows after it fail under too;
//   - the same union two records deep. A field walk that steps over a
//     union only BELOW the first record level passes the row above, and
//     nothing else in either package failed under it. It is a record row
//     and a union row at once: both records' encoders and the union's;
//   - a union bound under a RECORD MEMBER of another. A member walk that
//     does not descend into a record member leaves that record's encoder
//     named by the union's body and undeclared, and the union beneath it
//     unmarked; one golden, union_only_carrier_record_member, failed under
//     it besides. It reaches two unions, ascending, so the first row's
//     three mutants fail it as well;
//   - a union bound only inside a LIST MEMBER of another. A member walk
//     stepping over a list leaves the inner encoder named by the outer
//     one's body and undeclared, and nothing else in either package
//     failed under it;
//   - a union bound inside a LIST beside a different one bound NULLABLE:
//     a mark withheld from a list's element fails this row and the two
//     other rows with a list in them, and one withheld from a nullable
//     parameter fails no other row;
//   - two lists of different unions, both `[]any`. A list bind site whose
//     element encoder is remembered per Go type text names the first
//     union's encoder at both sites, and only this row failed under it in
//     either package.
//
// Two bind sites that SWAP encoders leave both name sets as they were, so
// each site is first held to naming its own encoding's encoder. That
// fails every row binding two different encodings, here and in the test
// above.
//
// Every list here has NULLABLE elements, the only kind a schema can spell
// for a union. `any` is never starred, so unlike a record's list this one
// never sets forParam's nullable-element flag, and the record side's
// `&& !nullElem` mutant put on the union arm fails nothing anywhere. The
// assertion ahead of the rows is what that rests on: the NOT NULL-element
// list, which only the constructor can build, carries as the same text.
func TestEveryBoundUnionsEncoderIsDeclaredAndEveryDeclaredOneIsCalled(t *testing.T) {
	flag := graph.UnionOf([]graph.UnionMember{{Type: graph.TypeBool}, {Type: graph.TypeFloat64}})
	pick := graph.UnionOf([]graph.UnionMember{{Type: graph.TypeInt32}, {Type: graph.TypeString}})
	lone := graph.UnionOf([]graph.UnionMember{{Type: graph.TypeInt32, NotNull: true}})
	holder := graph.RecordOf([]graph.RecordField{{Name: "stamp", Type: pick, NotNull: true}})
	outer := graph.UnionOf([]graph.UnionMember{{Type: graph.ListOf(pick, false)}, {Type: graph.TypeBool}})
	nest := graph.RecordOf([]graph.RecordField{{Name: "held", Type: holder, NotNull: true}})
	either := graph.UnionOf([]graph.UnionMember{{Type: holder}, {Type: graph.TypeBool}})
	nullableElems, _ := age.TypeMap{}.Property(graph.ListOf(pick, false))
	notNullElems, _ := age.TypeMap{}.Property(graph.ListOf(pick, true))
	require.Equal(t, notNullElems, nullableElems,
		"a list of nullable unions no longer carries as its constructor-only NOT NULL twin does, so the star "+
			"is live for a union leaf and the rows' lists no longer stand for both")
	require.Less(t, flag, lone, "the rows below are named for an order these three no longer have")
	require.Less(t, lone, pick, "the rows below are named for an order these three no longer have")
	require.Less(t, outer, pick, "the other-order row is no longer the only row reaching two unions that descends")
	require.Less(t, either, pick, "the other-order row is no longer the only row reaching two unions that descends")

	for _, row := range []struct {
		name     string
		reads    []graph.PropertyType
		binds    []boundWidth
		encoders []graph.PropertyType
		decoders []graph.PropertyType
	}{
		{
			name: "two unions bound", binds: []boundWidth{{width: flag}, {width: pick}},
			encoders: []graph.PropertyType{flag, pick},
		},
		{
			name: "the same two in the other order", binds: []boundWidth{{width: pick}, {width: flag}},
			encoders: []graph.PropertyType{flag, pick},
		},
		{
			name: "a lone-member union between two others", binds: []boundWidth{{width: flag}, {width: lone}, {width: pick}},
			encoders: []graph.PropertyType{flag, lone, pick},
		},
		{
			name: "one union bound twice", binds: []boundWidth{{width: pick}, {width: pick}},
			encoders: []graph.PropertyType{pick},
		},
		{
			name: "one union read and bound", reads: []graph.PropertyType{pick}, binds: []boundWidth{{width: pick}},
			encoders: []graph.PropertyType{pick}, decoders: []graph.PropertyType{pick},
		},
		{
			name: "read only", reads: []graph.PropertyType{pick},
			decoders: []graph.PropertyType{pick},
		},
		{
			name: "bind only", binds: []boundWidth{{width: pick}},
			encoders: []graph.PropertyType{pick},
		},
		{
			name: "a union bound as a field of a record", binds: []boundWidth{{width: holder}},
			encoders: []graph.PropertyType{holder, pick},
		},
		{
			name: "a union bound two records deep", binds: []boundWidth{{width: nest}},
			encoders: []graph.PropertyType{nest, holder, pick},
		},
		{
			name: "a union bound under a record member of another", binds: []boundWidth{{width: either}},
			encoders: []graph.PropertyType{either, holder, pick},
		},
		{
			name: "a union bound in a list member of another", binds: []boundWidth{{width: outer}},
			encoders: []graph.PropertyType{outer, pick},
		},
		{
			name: "a list of one and a nullable other", binds: []boundWidth{{width: graph.ListOf(flag, false)}, {width: pick, nullable: true}},
			encoders: []graph.PropertyType{flag, pick},
		},
		{
			name: "two lists of different unions", binds: []boundWidth{{width: graph.ListOf(flag, false)}, {width: graph.ListOf(pick, false)}},
			encoders: []graph.PropertyType{flag, pick},
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			files := renderBoundBatch(t, row.reads, row.binds)
			requireEachBindSiteNamesItsOwnEncoder(t, files[1], row.binds)
			requireDeclaredIffCalled(t, files, row.encoders, row.decoders)
		})
	}
}

// TestEachListOfAnyPropertyDecodesThroughItsOwnElementDecoder holds that a
// list property whose element carries as `any` decodes through a wrapper
// bound to ITS OWN element decoder (bd gqlc-3s7q).
//
// Every list of a closed union is `[]any`, and so is LIST<ANY VALUE>. The
// wrappers were deduplicated and named on that text, so one entity holding
// two of them emitted ONE agtypeListOfAny bound to whichever width
// helpers.need met first, and every other property decoded through it: a
// STRING|INT32 list offered to a DATE|INT64 dispatcher, or a union list
// handed back undispatched through agtypeValue, or a LIST<ANY VALUE>
// refusing every element outside some union's member set. It compiled, and
// the losing union's decoder was declared with no caller.
//
// Two checks per row, because each misses what the other sees. The walk
// follows each property's call site down through the wrappers it names
// to the leaf decoder, which is what a SWAP of two wrappers fails and the
// name sets cannot see. requireDeclaredIffCalled is what an orphaned
// decodeUnion<h> fails. Both orders of each pair, because the first-wins
// dedupe was order-dependent and so is any mutant of it.
//
// Measured on origin/master 97fa7f34 before the fix: every row reaching
// two distinct leaves failed, and "one union read twice" passed. Two
// mutants of the fix, each measured: the union arm deleted from
// listHelperName fails the three rows of two unions — the ANY VALUE rows
// still pass, because the element's Nullable spelling keeps those two
// names apart — and the dedupe keyed back on the Go type text fails every
// row of two distinct leaves.
func TestEachListOfAnyPropertyDecodesThroughItsOwnElementDecoder(t *testing.T) {
	dates := graph.UnionOf([]graph.UnionMember{{Type: graph.TypeDate}, {Type: graph.TypeInt64}})
	tags := graph.UnionOf([]graph.UnionMember{{Type: graph.TypeString}, {Type: graph.TypeInt32}})
	listOf := func(elem graph.PropertyType) graph.PropertyType { return graph.ListOf(elem, false) }
	bag := listOf(graph.TypeAnyPropertyValue)

	for _, row := range []struct {
		name     string
		reads    []graph.PropertyType
		decoders []graph.PropertyType
	}{
		{name: "two unions", reads: []graph.PropertyType{listOf(dates), listOf(tags)}, decoders: []graph.PropertyType{dates, tags}},
		{name: "two unions, the other order", reads: []graph.PropertyType{listOf(tags), listOf(dates)}, decoders: []graph.PropertyType{dates, tags}},
		{name: "ANY VALUE then a union", reads: []graph.PropertyType{bag, listOf(dates)}, decoders: []graph.PropertyType{dates}},
		{name: "a union then ANY VALUE", reads: []graph.PropertyType{listOf(dates), bag}, decoders: []graph.PropertyType{dates}},
		{name: "one union read twice", reads: []graph.PropertyType{listOf(dates), listOf(dates)}, decoders: []graph.PropertyType{dates}},
		{
			name:     "two unions two lists deep",
			reads:    []graph.PropertyType{listOf(listOf(dates)), listOf(listOf(tags))},
			decoders: []graph.PropertyType{dates, tags},
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			files := renderBoundBatch(t, row.reads, nil)
			requireDeclaredIffCalled(t, files, nil, row.decoders)

			file, err := parser.ParseFile(token.NewFileSet(), "models.go", files[0], parser.SkipObjectResolution)
			require.NoError(t, err, "the emitted models.go does not parse:\n%s", files[0])
			funcs := map[string]*ast.FuncDecl{}
			for _, d := range file.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil {
					funcs[fn.Name.Name] = fn
				}
			}
			bound := propertyDecoders(t, funcs["decodeE"])

			for i, width := range row.reads {
				prop := "p" + strconv.Itoa(i)
				name, ok := bound[prop]
				require.True(t, ok, "decodeE reads no property %q", prop)
				for width.Kind() == graph.KindList {
					fn, ok := funcs[name]
					require.True(t, ok, "property %q decodes through %s, which models.go does not declare", prop, name)
					name = elementDecoder(t, fn, width.Elem())
					width = width.Elem()
				}
				want := "agtypeValue"
				if width.Kind() == graph.KindUnion {
					want = "decode" + codegen.UnionHelperSuffix(width)
				}
				require.Equal(t, want, name,
					"property %q is a list of %s and its wrappers bind %s at the leaf: it decodes through another "+
						"property's element decoder", prop, width, name)
			}
		})
	}
}

// TestANullUnionElementIsPassedThroughAheadOfTheMemberDispatch holds that
// a list whose elements are NULLABLE closed unions passes a null element
// through as nil in both directions, and that a list of NOT NULL ones does
// not (bd gqlc-3jhv).
//
// Every list of unions a schema can spell has nullable elements, since the
// closed-union alternatives take no NOT NULL. The union's own decoder and
// encoder refuse a null — rightly, at a NOT NULL position — and the list
// handed every element straight to them, so a legal [1, null] could be
// neither bound ("no member carries <nil>") nor read back ("\"null\" is no
// member's wire shape").
//
// The NOT NULL twin is constructor-only, and it is here because it is the
// half that says the nil arm is conditional rather than everywhere: a nil
// test put into the union's own decoder or encoder passes the nullable rows
// and fails these. The two share Go type text and a union, so this batch is
// also where their wrappers have to carry two names.
//
// Mutants, each measured: the wrapper's nil arm withheld fails the
// nullable decode row, the encoder's the nullable encode row, and so does
// either arm kept with its return replaced, or the decode arm's test
// negated (bd gqlc-5hey), all three of which these rows passed while
// nilArmBeforeDispatch read the condition alone; the NOT NULL
// clause dropped from nullableUnionElem, and the Nullable dropped from the
// wrapper's name, each fail the one-wrapper assertion ahead of the rows.
// Three dead arms of the right shape fail a nullable row too, all three of
// which these rows passed while the helper read neither operand nor
// position (bd gqlc-x7on): the decode arm testing the outer list's raw and
// not the element, the decode arm nested under `if len(elem) < 0`, and the
// encode arm comparing `any(&v)` with nil.
//
// What the arm DOES is executed elsewhere: the encode half against a nil
// DBTX by TestAGEBindsANullElementInAUnionListParameter, and the decode
// half only against a live AGE by TestAGERoundTripsANullElementInAUnionList,
// since nothing short of a server reaches an emitted list wrapper.
func TestANullUnionElementIsPassedThroughAheadOfTheMemberDispatch(t *testing.T) {
	pick := graph.UnionOf([]graph.UnionMember{{Type: graph.TypeString}, {Type: graph.TypeInt32}})
	nullable, notNull := graph.ListOf(pick, false), graph.ListOf(pick, true)

	files := renderBoundBatch(t, []graph.PropertyType{nullable, notNull}, []boundWidth{{width: nullable}, {width: notNull}})
	requireDeclaredIffCalled(t, files, []graph.PropertyType{pick}, []graph.PropertyType{pick})

	models, err := parser.ParseFile(token.NewFileSet(), "models.go", files[0], parser.SkipObjectResolution)
	require.NoError(t, err, "the emitted models.go does not parse:\n%s", files[0])
	funcs := map[string]*ast.FuncDecl{}
	for _, d := range models.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil {
			funcs[fn.Name.Name] = fn
		}
	}
	bound := propertyDecoders(t, funcs["decodeE"])
	require.NotEqual(t, bound["p0"], bound["p1"],
		"a list of nullable unions and a list of NOT NULL ones decode through one wrapper, so one of them "+
			"takes the other's answer to a null element")

	queries, err := parser.ParseFile(token.NewFileSet(), "queries.go", files[1], parser.SkipObjectResolution)
	require.NoError(t, err, "the emitted query file does not parse:\n%s", files[1])
	binds := bindSites(queries)

	for _, row := range []struct {
		name    string
		decoder *ast.FuncDecl
		bind    ast.Node
		nilArm  bool
	}{
		{name: "nullable elements, decode", decoder: funcs[bound["p0"]], nilArm: true},
		{name: "NOT NULL elements, decode", decoder: funcs[bound["p1"]], nilArm: false},
		{name: "nullable elements, encode", bind: binds["P0"], nilArm: true},
		{name: "NOT NULL elements, encode", bind: binds["P1"], nilArm: false},
	} {
		t.Run(row.name, func(t *testing.T) {
			site := row.bind
			if row.decoder != nil {
				site = row.decoder.Body
			}
			require.NotNil(t, site, "the batch has no such site")
			require.Equal(t, row.nilArm, nilArmBeforeDispatch(site),
				"the element's null test ahead of the union's member dispatch is %s, and wanted %s",
				presence(nilArmBeforeDispatch(site)), presence(row.nilArm))
		})
	}
}

// TestTheNullTestHelperIsDeclaredExactlyWhereSomethingCallsIt holds the
// nullUnionElem mark at unit level: agtypeIsNull declared means
// agtypeIsNull called, and the reverse, batch by batch (bd gqlc-5hey).
//
// It has two callers behind two marks: agtypeNullableElem, behind
// nullableElem, and the wrapper of a list of nullable unions, behind
// nullUnionElem. Unset, this mark failed only TestGoldenBuild
// (`undefined: agtypeIsNull`); set for every list, only the unused lint
// over the goldens. The rows here are about the second mark, and the
// nullable-integer row is there to say the first still declares it on
// its own.
//
// What each row holds, each measured as a mutant of the mark:
//
//   - the mark deleted fails every row reading a list of nullable unions;
//   - the mark set for every list fails the NOT NULL union list, the
//     LIST<ANY VALUE> and the NOT NULL integer list;
//   - the mark keyed on the element's Go text `any` and not on the width
//     fails the NOT NULL union list and the LIST<ANY VALUE>, both `[]any`;
//   - the mark written as an assignment, so the LAST list registered
//     decides, fails the union list read before a plain one;
//   - the mark taken only for the FIRST list registered fails the plain
//     list read before a union one, and the list of lists, whose outer
//     list registers first;
//   - the mark taken for a bound union list as well fails the bind-only
//     row: an encode-side nil arm compares with nil and calls nothing.
//
// The NOT NULL clause dropped from nullableUnionElem moves the caller and
// the mark together, so it is no mutant of the mark; it fails the NOT NULL
// row on its premise, and the test above on its one-wrapper assertion.
func TestTheNullTestHelperIsDeclaredExactlyWhereSomethingCallsIt(t *testing.T) {
	const helper = "agtypeIsNull"
	pick := graph.UnionOf([]graph.UnionMember{{Type: graph.TypeString}, {Type: graph.TypeInt32}})
	unions, notNullUnions := graph.ListOf(pick, false), graph.ListOf(pick, true)
	ints := graph.ListOf(graph.TypeInt32, true)
	holder := graph.RecordOf([]graph.RecordField{{Name: "tags", Type: unions, NotNull: true}})

	for _, row := range []struct {
		name  string
		reads []graph.PropertyType
		binds []boundWidth
		calls bool
	}{
		{name: "a list of nullable unions", reads: []graph.PropertyType{unions}, calls: true},
		{name: "a list of NOT NULL unions", reads: []graph.PropertyType{notNullUnions}},
		{name: "a list of ANY VALUE", reads: []graph.PropertyType{graph.TypeList}},
		{name: "a list of NOT NULL integers", reads: []graph.PropertyType{ints}},
		{name: "a list of nullable integers", reads: []graph.PropertyType{graph.ListOf(graph.TypeInt32, false)}, calls: true},
		{name: "a bare union", reads: []graph.PropertyType{pick}},
		{name: "a union list then a plain list", reads: []graph.PropertyType{unions, ints}, calls: true},
		{name: "a plain list then a union list", reads: []graph.PropertyType{ints, unions}, calls: true},
		{name: "a list of lists of nullable unions", reads: []graph.PropertyType{graph.ListOf(unions, true)}, calls: true},
		{name: "a list of nullable unions as a record field", reads: []graph.PropertyType{holder}, calls: true},
		{name: "a list of nullable unions bound only", binds: []boundWidth{{width: unions}}},
	} {
		t.Run(row.name, func(t *testing.T) {
			declared, called := helpersDeclaredAndCalledUnder(t, helper, renderBoundBatch(t, row.reads, row.binds))
			require.Equal(t, row.calls, slices.Contains(called, helper),
				"the row's own premise is off: the batch was expected to call %s %t", helper, row.calls)
			require.ElementsMatch(t, called, declared,
				"the batch calls %v and models.go declares %v. Declared with no caller compiles and only the "+
					"unused lint over the goldens would record it; called with no declaration does not compile",
				called, declared)
		})
	}
}

// bindSites answers each `paramN, err := …arg.PN…` statement of an emitted
// query file, by parameter field.
func bindSites(file *ast.File) map[string]ast.Node {
	out := map[string]ast.Node{}
	ast.Inspect(file, func(n ast.Node) bool {
		bind, ok := n.(*ast.AssignStmt)
		if !ok || len(bind.Rhs) != 1 {
			return true
		}
		ast.Inspect(bind.Rhs[0], func(m ast.Node) bool {
			if sel, ok := m.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == codegen.ParamArg {
					out[sel.Sel.Name] = bind
				}
			}
			return true
		})
		return true
	})
	return out
}

// nilArmBeforeDispatch reports whether a site has a closure whose FIRST
// statement is an if testing the closure's own parameter for null — an
// agtypeIsNull call on it or an `== nil` comparison of it — and whose
// block ends in `return nil, nil`, AHEAD of the first mention of a union's
// decoder or encoder. After the dispatch the test would come too late: the
// dispatch has already refused the null.
//
// The block is read as well as the condition because an arm that tests
// and then falls through reaches the dispatch with the null all the same.
// A `continue` would not do either, though it skips the dispatch: it drops
// the element, and the list is to hand the null back in its place. The
// condition is matched whole, so a negated or conjoined test is no arm;
// its operand must be the parameter, so a test of the outer list or of a
// value that is never nil is none either; and the if must open the body,
// so one nested under a guard that may not hold is none (bd gqlc-x7on).
func nilArmBeforeDispatch(site ast.Node) bool {
	armed, dispatched := false, false
	ast.Inspect(site, func(n ast.Node) bool {
		if dispatched || armed {
			return false
		}
		switch n := n.(type) {
		case *ast.Ident:
			if strings.HasPrefix(n.Name, "decodeUnion") || strings.HasPrefix(n.Name, "encodeUnion") {
				dispatched = true
			}
		case *ast.FuncLit:
			armed = opensWithNilArm(n)
		}
		return true
	})
	return armed
}

// opensWithNilArm reports whether a closure of one parameter opens with
// `if <null test of that parameter> { … return nil, nil }`.
func opensWithNilArm(fn *ast.FuncLit) bool {
	params := fn.Type.Params.List
	if len(params) != 1 || len(params[0].Names) != 1 || len(fn.Body.List) == 0 {
		return false
	}
	arm, ok := fn.Body.List[0].(*ast.IfStmt)
	return ok && arm.Init == nil && isNullTestOf(arm.Cond, params[0].Names[0].Name) && returnsNilNil(arm.Body)
}

// isNullTestOf reports whether an expression is, whole, `agtypeIsNull(x)`
// or `x == nil`, for x the named identifier.
func isNullTestOf(cond ast.Expr, x string) bool {
	is := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && id.Name == x
	}
	switch c := ast.Unparen(cond).(type) {
	case *ast.CallExpr:
		id, ok := c.Fun.(*ast.Ident)
		return ok && id.Name == "agtypeIsNull" && len(c.Args) == 1 && is(c.Args[0])
	case *ast.BinaryExpr:
		id, ok := c.Y.(*ast.Ident)
		return ok && c.Op == token.EQL && id.Name == "nil" && is(c.X)
	}
	return false
}

// returnsNilNil reports whether a block's last statement is a return of
// nothing but nils.
func returnsNilNil(body *ast.BlockStmt) bool {
	if len(body.List) == 0 {
		return false
	}
	ret, ok := body.List[len(body.List)-1].(*ast.ReturnStmt)
	if !ok || len(ret.Results) == 0 {
		return false
	}
	for _, r := range ret.Results {
		if id, ok := r.(*ast.Ident); !ok || id.Name != "nil" {
			return false
		}
	}
	return true
}

func presence(b bool) string {
	if b {
		return "present"
	}
	return "absent"
}

// propertyDecoders reads an entity decoder's property reads — both
// nullabilities' — and answers the decoder each names, by property key.
func propertyDecoders(t *testing.T, fn *ast.FuncDecl) map[string]string {
	t.Helper()
	require.NotNil(t, fn, "models.go declares no entity decoder")

	out := map[string]string{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 3 {
			return true
		}
		if callee, ok := call.Fun.(*ast.Ident); !ok || callee.Name != "agtypeProperty" && callee.Name != "agtypeNullableProperty" {
			return true
		}
		key, keyOK := call.Args[1].(*ast.BasicLit)
		decoder, decOK := call.Args[2].(*ast.Ident)
		require.True(t, keyOK && decOK, "a property read is not (props, \"key\", decoder)")
		unquoted, err := strconv.Unquote(key.Value)
		require.NoError(t, err)
		out[unquoted] = decoder.Name
		return true
	})
	return out
}

// elementDecoder answers the one element decoder a list wrapper's body
// names: the next wrapper in when elem is itself a list, the union's
// dispatcher or agtypeValue at the leaf. Exactly one, so a wrapper naming
// two candidates fails here rather than passing on whichever came first.
func elementDecoder(t *testing.T, wrapper *ast.FuncDecl, elem graph.PropertyType) string {
	t.Helper()

	var named []string
	ast.Inspect(wrapper.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		if elem.Kind() == graph.KindList && strings.HasPrefix(id.Name, "agtypeListOf") ||
			elem.Kind() != graph.KindList && (id.Name == "agtypeValue" || strings.HasPrefix(id.Name, "decodeUnion")) {
			named = append(named, id.Name)
		}
		return true
	})
	require.Len(t, named, 1, "%s names %v as its element decoder, and wants exactly one", wrapper.Name.Name, named)
	return named[0]
}

// requireEachBindSiteNamesItsOwnEncoder reads the query file's bind
// statements, `paramN, err := …arg.PN…`, and requires the one encoder each
// names to be the one derived from THAT parameter's width. The name sets
// requireDeclaredIffCalled compares cannot see two sites that swapped
// encoders, or both naming one while something else names the other.
//
// A batch of one parameter has no second site to confuse it with and
// spells its access bare, so it is left to the name sets.
func requireEachBindSiteNamesItsOwnEncoder(t *testing.T, queryFile []byte, binds []boundWidth) {
	t.Helper()
	if len(binds) < 2 {
		return
	}

	file, err := parser.ParseFile(token.NewFileSet(), "queries.go", queryFile, parser.SkipObjectResolution)
	require.NoError(t, err, "the emitted query file does not parse:\n%s", queryFile)

	named := map[string][]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		bind, ok := n.(*ast.AssignStmt)
		if !ok || len(bind.Rhs) != 1 {
			return true
		}
		var field string
		var encoders []string
		ast.Inspect(bind.Rhs[0], func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if x, ok := n.X.(*ast.Ident); ok && x.Name == codegen.ParamArg {
					field = n.Sel.Name
				}
			case *ast.Ident:
				if strings.HasPrefix(n.Name, "encodeRecord") || strings.HasPrefix(n.Name, "encodeUnion") {
					encoders = append(encoders, n.Name)
				}
			}
			return true
		})
		if field != "" {
			named[field] = encoders
		}
		return true
	})

	for i, b := range binds {
		leaf := b.width
		for leaf.Kind() == graph.KindList {
			leaf = leaf.Elem()
		}
		require.Equal(t, []string{"encode" + encodingSuffix(leaf)}, named["P"+strconv.Itoa(i)],
			"parameter %d is a %s and its bind site does not name that encoding's own encoder", i, b.width)
	}
}

// boundWidth is one bound parameter of a row of the two tests around it.
type boundWidth struct {
	width    graph.PropertyType
	nullable bool
}

// renderBoundBatch renders models.go and the query file for one entity
// reading the given widths and one query binding the given parameters,
// both in the order given. The helpers are marked the way generate marks
// them: the entities first, then the query's parameters.
func renderBoundBatch(t *testing.T, reads []graph.PropertyType, binds []boundWidth) [][]byte {
	t.Helper()

	var entities []age.WiredEntity
	if len(reads) > 0 {
		entities = entityOfWidths(t, reads)
	}
	params := make([]codegen.Param, len(binds))
	for i, b := range binds {
		goType, ok := age.TypeMap{}.Property(b.width)
		require.True(t, ok, "this backend no longer carries %s, so the row is stale", b.width)
		params[i] = codegen.Param{
			RawName: "p" + strconv.Itoa(i), Field: "P" + strconv.Itoa(i), GoType: goType, Width: b.width, Nullable: b.nullable,
		}
	}
	q := codegen.Query{
		NamedQuery:  codegen.NamedQuery{Name: "Q", SourceText: "MATCH (e:E) RETURN e.id", Cardinality: queryfile.CardinalityExec},
		MethodName:  "Q",
		Bare:        "q",
		ParamFields: params,
	}

	var h age.Helpers
	h.ForEntities(entities)
	age.HelpersForParams(&h, params)
	return [][]byte{age.RenderModels("models", entities, h), age.RenderCypherFile("models", []codegen.Query{q})}
}

// requireDeclaredIffCalled holds one rendered batch to the widths a row
// says it encodes and decodes, for the four per-encoding helper families
// at once: a record row is therefore also held to naming no union helper,
// and a union row to naming no record one it did not list.
//
// The premise is asserted first, so that no family passes on two empty
// lists it did not mean to be empty.
func requireDeclaredIffCalled(t *testing.T, files [][]byte, encoders, decoders []graph.PropertyType) {
	t.Helper()

	for _, family := range []struct {
		prefix string
		kind   graph.PropertyTypeKind
		widths []graph.PropertyType
	}{
		{"encodeRecord", graph.KindRecord, encoders},
		{"decodeRecord", graph.KindRecord, decoders},
		{"encodeUnion", graph.KindUnion, encoders},
		{"decodeUnion", graph.KindUnion, decoders},
	} {
		var want []string
		for _, w := range family.widths {
			if w.Kind() == family.kind {
				want = append(want, family.prefix[:len("encode")]+encodingSuffix(w))
			}
		}
		declared, called := helpersDeclaredAndCalledUnder(t, family.prefix, files)
		require.ElementsMatch(t, want, called,
			"these are not the %s helpers the batch calls. Either the row's own premise is off, or "+
				"one that calls another is itself undeclared and its call sites went with it: models.go declares %v",
			family.prefix, declared)
		require.ElementsMatch(t, called, declared,
			"the batch calls the %s helpers %v and models.go declares %v. Declared with no caller "+
				"compiles and only a golden would record it; called with no declaration, or declared "+
				"twice, does not compile",
			family.prefix, called, declared)
	}
}

// encodingSuffix is the helper suffix of a declared record or a closed
// union, whichever the width is.
func encodingSuffix(width graph.PropertyType) string {
	if width.Kind() == graph.KindRecord {
		return codegen.RecordHelperSuffix(width)
	}
	return codegen.UnionHelperSuffix(width)
}

// helpersDeclaredAndCalledUnder parses one emitted package and returns
// the top-level funcs it declares under a name prefix, REPEATS KEPT, and
// the distinct names under that prefix its func bodies spell.
func helpersDeclaredAndCalledUnder(t *testing.T, prefix string, files [][]byte) (declared, called []string) {
	t.Helper()

	seen := map[string]bool{}
	for _, src := range files {
		file, err := parser.ParseFile(token.NewFileSet(), "emitted.go", src, parser.SkipObjectResolution)
		require.NoError(t, err, "the emitted file does not parse:\n%s", src)

		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if fn.Recv == nil && strings.HasPrefix(fn.Name.Name, prefix) {
				declared = append(declared, fn.Name.Name)
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && strings.HasPrefix(id.Name, prefix) && !seen[id.Name] {
					seen[id.Name] = true
					called = append(called, id.Name)
				}
				return true
			})
		}
	}
	return declared, called
}

// TestEveryAdmittedListCarrierDerivesAGoIdentifier holds the property
// listHelperName rests on and nothing measured until bd gqlc-9xiz: the
// wrapper name derived for a list carrier the table ADMITS is a Go
// identifier.
//
// It is a property of the pair (type table, name derivation) rather than
// of either one, which is why neither side's own tests could see it. The
// table is entitled to answer any Go type text for a width — `map[string]
// any` is as legitimate a carrier as `string` — and listHelperName
// exports a leaf's first letter, which is an identifier only for a leaf
// that was one already. LIST<RECORD<ANY>> is where those two met:
// `agtypeListOfNullableMap[string]any` reached the emission, parsed as an
// index expression inside an argument list, and go/format refused a file
// the author never wrote. The author's only fault was declaring a
// LIST<RECORD> property.
//
// WHY A SWEEP AND NOT TWO ROWS for the two widths that failed. The two
// were found by a sweep one package up (internal/cli/backends), not by
// anyone predicting them, and what made them findable was that they were
// the first container forms of the first non-identifier carrier this
// table ever produced. A pair of pinned rows would hold the instance;
// this holds the class, so the next carrier with a bracket, a dot or a
// space in it fails HERE — naming the width and the name it derived —
// rather than in go/format against emitted bytes.
//
// The domain is built from internal/graph's own width vocabulary, so a
// width added upstream joins this sweep with no edit here, and a form the
// table declines drops out because the table said so rather than because
// this file listed it.
func TestEveryAdmittedListCarrierDerivesAGoIdentifier(t *testing.T) {
	forms := admittedListForms(t)
	require.NotEmpty(t, forms,
		"typeMap.Property admitted no list width at all, so this sweep ranged over nothing; the list arm "+
			"is refusing everything and every row below would pass vacuously")

	// The two widths bd gqlc-9xiz was filed for, asserted to be IN the
	// domain rather than only to pass it. A sweep whose domain quietly
	// stopped covering them would go green having dropped the rows it
	// exists for, which is how the hand-written list one package up went
	// stale (bd gqlc-tn96).
	anyRecord := graph.ListOf(graph.TypeAnyRecord, false)
	for _, want := range []graph.PropertyType{anyRecord, graph.ListOf(anyRecord, false)} {
		require.Containsf(t, formWidths(forms), want,
			"%s is the width whose carrier this sweep was written for, and the domain no longer reaches it", want)
	}

	for _, f := range forms {
		t.Run(string(f.width), func(t *testing.T) {
			name := age.ListHelperName(f.goType, f.width)
			require.Truef(t, token.IsIdentifier(name),
				"typeMap.Property admits %s as %q, and listHelperName derives the wrapper name %q from it, "+
					"which is not a Go identifier. The emission declares that wrapper and names it at every "+
					"call site, so the generated file does not parse and the author is handed a go/format "+
					"error against bytes they did not write. Either the derivation needs an arm for this "+
					"carrier (listHelperName), or the table must stop admitting the width",
				f.width, f.goType, name)
		})
	}
}

// admittedListForms is every list width this backend admits, over a
// domain built from graph's declared vocabulary, paired with the carrier
// the table answers for it.
//
// The forms are the ones an author can declare a property at: a list of
// each declared width, a list of a list of it, and a list of a record
// carrying it — plus the field-less RECORD, which has no field to inherit
// a refusal from. RECORD<ANY>, the other field-less form, is NOT appended
// here: it is a declared width, so it arrives with the vocabulary above,
// and appending it as well put it in the domain twice. Its presence is
// pinned fail-closed by the containment assertion in the caller, so a
// vocabulary that stopped carrying it reds there rather than shrinking
// this sweep in silence. Both element nullabilities, because the star is
// folded into the element text and so changes the leaf listHelperName
// reads.
//
// A form the table declines is skipped rather than recorded as passing:
// ok=false means no carrier was produced, so there is no name to derive
// and nothing to assert.
func admittedListForms(t *testing.T) []propertyRow {
	t.Helper()

	var elems []graph.PropertyType
	for _, width := range declaredPropertyTypes(t) {
		elems = append(elems,
			width,
			graph.ListOf(width, false),
			graph.ListOf(width, true),
			graph.RecordOf([]graph.RecordField{{Name: "f", Type: width, NotNull: true}}),
		)
	}
	elems = append(elems, graph.RecordOf(nil))

	var out []propertyRow
	for _, elem := range elems {
		for _, notNull := range []bool{false, true} {
			list := graph.ListOf(elem, notNull)
			text, ok := age.TypeMap{}.Property(list)
			if !ok {
				continue
			}
			out = append(out, propertyRow{goType: text, width: list})
		}
	}
	return out
}

// formWidths is the widths of a row set, for the containment assertions
// above.
func formWidths(rows []propertyRow) []graph.PropertyType {
	out := make([]graph.PropertyType, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.width)
	}
	return out
}
