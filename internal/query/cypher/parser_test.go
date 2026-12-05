package cypher_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/chibidi-io/gqlc/internal/grammar/nesting"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/procsig"
	"github.com/chibidi-io/gqlc/internal/query"
	"github.com/chibidi-io/gqlc/internal/query/cypher"
)

// --- Layer 2: targeted sentinel checks (the TCK doesn't encode our taxonomy) ---
//
// Layer-2 rule (post gqlc-ls8.5 golden-test migration; see
// docs/specs/cypher-golden-test-migration.md):
//
// ACCEPT-PATH cases (mustParse) fall into four categories, with an explicit
// keep-vs-outsource rule for each. The pre-migration doctrine ("mustParse
// comes VERBATIM from the corpus, always") is retired: it created ~42 pins
// of pure shape-duplication with the wire-face goldens, retiring their
// shape-assertion duty to the golden diff at PR review time is what the
// migration bought.
//
//   Class A — src verbatim in TCK corpus AND golden exists on disk:
//     OUTSOURCED to the wire-face goldens for shape assertion. The
//     shape-mirror pins that were previously duplicated here have been
//     deleted (gqlc-ls8.5 Phase 2). The one exception is a sig-carrying
//     pin whose authored `sigs` field diverges from the corpus scenario's
//     Background-declared sigs — producing a different shape than the
//     golden records — kept as the sole member of `sigDivergentKeepers`
//     with an in-file comment quoting the ledger row that certified the
//     divergence. Future sig-carrying pins whose sigs happen to equal the
//     Background sigs must NOT be added; the divergence has to be real
//     for the pin to earn Class-A survival, and adding one requires
//     naming it in `sigDivergentKeepers` with an in-file divergence
//     comment (the `TestMustParseGoldenTwins` negative walk fires
//     otherwise).
//
//   Class B — src verbatim in TCK corpus BUT no golden on disk:
//     KEPT. Two mechanisms produce this class, both honest:
//       (i)  skiplisted scenarios — the TCK marks a scenario as a
//            runtime fail (e.g. catValueBelowBoundary,
//            catGroupingKeySemantic in acceptance_test.go); the harness
//            routes them through shouldBeRejected and does not mint a
//            golden.
//       (ii) read-side-empty-result scenarios — the CALL harness's
//            noSideEffects helper mints goldens only for StatementWrite
//            scenarios; read-side scenarios whose expected result is
//            empty produce no wire-face pin.
//     Either way the mustParse pin is the only shape assertion on disk
//     for that scenario, so it stays.
//
//   Class C — src NOT in TCK corpus (authored input): KEPT. The hand-
//     derived shape IS the independent evidence; round-tripping an
//     authored input through the parser to mint a golden would launder
//     the parser's current behaviour into "expected", and a subsequent
//     `-update` under a broken parser would silently rebaseline the
//     authored shape to the broken output. The circularity concern the
//     pre-migration preamble named survives verbatim for this class.
//
//   Cluster rules (C2, D2, D1b, ...): NOT exact-shape asserted here.
//     The openCypher TCK at the pinned tag (justfile: tck_tag) contains
//     no verbatim read-core query that exercises them — every candidate
//     uses constructs Stage 0 rejects (WITH, CREATE/MERGE, variable-
//     length, etc.). The Class-C authoring escape hatch does NOT apply
//     to cluster rules: we add a case only when the corpus supplies
//     one. Revisit on every TCK bump. Currently uncovered:
//       - C2: label union across multiple occurrences of the same variable
//       - D2: a parameter token used in two value positions (dedup with multiple Uses)
//       - D1b: an inline property map whose value is a $param ((a {id: $id}))
//
// REJECT-PATH cases (mustReject) come VERBATIM from the corpus where the
// corpus exercises the fail-site; otherwise they are AUTHORED with an inline
// `// AUTHORED:` marker naming the fail-site by domain. The sentinel taxonomy
// is ours (the TCK doesn't encode it), and the only assertion is ABSENCE of a
// model — no shape to outsource — so the Class-A outsourcing above does not
// apply on this side.
//
// Authored mustReject cases are bounded: at most one per fail-site (the same
// way the corpus provides at most one per scenario), and only when no verbatim
// corpus query exercises that fail-site at the pinned TCK tag.
//
// Both rules carry the revisit-on-TCK-bump obligation: when a bump adds a
// corpus query for an authored case's fail-site, the corpus entry replaces the
// authored one (the corpus is always preferred when available).
//
// The dual-invariant `TestMustParseGoldenTwins` (Phase 1, permanent) enforces
// this doctrine mechanically: the negative walk fires on any residual
// Class-A shape-mirror duplication (src-in-corpus AND golden-exists) not
// exempted by `sigDivergentKeepers`; the positive walk asserts that each
// named `goldenTwinKeepers` entry exists in mustParse, has a corpus src, and
// has a golden on disk, catching a TCK bump that DROPS a scenario the pin
// depends on.

// mustParse pairs each read-core query with the exact query.Query Stage 0 must
// produce for it, built via the branch-1 model constructors. The test asserts
// deep equality, so a parser change that shifts the shape must update this
// hand-built expectation deliberately — there is no -update escape hatch.
// oneBranch wraps a single part (and query-wide parameters) into the
// one-branch/one-part Query shape the read-core (WITH-free, UNION-free) queries
// lower to. The Stage-4 nesting is always present even for the flat common case.
func oneBranch(part query.Part, params ...query.Parameter) query.Query {
	q := query.Query{Branches: []query.Branch{{Parts: []query.Part{part}}}}
	if len(params) > 0 {
		q.Parameters = params
	}
	return q
}

// oneWriteBranch is the Stage-12 write-side companion to oneBranch: the same
// one-branch/one-part shape, with StatementKind set to StatementWrite. Every
// Stage-12 mustParse pin exercising a write clause uses this helper so a pin
// asserts on the statement-kind axis end-to-end.
func oneWriteBranch(part query.Part, params ...query.Parameter) query.Query {
	q := oneBranch(part, params...)
	q.StatementKind = query.StatementWrite
	return q
}

// withAggregateTrailingWhere is the two-part model BOTH halves of the gqlc-dvd1
// pair pin expect — `MATCH (a:Post) WITH count(a) AS c WHERE c <cmp> RETURN c`.
// It is a function rather than a var because each caller mutates its own copy's
// Parameters, and the whole point of the pair is that nothing ELSE differs
// between the literal and parameterised forms. Two hand-written literals could
// drift apart and the pin would still pass; one constructor cannot.
func withAggregateTrailingWhere() query.Query {
	return query.Query{Branches: []query.Branch{{Parts: []query.Part{
		{
			Bindings: []query.Binding{must(query.NewNodeBinding("a", graph.LabelSet{"Post"}))},
			Returns: []query.ReturnItem{
				{Name: "c", Value: query.NewAggregateProjection(
					query.AggCount, []query.Ref{{Variable: "a"}}, false, query.TypeInt{},
				)},
			},
		},
		{
			Returns: []query.ReturnItem{
				{Name: "c", Value: query.NewRefProjection(query.Ref{Variable: "c"}, query.TypeInt{})},
			},
		},
	}}}}
}

