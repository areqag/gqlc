package cypher_test

import (
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/grammar/cypher/gen"
	"github.com/chibidi-io/gqlc/internal/query"
	"github.com/chibidi-io/gqlc/internal/query/cypher"
)

// --- the ref-valued-leaf certificate, parser side (gqlc-t0bk, spec
// docs/specs/model-change-f45qn-ref-valued-leaves.md §4 and §7) ---
//
// The certificate is what lets the resolver fill a rich projection's committed
// TypeUnknown leaf from the schema. It asserts three things (§2): the leaf
// values are exactly the projection's Refs, the Refs are exhaustive, and the
// committed type's list spine agrees with the value's actual structure. The
// mint predicate is the only thing standing behind all three, so this table
// pins both sides of every line it draws — a REFUSED row is worth nothing
// without the accepted row one character away from it.

// TestCertificateMintPredicate walks the shapes the mint predicate must
// separate. The two mint sites are read through the same table because they
// answer the same question about the same argument grammar; what differs is
// which projection variant carries the answer.
func TestCertificateMintPredicate(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want bool
	}{
		// --- ExprProjection: uniform ref-tree list literals ---
		{
			// The bead's own shape. Both elements are bare property
			// lookups at one depth, so list<unknown>'s single leaf holds
			// nothing but ref values.
			name: "a flat list of property lookups mints",
			src:  "MATCH (p:Person) RETURN [p.id, p.age] AS xs",
			want: true,
		},
		{
			name: "a list of bare variables mints",
			src:  "MATCH (p:Person) RETURN [p, p] AS xs",
			want: true,
		},
		{
			name: "a single-element list mints",
			src:  "MATCH (p:Person) RETURN [p.id] AS xs",
			want: true,
		},
		{
			// Depth is not the stopping rule. The spine is already
			// committed in the type as list<list<unknown>>, so the bit
			// adds nothing and a cap would be defended by nothing.
			name: "a uniformly nested list mints at depth two",
			src:  "MATCH (p:Person) RETURN [[p.id], [p.age]] AS xs",
			want: true,
		},
		{
			// Ragged LENGTHS are fine — the committed type has one leaf
			// per level regardless of how many values sit at each. Only
			// ragged DEPTH breaks clause 3.
			name: "nested lists of different lengths mint",
			src:  "MATCH (p:Person) RETURN [[p.id, p.age], [p.id]] AS xs",
			want: true,
		},
		{
			// §2 clause 3's falsifier, and the reason the predicate
			// returns a depth rather than a bool. This commits
			// list<unknown> — ONE leaf for two value shapes — so a fill
			// would type p.age as a list and [p.id]'s contents as a
			// scalar. Both confidently wrong.
			name: "mixed depth does not mint",
			src:  "MATCH (p:Person) RETURN [[p.id], p.age] AS xs",
			want: false,
		},
		{
			// The falsifier for inferring from the flat ref set alone:
			// this carries the same one ref as [p.id], which mints.
			name: "a scalar literal beside a ref does not mint",
			src:  "MATCH (p:Person) RETURN [p.id, 3] AS xs",
			want: false,
		},
		{
			name: "a parameter beside a ref does not mint",
			src:  "MATCH (p:Person) RETURN [p.id, $x] AS xs",
			want: false,
		},
		{
			name: "a null beside a ref does not mint",
			src:  "MATCH (p:Person) RETURN [p.id, null] AS xs",
			want: false,
		},
		{
			// It touches a ref without being its value (§2 clause 1).
			name: "a subscripted ref does not mint",
			src:  "MATCH (p:Person) RETURN [p.tags[0]] AS xs",
			want: false,
		},
		{
			// Reading this as the ref p.ul would fill the element with the
			// whole record's shape.
			name: "a field of a property does not mint",
			src:  "MATCH (p:Person) RETURN [p.ul.u] AS xs",
			want: false,
		},
		{
			// A fold is not a lookup. The refs are p.id and p.age either
			// way, which is exactly why the certificate exists.
			name: "arithmetic over refs does not mint",
			src:  "MATCH (p:Person) RETURN [p.id + p.age] AS xs",
			want: false,
		},
		{
			name: "a function call over a ref does not mint",
			src:  "MATCH (p:Person) RETURN [size(p.tags)] AS xs",
			want: false,
		},
		{
			// An accessor that is non-nil holds nothing here. There are no
			// leaves to certify, and list<unknown> must stay unknown.
			name: "an empty list does not mint",
			src:  "MATCH (p:Person) RETURN [] AS xs",
			want: false,
		},
		{
			// TypeMap carries no value types, so there is no leaf to fill
			// even though every value is a ref (§9 non-goal).
			name: "a map literal of refs does not mint",
			src:  "MATCH (p:Person) RETURN {a: p.id, b: p.age} AS m",
			want: false,
		},
		{
			// The WITH-position projection mints on the same predicate,
			// and the carried alias inherits its type downstream for free.
			name: "a WITH-position list literal mints",
			src:  "MATCH (p:Person) WITH [p.id, p.age] AS xs RETURN xs",
			want: true,
		},

		// --- AggregateProjection: collect alone ---
		{
			// collect(T) = list<T> puts the operand's values at the leaf
			// verbatim, which is the certificate's claim exactly.
			name: "collect over a property lookup mints",
			src:  "MATCH (p:Person) RETURN collect(p.id) AS xs",
			want: true,
		},
		{
			name: "DISTINCT does not block minting",
			src:  "MATCH (p:Person) RETURN collect(DISTINCT p.id) AS xs",
			want: true,
		},
		{
			name: "collect over a certified list literal mints",
			src:  "MATCH (p:Person) RETURN collect([p.id, p.age]) AS xs",
			want: true,
		},
		{
			name: "collect over a rich operand does not mint",
			src:  "MATCH (p:Person) RETURN collect(size(p.tags)) AS xs",
			want: false,
		},
		{
			// sum commits the result of a FOLD: the leaf holds a value no
			// ref ever held, so clause 1 is false however ref-shaped the
			// operand is. Pinned against the collect row above, which
			// differs only in the function name.
			//
			// This is the one third of sum/min/max that stayed false when
			// spec ruling-p9qgu split the trio, and the decline is
			// PERMANENT rather than deferred (§3.2): committing the
			// operand's width fails ADR 0037 reads on data the schema
			// permits, and committing a wider width is a claim about the
			// driver's accumulator the schema cannot make.
			name: "sum over a ref does not mint",
			src:  "MATCH (p:Person) RETURN sum(p.id) AS s",
			want: false,
		},

		// --- AggregateProjection: min/max, at depth 0 exactly ---
		{
			// min/max SELECT rather than fold — the result is one of the
			// operand's own values, unchanged — so a depth-0 operand does
			// put a ref's own value at the leaf and clause 1 holds
			// (ruling-p9qgu §3.1). Pinned against the sum row above, which
			// differs only in the function name, so the pair isolates
			// function identity as the thing that splits the trio.
			name: "min over a ref mints",
			src:  "MATCH (p:Person) RETURN min(p.id) AS s",
			want: true,
		},
		{
			name: "max over a ref mints",
			src:  "MATCH (p:Person) RETURN max(p.id) AS s",
			want: true,
		},
		{
			// A bare binding is depth 0 too, so it mints HERE and the
			// resolver degrades it there — min(n) is not a
			// ResolvedProperty and falls to any in selectionProjectionType,
			// not at this predicate. The certificate is a claim about
			// SHAPE; this row records that the two questions are answered
			// in different places.
			name: "min over a bare binding mints",
			src:  "MATCH (p:Person) RETURN min(p) AS s",
			want: true,
		},
		{
			// The depth-0 clause, and the row it exists for. collect over
			// this same operand mints (see above), because any depth puts
			// refs at a list spine's leaf; min does not, because min over a
			// list orders LISTS, and whether a list ordering is
			// well-defined enough to type its result is a question the
			// ruling does not open. Dropping `d == 0` flips this row and
			// leaves every other row in this table alone.
			name: "min over a certified list literal does not mint",
			src:  "MATCH (p:Person) RETURN min([p.id, p.age]) AS s",
			want: false,
		},
		{
			name: "max over a certified list literal does not mint",
			src:  "MATCH (p:Person) RETURN max([p.id, p.age]) AS s",
			want: false,
		},
		{
			name: "min over a rich operand does not mint",
			src:  "MATCH (p:Person) RETURN min(size(p.tags)) AS s",
			want: false,
		},
		{
			// avg is engine-dependent — its unknown may mean "the server
			// decides", which no schema lookup is entitled to overwrite.
			name: "avg over a ref does not mint",
			src:  "MATCH (p:Person) RETURN avg(p.id) AS s",
			want: false,
		},
		{
			// count's result is TypeInt with no unknown leaf, and it is
			// not collect, so the bit stays false on both counts.
			name: "count over a ref does not mint",
			src:  "MATCH (p:Person) RETURN count(p.id) AS s",
			want: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, leavesAreRefs(t, tc.src))
		})
	}
}

