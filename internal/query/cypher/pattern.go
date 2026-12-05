package cypher

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/chibidi-io/gqlc/internal/grammar/cypher/gen"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/query"
)

// isDotDotToken reports whether tree is the '..' terminal in an oC_RangeLiteral —
// the grammar token that separates the lower bound from the upper. The
// generated token constant is CypherParserT__11 (=12); routing through the
// ANTLR TerminalNode/Symbol interface keeps this test structural.
func isDotDotToken(tree antlr.Tree) bool {
	tn, ok := tree.(antlr.TerminalNode)
	if !ok {
		return false
	}
	return tn.GetSymbol().GetTokenType() == gen.CypherParserT__11
}

// collectPattern lowers one MATCH clause's comma-separated pattern parts into
// bindings. Each part is a chain of node patterns joined by relationship
// patterns. A named path (p = ...) contributes its member bindings the same
// way plus a PathBinding whose Members list is the shape-faithful, tagged-sum
// sequence of the path's elements in textual order (Stage 8 spec §1.2, §1.5):
// named nodes/edges surface as NamedNodeMember / NamedEdgeMember, and
// anonymous edges and anonymous intermediate nodes surface as
// AnonEdgeMember / AnonNodeMember slots (the anonymous slots carry no name,
// so they never collide with a user variable in the byVar namespace).
// group is the introducing OPTIONAL MATCH clause's query-scoped id, or 0 for
// a required clause (ay9): any binding first introduced here records it and
// is nullable iff group ≥ 1 (ADR 0006).
func (l *listener) collectPattern(p gen.IOC_PatternContext, group int) {
	if p == nil || l.err != nil {
		return
	}
	for _, part := range p.AllOC_PatternPart() {
		l.collectPatternPart(part, group)
		if l.err != nil {
			return
		}
	}
}

// collectPatternPart lowers a single oC_PatternPart. Factored out of
// collectPattern so MERGE (which admits exactly one oC_PatternPart per the
// grammar — Cypher.g4 §oC_Merge) can share the code path without the outer
// comma-list loop.
func (l *listener) collectPatternPart(part gen.IOC_PatternPartContext, group int) {
	if part == nil {
		return
	}
	var pathVar string
	if v := part.OC_Variable(); v != nil {
		pathVar = variableName(v)
	}
	var pathMembers []query.PathMember
	if pathVar != "" {
		// Only accumulate the members list when the pattern part is a
		// named path — collectPatternElement records to this slice
		// alongside the part's raw bindings when non-nil.
		pathMembers = make([]query.PathMember, 0, 8)
		l.setPathMemberSink(&pathMembers)
	}
	l.collectPatternElement(part.OC_AnonymousPatternPart().OC_PatternElement(), group)
	l.setPathMemberSink(nil)
	if l.err != nil {
		return
	}
	if pathVar != "" {
		// Three-way collision sweep: an existing UnwindBinding with the same
		// name is a kind conflict (path vs unwind), symmetric with the
		// pathBindings-vs-byVar check in buildPart. byVar and byVar-vs-path
		// are handled elsewhere; this catches the path-vs-unwind direction
		// at listener time so the fail-site stays local to the offending
		// clause (spec §4.3 amend).
		for _, ub := range l.curPart.unwindBindings {
			if ub.Variable() == pathVar {
				l.fail(fmt.Errorf("%w: %s", ErrVariableKindConflict, pathVar))
				return
			}
		}
		pb, err := query.NewPathBinding(pathVar, pathMembers)
		if err != nil {
			l.fail(err)
			return
		}
		l.appendPathBinding(pb)
	}
}

// recordPathNode appends a node member for the current pattern position onto
// the current named-path member sink (a no-op outside a named path). A named
// node contributes its NamedNodeMember; an anonymous node contributes an
// AnonNodeMember placeholder so the members list is shape-faithful.
func (l *listener) recordPathNode(variable string) {
	if l.curPart.pathMemberSink == nil {
		return
	}
	if variable == "" {
		l.appendPathMember(query.AnonNodeMember{})
		return
	}
	m, err := query.NewNamedNodeMember(variable)
	if err != nil {
		l.fail(err)
		return
	}
	l.appendPathMember(m)
}