var mustParse = map[string]struct {
	src  string
	want query.Query
	// sigs is Stage 14: per-pin procedure signatures the parser needs to
	// resolve CALL clauses in `src`. Empty (nil) for every pre-Stage-14
	// pin — the parser is constructed with no options, matching the
	// pre-Stage-14 behaviour for queries without CALL.
	sigs []procsig.Signature
}{
	// ReturnSkipLimit2 [10] "Negative parameter for LIMIT should fail" —
	// verbatim TCK query. The TCK asserts a runtime NegativeIntegerArgument
	// (parameter _limit = -1), which is out of scope for a parser; the query
	// parses fine and that's what we pin: LIMIT $p is a clause-slot-typed
	// parameter use carrying one Use = ClauseSlotUse{Limit}.
	"limit parameter": {
		src: "MATCH (p:Person)\nRETURN p.name AS name\nLIMIT $_limit",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("p", graph.LabelSet{"Person"})),
			},
			Returns: []query.ReturnItem{
				{Name: "name", Value: query.NewRefProjection(query.Ref{Variable: "p", Property: "name"}, query.TypeUnknown{})},
			},
		}, query.Parameter{Name: "_limit", Uses: []query.Use{
			query.NewClauseSlotUse(query.ClauseSlotLimit),
		}}),
	},
	// ay9 spec §2.2 — two OPTIONAL MATCH clauses mint distinct group ids: a
	// takes the first clause's group 1, b the second clause's group 2. A group
	// per clause (not per query-wide OPTIONAL region) is what lets the
	// resolver's group-closure demotion discriminate a proven clause from an
	// unproven one.
	"two optional matches mint distinct groups": {
		src: "OPTIONAL MATCH (a)\nOPTIONAL MATCH (b)\nRETURN a, b",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNullableNodeBindingInGroup("a", nil, 1)),
				must(query.NewNullableNodeBindingInGroup("b", nil, 2)),
			},
			Returns: []query.ReturnItem{
				{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
				{Name: "b", Value: query.NewRefProjection(query.Ref{Variable: "b"}, query.TypeNode{})},
			},
		}),
	},
	// ay9 spec §3.3 — group ids are query-scoped, not per-Part: the counter
	// does not reset at the WITH boundary, so Part 1's OPTIONAL clause mints
	// group 2, not a colliding "group 1 of Part 1". Query-scoped ids keep a
	// future cross-Part carry well-defined without re-minting.
	"optional group ids span parts without reset": {
		src: "OPTIONAL MATCH (a)\nWITH a\nOPTIONAL MATCH (b)\nRETURN a, b",
		want: query.Query{
			Branches: []query.Branch{{Parts: []query.Part{
				{
					Bindings: []query.Binding{
						must(query.NewNullableNodeBindingInGroup("a", nil, 1)),
					},
					Returns: []query.ReturnItem{
						{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
					},
				},
				{
					Bindings: []query.Binding{
						must(query.NewNullableNodeBindingInGroup("b", nil, 2)),
					},
					Returns: []query.ReturnItem{
						{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
						{Name: "b", Value: query.NewRefProjection(query.Ref{Variable: "b"}, query.TypeNode{})},
					},
				},
			}}},
		},
	},
	// 5xg spec §5.1.1 — a required (non-OPTIONAL) bare re-reference of an
	// OPTIONAL-introduced node sets the referencedInRequiredBarePattern flag
	// on the existing binding at mergeBinding's merge arm. `a` and the
	// anonymous edge stay flag-false: only `b` is bare-re-referenced (the
	// second MATCH's element has no adjacent chain).
	"required bare re-reference sets flag on optional node": {
		src: "OPTIONAL MATCH (a)-[:R]->(b)\nMATCH (b)\nRETURN b",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNullableNodeBindingInGroup("a", nil, 1)),
				must(query.NewNullableEdgeBindingInGroup("", graph.LabelSet{"R"},
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					true,
					1,
				)),
				markBareRefNode(must(query.NewNullableNodeBindingInGroup("b", nil, 1))),
			},
			Returns: []query.ReturnItem{
				{Name: "b", Value: query.NewRefProjection(query.Ref{Variable: "b"}, query.TypeNode{})},
			},
		}),
	},
	// 5xg spec §5.1.2 — kill-probe: a required chain re-reference (b at the
	// head of `-[:S]->(c)`) has an adjacent edge on its right, so `bare` is
	// false at the merge site and the flag is NOT set. The existing R4
	// endpoint-witnessing already demotes `b` via the required :S edge; the
	// 5xg axis stays out of the way. This pin fails loudly if the parser
	// misfires the flag on non-bare chain re-references.
	"required chain re-reference does not set bare-ref flag": {
		src: "OPTIONAL MATCH (a)-[:R]->(b)\nMATCH (b)-[:S]->(c)\nRETURN b, c",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNullableNodeBindingInGroup("a", nil, 1)),
				must(query.NewNullableEdgeBindingInGroup("", graph.LabelSet{"R"},
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					true,
					1,
				)),
				// b's flag is NOT set — the second occurrence is chain-headed,
				// not bare (a `-[:S]->` follows it in the same pattern element).
				must(query.NewNullableNodeBindingInGroup("b", nil, 1)),
				must(query.NewEdgeBinding("", graph.LabelSet{"S"},
					must(query.NewVarEndpoint("b")),
					must(query.NewVarEndpoint("c")),
					true,
				)),
				must(query.NewNodeBinding("c", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "b", Value: query.NewRefProjection(query.Ref{Variable: "b"}, query.TypeNode{})},
				{Name: "c", Value: query.NewRefProjection(query.Ref{Variable: "c"}, query.TypeNode{})},
			},
		}),
	},
	// 0kq §6.1.1 — a required (non-OPTIONAL) chain re-reference of an
	// OPTIONAL-introduced edge variable sets referencedInRequiredChain on the
	// existing binding. `r` is introduced in the OPTIONAL clause and then appears
	// again as the edge variable in a required MATCH chain: the flag must be true.
	"required chain re-reference sets flag on optional edge": {
		src: "OPTIONAL MATCH (a)-[r:R]->(b)\nMATCH (c)-[r]->(d)\nRETURN r",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNullableNodeBindingInGroup("a", nil, 1)),
				markChainRefEdge(must(query.NewNullableEdgeBindingInGroup("r", graph.LabelSet{"R"},
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					true,
					1,
				))),
				must(query.NewNullableNodeBindingInGroup("b", nil, 1)),
				must(query.NewNodeBinding("c", nil)),
				must(query.NewNodeBinding("d", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "r", Value: query.NewRefProjection(query.Ref{Variable: "r"}, query.TypeEdge{})},
			},
		}),
	},
	// 0kq §6.1.2 — kill-probe: a single OPTIONAL MATCH with no re-reference
	// leaves referencedInRequiredChain false. The flag must stay false when the
	// edge variable appears in only one clause.
	"optional-only edge has chain-ref flag false": {
		src: "OPTIONAL MATCH (a)-[r:R]->(b)\nRETURN r",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNullableNodeBindingInGroup("a", nil, 1)),
				must(query.NewNullableEdgeBindingInGroup("r", graph.LabelSet{"R"},
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					true,
					1,
				)),
				must(query.NewNullableNodeBindingInGroup("b", nil, 1)),
			},
			Returns: []query.ReturnItem{
				{Name: "r", Value: query.NewRefProjection(query.Ref{Variable: "r"}, query.TypeEdge{})},
			},
		}),
	},
	// 0kq §6.1.3 — kill-probe: an edge variable re-referenced in a second
	// OPTIONAL MATCH clause must NOT set the flag — the witness is optional,
	// so it does not prove r is non-null.
	"optional chain re-reference does not set chain-ref flag": {
		src: "OPTIONAL MATCH (a)-[r:R]->(b)\nOPTIONAL MATCH (c)-[r]->(d)\nRETURN r",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNullableNodeBindingInGroup("a", nil, 1)),
				must(query.NewNullableEdgeBindingInGroup("r", graph.LabelSet{"R"},
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					true,
					1,
				)),
				must(query.NewNullableNodeBindingInGroup("b", nil, 1)),
				must(query.NewNullableNodeBindingInGroup("c", nil, 2)),
				must(query.NewNullableNodeBindingInGroup("d", nil, 2)),
			},
			Returns: []query.ReturnItem{
				{Name: "r", Value: query.NewRefProjection(query.Ref{Variable: "r"}, query.TypeEdge{})},
			},
		}),
	},
	// Stage 3 — canonical aggregate. count(*) is the degenerate aggregate: the
	// count-star atom, AggCount with no referenced bindings (it counts rows, not a
	// binding). Column name is the verbatim text "count(*)". The aggregate kind is
	// carried because it changes result cardinality (spec §4); the function's
	// identity below the boundary is not. Stage 10 upgrades the result type from
	// TypeUnknown to TypeInt — count returns an integer by openCypher spec.
	"count star aggregate": {
		src: "MATCH (n)\nRETURN count(*)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("n", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "count(*)", Value: query.NewAggregateProjection(query.AggCount, nil, false, query.TypeInt{})},
			},
		}),
	},
	// Stage 3 — RETURN *. The query-level wildcard over in-scope bindings: the
	// honest schema-agnostic representation is ReturnsAll, with Returns empty (the
	// two are mutually exclusive at Stage 3, spec §3). The resolver expands * to
	// the in-scope bindings; the parser records "every in-scope
	// binding" without guessing the column list.
	"return all": {
		src: "MATCH (n)\nRETURN *",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("n", nil)),
			},
			ReturnsAll: true,
		}),
	},
	// Stage 4 — canonical WITH chain carrying a whole entity. Two parts in one
	// branch: part 1 binds a and its WITH projects the bare variable a (a
	// whole-entity RefProjection, empty Property — the resolver chases it back to
	// the binding); part 2 has no bindings of its own and RETURNs a, which
	// resolves against the name part 1 exported. The bare-variable WITH item's
	// name is the variable itself ("a").
	"with chain whole entity": {
		src: "MATCH (a)\nWITH a\nRETURN a",
		want: query.Query{
			Branches: []query.Branch{{Parts: []query.Part{
				{
					Bindings: []query.Binding{must(query.NewNodeBinding("a", nil))},
					Returns: []query.ReturnItem{
						{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
					},
				},
				{
					Returns: []query.ReturnItem{
						{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
					},
				},
			}}},
		},
	},
	// Stage 4 — canonical value-projecting WITH chain. WITH a.name AS n exports
	// the scalar name n (a RefProjection with a non-empty Property); part 2 RETURNs
	// n, resolving against the exported alias. The item's name is the AS alias.
	"with chain value projection": {
		src: "MATCH (a)\nWITH a.name AS n\nRETURN n",
		want: query.Query{
			Branches: []query.Branch{{Parts: []query.Part{
				{
					Bindings: []query.Binding{must(query.NewNodeBinding("a", nil))},
					Returns: []query.ReturnItem{
						{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "a", Property: "name"}, query.TypeUnknown{})},
					},
				},
				{
					Returns: []query.ReturnItem{
						// n is imported from part 1's WITH a.name AS n — a scalar
						// property lookup, so its Stage-6 result type is TypeUnknown
						// (the schema owns property typing, ADR 0003). The listener
						// looks up the imported name's type from part 1's exported
						// projection map.
						{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeUnknown{})},
					},
				},
			}}},
		},
	},
	// Stage 4 — canonical two-branch UNION (distinct). Each branch is one part
	// with its own binding; Combinators has one entry, UnionDistinct. The branches
	// are recorded verbatim in source order — the parser does not pre-pick branch 0
	// as the result-naming branch (that is the resolver's rule, spec §3).
	"union two branches": {
		src: "MATCH (a)\nRETURN a\nUNION\nMATCH (b)\nRETURN b",
		want: query.Query{
			Branches: []query.Branch{
				{Parts: []query.Part{{
					Bindings: []query.Binding{must(query.NewNodeBinding("a", nil))},
					Returns: []query.ReturnItem{
						{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
					},
				}}},
				{Parts: []query.Part{{
					Bindings: []query.Binding{must(query.NewNodeBinding("b", nil))},
					Returns: []query.ReturnItem{
						{Name: "b", Value: query.NewRefProjection(query.Ref{Variable: "b"}, query.TypeNode{})},
					},
				}}},
			},
			Combinators: []query.UnionKind{query.UnionDistinct},
		},
	},
	// gqlc-qcc — UNION branch attribution on Uses (ADR 0008 amendment
	// 2026-07-12). One shared parameter with a Use in each branch: the first
	// mines at (part 0, branch 0); the second, behind branch 1's WITH, at
	// (part 1, branch 1). Pins addParameterUse's currentBranchIndex stamping —
	// the resolver routes each Use to its branch's scope table by this
	// coordinate, so a regression here silently mis-witnesses UNION parameters.
	"union param branch attribution": {
		src: "MATCH (a) WHERE a.title = $p\nRETURN a\nUNION\nMATCH (b)\nWITH b\nMATCH (c) WHERE c.name = $p\nRETURN c",
		want: query.Query{
			Branches: []query.Branch{
				{Parts: []query.Part{{
					Bindings: []query.Binding{must(query.NewNodeBinding("a", nil))},
					Returns: []query.ReturnItem{
						{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
					},
				}}},
				{Parts: []query.Part{
					{
						Bindings: []query.Binding{must(query.NewNodeBinding("b", nil))},
						Returns: []query.ReturnItem{
							{Name: "b", Value: query.NewRefProjection(query.Ref{Variable: "b"}, query.TypeNode{})},
						},
					},
					{
						Bindings: []query.Binding{must(query.NewNodeBinding("c", nil))},
						Returns: []query.ReturnItem{
							{Name: "c", Value: query.NewRefProjection(query.Ref{Variable: "c"}, query.TypeNode{})},
						},
					},
				}},
			},
			Combinators: []query.UnionKind{query.UnionDistinct},
			Parameters: []query.Parameter{{Name: "p", Uses: []query.Use{
				query.NewPropertyUseAt(query.Ref{Variable: "a", Property: "title"}, 0, 0),
				query.NewPropertyUseAt(query.Ref{Variable: "c", Property: "name"}, 1, 1),
			}}},
		},
	},
	// Stage 6 — canonical IS NULL predicate. "Property null check on non-null
	// node" (Null1 [1] verbatim). n.missing IS NULL is a predicate: result type
	// TypeBool; the sub-expression touches n via the property lookup, so the
	// ExprProjection carries one Ref. The literal-null lookup and property lookup
	// on the same expression yields a single Ref to n.
	"is null in return": {
		src: "MATCH (n)\nRETURN n.missing IS NULL",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n.missing IS NULL", Value: query.NewExprProjection(
					[]query.Ref{{Variable: "n", Property: "missing"}},
					query.TypeBool{},
				)},
			},
		}),
	},
	// Stage 6 — arithmetic over a projection: RETURN n.num + 1. Reclassified
	// from a mustReject (former ErrUnsupportedProjection fail-site pre-Stage-6).
	// The addition of an unknown-typed property lookup and an int literal
	// collapses to TypeUnknown under promoteArith (unknown propagates), and
	// the ref to n.num is mined for referential integrity.
	"arithmetic over projection": {
		src: "MATCH (n)\nRETURN n.num + 1",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n.num + 1", Value: query.NewExprProjection(
					[]query.Ref{{Variable: "n", Property: "num"}},
					query.TypeUnknown{},
				)},
			},
		}),
	},
	// Stage 6 — unary-signed projection: RETURN -n.num. Reclassified from a
	// mustReject. A leading sign does not change the operand's arithmetic type;
	// but n.num types as TypeUnknown (property lookup), so the result is
	// TypeUnknown. The ref carries the property.
	"unary-signed projection": {
		src: "MATCH (n)\nRETURN -n.num",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "-n.num", Value: query.NewExprProjection(
					[]query.Ref{{Variable: "n", Property: "num"}},
					query.TypeUnknown{},
				)},
			},
		}),
	},
	// Stage 6 — canonical list literal. A list of integer literals types as
	// TypeList(TypeInt); no bindings are touched.
	"list literal in return": {
		src: "RETURN [1, 2, 3]",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "[1, 2, 3]", Value: query.NewExprProjection(nil, query.NewTypeList(query.TypeInt{}))},
			},
		}),
	},
	// Stage 6 — parameter inside a rich projection: RETURN $x. Authored to
	// pin the spec §4 "no parameter is silently dropped" rule at projection
	// position. A bare-$p RETURN is a rich shape (the projection classifier
	// falls through to the rich typer), so $x is recorded as an ExprUse on
	// the parameter — enclosingType is TypeUnknown (parameter's own type is
	// below the boundary at parse time) and position is projection.
	"return bare param": {
		src: "RETURN $x",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "$x", Value: query.NewExprProjection(nil, query.TypeUnknown{})},
			},
		}, query.Parameter{Name: "x", Uses: []query.Use{
			query.NewExprUse(query.TypeUnknown{}, query.ExprInProjection),
		}}),
	},
	// Stage 6 — parameter inside a rich arithmetic projection: RETURN a.n + $delta.
	// mineComparisons doesn't fire (no comparison; RETURN never runs
	// mineWhere), so the pair miner does not touch $delta. The rich typer
	// records $delta as an ExprUse{enclosingType=TypeUnknown (a.n propagates
	// unknown), ExprInProjection}. The ref a.n is mined for referential
	// integrity.
	"return rich param": {
		src: "MATCH (a)\nRETURN a.n + $delta",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("a", nil))},
			Returns: []query.ReturnItem{
				{Name: "a.n + $delta", Value: query.NewExprProjection(
					[]query.Ref{{Variable: "a", Property: "n"}},
					query.TypeUnknown{},
				)},
			},
		}, query.Parameter{Name: "delta", Uses: []query.Use{
			query.NewExprUse(query.TypeUnknown{}, query.ExprInProjection),
		}}),
	},
	// Stage 6 — parameter inside a rich WHERE predicate: a.n + $x > 5. The
	// pair miner catches neither `a.n + $x` (arithmetic, not bare) nor `5`
	// (literal) as a var.prop-vs-$p pair, so $x falls through to the rich
	// typer and records an ExprUse{enclosingType=TypeBool (the > predicate),
	// ExprInPredicate}. The reviewer flagged this as a should-fix: spec §4
	// commits to WHERE-side ExprUse.
	"where rich param": {
		src: "MATCH (a)\nWHERE a.n + $x > 5\nRETURN a",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("a", nil))},
			Returns: []query.ReturnItem{
				{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
			},
		}, query.Parameter{Name: "x", Uses: []query.Use{
			query.NewExprUse(query.TypeBool{}, query.ExprInPredicate),
		}}),
	},
	// Stage 6 — parameter directly inside a list literal in RETURN:
	// RETURN [1, $x, 3]. The rich typer walks each element expression via
	// listLiteralType, so $x is visited under typeAtom and mined into
	// exprParams. Element types diverge (int, unknown from param, int) →
	// list<unknown>. The parameter records an ExprUse against that list
	// type at ExprInProjection.
	"return list literal with param": {
		src: "RETURN [1, $x, 3]",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "[1, $x, 3]", Value: query.NewExprProjection(nil,
					query.NewTypeList(query.TypeUnknown{}))},
			},
		}, query.Parameter{Name: "x", Uses: []query.Use{
			query.NewExprUse(query.NewTypeList(query.TypeUnknown{}), query.ExprInProjection),
		}}),
	},
	// Stage 6 — CASE WHEN … THEN … ELSE … END. Pins that WHEN predicates
	// contribute refs only, never arm-type: the boolean WHEN is walked but
	// its type is not unified with the value-producing arms. THEN 'a' and
	// ELSE 'b' both type as TypeString, so the CASE types as TypeString
	// (not TypeUnknown, which is what happens if a boolean WHEN sneaks
	// into arm-type unification).
	"case when-then-else types by arms only": {
		src: "RETURN CASE WHEN true THEN 'a' ELSE 'b' END",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "CASE WHEN true THEN 'a' ELSE 'b' END", Value: query.NewExprProjection(nil, query.TypeString{})},
			},
		}),
	},
	// Stage 4 — UNION ALL variant. Same two-branch shape; the combinator is
	// UnionAll (the ALL token is present), the cardinality-preserving join.
	"union all two branches": {
		src: "MATCH (a)\nRETURN a\nUNION ALL\nMATCH (b)\nRETURN b",
		want: query.Query{
			Branches: []query.Branch{
				{Parts: []query.Part{{
					Bindings: []query.Binding{must(query.NewNodeBinding("a", nil))},
					Returns: []query.ReturnItem{
						{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
					},
				}}},
				{Parts: []query.Part{{
					Bindings: []query.Binding{must(query.NewNodeBinding("b", nil))},
					Returns: []query.ReturnItem{
						{Name: "b", Value: query.NewRefProjection(query.Ref{Variable: "b"}, query.TypeNode{})},
					},
				}}},
			},
			Combinators: []query.UnionKind{query.UnionAll},
		},
	},
	// Stage 7 — bare temporal constructor at RETURN. date('2024-01-01') is a
	// bare-atom function invocation, so the projection is a FuncProjection
	// (no ExprProjection promotion); Stage 7's constructor lookup widens the
	// FuncProjection's Type() to TypeDate (Stage 7 spec §4).
	"return date constructor": {
		src: "RETURN date('2024-01-01') AS d",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "d", Value: query.NewFuncProjection(nil, query.TypeDate{})},
			},
		}),
	},
	// Stage 7 — bare duration constructor. Same shape as the date pin above;
	// the duration name maps to TypeDuration.
	"return duration constructor": {
		src: "RETURN duration('P1D') AS d",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "d", Value: query.NewFuncProjection(nil, query.TypeDuration{})},
			},
		}),
	},
	// Stage 7 — temporal arithmetic: date + duration → date. Not a bare
	// atom (arithmetic), so falls through to the rich classifier's
	// ExprProjection. The rich typer types the LHS via the constructor
	// lookup (TypeDate), the RHS likewise (TypeDuration), and promoteAddSub
	// yields TypeDate. Both function invocations mine no refs (literal args
	// only).
	"return date plus duration": {
		src: "RETURN date() + duration('P1D') AS d",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "d", Value: query.NewExprProjection(nil, query.TypeDate{})},
			},
		}),
	},
	// Stage 7 — duration times a scalar: duration * int → duration. Rich
	// classifier route; promoteMulDiv yields TypeDuration.
	"return duration times scalar": {
		src: "RETURN duration('P1D') * 3 AS d",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "d", Value: query.NewExprProjection(nil, query.TypeDuration{})},
			},
		}),
	},
	// Stage 7 — property lookup on a temporally-typed atom. The
	// typeNonArithmetic property-lookup arm collapses to TypeUnknown
	// (accessor result type is schema-owned; Stage 7 spec §3), matching
	// the Stage-6 posture for property lookups. Not a bare-atom shape
	// (a property lookup on a function call), so the projection is an
	// ExprProjection. No bindings, no refs.
	"return temporal accessor": {
		src: "RETURN date().year AS y",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "y", Value: query.NewExprProjection(nil, query.TypeUnknown{})},
			},
		}),
	},
	// Stage 7 — namespaced constructor: duration.between(t1, t2) yields
	// TypeDuration. Bare-atom shape (a single function invocation atom),
	// so it is a FuncProjection carrying the temporal type. Every argument
	// is a bare literal, so no refs are mined.
	"return duration between": {
		src: "RETURN duration.between('P1D', 'P2D') AS d",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "d", Value: query.NewFuncProjection(nil, query.TypeDuration{})},
			},
		}),
	},
	// gqlc-v5t — elementId(node) is a builtin scalar function whose
	// grammar-level result type is string. The bare-atom projection is a
	// FuncProjection whose refs mine the node binding and whose Type()
	// widens from TypeUnknown to TypeString. Enables ADR 0010 D3's
	// identity pattern (RETURN p, elementId(p) AS id) to render as a
	// typed Row field in generated code.
	"return elementId on node": {
		src: "MATCH (p)\nRETURN elementId(p) AS id",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("p", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "id", Value: query.NewFuncProjection([]query.Ref{{Variable: "p"}}, query.TypeString{})},
			},
		}),
	},
	// gqlc-v5t — elementId(edge) is the twin of the node case: same
	// builtin, same string result. Pins that the arg-kind widening does
	// not accidentally require node-ness.
	"return elementId on edge": {
		src: "MATCH ()-[r]->()\nRETURN elementId(r) AS id",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewEdgeBinding("r", nil,
					query.NewInlineEndpoint(nil),
					query.NewInlineEndpoint(nil),
					true,
				)),
			},
			Returns: []query.ReturnItem{
				{Name: "id", Value: query.NewFuncProjection([]query.Ref{{Variable: "r"}}, query.TypeString{})},
			},
		}),
	},
	// gqlc-v5t — id(node) is the second table entry, same shape as
	// elementId but returning TypeInt (the deprecated-but-still-valid
	// integer identity). Two-entry coverage proves the mechanism is
	// generic, not glued to a single builtin.
	"return id on node": {
		src: "MATCH (p)\nRETURN id(p) AS pid",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("p", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "pid", Value: query.NewFuncProjection([]query.Ref{{Variable: "p"}}, query.TypeInt{})},
			},
		}),
	},
	// gqlc-v5t — elementId on a property lookup falls through to the
	// honest TypeUnknown. The property-lookup atom refType returns
	// TypeUnknown at the parser boundary (schema-owned), so the builtin
	// table's arg-shape check does not match — the projection carries
	// TypeUnknown, matching the pre-widening posture for every non-
	// entity argument.
	"return elementId on property is unknown": {
		src: "MATCH (p)\nRETURN elementId(p.id) AS x",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("p", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "x", Value: query.NewFuncProjection([]query.Ref{{Variable: "p", Property: "id"}}, query.TypeUnknown{})},
			},
		}),
	},
	// gqlc-v5t — elementId used inside a rich expression exercises the
	// typing.typeAtom builtin-widening arm (the counterpart to
	// classifyFunction's arm). string + string promotes to string via
	// promoteBase; the outer projection is an ExprProjection whose
	// result type is TypeString and whose refs mine the node binding
	// once. Pins that the two call sites cannot disagree on the same
	// builtin.
	"return elementId concatenated with literal": {
		src: "MATCH (p)\nRETURN elementId(p) + '-suffix' AS x",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("p", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "x", Value: query.NewExprProjection([]query.Ref{{Variable: "p"}}, query.TypeString{})},
			},
		}),
	},
	// gqlc-v5t — a namespaced call whose bare tail is `elementid`
	// (`foo.elementid(p)`) must NOT match the builtin table; the
	// namespaced-name gate on `functionName` is what makes shadowing
	// impossible. Pin so a future functionName refactor cannot silently
	// unshadow the table.
	"return namespaced elementId does not match builtin": {
		src: "MATCH (p)\nRETURN foo.elementid(p) AS x",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("p", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "x", Value: query.NewFuncProjection([]query.Ref{{Variable: "p"}}, query.TypeUnknown{})},
			},
		}),
	},
	// Stage 7 — temporal-point minus duration → temporal-point. Spec §1's
	// subtraction rule is one-way (temporal - duration is legal; the
	// commutation is not). Rich classifier route, ExprProjection.
	"return date minus duration": {
		src: "RETURN date() - duration('P1D') AS d",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "d", Value: query.NewExprProjection(nil, query.TypeDate{})},
			},
		}),
	},
	// Stage 7 — duration minus duration → duration. Spec §1 rule table
	// commits the same-kind subtraction as duration-producing.
	"return duration minus duration": {
		src: "RETURN duration('P1D') - duration('PT1H') AS d",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "d", Value: query.NewExprProjection(nil, query.TypeDuration{})},
			},
		}),
	},
	// Stage 7 — duration divided by a scalar → duration. Spec §1 commits
	// division only with duration on the left; the reverse is TypeUnknown
	// (see the reject pin below).
	"return duration divided by scalar": {
		src: "RETURN duration('P1D') / 3 AS d",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "d", Value: query.NewExprProjection(nil, query.TypeDuration{})},
			},
		}),
	},
	// Stage 7 — duration - <temporal-point> is out of scope of the spec's
	// rule table (subtraction is one-way; there is no "duration - date"
	// legal in openCypher, and inventing a concrete type here would be
	// strictly worse than the honest TypeUnknown a schema-driven resolver
	// can upgrade). Rich classifier route, TypeUnknown result.
	"return duration minus date is unknown": {
		src: "RETURN duration('P1D') - date() AS d",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "d", Value: query.NewExprProjection(nil, query.TypeUnknown{})},
			},
		}),
	},
	// Stage 7 — scalar divided by a duration is out of scope of the spec's
	// rule table (division is one-way; number / duration has no committed
	// result type and is left honestly TypeUnknown).
	"return scalar divided by duration is unknown": {
		src: "RETURN 3 / duration('P1D') AS d",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "d", Value: query.NewExprProjection(nil, query.TypeUnknown{})},
			},
		}),
	},
	// Stage 8 — named path projected. `MATCH p = (a)-[r]->(b) RETURN p`: the
	// pattern element is collected as three bindings (a, r, b) in textual
	// order; the named path adds a PathBinding whose members list the three
	// variable names in order. The RETURN item's type is TypePath — the
	// resolver reads the path variable's members via the binding.
	"named path projected": {
		src: "MATCH p = (a)-[r]->(b)\nRETURN p",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("a", nil)),
				must(query.NewEdgeBinding("r", nil,
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					true,
				)),
				must(query.NewNodeBinding("b", nil)),
				must(query.NewPathBinding("p", []query.PathMember{
					must(query.NewNamedNodeMember("a")),
					must(query.NewNamedEdgeMember("r")),
					must(query.NewNamedNodeMember("b")),
				})),
			},
			Returns: []query.ReturnItem{
				{Name: "p", Value: query.NewRefProjection(query.Ref{Variable: "p"}, query.TypePath{})},
			},
		}),
	},
	// Stage 8 — named path over an anonymous edge. `MATCH p = (a)-[]-(b)`:
	// the anonymous edge is a binding of its own (C1) but has no user-given
	// name, so it surfaces on the PathBinding as an AnonEdgeMember — no
	// name, no byVar collision (§1.2).
	"named path over anonymous edge": {
		src: "MATCH p = (a)-[]-(b)\nRETURN p",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("a", nil)),
				must(query.NewEdgeBinding("", nil,
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					false,
				)),
				must(query.NewNodeBinding("b", nil)),
				must(query.NewPathBinding("p", []query.PathMember{
					must(query.NewNamedNodeMember("a")),
					query.AnonEdgeMember{},
					must(query.NewNamedNodeMember("b")),
				})),
			},
			Returns: []query.ReturnItem{
				{Name: "p", Value: query.NewRefProjection(query.Ref{Variable: "p"}, query.TypePath{})},
			},
		}),
	},
	// Stage 8 (fix round) — the B1 collision case: a user pattern binds a
	// node named literally `__anon_edge_0` (a legal oC_SymbolicName) and the
	// path also contains anonymous edges. Under the pre-fix string-only
	// members, the user's node name and the synthetic edge name both
	// occupied the byVar namespace on the members list; the tagged sum
	// makes the collision unrepresentable — the user's node is a
	// NamedNodeMember(__anon_edge_0), the anonymous edges are
	// AnonEdgeMember{} slots, and byVar lookup on either is unambiguous.
	"named path with user variable named __anon_edge_0": {
		src: "MATCH p = (__anon_edge_0)-[]-(b)-[]-(c)\nRETURN p",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("__anon_edge_0", nil)),
				must(query.NewEdgeBinding("", nil,
					must(query.NewVarEndpoint("__anon_edge_0")),
					must(query.NewVarEndpoint("b")),
					false,
				)),
				must(query.NewNodeBinding("b", nil)),
				must(query.NewEdgeBinding("", nil,
					must(query.NewVarEndpoint("b")),
					must(query.NewVarEndpoint("c")),
					false,
				)),
				must(query.NewNodeBinding("c", nil)),
				must(query.NewPathBinding("p", []query.PathMember{
					must(query.NewNamedNodeMember("__anon_edge_0")),
					query.AnonEdgeMember{},
					must(query.NewNamedNodeMember("b")),
					query.AnonEdgeMember{},
					must(query.NewNamedNodeMember("c")),
				})),
			},
			Returns: []query.ReturnItem{
				{Name: "p", Value: query.NewRefProjection(query.Ref{Variable: "p"}, query.TypePath{})},
			},
		}),
	},
	// Stage 8 (fix round) — the SF1 shape-faithful case: a chain with an
	// anonymous intermediate node `-()- ` inside a named path records an
	// AnonNodeMember{} at its position, so the members slice has five
	// entries for a 5-element chain instead of silently dropping the
	// middle node to 4. Every binding the pattern emits is still there
	// (a, edge, edge, b), but the path shape is now reconstructable from
	// the members list alone (§1.2).
	"named path with anonymous intermediate node": {
		src: "MATCH p = (a)-[]-()-[]-(b)\nRETURN p",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("a", nil)),
				must(query.NewEdgeBinding("", nil,
					must(query.NewVarEndpoint("a")),
					query.NewInlineEndpoint(nil),
					false,
				)),
				must(query.NewEdgeBinding("", nil,
					query.NewInlineEndpoint(nil),
					must(query.NewVarEndpoint("b")),
					false,
				)),
				must(query.NewNodeBinding("b", nil)),
				must(query.NewPathBinding("p", []query.PathMember{
					must(query.NewNamedNodeMember("a")),
					query.AnonEdgeMember{},
					query.AnonNodeMember{},
					query.AnonEdgeMember{},
					must(query.NewNamedNodeMember("b")),
				})),
			},
			Returns: []query.ReturnItem{
				{Name: "p", Value: query.NewRefProjection(query.Ref{Variable: "p"}, query.TypePath{})},
			},
		}),
	},
	// Stage 8 — variable-length edge, bare `[*]`. The edge binding carries a
	// non-nil Hops with both bounds nil; the RETURN item's type is
	// list<edge>, computed by refType when the ref names a var-length edge.
	"var-length edge unbounded": {
		src: "MATCH (a)-[r*]->(b)\nRETURN r",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("a", nil)),
				must(query.NewVarLengthEdgeBinding("r", nil,
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					true,
					must(query.NewEdgeHops(nil, nil)),
				)),
				must(query.NewNodeBinding("b", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "r", Value: query.NewRefProjection(query.Ref{Variable: "r"}, query.NewTypeList(query.TypeEdge{}))},
			},
		}),
	},
	// Stage 8 — variable-length edge, bounded `[*1..3]`.
	"var-length edge bounded": {
		src: "MATCH (a)-[r*1..3]->(b)\nRETURN r",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("a", nil)),
				must(query.NewVarLengthEdgeBinding("r", nil,
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					true,
					must(query.NewEdgeHops(new(1), new(3))),
				)),
				must(query.NewNodeBinding("b", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "r", Value: query.NewRefProjection(query.Ref{Variable: "r"}, query.NewTypeList(query.TypeEdge{}))},
			},
		}),
	},
	// Stage 8 — variable-length undirected edge `-[*]-`. Pins the
	// composition of the Stage-5 direction axis and the Stage-8 hop axis:
	// both are recorded independently on the binding.
	"var-length edge undirected": {
		src: "MATCH (a)-[r*]-(b)\nRETURN r",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("a", nil)),
				must(query.NewVarLengthEdgeBinding("r", nil,
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					false,
					must(query.NewEdgeHops(nil, nil)),
				)),
				must(query.NewNodeBinding("b", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "r", Value: query.NewRefProjection(query.Ref{Variable: "r"}, query.NewTypeList(query.TypeEdge{}))},
			},
		}),
	},
	// Stage 8 — multi-type relationship `[r:A|B]`. The two types are recorded
	// on the binding's LabelSet in textual first-appearance order; the
	// resolver forms one candidate EdgeKey per type. The RETURN
	// item still types as TypeEdge (a multi-type edge is still a single-hop
	// edge from the type-interface's perspective; the label-set carries the
	// widened admissible type set).
	"multi-type edge": {
		src: "MATCH (a)-[r:KNOWS|LOVES]->(b)\nRETURN r",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("a", nil)),
				must(query.NewEdgeBinding("r", graph.LabelSet{"KNOWS", "LOVES"},
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					true,
				)),
				must(query.NewNodeBinding("b", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "r", Value: query.NewRefProjection(query.Ref{Variable: "r"}, query.TypeEdge{})},
			},
		}),
	},
	// Stage 8 — named path over a var-length anonymous edge. Combines every
	// axis: the path binds three members (a, anonymous edge, b), the middle
	// member is a var-length anonymous edge with bounded hops, and the
	// RETURN item's type is TypePath.
	"named path over var-length anonymous edge": {
		src: "MATCH p = (a)-[*1..3]->(b)\nRETURN p",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("a", nil)),
				must(query.NewVarLengthEdgeBinding("", nil,
					must(query.NewVarEndpoint("a")),
					must(query.NewVarEndpoint("b")),
					true,
					must(query.NewEdgeHops(new(1), new(3))),
				)),
				must(query.NewNodeBinding("b", nil)),
				must(query.NewPathBinding("p", []query.PathMember{
					must(query.NewNamedNodeMember("a")),
					query.AnonEdgeMember{},
					must(query.NewNamedNodeMember("b")),
				})),
			},
			Returns: []query.ReturnItem{
				{Name: "p", Value: query.NewRefProjection(query.Ref{Variable: "p"}, query.TypePath{})},
			},
		}),
	},
	// Stage 9 — UNWIND of a list of lists (double unwind, Unwind1 [7]'s
	// first UNWIND). WITH exports `lol` as list<list<int>>, so the
	// UnwindBinding for `x` records element type list<int>. Nested
	// element types compose through TypeList.
	"unwind list of lists": {
		src: "WITH [[1, 2, 3], [4, 5, 6]] AS lol\nUNWIND lol AS x\nRETURN x",
		want: query.Query{
			Branches: []query.Branch{{Parts: []query.Part{
				{
					Returns: []query.ReturnItem{
						{Name: "lol", Value: query.NewExprProjection(nil, query.NewTypeList(query.NewTypeList(query.TypeInt{})))},
					},
				},
				{
					Bindings: []query.Binding{
						must(query.NewUnwindBinding("x", query.NewTypeList(query.TypeInt{}))),
					},
					Returns: []query.ReturnItem{
						{Name: "x", Value: query.NewRefProjection(query.Ref{Variable: "x"}, query.NewTypeList(query.TypeInt{}))},
					},
				},
			}}},
		},
	},
	// Stage 9 — RETURN ... ORDER BY $p. Retires the last
	// rejectClauseParameter fail-site (an ORDER BY parameter was
	// rejected under Stages 0–8). Under Stage 9 the parameter is
	// recorded as an ExprUse against a TypeUnknown enclosing type
	// (a sort-key contributor's role does not commit to a computed
	// type; the resolver upgrades from the schema) with
	// ExprInProjection position (ORDER BY sits over a projection
	// column). The RETURN item itself is a bare RefProjection.
	"return order by param": {
		src: "MATCH (n)\nRETURN n\nORDER BY $p",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}, query.Parameter{Name: "p", Uses: []query.Use{
			query.NewExprUse(query.TypeUnknown{}, query.ExprInProjection),
		}}),
	},
	// Stage 9 — MATCH-after-UNWIND with a list-of-nodes source: the
	// legitimate reuse path (a WITH collect(n) AS ns yields a
	// list<node>; the subsequent MATCH (m) is a constraint on the
	// already-bound m, not a fresh binding). nameBoundAsUnwind must fire
	// only when the UNWIND element type is node / edge / unknown — a
	// scalar elemType falls through to a byVar collision →
	// ErrVariableKindConflict (see the six mustReject entries below).
	// Stage 10 upgrades the aggregate result: collect(TypeNode) →
	// list<node>, so the UnwindBinding here records elemType TypeNode
	// and the downstream RefProjection on m types as TypeNode — a
	// strict typing improvement end-to-end.
	"unwind of list-of-nodes reused as node match": {
		src: "MATCH (n)\nWITH collect(n) AS ns\nUNWIND ns AS m\nMATCH (m)\nRETURN m",
		want: query.Query{
			Branches: []query.Branch{{Parts: []query.Part{
				{
					Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
					Returns: []query.ReturnItem{
						{Name: "ns", Value: query.NewAggregateProjectionWithAxes(query.AggCollect, []query.Ref{{Variable: "n"}}, false, query.NewTypeList(query.TypeNode{}), true)},
					},
				},
				{
					Bindings: []query.Binding{
						must(query.NewUnwindBinding("m", query.TypeNode{})),
					},
					Returns: []query.ReturnItem{
						{Name: "m", Value: query.NewRefProjection(query.Ref{Variable: "m"}, query.TypeNode{})},
					},
				},
			}}},
		},
	},
	// part-distinct-axis spec §1.9 #4 — RETURN DISTINCT n lifts the projection-
	// body DISTINCT keyword onto Part.Distinct. The projection itself is an
	// ordinary whole-entity RefProjection: DISTINCT deduplicates the row set
	// AFTER projection, so the individual return item is unchanged.
	"return distinct": {
		src: "MATCH (n)\nRETURN DISTINCT n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
			Distinct: true,
		}),
	},
	// part-distinct-axis spec §1.9 #5 — WITH DISTINCT flags the intermediate
	// part it terminates, not the following part. Two parts in one branch:
	// part 1 with Distinct=true and one RefProjection over `a`; part 2 with
	// Distinct=false (zero-valued), an edge binding, and a RefProjection
	// over `b`. Independence of siblings' Distinct axes is the point
	// (spec §1.3).
	"with distinct": {
		src: "MATCH (a)\nWITH DISTINCT a\nMATCH (a)-->(b)\nRETURN b",
		want: query.Query{
			Branches: []query.Branch{{Parts: []query.Part{
				{
					Bindings: []query.Binding{must(query.NewNodeBinding("a", nil))},
					Returns: []query.ReturnItem{
						{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
					},
					Distinct: true,
				},
				{
					Bindings: []query.Binding{
						must(query.NewNodeBinding("a", nil)),
						must(query.NewEdgeBinding("", nil,
							must(query.NewVarEndpoint("a")),
							must(query.NewVarEndpoint("b")),
							true,
						)),
						must(query.NewNodeBinding("b", nil)),
					},
					Returns: []query.ReturnItem{
						{Name: "b", Value: query.NewRefProjection(query.Ref{Variable: "b"}, query.TypeNode{})},
					},
				},
			}}},
		},
	},
	// Stage 10 — collect(TypeNode) → list<node>. The aggregate always yields a
	// list; the element type composes with Stage-6 typing (a bare node ref
	// types as TypeNode).
	// The certificate is minted here and buys nothing, which is the point of
	// pinning it: collect(n) commits list<node>, so there is no TypeUnknown
	// leaf for the resolver to fill and the bit is a true statement about a
	// type nothing will touch. The mint predicate answers a question about
	// the ARGUMENT's shape, deliberately not about whether the answer is
	// useful — a predicate that also read the committed type would have two
	// reasons to say no and no single place to read them.
	"collect node": {
		src: "MATCH (n)\nRETURN collect(n)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "collect(n)", Value: query.NewAggregateProjectionWithAxes(query.AggCollect, []query.Ref{{Variable: "n"}}, false, query.NewTypeList(query.TypeNode{}), true)},
			},
		}),
	},
	// Stage 10 — collect over a property lookup: the element is TypeUnknown
	// (property typing is a schema concern per ADR 0003), so the aggregate
	// types as list<unknown> — never bare TypeUnknown at the outer level,
	// per the "collect always yields a list" invariant (spec §1.2).
	"collect property": {
		src: "MATCH (n)\nRETURN collect(n.name)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "collect(n.name)", Value: query.NewAggregateProjectionWithAxes(query.AggCollect, []query.Ref{{Variable: "n", Property: "name"}}, false, query.NewTypeList(query.TypeUnknown{}), true)},
			},
		}),
	},
	// Stage 10 — sum over a Stage-6 int-typed operand commits: sum(TypeInt)
	// → TypeInt. UNWIND [1,2,3] AS x binds x with elemType TypeInt (Stage 6
	// list typing + Stage 9 UNWIND element extraction).
	"sum over unwind int": {
		src: "UNWIND [1, 2, 3] AS x\nRETURN sum(x)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewUnwindBinding("x", query.TypeInt{}))},
			Returns: []query.ReturnItem{
				{Name: "sum(x)", Value: query.NewAggregateProjection(query.AggSum, []query.Ref{{Variable: "x"}}, false, query.TypeInt{})},
			},
		}),
	},
	// Stage 10 — avg stays honest-Unknown for numeric operands (engine-
	// dependent whether it returns int or float; the resolver upgrades from
	// the schema).
	"avg over unwind int": {
		src: "UNWIND [1, 2, 3] AS x\nRETURN avg(x)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewUnwindBinding("x", query.TypeInt{}))},
			Returns: []query.ReturnItem{
				{Name: "avg(x)", Value: query.NewAggregateProjection(query.AggAvg, []query.Ref{{Variable: "x"}}, false, query.TypeUnknown{})},
			},
		}),
	},
	// Stage 10 — min over a Stage-6 string-typed operand commits to the
	// operand type (min/max are order-preserving; if the operand is a
	// scalar comparable, the aggregate's result IS the operand type).
	//
	// leavesAreRefs is TRUE here since spec ruling-p9qgu §3.1 admitted
	// min/max to the mint site at depth 0, and a bare ref IS depth 0. It
	// is the mint site's answer about SHAPE and says nothing about whether
	// the resolver can use it — this operand is an UNWIND binding, which
	// is out of R0 scope there.
	"min over unwind string": {
		src: "UNWIND ['a', 'b'] AS x\nRETURN min(x)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewUnwindBinding("x", query.TypeString{}))},
			Returns: []query.ReturnItem{
				{Name: "min(x)", Value: query.NewAggregateProjectionWithAxes(query.AggMin, []query.Ref{{Variable: "x"}}, false, query.TypeString{}, true)},
			},
		}),
	},
	// Stage 10 — an aggregate inside a rich expression types via the
	// same table: count(n) types as TypeInt, so count(n) + 1 types as
	// TypeInt via promoteAdd(TypeInt, TypeInt). The ExprProjection carries
	// the aggregate's touched ref, the promoted result type, and the
	// ContainsAggregate=true bit (Shape B per ADR 0008 amendment
	// 2026-07-06).
	//
	// aggregate-kind-rich-exprs spec §4.5 pin #7 — closed. The outer
	// expression is not an aggregate call, so per §1.3 the model still
	// does NOT lift the inner count(n) kind as an AggregateProjection.
	// Instead the parser sets ContainsAggregate=true so the resolver's
	// grouping-key discriminator (fillGroupingKeys, R5 §4.5.3) can
	// exclude the residual honestly.
	"count in arithmetic": {
		src: "MATCH (n)\nRETURN count(n) + 1",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "count(n) + 1", Value: query.NewExprProjectionWithAggregate([]query.Ref{{Variable: "n"}}, query.TypeInt{}, true)},
			},
		}),
	},
	// aggregate-kind-rich-exprs spec §4.5 pin #1 — count over an
	// arithmetic property arg. Today's parser falls through to
	// classifyRichExpression (functionArgRefs rejects arithmetic),
	// yielding ExprProjection{[Ref{n,age}], TypeInt}. Under the
	// widening the aggregate arm of classifyFunction fires first,
	// routes through classifyAggregateCall, and lowers as
	// AggregateProjection{AggCount, [Ref{n,age}], false, TypeInt} —
	// the outer aggregate's kind enters the model. TypeInt because
	// aggregateResultType(AggCount, _) = TypeInt unconditionally.
	// Also asserts the Part.Distinct=false zero value alongside
	// AggregateProjection.Distinct=false — structural coverage of
	// the [[cypher-query-parser-part-distinct-axis]] §1.5
	// independence between the two DISTINCT sites.
	"aggregate count on arithmetic property arg": {
		src: "MATCH (n)\nRETURN count(n.age + 1)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "count(n.age + 1)", Value: query.NewAggregateProjection(
					query.AggCount,
					[]query.Ref{{Variable: "n", Property: "age"}},
					false,
					query.TypeInt{},
				)},
			},
		}),
	},
	// aggregate-kind-rich-exprs spec §4.5 pin #2 — sum over an
	// arithmetic property arg. Today: ExprProjection{[Ref{n,age}],
	// TypeUnknown} (n.age types unknown, promoteAdd(unknown, int) =
	// unknown, aggregateResultType(AggSum, unknown) = unknown).
	// Target: AggregateProjection{AggSum, [Ref{n,age}], false,
	// TypeUnknown} — refs and type preserved bit-for-bit; only the
	// projection kind and the AggregateFunc / Distinct fields change.
	"aggregate sum on arithmetic property arg": {
		src: "MATCH (n)\nRETURN sum(n.age + 1)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "sum(n.age + 1)", Value: query.NewAggregateProjection(
					query.AggSum,
					[]query.Ref{{Variable: "n", Property: "age"}},
					false,
					query.TypeUnknown{},
				)},
			},
		}),
	},
	// aggregate-kind-rich-exprs spec §4.5 pin #3 — collect over a
	// boolean composite. Two node bindings feed a comparison whose
	// result types TypeBool; aggregateResultType(AggCollect, TypeBool)
	// = list<bool>. The refs list preserves depth-first, left-to-right
	// traversal order: a.name appears before b.name because the left
	// operand of the comparison is walked first (spec §1.4 mining rule,
	// terminology unified across §1.4 and §7).
	"aggregate collect on boolean composite": {
		src: "MATCH (a), (b)\nRETURN collect(a.name = b.name)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("a", nil)),
				must(query.NewNodeBinding("b", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "collect(a.name = b.name)", Value: query.NewAggregateProjection(
					query.AggCollect,
					[]query.Ref{
						{Variable: "a", Property: "name"},
						{Variable: "b", Property: "name"},
					},
					false,
					query.NewTypeList(query.TypeBool{}),
				)},
			},
		}),
	},
	// aggregate-kind-rich-exprs spec §4.5 pin #4 — min over a list
	// literal. The list-literal argument types TypeList(TypeInt) via
	// listLiteralType; aggregateResultType(AggMin, TypeList{...}) =
	// TypeUnknown (min over list is engine-inconsistent, Stage 10 §8).
	// No refs mined — the list is scalar literals only. Target:
	// AggregateProjection{AggMin, nil, false, TypeUnknown}.
	"aggregate min on list literal arg": {
		src: "RETURN min([1, 2, 3])",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "min([1, 2, 3])", Value: query.NewAggregateProjection(
					query.AggMin,
					nil,
					false,
					query.TypeUnknown{},
				)},
			},
		}),
	},
	// aggregate-kind-rich-exprs spec §4.5 pin #5 — sum over a nested
	// non-aggregate function call. range(1, 3) types as TypeUnknown
	// (function identity is below the type-interface boundary, ADR
	// 0005 §5); aggregateResultType(AggSum, TypeUnknown) = TypeUnknown.
	// No refs. Target: AggregateProjection{AggSum, nil, false,
	// TypeUnknown}. This pin exercises the "aggregate-with-nested-
	// non-aggregate-call" branch (spec §1.1: every other function-
	// name path — namespaced, non-aggregate bare, or aggregate-with-
	// nested-aggregate — keeps its current behaviour bit-for-bit).
	"aggregate sum on nested function call": {
		src: "RETURN sum(range(1, 3))",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "sum(range(1, 3))", Value: query.NewAggregateProjection(
					query.AggSum,
					nil,
					false,
					query.TypeUnknown{},
				)},
			},
		}),
	},
	// aggregate-kind-rich-exprs spec §4.5 pin #6 — DISTINCT
	// interaction with a rich argument. sum(DISTINCT n.age + 1)
	// reads DISTINCT via fi.DISTINCT() on oC_FunctionInvocation
	// (§1.5) and sets AggregateProjection.Distinct=true; the
	// [[cypher-query-parser-part-distinct-axis]] §1.5 independence
	// invariant holds — Part.Distinct stays zero-valued (no
	// projection-body DISTINCT).
	"aggregate sum distinct on arithmetic arg": {
		src: "MATCH (n)\nRETURN sum(DISTINCT n.age + 1)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "sum(DISTINCT n.age + 1)", Value: query.NewAggregateProjection(
					query.AggSum,
					[]query.Ref{{Variable: "n", Property: "age"}},
					true,
					query.TypeUnknown{},
				)},
			},
		}),
	},
	// aggregate-kind-rich-exprs spec §4.5 pin #8 — parameter under a
	// rich aggregate argument (Blocker 1). Today: functionArgRefs
	// rejects arithmetic → fall through → classifyRichExpression
	// registers ExprUse{TypeUnknown, ExprInProjection} for $p (the
	// enclosing rich expression sum($p+1) types unknown). Under the
	// widening, classifyAggregateCall routes through
	// typeExpressionMining and registers the same
	// ExprUse{aggregateResultType(AggSum, TypeUnknown)=TypeUnknown,
	// ExprInProjection} — Stage 6 §4 "no parameter is silently
	// dropped" preserved verbatim. The parameter-Uses assertion is
	// stable across the widening; the RED failure is entirely on the
	// projection-kind axis.
	"aggregate sum on arithmetic parameter arg": {
		src: "MATCH (n)\nRETURN sum($p + 1)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "sum($p + 1)", Value: query.NewAggregateProjection(
					query.AggSum,
					nil,
					false,
					query.TypeUnknown{},
				)},
			},
		}, query.Parameter{Name: "p", Uses: []query.Use{
			query.NewExprUse(query.TypeUnknown{}, query.ExprInProjection),
		}}),
	},
	// aggregate-kind-rich-exprs spec §4.5 pin #9 — bare parameter as
	// aggregate argument (Blocker 1). Today: functionArgRefs rejects
	// parameter → fall through → classifyRichExpression registers
	// ExprUse{TypeInt, ExprInProjection} for $p (count($p) types int,
	// so the enclosing rich expression is TypeInt). Under the
	// widening, classifyAggregateCall computes
	// resultType=aggregateResultType(AggCount, TypeUnknown)=TypeInt
	// as the enclosingType — same TypeInt. The enclosingType is the
	// aggregate call's result type, NOT the operand's type — critical
	// for count($p) where operand=TypeUnknown but the aggregate result
	// is TypeInt unconditionally (spec §4.1 code shape, Blocker-1
	// posture). Parameter Uses stable across widening; RED failure is
	// on projection-kind only.
	"aggregate count on bare parameter arg": {
		src: "RETURN count($p)",
		want: oneBranch(query.Part{
			Returns: []query.ReturnItem{
				{Name: "count($p)", Value: query.NewAggregateProjection(
					query.AggCount,
					nil,
					false,
					query.TypeInt{},
				)},
			},
		}, query.Parameter{Name: "p", Uses: []query.Use{
			query.NewExprUse(query.TypeInt{}, query.ExprInProjection),
		}}),
	},
	// aggregate-kind-rich-exprs spec §4.5 pin #10 — bare-arg
	// regression / bit-identity guard (Blocker 3(b)). Today's bare
	// path via functionArgRefs → func refFromNonArithmetic (shape.go)
	// yields Ref{n, age}; post-widening the rich path via
	// typeExpressionMining → func (l *listener) typeAtom's
	// `case a.OC_Variable() != nil` arm (typing.go) + func (l *listener)
	// typeNonArithmetic's single-lookup property upgrade (its
	// `len(lookups) == 1` branch, typing.go) yields the same Ref{n, age}.
	// This pin is
	// GREEN both pre- and post-widening: any drift in refs mining
	// between the two paths surfaces as a structural break here.
	// The two agreeing sites are named above; keep them synchronised.
	"aggregate sum on bare property arg (regression)": {
		src: "MATCH (n)\nRETURN sum(n.age)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "sum(n.age)", Value: query.NewAggregateProjection(
					query.AggSum,
					[]query.Ref{{Variable: "n", Property: "age"}},
					false,
					query.TypeUnknown{},
				)},
			},
		}),
	},
	// Stage 11 — EXISTS inline-pattern form inside WHERE (ExistentialSubquery1
	// [1]). The subquery's inner NodeBinding (the anonymous target of `(n)-->()`)
	// must NOT leak into the outer part's Bindings: after Stage 11 the outer
	// part has only NodeBinding{n}. The EXISTS itself types as TypeBool inside
	// the WHERE predicate; predicate structure stays below the boundary
	// (ADR 0003), so the RETURN item is a bare RefProjection on n.
	"exists inline pattern in where": {
		src: "MATCH (n) WHERE exists { (n)-->() }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// Stage 11 — EXISTS subquery form (ExistentialSubquery2 [1]).
	// The inner MATCH inside EXISTS { ... } uses the outer name n
	// (correlated) plus introduces an anonymous target; every inner
	// binding is suppressed by the subqueryDepth counter, so the outer
	// part still binds only n.
	"exists subquery form in where": {
		src: "MATCH (n) WHERE exists { MATCH (n)-->() RETURN true }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// Stage 11 — nested EXISTS (ExistentialSubquery3 [1] shape). Two
	// levels of subqueryDepth push/pop; every inner binding (m, l, the
	// anonymous target of the inner pattern) is suppressed at every
	// depth. The outer part still binds only n.
	"exists nested": {
		src: "MATCH (n) WHERE exists { MATCH (m) WHERE exists { (n)-[]->(m) WHERE n.prop = m.prop } RETURN true }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// Stage 11 §1.5 — a $param inside an EXISTS subquery body, paired with an
	// OUTER-scope var.prop (n.age > $threshold where n is bound outside). The
	// outer WHERE is exists {...} — its expression tree contains the inner
	// comparison. mineWhere's mineComparisons walk must NOT descend into the
	// EXISTS subtree (§1.2 boundary) and record a PropertyUse{Ref{n, age}} on
	// $threshold, because the enclosing predicate for the parameter is the
	// EXISTS body's WHERE (boolean), not the outer WHERE. The parameter's Use
	// is the honest ExprUse{TypeBool, ExprInPredicate} minted by
	// EnterOC_ExistentialSubquery's parameter sweep.
	"exists body param paired with outer prop": {
		src: "MATCH (n) WHERE exists { MATCH (m)-->() WHERE n.age > $threshold RETURN true }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}, query.Parameter{Name: "threshold", Uses: []query.Use{
			query.NewExprUse(query.TypeBool{}, query.ExprInPredicate),
		}}),
	},
	// Stage 11 §1.5 — a $param inside an EXISTS body paired with an INNER-scope
	// var.prop (m.age > $threshold where m is bound only inside the EXISTS).
	// Without a boundary guard, mineComparisons would descend and append the
	// INNER varRef `m` onto the outer part's refs list — build()'s referential-
	// integrity sweep would then reject the legal query with ErrUnboundVariable.
	// The correct behaviour: parse OK, outer bindings hold only n, $threshold
	// records the honest ExprUse{TypeBool, ExprInPredicate}.
	"exists body param paired with inner prop": {
		src: "MATCH (n) WHERE exists { (n)-->(m) WHERE m.age > $threshold }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}, query.Parameter{Name: "threshold", Uses: []query.Use{
			query.NewExprUse(query.TypeBool{}, query.ExprInPredicate),
		}}),
	},
	// Stage 11 §1.5 — the WITH-WHERE variant of the same shape: listener.go's
	// EnterOC_With calls mineWhere too, so the boundary guard must cover both
	// entry points. Structurally the same as the MATCH-WHERE case above; the
	// pin catches a regression that fixes one call site but not the other.
	"exists body param via with-where": {
		src: "MATCH (n)\nWITH n WHERE exists { (n)-->(m) WHERE m.age > $threshold }\nRETURN n",
		want: query.Query{Branches: []query.Branch{{Parts: []query.Part{
			{
				Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
				Returns: []query.ReturnItem{
					{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
				},
			},
			{
				Returns: []query.ReturnItem{
					{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
				},
			},
		}}}, Parameters: []query.Parameter{{Name: "threshold", Uses: []query.Use{
			// EnterOC_ExistentialSubquery fires after EnterOC_With's Part swap
			// (func (l *listener) closePartOpenNext in listener.go, the
			// Category-B sink EnterOC_With calls; the swap was inlined in
			// EnterOC_With when this pin was written), so emission-time
			// curPart is Part 1 (fvo, ADR
			// 0008 amendment 2026-07-06). Part 1's scope carries n via
			// exportedTypes — resolver-adequate for the EXISTS body's $threshold.
			query.NewExprUseAt(query.TypeBool{}, query.ExprInPredicate, 1, 0),
		}}}},
	},
	// AUTHORED (gqlc-dvd1 / ruling-4w5 §6) — the LITERAL half of the pair. A
	// post-aggregation filter is the ordinary shape of a WITH-trailing WHERE and
	// it has always parsed, because a literal comparison reaches no pairAddSub
	// and so leaks no varRef onto any part's refs.
	//
	// This is the arm gqlc-cmp's PR #147 pin covers (the refs snapshot/restore
	// in mineWhere). It is restated here so its parameterised twin below sits
	// BESIDE it: the two models must differ in the Parameters table alone, and
	// that is not checkable against a pin kept elsewhere in the file.
	"with-aggregate trailing where, literal": {
		src:  "MATCH (a:Post)\nWITH count(a) AS c WHERE c > 1\nRETURN c",
		want: withAggregateTrailingWhere(),
	},
	// AUTHORED (gqlc-dvd1 / ruling-4w5 §1.2, §6) — the PARAMETER half, and the
	// headline repair. Master REFUSED this legal query with `unbound variable:
	// c` while its literal twin above parsed, which is why the defect read as a
	// parameter bug: pairAddSub fires only on a `var[.prop]` vs `$param` pair,
	// and pre-swap its appendRef put `c` into the refs of the part the WITH
	// CLOSED — where an alias the WITH INTRODUCES is not bound, so buildPart's
	// referential-integrity sweep rejected it.
	//
	// gqlc-cmp's pin could not see this arm: mineComparisons runs BEFORE
	// mineWhere takes savedRefs, so the leaked ref is captured into the snapshot
	// and survives the restore. The guard and the defect were one line apart.
	//
	// Two assertions, and the second is what the literal twin buys: $p's
	// PropertyUse is stamped at Part 1 — the part the WITH OPENS, which is the
	// scope openCypher evaluates a trailing WHERE against — and the branch
	// structure is otherwise identical to the literal form's. A regression that
	// re-refuses shows up as a parse error; a regression that merely re-stamps
	// Part 0 shows up in the Uses list alone.
	"with-aggregate trailing where, parameter": {
		src: "MATCH (a:Post)\nWITH count(a) AS c WHERE c = $p\nRETURN c",
		want: func() query.Query {
			q := withAggregateTrailingWhere()
			q.Parameters = []query.Parameter{{Name: "p", Uses: []query.Use{
				// A BARE variable, not a property lookup:
				// refFromNonArithmetic's case 0 returns ok for `c` with no
				// `.prop`, which is why the leak covered `c = $p` as well as
				// `b.title = $p`.
				query.NewPropertyUseAt(query.Ref{Variable: "c"}, 1, 0),
			}}}
			return q
		}(),
	},
	// Stage 11 §1.1 — a $param inside a quantifier's filter WHERE body, paired
	// with the ITERATION variable x. typeQuantifier's savedOuter restore rolls
	// back curPart.refs after the rich typer walks the filter body — but a
	// pairAddSub in mineComparisons (called from mineWhere BEFORE typeQuantifier
	// runs) has already leaked `x` onto curPart.refs. The boundary guard on
	// mineComparisons is what stops that leak: parse OK, outer refs contain n
	// only (x never appears), and $needle records ExprUse{TypeBool,
	// ExprInPredicate} once via typeQuantifier's own parameter mining.
	"quantifier body param paired with iteration var": {
		src: "MATCH (n) WHERE any(x IN n.tags WHERE x = $needle)\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}, query.Parameter{Name: "needle", Uses: []query.Use{
			query.NewExprUse(query.TypeBool{}, query.ExprInPredicate),
		}}),
	},
	// A $param occupying LIMIT's clause-slot inside an EXISTS { RegularQuery }
	// body. Under the Stage 11 §1.2 subqueryDepth suppression,
	// collectProjection (the only outer path that reaches
	// mineClauseSlotParameter) does not run, so
	// EnterOC_ExistentialSubquery's own clause-slot pass has to mint the
	// precise ClauseSlotUse{ClauseSlotLimit} — the clause slot is a syntactic
	// property of the enclosing OC_Skip/OC_Limit node, so a $lim in a nested
	// LIMIT gets the same Use variant as an outer LIMIT.
	"exists body limit clause-slot param": {
		src: "MATCH (n) WHERE exists { MATCH (m) RETURN m LIMIT $lim }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}, query.Parameter{Name: "lim", Uses: []query.Use{
			query.NewClauseSlotUse(query.ClauseSlotLimit),
		}}),
	},
	// SKIP twin of the LIMIT case above. The two slots share one code path
	// in mineClauseSlotParameter, so the pair asserts the axis is honoured,
	// not the token.
	"exists body skip clause-slot param": {
		src: "MATCH (n) WHERE exists { MATCH (m) RETURN m SKIP $off }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}, query.Parameter{Name: "off", Uses: []query.Use{
			query.NewClauseSlotUse(query.ClauseSlotSkip),
		}}),
	},
	// Mixed — both LIMIT and SKIP slots in one EXISTS body, plus a residual
	// WHERE parameter that still lands on the blanket sweep as
	// ExprUse{TypeBool, ExprInPredicate}. Pins that slot-classification and
	// blanket-fallback coexist on the same subquery walk — one $param per
	// slot, one per residual, no double-recording. Emission order: the
	// slot-classification passes run before the blanket findParameters sweep,
	// so $off + $lim precede $threshold in the query-wide Parameters slice.
	"exists body mixed limit skip and where params": {
		src: "MATCH (n) WHERE exists { MATCH (m) WHERE m.age > $threshold RETURN m SKIP $off LIMIT $lim }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		},
			query.Parameter{Name: "off", Uses: []query.Use{
				query.NewClauseSlotUse(query.ClauseSlotSkip),
			}},
			query.Parameter{Name: "lim", Uses: []query.Use{
				query.NewClauseSlotUse(query.ClauseSlotLimit),
			}},
			query.Parameter{Name: "threshold", Uses: []query.Use{
				query.NewExprUse(query.TypeBool{}, query.ExprInPredicate),
			}},
		),
	},
	// collection-sink Phase C pin — an inner WITH inside an EXISTS body
	// projects a bare variable m (bound only in the inner MATCH). Without the
	// classifyProjection→appendRef migration, the inner WITH's suppressed
	// EnterOC_With would still reach classifyProjection's bare-var branch and
	// leak varRef{m} onto the OUTER part's refs slice, which build()'s
	// referential-integrity sweep would then reject with ErrUnboundVariable
	// (m is bound inside the subquery, not on the outer part). The outer part
	// binds only n. Corpus was blind to this class before the sink migration
	// because every prior WITH-in-EXISTS shape carried n (outer scope) rather
	// than an inner-only binding — build() didn't reject, but the outer refs
	// slice silently grew. This pin turns that latent leak golden-visible.
	"exists body with-item bare inner var no outer refs leak": {
		src: "MATCH (n) WHERE exists { MATCH (m) WITH m RETURN m }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// collection-sink Phase C pin — twin of the bare-var case, exercising the
	// classifyFunction arg-refs loop instead: id(m) inside a WITH body. Without
	// the classifyFunction→appendRef migration, the suppressed EnterOC_With
	// would reach classifyFunction's functionArgRefs loop and leak varRef{m}
	// onto the outer part's refs slice via the append site — same
	// ErrUnboundVariable rejection as the bare-var case. Two pins (one per
	// migrated append site) so a future partial regression can't hide behind
	// the other's coverage.
	"exists body with-item function arg no outer refs leak": {
		src: "MATCH (n) WHERE exists { MATCH (m) WITH id(m) AS mid RETURN mid }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// collection-sink Phase C pin — entry-point twin of the two WITH pins
	// above, exercising Return's own reach chain. RETURN m inside an EXISTS
	// body binds inner m via classifyProjection's bare-var arm — the exact
	// same code path as the WITH bare-var pin, but reached through
	// EnterOC_Return post-guard-drop instead of EnterOC_With. Because the
	// 240 and 356 refs sites are already sink-routed under 6f2b2c1, this
	// guard-drop is safe by pre-clearance; without those sinks (or if this
	// commit were re-ordered before them), varRef{m} would leak onto the
	// outer part's refs slice and build()'s referential-integrity sweep
	// would reject with ErrUnboundVariable (outer part binds only n). One
	// pin at the entry point is sufficient coverage for both the bare-var
	// and function-arg site classes — those are proven independently by the
	// two WITH pins above; this pin proves the Return entry is safe.
	"exists body return-item bare inner var no outer refs leak": {
		src: "MATCH (n) WHERE exists { MATCH (m) RETURN m }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// collection-sink Phase C pin — Unwind entry-point twin. UNWIND [m] AS k
	// inside an EXISTS body reaches TWO Category A/B writes in collectUnwind
	// via post-guard-drop EnterOC_Unwind: (1) the source-expression refs sweep
	// mines varRef{m} from the [m] list literal (Category A, collectUnwind's
	// `for _, ref := range refs { l.appendRef(...) }` loop in expr.go), and
	// (2) the UnwindBinding{k} construction appends to the part's unwind
	// bindings (Category B, the closing l.appendUnwindBinding(ub) in the same
	// function). Both writes now route through the
	// appendRef / appendUnwindBinding sinks; without either routing, this pin
	// would fail — an un-sunk refs write leaks varRef{m} onto the outer part
	// (which only binds n), and build()'s referential-integrity sweep would
	// reject with ErrUnboundVariable: m; an un-sunk unwindBindings write
	// leaks UnwindBinding{k} onto the outer part's Bindings, and require.Equal
	// would reject the Bindings-slice shape. Single pin, both leak classes.
	// Return here binds only k inside the subquery — the k pin does not exit
	// EXISTS (commit-5 already proved the Return sink). Outer part binds only
	// n; a successful parse with Bindings=[n] proves suppression by
	// construction across both sink routings.
	"exists body unwind refs and binding no outer leak": {
		src: "MATCH (n) WHERE exists { MATCH (m) UNWIND [m] AS k RETURN k }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// collection-sink Phase C pin — Set entry-point twin. A single SET clause
	// with three items (m.p = 1, m:L, m += {x: 2}) inside an EXISTS body
	// exercises ALL THREE arms of func (l *listener) collectSetItem (expr.go)
	// in one construction — each arm is one `case` of its switch, and each
	// does one l.appendRef then one l.appendEffect: the propertyExpression
	// arm (SetPropertyEffect), the variable+labels arm (SetLabelsEffect),
	// and the variable+expression arm (SetEntityEffect).
	// Post-guard-drop, each arm's refs write is routed through
	// appendRef and each arm's effects write through appendEffect; the
	// terminating writeSeen flag flip in EnterOC_Set is routed through
	// markWriteSeen. Under EXISTS suppression, all seven routings no-op,
	// so no SetEffect leaks into outer Effects, no varRef{m} leaks onto
	// outer refs, and StatementKind stays StatementRead. Without ANY of the
	// three sink routings, this pin fails: an un-sunk effects write leaks
	// three SetEffects into outer Effects (require.Equal on Effects shape);
	// an un-sunk refs write leaks varRef{m} onto outer refs (build's
	// referential-integrity sweep rejects with ErrUnboundVariable: m —
	// outer part binds only n); an un-sunk markWriteSeen flips outer
	// StatementKind from StatementRead to StatementWrite (require.Equal on
	// query-level StatementKind). One pin, seven leak-lines, three sinks.
	// The three arms are structurally identical (all follow refs-then-eff-
	// then-append pattern), so one pin covering all three via multi-item
	// SET is sufficient coverage — the per-sink temp-revert probe proves
	// each is independently load-bearing.
	"exists body set three-arm no outer leak": {
		src: "MATCH (n) WHERE exists { MATCH (m) SET m.p = 1, m:L, m += {x: 2} RETURN m }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// collection-sink Phase C pin — Delete entry-point twin. A single DELETE
	// clause with two bare-variable targets (m, o) inside an EXISTS body
	// exercises all three sink classes reachable from EnterOC_Delete in one
	// construction (all three live in func (l *listener) EnterOC_Delete,
	// listener.go): the per-target `l.appendRef(varRef{name: ref.Variable})`
	// inside the AllOC_Expression loop fires twice (once per bare-variable
	// target that hits the nonArithmeticAtom + refFromNonArithmetic path), the
	// terminating `l.appendEffect(query.NewDeleteEffect(...))` fires once (one
	// DeleteEffect{targets=[m,o], detach=true}), and the terminating
	// `l.markWriteSeen()` fires once. DETACH is included to
	// exercise the detach flag naturally alongside — it toggles a bool on
	// the effect payload, not a sink surface, but its presence keeps the
	// pin realistic (DELETE without DETACH on referenced nodes is an
	// arity/edge error at runtime). Post-guard-drop, refs writes route
	// through appendRef, effects through appendEffect, writeSeen through
	// markWriteSeen. Under EXISTS suppression, all four routings no-op:
	// no DeleteEffect leaks into outer Effects, no varRef{m}/varRef{o}
	// leaks onto outer refs, and StatementKind stays StatementRead.
	// Without ANY of the three sink routings, this pin fails: an un-sunk
	// effects write leaks one DeleteEffect into outer Effects (require.Equal
	// on Effects shape); an un-sunk refs write leaks varRef{m} and varRef{o}
	// onto outer refs (build's referential-integrity sweep rejects with
	// ErrUnboundVariable — outer part binds only n); an un-sunk
	// markWriteSeen flips outer StatementKind from StatementRead to
	// StatementWrite (require.Equal on query-level StatementKind). One
	// pin, four leak-lines, three sinks. Multi-target DELETE covers the
	// loop's inner refs sink twice, so a single pin is sufficient — the
	// per-sink temp-revert probe proves each is independently load-bearing.
	"exists body delete detach two-target no outer leak": {
		src: "MATCH (n) WHERE exists { MATCH (m)-[]->(o) DETACH DELETE m, o RETURN true }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// collection-sink Phase C pin — Remove entry-point twin. A single REMOVE
	// clause with two items (m:L for the variable+labels arm, m.p for the
	// propertyExpression arm) inside an EXISTS body exercises BOTH arms of
	// func (l *listener) collectRemoveItem (expr.go) plus the terminal
	// writeSeen in func (l *listener) EnterOC_Remove (listener.go): the
	// variable+labels arm (one l.appendRef then one l.appendEffect of a
	// RemoveLabelsEffect), the propertyExpression arm (one l.appendRef then
	// one l.appendEffect of a RemovePropertyEffect), and EnterOC_Remove's
	// closing l.markWriteSeen().
	// Under EXISTS suppression, all five per-item sink calls
	// (2×refs + 2×effects) plus the terminal writeSeen no-op: no RemoveEffect
	// leaks into outer Effects, no varRef{m} leaks onto outer refs, and
	// StatementKind stays StatementRead. Without ANY of the three sink
	// routings, this pin fails: an un-sunk effects write leaks two RemoveEffects
	// into outer Effects (one RemoveLabelsEffect{m, [L]} + one
	// RemovePropertyEffect{m.p}, require.Equal on Effects shape); an un-sunk
	// refs write leaks two varRef{m} onto outer refs (build's referential-
	// integrity sweep rejects with ErrUnboundVariable: m — outer part binds
	// only n); an un-sunk markWriteSeen flips outer StatementKind from
	// StatementRead to StatementWrite (require.Equal on query-level
	// StatementKind). One pin, five leak-lines, three sinks. The two arms are
	// structurally symmetric (both follow refs-then-eff-then-append after arm-
	// specific setup), so one pin covering both via multi-item REMOVE is
	// sufficient coverage — the per-sink temp-revert probe proves each is
	// independently load-bearing.
	"exists body remove two-arm no outer leak": {
		src: "MATCH (n) WHERE exists { MATCH (m) REMOVE m:L, m.p RETURN m }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// collection-sink Phase C pin — Create entry-point twin. A single CREATE
	// clause with one fresh node binding (m) inside an EXISTS body exercises
	// both un-migrated sink classes reachable from func (l *listener)
	// EnterOC_Create (listener.go): its terminating
	// `l.appendEffect(query.NewCreateEffect(vars))` (Cat B, one CreateEffect)
	// and the `l.markWriteSeen()` on the line after it (Cat C). The pattern-collection
	// subtree (collectPattern → collectPatternPart → collectPatternElement →
	// recordEndpointRefs, plus mergeBinding / appendBinding / appendPathBinding
	// / setPathMemberSink / appendPathMember / appendUnwindBinding) is already
	// sink-gated on l.suppressed() from Phase B, so refs and bindings writes
	// from the pattern no-op under suppression regardless of the guard drop.
	// Under EXISTS suppression with the subqueryDepth guard removed,
	// collectPattern still runs its full walk but every sink call (endpoint
	// refs via func (l *listener) recordEndpointRefs in pattern.go, which
	// calls l.appendRef; binding appends via the "Category A — per-part
	// writes" sink block in listener.go — appendBinding, appendPathBinding,
	// appendPathMember, appendUnwindBinding) short-
	// circuits at the sink method boundary. `before` and `len(bindings)` are
	// equal at the delta computation, so `vars` is empty and the resulting
	// CreateEffect is degenerate (NewCreateEffect(nil)) — but the appendEffect
	// call itself still no-ops before the leak lands, so outer Effects stays
	// nil. Without the two migrations, this pin fails: an un-sunk effects
	// write leaks one CreateEffect{vars=nil} into outer Effects (require.Equal
	// on Effects shape); an un-sunk markWriteSeen flips outer StatementKind
	// from StatementRead to StatementWrite (require.Equal on query-level
	// StatementKind). One pin, two leak-lines, two sinks. CREATE has only
	// two sink classes in its handler body (no Cat A — the pattern's refs
	// and bindings writes are already routed through pre-migrated sinks
	// from Phase B).
	"exists body create no outer leak": {
		src: "MATCH (n) WHERE exists { CREATE (m) RETURN m }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// collection-sink Phase C pin — Merge entry-point twin. A single MERGE
	// clause with one fresh node binding (m), an ON MATCH SET arm, and an
	// ON CREATE SET arm inside an EXISTS body exercises both un-migrated
	// sink classes reachable from func (l *listener) EnterOC_Merge
	// (listener.go): its terminating l.appendEffect of the MergeEffect
	// (Cat B) and the l.markWriteSeen() on the line after it (Cat C).
	// The pattern-collection subtree that
	// collectPatternPart reaches is already sink-gated on l.suppressed()
	// from Phase B — same "safe by construction" class as EnterOC_Create.
	// The ON MATCH / ON CREATE arms are walked via collectMergeAction,
	// which saves curPart.effects, sets it to nil, walks each SetItem
	// through collectSetItem (migrated in commit-7 EnterOC_Set — its
	// appendEffect is l.suppressed()-gated), captures the local slice as
	// SetEffect payloads, then restores curPart.effects. Under EXISTS
	// suppression post guard-drop, every SET-item appendEffect call inside
	// collectSetItem no-ops at the sink boundary, so the transient
	// curPart.effects slice stays empty, `collected` is nil, and both
	// onMatch and onCreate payloads on the resulting MergeEffect are nil.
	// The outer NewMergeEffect(nil, nil, nil) constructor succeeds cleanly
	// (variables/onMatch/onCreate all skip their len(...) > 0 branches, no
	// error). Both migrated calls named above no-op under suppression:
	// l.appendEffect before the leak lands, l.markWriteSeen
	// before the outer StatementKind flip lands. Outer Effects stays nil,
	// StatementKind stays StatementRead. Without the two migrations, this
	// pin fails: an un-sunk effects write leaks one MergeEffect{vars=nil,
	// onMatch=nil, onCreate=nil} into outer Effects (require.Equal on
	// Effects shape); an un-sunk markWriteSeen flips outer StatementKind
	// from StatementRead to StatementWrite. One pin, two leak-lines, two
	// sinks. MERGE has only two sink classes in its handler body (no Cat A
	// — pattern refs/bindings are already routed through pre-migrated
	// Phase-B sinks; ON-action SetEffects are payloads captured by
	// save/restore, not siblings in curPart.effects, so no third leak
	// channel to the outer part).
	"exists body merge no outer leak": {
		src: "MATCH (n) WHERE exists { MERGE (m {p:1}) ON MATCH SET m.q = 2 ON CREATE SET m.r = 3 RETURN m }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	// collection-sink Phase C pin — InQueryCall entry-point twin. A single
	// in-query CALL with YIELD inside an EXISTS body exercises the un-migrated
	// callBindings sink class reachable from EnterOC_InQueryCall via the
	// shared collectCall path (the l.appendCallBinding(cb) inside
	// func (l *listener) collectYieldItems in call.go, which appends one
	// CallBinding per resolved YIELD item). The other writes
	// reachable from collectCall are already suppression-safe: addParameterUse
	// is l.suppressed()-gated at method entry (commit b5e206d, "gate
	// addParameterUse under EXISTS suppression"); typeExpressionMining returns
	// its refs to the caller (collectCall discards them via the `_` in its
	// argument-mining `t, _, params := l.typeExpressionMining(e)`),
	// so no ref-write reaches curPart.refs; l.fail sets listener error state
	// (l.err), not curPart content, and is intentionally NOT suppression-gated
	// — parse-time validation errors surface regardless of EXISTS suppression
	// per the Rev 3 spec collection/validation split. Standalone-only writes
	// (collectCall's `if standalone && l.err == nil { l.setCallStandalone() }`
	// tail) never fire from func (l *listener) enterInQueryCall, which passes
	// a hardcoded `false, // in-query`. Under EXISTS suppression
	// with the subqueryDepth guard removed, collectCall runs its full walk,
	// looks up the procedure, mines args (no-op via addParameterUse's sink
	// gate), expands YIELD items into CallBinding shapes — and the migrated
	// l.appendCallBinding call in collectYieldItems no-ops at the sink boundary
	// before the leak lands. Outer callBindings stays empty. Without the
	// migration, this pin fails: an un-sunk callBindings append leaks one
	// CallBinding{variable="label", procName="test.labels", ...} into outer
	// callBindings — visible as either an extra Binding in the outer Part
	// (buildPart promotes CallBindings to Bindings) or as a CallBinding-shape
	// entry not matching the pin's oneBranch shape. InQueryCall has one sink
	// class in this handler body (no Cat A/B/C — refs writes route through
	// pre-migrated Phase-B sinks; effects and writeSeen aren't reached at all
	// from a pure CALL clause).
	"exists body call no outer leak": {
		src: "MATCH (n) WHERE exists { CALL test.echo(1) YIELD out RETURN out }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
		sigs: []procsig.Signature{{
			Name: "test.echo",
			Params: []procsig.Param{
				{Name: "in", Token: procsig.TokenInteger, Nullable: false},
			},
			Results: []procsig.Result{
				{Name: "out", Token: procsig.TokenString, Nullable: true},
			},
		}},
	},
	// collection-sink Phase C pin — StandaloneCall closes the sequence.
	// Unlike every prior Phase-C pin, no "exists body ..." twin exists
	// for this handler: oC_StandaloneCall sits at the oC_Query level,
	// NOT under oC_RegularQuery, and oC_ExistentialSubquery admits only
	// `oC_RegularQuery | oC_Pattern oC_Where?` between its braces (see
	// Cypher.g4 §oC_ExistentialSubquery). A standalone CALL is therefore
	// grammar-unreachable inside EXISTS under any input the parser
	// accepts — l.subqueryDepth is provably 0 whenever EnterOC_StandaloneCall
	// fires, and the guard-drop is dead-code removal rather than a
	// runtime leak fix. This pin instead asserts the STRUCTURAL wire:
	// commit-13 replaced the direct `l.curPart.callStandalone = true`
	// write in func (l *listener) collectCall (call.go) with
	// `l.setCallStandalone()` (activating the then-`//nolint:unused` sink
	// method func (l *listener) setCallStandalone in listener.go) and replaced
	// the inlined curPart-priming block in func (l *listener)
	// EnterOC_StandaloneCall (listener.go) with a call to its Category-B sink
	// func (l *listener) openBranch. Both changes preserve behaviour at top
	// level and are the last two migrations in the Phase-C sink-routing
	// pattern. The pin exercises: standalone CALL with implicit YIELD
	// on a two-result signature produces two CallBindings (proves
	// collectCall reaches appendCallBinding), ReturnsAll==true (proves
	// setCallStandalone wired: callStandalone flag flowing through
	// buildPart's synthetic-Returns branch), and the pair of synthesised
	// return items in signature declaration order (proves the
	// expandAllResults path is fully-connected). If the sink swap or
	// the openBranch swap were reverted mid-migration, this pin's
	// ReturnsAll assertion + two-Binding shape would break — the same
	// contextual-anchor pattern the other Phase-C pins use, adapted to
	// a grammar-unreachable handler.
	"standalone CALL structural wire — implicit YIELD two results": {
		src: "CALL test.pair()",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewCallBinding("a", "test.pair", "a", query.TypeString{}, false)),
				must(query.NewCallBinding("b", "test.pair", "b", query.TypeInt{}, true)),
			},
			Returns: []query.ReturnItem{
				{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeString{})},
				{Name: "b", Value: query.NewRefProjection(query.Ref{Variable: "b"}, query.TypeInt{})},
			},
			ReturnsAll: true,
		}),
		sigs: []procsig.Signature{{
			Name: "test.pair",
			Results: []procsig.Result{
				{Name: "a", Token: procsig.TokenString, Nullable: false},
				{Name: "b", Token: procsig.TokenInteger, Nullable: true},
			},
		}},
	},
	// Nested — SKIP $off in the OUTER RegularQuery-form EXISTS, LIMIT $lim in
	// an inner EXISTS one level deeper. EnterOC_ExistentialSubquery fires on
	// the outer subquery first (parent EnterRule precedes child EnterRule);
	// its clause-slot classification pass walks the whole subtree, finding
	// both the outer OC_Skip and the inner OC_Limit, classifying each against
	// its own precise slot. The inner subquery's own
	// EnterOC_ExistentialSubquery still fires when the walker descends, but
	// the approved-tree guard in addParameterUse (and in
	// mineClauseSlotParameter) makes both sweeps idempotent — neither
	// parameter double-records. Emission order: the SKIP pass runs before the
	// LIMIT pass in the outer sweep, so $off precedes $lim in the query-wide
	// Parameters slice.
	"exists nested with limit skip clause-slot params": {
		src: "MATCH (n) WHERE exists { MATCH (m) WHERE exists { MATCH (l) RETURN l LIMIT $lim } RETURN m SKIP $off }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		},
			query.Parameter{Name: "off", Uses: []query.Use{
				query.NewClauseSlotUse(query.ClauseSlotSkip),
			}},
			query.Parameter{Name: "lim", Uses: []query.Use{
				query.NewClauseSlotUse(query.ClauseSlotLimit),
			}},
		),
	},
	// Stage 12 — CREATE, DELETE, SET, REMOVE (write clauses).

	// Create2 [?] equivalent: CREATE (n:Label). The CreateEffect records the
	// named binding, and the NodeBinding enters Part.Bindings verbatim (as if
	// MATCH had bound it). Projection-less.
	"create named labelled node": {
		src: "CREATE (n:Label)",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("n", graph.LabelSet{"Label"})),
			},
			Effects: []query.Effect{query.NewCreateEffect([]string{"n"})},
		}),
	},

	// Create + RETURN: CREATE (n) RETURN n. Still StatementWrite (a write
	// followed by a read-back is a write for tx-mode purposes). The
	// CreateEffect and the RefProjection coexist in the same part.
	"create then return": {
		src: "CREATE (n)\nRETURN n",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
			Effects: []query.Effect{query.NewCreateEffect([]string{"n"})},
		}),
	},

	// Set1 [1] shape: MATCH (n:A) SET n.name = 'Michael' RETURN n. The
	// SetPropertyEffect records target Ref{n, name} and the value's Stage-6
	// type (TypeString from a scalar literal).
	"set property to literal": {
		src: "MATCH (n:A)\nSET n.name = 'Michael'\nRETURN n",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("n", graph.LabelSet{"A"})),
			},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
			Effects: []query.Effect{
				must(query.NewSetPropertyEffect(query.Ref{Variable: "n", Property: "name"}, query.TypeString{}, nil)),
			},
		}),
	},

	// Set4 shape: MATCH (n) SET n = {name: 'Andres'} RETURN n. The
	// SetEntityEffect uses SetOpReplace; the RHS types as TypeMap.
	"set entity replace with map literal": {
		src: "MATCH (n)\nSET n = {name: 'Andres'}\nRETURN n",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
			Effects: []query.Effect{
				must(query.NewSetEntityEffect("n", query.SetOpReplace, query.TypeMap{}, nil)),
			},
		}),
	},

	// Remove1 [1] shape: MATCH (n) REMOVE n.num. Projection-less write; the
	// RemovePropertyEffect carries Ref{n, num}.
	"remove property": {
		src: "MATCH (n)\nREMOVE n.num",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Effects: []query.Effect{
				must(query.NewRemovePropertyEffect(query.Ref{Variable: "n", Property: "num"})),
			},
		}),
	},

	// Remove2 [?] shape: MATCH (n) REMOVE n:L. RemoveLabelsEffect analogous
	// to SetLabelsEffect.
	"remove labels": {
		src: "MATCH (n)\nREMOVE n:L",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Effects: []query.Effect{
				must(query.NewRemoveLabelsEffect("n", graph.LabelSet{"L"})),
			},
		}),
	},

	// AUTHORED (Stage 12 §1.10): CREATE with an inline-map $param. The
	// pinned-tag TCK does not exercise a $param inside a CREATE inline map
	// (grep confirmed zero); this shape pins the typed-Create story — the
	// inline-map miner records PropertyUse{Ref{p, name}} against $name, so
	// the resolver upgrades $name's type from Person.name via the schema.
	// Replaces with a verbatim corpus entry if a future TCK
	// bump supplies one.
	"create with inline-map param": {
		src: "CREATE (p:Person {name: $name})",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("p", graph.LabelSet{"Person"})),
			},
			Effects: []query.Effect{query.NewCreateEffect([]string{"p"})},
		}, query.Parameter{Name: "name", Uses: []query.Use{
			query.NewPropertyUse(query.Ref{Variable: "p", Property: "name"}),
		}}),
	},

	// AUTHORED (Stage 12 §1.10): SET property with a bare $param on the RHS.
	// The pinned-tag TCK does not exercise a $param inside a SET value
	// expression (grep confirmed zero). The bare $param has no enclosing
	// arithmetic that would pin a concrete type, so the value expression
	// types as TypeUnknown at the parser boundary — an honest posture the
	// resolver upgrades from n.age via the schema. The Use
	// records ExprUse{TypeUnknown, ExprInSetValue} — the SET value is a
	// producer position (value written to the graph), semantically opposite
	// to a projection column's consumer role, so the position discriminator
	// stays honest across the write set. Replaces with a verbatim corpus
	// entry if a future TCK bump supplies one.
	"set property with bare param": {
		src: "MATCH (n)\nSET n.age = $newAge\nRETURN n",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
			Effects: []query.Effect{
				must(query.NewSetPropertyEffect(query.Ref{Variable: "n", Property: "age"}, query.TypeUnknown{}, nil)),
			},
		}, query.Parameter{Name: "newAge", Uses: []query.Use{
			query.NewExprUse(query.TypeUnknown{}, query.ExprInSetValue),
		}}),
	},

	// AUTHORED (Stage 12 amend §4.2): DELETE with a rich-shape target
	// (a function invocation, DELETE nodes($p)). The pinned-tag TCK does
	// not exercise a $param inside a DELETE rich expression (grep
	// confirmed zero). The DeleteEffect carries no resolved Target (the
	// rich shape has no honest single-Ref view; the value's entity kind
	// is a resolver-time lookup below the parser boundary per ADR 0005).
	// The $p records ExprUse{TypeUnknown, ExprInDeleteTarget} — the
	// DELETE target is a consumer position whose runtime entity kind
	// determines whether the delete is legal, semantically distinct from
	// a SET value's producer role and from a projection column's return-
	// side role. Function-invocation shape chosen over list-index
	// (n.friends[$idx]) because the current typer mines params inside
	// function args but not inside list-operator suffixes; the shape
	// robustly exercises the ExprInDeleteTarget wiring at the pinned tag.
	"delete rich expression with param": {
		src: "MATCH (n)\nDELETE nodes($p)",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Effects: []query.Effect{
				query.NewDeleteEffect(nil, nil, false),
			},
		}, query.Parameter{Name: "p", Uses: []query.Use{
			query.NewExprUse(query.TypeUnknown{}, query.ExprInDeleteTarget),
		}}),
	},

	// Stage 13 — MERGE. Seven verbatim corpus shapes plus three authored
	// pins (StatementKind non-flip inside EXISTS, branch-leak kill-probe,
	// CREATE-side var-PROP inline-map widening).

	// Merge1 [1] Merge node when no nodes exist: MERGE (a) — the minimum
	// MERGE. One NodeBinding for the named pattern element, one MergeEffect
	// with Variables ["a"] and empty ON branches, projection-less write.
	"merge bare named node": {
		src: "MERGE (a)",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("a", nil))},
			Effects: []query.Effect{
				must(query.NewMergeEffect([]string{"a"}, nil, nil)),
			},
		}),
	},

	// AUTHORED (Stage 13 §1.8): MERGE inside EXISTS does not flip
	// StatementKind. The outer EnterOC_Merge early-returns under
	// subqueryDepth > 0 before markWrite/writeSeen fires, so a query with a
	// MERGE only inside an EXISTS { ... } subquery stays StatementRead.
	// No MergeEffect appears anywhere in the model (Stage 11 §1.6: the
	// inner subquery body is not walked for collection). Pins the
	// walk-time semantic explicitly for the newest write shape.
	"authored merge in exists does not flip statement kind": {
		src: "MATCH (n)\nWHERE exists { MERGE (m)\nRETURN true }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},

	// AUTHORED (Stage 13 §1.8): branch-leak kill-probe for the two-level
	// effects slot. MERGE (n) ON CREATE SET n.a = 1 SET n.b = 2 — the first
	// SET is inside ON CREATE's inner scope, the second SET is a top-level
	// SET clause on the outer part. Pins the save/restore around
	// curPart.effects in collectMergeAction (§4.2): the ON CREATE
	// SetPropertyEffect{Ref{n, a}, TypeInt} lives inside
	// MergeEffect.OnCreate; the outer SetPropertyEffect{Ref{n, b}, TypeInt}
	// is a peer of the MergeEffect on Part.Effects. A missing save/restore
	// would either leak the ON CREATE effect to the outer part (double-
	// recording n.a) or capture the outer SET into OnCreate (silently
	// dropping the top-level SET into the branch). Merge4[1] pins the
	// branch-populated shape but not this adjacency; corpus has no such
	// shape at the pinned tag.
	"authored merge branch-leak kill probe": {
		src: "MERGE (n)\n  ON CREATE SET n.a = 1\nSET n.b = 2",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Effects: []query.Effect{
				must(query.NewMergeEffect(
					[]string{"n"},
					nil,
					[]query.SetEffect{must(query.NewSetPropertyEffect(query.Ref{Variable: "n", Property: "a"}, query.TypeInt{}, nil))},
				)),
				must(query.NewSetPropertyEffect(query.Ref{Variable: "n", Property: "b"}, query.TypeInt{}, nil)),
			},
		}),
	},

	// AUTHORED (Stage 13 §1.8, ruling Q3(b) bound-guard): CREATE-side
	// var-PROP inline-map bound-ref guard. MATCH (b) CREATE (a {name: b.c})
	// RETURN a — `b` is bound from the preceding MATCH, so the widened refs
	// list on the CREATE part carries `b` (from the value expression b.c via
	// typeExpressionMining on the inline-map value); CreateEffect Variables
	// ["a"], one RefProjection for a. This pin PASSES in RED and must keep
	// passing after GREEN — it is a regression lock against over-rejection
	// by the widening (a future stage that splits mineInlineMap into
	// per-clause helpers and accidentally rejects bound refs would fail
	// here). The unbound-ref kill-probe on the other side of the pair lives
	// in mustReject as `authored create unbound inline map ref kill probe`.
	// Create6 exercises the shared fix at Layer 1 via bare-var {num: x};
	// this pin locks the var-PROP shape Create6 does not exercise.
	"authored create inline map var prop bound guard": {
		src: "MATCH (b)\nCREATE (a {name: b.c})\nRETURN a",
		want: oneWriteBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("b", nil)),
				must(query.NewNodeBinding("a", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeNode{})},
			},
			Effects: []query.Effect{query.NewCreateEffect([]string{"a"})},
		}),
	},
	// --- Stage 14 (CALL + procsig registry) mustParse pins ---
	// Verbatim + AUTHORED per spec §1.8. Every CALL-carrying pin ships
	// its per-scenario procedure signature slice; the parser is
	// constructed with cypher.WithRegistry(NewRegistry(sigs)) per pin.

	// Call1 [1] Standalone CALL, no args, no yields, no results in
	// signature. StatementRead (CALL is Read), zero CallBindings,
	// projection-less part — the Stage-14 shape most similar to a
	// projection-less write.
	"CALL standalone no-args no-yields empty-results (Call1[1])": {
		src:  "CALL test.doNothing()",
		want: oneBranch(query.Part{ReturnsAll: true}),
		sigs: []procsig.Signature{{Name: "test.doNothing"}},
	},
	// Call1 [2] Standalone CALL implicit invocation (no parens).
	// Same shape as [1]; implicit-vs-explicit is a runtime
	// distinction (implicit args come from parameters at runtime),
	// invisible at the type-interface boundary.
	"CALL standalone implicit no-args empty-results (Call1[2])": {
		src:  "CALL test.doNothing",
		want: oneBranch(query.Part{ReturnsAll: true}),
		sigs: []procsig.Signature{{Name: "test.doNothing"}},
	},
	// AUTHORED (Stage 14 §1.8 pin a): CALL inside EXISTS does not
	// populate an outer CallBinding. The subqueryDepth counter
	// suppresses the inner CALL; the outer query stays a plain
	// MATCH ... RETURN with no CallBinding leaks.
	"authored CALL inside EXISTS suppression": {
		src: "MATCH (n)\nWHERE exists { CALL test.labels() YIELD label RETURN label }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("n", nil)),
			},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
		sigs: []procsig.Signature{{
			Name: "test.labels",
			Results: []procsig.Result{
				{Name: "label", Token: procsig.TokenString, Nullable: true},
			},
		}},
	},
	// collection-sink Phase D (§4.2 Test A) — parity table for l.fail
	// sites reachable under EXISTS suppression after the Phase C
	// guard-drops. Each entry pins a shape that would fire a specific
	// enumerated fail-site (spec §3.2 BLOCKER 3 proof) at outer scope
	// if l.fail were NOT sink-gated; with the Phase D gate in place,
	// the outer parse succeeds cleanly (matching master's pre-Phase-C
	// guarded-early-return behaviour). Each entry documents its target
	// fail-site by the construct that holds it — function, and where a
	// function holds several, the arm — and the sentinel it would trip.
	// (A file:line target, which is what these entries carried until
	// gqlc-kvil, points at unrelated code after any insertion above it and
	// gives no way to tell a moved fail-site from a deleted one.) Assertion
	// shape mirrors "authored CALL inside EXISTS suppression": bare
	// outer MATCH ... RETURN n. Future refactors that ungate any of
	// these fail-sites — or that break Phase D's fail-gate — will
	// regress the corresponding entry.
	"exists fail parity — hop range integer overflow": {
		// Target: the l.fail on the error from func edgeHopsFromRangeLiteral,
		// in collectEdge's OC_RangeLiteral branch (pattern.go). Grammar accepts
		// any IntegerLiteral; strconv.Atoi rejects one that overflows int64,
		// returning the wrapped "invalid integer in hop range" error via
		// l.fail. (The spec example `[r*-1]` is a grammar-level SyntaxError
		// — no minus in IntegerLiteral — so it never reaches the walker.
		// A digits-only overflow is the actual walker-reachable trigger.)
		src: "MATCH (n) WHERE exists { MATCH ()-[r*99999999999999999999]->() RETURN r }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	"exists fail parity — pattern predicate projection": {
		// Target: the isPatternPredicateAtom guard at the head of
		// func (l *listener) collectReturnItem (expr.go), which fails with
		// ErrPatternInProjection (pattern-shape
		// expression appears as a RETURN projection column, which the
		// model does not admit).
		src: "MATCH (n) WHERE exists { MATCH (m) RETURN (m)-->() }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	"exists fail parity — nested property target SET": {
		// Target: ErrNestedPropertyTarget from the propertyExpression arm of
		// func (l *listener) collectSetItem (expr.go) — the `%w: SET %s`
		// fail, not collectRemoveItem's `%w: REMOVE %s` twin. (SET target is a
		// two-hop property expression `n.a.b`; the model's Ref carries a
		// single property segment).
		src: "MATCH (n) WHERE exists { MATCH (m) SET m.a.b = 1 RETURN m }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	"exists fail parity — unwind byVar kind conflict against outer entity": {
		// Target: ErrVariableKindConflict from the `if _, clash :=
		// l.curPart.byVar[variable]; clash` sweep in func (l *listener)
		// collectUnwind (expr.go) — the first of that function's three
		// kind-conflict fails, ahead of the pathBindings and unwindBindings
		// sweeps. Inner UNWIND [1] AS x
		// under EXISTS runs collectUnwind (no suppression gate on the
		// handler); that sweep reads the OUTER part's byVar,
		// finds outer `x` (bound as a node by the outer MATCH), and would
		// fire l.fail there if not sink-gated. mergeBinding-path
		// version of this test would hit mergeBinding's own suppression
		// gate first, so this UNWIND-path trigger is the one that
		// genuinely exercises the Phase D fail-gate.
		src: "MATCH (x) WHERE exists { UNWIND [1] AS x RETURN x }\nRETURN x",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("x", nil))},
			Returns: []query.ReturnItem{
				{Name: "x", Value: query.NewRefProjection(query.Ref{Variable: "x"}, query.TypeNode{})},
			},
		}),
	},
	"exists fail parity — path vs unwind kind conflict": {
		// The `MATCH p = ()-->()` inside EXISTS binds `p` as a path
		// variable. Three fail-sites are reachable from the inner
		// walker on this input, in the order the walker hits them:
		// (1) func (l *listener) collectPatternPart's `l.fail(err)` on the
		// error from func NewPathBinding (internal/query/query.go) — "path
		// binding requires at least one member" fires first for empty-member
		// cases; this is what actually surfaces on this specific source
		// (verified first-party by linus-2 in the RED reproduction
		// on 7af1e6a). (2) the pathBindings sweep in func (l *listener)
		// collectUnwind (expr.go), the second of its three
		// ErrVariableKindConflict fails. (3) the unwindBindings loop at the
		// head of collectPatternPart (pattern.go), its path-vs-unwind
		// collision (ErrVariableKindConflict). Any of the three
		// firing without the Phase D gate would leak an outer
		// l.err; the pin is protective against all three regardless
		// of which one wins the race for a given source shape. What
		// matters for parity is that the outer parse succeeds and
		// the outer Query shape is the "one MATCH (n), RETURN n"
		// shape below — that assertion catches an ungated fail on
		// any of the three sentinels.
		src: "MATCH (n) WHERE exists { UNWIND [1] AS p MATCH p = ()-->() RETURN p }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
	},
	"exists fail parity — CALL unknown procedure": {
		// Target: ErrUnknownProcedure from the `sig, ok := l.registry.Lookup`
		// miss in func (l *listener) collectCall (call.go) — its first
		// fail-site. Unregistered procedure
		// under EXISTS; registry lookup fails, sink-gated fail no-ops.
		src: "MATCH (n) WHERE exists { CALL nope.proc() YIELD x RETURN x }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
		sigs: []procsig.Signature{{
			Name:    "test.echo",
			Params:  []procsig.Param{{Name: "in", Token: procsig.TokenInteger, Nullable: false}},
			Results: []procsig.Result{{Name: "out", Token: procsig.TokenString, Nullable: true}},
		}},
	},
	"exists fail parity — CALL arity mismatch": {
		// Target: ErrProcedureArity from collectCall's explicit-invocation
		// arity check (call.go). Registered proc expects
		// 1 arg, call passes 0. Sink-gated fail no-ops.
		src: "MATCH (n) WHERE exists { CALL test.echo() YIELD out RETURN out }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
		sigs: []procsig.Signature{{
			Name:    "test.echo",
			Params:  []procsig.Param{{Name: "in", Token: procsig.TokenInteger, Nullable: false}},
			Results: []procsig.Result{{Name: "out", Token: procsig.TokenString, Nullable: true}},
		}},
	},
	"exists fail parity — CALL unknown YIELD field": {
		// Target: ErrUnknownProcedure from the findResultByName miss in
		// func (l *listener) collectYieldItems (call.go), on unknown YIELD field
		// (one sentinel covers both name and field miss per Q1 ruling).
		// Registered proc has `out`, YIELD requests `bogus`. Sink-gated
		// fail no-ops.
		src: "MATCH (n) WHERE exists { CALL test.echo(1) YIELD bogus RETURN bogus }\nRETURN n",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{must(query.NewNodeBinding("n", nil))},
			Returns: []query.ReturnItem{
				{Name: "n", Value: query.NewRefProjection(query.Ref{Variable: "n"}, query.TypeNode{})},
			},
		}),
		sigs: []procsig.Signature{{
			Name:    "test.echo",
			Params:  []procsig.Param{{Name: "in", Token: procsig.TokenInteger, Nullable: false}},
			Results: []procsig.Result{{Name: "out", Token: procsig.TokenString, Nullable: true}},
		}},
	},
	// AUTHORED (Stage 14 §1.8 pin b): bound-var CALL argument
	// regression lock. MATCH binds n; CALL uses n.name — the
	// property expression records `n` on curPart.refs via arg-side
	// typeExpressionMining. Matched-pair counterpart of the mustReject
	// pin `authored CALL unbound var argument kill probe`. Passes as
	// an accept-path regression lock.
	"authored CALL bound-var argument regression lock": {
		src: "MATCH (n)\nCALL test.labels(n.name) YIELD label\nRETURN label",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewNodeBinding("n", nil)),
				must(query.NewCallBindingWithArgs("label", "test.labels", "label", query.TypeString{}, true, []query.CallArg{query.NewCallArg(query.TypeUnknown{})})),
			},
			Returns: []query.ReturnItem{
				{Name: "label", Value: query.NewRefProjection(query.Ref{Variable: "label"}, query.TypeString{})},
			},
		}),
		sigs: []procsig.Signature{{
			Name: "test.labels",
			Params: []procsig.Param{
				{Name: "in", Token: procsig.TokenString, Nullable: true},
			},
			Results: []procsig.Result{
				{Name: "label", Token: procsig.TokenString, Nullable: true},
			},
		}},
	},
	// AUTHORED (Stage 14 §1.8 pin c): standalone-CALL Returns
	// expansion is deterministic signature-declaration order. Two
	// results (a: INTEGER, b: STRING); the CALL has no YIELD, so the
	// expansion follows sig.Results order.
	//
	// gqlc-ls8.5 sig-audit keeper — sole member of both goldenTwinKeepers
	// (positive walk) and sigDivergentKeepers (negative-walk exemption).
	// Historical ledger row (Phase 1 sig-audit, retired at Phase 3;
	// pattern in git history + spec §3.2):
	//   authored CALL standalone Returns signature-declaration-order
	//     divergent  testdata/golden/Call3_07c57b301e10.golden.json
	//     sig[0]: pin=test.my.proc(in)::(a,b) corpus=test.my.proc(in)::(out)
	// Corpus Call3[1]'s Background declares a single result named `out`;
	// this pin's sigs field declares two results `a`,`b` to exercise
	// signature-declaration-order Returns expansion, which the golden's
	// single-column shape cannot assert. Retained permanently.
	"authored CALL standalone Returns signature-declaration-order": {
		src: "CALL test.my.proc(42)",
		want: oneBranch(query.Part{
			Bindings: []query.Binding{
				must(query.NewCallBindingWithArgs("a", "test.my.proc", "a", query.TypeInt{}, true, []query.CallArg{query.NewCallArg(query.TypeInt{})})),
				must(query.NewCallBindingWithArgs("b", "test.my.proc", "b", query.TypeString{}, true, []query.CallArg{query.NewCallArg(query.TypeInt{})})),
			},
			Returns: []query.ReturnItem{
				{Name: "a", Value: query.NewRefProjection(query.Ref{Variable: "a"}, query.TypeInt{})},
				{Name: "b", Value: query.NewRefProjection(query.Ref{Variable: "b"}, query.TypeString{})},
			},
			ReturnsAll: true,
		}),
		sigs: []procsig.Signature{{
			Name: "test.my.proc",
			Params: []procsig.Param{
				{Name: "in", Token: procsig.TokenNumber, Nullable: true},
			},
			Results: []procsig.Result{
				{Name: "a", Token: procsig.TokenInteger, Nullable: true},
				{Name: "b", Token: procsig.TokenString, Nullable: true},
			},
		}},
	},
	// AUTHORED (Stage 14 §1.8 pin d): YIELD…WHERE arg-mining probe.
	// The grammar admits `oC_YieldItems → … ( SP? oC_Where )?`;
	// the corpus is silent. Pin verifies the WHERE is walked for
	// parameter uses ($needle enters query.Parameters) without
	// disrupting the CallBinding shape.
	"authored CALL YIELD trailing WHERE parameter-mining probe": {
		src: "CALL test.labels() YIELD label WHERE label = $needle\nRETURN label",
		want: func() query.Query {
			q := oneBranch(query.Part{
				Bindings: []query.Binding{
					must(query.NewCallBinding("label", "test.labels", "label", query.TypeString{}, true)),
				},
				Returns: []query.ReturnItem{
					{Name: "label", Value: query.NewRefProjection(query.Ref{Variable: "label"}, query.TypeString{})},
				},
			})
			q.Parameters = []query.Parameter{{
				Name: "needle",
				Uses: []query.Use{query.NewExprUse(query.TypeBool{}, query.ExprInPredicate)},
			}}
			return q
		}(),
		sigs: []procsig.Signature{{
			Name: "test.labels",
			Results: []procsig.Result{
				{Name: "label", Token: procsig.TokenString, Nullable: true},
			},
		}},
	},
}

