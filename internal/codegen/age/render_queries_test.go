package age_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/codegen/age"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/queryfile"
)

// TestDollarTagClosesOnlyAtTheEnds pins the delimiter choice against the
// scan an SQL parser performs: having consumed the opening tag, it closes
// on the FIRST occurrence after it, so the property is that the first
// match in text+tag lands at len(text). Each row is a text whose final
// bytes interact with a candidate: an interior occurrence, a straddle
// across the text/tag boundary, a bare dollar that opens no delimiter,
// and a straddle on the escalated candidate so the second turn of the
// loop is exercised.
//
// First-match is not interchangeable with counting the delimiter in
// tag+text+tag, which is how this read until bd gqlc-vqx87.
// strings.Count is non-overlapping: for the straddling row under the tag
// $gqlc$, the two counted matches are the opening tag and the straddle
// across the text/tag boundary, the emission's own closing tag one byte
// later is never counted, and LastIndex still lands at the end. So both
// of the assertions this replaces passed on a delimiter closing five
// bytes early — the B1 failure gqlc-35yu.7 exists to prevent. The `want`
// column caught it and still does; what changed is that the assertions
// past `want` now state the property too, in the one spelling
// TestEmittedQueryTextIsTheBytesTheTagWasChosenOn already uses.
func TestDollarTagClosesOnlyAtTheEnds(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "no dollar", text: "MATCH (p:Person) RETURN p.name", want: "$gqlc$"},
		{name: "parameter reference", text: "MATCH (p:Person) WHERE p.id = $id RETURN p.name", want: "$gqlc$"},
		{name: "interior occurrence", text: "RETURN '$gqlc$'", want: "$gqlc1$"},
		{name: "straddling occurrence", text: "RETURN p.name\n// trailing $gqlc", want: "$gqlc1$"},
		{name: "trailing dollar", text: "SET p.name = $", want: "$gqlc$"},
		{name: "straddle on the escalated candidate", text: "RETURN '$gqlc$' // $gqlc1", want: "$gqlc2$"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tag := age.DollarTag(tt.text)
			require.Equal(t, tt.want, tag)

			require.Equal(t, len(tt.text), strings.Index(tt.text+tag, tag),
				"the scanner closes %q before the end", tt.text+tag)
		})
	}
}

// TestEmittedQueryTextIsTheBytesTheTagWasChosenOn closes the gap the test
// above structurally cannot see. That one hands dollarTag a string and judges
// the answer against the same string. But the delimiter is chosen at generate
// time on SourceText, while the SQL parser scans the VALUE of the raw string
// literal SourceText was emitted into — and those are not the same bytes
// whenever the text holds a carriage return, which such a literal discards
// (bd gqlc-7f9a). So this renders the file and reads BOTH sides back out of
// the emitted Go: the constant's value, and the tag the method actually
// passes to cypherStmt.
//
// Reading them through go/parser rather than by string surgery is what makes
// the fence honest — it is the decoding the compiler does, so it reports what
// a running program would send rather than the source bytes the emission
// wrote. Recomputing the tag here instead would judge the emission against
// this test's own second opinion, and could not see the emission handing
// dollarTag different bytes from the ones it emits.
func TestEmittedQueryTextIsTheBytesTheTagWasChosenOn(t *testing.T) {
	// Every text prepare admits — the backtick and the carriage return are
	// refused upstream (internal/codegen: ErrOutOfC6Scope), which is what makes
	// this invariant satisfiable at all. The rows are the shapes whose bytes a
	// raw literal or a delimiter search is most likely to disagree over: the
	// delimiter's own spelling, a straddle across the text/tag boundary, an
	// escalated candidate, a backslash, and both quote characters.
	for _, text := range []string{
		"MATCH (p:Person) RETURN p.name",
		"MATCH (p:Person) WHERE p.id = $id RETURN p.name",
		"RETURN '$gqlc$'",
		"RETURN p.name\n// trailing $gqlc",
		"RETURN '$gqlc$' // $gqlc1",
		`RETURN 'a\nb' AS x`,
		"RETURN \"double\" AS x\n\tRETURN 'single' AS y",
	} {
		t.Run(text, func(t *testing.T) {
			p := codegen.Query{
				NamedQuery: codegen.NamedQuery{
					Name:        "Q",
					SourceText:  text,
					Cardinality: queryfile.CardinalityExec,
				},
				MethodName: "Q",
				Bare:       "q",
			}
			rendered := age.RenderCypherFile("p", []codegen.Query{p})

			emitted := constValue(t, rendered, codegen.QueryTextConst(p))
			require.Equal(t, text, emitted,
				"the emitted constant's value is not the text the emission was given")

			// Judged with the delimiter appended, and on the FIRST match,
			// because that is what an SQL scanner does: it closes on the
			// earliest occurrence after the opening tag. Counting matches
			// instead would miss a straddle — strings.Count is
			// non-overlapping, so a text ending $gqlc under the tag $gqlc$
			// composes a body whose two counted matches are the opening tag
			// and the straddle, with the emission's own closing tag never
			// counted and LastIndex still landing at the end.
			tag := emittedDollarTag(t, rendered)
			require.Equal(t, len(emitted), strings.Index(emitted+tag, tag),
				"the scanner closes %q before the end of the EMITTED text", emitted+tag)
		})
	}
}

// emittedDollarTag returns the delimiter the rendered method hands cypherStmt
// — the bytes the SQL parser will be told to close on, as opposed to whatever
// dollarTag would answer if asked again here.
func emittedDollarTag(t *testing.T, src []byte) string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "rendered.go", src, 0)
	require.NoError(t, err, "the emission is not parseable Go:\n%s", src)
	var tags []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "cypherStmt" {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		require.True(t, ok, "cypherStmt's delimiter argument is not a literal")
		val, err := strconv.Unquote(lit.Value)
		require.NoError(t, err)
		tags = append(tags, val)
		return true
	})
	require.Len(t, tags, 1, "the emission should compose exactly one statement:\n%s", src)
	return tags[0]
}

// constValue compiles-by-parsing one rendered file and returns the value of
// the named string constant.
func constValue(t *testing.T, src []byte, name string) string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "rendered.go", src, 0)
	require.NoError(t, err, "the emission is not parseable Go:\n%s", src)
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			require.True(t, ok, "a const spec is not a value spec")
			if vs.Names[0].Name != name {
				continue
			}
			lit, ok := vs.Values[0].(*ast.BasicLit)
			require.True(t, ok, "const %s is not a literal", name)
			val, err := strconv.Unquote(lit.Value)
			require.NoError(t, err)
			return val
		}
	}
	t.Fatalf("the emission declares no const %s:\n%s", name, src)
	return ""
}

