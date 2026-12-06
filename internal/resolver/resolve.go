package resolver

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/procsig"
	"github.com/chibidi-io/gqlc/internal/query"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// resolve is the R5 kernel: it walks q.Branches left-to-right, resolves each
// branch's Part chain via resolveBranch, certifies branch-0 column compatibility
// against every other branch (§4.3), witnesses each parameter Use against the
// exact lexical Part's scope in its lexical branch (fvo per ADR 0008 amendment
// 2026-07-06; the pre-fvo any-valid-witness rule at §4.2.4 retires), and folds
// Part.Distinct + UnionKind into ValidatedQuery.Distinct (§3.2/§4.7).
func resolve(q query.Query, s schema.Schema, r procsig.Registry) (ValidatedQuery, error) {
	if len(q.Branches) == 0 {
		// Defensive tripwire; the parser's buildBranch guarantees >= 1
		// (Query is a builder-maintained product type). Unreachable via parse.
		return ValidatedQuery{}, fmt.Errorf("%w: empty branches", ErrOutOfR0Scope)
	}
	// The pattern-comprehension spelling of admitLocalBindings' path-binding
	// refusal: refused for the same reason, wherever the comprehension sits
	// and whether or not p reaches a column.
	if len(q.ComprehensionPaths) > 0 {
		return ValidatedQuery{}, fmt.Errorf("%w: path binding %q in a pattern comprehension", ErrOutOfR0Scope, q.ComprehensionPaths[0])
	}

	branchCols := make([][]Column, len(q.Branches))
	branchScopeTables := make([][]partScope, len(q.Branches))

	// One evidence value for the whole query, not one per branch: the
	// wrong-orientation survival rule asks whether a type reached ANY candidate
	// set anywhere, and a UNION whose two arms draw the same alternation both
	// ways is the mirrored idiom the rule exists to keep quiet.
	var orientation orientationEvidence

	for b, branch := range q.Branches {
		cols, uses, ev, err := resolveBranch(branch, s, r)
		if err != nil {
			return ValidatedQuery{}, err
		}
		branchCols[b] = cols
		branchScopeTables[b] = useSitesToScopes(uses)
		orientation.absorb(ev)
	}

	columns, err := unionColumns(branchCols)
	if err != nil {
		return ValidatedQuery{}, err
	}

	params, err := unifyParameterUsesAcrossBranches(q.Parameters, branchScopeTables, s)
	if err != nil {
		return ValidatedQuery{}, err
	}

	return ValidatedQuery{
		Columns:    columns,
		Parameters: params,
		Statement:  StatementKind(q.StatementKind),
		Distinct:   computeDistinct(q),
		// Last, and only on the success path: a query that fails resolution
		// gets one verdict, the error (ADR 0032).
		//
		// ADR 0032's lane leads. generate.go prints warnings ahead of the
		// diagnostics on the reasoning that a misspelled relationship type is
		// the likeliest cause of the refusal below them, and that argument is
		// about the 0032 lane specifically.
		Warnings: append(
			undeclaredRelationshipTypeWarnings(q, s),
			wrongOrientationDropWarnings(orientation)...),
	}, nil
}

// partScope captures the resolver-typed binding tables in effect at one Part —
// enough for the top-level parameter walker to witness every Use against the
// Part whose Ref names an in-scope binding. Threaded out of resolveBranch via
// parameterUseSite (one site per Part; the caller reconstructs scopes at
// walk time).
//
// Methods (Contains, PropertyUseWitness, WitnessUse) live in scope.go
// alongside partScope's producer (scope.Snapshot).
type partScope struct {
	nodeTypes       map[string]schema.NodeType
	nodeCands       map[string][]schema.NodeType
	edgeTypes       map[string]schema.EdgeType
	edgeCands       map[string][]schema.EdgeKey
	edgeBindings    map[string]query.EdgeBinding
	nullableBinding map[string]bool
}

// useSitesToScopes is the adapter from resolveBranch's []parameterUseSite (its
// pinned second return) to a []partScope the top-level walker consumes. Every
// parameterUseSite in R5 wraps one Part's scope snapshot.
func useSitesToScopes(sites []parameterUseSite) []partScope {
	out := make([]partScope, 0, len(sites))
	for _, s := range sites {
		out = append(out, s.scope)
	}
	return out
}

// branchState is the resolver-typed carry from Part K to Part K+1 within one
// branch (§4.2.1). All maps nil for Part 0 (empty carry).
//
// exportedOptionalGroup carries the OPTIONAL-group id of a WITH-carried
// binding across the Part boundary. Group ids are per-query and unique across
// the whole parse (§3.3), so a carried id cannot collide with a local id in
// the downstream Part. Demotion of a member proven in Part K+1 pulls the
// whole carried group via the ay9 fixed-point in demoteNullableInPlace.
type branchState struct {
	exportedNodeTypes map[string]schema.NodeType
	exportedNodeCands map[string][]schema.NodeType
	// exportedPluralByInference carries the scope lane of the same name for
	// the plural bindings exportedNodeCands carries. nodeCands cannot answer
	// it — its values are the same []schema.NodeType whether the binding went
	// plural by label satisfaction or by Phase B inference — and it selects
	// which of the two category-grained sentinels the downstream whole-entity
	// refusal fires (errors.go). Without it an unlabelled binding crossing a
	// WITH is reported as a label fault the query names no label for.
	exportedPluralByInference map[string]bool

	exportedEdgeTypes       map[string]schema.EdgeType
	exportedEdgeKeys        map[string]schema.EdgeKey
	exportedEdgeCands       map[string][]schema.EdgeKey
	exportedEdgeBindings    map[string]query.EdgeBinding
	exportedNullableBinding map[string]bool
	exportedOptionalGroup   map[string]int
	// exportedPassiveGroups carries the OPTIONAL groups a name joined only as
	// a passive member (optionalGroups): proving the group proves the name,
	// not the reverse.
	exportedPassiveGroups map[string][]int
	// exportedGroupImplies carries optionalGroups.implies: which groups
	// being proven proves which others, whether or not any name that
	// established it survives the WITH.
	exportedGroupImplies  map[int][]int
	exportedResolvedTypes map[string]ResolvedType
	exportedCallTypes     map[string]callBindingSlot
	exportedOrder         []string
}

// callBindingSlot carries the resolver-side view of a CallBinding at a Part's
// Phase A1: the bridged Stage-6 result type (spec §4.1).
type callBindingSlot struct {
	resultType query.Type
}

// parameterUseSite is resolveBranch's second-return element (pinned type per
// R5 §2.2). In this implementation each site carries one Part's resolved-scope
// snapshot — enough for the top-level unifier to witness every Use against
// the scope its emission-time (branch, part) attribution selects (§4.2.4).
// Witnessing runs at the top-level resolve() after every branch has resolved
// its Parts, because a Use may live in any branch.
type parameterUseSite struct {
	scope partScope
}

// resolveBranch walks a branch's Parts left-to-right, threading a branchState
// carry. Returns the final Part's resolved column list (with grouping-key bits
// filled), the aggregated parameter-Use witnesses collected across every Part,
// the branch's accumulated edge-closure evidence, and the first failure
// encountered.
//
// Pinned signature per R5 §2.2 / team-lead brief, plus the orientationEvidence
// return: the wrong-orientation-drop detector's survival rule is query-wide, so
// its evidence has to leave the branch the same way parameter uses do rather
// than be decided inside one.
func resolveBranch(branch query.Branch, s schema.Schema, r procsig.Registry) ([]Column, []parameterUseSite, orientationEvidence, error) {
	if len(branch.Parts) == 0 {
		// Defensive tripwire; parser's buildBranch guarantees >= 1.
		return nil, nil, orientationEvidence{}, fmt.Errorf("%w: empty parts", ErrOutOfR0Scope)
	}

	var carry branchState
	var allUses []parameterUseSite
	var evidence orientationEvidence
	var finalCols []Column
	var finalPart query.Part
	lastIdx := len(branch.Parts) - 1

	for k, part := range branch.Parts {
		cols, exported, uses, ev, err := resolvePart(part, carry, s, r, k == lastIdx)
		if err != nil {
			return nil, nil, orientationEvidence{}, err
		}
		allUses = append(allUses, uses...)
		evidence.absorb(ev)
		carry = exported
		if k == lastIdx {
			finalCols = cols
			finalPart = part
		}
	}

	// Grouping-key discovery runs only for the final Part (§4.5). The
	// per-column bit lives on ValidatedQuery.Columns (§3.2.1); no other
	// consumer reads it. Non-final Parts fold via exportedResolvedTypes.
	fillGroupingKeys(finalCols, finalPart)
	return finalCols, allUses, evidence, nil
}

// resolvePart runs the per-Part kernel: R4's Phase A/B/C for the local
// bindings, R4's Phase D nullability with a carry-seed extension (§4.6),
// carried-scope-seeded binding tables (§4.2.3), projection walk with
// AggregateProjection support (§4.5) and RETURN * / WITH * expansion (§4.4),
// and per-Part parameter-Use witness collection (§4.2.4). Returns the Part's
// column list (unfilled GroupingKey; filled by resolveBranch on the final
// Part), the branchState exported to Part K+1 (§4.2.2), the parameter-Use
// witnesses collected inside this Part, and the edge-closure evidence the
// wrong-orientation-drop detector reads.
//
// final says whether this is the branch's last Part. Only the projection walk
// reads it: a non-final Part's columns are discarded by resolveBranch, so its
// projection is a carry rather than a user-visible column and a bare `WITH v`
// naming a plural binding need not name a single type there (§4.4).
func resolvePart(part query.Part, carry branchState, s schema.Schema, r procsig.Registry, final bool) ([]Column, branchState, []parameterUseSite, orientationEvidence, error) {
	sc := newScope(carry)
	sc.Ingest(part)

	if err := admitLocalBindings(sc, s, r); err != nil {
		return nil, branchState{}, nil, orientationEvidence{}, err
	}

	// Phase D (§4.6) runs ABOVE Phases A2/B/C. The invariant, which replaces R4's
	// "Phase D reads Phase C's committed shapes":
	//
	//	Phase D is parse-local. It reads each binding's own Nullable /
	//	OptionalGroup / Hops / ReferencedIn* flags and the carry (nullableBinding
	//	seed, carriedGroups), and no table Phases A2/B/C write. Phases B and C
	//	consume Phase D's demotedGroups through witnessesItsEndpoints, so Phase D
	//	completes before CloseEdges runs.
	//
	// R4 §2.2 stated the opposite order and gave a reason for it — "the demotion
	// algorithm reads committed edge shapes … by their committed resolvedEdgeKey
	// / resolvedEdgeCand / edgeBindings state" — describing a helper
	// `demoteNullable(bindings, edgeBindings, edgeKeys, edgeCands)` taking those
	// tables. The shipped DemoteNullability takes none of them: ay9 and 5xg
	// rewrote it around OPTIONAL-group membership and qualifiedDemoter, which
	// reads the binding's own Hops() off the parse. The constraint the old order
	// was built around stopped binding when that rewrite landed, and nobody
	// noticed until bd gqlc-o8oc needed the other direction (R4 §2.2 corrected
	// in the same change).
	//
	// The move is what makes the refinement in witnessesItsEndpoints reachable
	// at all: sc.demotedGroups is nil until this runs, and a nil map reads false
	// for every id, so under the old order the widened guard silently answers
	// the pre-refinement answer on every input. That failure is silent by
	// construction, so the order is witnessed by a test rather than by a panic —
	// TestAProvenOptionalGroupWitnessesItsEndpoints' proven row, which refuses
	// again if these two calls move back below CloseEdges.
	//
	// A future demotion regime that DOES need committed edge shapes must run as
	// a separate later pass; moving Phase D back is not available to it.
	//
	// Nullability seed already ran at newScope (the carry's nullable bindings
	// landed in sc.nullableBinding). Local Bindings override the carry before
	// demotion runs so Part K+1 that re-MATCHes an OPTIONAL-carried `b` sees
	// sc.nullableBinding["b"] = false.
	sc.SeedLocalNullability()
	sc.DemoteNullability()

	// Phase A2 (defer unfulfilled endpoint edges) + Phase B (infer
	// unlabelled nodes) + Phase C (retry deferred edges), all
	// scope-internal per spec §2.2.
	if err := sc.CloseEdges(s); err != nil {
		return nil, branchState{}, nil, orientationEvidence{}, err
	}

	// Phase E (R6 §4.1): effect validation. Runs after Phase D so effect
	// targets see the same schema-committed binding tables and
	// effective-nullability map that the projection walk sees. First
	// failure short-circuits.
	if err := sc.ValidateEffects(s); err != nil {
		return nil, branchState{}, nil, orientationEvidence{}, err
	}

	// Projection walk (§4.4): scopeOrder + materialiseReturns +
	// per-item projectionType, all on scope. Populates sc.scopeOrder,
	// sc.items, sc.columns for Export.
	if err := sc.ResolveProjections(s, final); err != nil {
		return nil, branchState{}, nil, orientationEvidence{}, err
	}

	// Emit this Part's scope snapshot as one parameterUseSite. The
	// top-level unifier walks every parameter's Uses against every
	// scope; a PropertyUse witnesses at the scope whose tables contain
	// its Ref's binding (§4.2.4).
	site := parameterUseSite{scope: sc.Snapshot()}

	// Build the exported branchState for Part K+1. R7 §4.6 adds the
	// exportedCallTypes lane for CALL YIELD carry-forward. Names
	// surviving WITH keep their Part-K OPTIONAL group id via
	// exportedOptionalGroup, so downstream Parts can close cross-Part
	// group demotion via the ay9 fixed point.
	return sc.columns, sc.Export(), []parameterUseSite{site}, sc.orientation, nil
}

// admitLocalBindings runs Phase A1: local labelled-node / edge / call
// admission. The unlabelled-node arm defers to Phase B (InferUnlabelled reads
// s.bindings and picks them up). Bind* runs the cross-lane shadow cascade and
// the R5/R7 conflict checks.
func admitLocalBindings(sc *scope, s schema.Schema, r procsig.Registry) error {
	// The cross-lane kind check runs before the admission loop, so it reads the
	// carry seed alone — no local Bind* has overwritten a lane yet. It has to
	// precede BindNode as well as Phase B: the labelled and edge spellings of
	// the fault never reach inference. See scope.ValidateCarriedKinds.
	if err := sc.ValidateCarriedKinds(); err != nil {
		return err
	}
	for _, b := range sc.bindings {
		switch bb := b.(type) {
		case query.NodeBinding:
			if err := admitLabelledNode(sc, bb, s); err != nil {
				return err
			}
		case query.EdgeBinding:
			if err := admitEdge(sc, bb, s); err != nil {
				return err
			}
		case query.CallBinding:
			if err := sc.BindCall(bb, r); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: %s binding", ErrOutOfR0Scope, b.Kind())
		}
	}
	return nil
}

// admitLabelledNode is Phase A1's NodeBinding arm. An unlabelled binding is
// not admitted here at all — Phase B picks it up.
func admitLabelledNode(sc *scope, b query.NodeBinding, s schema.Schema) error {
	if len(b.Labels()) == 0 {
		return nil
	}
	nts, err := resolveNodeLabels(b.Labels(), s)
	if err != nil {
		return err
	}
	if len(nts) == 1 {
		return sc.BindNode(b, nts[0])
	}
	return sc.BindNodeCands(b, nts)
}

// admitEdge is Phase A1's EdgeBinding arm.
func admitEdge(sc *scope, b query.EdgeBinding, s schema.Schema) error {
	if err := sc.BindEdge(b); err != nil {
		return err
	}
	// An inline endpoint carries a label expression but no variable, so
	// it is not in sc.bindings and admitLabelledNode never reaches it. Ask it
	// the same question here that a var spelling gets, at the same phase:
	// the two are the same pattern and must refuse the same way.
	//
	// Satisfiability is a property of the expression and the schema
	// alone, so an unsatisfiable set means no row can ever stand there and
	// there was never an edge to look for. Left to edge closure it fell
	// through to the SPELLED key, which no declared type carries, and
	// refused as a missing EDGE — inviting the author to go declare
	// `Person-[WORKS_AT]->Company&Desk`, a thing no node could be an
	// endpoint of (bd gqlc-jqix).
	for _, ep := range []query.Endpoint{b.Source(), b.Target()} {
		ie, inline := ep.(query.InlineEndpoint)
		if !inline || len(ie.Labels()) == 0 {
			continue
		}
		if _, err := resolveNodeLabels(ie.Labels(), s); err != nil {
			return err
		}
	}
	return nil
}