// must lifts a fallible model constructor into an expression usable in a struct
// literal: it panics if err is non-nil. The mustParse inputs are hard-coded valid
// values, so any error here is a programmer error and panic is the honest signal.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// markBareRefNode is the 5xg parser-test bridge to the unexported
// markReferencedInRequiredBarePattern mutator. It captures the value in an
// addressable local, flips the flag through the exported parser wrapper
// (query.MarkNodeBindingReferencedInRequiredBarePattern — the same symbol
// build.go uses), and returns the mutated value so it can sit inline in a
// struct-literal Bindings slice. Only used from mustParse pins that exercise
// the axis's true side (§5.1.1); every non-5xg pin stays byte-identical.
func markBareRefNode(b query.NodeBinding) query.NodeBinding {
	query.MarkNodeBindingReferencedInRequiredBarePattern(&b)
	return b
}

// markChainRefEdge is the 0kq parser-test bridge to the unexported
// markReferencedInRequiredChain mutator. It captures the value in an
// addressable local, flips the flag through the exported parser wrapper
// (query.MarkEdgeBindingReferencedInRequiredChain — the same symbol
// build.go uses), and returns the mutated value so it can sit inline in a
// struct-literal Bindings slice. Only used from mustParse pins that exercise
// the 0kq axis's true side (§6.1.1); every non-0kq pin stays byte-identical.
func markChainRefEdge(b query.EdgeBinding) query.EdgeBinding {
	query.MarkEdgeBindingReferencedInRequiredChain(&b)
	return b
}