// TestDecodeFuncNamesTheHelperForEveryServedCarrier pins the arm-to-helper
// mapping. It is the unit-level half only: what proves the emission is
// unchanged is the golden corpus, which renders these carriers into
// models.go and the per-source query files.
//
// string is a row because it moved out of the default arm, which is now
// the refusal: of the carriers the type table produces it was the one
// this switch named by falling through rather than by matching.
//
// A width narrower than its carrier names the checked narrowing rather
// than the carrier's own helper, which is what makes a stored value the
// width cannot hold fail the read instead of wrapping (ADR 0037). Both
// sides of that split are rows here: int64 and float64 are the widths
// that ARE their carrier and still name the plain helper, so a change
// that routed everything through the narrowing would go red too.
// Every row but the record ones leaves width empty, and that is an
// assertion rather than a convenience: those arms key on the text alone,
// so a switch that began consulting the width for them would answer
// these rows differently.
func TestDecodeFuncNamesTheHelperForEveryServedCarrier(t *testing.T) {
	rec := graph.RecordOf([]graph.RecordField{{Name: "zip", Type: graph.TypeInt32, NotNull: true}})
	recText, ok := age.TypeMap{}.Property(rec)
	require.True(t, ok, "this backend carries %s", rec)
	recSuffix := codegen.RecordHelperSuffix(rec)

	tests := []struct {
		name   string
		goType string
		width  graph.PropertyType
		want   string
	}{
		{name: "a declared record", goType: recText, width: rec, want: "decode" + recSuffix},
		{
			name: "a list of declared records", goType: "[]" + recText, width: graph.ListOf(rec, true),
			want: "agtypeListOf" + recSuffix,
		},
		{name: "RECORD<ANY>", goType: "map[string]any", width: graph.TypeAnyRecord, want: "agtypeMap"},
		{goType: "bool", want: "agtypeBool"},
		{goType: "string", want: "agtypeString"},
		{goType: "int64", want: "agtypeInt64"},
		{goType: "int8", want: "agtypeIntAs[int8]"},
		{goType: "uint32", want: "agtypeIntAs[uint32]"},
		{goType: "uint64", want: "agtypeIntAs[uint64]"},
		{goType: "float64", want: "agtypeFloat64"},
		{goType: "float32", want: "agtypeFloat32"},
		{goType: age.GoInstant, want: "agtypeInstant"},
		{goType: "any", want: "agtypeValue"},
		{goType: "map[string]any", want: "agtypeMap"},
		{goType: "[]string", want: "agtypeListOfString"},
	}
	for _, tt := range tests {
		name := tt.name
		if name == "" {
			name = tt.goType
		}
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tt.want, decodeFuncOf(t, tt.goType, tt.width))
		})
	}
}

// TestDecodeFuncRefusesACarrierItWasNotTaught pins what a carrier with no
// arm produces. The rows spell the message out rather than compute it, so
// a change to the wording is a change to this file.
//
// The Go type and the carrier are named separately because agtypeCarrier
// can rewrite one into the other. It does not rewrite any of these rows —
// its rewrites are the fixed numeric-width list, and every target of one
// has an arm — so the two slots hold the same text here and the rows do
// not tell them apart. What tells them apart is the format string.
//
// The last two rows are the record arm's two halves falsified one at a
// time, and they are refusals rather than answers because a helper name
// derived from half a record would name a declaration no emission
// writes. A struct carrier with no width has no digest to name; a record
// width beside a carrier that is not its struct is a caller holding two
// unrelated things. Both reach the panic and say which text they could
// not place — the same failure a carrier the table gained without an arm
// gets, which is the point: there is one refusal here, not a special one
// for records.
func TestDecodeFuncRefusesACarrierItWasNotTaught(t *testing.T) {
	rec := graph.RecordOf([]graph.RecordField{{Name: "zip", Type: graph.TypeInt32, NotNull: true}})
	recText, ok := age.TypeMap{}.Property(rec)
	require.True(t, ok, "this backend carries %s", rec)

	tests := []struct {
		name   string
		goType string
		width  graph.PropertyType
		want   string
	}{
		{
			name:   "a record carrier with no width",
			goType: recText,
			want: `age codegen bug: Go type ` + strconv.Quote(recText) +
				` carries as ` + strconv.Quote(recText) + `, which decodeFunc has no arm for`,
		},
		{
			name:   "a record width beside a carrier that is not its struct",
			goType: "decimal.Decimal",
			width:  rec,
			want:   `age codegen bug: Go type "decimal.Decimal" carries as "decimal.Decimal", which decodeFunc has no arm for`,
		},
		{
			goType: "decimal.Decimal",
			want:   `age codegen bug: Go type "decimal.Decimal" carries as "decimal.Decimal", which decodeFunc has no arm for`,
		},
		{
			goType: "byte",
			want:   `age codegen bug: Go type "byte" carries as "byte", which decodeFunc has no arm for`,
		},
		{
			goType: "complex128",
			want:   `age codegen bug: Go type "complex128" carries as "complex128", which decodeFunc has no arm for`,
		},
	}
	for _, tt := range tests {
		name := tt.name
		if name == "" {
			name = tt.goType
		}
		t.Run(name, func(t *testing.T) {
			// The value is a CodegenBug and not a string, and the
			// conversion here is the assertion: generate recovers by
			// TYPE, so a panic raised as a bare string would cross
			// that seam and take the process. PanicsWithValue
			// compares with ObjectsAreEqual, which is type-strict.
			require.PanicsWithValue(t, age.CodegenBug(tt.want), func() { age.DecodeFunc(tt.goType, tt.width) })
		})
	}

	// A slice takes its wrapper's name from the text alone, so the slice
	// arm asks nothing about the element and refuses nothing. The element's
	// refusal is one level in: writeListHelper writes the wrapper with the
	// ELEMENT's decoder, so "[]byte" is named here and refused there. That
	// second half is not asserted in this test, because asserting it here
	// would only re-run the "byte" row above — writeListHelper's routing of
	// the element is held by TestEmittedHelpersDecodeTheAgtypeCorpus and
	// TestListExpressionColumnDecodesThroughTheSliceWrapper, both of which
	// go red when the wrapper is written with the slice type instead.
	t.Run("a slice names a wrapper without asking about its element", func(t *testing.T) {
		require.NotPanics(t, func() { age.DecodeFunc("[]byte", "") })
	})
}