// fillGroupingKeys populates Column.GroupingKey for branch 0's final Part per
// §4.5.2. Grouping mode is entered when Returns contains at least one
// aggregate — either as a top-level AggregateProjection OR embedded inside
// an ExprProjection (ContainsAggregate() == true). In grouping mode,
// ExprProjection is a grouping key iff ContainsAggregate() == false
// (ADR 0008 amendment 2026-07-06).
func fillGroupingKeys(cols []Column, part query.Part) {
	// ReturnsAll and a non-empty Returns are NOT mutually exclusive: a
	// standalone CALL ... YIELD sets both, with Returns holding the yielded
	// items index-aligned to cols. What does hold is the weaker claim —
	// neither a `RETURN *` expansion (Returns empty) nor a YIELD item list
	// can carry an AggregateProjection, so the hasAggregate gate below could
	// not fire for a ReturnsAll Part regardless.
	if part.ReturnsAll {
		return
	}
	if !returnsContainAggregate(part.Returns) {
		return
	}
	// Grouping applies. Non-aggregate items are keys; ExprProjection is a
	// key iff it does NOT contain a nested aggregate.
	for i, item := range part.Returns {
		switch v := item.Value.(type) {
		case query.RefProjection, query.LiteralProjection, query.FuncProjection:
			cols[i].GroupingKey = true
		case query.ExprProjection:
			if !v.ContainsAggregate() {
				cols[i].GroupingKey = true
			}
		}
		// AggregateProjection stays false (the aggregate itself is not a key).
	}
}

func returnsContainAggregate(returns []query.ReturnItem) bool {
	for _, item := range returns {
		switch v := item.Value.(type) {
		case query.AggregateProjection:
			return true
		case query.ExprProjection:
			if v.ContainsAggregate() {
				return true
			}
		}
	}
	return false
}

// unionColumnTypeArm is the phrase that separates ErrUnionColumnMismatch's type
// arm from its count and name arms. All three carry the same sentinel, so
// errors.Is cannot tell them apart, and the resolver test derives which invalid
// fixtures reach the type arm by matching this phrase in the message. It is
// spliced into the format string below rather than transcribed into the sweep's
// regexp, so the two cannot drift apart and leave the coverage sweep matching
// nothing.
//
// That same splice is why the sweep cannot also be what pins the phrase: built
// from this constant, it admits the same fixture set whatever the phrase says,
// and rewriting this line to " zzz " once left the entire suite green. The one
// literal copy is invalidFixtureContains["union_column_type_mismatch.cypher"] —
// an invalid fixture, so it carries no golden and -update cannot reach it.
const unionColumnTypeArm = " projects "

// unionColumns runs the R5 UNION column compatibility check (§4.3) and
// returns the result columns. Every branch's column list must equal branch
// 0's index-wise on count, name, and type, with one widening: a column that
// differs across branches only in nullability, its own or a list element's,
// is nullable there in the result (gqlc-jjot2.53, the R5 §4.3 amendment).
// Without it, every demotion that made one branch more precise could turn an
// accepted UNION into a refusal.
//
// All three arms name the failing side of the comparison before branch 0. The
// count and name arms lead with it outright; the type arm leads with the column,
// which is the one thing the two branches agree on, and then gives the failing
// branch's projection first. The direction is arbitrary; the consistency is not,
// because one error that reads in two directions makes the reader re-derive
// which number is the culprit on every arm.
//
// Whether branch 0 should lead instead was asked under gqlc-eb5j and answered
// no. Branch 0 does define the result columns (R5 §3.1), which is the argument
// for it, but the reader arrives at this message already knowing that and
// looking for the branch to go and edit — which is branch b. Kept as it is, so
// this is a settled question rather than an open one; PR #717 had already moved
// the type arm to this direction deliberately, and all three arms move together
// or not at all.
func unionColumns(branchCols [][]Column) ([]Column, error) {
	base := branchCols[0]
	if len(branchCols) < 2 {
		return base, nil
	}
	out := slices.Clone(base)
	for b := 1; b < len(branchCols); b++ {
		other := branchCols[b]
		if len(other) != len(base) {
			return nil, fmt.Errorf("%w: branch %d has %d columns; branch 0 has %d", ErrUnionColumnMismatch, b, len(other), len(base))
		}
		for i := range base {
			if other[i].Name != base[i].Name {
				return nil, fmt.Errorf("%w: branch %d column %d named %q; branch 0 named %q", ErrUnionColumnMismatch, b, i, other[i].Name, base[i].Name)
			}
			widened, ok := widenNullability(out[i].Type, other[i].Type)
			if !ok {
				return nil, fmt.Errorf("%w: column %q"+unionColumnTypeArm+"%s in branch %d but %s in branch 0", ErrUnionColumnMismatch, base[i].Name, describeColumnType(other[i].Type), b, describeColumnType(base[i].Type))
			}
			out[i].Type = widened
		}
	}
	return out, nil
}

// widenNullability returns a with b's nullability ORed in, when a and b are
// the same type up to Nullable: their own, and for a list, its element's at
// every depth. Any other difference is a mismatch.
func widenNullability(a, b ResolvedType) (ResolvedType, bool) {
	if la, ok := a.(ResolvedList); ok {
		lb, ok := b.(ResolvedList)
		if !ok {
			return a, false
		}
		el, ok := widenNullability(la.Element, lb.Element)
		if !ok {
			return a, false
		}
		la.Element = el
		la.Nullable = la.Nullable || lb.Nullable
		return la, true
	}
	an, aok := withNullable(a, false)
	bn, bok := withNullable(b, false)
	if !aok || !bok || !resolvedTypeEqual(an, bn) {
		return a, resolvedTypeEqual(a, b)
	}
	widened, _ := withNullable(a, isNullable(a) || isNullable(b))
	return widened, true
}

// withNullable returns t with its own Nullable set to n, for the non-list
// variants that carry one; ok is false for every other variant.
func withNullable(t ResolvedType, n bool) (ResolvedType, bool) {
	switch tt := t.(type) {
	case ResolvedNode:
		tt.Nullable = n
		return tt, true
	case ResolvedEdge:
		tt.Nullable = n
		return tt, true
	case ResolvedEdgeUnion:
		tt.Nullable = n
		return tt, true
	case ResolvedProperty:
		tt.Nullable = n
		return tt, true
	}
	return t, false
}

// isNullable reads the Nullable of one of withNullable's four variants.
func isNullable(t ResolvedType) bool {
	switch tt := t.(type) {
	case ResolvedNode:
		return tt.Nullable
	case ResolvedEdge:
		return tt.Nullable
	case ResolvedEdgeUnion:
		return tt.Nullable
	case ResolvedProperty:
		return tt.Nullable
	}
	return false
}

// describeColumnType renders a ResolvedType for a fail-message that has to tell
// two of them apart: the variant's tag, plus every axis resolvedTypeEqual
// compares it on.
//
// The Stringers alone cannot do this. They are wire tags — the "kind"
// discriminator each MarshalJSON emits — so every ResolvedNode renders "node"
// whichever type it holds and every ResolvedEdgeUnion renders "edgeUnion"
// whichever keys it committed, and a message built from them prints the same
// text on both sides of a mismatch.
//
// Its name is narrower than its job: it was written for unionColumns
// and now also renders the two sides of ErrParameterTypeConflict and of the two
// ErrUnknownProperty divergence messages, none of which are columns. Kept
// because the axes it spells cover resolvedTypeEqual's and unify's, and
// widening it is not the same as widening a Stringer — for ResolvedNode,
// ResolvedEdge, ResolvedEdgeUnion, ResolvedList and ResolvedUnknown, String()
// IS the MarshalJSON "kind" discriminator, so a message that needs more than
// the tag has to be built here rather than there (bd gqlc-y8yzw).
//
// It covers those axes rather than matching them exactly, and the excess runs
// one way: unify's List, Node and Edge arms compare only Element, Labels and
// EdgeKey, while this renders nullability for all three. So a conflict on one
// of those can spell a nullability difference that was not the reason unify
// refused. Nothing renders it today — no corpus cell reaches the parameter
// site through those three arms — but a reader adding one should expect it.
//
// The braces around the union key list are readability, not distinctness: a
// strict prefix is never equal to its extension, and nullabilityNote already
// terminates the list, so removing them collides nothing. They are here so the
// reader can see where one branch's key list ends.
func describeColumnType(t ResolvedType) string {
	// A nil interface matches no case below and would reach the default's
	// t.String() with no receiver to dispatch on. It arrives here through the
	// ResolvedList arm: resolvedTypeEqual guards its own recursion on nil and so
	// reports the columns unequal, and unionColumns renders exactly the
	// pair it was told is unequal. Rendering is the last step of a refusal the
	// caller has already committed to, so it answers rather than faults —
	// internal/codegen's resolvedTypeName settled the same fault the same way
	// (PR #937), and "<nil>" is the token its %T fallback gives a nil interface.
	//
	// Nothing originates the value: TestNilColumnTypeIsNotConstructible measures
	// that across the whole projection-type surface (bd gqlc-oltq), so this arm
	// and resolvedTypeEqual's nil guard are one posture held in two places, and
	// that test is where the reachability question is settled.
	if t == nil {
		return "<nil>"
	}
	switch v := t.(type) {
	case ResolvedNode:
		return v.String() + " " + string(v.Labels) + nullabilityNote(v.Nullable)
	case ResolvedEdge:
		return v.String() + " " + formatEdgeKey(v.EdgeKey) + nullabilityNote(v.Nullable)
	case ResolvedEdgeUnion:
		return v.String() + " {" + formatEdgeKeys(v.EdgeKeys) + "}" + nullabilityNote(v.Nullable)
	case ResolvedProperty:
		return v.String() + nullabilityNote(v.Nullable)
	case ResolvedList:
		// The list's own note goes BEFORE " of ", so each note sits against
		// the position it qualifies. Trailing it would put two notes in a row
		// with nothing to say which is the list's and which the element's.
		return v.String() + nullabilityNote(v.Nullable) + " of " + describeColumnType(v.Element)
	default:
		return t.String()
	}
}

// nullabilityNote spells the nullability axis on both settings rather than
// annotating only the nullable one: two column types that differ on nothing
// else must render as different text.
func nullabilityNote(nullable bool) string {
	if nullable {
		return " (nullable)"
	}
	return " (not null)"
}

// resolvedTypeEqual is Go-value equality for ResolvedType. Rendering to their
// stable MarshalJSON output would work too, but a variant-by-variant check is
// direct and avoids the allocation.
func resolvedTypeEqual(a, b ResolvedType) bool {
	// Defence, not live handling. No arm of the projection-type surface
	// originates a nil, which TestNilColumnTypeIsNotConstructible measures
	// rather than asserts (bd gqlc-oltq) — so this guard is not evidence that
	// nil is expected here. It stays because it is what reports nil-versus-
	// populated unequal, which is how describeColumnType comes to render a nil
	// as part of a refusal rather than faulting inside one.
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	switch aa := a.(type) {
	case ResolvedEdgeUnion:
		return resolvedEdgeUnionEqual(aa, b)
	case ResolvedList:
		bb, ok := b.(ResolvedList)
		return ok && aa.Nullable == bb.Nullable && resolvedTypeEqual(aa.Element, bb.Element)
	case ResolvedNode, ResolvedProperty, ResolvedEdge, ResolvedScalar, ResolvedTemporal, ResolvedUnknown:
		// Every variant in this arm is a comparable struct, so interface
		// equality is field-wise equality when b has the same dynamic type
		// and false, not a panic, when it has another.
		return a == b
	default:
		return false
	}
}

func resolvedEdgeUnionEqual(aa ResolvedEdgeUnion, b ResolvedType) bool {
	bb, ok := b.(ResolvedEdgeUnion)
	if !ok || aa.Nullable != bb.Nullable || len(aa.EdgeKeys) != len(bb.EdgeKeys) {
		return false
	}
	for i := range aa.EdgeKeys {
		if aa.EdgeKeys[i] != bb.EdgeKeys[i] {
			return false
		}
	}
	return true
}

// computeDistinct folds Part.Distinct across every branch × Part with the
// UnionKind ∈ Combinators fold (§3.2 / §4.7).
func computeDistinct(q query.Query) bool {
	for _, branch := range q.Branches {
		for _, part := range branch.Parts {
			if part.Distinct {
				return true
			}
		}
	}
	for _, c := range q.Combinators {
		if c == query.UnionDistinct {
			return true
		}
	}
	return false
}

// unifyParameterUsesAcrossBranches witnesses each parameter Use against its
// emission-attributed branch's Part-indexed scope table — Use.Branch selects
// the branch (gqlc-qcc per ADR 0008 amendment 2026-07-12), Use.Part the Part
// within it (fvo per ADR 0008 amendment 2026-07-06). Witnesses are unified
// via R2's lattice; the first conflict fires ErrParameterTypeConflict.
func unifyParameterUsesAcrossBranches(params []query.Parameter, tables [][]partScope, s schema.Schema) ([]ResolvedParameter, error) {
	if len(params) == 0 {
		return []ResolvedParameter{}, nil
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("%w: no branch scope tables", ErrOutOfR0Scope)
	}
	out := make([]ResolvedParameter, 0, len(params))
	for _, p := range params {
		rp, err := unifyParameterUses(p, tables, s)
		if err != nil {
			return nil, err
		}
		out = append(out, rp)
	}
	return out, nil
}

// unifyParameterUses folds one parameter's witnesses through the lattice.
// ResolvedUnknown is the type of a parameter no Use witnessed.
func unifyParameterUses(p query.Parameter, tables [][]partScope, s schema.Schema) (ResolvedParameter, error) {
	var unified ResolvedType
	seen := false
	for _, u := range p.Uses {
		ws, err := parameterUseWitnesses(u, tables, s)
		if err != nil {
			return ResolvedParameter{}, err
		}
		for _, w := range ws {
			if !seen {
				unified = w
				seen = true
				continue
			}
			merged, ok := unify(unified, w)
			if !ok {
				return ResolvedParameter{}, fmt.Errorf("%w: parameter %q: %s vs %s", ErrParameterTypeConflict, p.Name, describeColumnType(unified), describeColumnType(w))
			}
			unified = merged
		}
	}
	if !seen {
		unified = ResolvedUnknown{}
	}
	return ResolvedParameter{Name: p.Name, Type: unified}, nil
}

func parameterUseWitnesses(u query.Use, tables [][]partScope, s schema.Schema) ([]ResolvedType, error) {
	b := u.Branch()
	if b < 0 || b >= len(tables) {
		// Defensive: the parser attributes to a valid query-level
		// branch index by construction — same posture as the Part
		// guard in witnessAcrossScopes.
		return nil, fmt.Errorf("%w: Use Branch index %d out of range for query with %d branches", ErrOutOfR0Scope, b, len(tables))
	}
	sc, err := selectPartScope(u, tables[b])
	if err != nil {
		return nil, err
	}
	return sc.WitnessUse(u, s)
}

// selectPartScope resolves which partScope the unifier should dispatch to
// for a given Use. PropertyUse needs the Part-attributed scope so its Ref
// hits the correct binding tables; the range check that used to live inside
// witnessAcrossScopes moves here (parser attribution is authoritative — an
// out-of-range index is decoder / model corruption). ClauseSlotUse and
// ExprUse are Part-agnostic in their type witness (the Part axis is a
// lexical-attribution property for future consumer stages, not a witness
// discriminator today), so any scope value works — a zero partScope keeps
// the WitnessUse receiver argument-typed without touching branchScopes.
func selectPartScope(u query.Use, branchScopes []partScope) (partScope, error) {
	pu, ok := u.(query.PropertyUse)
	if !ok {
		return partScope{}, nil
	}
	idx := pu.Part()
	if idx < 0 || idx >= len(branchScopes) {
		return partScope{}, fmt.Errorf("%w: PropertyUse Part index %d out of range for branch with %d Parts", ErrOutOfR0Scope, idx, len(branchScopes))
	}
	return branchScopes[idx], nil
}

// r3EdgeAdmissible screens an EdgeBinding against R3's edge shape predicate:
// labelled (at least one type). Every R3 shape — directed or undirected,
// single-hop or var-length, single-type or multi-type — is admitted; untyped
// edges route to ErrOutOfR0Scope (R-later takes them up).
func r3EdgeAdmissible(e query.EdgeBinding) error {
	if len(e.Labels()) == 0 {
		return fmt.Errorf("%w: untyped edge", ErrOutOfR0Scope)
	}
	return nil
}

