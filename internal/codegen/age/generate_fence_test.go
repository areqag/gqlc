package age_test

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/codegen/age"
	"github.com/chibidi-io/gqlc/internal/fuzzkit"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/queryfile"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// The fence over generate's render phase: a codegen bug raised while
// rendering becomes generate's own refusal, and a fault of any other
// species still takes the caller.
//
// WHY THE TRIGGER IS A HOOK AND NOT A FIXTURE. The fault this seam converts
// is decodeFunc meeting a carrier it has no arm for, and no assembled
// codegen.Input reaches it: the carrier set is a property of the backend's
// type table, so producing an untaught one means editing the table, not
// writing a schema or a query. A guard with no reachable trigger is a guard
// nobody can falsify — delete generate's recover and, without the hook,
// nothing in this package reddens. That is the exact disease bd gqlc-h0vqx
// is about, so the trigger is scaffolded rather than left absent.
//
// WHAT PINS THE OTHER HALF. These rows pin the recover. That decodeFunc
// raises the type the recover looks for is pinned separately, by
// TestDecodeFuncRefusesACarrierItWasNotTaught's PanicsWithValue rows, which
// compare a typed age.CodegenBug. Neither half is sufficient: a panic
// re-spelled as a bare string would satisfy these rows and still cross the
// seam, and a recover deleted here would satisfy those.
//
// NEITHER ROW CALLS t.Parallel, and that is load-bearing rather than
// oversight. The hook is package-level state, so a Generate call overlapping
// one of these rows would meet a fault meant for this test. Go resumes a
// paused parallel test only after the sequential phase it was declared in
// has finished, so a non-parallel row here cannot overlap one of the
// package's 21 parallel tests; making these rows parallel would break that.

// faultProbeInput is a query-free batch. Nothing below reads the emitted
// bytes — only whether the render phase was entered and how it ended — so
// the smallest schema that survives validation is the right one.
func faultProbeInput() codegen.Input {
	return codegen.Input{Schema: schema.Schema{Name: "Probe"}}
}

// withRenderFault arms generate's render-phase fault hook for one row and
// restores it, on the panicking path too.
func withRenderFault(t *testing.T, fault func()) {
	t.Helper()
	prev := *age.RenderFaultHook
	*age.RenderFaultHook = fault
	t.Cleanup(func() { *age.RenderFaultHook = prev })
}

// TestGenerateConvertsACodegenBugPanicIntoItsOwnRefusal is the standing
// witness for the recover. Deleting the defer in generate reddens this row
// by killing the test binary — which is the failure mode this whole seam
// exists to end, so the row is written to be read that way: a binary that
// dies here is the guard gone, not a flake.
func TestGenerateConvertsACodegenBugPanicIntoItsOwnRefusal(t *testing.T) {
	const sentence = "age codegen bug: probe"
	withRenderFault(t, func() { panic(age.CodegenBug(sentence)) })

	files, err := age.New().Generate(faultProbeInput())

	require.Error(t, err, "a codegen bug in the render phase must refuse the batch")
	// The panic's own sentence, byte for byte: this is what the CLI puts
	// in front of an author, and it is the only thing naming which
	// carrier lost its arm.
	require.EqualError(t, err, sentence)
	// The refusal is typed as a bug of the code: the fuzz targets read the
	// bug class from fuzzkit.Bug, not from the sentence (bd gqlc-jjot2.39).
	require.Equal(t, fuzzkit.ClassBug, fuzzkit.ClassifyError(err, nil, codegen.ErrFormatFailure),
		"generate's refusal for a codegen bug must classify as a bug")
	// Generate's documented contract is (nil, err) on failure, never a
	// partial slice, and this is a live assertion rather than a
	// restatement: the hook fires with four files already in the slice
	// and the per-source emission still to come, so a recover that set
	// only err would return those four beside the error. That is the
	// shape a real fault takes — renderCypherFile reaches decodeFunc and
	// runs inside the append loop.
	require.Nil(t, files, "a refused batch must emit nothing, not the files built before the fault")
}

// TestGenerateRepanicsAFaultThatIsNotItsOwn pins the type check inside the
// recover. Dropping it would convert every panic crossing generate into an
// error, which would silently swallow faults this package deliberately lets
// through — unserved_nil_type_test.go's generateUnserved takes no recover of
// its own precisely so that a fault inside the render surfaces as that
// test's own panic, naming the site.
//
// require.PanicsWithValue's own recover is what contains the re-panic, so
// the binary survives this row.
func TestGenerateRepanicsAFaultThatIsNotItsOwn(t *testing.T) {
	// A bare string, not a CodegenBug: the species differ by TYPE alone,
	// which is what makes this row fail if the recover compares text or
	// stops checking.
	const foreign = "age codegen bug: probe"
	withRenderFault(t, func() { panic(foreign) })

	var (
		files []codegen.File
		err   error
	)
	require.PanicsWithValue(t, foreign, func() {
		files, err = age.New().Generate(faultProbeInput())
	})
	// Neither return was ever assigned, because generate did not return.
	// This is what separates a re-panic from a recover that converted the
	// fault and then panicked anyway.
	require.Nil(t, files)
	require.NoError(t, err)
}