func TestMustParse(t *testing.T) {
	for name, c := range mustParse {
		t.Run(name, func(t *testing.T) {
			p := newParserFor(t, c.sigs)
			got, err := p.Parse(strings.NewReader(c.src))
			require.NoError(t, err, "read-core query must parse: %q", c.src)
			require.Equal(t, c.want, got)
		})
	}
}

// newParserFor builds a cypher parser wired with a procedure signature
// registry populated from the given slice (or the empty registry if the
// slice is empty). Stage 14 pins targeting CALL supply signatures; pins
// that do not touch CALL leave sigs nil. Every registry construction is
// asserted valid at the test boundary — a malformed pin sig is a
// programmer error, not a runtime concern.
func newParserFor(t *testing.T, sigs []procsig.Signature) query.Parser {
	t.Helper()
	if len(sigs) == 0 {
		return cypher.New()
	}
	reg, err := procsig.NewRegistry(sigs)
	require.NoError(t, err, "test-side registry must be valid")
	return cypher.New(cypher.WithRegistry(reg))
}

// mustReject pairs out-of-scope/invalid read-core queries with the sentinel they
// must produce. Each query is verbatim from a .feature file (source named).
var mustReject = map[string]struct {
	query string
	want  error
	// sigs is Stage 14: per-pin procedure signatures the parser needs to
	// resolve CALL clauses in `query`. Empty for every pre-Stage-14 pin.
	sigs []procsig.Signature
}{
	// Stage 14 (Call1 [13]): standalone CALL against an unknown procedure.
	// The parser holds an empty (or non-covering) procedure registry, so
	// the collectCall lookup misses and raises ErrUnknownProcedure.
	// Verbatim from clauses/call/Call1.feature [13]; TCK error class
	// ProcedureError:ProcedureNotFound.
	"CALL unknown procedure standalone": {
		query: "CALL test.my.proc",
		want:  cypher.ErrUnknownProcedure,
	},
	// Stage 14 (Call1 [14]): in-query CALL against an unknown procedure.
	// Same fail-site as the standalone twin above — the two share
	// collectCall's registry-lookup step (spec §4.2 step 2). Verbatim
	// from clauses/call/Call1.feature [14].
	"CALL unknown procedure in-query": {
		query: "CALL test.my.proc() YIELD out\nRETURN out",
		want:  cypher.ErrUnknownProcedure,
	},
	// Stage 14 (Call1 [7]): standalone CALL with too few explicit
	// arguments. Signature declares two params; call passes one.
	// Statically provable from the registry, so bucket-1 reject via
	// ErrProcedureArity (spec §4.2 step 4). Verbatim from
	// clauses/call/Call1.feature [7]; TCK error class
	// SyntaxError:InvalidNumberOfArguments.
	"CALL too few explicit args (standalone)": {
		query: "CALL test.my.proc('Dobby')",
		want:  cypher.ErrProcedureArity,
		sigs: []procsig.Signature{{
			Name: "test.my.proc",
			Params: []procsig.Param{
				{Name: "name", Token: procsig.TokenString, Nullable: true},
				{Name: "in", Token: procsig.TokenInteger, Nullable: true},
			},
			Results: []procsig.Result{
				{Name: "out", Token: procsig.TokenInteger, Nullable: true},
			},
		}},
	},
	// Stage 14 (Call1 [9]): standalone CALL with too many explicit
	// arguments. Signature declares one param; call passes four. Same
	// fail-site as the too-few twin above. Verbatim from
	// clauses/call/Call1.feature [9].
	"CALL too many explicit args (standalone)": {
		query: "CALL test.my.proc(1, 2, 3, 4)",
		want:  cypher.ErrProcedureArity,
		sigs: []procsig.Signature{{
			Name: "test.my.proc",
			Params: []procsig.Param{
				{Name: "in", Token: procsig.TokenInteger, Nullable: true},
			},
			Results: []procsig.Result{
				{Name: "out", Token: procsig.TokenInteger, Nullable: true},
			},
		}},
	},
	// Stage 14 (Call1 [15]): YIELD binds a name already in imported
	// scope from a preceding WITH. Fail-site: buildPart's Stage-14
	// four-way sweep (spec §4.7) — the CallBinding `label` collides
	// with the imported name `label` from the WITH's export. Verbatim
	// from clauses/call/Call1.feature [15]; TCK error class
	// SyntaxError:VariableAlreadyBound. Reuses ErrVariableKindConflict
	// per the Stage-9 unwind-vs-unwind precedent (Q4 ruling).
	"CALL YIELD shadows imported name": {
		query: "WITH 'Hi' AS label\nCALL test.labels() YIELD label\nRETURN *",
		want:  cypher.ErrVariableKindConflict,
		sigs: []procsig.Signature{{
			Name: "test.labels",
			Results: []procsig.Result{
				{Name: "label", Token: procsig.TokenString, Nullable: true},
			},
		}},
	},
	// Stage 14 (Call5 [5]): YIELD intra-list rename collision — `YIELD
	// a, b AS a` — the second item's AS-alias equals the first item's
	// bare name. Fail-site: collectCall's intra-YIELD collision check
	// (spec §4.2 step 6). Verbatim from clauses/call/Call5.feature [5];
	// TCK error class SyntaxError:VariableAlreadyBound.
	"CALL YIELD intra rename collision (b AS a)": {
		query: "CALL test.my.proc(null) YIELD a, b AS a\nRETURN a",
		want:  cypher.ErrVariableKindConflict,
		sigs: []procsig.Signature{{
			Name: "test.my.proc",
			Params: []procsig.Param{
				{Name: "in", Token: procsig.TokenInteger, Nullable: true},
			},
			Results: []procsig.Result{
				{Name: "a", Token: procsig.TokenInteger, Nullable: true},
				{Name: "b", Token: procsig.TokenInteger, Nullable: true},
			},
		}},
	},
	// Stage 14 (Call5 [6]): YIELD intra-list rename collision — `YIELD
	// a AS c, b AS c` — two items rename to the same target. Same
	// fail-site as the Call5 [5] twin. Verbatim from
	// clauses/call/Call5.feature [6].
	"CALL YIELD intra rename collision (both to c)": {
		query: "CALL test.my.proc(null) YIELD a AS c, b AS c\nRETURN c",
		want:  cypher.ErrVariableKindConflict,
		sigs: []procsig.Signature{{
			Name: "test.my.proc",
			Params: []procsig.Param{
				{Name: "in", Token: procsig.TokenInteger, Nullable: true},
			},
			Results: []procsig.Result{
				{Name: "a", Token: procsig.TokenInteger, Nullable: true},
				{Name: "b", Token: procsig.TokenInteger, Nullable: true},
			},
		}},
	},
	// AUTHORED (gqlc-dvd1 / ruling-4w5 §1.3 row I1, §6): a WITH-trailing WHERE
	// reading a name the WITH DROPPED. The projection exports `t` only, so `a`
	// is not in the scope openCypher evaluates this WHERE against, and Neo4j
	// reports `a` not defined. Master ADMITTED it and committed $p ::
	// property:INT off the stale pre-projection binding of `a`.
	//
	// The fail-site is pairAddSub's appendRef at the `ref <cmp> $param` arm
	// (expr.go, the a→b orientation). Post-swap that appendRef is no longer a
	// leak: it writes `a` into the refs of the part the WITH OPENED, and
	// buildPart's referential-integrity sweep finds nothing binding it.
	//
	// This is the ACCEPTANCE NARROWING the change carries, and ADR 0045 is the
	// record of it. No resolver fixture can hold this shape: ErrUnboundVariable
	// is a parser sentinel, and both resolver harnesses require their fixtures
	// to parse (resolver_test.go loadQuery; sweep_test.go "must parse").
	"with-trailing where reads a dropped name": {
		query: "MATCH (a:Post)\nWITH a.title AS t WHERE a.id = $p\nRETURN t",
		want:  cypher.ErrUnboundVariable,
	},
	// AUTHORED (gqlc-dvd1 / ruling-4w5 §6 mutation row 3): the OPERAND-REVERSED
	// twin of the pin above. pairAddSub has two symmetric arms — one for
	// `ref <cmp> $param` and one for `$param <cmp> ref` — each with its own
	// appendRef call, and the corpus writes every comparison the first way
	// round. Without this pin, deleting the second arm's appendRef is a
	// mutation nothing kills, and the two arms ship on one witness.
	//
	// It is a separate fail-site, not a duplicate: the operands reach
	// refFromNonArithmetic in the other order and the two calls are distinct
	// statements. Verified as a mutation row rather than assumed — the row is in
	// the PR body.
	"with-trailing where reads a dropped name, operands reversed": {
		query: "MATCH (a:Post)\nWITH a.title AS t WHERE $p = a.id\nRETURN t",
		want:  cypher.ErrUnboundVariable,
	},
	// Stage 14 (Call1 [12]): in-query CALL with no YIELD followed by
	// RETURN referencing a would-be result column. In-query CALL
	// introduces NO CallBinding without a YIELD (spec §4.2 step 9), so
	// `RETURN out` names nothing in scope — falls out of the existing
	// buildPart refs-vs-scope sweep as ErrUnboundVariable. Verbatim
	// from clauses/call/Call1.feature [12]; TCK error class
	// SyntaxError:UndefinedVariable.
	"in-query CALL no YIELD RETURN references dropped result": {
		query: "CALL test.my.proc(1)\nRETURN out",
		want:  cypher.ErrUnboundVariable,
		sigs: []procsig.Signature{{
			Name: "test.my.proc",
			Params: []procsig.Param{
				{Name: "in", Token: procsig.TokenInteger, Nullable: true},
			},
			Results: []procsig.Result{
				{Name: "out", Token: procsig.TokenInteger, Nullable: true},
			},
		}},
	},
	// AUTHORED (Stage 14 §1.8 matched pair): a CALL argument references
	// an unbound variable. No preceding MATCH binds `m`, so the arg-
	// mining path records `m` on curPart.refs (spec §4.2 step 3), and
	// buildPart's referential-integrity sweep raises ErrUnboundVariable.
	// Matched-pair counterpart of the mustParse pin "authored CALL
	// bound-var argument regression lock" — that pin exercises the
	// accept-path with a bound `n`; this one exercises the reject-path
	// with an unbound `m`. Corpus is silent on this shape at the
	// clauses/call pinned tag.
	"authored CALL unbound var argument kill probe": {
		query: "CALL test.labels(m.name) YIELD label\nRETURN label",
		want:  cypher.ErrUnboundVariable,
		sigs: []procsig.Signature{{
			Name: "test.labels",
			Params: []procsig.Param{
				{Name: "in", Token: procsig.TokenString, Nullable: true},
			},
			Results: []procsig.Result{
				{Name: "label", Token: procsig.TokenString, Nullable: true},
			},
		}},
	},
	// AUTHORED (Stage 14 §1.8 Q1 fold-in): YIELD references a result
	// field the signature does not declare. Fail-site: collectCall's
	// YIELD-item enumeration (spec §4.2 step 6, first sub-item). Pins
	// the one-sentinel-covers-both ruling (Q1): registry-miss and
	// unknown-YIELD-field-miss share ErrUnknownProcedure, with the
	// wrapped message doing the sub-category disambiguation ("unknown
	// procedure result field: nofield on test.labels"). Corpus is
	// silent on this shape.
	"authored CALL YIELD unknown result field kill probe": {
		query: "CALL test.labels() YIELD nofield\nRETURN nofield",
		want:  cypher.ErrUnknownProcedure,
		sigs: []procsig.Signature{{
			Name: "test.labels",
			Results: []procsig.Result{
				{Name: "label", Token: procsig.TokenString, Nullable: true},
			},
		}},
	},
	// AUTHORED (Stage 12 amend §1.5): SET with a nested propertyExpression
	// target (n.a.b). The model's Ref carries a single Property, so a nested
	// LHS has no honest single-Ref shape — accept-and-truncate would claim
	// SET target n.a when the query says n.a.b, a wrong concrete claim about
	// the very field repository codegen consumes. The pinned-tag TCK
	// exercises zero such shapes (grep confirmed), so parse-reject is a
	// bucket-1 posture with zero corpus fallout. Real engines reject nested
	// SET anyway ("only directly attached properties can be set"), so the
	// fail-site aligns parser semantics with runtime semantics.
	"nested SET target": {
		query: "MATCH (n)\nSET n.a.b = 1\nRETURN n",
		want:  cypher.ErrNestedPropertyTarget,
	},
	// AUTHORED (Stage 12 amend §1.6): REMOVE with a nested propertyExpression
	// target (n.a.b). Same shape rule as nested SET — the Ref cannot
	// represent a multi-lookup target, and the pinned-tag TCK exercises zero
	// such shapes. Bucket-1 reject.
	"nested REMOVE target": {
		query: "MATCH (n)\nREMOVE n.a.b\nRETURN n",
		want:  cypher.ErrNestedPropertyTarget,
	},
	// (Stage 6: the two ErrUnsupportedProjection pins from Stages 3-5 —
	// "arithmetic over projection" and "unary-signed projection" — are RETIRED.
	// Their queries now parse as ExprProjection, and the sentinel is deleted;
	// see the mustParse cases "arithmetic over projection" and "unary-signed
	// projection" for the accept-path.)
	// (Stage 8: the "multi-type relationship" pin from Stages 0-7 — the
	// former ErrUnsupportedPattern fail-site — is RETIRED. The three
	// pattern shapes (named paths, variable-length, multi-type) now parse
	// under Stage 8's widened model; see the "multi-type edge" and its
	// siblings in mustParse for the accept-path. ErrUnsupportedPattern is
	// deleted from the sentinel set entirely — its last remaining fail-site
	// is retired.)
	// Return1 [2] returning an undefined variable -> ErrUnboundVariable
	"unbound variable": {
		query: "MATCH ()\nRETURN foo",
		want:  cypher.ErrUnboundVariable,
	},
	// AUTHORED: per-part scope (spec §4). WITH a.x AS n exports only the scalar
	// name "n" into the next part, so the final RETURN a references a name dropped
	// by the WITH — out of scope downstream -> ErrUnboundVariable. The fail-site is
	// build()'s per-part scope check (Stage 4). No verbatim corpus query exercises
	// the dropped-binding case cleanly at the pinned tag.
	"out of scope after with": {
		query: "MATCH (a)\nWITH a.x AS n\nRETURN a",
		want:  cypher.ErrUnboundVariable,
	},
	// Match1 [9] same variable as a relationship and a node in one pattern
	// (directed, so the kind conflict is what fires) -> ErrVariableKindConflict
	"variable kind conflict": {
		query: "MATCH ()-[r]->(r)\nRETURN r",
		want:  cypher.ErrVariableKindConflict,
	},
	// Match1 [6] parameter used as a whole node property map (not bindable to a
	// single property) -> ErrUnsupportedParameter
	"unsupported parameter": {
		query: "MATCH (n $param)\nRETURN n",
		want:  cypher.ErrUnsupportedParameter,
	},
	// AUTHORED: non-bare $p in SKIP/LIMIT — fail-site is
	// mineClauseSlotParameter's findParameters>0 branch (the Stage 1
	// fail-site cycles 1/2 introduced for the bare-vs-non-bare accept
	// rule). The cycle-3 audit of return-skip-limit/ verified every $p
	// in that dir is a bare atom, so no verbatim TCK query exercises
	// this shape at the pinned tag. Replace with the corpus entry when
	// a TCK bump adds one.
	"skip non-bare param": {
		query: "MATCH (n)\nRETURN n\nSKIP $p + 1",
		want:  cypher.ErrUnsupportedParameter,
	},
	// AUTHORED (Stage 9 fix round B1a): a named path (p = (a)-->(b))
	// followed by UNWIND [...] AS p in the same part is a three-way
	// kind clash — path vs unwind — the same class as the Stage-8
	// path-vs-entity check. Fail-site: collectUnwind scans
	// pathBindings for the same name and raises
	// ErrVariableKindConflict at listener time.
	"unwind name clashes with prior named path": {
		query: "MATCH p=(a)-->(b)\nUNWIND [1] AS p\nRETURN p",
		want:  cypher.ErrVariableKindConflict,
	},
	// AUTHORED (Stage 9 fix round B1b): the reversed order — UNWIND
	// binds p first, then MATCH p = (...) tries to introduce the same
	// name as a named-path binding. Fail-site: collectPattern scans
	// unwindBindings before appending the pathBinding.
	"named path clashes with prior unwind": {
		query: "UNWIND [1] AS p\nMATCH p=(a)-->(b)\nRETURN p",
		want:  cypher.ErrVariableKindConflict,
	},
	// AUTHORED (Stage 9 fix round B1c): two UNWINDs in the same part
	// binding the same variable — a self-collision the byVar check
	// alone missed (an UnwindBinding does not enter byVar). Fail-site:
	// collectUnwind also scans the existing unwindBindings.
	"unwind name reused within a part": {
		query: "UNWIND [1] AS x\nUNWIND [2] AS x\nRETURN x",
		want:  cypher.ErrVariableKindConflict,
	},
	// AUTHORED (Stage 9 fix round B2a): UNWIND [1,2] AS x binds x to a
	// scalar (int); the following MATCH (x) reuses the name in a
	// node-pattern position. Under Stage 9's initial (over-eager)
	// nameBoundAsUnwind skip, the node binding was silently discarded.
	// The rule: MATCH-reuse is legitimate only when the UNWIND element
	// type is node / edge / unknown; scalar elemType falls through to
	// mergeBinding → byVar collision → ErrVariableKindConflict.
	"unwind scalar reused as node match": {
		query: "UNWIND [1,2] AS x\nMATCH (x)\nRETURN x",
		want:  cypher.ErrVariableKindConflict,
	},
	// AUTHORED (Stage 9 fix round B2b): UNWIND [1,2] AS r binds r to a
	// scalar (int); the following MATCH (a)-[r]->(b) reuses r in an
	// edge-pattern position. Same rule as B2a: scalar elemType blocks
	// the skip and yields a byVar collision at MATCH time. Without the
	// gate, the edge binding was silently erased (a would be unrelated
	// to b to any downstream consumer).
	"unwind scalar reused as edge match": {
		query: "UNWIND [1,2] AS r\nMATCH (a)-[r]->(b)\nRETURN a,b,r",
		want:  cypher.ErrVariableKindConflict,
	},
	// AUTHORED (Stage 9 fix round B2c): UNWIND [1,2] AS b2 binds b2 to
	// a scalar (int); the following MATCH (b2:Label) reuses it in a
	// node-pattern position, this time with a label constraint. Same
	// rule as B2a: without the gate, the label constraint was silently
	// dropped alongside the node binding.
	"unwind scalar reused as labelled node match": {
		query: "UNWIND [1,2] AS b2\nMATCH (b2:Label)\nRETURN b2",
		want:  cypher.ErrVariableKindConflict,
	},
	// Stage 11 (gqlc-3r0 fold) — Pattern1 [22]: a pattern predicate used
	// as a scalar RETURN column. Verbatim corpus query — the TCK cites
	// SyntaxError:UnexpectedSyntax, a bucket-1 parse-shape rejection
	// (ADR 0007 §I). The fail-site is collectReturnItem's Stage-11
	// isPatternPredicateAtom check; retiring the two Pattern1 [22]/[23]
	// skiplist entries pushes both scenarios onto this fail-site.
	"pattern predicate in return projection": {
		query: "MATCH (n) RETURN (n)-[]->()",
		want:  cypher.ErrPatternInProjection,
	},
	// AUTHORED (Stage 13 §1.8, ruling Q3(b) kill-probe): unbound inline-
	// map ref via var-PROP. CREATE (a {name: b.c}) — `b` is not bound by
	// any preceding clause. Today's mineInlineMap walks OC_MapLiteral
	// values only for PARAMETER uses, never records `b`, so buildPart's
	// referential-integrity sweep sees no unbound ref and the query
	// parses silently — that is exactly the "silent info drop where
	// parser could reject" blocker the widening fixes. After GREEN,
	// mineInlineMap records `b` on curPart.refs and the sweep raises
	// ErrUnboundVariable. Textbook RED→GREEN pin, no wire delta.
	// Layer-1 counterpart: Create1[20] + Create2[24] come off the
	// skiplist (spec §5). Archetype: Create1[20]'s bare-var shape
	// (CREATE (b {name: missing})) — this pin uses var-PROP (b.c) to
	// lock the shape Create1[20] does not exercise.
	"authored create unbound inline map ref kill probe": {
		query: "CREATE (a {name: b.c})",
		want:  cypher.ErrUnboundVariable,
	},
	// AUTHORED (gqlc-rrtl): one relationship variable re-bound to two
	// disjoint type sets in one part. The TCK has no scenario for it —
	// the shape is legal openCypher that simply matches nothing, so no
	// TCK error class covers it — and the sentinel taxonomy is ours.
	// Fail-site: mergeBinding's edge arm, where the occurrences'
	// candidate sets intersect to empty. The full behavioural table
	// (which shapes reach it, what the surviving set is when the
	// intersection is non-empty) lives in pattern_test.go; this pin
	// exists so the sentinel is reachable from the canonical sweep.
	"relationship variable re-bound to a disjoint type": {
		query: "MATCH (:Person)-[r:AUTHORED]->(:Post), (:Person)-[r:LIKES]->(:Post) RETURN r",
		want:  cypher.ErrUnsatisfiableRelationshipType,
	},
	// AUTHORED (gqlc-y25yo): a delimited identifier whose decoded text is
	// empty. The grammar admits it — oC_EscapedSymbolicName's body is a
	// star over "any char but backtick", so it matches zero characters —
	// and no TCK scenario writes one, so there is nothing verbatim to
	// take. Fail-site: refuseEmptyIdentifiers, the pre-walk sweep in
	// listener.walk. It is a refusal because "" is the model's own
	// ABSENCE sentinel in two positions a decoded identifier reaches
	// (rawBinding.variable for an anonymous pattern element, Ref.Property
	// for a bare variable reference), so the empty name has no spelling
	// that does not collide with a name that was never written. The label
	// position below is arbitrary among the positions the sweep covers:
	// the sweep is one chokepoint over every oC_SymbolicName in the tree,
	// not a per-position check.
	"empty delimited identifier": {
		query: "MATCH (n:``) RETURN n",
		want:  cypher.ErrEmptyIdentifier,
	},
	// AUTHORED (gqlc-jjot2.1): an aggregate call with no argument. The
	// grammar admits any argument count and no TCK scenario writes one,
	// so there is nothing verbatim to take; the query is the fuzz probe's
	// reproducer, which panicked the aggregate classifier before the
	// refusal existed. Fail-site: refuseCallArity, the pre-walk
	// sweep in listener.walk. The per-function and per-position rows live
	// in aggregate_arity_test.go; this pin exists so the sentinel is
	// reachable from the canonical sweep.
	"zero-argument aggregate call": {
		query: "RETURN Count()",
		want:  cypher.ErrAggregateArity,
	},
	// AUTHORED (gqlc-jjot2.16): a hop-range bound past int64. The grammar
	// admits an integer literal of any length and no TCK scenario writes
	// one; the query is the fuzz finding's reproducer. Fail-site:
	// edgeHopsFromRangeLiteral. The per-position and per-spelling rows live
	// in hop_range_test.go; this pin exists so the sentinel is reachable
	// from the canonical sweep.
	"hop-range bound past int64": {
		query: "MATCH()-[*9227000000000000000]-()RETURN 0",
		want:  cypher.ErrIntegerOverflow,
	},
	// VERBATIM from Return6 [14] Aggregates in aggregates, which expects
	// SyntaxError: NestedAggregation. Until gqlc-jjot2.12 this was a
	// mustParse row and the scenario sat on the skiplist under
	// catGroupingKeySemantic: the outer count entered the model and the
	// inner count(*) stayed an invisible rich sub-expression. Fail-site:
	// refuseNestedAggregate, under the pre-walk sweep refuseCallArity. The
	// per-shape rows live in aggregate_arity_test.go.
	"aggregates in aggregates": {
		query: "RETURN count(count(*))",
		want:  cypher.ErrNestedAggregate,
	},
	// AUTHORED (gqlc-jjot2.12): a built-in scalar function with no
	// argument. The grammar admits any argument count and no TCK scenario
	// writes one. Fail-site: refuseScalarArity, under the pre-walk sweep
	// refuseCallArity. The per-function rows live in
	// aggregate_arity_test.go.
	"zero-argument scalar function call": {
		query: "RETURN size()",
		want:  cypher.ErrFunctionArity,
	},
	// AUTHORED (gqlc-jjot2.31): list literals nested one past
	// nesting.MaxDepth. Fail-site: Parse, on the lexed tokens before the
	// parser runs; the per-bracket rows live in nesting_test.go.
	"brackets nested past the depth limit": {
		query: "RETURN " + strings.Repeat("[", nesting.MaxDepth+1) + strings.Repeat("]", nesting.MaxDepth+1),
		want:  cypher.ErrNestingTooDeep,
	},
}