// edgeProbes enumerates the EdgeKeys one edge binding could name: its
// labels × the endpoint cross-product × the orientations its Directed()
// marker admits. srcs and tgts are slices to support plural node
// satisfaction (ADR 0022).
//
// The result is a set, not a bag. Distinct probes can name one key two
// ways — for an undirected edge with src == tgt the reversed orientation
// reproduces the forward one, and under ADR 0022 plural satisfaction
// overlapping srcs/tgts yield (A, B) twice with A != B — and both
// consumers read the result as "the distinct edge types in play": §4.6's
// verdict table dispatches on the count, and the fail-message enumerates
// them for a reader who must tell them apart. A repeat makes the first
// claim a second edge type and the second claim that an edge is ambiguous
// against itself.
//
// Order is first occurrence. The probe order is fixed by the query's label
// order, the endpoint slices, and the constant orientation pair; the seen
// set is membership-only and never iterated, so the result is
// deterministic across runs (§4.4).
func edgeProbes(e query.EdgeBinding, srcs, tgts []graph.LabelSetKey) []schema.EdgeKey {
	probes := edgeProbeSet{
		out:  make([]schema.EdgeKey, 0, len(e.Labels())),
		seen: make(map[schema.EdgeKey]struct{}, len(e.Labels())),
	}
	for _, L := range e.Labels() {
		labelKey := graph.LabelSet{L}.Key()
		for _, src := range srcs {
			for _, tgt := range tgts {
				probes.add(schema.EdgeKey{Source: src, KeyLabels: labelKey, Target: tgt})
				if !e.Directed() {
					probes.add(schema.EdgeKey{Source: tgt, KeyLabels: labelKey, Target: src})
				}
			}
		}
	}
	return probes.out
}

// edgeProbeSet is edgeProbes' first-occurrence set: out is the result in
// insertion order and seen is membership-only.
type edgeProbeSet struct {
	out  []schema.EdgeKey
	seen map[schema.EdgeKey]struct{}
}

func (p *edgeProbeSet) add(k schema.EdgeKey) {
	if _, dup := p.seen[k]; dup {
		return
	}
	p.seen[k] = struct{}{}
	p.out = append(p.out, k)
}

// edgeCandidates is the closed candidate set for one edge binding whose
// endpoint keys are already committed: the probes the schema declares,
// in probe order.
func edgeCandidates(e query.EdgeBinding, srcs, tgts []graph.LabelSetKey, s schema.Schema) []schema.EdgeKey {
	out := make([]schema.EdgeKey, 0, len(e.Labels()))
	for _, k := range edgeProbes(e, srcs, tgts) {
		if _, ok := s.Edges[k]; ok {
			out = append(out, k)
		}
	}
	return out
}

func formatEdgeKey(k schema.EdgeKey) string {
	return fmt.Sprintf("%s-[%s]->%s", k.Source, k.KeyLabels, k.Target)
}

func formatEdgeKeys(keys []schema.EdgeKey) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = formatEdgeKey(k)
	}
	return strings.Join(parts, ", ")
}

// endpointKeys is what endpointLabels knows about one edge endpoint: the key
// label sets to probe, and whether those keys COVER every key a matching row
// can put at this endpoint.
//
// The bit travels with the keys because the keys alone do not carry it, and the
// callers that read them need opposite halves of the same set relation. Every
// PROBED key being declared is the close's half and is free; every ATTAINABLE
// key being probed is the narrowing's half and is not. declared() and
// covering() are those two contracts, and there is no accessor handing over the
// keys without naming which one the caller is under. candidateTypes is the
// caller easiest to miss: it reads a far end under the narrowing's half, and a
// commitment it derives from an uncovered one is itself uncovered.
type endpointKeys struct {
	keys   []graph.LabelSetKey
	covers bool
}

// declared is the keys for a caller that needs each PROBED key to be declared
// and nothing more — closeEdge, which filters edgeProbes' box through s.Edges
// and refuses what the schema does not have. A probe the schema declares is a
// real edge type whether or not the box was complete, so an incomplete box
// costs that caller candidates it might have had, never a wrong answer.
func (k endpointKeys) declared() []graph.LabelSetKey { return k.keys }

// covering is the keys for a caller that needs every ATTAINABLE key to be in
// the box, and ok=false when they are not. That is NarrowPluralEndpoints'
// contract: it reads a committed candidate set as a complete statement about
// the pattern's two ends, so a key left out takes its whole declaration out
// with it and the contribution then omits a type the omitted rows really have.
// Committing on that is not a missed widening, it is a wrong answer.
func (k endpointKeys) covering() ([]graph.LabelSetKey, bool) { return k.keys, k.covers }

// nodeTable is the resolver's node-binding view at EdgeKey-formation time. The
// three lanes travel together because endpointLabels' answer needs all three:
// reading resolved without resolvedCovers is exactly what makes a Phase B
// closure commitment look like a set of satisfying types.
//
// The maps are the scope's own, by reference — inferUnlabelled writes through
// this value into the live table.
type nodeTable struct {
	resolved map[string]schema.NodeType
	cands    map[string][]schema.NodeType
	// pluralByInference mirrors scope.pluralByInference. It is on the table
	// because its one writer is here: Phase B's plural commitment below writes
	// `cands` directly rather than through BindNodeCands, and without this it
	// would leave no provenance — so the whole-entity refusal would name the
	// labelled fault for a binding that spelled no labels.
	pluralByInference map[string]bool
	// resolvedCovers qualifies `resolved` alone, and holds the entries whose
	// type set covers every type a matching row can put at that variable. Three
	// writers can put an entry in it:
	//
	//   - Phase A1's BindNode arm, whose entry is the set of types SATISFYING
	//     the labels the query spelled;
	//   - the narrowing's own collapse of a plural binding, which only ever
	//     drops types no matching row can have;
	//   - Phase B's inferUnlabelled, but ONLY when the set it commits from is
	//     covering — either candidateTypes reported its inference covering, or
	//     the commitment was made from the `attainable` set, every edge of which
	//     had an enumerated far end and was evidence about every returned row.
	//     That conditional is the whole point of the lane: it is what lets a
	//     covering inference be learned from without letting an uncovered one
	//     launder a strict subset into a VarEndpoint the narrowing trusts.
	//
	// A positive lane: anything the resolver did not
	// itself derive that way defaults to uncovered: an uncovered Phase B
	// inference (which may be a strict subset of the attainable types), and a
	// carried entry (whose provenance this Part cannot see).
	//
	// `cands` needs no such lane. Its writers are BindNodeCands, the carry seed,
	// the narrowing's shrink, and Phase B's plural commitment, and each writes a
	// set that covers: the first three by construction, the fourth because it
	// writes only the `attainable` set — see unlabelledInference.
	resolvedCovers map[string]struct{}
}

// endpointLabels reads the key label set(s) identifying an edge endpoint's
// node type(s), at the point EdgeKey formation needs it, together with whether
// those keys cover every key a matching row can put there. EdgeKey.Source and
// .Target hold node type identities, so this must yield key label sets, never
// complete ones.
//
// Returns a slice to support plural node satisfaction (ADR 0022): both arms can
// name several types, and edgeCandidates expands them into a cross-product. A
// VarEndpoint contributes its binding's candidate key label sets; an
// InlineEndpoint contributes the identities of the types whose COMPLETE label
// set satisfies the expression written there, which is the same superset test
// resolveNodeLabels runs on a labelled binding.
//
// The spelled labels are not one of those identities. They are a label
// expression, and the set of types satisfying it is neither bounded above by it
// — two types satisfy `(:Company)` on a schema declaring Company and
// Company&Large — nor below — `(:Staff)` is satisfied by a type whose identity
// is Engineer.
func endpointLabels(e query.Endpoint, t nodeTable, s schema.Schema) (endpointKeys, bool) {
	switch ep := e.(type) {
	case query.VarEndpoint:
		v := ep.Variable()
		if nt, ok := t.resolved[v]; ok {
			_, covers := t.resolvedCovers[v]
			return endpointKeys{keys: []graph.LabelSetKey{nt.KeyLabels}, covers: covers}, true
		}
		if nts, ok := t.cands[v]; ok {
			keys := make([]graph.LabelSetKey, len(nts))
			for i, nt := range nts {
				keys[i] = nt.KeyLabels
			}
			return endpointKeys{keys: keys, covers: true}, true
		}
		return endpointKeys{}, false
	case query.InlineEndpoint:
		ls := ep.Labels()
		if len(ls) == 0 {
			return endpointKeys{}, false
		}
		if sat := satisfyingNodeTypes(ls, s); len(sat) > 0 {
			return endpointKeys{keys: sat, covers: true}, true
		}
		// Phase A1 refuses an inline endpoint no declared type satisfies,
		// before any edge is closed, so this arm yields the empty set.
		// Yielding the SPELLED key here would report that refusal as a missing
		// EDGE naming a source or target nothing declares (bd gqlc-jqix).
		return endpointKeys{}, false
	default:
		return endpointKeys{}, false
	}
}

// closeEdge applies edge-candidate closure to one already-endpoint-resolved
// edge and records the resolved shape. srcs and tgts are slices to support
// plural node satisfaction (ADR 0022).
func closeEdge(e query.EdgeBinding, srcs, tgts []graph.LabelSetKey, s schema.Schema, edgeTypes map[string]schema.EdgeType, edgeKeys map[string]schema.EdgeKey, edgeCands map[string][]schema.EdgeKey) error {
	cands := edgeCandidates(e, srcs, tgts, s)
	v := e.Variable()

	switch len(cands) {
	case 0:
		return fmt.Errorf("%w: %s", ErrUnknownEdge, describeTriedEdges(e, srcs, tgts))
	case 1:
		key := cands[0]
		et := s.Edges[key]
		if v != "" {
			edgeTypes[v] = et
			edgeKeys[v] = key
		}
		return nil
	default:
		if !e.Directed() && len(e.Labels()) == 1 {
			if fwd, rev, ambiguous := orientationDisagreement(cands, srcs, tgts); ambiguous {
				// One witness per side, never the whole candidate set: the set
				// can hold three or more (a plural endpoint widens a side that
				// is already represented) and the extras add nothing a reader
				// must tell apart. So the message names the two sides rather
				// than claiming to enumerate the matches — "matches both X, Y"
				// read as a totality claim, and was false of exactly the
				// three-candidate fixture that pins this arm.
				return fmt.Errorf("%w: %s matches %s left-to-right and %s right-to-left",
					ErrAmbiguousEdgeOrientation, describeEdgeBinding(e), formatEdgeKey(fwd), formatEdgeKey(rev))
			}
		}
		if v != "" {
			edgeCands[v] = cands
		}
		return nil
	}
}

// describeEdgeBinding names an edge binding in text the author can find in
// their own query. A named binding is its variable. An anonymous edge is still
// its own binding but has no name to quote, so it is placed by the label
// alternation it carries and the two ends it runs between — the quoted empty
// string reads as a defect in gqlc rather than as a description of the pattern.
func describeEdgeBinding(e query.EdgeBinding) string {
	if v := e.Variable(); v != "" {
		return fmt.Sprintf("edge %q", v)
	}
	return fmt.Sprintf("the [:%s] edge between %s and %s",
		strings.Join(e.Labels(), "|"), describeEndpoint(e.Source()), describeEndpoint(e.Target()))
}

// describeEndpoint names one end of a pattern as the author wrote it: the
// variable where one is bound, and the inline label expression otherwise.
func describeEndpoint(e query.Endpoint) string {
	switch ep := e.(type) {
	case query.VarEndpoint:
		return ep.Variable()
	case query.InlineEndpoint:
		if len(ep.Labels()) > 0 {
			return "(:" + string(ep.Labels().Key()) + ")"
		}
	}
	return "()"
}

// orientationDisagreement reports whether the candidate set contains two
// candidates that disagree about which of the pattern's two endpoints the edge
// runs *from*, and returns one witness per side. srcs and tgts are the endpoint
// keys the pattern puts on the left and on the right, the same slices the
// candidates were enumerated from.
//
// Each candidate is classified by *both* its endpoints, against both endpoint
// slices. A candidate reads left-to-right when its Source is a key the pattern
// puts on the left and its Target one it puts on the right; right-to-left when
// the same holds with the slices exchanged. Both classes non-empty means the
// schema declares this edge type running both ways across the pattern, and an
// undirected pattern carries nothing that says which was meant — that is
// exactly what ErrAmbiguousEdgeOrientation names, and writing the arrow is a
// remedy that works, because a directed close drops one of the two classes
// entirely.
//
// Candidate-set size alone stopped being this question once a node binding
// could satisfy several declared types (ADR 0022): plural endpoints multiply
// the candidates *along one side*, and refusing those would report an
// orientation the schema never declared. An exact mirror — {A, L, B} alongside
// {B, L, A} — is one shape the disagreement takes, not the only one: when the
// reverse declaration lands on a subtype of the node type the forward one uses,
// the two candidates cross the pattern in opposite directions while being
// nobody's mirror.
//
// A candidate that reads both ways carries no orientation signal and is
// skipped: a self-loop key, or any key whose Source and Target each satisfy
// both of the pattern's endpoints, is its own counterparty, and reading it as a
// disagreement would name one key twice.
//
// Classifying on the Source alone is not that test and is strictly weaker. When
// the endpoints' satisfying sets overlap without being equal — an (:Employee)
// endpoint against a (:Person) one, the ordinary shape of a subtype schema —
// every candidate Source can sit in both slices while the Targets still
// separate the two readings, and a Source-only skip exempts the whole schema
// from the check. Corpus:
// invalid/ambiguous_edge_orientation_overlapping_endpoints and its _reversed
// twin, which cover both subset directions.
//
// Only candidates carrying the same label are compared. Two *different* edge
// types running opposite ways is the multi-type union of §4.6 case D, and the
// sentinel's message would be false of it. The single-type guard at the call
// site makes this vacuous today; the grouping is here so the answer is true of
// whatever set the function is handed rather than true only where it is called.
//
// Candidates are scanned in candidate order and the first witness on each side
// is kept, so the reported pair is deterministic (§4.4).
func orientationDisagreement(cands []schema.EdgeKey, srcs, tgts []graph.LabelSetKey) (schema.EdgeKey, schema.EdgeKey, bool) {
	type sides struct {
		fwd, rev       schema.EdgeKey
		hasFwd, hasRev bool
	}
	byLabel := make(map[graph.LabelSetKey]*sides, len(cands))
	for _, k := range cands {
		l2r, r2l := readsLeftToRight(k, srcs, tgts), readsRightToLeft(k, srcs, tgts)
		// Equal means either both readings hold (no orientation signal) or
		// neither, which edgeProbes cannot produce — every candidate comes from
		// an (src, tgt) pair drawn from the two slices in one order or the other.
		if l2r == r2l {
			continue
		}
		s, ok := byLabel[k.KeyLabels]
		if !ok {
			s = &sides{}
			byLabel[k.KeyLabels] = s
		}
		if l2r && !s.hasFwd {
			s.fwd, s.hasFwd = k, true
		}
		if r2l && !s.hasRev {
			s.rev, s.hasRev = k, true
		}
		if s.hasFwd && s.hasRev {
			return s.fwd, s.rev, true
		}
	}
	return schema.EdgeKey{}, schema.EdgeKey{}, false
}

// readsLeftToRight and readsRightToLeft are a candidate's two readings against
// the endpoint key slices the pattern put on the left (srcs) and the right
// (tgts). Each is a claim about BOTH the candidate's ends: a key reads
// left-to-right when its Source is a type the pattern admits on the left and
// its Target one it admits on the right, and right-to-left when the same holds
// with the slices exchanged. Both can be true of one key: a directed close
// probes only the left-to-right reading, but where srcs and tgts overlap a
// candidate it returns still answers to the other one. So the right-to-left
// question is asked only where the arrow leaves it open — endpointContribution
// takes `directed` for exactly this and skips it on a directed close.
//
// Both readings are asked only where the arrow leaves the second one open.
// Widening is safe for an inferred type, but the set this feeds is the
// endpoint narrowing, where a second surviving type is not a broader answer
// but no answer: the caller refuses the whole entity as ambiguous. Asking
// both unconditionally refuses queries the schema fully determines (bd
// gqlc-pv0u).
//
// Package-level so the endpoint narrowing asks the same question of the same
// candidate set and gets the same answer: whether a candidate's Source or
// its Target is the type this end of the pattern gets is exactly which
// reading it is.
func readsLeftToRight(k schema.EdgeKey, srcs, tgts []graph.LabelSetKey) bool {
	return slices.Contains(srcs, k.Source) && slices.Contains(tgts, k.Target)
}

func readsRightToLeft(k schema.EdgeKey, srcs, tgts []graph.LabelSetKey) bool {
	return slices.Contains(tgts, k.Source) && slices.Contains(srcs, k.Target)
}

// patternEnd names which end of a pattern a contribution is being computed for.
// The two ends read the same candidate from opposite sides, so this is the only
// thing that differs between them.
type patternEnd bool

const (
	patternLeft  patternEnd = true
	patternRight patternEnd = false
)