// TestDecodeFuncHasAnArmForEveryCarrierTheTypeTableProduces is the closure
// pin: it reads the Go type texts the backend's type table names as
// returned string literals, in every .go file of this package, and
// requires decodeFunc to have an arm for the carrier of each. A return
// the walk cannot read that way is refused at its position rather than
// passed over, so a row spelled through a constant goes red as well —
// at the refusal rather than at a subtest of its own.
//
// decodeFunc is downstream of admission — a Go type reaches it only
// because the table produced it — so this is the seam where a carrier the
// table gains without an arm here becomes visible. Without it the refusal
// fires only once some fixture happens to project the new width, and a
// table entry with no fixture behind it lands silently.
//
// What this adds over its neighbours is the Scalar half. On the Property
// half it is the WEAKER of two: TestTheDecodeAndTheGateReadTheSameSidecarKeys
// already sweeps declaredPropertyTypes through typeMap.Property into
// writeEntityFieldDecode, and so reaches decodeFunc for every declared
// property width keyed on the graph type constants rather than on what
// types.go returns. Nothing else reaches decodeFunc through typeMap.Scalar
// or typeMap.Temporal: TestTypeMapScalar (types_test.go) does read that
// method, but reads its arms against expected texts, so a width Scalar
// gains without an arm here is a row that file grows rather than a
// failure it raises.
//
// The counts below are per method rather than over the map, because one
// assertion over three sources fires only when all three fall silent: a
// walk that dropped Scalar and Temporal would still hand back a
// non-empty map with 17 rows in it. A count pins the SIZE of the sweep
// and nothing about its membership; membership is what the subtests
// pin, one per Go type text.
//
// Temporal's zero is an assertion about this backend, not a category
// that happens to be empty, and it is narrower than it reads. It ranges
// over temporal EXPRESSION kinds — the `date()` and `duration()`
// constructors — every arm of which answers ok=false, so Prepare refuses
// such a column with ErrUnrepresentableTemporal and none reaches
// decodeFunc. Temporal PROPERTY widths are a separate question answered
// by Property, and three of them do reach decodeFunc: DATE, LOCAL TIME
// and DURATION ride the neutral carriers. The number is pinned so that a
// constructor gaining a carrier cannot pass through here silently: it
// fails that line, and a carrier with no arm fails at its subtest first.
//
// The counts come after the subtests deliberately. require aborts the
// test at the first failure, so a count read ahead of the loop would
// answer a table that grew an unserved carrier with "the size changed"
// and never reach the row that says which carrier has no arm. Read after,
// both are reported and the row is read first. The method set is read
// ahead of the loop instead, because it says what the sweep ranged over
// at all.
func TestDecodeFuncHasAnArmForEveryCarrierTheTypeTableProduces(t *testing.T) {
	byMethod := typeTableGoTypes(t)

	require.Equal(t, []string{"Property", "Scalar", "Temporal"}, slices.Sorted(maps.Keys(byMethod)),
		"these are the typeMap methods the walk read out of the package's .go files; an empty set means "+
			"it read none and the sweep ranged over nothing, and a longer one means the table grew a "+
			"method the counts below have not been read against")

	for _, method := range slices.Sorted(maps.Keys(byMethod)) {
		for _, goType := range byMethod[method] {
			t.Run(method+"/"+goType, func(t *testing.T) {
				requireCarrierHasAnArm(t, goType)
			})
		}
	}

	// The element position, which the walk above cannot see: the star the
	// KindList arm folds into its element text is applied to a value, so
	// every starred carrier this backend emits reaches the AST as `"[]" +
	// elem` and enters the census as nothing. Swept under its own key
	// because these texts are ASKED FOR and the ones above are READ, and a
	// reader who trusts the wrong one of those is owed the difference.
	elements := listElementTexts(t)
	for _, goType := range elements {
		t.Run("Property/element/"+goType, func(t *testing.T) {
			requireCarrierHasAnArm(t, goType)
		})
	}

	// 21 until RECORD<ANY> began to carry. It is the twenty-second, and
	// it is a literal rather than a member of the record FAMILY: a record
	// whose fields are undeclared has no struct to build, so that arm
	// returns map[string]any outright and the census can hold it. UUID is
	// the twenty-third, a row in propertyCarriers like the temporal ones
	// (ADR 0047, bd gqlc-ytf9).
	require.Len(t, byMethod["Property"], 23, "typeMap.Property named %v", byMethod["Property"])
	require.Len(t, byMethod["Scalar"], 6, "typeMap.Scalar named %v", byMethod["Scalar"])
	require.Empty(t, byMethod["Temporal"], "typeMap.Temporal named %v, so this backend now carries a temporal "+
		"width: read it against decodeFunc before moving this number", byMethod["Temporal"])

	// The KindList arm's two exclusions, read back off the census the arm
	// itself produced. They are what the hardcoded count used to stand in
	// for, and they are strictly more than it said: a count fires on any
	// movement and names none of it, while each of these names the arm
	// clause it is about.
	//
	// assert rather than require on the zoned pair: a require aborts, and
	// the one mutation that reaches them — dropping carriesZone from the
	// arm — admits BOTH, so the first would be the only one ever
	// witnessed.
	for _, zoned := range []string{age.GoInstant, age.GoTime} {
		assert.NotContains(t, elements, "*"+zoned,
			"typeMap.Property refuses a list whose element carries a zone, so the table produces no such element text")
	}
	// The `any` carve-out, which the copied filter this census replaced
	// could not ask about at all: it excluded `any` outright, so a table
	// that started starring it would have moved nothing here. Both halves
	// are needed — Contains alone passes a table emitting `any` AND
	// `*any`, NotContains alone passes one emitting neither.
	assert.Contains(t, elements, "any",
		"LIST<ANY> is admitted and `any` already carries null as nil, so the element text is the UNSTARRED one")
	assert.NotContains(t, elements, "*any",
		"the KindList arm exempts `any` from the element star, so no schema reaches a `*any` element")
	require.NotEmpty(t, elements,
		"the type table admitted no width at a list-element position, so the loop above ranged over nothing")
}

// requireCarrierHasAnArm requires decodeFunc to name a helper for one Go
// type text and, where that text is a slice, for the element it decodes
// through at every depth.
//
// The width is empty at every call, which is what makes this the census
// it claims to be: the texts come from the table with no value beside
// them, and a text that needed a width to be placed would be one this
// sweep cannot vouch for. No such text reaches here — the record arm,
// the one arm keyed on a width, contributes no text at all (see
// returnedGoType).
//
// The two prefixes alternate rather than nest one inside the other, so the
// peel takes them in either order and as many times as they appear:
// `[]*[]*string` is the carrier this table produces for LIST<LIST<STRING>>,
// and reaching its `string` means stripping `[]`, `*`, `[]`, `*`. That is
// the mirror of decodeFunc, which peels a slice down to its element and a
// pointer down to its pointee; a sweep that peels one and not the other is
// asking about a different function.
//
// MEASURED, because the star half is easy to over-credit and this test's
// own subject is a guard that vouched for nothing. Two rows, both with
// decodeFunc's `*` arm deleted: with the star strip reverted but
// starredElementTexts kept, the package is RED at 19 subtests; with the
// strip reverted and the census also removed, it is GREEN. So the census is
// the killer and the strip kills nothing today.
// Every text the strip reaches is already a bare row of the same census —
// `*[]any` peels to `[]any` peels to `any`, all three swept — so it is
// forward-defence for a literal carrier of the form `[]*X` entering the
// table, written as the honest mirror of decodeFunc rather than claimed as
// a guard with a victim.
func requireCarrierHasAnArm(t *testing.T, goType string) {
	t.Helper()
	for {
		decodeFuncOf(t, goType, "",
			"the type table names Go type %q, which decodeFunc has no arm for the carrier of", goType)
		if elem, ok := strings.CutPrefix(goType, "[]"); ok {
			goType = elem
			continue
		}
		if elem, ok := strings.CutPrefix(goType, "*"); ok {
			goType = elem
			continue
		}
		return
	}
}