// The three rows below pin the OTHER fence — the one over the export_test
// render bridges, in render_fence_test.go. They are what generate's recover
// alone did not give: twelve tests call the render layer directly, below
// generate's seam, and a codegen bug reaching one of them used to take the
// whole binary.
//
// They read the fence's record rather than a return value because a fenced
// renderer returns its zero value, which is indistinguishable from a
// renderer that simply emitted nothing. The record is the only place the
// fault is NAMED, so it is the only thing worth asserting on.
//
// Like the rows above, none of these calls t.Parallel: the record is
// package-level state and resetRecord drops all of it.

// resetRecord clears the fence's record before a row and again after it, so
// a row that provokes a fault on purpose neither inherits one nor leaves one
// behind for a later reader of stderr.
func resetRecord(t *testing.T) {
	t.Helper()
	age.ResetRecordedRenderFaults()
	t.Cleanup(age.ResetRecordedRenderFaults)
}

// untaughtField is an entity field whose Go type no arm of decodeFunc
// answers. complex128 is not a carrier this backend's type table can
// produce, which is the point: it stands in for a carrier whose arm was
// deleted, without this test having to edit the table.
func untaughtField() codegen.EntityField {
	return codegen.EntityField{PropName: "p", Field: "P", GoType: "complex128"}
}

// TestABareRenderCallFailsOnlyItsOwnTest is the standing witness for the
// export_test render bridges being fenced.
//
// Two ways to break the fence, one assertion each. Rebind the bridge to the
// bare renderer and the fault arrives here as a panic, which is the binary
// dying — and with it every pin after this one. Keep the recover but drop
// the record and the row still passes its first assertion and fails its
// second, which is the case worth separating: a fence that swallows in
// silence is worse than no fence, because the carrier that lost its arm is
// then named nowhere at all and the caller just sees empty output.
func TestABareRenderCallFailsOnlyItsOwnTest(t *testing.T) {
	resetRecord(t)
	f := untaughtField()
	e := codegen.Entity{Name: "E", Kind: codegen.EntityNode, Fields: []codegen.EntityField{f}}

	var b strings.Builder
	require.NotPanics(t, func() { age.WriteEntityFieldDecode(&b, e, 0, f) },
		"a codegen bug must not cross the bridge as a panic — it takes the binary, and with it every pin after it")

	faults := age.RecordedRenderFaults()
	require.Len(t, faults, 1, "the fence must RECORD the fault, not swallow it: an unrecorded bug names the lost carrier nowhere")
	// The carrier by name. This is the sentence a reader whose test failed
	// on empty output has to find on stderr, so a fence that recorded some
	// other string would be no use to them.
	require.Contains(t, faults[0], `"complex128"`)
}

// TestABareRenderModelsCallFailsOnlyItsOwnTest and
// TestABareRenderCypherFileCallFailsOnlyItsOwnTest are the same witness for
// the other two bridges, and they exist because the first battery over this
// fence measured them UNWITNESSED.
//
// Unbinding RenderModels was caught, but only by a compound row — delete
// decodeFunc's `any` arm as well and the binary dies again. Unbinding
// RenderCypherFile was caught by nothing at all: the row read identically to
// leaving it bound, because no test in the tree drives a lost carrier
// through that bridge. A binding whose removal reddens nothing is the exact
// disease this bead is about, so each bridge now has a row that reaches
// decodeFunc through it directly and needs no second mutation to report.
//
// Both carriers are complex128 for the reason untaughtField gives: it stands
// in for an arm that was deleted, without the test editing the type table.
func TestABareRenderModelsCallFailsOnlyItsOwnTest(t *testing.T) {
	resetRecord(t)
	entities := []age.WiredEntity{age.WiredEntity{
		Entity: codegen.Entity{Name: "E", Kind: codegen.EntityNode, Fields: []codegen.EntityField{untaughtField()}},
	}.WithLabels("E", age.VertexAnnotation)}
	var h age.Helpers
	h.ForEntities(entities)

	require.NotPanics(t, func() { age.RenderModels("m", entities, h) },
		"a codegen bug must not cross the RenderModels bridge as a panic")

	faults := age.RecordedRenderFaults()
	require.Len(t, faults, 1, "the RenderModels binding must be fenced, not merely correct-looking")
	require.Contains(t, faults[0], `"complex128"`)
}