// endpointContribution is the set of node types a committed candidate set puts
// on ONE end of the pattern — the per-edge contribution the endpoint narrowing
// intersects across touching edges, and the direct analogue of R3 §4.5.2's
// per-edge contribution for unlabelled bindings.
//
// On an UNDIRECTED close a candidate contributes through each reading it has,
// and the contribution is the UNION of them. That is the whole subtlety: an
// undirected close probes both orientations, so one candidate set can put this
// end of the pattern on the Source of some candidates and on the Target of
// others, and a set can even hold a candidate that reads both ways alongside
// candidates that read one way. Taking a single reading — or intersecting the
// two — narrows away a node type the schema permits at this end, which the
// caller would then commit as a refusal or as the wrong type.
//
// On a DIRECTED close only the left-to-right reading contributes, which is what
// `directed` selects. edgeProbes builds a single orientation for a directed
// binding, so every candidate here already satisfies that reading and the other
// one is not a second source of candidates but a second question asked of the
// same ones. Where srcs and tgts share a key — the ordinary shape of a supertype
// label admitted at both ends — it answers yes, and answering it would put the
// candidate's far end into the pattern's near end: a node type the arrow
// excludes (bd gqlc-pv0u).
//
// Every element of the result is drawn from the slice this end contributed to
// the probe, because a reading is a claim about both of the candidate's ends and
// every candidate was probed from those two slices. So a single edge can never
// empty the set it is intersected into, and the narrowing is a refinement of
// label satisfaction rather than an independent answer.
func endpointContribution(cands []schema.EdgeKey, srcs, tgts []graph.LabelSetKey, end patternEnd, directed bool) map[graph.LabelSetKey]struct{} {
	out := make(map[graph.LabelSetKey]struct{}, len(cands))
	for _, k := range cands {
		if readsLeftToRight(k, srcs, tgts) {
			if end == patternLeft {
				out[k.Source] = struct{}{}
			} else {
				out[k.Target] = struct{}{}
			}
		}
		if !directed && readsRightToLeft(k, srcs, tgts) {
			if end == patternLeft {
				out[k.Target] = struct{}{}
			} else {
				out[k.Source] = struct{}{}
			}
		}
	}
	return out
}

// describeTriedEdges is ErrUnknownEdge's fail-message body: every EdgeKey
// the binding could have named, none of which the schema declares. It reads
// the same enumeration the candidate set is filtered from, so the message
// cannot list a key the resolver did not try, nor omit one it did.
func describeTriedEdges(e query.EdgeBinding, srcs, tgts []graph.LabelSetKey) string {
	return formatEdgeKeys(edgeProbes(e, srcs, tgts))
}

// endpointNarrowing is the endpoint-narrowing rule itself, as a map from node
// variable to the key set the touching edges leave it: per touching edge, UNION
// the two readings' contributions (endpointContribution); across touching
// edges, INTERSECT. A variable absent from the result was narrowed by nothing.
//
// Two callers read it and they read it for different purposes.
// NarrowPluralEndpoints APPLIES it, shrinking a plural binding's own candidate
// list. candidateTypes READS it about a pending unlabelled binding's far end,
// so Phase B infers through the types that end can still have rather than
// through its whole satisfying set. Sharing one function is what makes those
// two answers the same answer: an unlabelled binding inferred through a far end
// and the far end's own narrowing are the same claim about that end, and
// deriving them twice is how they drift apart.
//
// The gates are asked of every edge: it must witnessItsEndpoints, and BOTH
// its ends must cover(). Skipping an edge only widens the result, which is
// the safe direction for both callers — the applier lands on the
// pre-narrowing candidate list, the Phase B reader on the far end's full
// satisfying set.
//
// Only plural bindings get an entry. A resolved singular endpoint contributes
// its one key to every reading it has, so an entry for it could only ever be
// that same key; the restriction lives here so both callers share it.
func endpointNarrowing(edges []query.EdgeBinding, t nodeTable, s schema.Schema, written map[string]struct{}, demoted map[int]bool) map[string]map[graph.LabelSetKey]struct{} {
	acc := make(map[string]map[graph.LabelSetKey]struct{}, len(t.cands))
	for _, e := range edges {
		for v, contrib := range narrowingContributions(e, t, s, written, demoted) {
			if prev, seen := acc[v]; seen {
				acc[v] = intersect(prev, contrib)
				continue
			}
			acc[v] = contrib
		}
	}
	return acc
}

// narrowingContributions is one edge's contribution to endpointNarrowing, keyed
// by the plural binding at each end it reads; nil when the edge fails a gate.
//
// Per-edge contributions first, so a binding sitting at BOTH ends of
// one edge — a self-loop written on a single variable — unions its two
// ends rather than intersecting them.
//
// No input can tell that union from an intersection, and that is a
// property of the shape rather than a gap in the corpus: a variable
// reaches both ends only by naming both, and endpointLabels then hands
// both ends the same key slice, which makes a candidate's two readings
// the same predicate and both ends' contributions the same set —
// TestEndpointContributionUnionsTheTwoReadings' equal-slices row states
// that directly. The union is written because it is the rule, not
// because an input needs it.
func narrowingContributions(e query.EdgeBinding, t nodeTable, s schema.Schema, written map[string]struct{}, demoted map[int]bool) map[string]map[graph.LabelSetKey]struct{} {
	cands, srcs, tgts, ok := narrowableEdgeCandidates(e, t, s, written, demoted)
	if !ok {
		return nil
	}
	perEdge := make(map[string]map[graph.LabelSetKey]struct{}, 2)
	for _, side := range [2]struct {
		ep  query.Endpoint
		end patternEnd
	}{{e.Source(), patternLeft}, {e.Target(), patternRight}} {
		ve, isVar := side.ep.(query.VarEndpoint)
		if !isVar {
			continue
		}
		v := ve.Variable()
		if _, plural := t.cands[v]; !plural {
			continue
		}
		contrib := endpointContribution(cands, srcs, tgts, side.end, e.Directed())
		if prev, seen := perEdge[v]; seen {
			for k := range prev {
				contrib[k] = struct{}{}
			}
		}
		perEdge[v] = contrib
	}
	return perEdge
}

// narrowableEdgeCandidates runs endpointNarrowing's gates on one edge and, when
// all pass, returns the closed candidate set with the two ends it was read
// against. ok is false when the edge contributes nothing.
func narrowableEdgeCandidates(e query.EdgeBinding, t nodeTable, s schema.Schema, written map[string]struct{}, demoted map[int]bool) (cands []schema.EdgeKey, srcs, tgts []graph.LabelSetKey, ok bool) {
	if !witnessesItsEndpoints(e, written, demoted) {
		return nil, nil, nil, false
	}
	srcEnd, srcOK := endpointLabels(e.Source(), t, s)
	tgtEnd, tgtOK := endpointLabels(e.Target(), t, s)
	if !srcOK || !tgtOK {
		// Reached from Phase B, whose whole business is bindings not yet
		// typed: the edge holding the pending binding has an end
		// endpointLabels cannot read, and every edge deferred by Phase A2
		// does too until the binding at its far end commits. Contributing
		// nothing is the widening direction. From NarrowPluralEndpoints this
		// arm is dead — CloseEdges either resolved both ends or returned
		// ErrUnknownLabel before calling it.
		return nil, nil, nil, false
	}
	// covering(), because everything below reads `cands` as a complete
	// statement about this edge's two ends. Either end failing it means
	// edgeProbes' box could be missing a declaration a matching row really
	// has, so the contribution would omit a type those rows carry.
	srcs, srcCovers := srcEnd.covering()
	tgts, tgtCovers := tgtEnd.covering()
	if !srcCovers || !tgtCovers {
		return nil, nil, nil, false
	}
	cands = edgeCandidates(e, srcs, tgts, s)
	if len(cands) == 0 {
		// The schema declares no edge of this label between these ends. From
		// NarrowPluralEndpoints closeEdge has already refused that (§4.6 case
		// A); from Phase B it can be an edge Phase A2 deferred whose ends
		// have only just become readable, so its close is still ahead of it
		// and will fail there. Contributing nothing is the widening
		// direction, and it leaves the refusal to closeEdge, which is the
		// one that can name the keys it tried.
		return nil, nil, nil, false
	}
	return cands, srcs, tgts, true
}

// unlabelledRound is the state every round of Phase B reads: the pattern's
// edges, the schema, the binding tables the round commits into, and the
// scope's carried names. Built once by inferUnlabelled; only `pending` and the
// narrowing change from one round to the next.
type unlabelledRound struct {
	edges     []query.EdgeBinding
	s         schema.Schema
	t         nodeTable
	callTypes map[string]callBindingSlot
	written   map[string]struct{}
	demoted   map[int]bool
	carried   map[string]struct{}
}

// candidateTypes is the package-level candidateTypes over the round's state,
// under `narrowing`.
func (r unlabelledRound) candidateTypes(n query.NodeBinding, narrowing map[string]map[graph.LabelSetKey]struct{}) unlabelledInference {
	return candidateTypes(n, r.edges, r.s, r.t, r.written, narrowing, r.demoted, r.carried)
}

// inferUnlabelled is Phase B. `written` is the caller's scope.writtenBindings
// set, which candidateTypes needs to ask witnessesItsEndpoints of each edge it
// folds in — see there.
func inferUnlabelled(pending []query.NodeBinding, edges []query.EdgeBinding, s schema.Schema, t nodeTable, callTypes map[string]callBindingSlot, written map[string]struct{}, demoted map[int]bool, carried map[string]struct{}) error {
	if len(pending) == 0 {
		return nil
	}
	r := unlabelledRound{edges: edges, s: s, t: t, callTypes: callTypes, written: written, demoted: demoted, carried: carried}
	pending = dropCarriedUnlabelled(pending, t)
	for len(pending) > 0 {
		next, committed, err := commitUnlabelledRound(r, pending, nil)
		if err != nil {
			return err
		}
		if committed == 0 {
			// The retry asks the same question with each far end narrowed by the
			// edges that pin IT, which is what makes a bare binding answer to a
			// hop it does not itself touch.
			//
			// It is placed AFTER a barren round, not merged into the round
			// itself: reaching here means the round committed nothing, so the
			// refusal below is the pre-narrowing one and nothing the resolver
			// already accepts takes this path. WITHIN a round that leaves
			// committing EARLIER as the only divergence available: a wide set of
			// one narrows to that same one type, an empty one stays empty through
			// the fallback, and only a wide set of two or more lets the narrowed
			// lane commit where this one defers. It does not on its own order a
			// round's narrowed commitment against the type a later round reaches
			// from a richer table — `covered` is what carries that, with
			// gqlc-3uof's hole in it.
			//
			// Recomputed per round rather than hoisted: a round that commits
			// changes the binding tables endpointNarrowing reads, so a hoisted
			// answer would be the one a stale table gave.
			narrowing := endpointNarrowing(edges, t, s, written, demoted)
			next, committed, err = commitUnlabelledRound(r, pending, narrowing)
			if err != nil {
				return err
			}
			if committed == 0 {
				n := next[0]
				// commit() and the raw `inferred` field are the same set at
				// this line: a binding reaches `next` only when commit()
				// reported !widened, and that is the return that leaves
				// `inferred` alone. The call is spelled the way the round
				// spells it so the message and the decision read one function.
				cands, _, _ := r.candidateTypes(n, narrowing).commit()
				return fmt.Errorf("%w: cannot uniquely infer type of unlabelled binding %q — candidate types: %s", ErrAmbiguousBinding, n.Variable(), joinCandidates(cands))
			}
		}
		pending = next
	}
	return nil
}

// dropCarriedUnlabelled filters `pending` in place, keeping the bindings Phase B
// still has to infer.
//
// R5 §4.2.3 N1 posture: CARRY WINS. An unlabelled binding whose
// variable was already typed by the carry seed at Phase A1 is a JOIN
// on the same node identity (openCypher semantics for `WITH a MATCH
// (a)-[...]->…`), not a redeclaration; skip Phase B inference for it
// entirely so the carry-seeded type stays authoritative. Doing this
// here also erases the order-dependence Linus observed in the raw
// per-Part inference (before this guard, whether an unlabelled `(a)`
// after `WITH a` got reinferred depended on whether the enclosing
// edge's other endpoint had already committed).
func dropCarriedUnlabelled(pending []query.NodeBinding, t nodeTable) []query.NodeBinding {
	resolved, nodeCands := t.resolved, t.cands
	if len(resolved) == 0 && len(nodeCands) == 0 {
		return pending
	}
	filtered := pending[:0]
	for _, n := range pending {
		if _, carried := resolved[n.Variable()]; carried {
			continue
		}
		if _, carriedCands := nodeCands[n.Variable()]; carriedCands {
			continue
		}
		filtered = append(filtered, n)
	}
	return filtered
}

// commitUnlabelledRound is one pass of Phase B's fixed point: every pending
// binding whose candidate set is a singleton commits, and the rest come back as
// `next` for the following round. `narrowing` is endpointNarrowing's answer, or
// nil for the lane that reads far ends exactly as master does.
//
// The two lanes differ in nothing but that argument, so the widened lane cannot
// drift from master's on any question other than which types a far end can
// still have.
func commitUnlabelledRound(r unlabelledRound, pending []query.NodeBinding, narrowing map[string]map[graph.LabelSetKey]struct{}) ([]query.NodeBinding, int, error) {
	var next []query.NodeBinding
	committed := 0
	for _, n := range pending {
		inf := r.candidateTypes(n, narrowing)
		cands, covered, widened := inf.commit()
		switch len(cands) {
		case 0:
			return nil, 0, refuseEmptyUnlabelledCandidates(n, inf)
		case 1:
			if err := commitSingularUnlabelled(r, n, cands, covered); err != nil {
				return nil, 0, err
			}
			committed++
		default:
			if !widened {
				next = append(next, n)
				continue
			}
			if err := commitPluralUnlabelled(r, n, cands); err != nil {
				return nil, 0, err
			}
			committed++
		}
	}
	return next, committed, nil
}

// refuseEmptyUnlabelledCandidates is the refusal for a binding no edge types.
// Two ways to reach an empty set, true of different queries, so the
// reason is pinned and not only the sentinel. An OPTIONAL hop DOES
// reach a compatible node type, and telling its author otherwise
// sends them looking for a schema gap that is not there.
func refuseEmptyUnlabelledCandidates(n query.NodeBinding, inf unlabelledInference) error {
	if inf.folded > 0 && inf.unconstrained() {
		return fmt.Errorf("%w: cannot infer type of unlabelled binding %q — every edge reaching it is an OPTIONAL match, which drops no row, so its type is unconstrained", ErrUnknownLabel, n.Variable())
	}
	return fmt.Errorf("%w: cannot infer type of unlabelled binding %q — no edge in the pattern reaches a compatible schema node type", ErrUnknownLabel, n.Variable())
}

// commitSingularUnlabelled writes a singleton candidate set into `resolved`.
func commitSingularUnlabelled(r unlabelledRound, n query.NodeBinding, cands map[graph.LabelSetKey]struct{}, covered bool) error {
	t, s, callTypes := r.t, r.s, r.callTypes
	var only graph.LabelSetKey
	for k := range cands {
		only = k
	}
	// R7 §4.1.2.1 addendum: an inferred unlabelled node whose
	// name collides with a carried CALL YIELD scalar fails at
	// commit — the shape-posture check the labelled arm runs
	// at Phase A1 fires here for the unlabelled path.
	if _, seenCall := callTypes[n.Variable()]; seenCall {
		return fmt.Errorf("%w: variable %q carried as CALL YIELD scalar, re-bound as %s", ErrPartBindingTypeConflict, n.Variable(), only)
	}
	t.resolved[n.Variable()] = s.Nodes[only]
	// A Phase B commitment covers only when every edge it read from
	// could enumerate its far end AND was evidence about every
	// returned row — see candidateTypes for both conjuncts. Marking
	// it lets a later binding infer through this one and lets the
	// narrowing learn from it; NOT marking it is what keeps a far end
	// that could not enumerate itself, or an edge no returned row has,
	// from laundering a subset into a VarEndpoint the narrowing trusts.
	//
	// This is also how the property becomes transitive without a
	// fixed point: a variable committed uncovered is in `resolved` and
	// absent from resolvedCovers, so the next binding to read it
	// through endpointLabels gets covers=false and commits uncovered
	// in turn.
	//
	// That transitivity is the absence, not the delete. The delete keeps
	// the lane from outliving the entry it qualifies: an unlabelled
	// pending binding is never already in the lane — the lane's other
	// writers are BindNode, which never sees an unlabelled binding,
	// and the narrowing's collapse, which cannot run before Phase B;
	// newScope does not seed the lane from the carry; and a name leaves
	// `pending` on the iteration it commits, so there is no second
	// commit to overwrite.
	// TestPhaseBsUncoveredSingularCommitClearsAResolvedCoversMark pins
	// it from a seeded table, which is the only place the state is
	// constructible. Reaching the else needs an uncovered
	// commitment, and the shape that gives one is this transitivity
	// itself: a far end already in `resolved` and absent from the lane,
	// on a MANDATORY hop — an OPTIONAL-only one leaves the binding
	// unconstrained and never commits.
	if covered {
		t.resolvedCovers[n.Variable()] = struct{}{}
	} else {
		delete(t.resolvedCovers, n.Variable())
	}
	return nil
}