// recordPathEdge appends an edge member for the current pattern position onto
// the current named-path member sink (a no-op outside a named path). A named
// edge contributes its NamedEdgeMember; an anonymous edge contributes an
// AnonEdgeMember slot (no name, so it never competes with a user variable
// in the byVar namespace — the fix for the pre-fix synthetic-name collision).
func (l *listener) recordPathEdge(variable string) {
	if l.curPart.pathMemberSink == nil {
		return
	}
	if variable == "" {
		l.appendPathMember(query.AnonEdgeMember{})
		return
	}
	m, err := query.NewNamedEdgeMember(variable)
	if err != nil {
		l.fail(err)
		return
	}
	l.appendPathMember(m)
}

// collectPatternElement lowers a single pattern element: a head node followed by
// zero or more (relationship, node) chain links. A parenthesised element
// ('(' patternElement ')') is unwrapped. Each chain link becomes an edge binding
// whose endpoints are the node on either side. group flows through so any
// binding first introduced here records its OPTIONAL group (0 = required).
func (l *listener) collectPatternElement(e gen.IOC_PatternElementContext, group int) {
	for e != nil && e.OC_NodePattern() == nil {
		e = e.OC_PatternElement() // unwrap '(' patternElement ')'
	}
	if e == nil {
		return
	}

	// 5xg: the head node is "bare" iff no chain link follows it. A node
	// with an adjacent edge chain link on either side is never bare (§2.3);
	// non-head nodes in the loop below always have the immediately-preceding
	// chain link on their left, so they pass bare=false unconditionally.
	chain := e.AllOC_PatternElementChain()
	headBare := len(chain) == 0

	prev := e.OC_NodePattern()
	l.collectNode(prev, group, headBare)
	if l.err != nil {
		return
	}

	for _, link := range chain {
		next := link.OC_NodePattern()
		// Record in textual first-appearance order: the relationship variable is
		// written before the node that follows it. collectEdge reads next only to
		// form the target endpoint; it does not need next's binding recorded first.
		l.collectEdge(link.OC_RelationshipPattern(), prev, next, group)
		if l.err != nil {
			return
		}
		l.collectNode(next, group, false)
		if l.err != nil {
			return
		}
		prev = next
	}
}

// collectNode records a node pattern. A named node is a binding (deduped, labels
// merged); an anonymous node is not a binding (C3) — its labels live inline on
// the edge endpoint, and a standalone anonymous node is a pure filter, ignored.
// Inside a named path (pathMemberSink is non-nil), the node also contributes
// a member entry so the path's Members list is shape-faithful. Stage 9: when
// the variable is already bound in the current part as an UNWIND binding, the
// MATCH occurrence is a constraint on that existing name (the UNWIND element
// type may itself be a node — a `list<node>` unwound yields node-typed values,
// so MATCH-reuse is legitimate) — the parser does not emit a fresh NodeBinding;
// the endpoint / path-member is recorded against the existing binding via the
// shared name. A path binding deliberately does NOT trigger the skip: a named
// path reused as a node/edge pattern is a compile-time kind conflict per
// openCypher (a path is never a node/edge), so the existing buildPart
// pathBindings-vs-byVar collision check must fire.
func (l *listener) collectNode(n gen.IOC_NodePatternContext, group int, bare bool) {
	if n == nil {
		return
	}
	variable := ""
	if v := n.OC_Variable(); v != nil {
		variable = variableName(v)
	}
	l.mineInlineMap(variable, n.OC_Properties())
	if variable != "" && !l.nameBoundAsUnwind(variable) {
		l.mergeBinding(variable, graph.Node, mergeOccurrence{labels: nodeLabels(n.OC_NodeLabels()), group: group}, bare)
	}
	l.recordPathNode(variable)
}