// leavesAreRefs parses src and reports the certificate on the LAST part's sole
// return item. The last part is what a WITH-position row needs: `WITH [...] AS
// xs RETURN xs` mints on the WITH part, and reading the first part would make
// that row pass for the wrong reason. A single return item is required so a
// row cannot silently read a neighbour's projection.
func leavesAreRefs(t *testing.T, src string) bool {
	t.Helper()

	q, err := cypher.New().Parse(strings.NewReader(src))
	require.NoError(t, err, "the row's query must parse for its answer to mean anything")
	require.Len(t, q.Branches, 1)
	parts := q.Branches[0].Parts
	require.NotEmpty(t, parts)

	// The WITH-position row's answer lives on the part that mints, not the
	// part that projects the carried alias.
	for i := len(parts) - 1; i >= 0; i-- {
		require.Len(t, parts[i].Returns, 1, "part %d projects more than one item", i)
		switch p := parts[i].Returns[0].Value.(type) {
		case query.ExprProjection:
			return p.LeavesAreRefs()
		case query.AggregateProjection:
			return p.LeavesAreRefs()
		}
	}
	t.Fatalf("no rich projection in %q; the row cannot answer the question it asks", src)
	return false
}

// TestCertificateMintPredicateArityClause pins the predicate's len(args) == 1
// clause for collect and min/max. Their refs at two arguments are p.id and
// p.age at one depth — indistinguishable from collect([p.id, p.age]), which
// mints — and a call over two arguments has no defined leaf for a fill to land
// on. Parse refuses such a call with ErrAggregateArity before the mint site
// (bd gqlc-jjot2.12), so the rows call the predicate directly on the
// arguments of a raw ANTLR parse; the one-argument row beside each is the
// control that the tree reaches the predicate at all.
func TestCertificateMintPredicateArityClause(t *testing.T) {
	for _, tc := range []struct {
		name string
		fn   query.AggregateFunc
		src  string
		want bool
	}{
		{"collect over one argument mints", query.AggCollect, "RETURN collect(p.id)", true},
		{"collect over two arguments does not mint", query.AggCollect, "RETURN collect(p.id, p.age)", false},
		{"min over one argument mints", query.AggMin, "RETURN min(p.id)", true},
		{"min over two arguments does not mint", query.AggMin, "RETURN min(p.id, p.age)", false},
		{"max over two arguments does not mint", query.AggMax, "RETURN max(p.id, p.age)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, cypher.AggregateLeavesAreRefs(tc.fn, callArguments(t, tc.src)))
		})
	}
}

// callArguments parses src with the generated parser alone — no listener, so
// no refusal — and returns the argument expressions of its one function call.
func callArguments(t *testing.T, src string) []gen.IOC_ExpressionContext {
	t.Helper()
	cp := gen.NewCypherParser(antlr.NewCommonTokenStream(gen.NewCypherLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	var calls []gen.IOC_FunctionInvocationContext
	var find func(antlr.Tree)
	find = func(n antlr.Tree) {
		if fi, ok := n.(gen.IOC_FunctionInvocationContext); ok {
			calls = append(calls, fi)
		}
		for i := 0; i < n.GetChildCount(); i++ {
			find(n.GetChild(i))
		}
	}
	find(cp.OC_Cypher())
	require.Len(t, calls, 1, "%q must spell exactly one function call", src)
	return calls[0].AllOC_Expression()
}
