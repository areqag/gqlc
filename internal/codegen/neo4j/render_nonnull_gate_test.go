package neo4j_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/codegen/neo4j"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// gateLine is the refusal a non-nullable column that arrived null owes
// its caller, spelled as the emitted source reads it for the query and
// column this sweep renders. Matching the whole line, not the phrase,
// binds the gate to the right method and the right column: a lane that
// names a different column, or refuses in different words, is a failure
// here rather than a silent pass.
//
// The sibling refusal this lane emits — "decode column %q: key not
// found", for a key the driver never projected — is deliberately NOT
// fenced here, and the asymmetry is a choice rather than an oversight
// (bd gqlc-s6lif). What this fence protects is uniformity across lanes
// and backends, and only the arrived-null phrase has any: measured
// 2026-09-03 over emitter call sites, it is written from five sites in
// this file and one in internal/codegen/age, while the absent-key phrase
// is written from exactly one site, in one lane, on this backend alone.
// Renaming a phrase with one writer regresses nothing, so a second const
// here would forbid a free edit and vouch for a property that does not
// exist. The behaviour that does matter — that the two refusals stay
// distinguishable and each names its column — is pinned in the corpus by
// requireDistinctRefusals (bd gqlc-h803), which names neither phrase.
const gateRefusal = `fmt.Errorf("SweepQuery: column %q is non-nullable but arrived null", "col")`

// gateExits is the sweep's second axis, added with :iter (bd gqlc-1a5).
//
// Every lane below now takes its failure form as a parameter instead of
// hard-coding `return <zero>, err`, because a :iter decode runs inside a
// callback returning bool where that does not compile. A parameter is a
// thing a lane can forget to use: a lane that kept a literal `return
// zeroValue, ...` would emit identical bytes under the pair exit — so the
// single-exit sweep this replaced would stay green — and emit source that
// does not compile under the yield exit. Running the whole table under both
// exits is what makes the parameter's use, rather than its presence,
// the thing that is checked.
//
// gateLine is what the lane must emit under each; want is the exit's own
// name, for the failure message.
var gateExits = []struct {
	want     string
	exit     neo4j.Exit
	gateLine string
}{
	{want: "pair", exit: neo4j.PairExit("zeroValue"), gateLine: "return zeroValue, " + gateRefusal},
	{want: "yield", exit: neo4j.YieldExit("zeroValue"), gateLine: "yield(zeroValue, " + gateRefusal + ")\nreturn false"},
}

// nonNullGateCase is one lane of the row-assembly dispatch, reached by a
// codegen.Row that routes there.
//
// lane is a substring unique to the arm the row should reach. Without it
// a row that misroutes would still find some other lane's gate in the
// output and pass, and the sweep would certify a lane it never ran —
// the whole set could collapse onto writeSingleColumnDecodeIndent
// unnoticed.
type nonNullGateCase struct {
	desc     string
	kindName string
	row      codegen.Row
	lane     string
}

// nonNullGateCases covers every arm writeSingleColumnDecodeIndent can
// dispatch to, keyed by the codegen.ColumnKind that reaches it. There
// are more cases than kinds: codegen.ColumnProperty routes to two
// different lanes depending on whether its Go type rides a driver
// carrier, and both owe the gate.
func nonNullGateCases() []nonNullGateCase {
	return []nonNullGateCase{
		{
			desc:     "property riding a driver carrier",
			kindName: "ColumnProperty",
			row:      codegen.Row{ColumnName: "col", Field: "Col", GoType: "string", Kind: codegen.ColumnProperty},
			lane:     `neo4j.GetRecordValue[string](`,
		},
		{
			desc:     "property of no declared shape",
			kindName: "ColumnProperty",
			row:      codegen.Row{ColumnName: "col", Field: "Col", GoType: "any", Kind: codegen.ColumnProperty},
			lane:     `value, ok := rec.Get("col")`,
		},
		{
			desc:     "whole-node projection",
			kindName: "ColumnNode",
			row:      codegen.Row{ColumnName: "col", Field: "Col", GoType: "Person", Kind: codegen.ColumnNode},
			lane:     `neo4j.GetRecordValue[dbtype.Node](`,
		},
		{
			desc:     "whole-edge projection",
			kindName: "ColumnEdge",
			row:      codegen.Row{ColumnName: "col", Field: "Col", GoType: "Knows", Kind: codegen.ColumnEdge},
			lane:     `neo4j.GetRecordValue[dbtype.Relationship](`,
		},
		{
			desc:     "temporal expression",
			kindName: "ColumnTemporal",
			row:      codegen.Row{ColumnName: "col", Field: "Col", GoType: "time.Time", Kind: codegen.ColumnTemporal},
			lane:     `neo4j.GetRecordValue[time.Time](`,
		},
		{
			desc:     "scalar expression",
			kindName: "ColumnScalar",
			row:      codegen.Row{ColumnName: "col", Field: "Col", GoType: "int64", Kind: codegen.ColumnScalar},
			lane:     `neo4j.GetRecordValue[int64](`,
		},
		{
			desc:     "null scalar",
			kindName: "ColumnScalarNull",
			row:      codegen.Row{ColumnName: "col", Field: "Col", GoType: "any", Kind: codegen.ColumnScalarNull},
			lane:     `value, ok := rec.Get("col")`,
		},
		{
			desc:     "list column",
			kindName: "ColumnList",
			row: codegen.Row{
				ColumnName: "col", Field: "Col", GoType: "[]string", Kind: codegen.ColumnList,
				ListElem: &codegen.ListElem{Kind: codegen.ColumnScalar, GoType: "string"},
			},
			lane: `neo4j.GetRecordValue[[]any](`,
		},
		{
			desc:     "honest-any column",
			kindName: "ColumnAny",
			row:      codegen.Row{ColumnName: "col", Field: "Col", GoType: "any", Kind: codegen.ColumnAny},
			lane:     `value, ok := rec.Get("col")`,
		},
		{
			desc:     "multi-candidate edge column",
			kindName: "ColumnEdgeUnion",
			row: codegen.Row{
				ColumnName: "col", Field: "Col", GoType: "SweepQueryCol", Kind: codegen.ColumnEdgeUnion,
				EdgeKeys: []schema.EdgeKey{{KeyLabels: graph.LabelSetKey("KNOWS")}},
			},
			lane: `raw, ok := rec.Get("col")`,
		},
	}
}