// listElementTexts is every Go type text the type table produces at a
// list-ELEMENT position, asked of the table one declared width at a time.
//
// It has to be asked for rather than read, and that is the whole reason
// this function exists. The star is applied at RUN TIME inside the
// KindList arm — `if !pt.ElemNotNull() && elemTy != "any" { elemTy = "*" +
// elemTy }` — and the arm still returns the single `"[]" + elem` shape the
// AST walk accepts, so the walk sees a composition over a VALUE and
// contributes nothing. Every starred carrier the backend emits is
// therefore invisible to typeTableGoTypes, by construction and not by an
// oversight the walk could be widened to fix without resolving types.
//
// NOTHING IS COPIED HERE, which is what bd gqlc-uafp bought and is the
// only reason to prefer this to the census it replaced. The predecessor
// re-applied the KindList arm's two exclusions — carriesZone, then the
// `any` carve-out — to the literal texts the walk read, so the SHAPE of
// the arm's filter lived in the test as well as in production and the
// only thing holding the two together was a hardcoded count. Here the
// widths go in and the element texts come out: carriesZone is applied by
// the arm, because a zoned element makes it answer ok=false and the width
// drops out below; the carve-out is applied by the arm, because `any`
// leaves it unstarred. A change to either is a change to this census, and
// the assertions at the call site name which one moved.
//
// ElemNotNull is false at every call, so every width that survives comes
// back through the star clause. That is the position the census is about:
// a NOT NULL element is the bare text the AST walk already reads, and
// sweeping it here would report the same rows twice.
//
// The domain is declaredPropertyTypes — internal/graph's own width
// vocabulary, derived from the declaration — so a width the vocabulary
// gains reaches this census with no edit here, and one the table refuses
// as a list element is absent because the table said so.
func listElementTexts(t *testing.T) []string {
	t.Helper()

	seen := make(map[string]struct{})
	for _, width := range declaredPropertyTypes(t) {
		text, ok := age.TypeMap{}.Property(graph.ListOf(width, false))
		if !ok {
			continue
		}
		elem, isList := strings.CutPrefix(text, "[]")
		require.True(t, isList,
			"typeMap.Property answered %q for LIST<%s>, which is not the `\"[]\" + elem` shape the list arm returns, "+
				"so the element text cannot be read off it", text, width)
		seen[elem] = struct{}{}
	}
	return slices.Sorted(maps.Keys(seen))
}

// decodeFuncOf names the helper decodeFunc answers for one Go type, and is
// how every test in this package asks. decodeFunc refuses a carrier it was
// not taught by panicking, and a panic is not confined to the subtest that
// raised it: the testing package marks that subtest failed and then takes
// the whole binary down with it, so every pin after it in the package never
// runs at all.
//
// The pin that is silenced that way is the one that would have localised
// the regression. Deleting decodeFunc's `map[string]any` arm and running
// the package used to die in TestDecodeFuncNamesTheHelperForEveryServedCarrier,
// and deleting the `any` arm in TestNarrowingWidthsAgreesWithTheTypeTable —
// in both cases before TestDecodeFuncHasAnArmForEveryCarrierTheTypeTableProduces,
// whose whole job is to name WHICH carrier lost its arm, had run. Worse than
// the missing name: a SECOND regression introduced by the same change is
// invisible until the first is fixed, because no other pin in the package
// reports at all (bd gqlc-adgrp).
//
// So the panic is recovered here rather than removed. It is load-bearing
// where it fires in earnest — a carrier reaching the emission with no arm
// must not produce a package that compiles and reads the wrong Go type at
// run time — and TestDecodeFuncRefusesACarrierItWasNotTaught pins it,
// deliberately calling decodeFunc bare through require.PanicsWithValue.
//
// The default message says only what this helper observes. Where the CALLER
// knows how the Go type reached it — requireCarrierHasAnArm swept it out of
// the type table, while the rows of
// TestDecodeFuncNamesTheHelperForEveryServedCarrier are written out by hand
// — that provenance is the diagnosis, since it tells a reader whether an arm
// was deleted or a table row was added. So it is passed in rather than
// asserted here, where it would be true of one caller and false of another.
//
// width is separate from goType because a declared record and RECORD<ANY>
// share the carrier text map[string]any; the width is the only thing that
// tells them apart. Callers sweeping string LITERALS out of the type table
// pass the zero width, which is right for them — no record carrier is
// among those literals.
func decodeFuncOf(t *testing.T, goType string, width graph.PropertyType, msgAndArgs ...any) string {
	t.Helper()
	if len(msgAndArgs) == 0 {
		msgAndArgs = []any{"decodeFunc has no arm for the carrier of Go type %q", goType}
	}
	var helper string
	require.NotPanics(t, func() { helper = age.DecodeFunc(goType, width) }, msgAndArgs...)
	return helper
}