func TestABareRenderCypherFileCallFailsOnlyItsOwnTest(t *testing.T) {
	resetRecord(t)
	// Cardinality One with one row field is the shortest path from
	// renderCypherFile to decodeFunc: writeMethod -> writeOneBody ->
	// writeColumnDecode -> columnDecoder. The column kind must not be
	// ColumnNode or ColumnEdge, since columnDecoder answers those by name
	// and never reaches the switch.
	q := codegen.Query{
		NamedQuery: codegen.NamedQuery{
			Name:        "Q",
			SourceText:  "MATCH (p:Person) RETURN p.x",
			Cardinality: queryfile.CardinalityOne,
		},
		MethodName: "Q",
		Bare:       "q",
		RowFields:  []codegen.Row{{ColumnName: "x", Field: "X", GoType: "complex128"}},
	}

	require.NotPanics(t, func() { age.RenderCypherFile("p", []codegen.Query{q}) },
		"a codegen bug must not cross the RenderCypherFile bridge as a panic")

	faults := age.RecordedRenderFaults()
	require.Len(t, faults, 1, "the RenderCypherFile binding must be fenced: the first battery found this one witnessed by nothing")
	require.Contains(t, faults[0], `"complex128"`)
}

// TestAFaultThatIsNotACodegenBugStillCrossesTheRenderBridge is the other
// half: the render fence is as selective as generate's, so an ordinary bug
// in a renderer still reaches the caller's own stack and names its site.
// unserved_nil_type_test.go depends on that, and a fence that caught
// everything would swallow it.
func TestAFaultThatIsNotACodegenBugStillCrossesTheRenderBridge(t *testing.T) {
	resetRecord(t)
	// A SERVED carrier with a nil builder. The carrier has to be served:
	// an empty EntityField carries the Go type "", which decodeFunc
	// refuses as a codegen bug before the builder is ever written to, so
	// that probe would measure the arm above a second time rather than
	// this one.
	f := codegen.EntityField{PropName: "p", Field: "P", GoType: "string", Width: graph.TypeString}
	e := codegen.Entity{Name: "E", Kind: codegen.EntityNode, Fields: []codegen.EntityField{f}}

	require.Panics(t, func() { age.WriteEntityFieldDecode(nil, e, 0, f) },
		"a fault that is not a codegen bug must reach the caller unchanged")
	require.Empty(t, age.RecordedRenderFaults(), "a re-panicked fault is not this fence's, so it must not be recorded as one")
}

// TestAFencedBridgeIsTransparentWhenNothingFaults is the negative control
// for the two rows above: a served carrier renders through the same fenced
// bridge and returns normally, so their verdicts are the fence acting and
// not the bridge being broken for every input.
func TestAFencedBridgeIsTransparentWhenNothingFaults(t *testing.T) {
	resetRecord(t)
	f := codegen.EntityField{PropName: "p", Field: "P", GoType: "string", Width: graph.TypeString}
	e := codegen.Entity{Name: "E", Kind: codegen.EntityNode, Fields: []codegen.EntityField{f}}

	var b strings.Builder
	require.NotPanics(t, func() { age.WriteEntityFieldDecode(&b, e, 0, f) })

	require.NotEmpty(t, b.String(), "a served carrier must render through the bridge untouched, or the control screens nothing")
	require.Empty(t, age.RecordedRenderFaults(), "a clean render must record nothing")
}

// TestAFencedFaultIsNamedOnStderr pins the one half of the fence a reader
// actually meets. The record above is read by nothing but these rows; what
// an author sees when their test fails on empty output is the line go test
// attributes to the running test, and without it the lost carrier is named
// nowhere a human looks.
//
// Swapping os.Stderr is safe here for the same reason these rows do not call
// t.Parallel: Go resumes a paused parallel test only after the sequential
// phase it was declared in has finished, so no other test in this package is
// running while this one holds the swap.
func TestAFencedFaultIsNamedOnStderr(t *testing.T) {
	resetRecord(t)
	f := untaughtField()
	e := codegen.Entity{Name: "E", Kind: codegen.EntityNode, Fields: []codegen.EntityField{f}}

	r, w, err := os.Pipe()
	require.NoError(t, err)
	prev := os.Stderr
	os.Stderr = w

	require.NotPanics(t, func() { age.WriteEntityFieldDecode(&strings.Builder{}, e, 0, f) })

	// Restore before reading: the message is far under the pipe buffer, so
	// this cannot deadlock, and a failed assertion below must not leave the
	// rest of the binary writing into a pipe nobody drains.
	os.Stderr = prev
	require.NoError(t, w.Close())
	got, err := io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, r.Close())

	require.Contains(t, string(got), "codegen bug reached a bare render call",
		"the fence must SAY so: the record is read by no other test, so this line is the only naming a reader gets")
	require.Contains(t, string(got), `"complex128"`, "and it must name the carrier that lost its arm")
}

// TestGenerateWithNoRenderFaultIsUnaffected is the negative control for the
// two rows above: it asserts the hook is inert when unarmed, so a pass there
// is the recover doing the work and not the probe input failing on its own.
func TestGenerateWithNoRenderFaultIsUnaffected(t *testing.T) {
	require.Nil(t, *age.RenderFaultHook, "the fault hook must be nil unless a row arms it")

	files, err := age.New().Generate(faultProbeInput())

	require.NoError(t, err)
	require.NotEmpty(t, files, "the probe input must reach the render phase, or the rows above prove nothing")
}