// commitPluralUnlabelled writes a widened candidate set into the plural lane.
// The attainable set holds two or more types, so there is no one
// type to put in `resolved`. It goes into the plural lane, which is
// where the resolver already keeps "the types a row can have" — and
// the projection path reads that lane through unionNodeProperty,
// which resolves a property every candidate declares and names the
// candidate that lacks one otherwise.
//
// Deferring instead would reach ErrAmbiguousBinding, and that is a
// refusal on `RETURN c.name` as much as on `RETURN c.smallOnly` —
// see the two fixtures named at commit().
func commitPluralUnlabelled(r unlabelledRound, n query.NodeBinding, cands map[graph.LabelSetKey]struct{}) error {
	t, s, callTypes := r.t, r.s, r.callTypes
	// Same CALL YIELD collision as the singular arm; the shape
	// posture is about re-binding the name, not about how many types
	// the re-binding names.
	if _, seenCall := callTypes[n.Variable()]; seenCall {
		return fmt.Errorf("%w: variable %q carried as CALL YIELD scalar, re-bound as %s", ErrPartBindingTypeConflict, n.Variable(), joinCandidates(cands))
	}
	t.cands[n.Variable()] = nodeTypesForKeys(cands, s)
	// A name entering the plural lane is BindNodeCands' transition, so it
	// owes BindNodeCands' delete: resolvedCovers qualifies `resolved`
	// alone, and this arm writes no `resolved` entry for a mark to
	// qualify.
	//
	// The delete keeps the lane from outliving the entry it qualifies:
	// every writer of the lane writes `resolved` in the same breath,
	// and a name already in `resolved` leaves `pending` before the
	// first round, so no mark can be here.
	// TestPhaseBsPluralCommitLeavesNoResolvedCoversMark pins it from a
	// seeded table, which is the only place the state is constructible.
	delete(t.resolvedCovers, n.Variable())
	// Unconditionally true, and it is the only value this writer can
	// write: every `n` in Phase B's pending set is an unlabelled node
	// binding, since resolveBranch routes a binding here exactly when
	// len(bb.Labels()) == 0.
	t.pluralByInference[n.Variable()] = true
	return nil
}

// nodeTypesForKeys resolves a key set into the candidate slice nodeCands holds,
// in the ascending key order BindNodeCands' slice arrives in (satisfyingNodeTypes
// sorts). Order is observable: formatNodeTypeKeys renders it into
// ErrAmbiguousLabel, and unionNodeProperty reports the first candidate as the
// type a later one disagrees with.
func nodeTypesForKeys(keys map[graph.LabelSetKey]struct{}, s schema.Schema) []schema.NodeType {
	ordered := make([]graph.LabelSetKey, 0, len(keys))
	for k := range keys {
		ordered = append(ordered, k)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	out := make([]schema.NodeType, len(ordered))
	for i, k := range ordered {
		out[i] = s.Nodes[k]
	}
	return out
}

// candidateAcc is one intersection under construction, in the two readings
// candidateTypes keeps side by side. `wide` reads each far end's whole key set;
// `narrowed` reads it through endpointNarrowing's answer and stays empty when
// the caller passed no narrowing.
type candidateAcc struct {
	wide     map[graph.LabelSetKey]struct{}
	narrowed map[graph.LabelSetKey]struct{}
}

func (a *candidateAcc) fold(e query.EdgeBinding, side string, other query.Endpoint, keys []graph.LabelSetKey, s schema.Schema, narrowing map[string]map[graph.LabelSetKey]struct{}) {
	a.wide = foldEdgeContribution(a.wide, e, side, keys, s)
	if narrowing != nil {
		a.narrowed = foldEdgeContribution(a.narrowed, e, side, narrowedEndpointKeys(other, keys, narrowing), s)
	}
}

// result is the narrowed reading when it is non-empty and the wide one
// otherwise — see candidateTypes for why an empty narrowed reading falls back
// rather than refusing. An accumulator no edge folded into yields the empty set,
// which is commitUnlabelledRound's case 0.
func (a candidateAcc) result() map[graph.LabelSetKey]struct{} {
	if len(a.narrowed) > 0 {
		return a.narrowed
	}
	if a.wide == nil {
		return map[graph.LabelSetKey]struct{}{}
	}
	return a.wide
}

// unlabelledInference is what candidateTypes knows about one pending unlabelled
// binding. It carries two intersections rather than one because they answer two
// different questions, and gqlc-sxzj is what conflating them cost:
//
//   - inferred is THE TYPE: the intersection over every touching edge whose ends
//     endpointLabels can read. It is master's answer and it can be a strict
//     subset of the types a returned row really carries.
//   - attainable is THE TYPES A ROW CAN HAVE: the intersection over only the
//     edges that passed BOTH conjuncts below. attested says at least one edge
//     did; with none, the field is the empty set and means nothing.
//
// attainable ⊇ inferred is what keeps commit()'s substitution off case 0: it
// fires on a singleton `inferred`, and an `attainable` that were not a superset
// could be empty, which is ErrUnknownLabel on a query the singleton would have
// resolved.
//
// Whenever both accumulators are returned under the SAME reading the property
// is immediate — attainable folds a subset of the same edges, and intersecting
// fewer edges only widens. That argument does not cover the mixed case:
// candidateAcc.result() picks the narrowed reading over the wide one per
// accumulator, so one can come back narrowed and the other wide, and then the
// two sets were not built from comparable contributions, so the subset
// argument above does not extend to it.
type unlabelledInference struct {
	inferred   map[graph.LabelSetKey]struct{}
	attainable map[graph.LabelSetKey]struct{}
	attested   bool
	// innerJoined records that some folded edge drops the rows that lack it, so
	// the types it points at are types the SURVIVING rows have.
	//
	// It is spelled `!e.Nullable() || demoted[e.OptionalGroup()]`:
	// witnessesItsEndpoints answers a stricter question for `attainable` and
	// also returns false for a variable-length hop, and a `*1..2` hop still
	// filters — `MATCH (c)-[a:AUTHORED*1..2]->(x:Post) RETURN c.name` is
	// STRING NOT NULL, and `c` is the source of an AUTHORED edge on every row
	// it returns. What a multi-hop's far end licenses is a separate question
	// (gqlc-3uof) this predicate does not answer.
	//
	// The demotedGroups exemption keeps this guard in agreement with the
	// family's other two guards: a proven group's rows without the hop are
	// exactly the rows the query does not return, so "every edge reaching it
	// is an OPTIONAL match, which drops no row" is false of a proven group.
	// TestAProvenOptionalGroupInnerJoinsPhaseB's pair pins it.
	//
	// attested cannot stand in for this either: its far-end conjunct decides
	// WHICH types the evidence points at, not WHETHER there is any.
	innerJoined bool
	// folded counts the edges that reached an accumulator, which is what
	// separates "every touching edge is an outer join" from "no touching edge
	// at all". Both leave inferred empty and they need different refusals.
	folded int
	// bindingNullable is NodeBinding.Nullable(), and it keeps the check off the
	// shape master already answers correctly. A binding INTRODUCED by the outer
	// join is null on exactly the rows the join missed and the edge's target
	// type on the rest — measured: `MATCH (p:Person) OPTIONAL MATCH
	// (p)-[a:AUTHORED]->(c) RETURN c.title` is STRING nullable on master. A
	// binding bound elsewhere is a real node on every row, and the outer join
	// says nothing about which type that node is.
	bindingNullable bool
}

// commit is the set one Phase B round commits from, whether that set covers,
// and whether a set of two or more is a COMMITMENT rather than a deferral.
//
// The substitution fires only on `len(inferred) == 1` — the shape where master
// writes a singular type into `resolved` off an intersection it has just
// admitted is incomplete. The other two lengths keep master's answer verbatim,
// and each would be a different verdict under a wider set:
//
//   - 0: the touching edges agree on nothing, and master refuses with
//     ErrUnknownLabel. attainable can be non-empty there — the dropped edge is
//     what emptied the intersection — so substituting really would write a type.
//     The edge that emptied the intersection is still in the pattern and is not
//     declared out of whatever got substituted, so edge validation refuses a
//     step later and only the sentinel moves:
//     invalid/unlabelled_optional_hop_empty_intersection.cypher goes
//     ErrUnknownLabel -> ErrUnknownEdge "unknown edge:
//     Company&Large-[HAS_DESK]->Desk" under the wider substitution. The gate
//     stays for the message. ErrUnknownLabel is the true diagnosis; the
//     substituted lane refuses by naming an edge between a type nothing
//     attested and a far end that was never in doubt, leaving the refusal to
//     rest on a downstream check with no stated obligation to this one.
//     Pinned by invalid/unlabelled_optional_hop_empty_intersection.cypher,
//     whose ErrorIs(ErrUnknownLabel) the substitution breaks.
//   - 2 or more: master defers to the next round and eventually refuses with
//     ErrAmbiguousBinding over the wide set. Committing the wider set instead
//     would turn every such refusal into a plural binding, which is a change to
//     Phase B's ambiguity posture and not to its soundness.
//     Pinned by invalid/ambiguous_unlabelled_binding.cypher and by
//     TestInlineEndpointCommitsOnTheTypesSatisfyingIt.
//
// `covered` is decided here and nowhere else, and by WHICH SET is returned
// rather than by any per-edge tally:
//
//   - the substituted set covers by construction — every edge it folded
//     witnesses its endpoints and had a far end that covered, which is
//     endpointKeys.covering()'s contract on both halves;
//   - `inferred` does not cover when this function hands it to a singular
//     commitment. Reaching that return with a singleton means !attested, so
//     every edge that folded failed a conjunct, and an intersection built only
//     out of edges that could each have dropped a type enumerates nothing. A
//     singleton WITH attested takes the substitution instead, and the other two
//     lengths never reach a commitment to read the bit: 0 refuses, and 2 or more
//     defers to the next round.
//
// There is no accumulator behind it: by the second bullet above, conjoining
// the same two conjuncts once per edge is `false` at this line on every input,
// so a per-edge `covered` tally beside the two accumulators could only restate
// `attested`. The conjunction that carries coverage precision is the one over
// `attested` and `attainable` (gqlc-xzgt): crediting one more edge there is
// what lets the substitution fire, and the substitution is the only route to
// a covered commitment.
//
// A substituted set of two or more is committed, not deferred, because deferring
// reaches ErrAmbiguousBinding and that refuses the queries whose answer does not
// depend on which of the types the row carries —
// valid/unlabelled_optional_hop_shared_property.cypher is one, and
// invalid/unlabelled_optional_hop_type_only_property.cypher is the twin that
// must still refuse.
// Ahead of all of that (gqlc-6aed): when a binding that is a real node on every
// returned row is reached only by OUTER JOINS, `inferred` is not a statement
// about those rows and the empty set sends the round to case 0. An outer join
// drops nothing, so the binding still holds whatever the unfiltered rows put
// there — every node type in the graph — while master committed the
// intersection anyway and typed columns NOT NULL off it. The reproducer is
// `MATCH (c) OPTIONAL MATCH (c)-[a:AUTHORED]->(x:Post) RETURN c.name`, accepted
// on master as STRING NOT NULL for a `c` that is a Post on most rows, and Post
// declares no `name` at all.
//
// This is checked before the length gate rather than inside it because the
// defect is not about arity: at length 1 master committed a wrong singleton, and
// at 2 or more it would defer and refuse with ErrAmbiguousBinding, naming
// candidate types no evidence supports. Both are answers drawn from non-evidence
// and neither is repaired by picking a different set to return.
func (i unlabelledInference) commit() (keys map[graph.LabelSetKey]struct{}, covered, widened bool) {
	if i.unconstrained() {
		return nil, false, false
	}
	if !i.attested || len(i.inferred) != 1 {
		return i.inferred, false, false
	}
	return i.attainable, true, true
}

// unconstrained reports that nothing in the pattern says which type this
// binding holds on the rows it is RETURNED on, so any set commit() could offer
// is drawn from non-evidence.
//
// It does not test folded: with no touching edge at all nothing folded, so
// `inferred` is empty and the round reaches case 0 either way.
// commitUnlabelledRound does test it, because there the count picks
// between two error messages and only one of them is true of a query with no
// touching edge.
func (i unlabelledInference) unconstrained() bool {
	return !i.innerJoined && !i.bindingNullable
}

// candidateTypes is the per-edge intersection Phase B infers an unlabelled
// binding's type from, together with the intersection over only the edges that
// are evidence about every returned row. See unlabelledInference for what the
// two are for and commit() for which one a round acts on.
//
// It reads each far end's keys whether or not that end covers, and infers from
// them: refusing an uncovered far end here would refuse queries the resolver
// accepts with ErrUnknownLabel, and the wrong type it infers from one is
// gqlc-3uof's open question, which this pass does not address.
//
// An edge folds into `attainable` under a CONJUNCTION, and each conjunct is a
// different way the intersection can drop a type the returned rows really have:
//
//   - the far end covered — otherwise the keys probed against are a strict
//     subset of the ones a matching row can put there, and the declarations
//     reachable only through the missing keys never enter the intersection;
//   - the edge witnessesItsEndpoints — otherwise the edge is not evidence about
//     every returned row, so intersecting against it drops a type the SURVIVING
//     rows carry even with both far ends enumerated perfectly. An OPTIONAL hop
//     is the demonstrated case: it is an outer join, so the rows that lack it
//     come back anyway and this binding is whatever those rows put here.
//
// Failing it does not skip the edge for `inferred`, only for `attainable`:
// `inferred` keeps the computation this pass found, so nothing reads a set it
// would not otherwise have produced. Failing it also leaves no separate mark —
// the two accumulators and `attested` carry the whole answer, and commit() says
// why a per-edge coverage tally beside them could only restate `attested`.
//
// An edge skipped above (an endpoint endpointLabels cannot read yet) contributes
// to neither accumulator, which only widens both, so skipping cannot break the
// superset property of either.
//
// `narrowing` is endpointNarrowing's answer, or nil. Non-nil makes each far end
// contribute through the types the edges that pin IT leave it, rather than
// through its whole satisfying set — the difference between a bare binding
// reading the union of everything its edges could reach and reading what they
// prove (gqlc-h6h7). The narrowed answer is returned only when it is non-empty;
// an empty one falls back to the unnarrowed reading, so this function never
// refuses where the nil lane would not, and never turns that lane's
// ErrAmbiguousBinding into case 0's ErrUnknownLabel.
//
// Coverage is decided off the unnarrowed reading and the narrowing does not
// touch it: `attested` turns on the far end's own covering() and on
// witnessesItsEndpoints, and the narrowing changes neither. endpointNarrowing
// only ever drops types that no matching row can put at that end — it folds in
// an edge only when the edge witnesses its endpoints and both of its ends cover
// — which is the same argument NarrowPluralEndpoints makes when it keeps
// resolvedCovers on a collapse, and the same one that lets `attainable` be read
// as covering.
func candidateTypes(n query.NodeBinding, edges []query.EdgeBinding, s schema.Schema, t nodeTable, written map[string]struct{}, narrowing map[string]map[graph.LabelSetKey]struct{}, demoted map[int]bool, carried map[string]struct{}) unlabelledInference {
	var all, attainable candidateAcc
	inf := unlabelledInference{bindingNullable: n.Nullable()}
	for _, e := range edges {
		side, touches := touchingSide(e, n.Variable())
		if !touches {
			continue
		}
		other := e.Source()
		if side == "source" {
			other = e.Target()
		}
		otherEnd, ok := endpointLabels(other, t, s)
		if !ok {
			continue
		}
		otherKeys, otherCovers := otherEnd.covering()
		// witnessesItsEndpoints is the same question NarrowPluralEndpoints asks
		// of the edge it narrows from, asked here of every edge folded in — a
		// commitment derived from an edge some returned row does not have is not
		// a statement about that row's type, however well enumerated the edge's
		// far end was.
		if otherCovers && (witnessesItsEndpoints(e, written, demoted) || introducedByThisHop(n, e, written, carried)) {
			attainable.fold(e, side, other, otherKeys, s, narrowing)
			inf.attested = true
		}
		if !e.Nullable() || demoted[e.OptionalGroup()] {
			inf.innerJoined = true
		}
		all.fold(e, side, other, otherKeys, s, narrowing)
		inf.folded++
	}
	inf.inferred = all.result()
	inf.attainable = attainable.result()
	return inf
}

// narrowedEndpointKeys filters a far end's keys through what endpointNarrowing
// leaves the binding at that end. A far end that is not a variable, or one the
// narrowing gave no entry, is returned unchanged.
//
// An empty filter result is returned as an empty slice, not as the unfiltered
// keys. NarrowPluralEndpoints' applier does the opposite with the same map — an
// empty entry leaves the plural binding's candidate list alone — and the two
// still agree on the answer: an end that can be nothing empties this binding's
// narrowed accumulator, and candidateTypes falls back to the unnarrowed one,
// which is the same "no narrowing applied" the applier lands on. Keeping the
// fallback in one place is what makes it reachable to a fixture; a second one
// here would be a guard whose only observable input is a pattern that matches
// nothing.
func narrowedEndpointKeys(other query.Endpoint, keys []graph.LabelSetKey, narrowing map[string]map[graph.LabelSetKey]struct{}) []graph.LabelSetKey {
	ve, isVar := other.(query.VarEndpoint)
	if !isVar {
		return keys
	}
	keep, ok := narrowing[ve.Variable()]
	if !ok {
		return keys
	}
	out := make([]graph.LabelSetKey, 0, len(keys))
	for _, k := range keys {
		if _, in := keep[k]; in {
			out = append(out, k)
		}
	}
	return out
}

// foldEdgeContribution intersects one edge's contribution into the accumulator,
// seeding it on the first contributing edge. A nil accumulator is "no edge has
// contributed yet"; an empty non-nil one is "an edge contributed nothing", and
// the two are not the same — the second is an answer, and every later
// intersection keeps it empty.
//
// The contribution is every node type the schema puts at this binding's side of
// a declaration the edge could name, unioned over the edge's labels, over both
// orientations when the pattern is undirected, and over the far end's keys.
func foldEdgeContribution(acc map[graph.LabelSetKey]struct{}, e query.EdgeBinding, side string, otherKeys []graph.LabelSetKey, s schema.Schema) map[graph.LabelSetKey]struct{} {
	cand := make(map[graph.LabelSetKey]struct{})
	orientations := []bool{true}
	if !e.Directed() {
		orientations = []bool{true, false}
	}
	for _, L := range e.Labels() {
		labelKey := graph.LabelSet{L}.Key()
		for _, forward := range orientations {
			nAtSource := (side == "source") == forward
			for k := range s.Edges {
				if k.KeyLabels != labelKey {
					continue
				}
				contributeEdgeDeclarationEnd(cand, k, nAtSource, otherKeys)
			}
		}
	}
	if acc == nil {
		return cand
	}
	return intersect(acc, cand)
}

// contributeEdgeDeclarationEnd adds declaration k's end at this binding's side
// to cand when its far end is one of otherKeys.
func contributeEdgeDeclarationEnd(cand map[graph.LabelSetKey]struct{}, k schema.EdgeKey, nAtSource bool, otherKeys []graph.LabelSetKey) {
	for _, otherKey := range otherKeys {
		if nAtSource && k.Target == otherKey {
			cand[k.Source] = struct{}{}
		}
		if !nAtSource && k.Source == otherKey {
			cand[k.Target] = struct{}{}
		}
	}
}

func touchingSide(e query.EdgeBinding, v string) (string, bool) {
	if src, ok := e.Source().(query.VarEndpoint); ok && src.Variable() == v {
		return "source", true
	}
	if tgt, ok := e.Target().(query.VarEndpoint); ok && tgt.Variable() == v {
		return "target", true
	}
	return "", false
}

func intersect(a, b map[graph.LabelSetKey]struct{}) map[graph.LabelSetKey]struct{} {
	out := make(map[graph.LabelSetKey]struct{})
	for k := range a {
		if _, ok := b[k]; ok {
			out[k] = struct{}{}
		}
	}
	return out
}

func joinCandidates(c map[graph.LabelSetKey]struct{}) string {
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, string(k))
	}
	sort.Strings(keys)
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += ", "
		}
		out += k
	}
	return out
}