// typeTableGoTypes is every Go type text the type table names as a
// returned string literal or as a value of propertyCarriers, keyed by the
// typeMap method that names it — the map's values are Property's, since
// Property is the one method that indexes it. A method that names none is
// keyed to an empty entry, so the caller can tell a method that produces
// no Go type from one the walk did not reach.
//
// Read out of the AST rather than listed here: a list would be a copy of
// the table, and a copy goes stale in the case this sweep exists for.
// Reading the AST also means a commented-out arm contributes nothing,
// which a scan of the source bytes could not tell.
//
// The walk parses every .go file the package directory holds, not
// types.go alone. Naming one file was a hole of the shape this sweep
// exists against: a typeMap method declared in a sibling file entered no
// key at all, so the method-set pin still read the same three names and
// the Go types that method returned were swept by nothing. Measured
// before the widening — a second file returning a carrier decodeFunc
// panics on, spelled as a plain literal, left the package green. A file
// the walk never opens is skipped, and a skip is what this walk exists
// to refuse.
//
// _test.go files are read too, deliberately: dropping a class of file
// reopens that hole in a smaller place, and a method on typeMap is the
// table wherever in the package it is declared. What the walk leaves out
// is what is not a .go file of this directory: every entry that is a
// directory is skipped, unconditionally and by shape rather than by name.
// testdata/ carries no exclusion of its own — it is simply the only
// subdirectory there is.
//
// Which is worth saying, because this comment used to call that tree the
// generator's OUTPUT and it is not: it holds four .gql generator INPUTS
// and corpus_test.go.txt, a hand-written driver, while the generator's
// actual output goes to a t.TempDir(). What puts it out of this table's
// reach is neither of those but the go tool's own rule — a directory named
// testdata is ignored whole, so nothing under it is in package age and
// nothing under it can declare a method on typeMap. Measured rather than
// recited: a testdata/*.go declaring `package age`, a duplicate typeMap
// and a line of invalid Go leaves `go build` on this package green and
// never enters `go list`'s GoFiles. That is a guarantee and not a count,
// which is why nothing here asserts that testdata/ holds no .go file: it
// holds none today, and one appearing would still not be a hole
// (bd gqlc-ww8u).
//
// Selection is by directory listing and not by build list, so a .go file
// the go tool itself skips — a build tag, a leading underscore — is read
// here and must parse. That is a claim about files IN this directory and
// it does not reach downwards; it is the reason the directory skip has to
// be unconditional rather than a judgement about any one subtree, since a
// listing-driven walk that descended would read a testdata file the go
// tool never compiles.
//
// "As a returned string literal" is the whole of what this reads, and it
// is why the walk REFUSES a return it cannot read rather than passing
// over it. A Go type text returned through a constant, a variable or a
// call is one this cannot see, and a sweep that skipped such a row would
// go green because it was looking at nothing — which is the defect this
// sweep exists against, one level up. So a return in a typeMap method is
// one of the two shapes below or it fails the test at its position.
//
// The two shapes: a string literal, which names a Go type and is
// collected — the refusing arms' empty literal names none and is dropped
// — and `"[]" + elem`, the list arm's composed text, which is accepted
// and contributes nothing of its own. decodeFunc peels a slice down to
// its element, and the element widths that arm composes with are the
// literals of the scalar arms beside it.
//
// That second shape is where the walk's blind spot is, and it is
// narrower than the whole shape. Where the right-hand side is itself a
// string literal the tree names the type outright, so `"[]" +
// "decimal.Decimal"` is read and swept like any other literal; it used
// to be dropped, which made a carrier spelled that way compile,
// preserve the arm count, and reach no subtest (bd gqlc-geny).
//
// What the AST cannot close is an RHS naming a VALUE: `"[]" + elemTy`
// and `"[]" + goDecimal` are the same tree, so what that value holds is
// invisible without type resolution. Today it holds Property's own
// recursive answer, which is a literal of an arm beside it (types.go,
// the KindList branch). A list arm composed with some other value would
// be accepted here and swept by nothing.
func typeTableGoTypes(t *testing.T) map[string][]string {
	t.Helper()

	// A go test runs in the directory of the package under test, which is
	// the directory the table lives in.
	entries, err := os.ReadDir(".")
	require.NoError(t, err, "the package directory does not read, so the walk has no files to range over")

	fset := token.NewFileSet()
	byMethod := map[string][]string{}
	read := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		read++
		file, err := parser.ParseFile(fset, entry.Name(), nil, parser.SkipObjectResolution)
		require.NoError(t, err, "%s does not parse", entry.Name())
		collectTypeMapGoTypes(t, fset, file, byMethod)
		collectPropertyCarrierValues(t, fset, file, byMethod)
	}
	require.NotZero(t, read, "the package directory held no .go file, so the walk ranged over nothing")

	return byMethod
}

// collectTypeMapGoTypes adds one file's typeMap methods to byMethod. A
// method is keyed the moment it is found, before any of its returns are
// read, so a method that names no Go type is told apart from one the
// walk did not reach.
func collectTypeMapGoTypes(t *testing.T, fset *token.FileSet, file *ast.File, byMethod map[string][]string) {
	t.Helper()

	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil || !isTypeMapMethod(fn) {
			continue
		}
		if !namesAGoType(t, fset, fn) {
			continue
		}
		if _, dup := byMethod[fn.Name.Name]; !dup {
			byMethod[fn.Name.Name] = nil
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			// A return inside a nested function literal is that
			// literal's, not the method's, so the walk does not descend
			// into one. The record arm is why there is a literal to
			// descend into at all: it passes the field carrier as a
			// closure, and that closure returns `text` — a VALUE, which
			// the reader below refuses. Refusing it there would be
			// refusing a return the method never makes.
			//
			// This narrows what is read and so it is worth saying what
			// it cannot hide. A carrier method's OWN returns are still
			// every one of them, because a method returns from its own
			// body; a closure cannot return on its behalf. What a
			// closure could do is compute a text the method then returns
			// — and that return is in the body, is a VALUE, and is
			// refused there.
			if _, isLit := n.(*ast.FuncLit); isLit {
				return false
			}
			ret, ok := n.(*ast.ReturnStmt)
			if !ok {
				return true
			}
			text, names := returnedGoType(t, fset, fn.Name.Name, ret)
			if !names || slices.Contains(byMethod[fn.Name.Name], text) {
				return true
			}
			byMethod[fn.Name.Name] = append(byMethod[fn.Name.Name], text)
			return true
		})
	}
}

// collectPropertyCarrierValues adds the string values of the package-level
// propertyCarriers map literal to byMethod under Property, which is the
// method that indexes it. Read the way returnedGoType reads a literal
// return: a value that is not a string literal is refused at its position,
// since a carrier spelled through a constant or a call is one this census
// cannot see, and the empty text of a refused row names no Go type.
//
// Attributed to Property by name rather than by tracing the index
// expression back, because the walk parses files and resolves nothing; the
// admission in returnedGoType is the other half of that same assumption,
// so a second method that began indexing the table would be admitted there
// and credited here to a method it is not — which the method-set pin at
// the call site cannot see. That is the one hole this shape opens, and it
// is named here rather than closed because closing it needs types.
func collectPropertyCarrierValues(t *testing.T, fset *token.FileSet, file *ast.File, byMethod map[string][]string) {
	t.Helper()

	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, isValue := spec.(*ast.ValueSpec)
			if !isValue || len(vs.Names) != 1 || vs.Names[0].Name != propertyTable || len(vs.Values) != 1 {
				continue
			}
			lit, isLit := vs.Values[0].(*ast.CompositeLit)
			require.True(t, isLit, "%s is not initialised with a composite literal at %s, so its rows cannot be read",
				propertyTable, fset.Position(vs.Pos()))
			if _, dup := byMethod["Property"]; !dup {
				byMethod["Property"] = nil
			}
			for _, elt := range lit.Elts {
				kv, isKV := elt.(*ast.KeyValueExpr)
				require.True(t, isKV, "%s holds an element that is not key: value at %s", propertyTable, fset.Position(elt.Pos()))
				value, isBasic := kv.Value.(*ast.BasicLit)
				require.True(t, isBasic && value.Kind == token.STRING,
					"this walk cannot read the row at %s: %s holds %s, and this reads a string literal and "+
						"nothing else — a Go type named any other way is invisible here, so the walk refuses "+
						"rather than skip it", fset.Position(kv.Pos()), propertyTable, types.ExprString(kv.Value))
				text, err := strconv.Unquote(value.Value)
				require.NoError(t, err, "%s holds a string literal that does not unquote: %s", propertyTable, value.Value)
				if text == "" || slices.Contains(byMethod["Property"], text) {
					continue
				}
				byMethod["Property"] = append(byMethod["Property"], text)
			}
		}
	}
}

// propertyTable is the package-level map literal typeMap.Property indexes
// for its per-width rows, by the name the walks above read it under.
const propertyTable = "propertyCarriers"