// nameBoundAsUnwind reports whether a variable is already bound in the
// current part as an UNWIND binding whose element type could plausibly
// stand in for the pattern position (node or edge). The three-way gate
// — TypeNode, TypeEdge, TypeUnknown — is the correctness fix (Stage 9
// fix round, B2): a scalar-elemType UNWIND is not a legitimate
// pattern-position source, so the skip must not fire and the reuse must
// fall through to mergeBinding → byVar collision → ErrVariableKindConflict.
// Without the gate, a MATCH after `UNWIND [1,2] AS x` silently discarded
// the node/edge binding (label constraints included), and the resolver
// saw an unrelated a and b as if the edge did not exist.
//
// TypeNode / TypeEdge / TypeUnknown are the safe passes:
//   - TypeNode / TypeEdge: the concrete list-of-entity case
//     (`WITH collect(n) AS ns UNWIND ns AS m MATCH (m)`);
//   - TypeUnknown: the honest posture the Stage-6 typer records when
//     the source expression's element type cannot be pinned (aggregate
//     identity below the boundary, ADR 0005), and the resolver upgrades
//     from the schema.
//
// Any other concrete elemType (int, string, bool, list<…>, temporal, …)
// is definitely not a node or an edge, and the parser rejects at
// compile time — the byVar collision is the fail-site.
//
// Path bindings deliberately do NOT trigger this skip: a named-path
// variable reused as a node/edge pattern is a **compile-time** kind
// conflict per openCypher (a path is never a node/edge), so the
// existing buildPart pathBindings-vs-byVar collision check must fire.
func (l *listener) nameBoundAsUnwind(variable string) bool {
	for _, ub := range l.curPart.unwindBindings {
		if ub.Variable() != variable {
			continue
		}
		switch ub.ElementType().(type) {
		case query.TypeNode, query.TypeEdge, query.TypeUnknown:
			return true
		}
		return false
	}
	return false
}

// collectEdge records a relationship between prev and next as an edge binding.
// Multi-type relationships collect every type in textual first-appearance
// order onto the binding's LabelSet (Stage 8); variable-length relationships
// carry a non-nil hops range (Stage 8). A directed left-arc is canonicalised
// to source->target, while an undirected edge keeps textual order with the
// undirected flag set (Stage 5). Each endpoint is formed from its node (a
// VarEndpoint for a named node, an InlineEndpoint otherwise). group marks any
// edge binding (named or anonymous) introduced here with its OPTIONAL clause's
// id (0 = required clause; nullable ⇔ group ≥ 1).
func (l *listener) collectEdge(r gen.IOC_RelationshipPatternContext, prev, next gen.IOC_NodePatternContext, group int) {
	left := r.OC_LeftArrowHead() != nil
	right := r.OC_RightArrowHead() != nil
	// One arrow (left != right) is directed; both heads (<-[]->) or neither (-[]-)
	// is undirected — openCypher treats both spellings the same (Stage 5).
	directed := left != right

	// Canonicalise only a directed left-pointing arc to next->prev (mirrors the
	// schema side). An undirected edge keeps textual order prev->next — note <-->
	// has left==true, so the directed guard is required to avoid flipping it.
	srcNode, tgtNode := prev, next
	if directed && left {
		srcNode, tgtNode = next, prev
	}
	source := l.endpoint(srcNode)
	target := l.endpoint(tgtNode)

	var variable string
	var labels graph.LabelSet
	var hops *query.EdgeHops
	if d := r.OC_RelationshipDetail(); d != nil {
		variable, labels, hops = l.collectEdgeDetail(d)
		if l.err != nil {
			return
		}
	}

	l.recordEndpointRefs(source, target)
	occ := mergeOccurrence{labels: labels, source: source, target: target, group: group, undirected: !directed, hops: hops}
	if variable == "" {
		// An anonymous edge is its own binding (C1): append the raw binding and let
		// build() construct it once, exactly as the named path does — no early
		// construct just to read back the (unchanged) labels. Anonymous edges
		// introduced inside OPTIONAL MATCH carry the group id (and thus the
		// nullable flag) uniformly (ADR 0006; ay9) even though no Ref will ever
		// observe it.
		l.appendBinding(occ.introduce("", graph.Edge))
		l.recordPathEdge("")
		return
	}
	if !l.nameBoundAsUnwind(variable) {
		l.mergeNamedEdge(variable, occ)
	}
	l.recordPathEdge(variable)
}