// callProjectionType maps a Ref against a CALL YIELD variable's callBindingSlot
// to its resolved column type (spec §4.2.1). Bare Ref bridges the bridged
// query.Type to ResolvedProperty (INT / FLOAT / STRING) or ResolvedUnknown
// (NUMBER-marker → TypeUnknown wire form). Property lookup on a scalar
// (Ref.Property != "") fires ErrUnknownProperty with a widened message set —
// §4.2.2, one of the R7 §5.3 message-set widenings.
func callProjectionType(slot callBindingSlot, ref query.Ref, nullableBinding map[string]bool) (ResolvedType, error) {
	if ref.Property != "" {
		return nil, fmt.Errorf("%w: %s.%s (CALL YIELD variable %q is a scalar)", ErrUnknownProperty, ref.Variable, ref.Property, ref.Variable)
	}
	nullable := nullableBinding[ref.Variable]
	switch slot.resultType.(type) {
	case query.TypeInt:
		return ResolvedProperty{Type: graph.TypeInt, Nullable: nullable}, nil
	case query.TypeFloat:
		return ResolvedProperty{Type: graph.TypeFloat, Nullable: nullable}, nil
	case query.TypeString:
		return ResolvedProperty{Type: graph.TypeString, Nullable: nullable}, nil
	case query.TypeUnknown:
		return ResolvedUnknown{}, nil
	default:
		return ResolvedUnknown{}, nil
	}
}

// clause is the mutating clause that referenced the property, or clauseRead on
// the read path. SET, REMOVE and DELETE of one unknown property on one
// multi-type edge binding all funnel through the missing-member arm below, so
// unlike the single-type lanes this is ONE site for three clauses and the
// clause has to arrive from the caller (bd gqlc-vplu).
func unionProperty(cands []schema.EdgeKey, s schema.Schema, refVar, refProp string, bindingNullable bool, clause effectClause) (ResolvedType, error) {
	var first ResolvedProperty
	for i, k := range cands {
		et := s.Edges[k]
		prop, ok := et.Properties[refProp]
		if !ok {
			return nil, fmt.Errorf("%w: %sproperty %s.%s missing on union member %s", ErrUnknownProperty, clause.prefix(), refVar, refProp, formatEdgeKey(k))
		}
		hit := ResolvedProperty{Type: prop.Type, Nullable: prop.Nullable}
		if i == 0 {
			first = hit
			continue
		}
		if hit.Type != first.Type || hit.Nullable != first.Nullable {
			return nil, fmt.Errorf("%w: %sproperty %s.%s type differs across union members: %s vs %s", ErrUnknownProperty, clause.prefix(), refVar, refProp, describeColumnType(first), describeColumnType(hit))
		}
	}
	first.Nullable = first.Nullable || bindingNullable
	return first, nil
}

// unionNodeProperty resolves a property reference against a plural node
// candidate set. The property must exist on every candidate with identical type
// and nullability — the intersection rule for plural label satisfaction (ADR 0022).
func unionNodeProperty(nts []schema.NodeType, refVar, refProp string, bindingNullable bool, clause effectClause) (ResolvedType, error) {
	var first ResolvedProperty
	for i, nt := range nts {
		prop, ok := nt.Properties[refProp]
		if !ok {
			return nil, fmt.Errorf("%w: %s%s.%s missing on plural-satisfying type %s", ErrUnknownProperty, clause.prefix(), refVar, refProp, nt.KeyLabels)
		}
		hit := ResolvedProperty{Type: prop.Type, Nullable: prop.Nullable}
		if i == 0 {
			first = hit
			continue
		}
		if hit.Type != first.Type || hit.Nullable != first.Nullable {
			// Reaching this needs two node types that share a label and
			// disagree about a property they BOTH declare, which no corpus
			// schema had when PR #2694 rendered the pair this way — so the
			// bare-Stringer revert reddened nothing here while it reddened the
			// two sibling sites. satisfy_plural_property_diverges.gql is the
			// schema that was missing, and the arm is now held by
			// plural_satisfying_property_nullability_differs.cypher's pin in
			// invalidFixtureContains, which disagrees on nullability alone and
			// so is satisfied by no bare Stringer (bd gqlc-xeux).
			return nil, fmt.Errorf("%w: %s%s.%s type differs across plural-satisfying types: %s vs %s", ErrUnknownProperty, clause.prefix(), refVar, refProp, describeColumnType(first), describeColumnType(hit))
		}
	}
	first.Nullable = first.Nullable || bindingNullable
	return first, nil
}

func formatNodeTypeKeys(nts []schema.NodeType) string {
	parts := make([]string, len(nts))
	for i, nt := range nts {
		parts[i] = string(nt.KeyLabels)
	}
	return strings.Join(parts, ", ")
}

// resolveType maps a parser Type into its ResolvedType. R5 is unchanged from
// R4 in mechanic — the AggregateProjection.Type() dispatch (per §4.5.1) rides
// this table for its result-type emission.
//
// query.Type is not a closed sum: its unexported marker has value receivers, so
// `*query.TypeInt` and `struct{ query.Type }` satisfy it from any package in
// the module and match no arm here (bd gqlc-vt45, from PR #916). The default is
// a live branch and keeps its panic. What bounds it is not unreachability but
// provenance: only parser-constructed Types reach this mapper, so arriving at
// the default takes an in-module code change and not a query. Routing it to
// ErrOutOfR0Scope instead would put a programming mistake into the channel the
// resolver's callers render to the user as a diagnostic about their Cypher,
// where it would read as "your query is unsupported". The TypePath arm below
// takes that reading too. Pinned by TestResolveTypeDefaultPanicsOnAForeignType.
//
// TypeNode and TypeEdge are not that case: a RefProjection never reaches this
// mapper, but a rich expression whose arms are all one entity kind does —
// `CASE WHEN … THEN a ELSE b END`, `(a)`, `[a][0]` — so they refuse like the
// list-of-entities arm instead of panicking (bd gqlc-ruql).
func resolveType(t query.Type) (ResolvedType, error) {
	if k, ok := scalarKindOfType(t); ok {
		return ResolvedScalar{Kind: k}, nil
	}
	if k, ok := temporalKindOfType(t); ok {
		return ResolvedTemporal{Kind: k}, nil
	}
	switch tt := t.(type) {
	case query.TypeList:
		if err := refuseEntityListElement(tt); err != nil {
			return nil, err
		}
		el, err := resolveType(tt.Element())
		if err != nil {
			return nil, err
		}
		return ResolvedList{Element: el}, nil
	case query.TypeUnknown:
		return ResolvedUnknown{}, nil
	case query.TypeNode:
		return nil, fmt.Errorf("%w: node-valued expression", ErrOutOfR0Scope)
	case query.TypeEdge:
		return nil, fmt.Errorf("%w: edge-valued expression", ErrOutOfR0Scope)
	case query.TypePath:
		panic("resolver bug: resolveType reached TypePath (R5 does not admit path bindings)")
	default:
		panic(fmt.Sprintf("resolver bug: resolveType reached unhandled query.Type %T", t))
	}
}

func scalarKindOfType(t query.Type) (Scalar, bool) {
	switch t.(type) {
	case query.TypeBool:
		return ScalarBool, true
	case query.TypeInt:
		return ScalarInt, true
	case query.TypeFloat:
		return ScalarFloat, true
	case query.TypeString:
		return ScalarString, true
	case query.TypeNull:
		return ScalarNull, true
	case query.TypeMap:
		return ScalarMap, true
	default:
		return 0, false
	}
}

func temporalKindOfType(t query.Type) (Temporal, bool) {
	switch t.(type) {
	case query.TypeDate:
		return TemporalDate, true
	case query.TypeTime:
		return TemporalTime, true
	case query.TypeLocalTime:
		return TemporalLocalTime, true
	case query.TypeDateTime:
		return TemporalDateTime, true
	case query.TypeLocalDateTime:
		return TemporalLocalDateTime, true
	case query.TypeDuration:
		return TemporalDuration, true
	default:
		return 0, false
	}
}

func refuseEntityListElement(tt query.TypeList) error {
	switch tt.Element().(type) {
	case query.TypeNode:
		return fmt.Errorf("%w: list-of-nodes projection", ErrOutOfR0Scope)
	case query.TypeEdge:
		return fmt.Errorf("%w: list-of-edges projection", ErrOutOfR0Scope)
	default:
		return nil
	}
}

func bindingVariable(b query.Binding) (string, bool) {
	switch bb := b.(type) {
	case query.NodeBinding:
		return bb.Variable(), true
	case query.EdgeBinding:
		return bb.Variable(), true
	case query.CallBinding:
		return bb.Variable(), true
	default:
		return "", false
	}
}

func qualifiedDemoter(e query.EdgeBinding) bool {
	h := e.Hops()
	if h == nil {
		return true
	}
	lower := h.Min()
	if lower == nil {
		return true
	}
	return *lower >= 1
}

// singleHopPattern reports whether an edge binding's pattern IS one declared
// edge: no quantifier at all, or a quantifier whose range admits exactly one
// hop and no other count.
//
// This answers whether the pattern IS one declared edge; qualifiedDemoter
// answers whether the edge is guaranteed to exist on a surviving row, which a
// zero lower bound is the only quantifier to break. Nullability is a property
// of the endpoints' existence, and a longer path still ends on real nodes, so
// that answer is all DemoteNullability needs. The narrowing needs the ends:
// it reads the closed candidate set as naming the types at the PATTERN's two
// ends, and under `*2` the closure describes the last hop while the pattern's
// near end sits two hops back. There "an edge exists" and "these are its ends"
// come apart, so this asks the upper-bound question and not qualifiedDemoter's.
//
// `*` is why the upper bound is read rather than the lower. openCypher reads an
// absent lower bound as one, so `*` passes every lower-bound test there is
// while admitting paths of any length — the widest shape the grammar has.
func singleHopPattern(e query.EdgeBinding) bool {
	h := e.Hops()
	if h == nil {
		return true
	}
	upper := h.Max()
	if upper == nil || *upper != 1 {
		return false
	}
	lower := h.Min()
	if lower == nil {
		// Absent lower bound is one (§4.4.3), so `*..1` is the closed [1,1].
		return true
	}
	// Two spellings other than one reach here, and the equality refuses both.
	// A zero lower bound is `*0..1`, whose empty path degenerates to
	// source == target and declares nothing about either end. A lower bound
	// above one is an EMPTY range such as `*2..1` — the grammar does not
	// require min <= max — and matching no path length is not matching one
	// declared edge. TestAnEmptyHopRangeIsNotAWitness is why this is `== 1`
	// rather than `>= 1`; nothing else in the corpus separates the two.
	return *lower == 1
}

// witnessesItsEndpoints reports whether a closed edge binding is EVIDENCE about
// the node types at its two ends — the precondition NarrowPluralEndpoints reads
// before letting an edge constrain a plural endpoint. `written` is the caller's
// scope.writtenBindings set.
//
// An edge binding names a relationship the schema declares between two node
// types, but that declaration only pins the ends of the rows the query returns
// when the pattern is that one relationship AND every returned row is
// guaranteed to have it. Three shapes break the conjunction, and on each the
// narrowing would commit a type the projection then names for rows that do not
// have it — a NOT NULL column that is null:
//
//   - Nullable() in a group nothing proves: an OPTIONAL MATCH is an outer join.
//     `MATCH (p:Person) OPTIONAL MATCH (p)-[:WORKS_AT]->(:Company)` returns a
//     bare Person with no WORKS_AT, and that row's p is not an Employee. The
//     `demoted` exemption is what makes this arm about the GROUP rather than
//     about the OPTIONAL keyword: if the group is proven, the outer join
//     returned no such row and every surviving row does carry the hop.
//   - !singleHopPattern(): a quantifier admitting any count but one. A zero
//     lower bound (`*0`, `*0..2`) admits the empty path, which degenerates to
//     source == target and declares nothing about either end. Any count above
//     one (`*2`, `*1..2`, `*`) chains several declared edges, and the closure
//     then names the ends of ONE of them rather than the ends of the pattern —
//     so the committed type is not a coarser answer but the wrong one, a hop or
//     more away from the truth. No OPTIONAL MATCH is needed to reach either: a
//     plain MATCH with the quantifier is enough.
//   - written: a CREATE or MERGE edge is CAUSED by the query rather than
//     observed by it, so it filters no row of the MATCH that fed it. Both
//     clauses leave every input row in the result, whatever its type.
//
// The first arm is presentOnEveryRow, §4.4.3's demotion gate, which
// demoteAcrossEdges CALLS rather than re-spells — see that function for why
// the shared spelling is a shared symbol. `demoted` is the caller's
// scope.demotedGroups, which is why Phase D runs above Phases B and C (see the
// hoist comment in resolvePart): a nil map there reads false for every id, so
// phase order decides whether this arm answers pre- or post-refinement.
//
// The second arm adds singleHopPattern's question to §4.4.3's — see
// singleHopPattern for why the narrowing needs the ends and not just the
// existence guarantee. The third is asked only here; DemoteNullability's answer
// for a written edge stands as it is.
func witnessesItsEndpoints(e query.EdgeBinding, written map[string]struct{}, demoted map[int]bool) bool {
	if !presentOnEveryRow(e, demoted) || !singleHopPattern(e) {
		return false
	}
	_, isWritten := written[e.Variable()]
	return !isWritten
}