// returnedGoType is the Go type text one return of a typeMap method
// names, and whether it names one at all. It fails the test on a return
// whose shape this walk cannot read: see typeTableGoTypes for why the
// answer there is a refusal and not a false.
//
// The failing expression is rendered from the AST rather than sliced out
// of the source bytes, so what the message quotes is what the compiler
// sees and not what a comment beside it says.
func returnedGoType(t *testing.T, fset *token.FileSet, method string, ret *ast.ReturnStmt) (string, bool) {
	t.Helper()

	const cannotRead = "this walk cannot read the return at %s: %s returns %s, and this reads a string " +
		"literal, the list arm's `\"[]\" + elem`, the record arm's codegen.RecordStructText call, or an " +
		"index into propertyCarriers, and nothing else — a Go type named any other way is invisible " +
		"here, so the walk refuses rather than skip it"
	where := fset.Position(ret.Pos())

	require.NotEmpty(t, ret.Results, cannotRead, where, method, "no value")

	switch first := ret.Results[0].(type) {
	case *ast.BasicLit:
		require.Equal(t, token.STRING, first.Kind, cannotRead, where, method, first.Value)
		text, err := strconv.Unquote(first.Value)
		require.NoError(t, err, "%s returns a string literal that does not unquote: %s", method, first.Value)
		// The refusing arms return the empty text beside ok=false, which
		// names no Go type.
		return text, text != ""
	case *ast.BinaryExpr:
		lhs, isLit := first.X.(*ast.BasicLit)
		require.True(t, isLit && first.Op == token.ADD && lhs.Kind == token.STRING && lhs.Value == `"[]"`,
			cannotRead, where, method, types.ExprString(first))
		// A right-hand side that is itself a string literal names its Go
		// type here as plainly as the BasicLit arm above does, so it is
		// read rather than dropped: `"[]" + "decimal.Decimal"` compiles,
		// preserves the arm count, and was invisible to this walk (bd
		// gqlc-geny). What stays invisible is an RHS naming a VALUE —
		// `"[]" + elemTy` — where the tree says nothing about what the
		// value holds.
		rhs, isLit := first.Y.(*ast.BasicLit)
		if !isLit {
			return "", false
		}
		elem, err := strconv.Unquote(rhs.Value)
		require.NoError(t, err, "%s returns a literal this walk cannot read as a Go type text: %s", method, rhs.Value)
		return "[]" + elem, true
	case *ast.CallExpr:
		// The record arm, and the third shape this walk accepts. It
		// returns codegen.RecordStructText(pt.Fields(), carrier), which
		// names not a Go type but a FAMILY of them: one anonymous struct
		// per declared record, each built from the carriers of its
		// fields — which are the literals of the arms beside it, already
		// swept. So there is nothing here for this census to add, and
		// nothing it could add, since the family is unbounded.
		//
		// Accepted rather than refused, and that is the one place this
		// walk stops being the closure pin it is everywhere else. What
		// makes that sound is that decodeFunc's record arm is not keyed
		// on a TEXT at all: it is keyed on the width, so a carrier
		// reaching it through this arm cannot be one decodeFunc has no
		// case for. The arm is held instead by
		// TestDecodeFuncNamesTheHelperForEveryServedCarrier's record
		// rows, which name the helper, and by
		// TestARecordPropertyRendersItsCarrierAndItsDecode, which
		// requires the emission to declare it.
		//
		// The union arm is the second admitted callee and it is admitted on
		// a NARROWER ground: codegen.UnionCarrier names exactly one Go type
		// text, codegen.UnionCarrierText, which is `any` — a text this
		// census already holds from the TypeAnyPropertyValue arm and which
		// decodeFunc answers with agtypeValue. So this arm contributes a
		// text that is swept rather than one that is unbounded, and a
		// census entry for it would be a duplicate the collector drops.
		//
		// Pinned to those callees by name. Any other call is a return this
		// walk cannot read and falls through to the refusal below, so an
		// arm that began composing its text some other way is a failure
		// here rather than a silent hole.
		require.True(t, isSharedCarrierCall(first, "RecordStructText") || isSharedCarrierCall(first, "UnionCarrier"),
			cannotRead, where, method, types.ExprString(first))
		return "", false
	case *ast.IndexExpr:
		// The per-width lookup, and the fourth shape. It names no Go type
		// of its own: what it can return is a value of propertyCarriers,
		// every one of which collectPropertyCarrierValues has already
		// swept under this method's key. Admitted by the table's NAME, so
		// an index into any other value is a return this walk cannot read
		// and is refused, rather than a lookup silently credited with rows
		// that were never read.
		table, isIdent := first.X.(*ast.Ident)
		require.True(t, isIdent && table.Name == propertyTable, cannotRead, where, method, types.ExprString(first))
		return "", false
	default:
		require.Fail(t, "unreadable return in the type table", cannotRead, where, method, types.ExprString(first))
		return "", false
	}
}

// isSharedCarrierCall reports whether an expression is a call to the named
// function of internal/codegen — the shared carrier derivations the
// container arms return through — read off the syntax alone.
//
// Syntax and not types, because the walk parses files rather than
// type-checking a package, so "codegen" here is the identifier written
// at the call site. An import alias would defeat it — and would fail the
// walk at the refusal rather than pass silently, which is the safe
// direction.
//
// The callee is an ARGUMENT rather than a list held here, so each admitted
// shape is named at the site that argues for admitting it. The two
// arguments are admitted for different reasons and a shared list would
// read as one.
func isSharedCarrierCall(call *ast.CallExpr, name string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "codegen"
}

// namesAGoType reports whether a typeMap method is one of the carrier
// methods this walk reads — the ones answering the CARRIER question with
// Go type text — as opposed to StorableProperty, which answers the
// storage question with a bool and names no Go type (ADR 0035).
//
// Told apart by the declared result shape rather than by method name. A
// name list would go stale silently the next time the table grows, which
// is the failure this walk's own refusal exists to prevent; the shape is
// read off the same AST as everything else here.
//
// Exactly two shapes are recognised and a third is REFUSED, not skipped.
// Skipping an unrecognised shape is how a carrier method would leave the
// census unnoticed and take its Go types with it — the walk would then
// report an arm census over a table it had silently narrowed.
func namesAGoType(t *testing.T, fset *token.FileSet, fn *ast.FuncDecl) bool {
	t.Helper()

	results := fn.Type.Results
	require.NotNil(t, results, "typeMap method %s returns nothing, so it is neither a carrier nor a predicate", fn.Name.Name)
	require.NotEmpty(t, results.List, "typeMap method %s returns nothing, so it is neither a carrier nor a predicate", fn.Name.Name)

	first, ok := results.List[0].Type.(*ast.Ident)
	require.True(t, ok,
		"typeMap method %s at %s returns %s first, and this walk knows only `string` (a carrier) and "+
			"`bool` (the storage predicate); a third shape is refused rather than skipped, because "+
			"skipping one would drop a carrier method out of the arm census in silence",
		fn.Name.Name, fset.Position(fn.Pos()), types.ExprString(results.List[0].Type))

	switch first.Name {
	case "string":
		return true
	case "bool":
		return false
	}
	require.Fail(t, "unreadable result in the type table",
		"typeMap method %s at %s returns %s first, and this walk knows only `string` (a carrier) and "+
			"`bool` (the storage predicate); a third shape is refused rather than skipped, because "+
			"skipping one would drop a carrier method out of the arm census in silence",
		fn.Name.Name, fset.Position(fn.Pos()), first.Name)
	return false
}