func TestMustReject(t *testing.T) {
	for name, tc := range mustReject {
		t.Run(name, func(t *testing.T) {
			p := newParserFor(t, tc.sigs)
			got, err := p.Parse(strings.NewReader(tc.query))
			require.Error(t, err, "out-of-scope query must be rejected: %q", tc.query)
			require.Equal(t, query.Query{}, got, "model must be the zero value on error")
			require.ErrorIs(t, err, tc.want)
		})
	}
}

// mustRejectGrammar pairs each verbatim/authored query with the grammar-level
// parse failure it must produce — i.e. an ANTLR-level syntax error, not one
// of the six domain sentinels. The pin still asserts (a) non-nil error and
// (b) zero-value Query, so a future grammar widening that silently accepts
// the shape fails loudly. TestSentinelReachability is NOT run against this
// map because there is no domain sentinel to reach (Stage 13 §4.4, A1).
var mustRejectGrammar = map[string]struct {
	query string
	// sigs is Stage 14: some grammar-reject pins carry corpus-verbatim
	// signatures alongside their queries. The ANTLR grammar rejects
	// before the listener consults the registry, so signatures are
	// documentation-only here — they mirror the TCK background step
	// intent verbatim.
	sigs []procsig.Signature
}{
	// Stage 13 (A1 fold-in): MERGE grammar admits exactly ONE oC_PatternPart
	// (Cypher.g4 §oC_Merge : MERGE SP? oC_PatternPart ( SP oC_MergeAction )*).
	// A comma-separated second pattern part fails at the ANTLR-generated
	// parser before the listener runs — no domain sentinel raised.
	"merge multiple pattern parts": {
		query: "MERGE (a), (b)",
	},
	// Stage 14: in-query CALL disallows implicit invocation. The grammar
	// (Cypher.g4 §oC_InQueryCall) requires oC_ExplicitProcedureInvocation
	// (parens), so `CALL test.my.proc YIELD out` fails at ANTLR before
	// the listener runs. Verbatim from clauses/call/Call2.feature [4],
	// which carries the @skipGrammarCheck tag in the TCK for exactly
	// this posture.
	"in-query CALL with implicit invocation": {
		query: "CALL test.my.proc YIELD out\nRETURN out",
		sigs: []procsig.Signature{{
			Name: "test.my.proc",
			Params: []procsig.Param{
				{Name: "in", Token: procsig.TokenInteger, Nullable: true},
			},
			Results: []procsig.Result{
				{Name: "out", Token: procsig.TokenInteger, Nullable: true},
			},
		}},
	},
	// Stage 14: in-query CALL disallows YIELD *. The grammar
	// (Cypher.g4 §oC_InQueryCall) permits YIELD only over an
	// oC_YieldItems list — the '*' alternative is on
	// oC_StandaloneCall exclusively. Verbatim from clauses/call/
	// Call5.feature [7], which carries the @skipGrammarCheck tag in
	// the TCK for exactly this posture.
	"in-query CALL with YIELD *": {
		query: "CALL test.my.proc('Stefan', 1) YIELD *\nRETURN city, country_code",
		sigs: []procsig.Signature{{
			Name: "test.my.proc",
			Params: []procsig.Param{
				{Name: "name", Token: procsig.TokenString, Nullable: true},
				{Name: "id", Token: procsig.TokenInteger, Nullable: true},
			},
			Results: []procsig.Result{
				{Name: "city", Token: procsig.TokenString, Nullable: true},
				{Name: "country_code", Token: procsig.TokenInteger, Nullable: true},
			},
		}},
	},
}