// presentOnEveryRow answers §4.4.3's question from nullability alone: is `e` on
// every surviving row? A required edge is. So is an OPTIONAL edge whose group is
// already proven — that is ay9's exemption, and dropping it is the exact drift
// bd gqlc-o8oc found.
//
// It exists as a symbol because witnessesItsEndpoints and demoteAcrossEdges
// share this half VERBATIM and differ only in the hop gate they put beside it
// (singleHopPattern and qualifiedDemoter respectively). While both re-spelled
// it, the two could drift apart and no test could see it: a guard that
// re-spells a condition rather than calling it is not pinned by any assertion
// about the condition.
//
// What the symbol removes is the second COPY, not the drift. Re-spelling this
// condition inline at one call site is still spellable, and a test asserting
// the implication between the two guards cannot see it: rewriting
// demoteAcrossEdges' gate to `e.Nullable() || !qualifiedDemoter(e)` leaves
// TestEveryEdgeTheNarrowingLearnsFromAlsoDemotesItsEndpoints green — measured
// on PR #2868's head and re-measured 2026-09-11 at bda2933d. What reds is the
// corpus fixture valid/demote_group_cascade.cypher, three of whose six columns
// type nullable once ay9's exemption is gone. That test's own comment
// enumerates the guard holding each caller's side (bd gqlc-nmga, gqlc-3biy).
func presentOnEveryRow(e query.EdgeBinding, demoted map[int]bool) bool {
	return !e.Nullable() || demoted[e.OptionalGroup()]
}

// introducedByThisHop is the second route to attestation (gqlc-1qijx, ruling
// docs/specs/ruling-0ii7l-optional-hop-attestation.md §3). It answers a question
// witnessesItsEndpoints cannot be asked, because it is about ONE nominated
// binding rather than about the edge's two ends: is `e` a hop of the very
// OPTIONAL MATCH clause that introduced `n`?
//
// When it is, `n` and `e` are null on exactly the same rows — one OPTIONAL
// MATCH matches its whole pattern or none of it, which is the premise
// demoteGroup (scope.go) already runs on in the opposite direction. So on every
// row where `n` is non-null the clause matched, `e` is present, and `e`'s far
// end does enumerate `n`. That is attestation conditional on `n` being
// non-null, which is exactly the claim a nullable binding's committed type
// makes; it is NOT a claim that `n` is non-null, and bindingNullable is
// untouched.
//
// It is a sibling predicate rather than a relaxation of witnessesItsEndpoints,
// and it is a DISJUNCT beside it rather than inside it, because
// endpointNarrowing's call has no binding in hand — folding this in there would
// silently change what that caller asks.
//
// The conjuncts, and what each refuses:
//
//   - the floor `>= 1`: OptionalGroup() == 0 is "no OPTIONAL clause introduced
//     this". query.go documents Nullable() ⇔ OptionalGroup() >= 1 for every
//     PARSER-produced binding, and the preserved legacy constructors
//     NewNullableNodeBinding / NewNullableEdgeBinding falsify it — they return
//     Nullable() with group 0. Without the floor two such bindings read
//     `0 == 0` and credit an edge witnessesItsEndpoints refuses.
//     TestTheGroupFloorRefusesLegacyNullableBindings is the row.
//
//   - group equality: `n.Nullable() && e.Nullable()` is NOT this condition.
//     Nullable() says the binding is nullable, not which clause made it so, so
//     it credits an edge from OPTIONAL clause B for a binding introduced by
//     OPTIONAL clause A — and on the rows where B missed, `n` is non-null and
//     B's far end enumerates nothing about it. Note what equality does to that
//     two-clause shape: the widening still FIRES there, through A's edge. What
//     is withheld is B's CONTRIBUTION, so the committed set is A's alone rather
//     than A ∩ B, and the observable is the WIDTH of the committed set rather
//     than the coverage bit.
//
//   - singleHopPattern and `written`: carried over from witnessesItsEndpoints,
//     which this disjunct bypasses. Being introduced by the clause does not
//     repair a variable-length hop — a closure names the ends of one of its
//     edges rather than the ends of the pattern, so the type it points at is
//     the wrong one and not a coarser one. `written` is inert (no OPTIONAL
//     MATCH can CREATE or MERGE) and is carried for symmetry.
//
//   - `carried`: the group id is honoured only on FIRST introduction and the
//     dedup is PER PART (mergeBinding, internal/query/cypher/pattern.go), so a
//     name the previous Part exported and this Part re-declares inside an
//     OPTIONAL clause is a FRESH binding carrying that clause's group.
//     Conjuncts (a)-(d) all hold for it and the attestation would be unsound:
//     the name is bound from its earlier Part and is non-null on the rows this
//     clause missed. `carried` refuses it.
//
//     inferUnlabelled's CARRY WINS filter drops every name carried as a NODE
//     before Phase B sees it, so this conjunct can only fire for a name carried
//     as something else. The ruling left its reachability open (§3.2) and
//     gqlc-1qijx settled it REACHABLE, its witness a `WITH count(p) AS c` alias
//     re-declared as `(c)` under a later Part's OPTIONAL MATCH.
//
//     gqlc-60jb narrowed that, and the standing this conjunct now has is worth
//     reading before touching it. scope.ValidateCarriedKinds refuses a carried
//     non-node re-declared as a node at Phase A1, so that witness is gone: every
//     route the guard can see is refused before Phase B runs. What is left is
//     the one route the guard deliberately skips — a name carried as a CALL
//     YIELD scalar. Measured on the rebased tree by replacing the body below
//     with a panic: ZERO reaches across the whole module's tests with the guard
//     live, five with it blinded, and a hand-written
//     `CALL test.labels() YIELD label WITH label … OPTIONAL MATCH (label)-[a:AUTHORED]->(y)`
//     panics with the guard LIVE. So it is still reached, and it is now reached
//     WITHOUT AN OBSERVABLE: commitUnlabelledRound refuses every such query a
//     few lines later, with a byte-identical message whether this conjunct
//     returns here or not. That is the standing the `written` conjunct above
//     already has, and it is why the pin is the direct call in
//     TestTheCarriedConjunctWithholdsAttestationFromACarriedName rather than a
//     corpus fixture: dropping this conjunct reddens nothing in the package.
func introducedByThisHop(n query.NodeBinding, e query.EdgeBinding, written, carried map[string]struct{}) bool {
	g := n.OptionalGroup()
	if g < 1 || g != e.OptionalGroup() || !singleHopPattern(e) {
		return false
	}
	if _, isCarried := carried[n.Variable()]; isCarried {
		return false
	}
	_, isWritten := written[e.Variable()]
	return !isWritten
}

// unify agrees two ResolvedTypes iff they are structurally equal or one side
// is ResolvedUnknown. Returns the agreed type and true on success, (nil, false)
// on conflict.
func unify(a, b ResolvedType) (ResolvedType, bool) {
	if _, ok := a.(ResolvedUnknown); ok {
		return b, true
	}
	if _, ok := b.(ResolvedUnknown); ok {
		return a, true
	}
	switch aa := a.(type) {
	case ResolvedProperty:
		return unifyIdentical(aa, b)
	case ResolvedScalar:
		return unifyIdentical(aa, b)
	case ResolvedTemporal:
		return unifyIdentical(aa, b)
	case ResolvedList:
		return unifyList(aa, b)
	case ResolvedNode:
		return unifyNode(aa, b)
	case ResolvedEdge:
		return unifyEdge(aa, b)
	default:
		return nil, false
	}
}

// unifyIdentical agrees two values of one comparable variant iff every field
// matches — the variants whose whole value is their type identity.
func unifyIdentical[T interface {
	comparable
	ResolvedType
}](aa T, b ResolvedType) (ResolvedType, bool) {
	bb, ok := b.(T)
	if !ok || bb != aa {
		return nil, false
	}
	return aa, true
}

func unifyList(aa ResolvedList, b ResolvedType) (ResolvedType, bool) {
	bb, ok := b.(ResolvedList)
	if !ok {
		return nil, false
	}
	el, ok := unify(aa.Element, bb.Element)
	if !ok {
		return nil, false
	}
	return ResolvedList{Element: el, Nullable: aa.Nullable}, true
}

// unifyNode agrees on Labels alone; Nullable is a's.
func unifyNode(aa ResolvedNode, b ResolvedType) (ResolvedType, bool) {
	bb, ok := b.(ResolvedNode)
	if !ok || bb.Labels != aa.Labels {
		return nil, false
	}
	return aa, true
}

// unifyEdge agrees on EdgeKey alone; Nullable is a's.
func unifyEdge(aa ResolvedEdge, b ResolvedType) (ResolvedType, bool) {
	bb, ok := b.(ResolvedEdge)
	if !ok || bb.EdgeKey != aa.EdgeKey {
		return nil, false
	}
	return aa, true
}

// effectClause names the mutating clause an ErrUnknownProperty refusal was
// raised under. It exists because the variable and the property in that
// sentence both come from the QUERY, so every construction site that renders
// them bare renders the same bytes: `SET r.notAProp`, `REMOVE r.notAProp` and
// `DELETE r.notAProp` on one binding all refused with `unknown property:
// r.notAProp`, and errors.Is reports only the sentinel, so a refusal
// attributed to the wrong clause was invisible to every test that could be
// written — rewriting one site's format as another's was a literal no-op on
// the bytes (bd gqlc-vplu, measured on PR #2843).
//
// The zero value is the read path, which is under no mutating clause and whose
// text is unchanged; only the effect validators pass a named clause.
type effectClause string

const (
	clauseRead          effectClause = ""
	clauseSet           effectClause = "SET"
	clauseMergeOnCreate effectClause = "ON CREATE SET"
	clauseMergeOnMatch  effectClause = "ON MATCH SET"
	clauseRemove        effectClause = "REMOVE"
	clauseDelete        effectClause = "DELETE"
)

// prefix renders the clause as a leading qualifier for a refusal detail, or
// the empty string on the read path. Kept as a prefix rather than a whole
// message so each arm keeps its own format string and stays separately
// mutable.
func (c effectClause) prefix() string {
	if c == clauseRead {
		return ""
	}
	return string(c) + " "
}

// validateEffect dispatches one Effect through its per-variant validator against
// the scope's committed binding tables. The dispatch is a type switch on
// query.Effect — declared at internal/query/query.go's `type Effect interface`,
// with the eight variants declaring isEffect below it.
//
// That sum is NOT closed: the unexported isEffect marker has value receivers,
// so it seals DECLARATION of the interface, not INHABITATION.
// `*query.CreateEffect` and `struct{ query.Effect }` satisfy Effect from any
// package in the module and match none of the arms below. Control reaches the
// default arm.
//
// The default therefore refuses, through the error channel — which validateEffect has and
// attributeUse in internal/query/cypher does not — because an Effect the parser
// built that R6 has no validator for is a coverage gap to report, not a
// corrupted value to crash on. Pinned by
// TestValidateEffectDefaultRefusesAForeignEffect.
//
// setClause names the clause a SetPropertyEffect is carried by, which is the
// one thing the effect value itself does not know: SET at the top level,
// ON CREATE SET / ON MATCH SET inside a MERGE. Every other variant names
// itself, because only Set-family effects nest inside MERGE:
// query.MergeEffect's OnMatch and OnCreate return []SetEffect, not []Effect,
// so the five non-Set variants are excluded by the compiler at the ON action
// slot rather than by a check here. Cited by type because a line range into
// query.go drifts.
func validateEffect(sc *scope, e query.Effect, s schema.Schema, setClause effectClause) error {
	switch ee := e.(type) {
	case query.CreateEffect:
		return validateCreateEffect(sc, ee)
	case query.MergeEffect:
		return validateMergeEffect(sc, ee, s)
	case query.SetPropertyEffect:
		return validateSetPropertyEffect(sc, ee, s, setClause)
	case query.SetEntityEffect:
		return validateSetEntityEffect(sc, ee)
	case query.SetLabelsEffect:
		return validateSetLabelsEffect(sc, ee, s)
	case query.RemovePropertyEffect:
		return validateRemovePropertyEffect(sc, ee, s)
	case query.RemoveLabelsEffect:
		return validateRemoveLabelsEffect(sc, ee, s)
	case query.DeleteEffect:
		return validateDeleteEffect(sc, ee, s)
	default:
		return fmt.Errorf("%w: unknown Effect variant (%T)", ErrOutOfR0Scope, e)
	}
}

// validateCreateEffect walks e.Variables() and confirms each non-empty name is
// present in sc.nodeTypes OR sc.nodeCands OR sc.edgeBindings. Anonymous edges
// (v == "") skip: the parser's CREATE handler — func (l *listener)
// EnterOC_Create in internal/query/cypher/listener.go — documents and produces
// that shape ("a named binding contributes its variable; an anonymous edge
// contributes an empty string"). Reachability of the tripwire is zero from
// parser input.
func validateCreateEffect(sc *scope, e query.CreateEffect) error {
	if v, ok := unboundEffectVariable(sc, e.Variables()); !ok {
		return fmt.Errorf("%w: CREATE variable %q not bound after phase C", ErrInvalidEffectTarget, v)
	}
	return nil
}

// unboundEffectVariable returns the first non-empty name in vars bound in none
// of sc.nodeTypes, sc.nodeCands and sc.edgeBindings, with ok false; ok is true
// when every name is bound.
func unboundEffectVariable(sc *scope, vars []string) (string, bool) {
	for _, v := range vars {
		if v == "" {
			continue
		}
		if _, ok := sc.nodeTypes[v]; ok {
			continue
		}
		if _, ok := sc.nodeCands[v]; ok {
			continue
		}
		if _, ok := sc.edgeBindings[v]; ok {
			continue
		}
		return v, false
	}
	return "", true
}

// validateMergeEffect runs the CREATE variable-presence check and routes each
// SetEffect in OnMatch / OnCreate through the SET-family validators. Sub-sum
// type-safety comes from the []SetEffect return on query.MergeEffect's OnMatch
// and OnCreate, which excludes the five non-Set variants at compile time.
func validateMergeEffect(sc *scope, e query.MergeEffect, s schema.Schema) error {
	if v, ok := unboundEffectVariable(sc, e.Variables()); !ok {
		return fmt.Errorf("%w: MERGE variable %q not bound after phase C", ErrInvalidEffectTarget, v)
	}
	for _, se := range e.OnMatch() {
		if err := validateEffect(sc, se, s, clauseMergeOnMatch); err != nil {
			return err
		}
	}
	for _, se := range e.OnCreate() {
		if err := validateEffect(sc, se, s, clauseMergeOnCreate); err != nil {
			return err
		}
	}
	return nil
}

// validateSetPropertyEffect is validatePropertyEffectTarget under SET, or under
// the MERGE sub-clause `clause` names.
func validateSetPropertyEffect(sc *scope, e query.SetPropertyEffect, s schema.Schema, clause effectClause) error {
	return validatePropertyEffectTarget(sc, e.Target(), s, clause, "SET")
}

// validatePropertyEffectTarget resolves ref against the binding tables and
// looks the property up on the resolved schema entity. Rejects var-length edge
// targets (a var-length binding is a list of edges, not one edge). Rejects
// projection-alias targets and out-of-scope names (defensive tripwire) with
// ErrInvalidEffectTarget. Those name `verb`, the bare clause keyword, which for
// the MERGE sub-clauses is SET where clause.prefix() spells them out.
func validatePropertyEffectTarget(sc *scope, ref query.Ref, s schema.Schema, clause effectClause, verb string) error {
	v := ref.Variable
	p := ref.Property
	if nt, ok := sc.nodeTypes[v]; ok {
		if _, ok := nt.Properties[p]; !ok {
			return fmt.Errorf("%w: %s%s.%s", ErrUnknownProperty, clause.prefix(), v, p)
		}
		return nil
	}
	if nts, ok := sc.nodeCands[v]; ok {
		_, err := unionNodeProperty(nts, v, p, false, clause)
		return err
	}
	if et, ok := sc.edgeTypes[v]; ok {
		if sc.edgeBindings[v].Hops() != nil {
			return fmt.Errorf("%w: %s on variable-length edge %q", ErrInvalidEffectTarget, verb, v)
		}
		if _, ok := et.Properties[p]; !ok {
			return fmt.Errorf("%w: %s%s.%s", ErrUnknownProperty, clause.prefix(), v, p)
		}
		return nil
	}
	if cands, ok := sc.edgeCands[v]; ok {
		if sc.edgeBindings[v].Hops() != nil {
			return fmt.Errorf("%w: %s on variable-length edge %q", ErrInvalidEffectTarget, verb, v)
		}
		_, err := unionProperty(cands, s, v, p, false, clause)
		return err
	}
	if _, ok := sc.carriedResolvedTypes[v]; ok {
		return fmt.Errorf("%w: %s %s.%s: %q resolves to a projection alias, not an entity binding", ErrInvalidEffectTarget, verb, v, p, v)
	}
	return fmt.Errorf("%w: %s %s.%s: %q not in any Part scope", ErrInvalidEffectTarget, verb, v, p, v)
}