// TestARecordParameterBindsUnderTheSchemasFieldNames witnesses the encode
// half of the record work, and it is a wrong-output guard rather than a
// missing-feature one.
//
// A record parameter is ADMITTED — typeMap.Property answers a struct text
// for one, so prepare wires it and generation exits 0 — and before this
// it crossed BARE, inside the args map, to be written by json.Marshal.
// What that marshals is the Go struct: the GO field names the mangle
// produced, not the field names the schema declared, and a JSON null for
// a nullable field the store spells by leaving the key out. The server is
// then handed a map whose every key is wrong, and nothing anywhere fails.
//
// Both halves are asserted because either alone is satisfiable by an
// emission that is still wrong. A bind that merely stops crossing bare
// says nothing about what the encoder writes; an encoder with the right
// keys that no method routes through changes nothing that reaches a
// database. The negative on the Go field name is what separates this from
// a test the json.Marshal path would also pass, since that path writes
// "ZipCode" into the very same map.
func TestARecordParameterBindsUnderTheSchemasFieldNames(t *testing.T) {
	goType, ok := age.TypeMap{}.Property(recordWidth)
	require.True(t, ok, "this backend carries %s", recordWidth)
	suffix := codegen.RecordHelperSuffix(recordWidth)

	param := codegen.Param{RawName: "h", Field: "H", GoType: goType, Width: recordWidth}
	q := codegen.Query{
		NamedQuery: codegen.NamedQuery{
			Name:        "Q",
			SourceText:  "MATCH (r:Row) WHERE r.home = $h RETURN r.id",
			Cardinality: queryfile.CardinalityExec,
		},
		MethodName:  "Q",
		Bare:        "q",
		ParamFields: []codegen.Param{param},
	}

	rendered := string(age.RenderCypherFile("p", []codegen.Query{q}))
	require.NotContains(t, rendered, `map[string]any{"h": arg}`,
		"the record parameter crosses bare, so json.Marshal writes the Go field names onto the wire")
	require.Contains(t, rendered, "err := encode"+suffix+"(arg)\n",
		"the bind does not route the record through its own encoder")

	var h age.Helpers
	age.HelpersForParams(&h, []codegen.Param{param})
	models := string(age.RenderModels("models", nil, h))

	require.Contains(t, models, `out["zip_code"]`,
		"the emitted encoder does not write the field name the schema declared")
	require.NotContains(t, models, `out["ZipCode"]`,
		"the emitted encoder writes the Go field name, which is the defect this guards")
}

// TestANullableRecordListSpellsTheRecordsEncodedType pins the one shape
// whose emission has to name what a record ENCODES TO, rather than only
// the encoder that produces it.
//
// The nesting combinator emits a closure, and a closure has to spell its
// own return type: `func(in []T) ([]U, error)`. For every other carrier U
// comes from a table keyed by the Go leaf, and a record has no key there
// — its carrier is a struct text the schema produced, not a name this
// package could list — so encodedText answers map[string]any for it
// instead. Emptying that answer emits `([], error)`, which is not Go.
//
// This is the only shape that reads it. A bare or nullable record binds
// through its encoder directly, and a non-nullable list of records
// composes at one level below the closure, so none of those three name
// the encoded type at all — and each of them passes a substring check for
// the encoder's name however badly the composition is assembled. Hence
// the whole bind expression, matching how the unsigned rows are pinned
// (measured, mutation row R8: blinding encodedText's record arm left
// every other record guard green).
func TestANullableRecordListSpellsTheRecordsEncodedType(t *testing.T) {
	elem, ok := age.TypeMap{}.Property(recordWidth)
	require.True(t, ok, "this backend carries %s", recordWidth)
	suffix := codegen.RecordHelperSuffix(recordWidth)

	q := codegen.Query{
		NamedQuery: codegen.NamedQuery{
			Name:        "Q",
			SourceText:  "MATCH (r:Row) WHERE r.homes = $hs RETURN r.id",
			Cardinality: queryfile.CardinalityExec,
		},
		MethodName: "Q",
		Bare:       "q",
		ParamFields: []codegen.Param{{
			RawName:  "hs",
			Field:    "Hs",
			GoType:   "[]" + elem,
			Width:    graph.ListOf(recordWidth, true),
			Nullable: true,
		}},
	}

	// The flat form, not the indented one: renderCypherFile is reached ahead
	// of codegen.Finalise, so what this sees is the emission's own whitespace
	// rather than gofmt's, and listEncoder stopped carrying an indent
	// argument in gqlc-swzh7. The indentation is not what this pins.
	rendered := string(age.RenderCypherFile("p", []codegen.Query{q}))
	require.Contains(t, rendered,
		"err := agtypeEncodedNullable(arg, func(in []"+elem+") ([]map[string]any, error) {\n"+
			"\treturn agtypeEncodedList(in, encode"+suffix+")\n"+
			"})\n",
		"the nullable record list does not compose the record's encoder under a closure "+
			"returning the type a record encodes to")
}

// isTypeMapMethod reports whether a declaration is a method on typeMap.
// Not every one is part of the Go-type table — namesAGoType is what
// separates the carrier methods from StorableProperty's storage
// predicate.
func isTypeMapMethod(fn *ast.FuncDecl) bool {
	if fn.Recv == nil || len(fn.Recv.List) != 1 {
		return false
	}
	recv := fn.Recv.List[0].Type
	if star, ok := recv.(*ast.StarExpr); ok {
		recv = star.X
	}
	id, ok := recv.(*ast.Ident)
	return ok && id.Name == "typeMap"
}