func TestMustRejectGrammar(t *testing.T) {
	for name, tc := range mustRejectGrammar {
		t.Run(name, func(t *testing.T) {
			p := newParserFor(t, tc.sigs)
			got, err := p.Parse(strings.NewReader(tc.query))
			require.Error(t, err, "grammar-invalid query must be rejected: %q", tc.query)
			require.Equal(t, query.Query{}, got, "model must be the zero value on error")
		})
	}
}

// allSentinels is the canonical list of Parse sentinels TestSentinelReachability
// sweeps against, read from the package under test so this list cannot drift
// from the one the codegen fixture loader resolves fully-qualified names
// against. A new sentinel must be exercised by a mustReject case; a removed one
// must be dropped from both. Stage 6 retired ErrUnsupportedProjection: the
// projection classifier now accepts every scalar expression at RETURN / WITH
// position. Stage 8 retired ErrUnsupportedPattern. Stage 11 added
// ErrPatternInProjection. Stage 12 added ErrNestedPropertyTarget. Stage 14
// retires ErrUnsupportedClause entirely (its last fail-site was CALL, which is
// supported after Stage 14) and adds ErrUnknownProcedure and ErrProcedureArity.
var allSentinels = cypher.AllSentinels()

// TestSentinelReachability is the bidirectional sweep (mirroring schema/gql): the
// set of sentinels the mustReject cases cover must be a subset of the canonical
// set, and every canonical sentinel must be reachable by some mustReject case.
// It fails if a sentinel is declared but never exercised (orphaned), or if a case
// maps to a sentinel missing from the canonical list (stray or renamed).
//
// The run-A note that used to sit here said ErrUnboundVariable and
// ErrVariableKindConflict had no mustReject case and that this test was expected
// to fail; run B landed those cases and the test has been green since, so the
// note was describing a state the tree no longer has.
//
// Both directions are quantified over a set, so on empty inputs each holds
// vacuously. Measured (bd gqlc-v1w8): drop every mustReject entry (keeping the
// struct type so it compiles) AND gut allSentinels in errors.go to `[]error{}`,
// and this test passed, rc=0, no "[no tests to run]".
//
// The census guard below closes that, and it is deliberately ONE guard and not
// two. The canonical list going empty on its own is already caught by the
// in-loop canonical[tc.want] assertion, which then fires on the first mustReject
// case. Adding a matching guard on allSentinels would make BOTH read
// non-load-bearing under mutation, because either alone still kills the row.
func TestSentinelReachability(t *testing.T) {
	canonical := make(map[error]bool, len(allSentinels))
	for _, s := range allSentinels {
		canonical[s] = true
	}

	require.NotEmpty(t, mustReject,
		"no mustReject case exists, so both directions below hold vacuously and this sweep reconciles nothing against nothing")

	covered := make(map[error]bool)
	for _, tc := range mustReject {
		require.True(t, canonical[tc.want], "mustReject maps to non-canonical sentinel %q", tc.want)
		covered[tc.want] = true
	}

	for _, s := range allSentinels {
		require.True(t, covered[s], "sentinel %q has no mustReject case", s)
	}
}