// collectEdgeDetail reads the bracketed [...] part of a relationship pattern:
// its variable name, its relationship types and its hop range. Inline
// properties are mined against the variable; a failure there or in the hop
// range sets l.err.
func (l *listener) collectEdgeDetail(d gen.IOC_RelationshipDetailContext) (variable string, labels graph.LabelSet, hops *query.EdgeHops) {
	if v := d.OC_Variable(); v != nil {
		variable = variableName(v)
	}
	l.mineInlineMap(variable, d.OC_Properties())
	if l.err != nil {
		return variable, labels, hops
	}
	labels = relTypes(d.OC_RelationshipTypes())
	if rl := d.OC_RangeLiteral(); rl != nil {
		h, err := edgeHopsFromRangeLiteral(rl)
		if err != nil {
			l.fail(err)
			return variable, labels, hops
		}
		hops = &h
	}
	return variable, labels, hops
}

// mergeNamedEdge merges a named edge occurrence into the part's bindings.
//
// 0kq: detect a required chain re-reference of an OPTIONAL-introduced edge
// variable. A re-reference in a required clause (group == 0) on an edge that
// was previously introduced as OPTIONAL (optionalGroup > 0) witnesses that
// the edge is non-null on all surviving rows. Set the flag monotonically on
// the raw binding after mergeBinding updates it.
func (l *listener) mergeNamedEdge(variable string, occ mergeOccurrence) {
	part := l.curPart
	priorIdx, alreadyBound := part.byVar[variable]
	isOptionalIntroduced := alreadyBound && part.bindings[priorIdx].optionalGroup > 0
	// 5xg: an edge is grammatically never bare — it always sits inside
	// -[...]- between two node positions — so the parameter is a
	// compile-time constant false at this site.
	l.mergeBinding(variable, graph.Edge, occ, false)
	if isOptionalIntroduced && occ.group == 0 {
		// The variable was OPTIONAL-introduced and this occurrence is in a
		// required (non-OPTIONAL) clause — mark the binding as chain-witnessed.
		if idx, ok := part.byVar[variable]; ok {
			part.bindings[idx].referencedInRequiredChain = true
		}
	}
}

// edgeHopsFromRangeLiteral reads a variable-length relationship's hop range
// from the grammar's oC_RangeLiteral rule (Stage 8 spec §3.3). The rule shape
// is `'*' SP? (IntegerLiteral SP?)? ('..' SP? (IntegerLiteral SP?)?)?`, so the
// integer literals appear zero, one, or two times, and the '..' terminal (T__11)
// discriminates the fixed-count case (one integer, no '..') from the
// lower-bound-only case (one integer, '..' present but no upper). Walk the
// direct children and pair each integer with its position relative to the '..'.
//
// oC_IntegerLiteral is HexInteger (0x…), OctalInteger (0o…) or a DecimalInteger
// with no leading zero, which is exactly what strconv.ParseInt reads at base 0;
// Atoi read only the decimal form and refused a valid *0x2 (bd gqlc-jjot2.16).
// A literal past the platform int is ErrIntegerOverflow.
func edgeHopsFromRangeLiteral(rl gen.IOC_RangeLiteralContext) (query.EdgeHops, error) {
	var minPtr, maxPtr *int
	dotsSeen := false
	for i := 0; i < rl.GetChildCount(); i++ {
		child := rl.GetChild(i)
		if intLit, ok := child.(gen.IOC_IntegerLiteralContext); ok {
			v, err := hopBound(intLit)
			if err != nil {
				return query.EdgeHops{}, err
			}
			if !dotsSeen {
				minPtr = &v
				continue
			}
			maxPtr = &v
			continue
		}
		// The '..' terminal is CypherParserT__11; every other terminal is SP or '*'.
		if isDotDotToken(child) {
			dotsSeen = true
		}
	}
	// Fixed-count case: `*3` (one integer, no '..') → min = max.
	if !dotsSeen && minPtr != nil {
		v := *minPtr
		maxPtr = &v
	}
	return query.NewEdgeHops(minPtr, maxPtr)
}