// TestUnsignedParamsAboveTheAgtypeRangeAreRefusedAtBind witnesses the
// encode half of the posture the read path already states in its own
// words: agtypeIntAs documents that "a UINT64 property's readable set is
// therefore [0, MaxInt64], since agtype's integer scalar is signed
// 64-bit and a larger value is UNSTORABLE rather than unreadable".
// Unstorable is a claim about this path, and until now nothing here
// enforced it — encodeParam returned every non-temporal bare and
// agtypeArgs is json.Marshal, which writes a uint64 exactly and never
// errors on magnitude. So the too-large value left gqlc intact and what
// the server made of it was the server's business (bd gqlc-tzjqu).
//
// Asserted on the rendered emission rather than on the encoder helper,
// because the requirement is that the METHOD cannot send the value: a
// checked encoder nothing routes through would satisfy a unit test and
// change nothing that reaches a database.
//
// The neo4j backend needs no equivalent — its driver refuses this at the
// packer — and the two facts are not in tension. gqlc has to carry the
// refusal wherever the transport does not, and json.Marshal does not.
// Each row pins the WHOLE bind expression rather than the encoder's
// name, because the four shapes differ only in what is composed around
// the same leaf, and a substring check for "agtypeUnsigned" passes on
// every one of them however badly the composition is assembled. The
// nullable list is the row that makes this concrete: it is the only shape
// whose closure has to spell the inner encoder's return type, which comes
// from a table entry no other assertion here reads, and emptying that
// entry emits `([], error)` — invalid Go that the substring form still
// called a pass (measured, mutation row C1).
//
// That row's closure is spelled flat because this reads renderCypherFile
// directly, ahead of the codegen.Finalise that gofmts it, so the layout
// here is the emitter's rather than the file's. It is not a contract:
// what this pins is the COMPOSITION, and gqlc-swzh7 moved the emitted
// whitespace without moving a single golden.
func TestUnsignedParamsAboveTheAgtypeRangeAreRefusedAtBind(t *testing.T) {
	for _, tt := range []struct {
		name     string
		goType   string
		nullable bool
		bind     string
	}{
		{"uint64", "uint64", false, "agtypeUnsigned(arg)"},
		{"uint", "uint", false, "agtypeUnsigned(arg)"},
		{"nullable uint64", "uint64", true, "agtypeEncodedNullable(arg, agtypeUnsigned)"},
		{"uint64 list", "[]uint64", false, "agtypeEncodedList(arg, agtypeUnsigned)"},
		{
			"nullable uint64 list", "[]uint64", true,
			"agtypeEncodedNullable(arg, func(in []uint64) ([]int64, error) {\n" +
				"\treturn agtypeEncodedList(in, agtypeUnsigned)\n" +
				"})",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := codegen.Query{
				NamedQuery: codegen.NamedQuery{
					Name:        "Q",
					SourceText:  "MATCH (r:Row) WHERE r.u = $u RETURN r.id",
					Cardinality: queryfile.CardinalityExec,
				},
				MethodName: "Q",
				Bare:       "q",
				ParamFields: []codegen.Param{
					{RawName: "u", Field: "U", GoType: tt.goType, Nullable: tt.nullable},
				},
			}
			rendered := string(age.RenderCypherFile("p", []codegen.Query{p}))

			require.NotContains(t, rendered, `map[string]any{"u": arg}`,
				"the parameter crosses bare, so a value above MaxInt64 reaches the server "+
					"as a literal agtype cannot hold")
			require.Contains(t, rendered, "err := "+tt.bind+"\n",
				"the bind does not compose the checked unsigned encoder for this shape")
			require.Contains(t, rendered, `Q: parameter $u:`,
				"the refusal does not name the parameter the author wrote")
		})
	}
}

// TestACardinalityNamingNoMemberEmitsAMethodWithNoBody witnesses the claim
// writeMethod's own comment makes about what naming CardinalityMany bought
// (bd gqlc-f5dkc). The claim was shipped in PR #2445 unwitnessed, and it is
// load-bearing in the comment's telling because `exhaustive` was blind to
// that switch until bd gqlc-ptz4t.
//
// The input is assembled here rather than parsed, because TWO walls stand
// between query text and this switch and each of them is closed:
// queryfile.parseCardinality yields the three members or refuses the
// annotation, and codegen's phaseAAdmit then admits those same three by name
// and routes anything else through ErrInvalidCardinality (prepare.go, and
// conformance's assembled_input_test.go row "cardinality-not-in-set" is its
// witness). age.generate calls codegen.Prepare before renderCypherFile, so a
// Cardinality naming no member cannot reach writeMethod through generation at
// all. That is the correction this test carries: the switch's silence is a
// backstop behind a gate, not the diagnostic a real input would meet.
//
// What is asserted is the observable the compile-failure half rests on, and
// it is two halves rather than one: the method declares RESULTS, and its body
// holds NO statements. Neither alone is an error — a method declaring no
// results may legally have an empty body, and a method with a body may return
// from it. Together they are exactly Go's missing return, so pinning both pins
// the claim without asking a test to invoke a compiler.
//
// Which half carries which was measured rather than assumed, and the first
// guess was wrong. Mutating writeMethodSignature so every method returns only
// `error` leaves this test green — correctly, because `error` is still a
// result, so the empty body is still a missing return and the claim still
// holds under that mutant. The mutation that reds the results half is the one
// emitting no result list at all, which is the only shape where "no body"
// stops meaning "does not compile".
//
// The generated corpus really is compiled, which is what makes that error
// something this repository holds anyone to: test/data/codegen is a nested
// module whose golden packages `just test-codegen-fence` builds and vets, and
// codegen-fence is a required CI context. Measured 2026-09-03 by appending
// `func nvardFalsifier() int { return }` to one apache-age-pgx-v5 golden — the
// fence failed with "not enough return values", the same diagnostic class the
// claim predicts.
//
// The named-member row is the control, and it is CardinalityOne rather than
// CardinalityExec deliberately: it renders the SAME signature shape, results
// plus error, so the two rows differ only in whether a body was written.
func TestACardinalityNamingNoMemberEmitsAMethodWithNoBody(t *testing.T) {
	for _, tt := range []struct {
		name        string
		cardinality queryfile.Cardinality
		wantBody    bool
	}{
		{"a cardinality naming no member", queryfile.Cardinality(7), false},
		{"a named member, for contrast", queryfile.CardinalityOne, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := codegen.Query{
				NamedQuery: codegen.NamedQuery{
					Name:        "Q",
					SourceText:  "MATCH (p:Person) RETURN p.name",
					Cardinality: tt.cardinality,
				},
				MethodName: "Q",
				Bare:       "q",
				RowFields: []codegen.Row{
					{ColumnName: "name", Field: "Name", GoType: "string", Kind: codegen.ColumnProperty},
				},
			}
			fn := methodDecl(t, age.RenderCypherFile("p", []codegen.Query{p}), "Q")

			require.NotNil(t, fn.Type.Results,
				"the emitted method declares no results, so an empty body would compile "+
					"and the claim's whole mechanism is absent")
			require.NotEmpty(t, fn.Type.Results.List,
				"the emitted method's result list is empty, so an empty body would compile")

			if !tt.wantBody {
				require.Empty(t, fn.Body.List,
					"the emission wrote a body for a Cardinality naming no member, so the "+
						"switch answered for it — which is what the `default` arm did before "+
						"PR #2445 and what naming CardinalityMany was meant to stop")
				return
			}
			require.NotEmpty(t, fn.Body.List,
				"a named member emitted no body either, so the row above is measuring the "+
					"renderer being broken rather than the unnamed member being unanswered")
		})
	}
}

// methodDecl returns the named method declaration from one rendered file. It
// fails rather than returning nil, so a caller's assertions are never read
// against a method the emission did not write.
func methodDecl(t *testing.T, src []byte, name string) *ast.FuncDecl {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "rendered.go", src, 0)
	require.NoError(t, err, "the emission is not parseable Go:\n%s", src)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv != nil && fn.Name.Name == name {
			return fn
		}
	}
	t.Fatalf("the emission declares no method %s:\n%s", name, src)
	return nil
}