// --- golden-twin invariant (gqlc-ls8.5 Phase 1; Phase 2 drain + tightening) ---

// goldenTwinKeepers is the Class-A shape-mirror keeper list per §1.2 of
// docs/specs/cypher-golden-test-migration.md. Drained to empty by Phase 2's
// mustParse deletions; repopulated at Phase 3 with the single sig-divergent
// Class-A survivor so the positive walk asserts against the post-migration
// keeper set — a Phase-3 TCK bump that DROPS the underlying scenario would
// silently strip the golden out from under this pin's `sigDivergentKeepers`
// exemption, and the positive walk catches that scenario-DROP failure mode
// which the negative walk cannot detect by construction. The list intentionally
// carries the same single key as `sigDivergentKeepers`: they are logically
// distinct exemption sets (positive-walk assert-target vs negative-walk
// exemption), and both are load-bearing. Kept as an inline []string so a
// reviewer diffing any future re-population against §1.2 can verify the
// additions line-by-line.
var goldenTwinKeepers = []string{
	"authored CALL standalone Returns signature-declaration-order",
}

// sigDivergentKeepers is the closed allowlist of sig-carrying Class-A pins
// whose (uri, name, src) triple has a corpus scenario with a golden but
// whose authored `sigs` field diverges from the scenario's Background sigs
// — legitimately kept to assert the divergent shape the wire-face golden
// cannot record. The one member was identified by the Phase-1 sig-audit
// ledger (retired at Phase 3; the ledger pattern lives in git history and
// spec §3.2) and preserved with an in-file comment quoting the divergence
// reason at the pin's declaration. Serves as the negative walk's per-pin
// exemption in place of a `len(pin.sigs) > 0` breadth exemption (which
// would remain a permanent bypass for future Background-equal sig-carrying
// duplicates and defeat the point of the negative walk).
var sigDivergentKeepers = map[string]struct{}{
	"authored CALL standalone Returns signature-declaration-order": {},
}