// sweepQuery is the one-column query the cases render against. The
// EdgeUnions entry is inert for every case but the edgeUnion one, which
// resolves its candidate struct name through it.
func sweepQuery(f codegen.Row) codegen.Query {
	return codegen.Query{
		MethodName: "SweepQuery",
		RowFields:  []codegen.Row{f},
		EdgeUnions: []*codegen.EdgeUnion{{
			QueryName:     "SweepQuery",
			ColumnName:    "col",
			FieldName:     "Col",
			InterfaceName: "SweepQueryCol",
			EdgeKeys:      []schema.EdgeKey{{KeyLabels: graph.LabelSetKey("KNOWS")}},
			Candidates:    []string{"Knows"},
		}},
	}
}

// renderColumn runs the row-assembly dispatch for one column under a chosen
// exit and returns the emitted Go source.
func renderColumn(f codegen.Row, exit neo4j.Exit) string {
	var b strings.Builder
	neo4j.WriteSingleColumnDecodeIndent(&b, sweepQuery(f), f, "rec", exit, "\tout.Col = ", "\n", "\t")
	return b.String()
}

// TestEveryColumnKindGatesArrivedNull is the structural half of bd
// gqlc-tez0: every codegen.ColumnKind's neo4j decode lane must refuse a
// non-nullable column that arrived null, and none may refuse a nullable
// one — a nullable column carries the graph's null in its pointer.
//
// The behavioural live row pins ANY VALUE alone. This is what stops the
// next lane from skipping the gate the way writeAnyColumnDecodeIndent
// did: `any` was the width where the omission was observable, but the
// omission itself was a lane's, not a width's.
//
// The exit axis is the second dimension; see gateExits for why one alone
// cannot see a lane that ignores the parameter.
func TestEveryColumnKindGatesArrivedNull(t *testing.T) {
	for _, x := range gateExits {
		for _, c := range nonNullGateCases() {
			t.Run(x.want+"/"+c.kindName+"/"+c.desc, func(t *testing.T) {
				f := c.row
				f.Nullable = false
				nonNullable := renderColumn(f, x.exit)
				require.Contains(t, nonNullable, c.lane,
					"row did not reach the lane this case names; the case is testing some other arm's gate")
				require.Contains(t, nonNullable, x.gateLine,
					"a non-nullable column's lane must refuse a value that arrived null, through the exit it was handed")

				f.Nullable = true
				nullable := renderColumn(f, x.exit)
				require.Contains(t, nullable, c.lane,
					"nullable row did not reach the lane this case names")
				require.NotContains(t, nullable, x.gateLine,
					"a nullable column carries the graph's null in its pointer; refusing it would make the declared nullability unreachable")
			})
		}
	}
}

// TestColumnKindSweepIsExhaustive pins the sweep's coverage against the
// enum as declared, not against a number copied from it. A kind added to
// codegen without a case here fails this test, and a sweep whose table
// emptied out or whose parse found nothing fails it too — a count that
// derives from the same table it is checking would certify nothing.
func TestColumnKindSweepIsExhaustive(t *testing.T) {
	declared := declaredColumnKinds(t)
	require.NotEmpty(t, declared,
		"parse found no ColumnKind constants; a coverage check derived from an empty enum passes vacuously")

	covered := map[string]bool{}
	for _, c := range nonNullGateCases() {
		covered[c.kindName] = true
	}
	var coveredNames []string
	for k := range covered {
		coveredNames = append(coveredNames, k)
	}
	require.ElementsMatch(t, declared, coveredNames,
		"every codegen.ColumnKind needs a case in nonNullGateCases; a new kind owes the arrived-null gate like every other")
}

// declaredColumnKinds reads the codegen package's ColumnKind constant
// names off the AST. Reading the declarations rather than the file's
// bytes means a commented-out constant is not a kind, and an iota block
// is counted by its specs rather than by a maintained tally.
func declaredColumnKinds(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir("..")
	require.NoError(t, err)

	var names []string
	sawFile := false
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		path := filepath.Join("..", e.Name())
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		require.NoError(t, err, "parse %s", path)
		sawFile = true
		for _, d := range file.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			// An iota block names its type on the first spec only; later
			// specs inherit it, so the type carries down the block.
			specType := ""
			for _, s := range gd.Specs {
				vs, ok := s.(*ast.ValueSpec)
				if !ok {
					continue
				}
				if vs.Type != nil {
					specType = ""
					if id, ok := vs.Type.(*ast.Ident); ok {
						specType = id.Name
					}
				}
				if specType != "ColumnKind" {
					continue
				}
				for _, n := range vs.Names {
					names = append(names, n.Name)
				}
			}
		}
	}
	require.True(t, sawFile,
		"walk of .. encountered no non-test .go file; the enum's declaration site must be readable from here")
	return names
}