// hopBound reads one hop-range bound at base 0, refusing a value past the
// platform int with ErrIntegerOverflow.
func hopBound(lit gen.IOC_IntegerLiteralContext) (int, error) {
	n, err := strconv.ParseInt(lit.GetText(), 0, strconv.IntSize)
	if errors.Is(err, strconv.ErrRange) {
		return 0, fmt.Errorf("%w: hop range bound %s", ErrIntegerOverflow, lit.GetText())
	}
	if err != nil {
		return 0, fmt.Errorf("query: invalid integer in hop range: %w", err)
	}
	return int(n), nil
}

// endpoint forms an edge endpoint from a node pattern: a VarEndpoint for a named
// node (its labels live on that node's binding, C4), an InlineEndpoint carrying
// the node's inline labels otherwise (empty labels for the () case).
func (l *listener) endpoint(n gen.IOC_NodePatternContext) query.Endpoint {
	if v := n.OC_Variable(); v != nil {
		e, err := query.NewVarEndpoint(variableName(v))
		if err != nil {
			l.fail(err)
			return nil
		}
		return e
	}
	return query.NewInlineEndpoint(nodeLabels(n.OC_NodeLabels()))
}

// recordEndpointRefs notes each named endpoint as a reference build() must
// resolve to a node binding, scoped to the current part.
func (l *listener) recordEndpointRefs(eps ...query.Endpoint) {
	for _, ep := range eps {
		if ve, ok := ep.(query.VarEndpoint); ok {
			l.appendRef(varRef{name: ve.Variable(), endpointRef: true})
		}
	}
}

// mergeOccurrence is one pattern occurrence of a variable as mergeBinding sees
// it: the labels it names and, for an edge, its endpoints, direction and hop
// range (a node occurrence leaves those zero), plus the OPTIONAL group of the
// clause the occurrence sits in.
type mergeOccurrence struct {
	labels     graph.LabelSet
	source     query.Endpoint
	target     query.Endpoint
	group      int
	undirected bool
	hops       *query.EdgeHops
}

// introduce is the binding a first occurrence of variable introduces.
func (occ mergeOccurrence) introduce(variable string, kind graph.EntityKind) *rawBinding {
	rb := &rawBinding{variable: variable, kind: kind, seen: map[string]bool{}, source: occ.source, target: occ.target, optionalGroup: occ.group, undirected: occ.undirected, hops: occ.hops}
	rb.mergeLabels(occ.labels)
	return rb
}

// mergeBinding records a binding for variable in the current part, deduping the
// part's named bindings by variable in first-appearance order and combining their
// labels (ordered, first appearance, C2). Dedup is per-part: a name re-MATCHed in
// a later part is a fresh binding there (spec §3). A variable seen as both a node
// and an edge within a part is a kind conflict (recorded for build()). For an
// edge's first occurrence the endpoints are set; later occurrences combine labels
// only.
//
// How labels combine depends on the kind, because the two entity kinds carry
// labels differently. A node holds any number of labels at once, so occurrences
// conjoin to the union: (n:Person) and (n:Employee) demand a node carrying both.
// A relationship holds exactly one type, so an occurrence's types are
// alternatives and occurrences conjoin to the intersection of those candidate
// sets; an empty intersection admits no relationship at all and is refused as
// ErrUnsatisfiableRelationshipType rather than widened into the union a single
// `[r:A|B]` occurrence would produce.
//
// group is honoured only on first introduction (ADR 0006; ay9): a
// binding's nullability and OPTIONAL-group membership are static facts about
// its *introducing* clause; a later non-OPTIONAL occurrence neither sets nor
// clears them — that demotion is the resolver's job (gqlc-lqm). Stage 8: hops
// carries the var-length hop range (nil for single-hop); it is honoured only
// on first introduction, matching the group/directed discipline.
func (l *listener) mergeBinding(variable string, kind graph.EntityKind, occ mergeOccurrence, bare bool) {
	if l.suppressed() {
		return
	}
	part := l.curPart
	idx, ok := part.byVar[variable]
	if !ok {
		part.byVar[variable] = len(part.bindings)
		part.bindings = append(part.bindings, occ.introduce(variable, kind))
		return
	}
	rb := part.bindings[idx]
	if rb.kind != kind {
		l.fail(fmt.Errorf("%w: %q", ErrVariableKindConflict, variable))
		return
	}
	if kind == graph.Edge {
		prior := rb.labels
		if !rb.intersectLabels(occ.labels) {
			l.fail(fmt.Errorf("%w: relationship variable %q is constrained to %s by an earlier occurrence and to %s here, and a relationship has exactly one type, so no relationship satisfies both",
				ErrUnsatisfiableRelationshipType, variable, strings.Join(prior, "|"), strings.Join(occ.labels, "|")))
			return
		}
	} else {
		rb.mergeLabels(occ.labels)
	}
	if occ.group == 0 && bare {
		// 5xg: the current occurrence is a required (non-OPTIONAL) bare
		// pattern re-reference of a binding that was previously introduced.
		// The flag is monotone (once set, stays true), so repeated bare
		// re-references are idempotent. The first-introduction arm above
		// never sets it — by definition, no re-reference has occurred yet.
		rb.referencedInRequiredBarePattern = true
	}
}