// TestMustParseGoldenTwins is the dual-invariant coverage-no-shrink gate for
// the gqlc-ls8.5 golden-test migration (§3.1 of the migration spec).
//
// Positive walk (bounded by goldenTwinKeepers): each named keeper must exist
// in mustParse, its src must appear verbatim in the harvested corpus, and a
// golden must exist on disk for its (uri, name, src) triple. Catches TCK
// bumps that DROP a scenario a listed keeper depends on.
//
// Negative walk (bounded by current mustParse): no pin may exist whose src
// is verbatim in the corpus AND has a golden on disk — the shape-mirror
// duplication pattern Phase 2 exists to delete. Catches TCK bumps that ADD a
// scenario whose src collides with an authored pin, plus any future PR that
// reintroduces the pattern.
//
// Both invariants share one harvestExecutingScenarios(t, readCoreDirs) input
// and one corpus-src set derived from it. Positive-walk assertion 3
// (golden-exists) uses goldenPath(&scenarioState{...}) — the same key the
// acceptance harness mints against — so a keeper whose triple loses its
// golden fails immediately.
//
// Permanent invariant (linus-3 methodology ruling). Phase 2 drained the
// inline keeper list and tightened the negative walk's sig-carrying
// exemption from a length check to an explicit sigDivergentKeepers
// allowlist so no future sig-carrying duplicate slips past; Phase 3
// repopulated goldenTwinKeepers with the sig-divergent survivor so the
// positive walk asserts scenario-DROP failure mode against a non-empty
// keeper set.
func TestMustParseGoldenTwins(t *testing.T) {
	scenarios := harvestExecutingScenarios(t, readCoreDirs)
	require.NotEmpty(t, scenarios, "no corpus scenarios harvested — TCK vendoring or paths are wrong")

	// Index scenarios by src for the positive walk's (uri, name) lookup and
	// build the corpus-src set the negative walk consults.
	byQuery := make(map[string][]scenarioMeta, len(scenarios))
	corpusSrcs := make(map[string]bool, len(scenarios))
	for _, sc := range scenarios {
		byQuery[sc.query] = append(byQuery[sc.query], sc)
		corpusSrcs[sc.query] = true
	}

	// Positive walk: each keeper's src is in the corpus AND its golden exists.
	for _, key := range goldenTwinKeepers {
		pin, ok := mustParse[key]
		require.Truef(t, ok, "keeper %q missing from mustParse", key)
		matches := byQuery[pin.src]
		require.NotEmptyf(t, matches, "keeper %q src not in corpus: %q", key, pin.src)
		// A src may back multiple scenarios (outline expansion); at least one
		// must mint a golden that resolves on disk.
		var found bool
		for _, sc := range matches {
			path := goldenPath(&scenarioState{name: sc.name, uri: sc.uri, query: sc.query})
			if _, err := os.Stat(path); err == nil {
				found = true
				break
			}
		}
		require.Truef(t, found, "keeper %q: no golden on disk for any (uri, name, src) triple", key)
	}

	// Negative walk: no mustParse pin has (src-in-corpus AND golden-exists).
	// Two exemption sets: goldenTwinKeepers (positive-walk survivors) and
	// sigDivergentKeepers (the audit-approved sig-carrying survivor whose
	// authored `sigs` diverges from the corpus Background). Anything else
	// with (src-in-corpus AND golden-exists) is residual shape-mirror
	// duplication and fires the walk.
	for key, pin := range mustParse {
		if !corpusSrcs[pin.src] {
			continue
		}
		if _, isKeeper := keeperSet()[key]; isKeeper {
			continue
		}
		if _, isDivergent := sigDivergentKeepers[key]; isDivergent {
			continue
		}
		for _, sc := range byQuery[pin.src] {
			path := goldenPath(&scenarioState{name: sc.name, uri: sc.uri, query: sc.query})
			if _, err := os.Stat(path); err != nil {
				continue
			}
			t.Errorf("residual shape-mirror pin: %q → %s (delete the pin or add it to sigDivergentKeepers with an in-file comment naming the divergence)", key, path)
			break
		}
	}
}

// keeperSet materialises goldenTwinKeepers as a set for the negative walk's
// O(1) exemption check. Rebuilt per call — the list is small and the test
// runs once per invocation, so caching costs more than it saves.
func keeperSet() map[string]struct{} {
	out := make(map[string]struct{}, len(goldenTwinKeepers))
	for _, k := range goldenTwinKeepers {
		out[k] = struct{}{}
	}
	return out
}

// --- corpus harvest for property tests ---

// corpusQueries returns every "When executing query" block in the read-core
// feature dirs, in a stable order, so the property tests range over the real
// corpus rather than hand-authored queries.
func corpusQueries(t *testing.T) []string {
	t.Helper()
	queries := harvestExecutingQueries(t, readCoreDirs)
	require.NotEmpty(t, queries, "no corpus queries harvested — TCK vendoring or paths are wrong")
	return queries
}

// --- properties (rapid) over the parsed read-core corpus ---
//
// These assert the model invariants Stage 0 guarantees for any query that parses.
// In run A no corpus query parses (the stub returns errNotImplemented), so the
// "parses" precondition is never met and the body's invariant checks do not run;
// to keep the property tests honest implementation-gap failures rather than
// vacuous passes, each first requires that the must-parse corpus actually parses.

// TestPropertyReadCoreParses is the precondition guard for the richer invariant
// properties below: every curated read-core query must parse. If it ever fails,
// the property tests below would pass vacuously, so this is the gate.
// gqlc-ls8.5 Phase 1: input rewritten to iterate the harvested corpus rather
// than mustParse, per §3.4 of the golden-test migration spec — matches the
// docstring ("every curated read-core query must parse") and survives Phase 2's
// mustParse shrinkage. Per-scenario sigs come from the same gherkin walk (Background
// `there exists a procedure` step, run through parseProcedureSignature).
func TestPropertyReadCoreParses(t *testing.T) {
	all := harvestExecutingScenarios(t, readCoreDirs)
	require.NotEmpty(t, all, "no corpus scenarios harvested — TCK vendoring or paths are wrong")
	positives := make([]scenarioMeta, 0, len(all))
	for _, sc := range all {
		if sc.positive {
			positives = append(positives, sc)
		}
	}
	require.NotEmpty(t, positives, "no positive-outcome scenarios harvested — outcome regexes may have drifted")
	rapid.Check(t, func(rt *rapid.T) {
		sc := rapid.SampledFrom(positives).Draw(rt, "scenario")
		parser := newParserFor(t, sc.sigs)
		if _, err := parser.Parse(strings.NewReader(sc.query)); err != nil {
			rt.Fatalf("read-core query did not parse: %q: %v", sc.query, err)
		}
	})
}

// TestPropertyReferentialIntegrity asserts every Ref and edge-endpoint variable
// resolves to a binding, named bindings are unique, and parameters are deduped in
// first-appearance order — over every corpus query that parses. Skips a query the
// parser rejects (out of scope), so it exercises only parsed models.
func TestPropertyReferentialIntegrity(t *testing.T) {
	corpus := corpusQueries(t)
	rapid.Check(t, func(rt *rapid.T) {
		src := rapid.SampledFrom(corpus).Draw(rt, "query")
		q, err := cypher.New().Parse(strings.NewReader(src))
		if err != nil {
			return // rejected (out of scope) — nothing to check
		}
		assertReferentialIntegrity(rt, q, src)
		assertNamedBindingsUnique(rt, q, src)
		assertParametersDeduped(rt, q, src)
	})
}

// assertReferentialIntegrity checks each part's refs (return-item refs and edge
// endpoints) resolve against that part's bindings OR a name the prior part's WITH
// exported into it (the per-part scope §4). It threads the exported-name set left
// to right across parts within each branch; parameters are query-wide and must
// resolve against the union of every part's bindings and projected names. The
// projected names are there because a WHERE after a WITH compares against the
// WITH's aliases (`WITH count(a) AS c WHERE c = $p`, admitted by gqlc-dvd1), so
// a parameter use may name an alias that no MATCH bound.
func assertReferentialIntegrity(rt *rapid.T, q query.Query, src string) {
	allNamed := make(map[string]bool)
	for _, br := range q.Branches {
		for _, part := range br.Parts {
			for _, b := range part.Bindings {
				if v := bindingVariable(b); v != "" {
					allNamed[v] = true
				}
			}
			for _, r := range part.Returns {
				allNamed[r.Name] = true
			}
		}
	}

	for _, br := range q.Branches {
		imported := make(map[string]bool) // names the prior part exported into this one
		for _, part := range br.Parts {
			named := make(map[string]bool)
			for k := range imported {
				named[k] = true
			}
			for _, b := range part.Bindings {
				if v := bindingVariable(b); v != "" {
					named[v] = true
				}
			}
			resolves := func(v string) bool { return v != "" && named[v] }

			for _, b := range part.Bindings {
				switch bb := b.(type) {
				case query.EdgeBinding:
					for _, ep := range []query.Endpoint{bb.Source(), bb.Target()} {
						if ve, ok := ep.(query.VarEndpoint); ok && !resolves(ve.Variable()) {
							rt.Fatalf("endpoint variable %q has no binding in %q", ve.Variable(), src)
						}
					}
				case query.PathBinding:
					// Stage 8 (fix round, B1): every named member must resolve
					// to a binding of the matching kind in the same part.
					// Anonymous members carry no name, so no lookup is done.
					for i, m := range bb.Members() {
						if m.Anonymous() {
							continue
						}
						v := m.Variable()
						if !resolves(v) {
							rt.Fatalf("path %q member %d %q has no binding in %q", bb.Variable(), i, v, src)
						}
						assertPathMemberKindAgrees(rt, part, bb, i, m, src)
					}
				}
			}
			for _, r := range part.Returns {
				switch v := r.Value.(type) {
				case query.RefProjection:
					if !resolves(v.Ref().Variable) {
						rt.Fatalf("return ref %q has no binding in %q", v.Ref().Variable, src)
					}
				case query.LiteralProjection:
					// A literal traces back to no binding — referential check is N/A.
				case query.FuncProjection:
					for _, ref := range v.Refs() {
						if !resolves(ref.Variable) {
							rt.Fatalf("func projection ref %q has no binding in %q", ref.Variable, src)
						}
					}
				case query.AggregateProjection:
					for _, ref := range v.Refs() {
						if !resolves(ref.Variable) {
							rt.Fatalf("aggregate projection ref %q has no binding in %q", ref.Variable, src)
						}
					}
				case query.ExprProjection:
					// Stage 6: a rich scalar expression's refs are the union of
					// every var/var.prop atom the typer walked into. Every one
					// must resolve — the referential-integrity invariant is
					// unchanged; the variant is new.
					for _, ref := range v.Refs() {
						if !resolves(ref.Variable) {
							rt.Fatalf("expr projection ref %q has no binding in %q", ref.Variable, src)
						}
					}
				default:
					rt.Fatalf("return item has unknown Projection variant %T in %q", r.Value, src)
				}
			}

			// Compute the set this part exports into the next: under WITH *, the
			// whole in-scope set carries forward; otherwise each return item's Name.
			next := make(map[string]bool)
			if part.ReturnsAll {
				for k := range named {
					next[k] = true
				}
			} else {
				for _, r := range part.Returns {
					next[r.Name] = true
				}
			}
			imported = next
		}
	}

	for _, p := range q.Parameters {
		for _, u := range p.Uses {
			switch use := u.(type) {
			case query.PropertyUse:
				if !allNamed[use.Ref().Variable] {
					rt.Fatalf("parameter %q use ref %q has no binding in %q", p.Name, use.Ref().Variable, src)
				}
			case query.ClauseSlotUse:
				// A clause-slot use has no Variable — referential check is N/A.
			case query.ExprUse:
				// Stage 6 §4: an ExprUse carries the enclosing expression's
				// result type and a projection/predicate discriminator; no Ref
				// to check. The parameter's own type is inferred later.
			default:
				rt.Fatalf("parameter %q has unknown Use variant %T in %q", p.Name, u, src)
			}
		}
	}
}

// assertNamedBindingsUnique checks named bindings are unique within each part
// (uniqueness is per-part scope, not query-wide — a name re-MATCHed in a later
// part is a fresh binding there).
func assertNamedBindingsUnique(rt *rapid.T, q query.Query, src string) {
	for _, br := range q.Branches {
		for _, part := range br.Parts {
			seen := make(map[string]bool)
			for _, b := range part.Bindings {
				v := bindingVariable(b)
				if v == "" {
					continue // anonymous edges are each their own binding
				}
				if seen[v] {
					rt.Fatalf("named binding %q appears more than once in a part in %q", v, src)
				}
				seen[v] = true
			}
		}
	}
}

func assertParametersDeduped(rt *rapid.T, q query.Query, src string) {
	seen := make(map[string]bool)
	for _, p := range q.Parameters {
		if seen[p.Name] {
			rt.Fatalf("parameter %q is not deduped in %q", p.Name, src)
		}
		seen[p.Name] = true
		if len(p.Uses) == 0 {
			rt.Fatalf("parameter %q has no uses (D4 invariant) in %q", p.Name, src)
		}
	}
}

// bindingVariable reads the variable of any binding variant via its accessor.
// Stage 8: PathBinding joins the sum with an always-non-empty variable.
// Stage 9: UnwindBinding joins the sum with an always-non-empty variable.
// Stage 14: CallBinding joins the sum with an always-non-empty variable. It was
// missing here until FuzzCypherParse's seeds met a parsed CALL: the corpus
// property parses with no registry, so every CALL was refused before it.
func bindingVariable(b query.Binding) string {
	switch v := b.(type) {
	case query.NodeBinding:
		return v.Variable()
	case query.EdgeBinding:
		return v.Variable()
	case query.PathBinding:
		return v.Variable()
	case query.UnwindBinding:
		return v.Variable()
	case query.CallBinding:
		return v.Variable()
	default:
		return ""
	}
}

// assertPathMemberKindAgrees checks a named path member's kind matches the
// resolved binding's kind in the same part: a NamedNodeMember must resolve
// to a NodeBinding, a NamedEdgeMember to an EdgeBinding. This is the
// referential-integrity guard the string-only members representation
// could not offer — under the tagged sum, a mismatch is a parser bug.
func assertPathMemberKindAgrees(rt *rapid.T, part query.Part, pb query.PathBinding, i int, m query.PathMember, src string) {
	name := m.Variable()
	for _, b := range part.Bindings {
		if bindingVariable(b) != name {
			continue
		}
		switch b.(type) {
		case query.NodeBinding:
			if m.Kind() != query.BindingNode {
				rt.Fatalf("path %q member %d (%q) is %s in the path but the part binds it as node in %q",
					pb.Variable(), i, name, m.Kind().String(), src)
			}
		case query.EdgeBinding:
			if m.Kind() != query.BindingEdge {
				rt.Fatalf("path %q member %d (%q) is %s in the path but the part binds it as edge in %q",
					pb.Variable(), i, name, m.Kind().String(), src)
			}
		}
		return
	}
}

// TestComprehensionPaths pins Query.ComprehensionPaths on the shapes the
// Pattern2 goldens do not hold (bd gqlc-btge). The EXISTS row is the one that
// holds recordComprehensionPath's suppression guard: a MATCH p = ... inside
// EXISTS is not collected either, so the two spellings stay in step.
func TestComprehensionPaths(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{
			"an anonymous comprehension records nothing",
			"MATCH (a) RETURN [(a)-->(b) | b] AS bs", nil,
		},
		{
			"source order, not sorted, with duplicates kept",
			"MATCH (a) RETURN [q = (a)-->() | q] AS x, [p = (a)<--() | p] AS y, [q = (a)--() | q] AS z",
			[]string{"q", "p", "q"},
		},
		{
			"nested in another comprehension's body",
			"MATCH (a) RETURN [(a)-->(b) | [q = (b)-->() | q]] AS x",
			[]string{"q"},
		},
		{
			"inside EXISTS it is suppressed",
			"MATCH (a) WHERE EXISTS { MATCH (a)-->(b) WHERE size([p = (b)-->() | p]) > 0 RETURN b } RETURN a", nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q, err := cypher.New().Parse(strings.NewReader(tc.src))
			require.NoError(t, err)
			require.Equal(t, tc.want, q.ComprehensionPaths)
		})
	}
}