// validateSetEntityEffect resolves the target variable against the entity
// binding tables. Rejects var-length edge targets and projection-alias / out-
// of-scope targets with ErrInvalidEffectTarget. No property-existence check —
// the RHS map's keys are runtime (per §4.3.2 in the R6 spec).
func validateSetEntityEffect(sc *scope, e query.SetEntityEffect) error {
	v := e.TargetVariable()
	if _, ok := sc.nodeTypes[v]; ok {
		return nil
	}
	if _, ok := sc.nodeCands[v]; ok {
		return nil
	}
	if _, ok := sc.edgeTypes[v]; ok {
		if sc.edgeBindings[v].Hops() != nil {
			return fmt.Errorf("%w: SET on variable-length edge %q", ErrInvalidEffectTarget, v)
		}
		return nil
	}
	if _, ok := sc.edgeCands[v]; ok {
		if sc.edgeBindings[v].Hops() != nil {
			return fmt.Errorf("%w: SET on variable-length edge %q", ErrInvalidEffectTarget, v)
		}
		return nil
	}
	if _, ok := sc.carriedResolvedTypes[v]; ok {
		return fmt.Errorf("%w: SET %s = ...: %q resolves to a projection alias, not an entity binding", ErrInvalidEffectTarget, v, v)
	}
	return fmt.Errorf("%w: SET %s = ...: %q not in any Part scope", ErrInvalidEffectTarget, v, v)
}

// validateSetLabelsEffect verifies the target is a node binding (edges reject
// with ErrInvalidEffectTarget since labels are node-only), then confirms each
// label individually appears in at least one declared NodeType's LabelSet.
// Missing labels surface ErrUnknownLabel per §4.3.3.
func validateSetLabelsEffect(sc *scope, e query.SetLabelsEffect, s schema.Schema) error {
	return validateLabelsEffectTarget(sc, e.TargetVariable(), e.Labels(), s, clauseSet)
}

// validateLabelsEffectTarget is the body validateSetLabelsEffect and
// validateRemoveLabelsEffect share; `clause` is the bare keyword each refusal
// names.
func validateLabelsEffectTarget(sc *scope, v string, labels graph.LabelSet, s schema.Schema, clause effectClause) error {
	if _, ok := sc.nodeTypes[v]; !ok {
		if _, isCand := sc.nodeCands[v]; !isCand {
			if _, ok := sc.edgeBindings[v]; ok {
				return fmt.Errorf("%w: %s labels on edge binding %q", ErrInvalidEffectTarget, clause, v)
			}
			if _, ok := sc.carriedResolvedTypes[v]; ok {
				return fmt.Errorf("%w: %s labels on projection alias %q", ErrInvalidEffectTarget, clause, v)
			}
			return fmt.Errorf("%w: %s %s: %q not in any Part scope", ErrInvalidEffectTarget, clause, v, v)
		}
	}
	for _, L := range labels {
		if !labelDeclared(L, s) {
			return fmt.Errorf("%w: %s %s:%s: label %q not declared on any node type", ErrUnknownLabel, clause, v, L, L)
		}
	}
	return nil
}

// validateRemovePropertyEffect mirrors validateSetPropertyEffect: same target
// resolution, same property-existence check. No value side to check.
func validateRemovePropertyEffect(sc *scope, e query.RemovePropertyEffect, s schema.Schema) error {
	return validatePropertyEffectTarget(sc, e.Target(), s, clauseRemove, "REMOVE")
}

// validateRemoveLabelsEffect is the REMOVE analogue of validateSetLabelsEffect:
// same target discipline, same per-label declaration check.
func validateRemoveLabelsEffect(sc *scope, e query.RemoveLabelsEffect, s schema.Schema) error {
	return validateLabelsEffectTarget(sc, e.TargetVariable(), e.Labels(), s, clauseRemove)
}

// validateDeleteEffect walks e.Targets() for bare-shape checks (entity DELETE
// or bare-property DELETE) and e.Refs() as a defensive walk (parser
// referential integrity already covers them). See §4.4.
func validateDeleteEffect(sc *scope, e query.DeleteEffect, s schema.Schema) error {
	for _, t := range e.Targets() {
		if err := validateDeleteTarget(sc, t, s); err != nil {
			return err
		}
	}
	// Refs walk: parser's referential-integrity sweep covers these; skip per
	// §4.4 step 2 ("R6 runs no additional check on e.Refs()").
	return nil
}

// validateDeleteTarget checks one DELETE target. An empty Property is the
// entity shape; anything else is the bare-property shape.
func validateDeleteTarget(sc *scope, t query.Ref, s schema.Schema) error {
	if t.Property == "" {
		return validateDeleteEntityTarget(sc, t.Variable)
	}
	return validatePropertyEffectTarget(sc, t, s, clauseDelete, "DELETE")
}

// validateDeleteEntityTarget checks a whole-entity DELETE target. Every
// entity lane admits it unconditionally; only a projection alias and an
// unbound name are refused.
func validateDeleteEntityTarget(sc *scope, v string) error {
	if _, ok := sc.nodeTypes[v]; ok {
		return nil
	}
	if _, ok := sc.nodeCands[v]; ok {
		return nil
	}
	if _, ok := sc.edgeTypes[v]; ok {
		return nil
	}
	if _, ok := sc.edgeCands[v]; ok {
		return nil
	}
	if _, ok := sc.carriedResolvedTypes[v]; ok {
		return fmt.Errorf("%w: DELETE %s: %q resolves to a projection alias, not an entity binding", ErrInvalidEffectTarget, v, v)
	}
	return fmt.Errorf("%w: DELETE %s: %q not in any Part scope", ErrInvalidEffectTarget, v, v)
}

// resolveNodeLabels resolves a query node binding's label set to the set of
// declared node types that satisfy it (ISO 39075 §16.8 satisfaction). A type
// satisfies `labels` when its complete label set is a superset of `labels`
// — including the case where equality holds. The exact-match fast path that
// previously gave identity-match precedence is removed (ADR 0022): satisfaction
// is satisfaction, and every satisfying type is returned.
//
// Returns a non-empty slice on success. The caller dispatches:
//   - len == 1: singular, bind via BindNode.
//   - len > 1:  plural, bind via BindNodeCands; property projection uses
//     intersection (unionNodeProperty); whole-entity reference is refused
//     with ErrAmbiguousLabel. This function is only reached for a binding
//     that spelled labels, which is why the refusal names the label set;
//     Phase B's plural commitment reaches the same whole-entity arm from an
//     unlabelled binding and is refused with ErrAmbiguousBinding, on the
//     scope.unlabelledCands provenance.
//
// Zero satisfying types with all labels declared returns ErrUnknownLabel
// (no type carries the full combination). Any undeclared label also returns
// ErrUnknownLabel (per-label check fires first).
//
// The satisfying set tests against each declared type's COMPLETE label set,
// never its identity. An element carries every label its type implies, so
// implied labels satisfy a query expression exactly as key labels do; keying
// satisfaction on identity would make a `=>` declaration unmatchable by the
// labels it implies.
func resolveNodeLabels(labels graph.LabelSet, s schema.Schema) ([]schema.NodeType, error) {
	if undeclared := undeclaredLabels(labels, s); len(undeclared) > 0 {
		return nil, fmt.Errorf("%w: %s is not declared on any node type", ErrUnknownLabel, strings.Join(undeclared, ", "))
	}
	satisfying := satisfyingNodeTypes(labels, s)
	if len(satisfying) == 0 {
		return nil, fmt.Errorf("%w: no node type satisfies %s; declared types carrying these labels: %s", ErrUnknownLabel, labels.Key(), formatDeclaredCarrying(labels, s))
	}
	result := make([]schema.NodeType, len(satisfying))
	for i, id := range satisfying {
		result[i] = s.Nodes[id]
	}
	return result, nil
}

// undeclaredLabels returns the labels in `labels` carried by no declared node
// type. Order-preserving so the diagnostic reads in query-source order.
func undeclaredLabels(labels graph.LabelSet, s schema.Schema) []string {
	var out []string
	for _, l := range labels {
		if !labelDeclared(l, s) {
			out = append(out, l)
		}
	}
	return out
}

// undeclaredRelationshipTypeWarnings is ADR 0032's detector: one warning per
// relationship type a query names that the schema declares NOWHERE.
//
// The test is deliberately "declared nowhere", not "absent from this edge's
// candidate set". Losing a candidate to its endpoints is ADR 0022 narrowing
// working as designed — `(:Person)-[r:AUTHORED|REPORTED]->(:Post)` drops
// REPORTED because REPORTED runs the other way, and the author who wrote the
// alternation to cover both directions wants exactly that. Warning there would
// fire on ordinary queries and bury the signal this exists for. A relationship
// type no declaration mentions at all is a different fact: either the author
// misspelled it, or the graph has grown a type the schema has not caught up
// with, and gqlc cannot tell those apart but can say what it did.
//
// Only edges whose closure SUCCEEDS reach this. An edge whose every named type
// is undeclared has an empty candidate set and closeEdge refuses it with
// ErrUnknownEdge, so resolve returns before the walk and no edge collects both
// a refusal and a warning.
//
// Deduplicated query-wide by type name in first-appearance order: one
// misspelling repeated across three MATCHes is one mistake.
func undeclaredRelationshipTypeWarnings(q query.Query, s schema.Schema) []Warning {
	declared := make(map[graph.LabelSetKey]struct{}, len(s.Edges))
	for k := range s.Edges {
		declared[k.KeyLabels] = struct{}{}
	}

	var out []Warning
	seen := make(map[string]struct{})
	for _, br := range q.Branches {
		for _, part := range br.Parts {
			for _, b := range part.Bindings {
				e, ok := b.(query.EdgeBinding)
				if !ok {
					continue
				}
				out = appendUndeclaredRelationshipTypeWarnings(out, e, declared, seen)
			}
		}
	}
	return out
}

// appendUndeclaredRelationshipTypeWarnings appends one warning per label of e
// that declared lacks and seen has not yet recorded, marking each in seen.
func appendUndeclaredRelationshipTypeWarnings(out []Warning, e query.EdgeBinding, declared map[graph.LabelSetKey]struct{}, seen map[string]struct{}) []Warning {
	for _, l := range e.Labels() {
		if _, ok := declared[graph.LabelSet{l}.Key()]; ok {
			continue
		}
		if _, dup := seen[l]; dup {
			continue
		}
		seen[l] = struct{}{}
		out = append(out, Warning{
			Producer: producerUndeclaredRelationshipType,
			Text:     undeclaredRelationshipTypeMessage(l, e),
		})
	}
	return out
}

// undeclaredRelationshipTypeMessage words one ADR 0032 warning. It has to be
// actionable read alone on stderr, so it names the type, places the edge in the
// author's own query text, states what gqlc did, and offers both readings —
// gqlc cannot choose between them and must not pretend to.
func undeclaredRelationshipTypeMessage(label string, e query.EdgeBinding) string {
	return fmt.Sprintf(
		"warning: relationship type %q is not declared in the schema; %s was narrowed to its declared types and no decoder is generated for %q, so a row of that type fails at runtime. Fix the spelling if it is misspelled, or declare it if the graph has drifted ahead of the schema.",
		label, describeEdgeBinding(e), label)
}

// satisfyingNodeTypes returns the identities of the declared node types whose
// complete label set is a superset of `labels`. It returns identities because
// the caller indexes s.Nodes with them; the superset test itself reads the
// complete label set.
//
// The superset is not required to be proper. It could not be reached by an
// equal set before gqlc-h9n.8, because the caller's identity fast path caught
// every equality; a `=>` type whose complete label set equals `labels` but whose
// identity does not arrives here, and admitting it is the point.
func satisfyingNodeTypes(labels graph.LabelSet, s schema.Schema) []graph.LabelSetKey {
	want := make(map[string]struct{}, len(labels))
	for _, l := range labels {
		want[l] = struct{}{}
	}
	var out []graph.LabelSetKey
	for id, nt := range s.Nodes {
		carried := make(map[string]struct{})
		for _, l := range nt.CompleteLabels.Split() {
			carried[l] = struct{}{}
		}
		ok := true
		for l := range want {
			if _, has := carried[l]; !has {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// formatDeclaredCarrying lists the identities of declared node types that carry
// ANY of the queried labels — the "here are the near misses" hint. Used only
// when the satisfying set is empty but every queried label is declared
// somewhere.
func formatDeclaredCarrying(labels graph.LabelSet, s schema.Schema) string {
	want := make(map[string]struct{}, len(labels))
	for _, l := range labels {
		want[l] = struct{}{}
	}
	var keys []graph.LabelSetKey
	for id, nt := range s.Nodes {
		for _, l := range nt.CompleteLabels.Split() {
			if _, has := want[l]; has {
				keys = append(keys, id)
				break
			}
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return formatKeys(keys)
}

func formatKeys(keys []graph.LabelSetKey) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = string(k)
	}
	return strings.Join(parts, ", ")
}

// labelDeclared reports whether label is carried by any declared NodeType —
// the R6 policy per §4.3.3 (per-label existence, not union-existence). It reads
// the complete label set, because an implied label is one an element carries
// and so is one a query may name. Naive O(|s.Nodes| × avg-arity) iteration;
// schemas are small.
func labelDeclared(label string, s schema.Schema) bool {
	for _, nt := range s.Nodes {
		for _, lbl := range nt.CompleteLabels.Split() {
			if lbl == label {
				return true
			}
		}
	}
	return false
}

// argAssignable reports whether an argument mined to argType at parse can be
// assigned to a signature parameter declared with token. The 0ig-adopted
// assignability lattice (spec §8.2):
//
//   - INTEGER: strict — TypeInt only.
//   - FLOAT:   loose  — TypeFloat OR TypeInt (TCK Call3 [5] admits INTEGER
//     at a FLOAT-typed position; ADR 0007 line 173 does not exclude this).
//   - STRING:  strict — TypeString only.
//   - NUMBER:  loose  — TypeInt OR TypeFloat (ADR 0007 line 172-174:
//     "assignable-from INTEGER-or-FLOAT at the argument site").
//
// TypeUnknown and TypeNull are resolver-side wildcards: TypeUnknown for a
// $param / n.name argument (the parser cannot type-narrow those at CALL-site),
// TypeNull for a bare null literal (func literalType in
// internal/query/cypher/shape.go mines NULL to TypeNull on its `case
// lit.NULL() != nil` arm, and type TypeNull in internal/query/type.go is a
// distinct sum member from type TypeUnknown). Admitting both
// preserves R7's parser-authoritative posture and validates TCK Call5 [4]
// (CALL test.my.proc(null) against nullable-typed params). A downstream
// $param whose enclosing type disagrees with the sig token is caught by the
// parameter-unification pass in ExprInProjection anyway.
func argAssignable(token procsig.TypeToken, argType query.Type) bool {
	if _, isUnknown := argType.(query.TypeUnknown); isUnknown {
		return true
	}
	if _, isNull := argType.(query.TypeNull); isNull {
		return true
	}
	switch token {
	case procsig.TokenInteger:
		_, ok := argType.(query.TypeInt)
		return ok
	case procsig.TokenFloat:
		_, isFloat := argType.(query.TypeFloat)
		_, isInt := argType.(query.TypeInt) // §8.2.1: TCK Call3 [5] admits INTEGER-at-FLOAT.
		return isFloat || isInt
	case procsig.TokenString:
		_, ok := argType.(query.TypeString)
		return ok
	case procsig.TokenNumber:
		_, isFloat := argType.(query.TypeFloat)
		_, isInt := argType.(query.TypeInt)
		return isFloat || isInt
	}
	// Below the switch rather than in a `default`, so `exhaustive` still
	// checks this bridge for a missing arm; the answer for an unnamed
	// token is unchanged (bd gqlc-51l6m).
	return false
}