// mergeLabels adds labels not already present, preserving first-appearance order
// for deterministic golden output (C2).
func (rb *rawBinding) mergeLabels(labels graph.LabelSet) {
	if rb.seen == nil {
		rb.seen = map[string]bool{}
	}
	for _, label := range labels {
		if rb.seen[label] {
			continue
		}
		rb.seen[label] = true
		rb.labels = append(rb.labels, label)
	}
}

// intersectLabels narrows an edge binding's candidate relationship types by one
// further occurrence of the same variable, and reports whether any candidate
// survives. Survivors keep the accumulated set's first-appearance order (C2).
//
// An occurrence that names no type (-[r]-) is the identity element: it excludes
// nothing, so it must leave the set alone rather than empty it. That makes an
// empty label set unambiguous — it means no occurrence has constrained the
// binding yet, never that every candidate has been excluded, because the
// exclusion case returns false instead of storing the empty set.
//
// Narrowing deliberately does not rebuild rb.seen from the survivors, so seen
// is a superset of labels from here on. seen is mergeLabels' dedup index and
// nothing else reads it, and the only route back into mergeLabels for an edge
// binding is the len(rb.labels) == 0 arm below — which a narrowed binding can
// never take, because survivors are non-empty and rb.labels never shrinks to
// empty afterwards. A rebuild would be a correction no caller could observe.
func (rb *rawBinding) intersectLabels(labels graph.LabelSet) bool {
	if len(labels) == 0 {
		return true
	}
	if len(rb.labels) == 0 {
		rb.mergeLabels(labels)
		return true
	}
	admitted := make(map[string]bool, len(labels))
	for _, label := range labels {
		admitted[label] = true
	}
	survivors := make(graph.LabelSet, 0, len(rb.labels))
	for _, label := range rb.labels {
		if admitted[label] {
			survivors = append(survivors, label)
		}
	}
	if len(survivors) == 0 {
		return false
	}
	rb.labels = survivors
	return true
}

// nodeLabels reads a node's conjunctive labels in source order.
func nodeLabels(ls gen.IOC_NodeLabelsContext) graph.LabelSet {
	if ls == nil {
		return nil
	}
	var out graph.LabelSet
	for _, nl := range ls.AllOC_NodeLabel() {
		out = append(out, labelName(nl.OC_LabelName()))
	}
	return out
}

// relTypes reads a relationship's types (Stage 8): every named type joins the
// LabelSet in textual first-appearance order. An untyped relationship yields
// no labels; a single-type edge yields one label; a multi-type edge
// (`[r:A|B|C]`) yields the ordered set of every type it mentions.
func relTypes(rt gen.IOC_RelationshipTypesContext) graph.LabelSet {
	if rt == nil {
		return nil
	}
	names := rt.AllOC_RelTypeName()
	if len(names) == 0 {
		return nil
	}
	out := make(graph.LabelSet, 0, len(names))
	for _, n := range names {
		out = append(out, relTypeName(n))
	}
	return out
}
