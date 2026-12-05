package cypher

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/chibidi-io/gqlc/internal/grammar/cypher/gen"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/query"
)

// --- return items (Cluster E) ---

// collectProjection lowers a RETURN's projection body into result columns. The
// cosmetic parts (ORDER BY, SKIP/LIMIT) are accept-and-ignored, except that a
// parameter in any of them is rejected or bound to a clause slot: a dropped
// $param is a missing generated argument, i.e. a type-interface change (B1).
// DISTINCT (part-distinct-axis spec §4.1) is lifted onto the part's Distinct
// axis: the two grammar sites for DISTINCT (oC_ProjectionBody here vs.
// oC_FunctionInvocation on an aggregate) are read independently, so a
// projection-body DISTINCT sets the part axis without touching any aggregate,
// and an aggregate DISTINCT sets that aggregate's axis without touching the
// part. Each item is classified into a Projection variant: the bare-atom
// classifier (var/var.prop, scalar literal, function, aggregate, count(*))
// handles the shapes each carries as their dedicated variant; rich shapes
// (arithmetic, string/list/null predicates, list/map literals, list indexing/
// slicing, CASE, chained comparisons, parenthesised composites) fall through
// to the Stage-6 rich-expression classifier and produce an ExprProjection with
// a computed result type. The '*' alternative sets ReturnsAll.
func (l *listener) collectProjection(body gen.IOC_ProjectionBodyContext) {
	if body == nil {
		return
	}
	if body.DISTINCT() != nil {
		l.setDistinct()
	}
	items := body.OC_ProjectionItems()
	if items == nil || len(items.AllOC_ProjectionItem()) == 0 {
		// The '*' alternative carries no projection items: a wildcard over the
		// part's in-scope bindings (spec §3), recorded as ReturnsAll on the part.
		l.setReturnsAll()
		return
	}

	for _, item := range items.AllOC_ProjectionItem() {
		l.collectReturnItem(item)
		if l.err != nil {
			return
		}
	}
	l.mineOrderSkipLimit(body)
}

// mineOrderSkipLimit mines the parameters under a projection body's ORDER
// BY, SKIP and LIMIT sub-clauses.
func (l *listener) mineOrderSkipLimit(body gen.IOC_ProjectionBodyContext) {
	// ORDER BY is accept-and-ignored at the clause-structure level (its sort
	// keys do not enter the model — sort-key structure is below the
	// type-interface boundary, ADR 0003), but a parameter under a sort key
	// would be silently dropped if we did not record its use — a type-interface
	// change. Stage 9 registers every ORDER BY parameter as an
	// ExprUse{TypeUnknown, ExprInProjection} via the Stage-6 typer so no
	// parameter is silently dropped. savedRefs is snapshotted around the walk
	// so the sort key's touched bindings do not enter the part's ref list.
	if o := body.OC_Order(); o != nil {
		for _, item := range o.AllOC_SortItem() {
			l.mineSortItemParameters(item.OC_Expression())
			if l.err != nil {
				return
			}
		}
	}
	if s := body.OC_Skip(); s != nil {
		l.mineClauseSlotParameter(s.OC_Expression(), query.ClauseSlotSkip)
	}
	if lim := body.OC_Limit(); lim != nil {
		l.mineClauseSlotParameter(lim.OC_Expression(), query.ClauseSlotLimit)
	}
}

// collectUnwind lowers an UNWIND clause into the current part as an
// UnwindBinding (Stage 9 spec §1.3, §4.1). The AS variable enters the
// part's scope; the source expression is typed via the Stage-6 typer,
// and its element type (list<T>.Element(), else TypeUnknown) becomes
// the binding's ElementType. Every parameter under the source expression
// records an ExprUse{sourceType, ExprInProjection} so no parameter is
// silently dropped. The source expression's touched refs enter the
// part's refs list so build()'s referential-integrity sweep covers them.
// A same-name entity binding in the same part is a kind conflict
// (byVar collision).
func (l *listener) collectUnwind(c gen.IOC_UnwindContext) {
	if c == nil {
		return
	}
	variable := ""
	if v := c.OC_Variable(); v != nil {
		variable = variableName(v)
	}
	// Grammatical guarantee: an UNWIND without `AS name` never lexes, so
	// variable is always non-empty here. Guard defensively.
	if variable == "" {
		return
	}
	if l.unwindVariableClashes(variable) {
		l.fail(fmt.Errorf("%w: %q", ErrVariableKindConflict, variable))
		return
	}
	sourceType, refs, params := l.typeExpressionMining(c.OC_Expression())
	for _, ref := range refs {
		l.appendRef(varRef{name: ref.Variable})
	}
	l.addExprUses(params, sourceType, query.ExprInProjection)
	elemType := unwindElementType(sourceType)
	ub, err := query.NewUnwindBinding(variable, elemType)
	if err != nil {
		l.fail(err)
		return
	}
	l.appendUnwindBinding(ub)
}

// unwindVariableClashes is the three-way collision sweep (entity / path /
// unwind): the byVar map only covers entity bindings, so path and unwind
// names have to be checked against their own slices before an
// UnwindBinding is appended. Spec §4.3 amend: same-name path or same-name
// earlier UNWIND in the same part is a kind conflict, symmetric with the
// Stage 8 pathBindings-vs-byVar check in buildPart.
func (l *listener) unwindVariableClashes(variable string) bool {
	if _, clash := l.curPart.byVar[variable]; clash {
		return true
	}
	for _, pb := range l.curPart.pathBindings {
		if pb.Variable() == variable {
			return true
		}
	}
	for _, ub := range l.curPart.unwindBindings {
		if ub.Variable() == variable {
			return true
		}
	}
	return false
}

// unwindElementType extracts the element type from an UNWIND source
// expression's Stage-6 result type: a list<T> yields T; every other
// shape yields TypeUnknown. A wrong concrete element type would be
// strictly worse than an honest TypeUnknown the resolver can upgrade
// from the schema — the Stage-6 posture (spec §1.3, §8).
func unwindElementType(sourceType query.Type) query.Type {
	if list, ok := sourceType.(query.TypeList); ok {
		return list.Element()
	}
	return query.TypeUnknown{}
}

// mineSortItemParameters walks an ORDER BY sort key via the Stage-6
// rich-expression typer and records every parameter it touches as an
// ExprUse{TypeUnknown, ExprInProjection}. The enclosing type is
// TypeUnknown because the parameter's role is a sort-key contributor,
// not a computed value — recording the sort key's computed type would
// be incidental to the parameter's role; TypeUnknown is honest and
// the resolver upgrades from the schema (Stage 9 spec
// §4.2). savedRefs is snapshotted so the sort key's touched bindings
// stay out of the part's refs list.
func (l *listener) mineSortItemParameters(e gen.IOC_ExpressionContext) {
	if e == nil {
		return
	}
	savedRefs := l.curPart.refs
	_, _, params := l.typeExpressionMining(e)
	l.curPart.refs = savedRefs
	for _, p := range params {
		name := parameterName(p)
		if name == "" {
			continue
		}
		l.addParameterUse(name, p, query.NewExprUse(query.TypeUnknown{}, query.ExprInProjection))
	}
}

// collectReturnItem lowers one projection item by classifying its expression
// into a Projection variant: the bare-atom classifier handles var/var.prop,
// scalar literal, function call, aggregate, and count(*); anything else
// (arithmetic, comparisons, string predicates, IS NULL, list/map literals,
// CASE, list indexing/slicing, chained comparisons, parenthesised composites)
// falls through to the Stage-6 rich-expression classifier, which types the
// sub-tree and mines its refs. The column name is the explicit AS alias if
// present, else the verbatim source text of the expression (E1) — except for an
// un-aliased bare variable, where the name is the variable's DECODED name.
//
// That exception is not cosmetic: ReturnItem.Name is read twice, as the output
// column name and (via exportedNames / exportedTypes) as the name a WITH exports
// into the next part's scope. Those two roles agree for every undecoded
// spelling and come apart for a delimited one, so leaving the verbatim text here
// would have a WITH export the delimited spelling while every reference to it
// decodes — and a query that delimits one variable in all three of MATCH, WITH
// and RETURN, which parses today, would fail as an unbound variable. The scope
// name has to be the name, so the column name follows it. The unwrapping is
// deliberately not recursive: RETURN (n) keeps the column name "(n)" because its
// atom is a parenthesised expression and not a variable (bd gqlc-y25yo).
//
// Stage 11
// (§1.4, gqlc-3r0 fold): a pattern predicate at projection position is a
// bucket-1 parse-shape rejection — Pattern1 [22]/[23] cite
// SyntaxError:UnexpectedSyntax, which the parser owns. The
// isPatternPredicateAtom check fires before the bare-atom classifier so
// the rejection reaches ErrPatternInProjection rather than a silent
// ExprProjection{TypeBool}.
func (l *listener) collectReturnItem(item gen.IOC_ProjectionItemContext) {
	e := item.OC_Expression()
	if isPatternPredicateAtom(e) {
		l.fail(fmt.Errorf("%w: %s", ErrPatternInProjection, originalText(e)))
		return
	}
	value, ok := l.classifyProjection(e)
	if !ok {
		value = l.classifyRichExpression(e)
	}

	name := originalText(e)
	if v, isVar := bareProjectedVariable(e); isVar {
		name = v
	}
	if alias := item.OC_Variable(); alias != nil {
		name = variableName(alias)
	}

	l.appendReturnItem(query.ReturnItem{Name: name, Value: value})
}

// classifyProjection maps a RETURN-item expression to a bare-atom Projection
// variant — the shapes that have a dedicated Projection: var/var.prop
// (RefProjection), scalar literal (LiteralProjection), function invocation
// (FuncProjection or AggregateProjection), and count(*) (the degenerate
// AggregateProjection). ok is false for every richer shape (arithmetic, list/
// map literals, IS NULL, list indexing, CASE, comprehensions, parenthesised
// expressions, chained comparisons, a $param, a label predicate); the caller
// falls through to classifyRichExpression, which produces an ExprProjection
// with the whole sub-tree's computed result type. Every accepted variant
// appends a varRef for the bindings it references so build()'s referential-
// integrity sweep covers them.
func (l *listener) classifyProjection(e gen.IOC_ExpressionContext) (query.Projection, bool) {
	nae := nonArithmeticAtom(e)
	if nae == nil {
		return nil, false
	}
	atom := nae.OC_Atom()
	if atom == nil {
		return nil, false
	}
	if atom.OC_Variable() != nil {
		ref, ok := refFromNonArithmetic(nae)
		if !ok {
			return nil, false
		}
		l.appendRef(varRef{name: ref.Variable})
		return query.NewRefProjection(ref, l.refType(ref)), true
	}
	return l.classifyAtomProjection(atom, len(nae.AllOC_PropertyLookup()))
}

// classifyAtomProjection classifies the non-variable bare atoms (count(*),
// scalar literal, function invocation); lookups is the number of property
// lookups chained onto the atom, and any lookup makes each of them residual.
func (l *listener) classifyAtomProjection(atom gen.IOC_AtomContext, lookups int) (query.Projection, bool) {
	switch {
	case atom.COUNT() != nil:
		// The count-star atom count(*): the degenerate aggregate, AggCount with no
		// referenced binding. A property lookup on it (count(*).x) is residual.
		// Stage 10: count(*) types as TypeInt unconditionally — openCypher's count
		// returns an integer by specification, so the schema-agnostic parser can
		// commit here without ever being wrong (spec §1.2).
		if lookups > 0 {
			return nil, false
		}
		return query.NewAggregateProjection(query.AggCount, nil, false, aggregateResultType(query.AggCount, nil)), true

	case atom.OC_Literal() != nil:
		if lookups > 0 || !isScalarLiteral(atom.OC_Literal()) {
			return nil, false
		}
		return query.NewLiteralProjection(literalType(atom.OC_Literal())), true

	case atom.OC_FunctionInvocation() != nil:
		if lookups > 0 {
			return nil, false
		}
		return l.classifyFunction(atom.OC_FunctionInvocation())

	default:
		return nil, false
	}
}

// refType computes the Stage-6 result type of a RefProjection: TypeNode /
// TypeEdge when the ref names a whole entity binding in the current part,
// TypeList(TypeEdge) for a variable-length edge binding (Stage 8; the
// projected value is a list of edges rather than a single edge), TypePath
// when the ref names a path binding (Stage 8), the recorded element type
// when the ref names an UnwindBinding (Stage 9; the projected value is
// one element of the source list), TypeUnknown for a property lookup
// (property typing is a schema concern per ADR 0003), and the imported
// alias's type when the name comes from a prior part's WITH. The lookup
// is per-part: the current part's own entity bindings first, then path
// bindings, then unwind bindings, then the imported map WITH exported
// into this part.
func (l *listener) refType(r query.Ref) query.Type {
	if r.Property != "" {
		return query.TypeUnknown{}
	}
	if idx, ok := l.curPart.byVar[r.Variable]; ok {
		if t, ok := entityBindingType(l.curPart.bindings[idx]); ok {
			return t
		}
	}
	if t, ok := l.curPart.scopedVariableType(r.Variable); ok {
		return t
	}
	if t, ok := l.curPart.imported[r.Variable]; ok {
		return t
	}
	return query.TypeUnknown{}
}

// entityBindingType is the Stage-6 type a whole entity binding projects
// as: TypeNode for a node, TypeEdge for an edge, list<edge> for a
// variable-length edge (Stage 8). ok is false for any other kind.
func entityBindingType(rb *rawBinding) (query.Type, bool) {
	switch rb.kind {
	case graph.Node:
		return query.TypeNode{}, true
	case graph.Edge:
		if rb.hops != nil {
			return query.NewTypeList(query.TypeEdge{}), true
		}
		return query.TypeEdge{}, true
	}
	return nil, false
}

// scopedVariableType looks variable up among the part's path, unwind and
// CALL YIELD bindings, in that order.
func (p *rawPart) scopedVariableType(variable string) (query.Type, bool) {
	for _, pb := range p.pathBindings {
		if pb.Variable() == variable {
			return query.TypePath{}, true
		}
	}
	for _, ub := range p.unwindBindings {
		if ub.Variable() == variable {
			return ub.ElementType(), true
		}
	}
	// Stage 14: a bare RETURN on a CALL YIELD variable types as the
	// CallBinding's ResultType — mirrors UnwindBinding's ElementType
	// participation above. A property lookup on the CallBinding falls
	// through to TypeUnknown at the top of refType.
	for _, cb := range p.callBindings {
		if cb.Variable() == variable {
			return cb.ResultType(), true
		}
	}
	return nil, false
}

// classifyFunction maps a function invocation to a FuncProjection or, when its
// name matches the closed aggregate set (case-insensitively, §4), an
// AggregateProjection. Either way it mines the call's referenced bindings; any
// argument that is not a bare var/var.prop or scalar literal makes it residual
// (no expression tree, no nested aggregates, spec §4/§9). Stage 10: aggregate
// results carry the per-aggregate Stage-10 result type computed from the
// single expression argument's Stage-6 result type via aggregateResultType,
// and the DISTINCT keyword (fi.DISTINCT() non-nil) enters the model as the
// aggregate's Distinct axis. Stage 7 widens a plain FuncProjection's result
// type when the call's full name matches the seven-name temporal constructor
// set (spec §4). Every other function call keeps TypeUnknown — function
// identity is below the type-interface boundary (ADR 0005).
func (l *listener) classifyFunction(fi gen.IOC_FunctionInvocationContext) (query.Projection, bool) {
	// aggregate-kind-rich-exprs spec §4.1: the aggregate-name check runs
	// BEFORE functionArgRefs so an aggregate call with a rich argument
	// (sum(x+1), count(n.age+1), collect(a OR b), min([1,2,3]),
	// sum(range(1,3)), count(count(*))) lowers as an AggregateProjection
	// with refs mined through the Stage-6 walker, instead of type-erasing
	// through classifyRichExpression's ExprProjection fallback. Non-
	// aggregate function calls keep the strict functionArgRefs path
	// (§1.11: FuncProjection identity is below the type-interface
	// boundary — widening it to carry rich arguments is out of scope).
	if name, ok := functionName(fi); ok {
		if fn, ok := aggregateFunc(name); ok {
			return l.classifyAggregateCall(fi, fn), true
		}
	}
	refs, ok := functionArgRefs(fi)
	if !ok {
		return nil, false
	}
	for _, ref := range refs {
		l.appendRef(varRef{name: ref.Variable})
	}
	resultType := query.Type(query.TypeUnknown{})
	if t, ok := temporalConstructorType(fullFunctionName(fi)); ok {
		resultType = t
	} else if name, ok := functionName(fi); ok {
		// gqlc-v5t: builtin-widen after the temporal check; functionName
		// returns ok=false for a namespaced call so a shadowing
		// `foo.elementId` cannot match. Arg types come from the grammatical
		// arg list, not the refs slice (which drops scalar-literal args) so
		// a mismatched arity like `elementId('lit', n)` cannot promote.
		if t, ok := builtinScalarFuncType(name, l.builtinArgTypes(fi)); ok {
			resultType = t
		}
	}
	return query.NewFuncProjection(refs, resultType), true
}

// builtinArgTypes returns the parser's per-part type for each grammatical
// argument of a function invocation, preserving order. Only bare-variable
// atoms contribute via l.refType; every other atom shape stays TypeUnknown
// so builtinScalarFuncType's arg-kind guard cannot accept a mismatched
// shape by accident.
func (l *listener) builtinArgTypes(fi gen.IOC_FunctionInvocationContext) []query.Type {
	args := fi.AllOC_Expression()
	out := make([]query.Type, len(args))
	for i, arg := range args {
		nae := nonArithmeticAtom(arg)
		if nae == nil {
			out[i] = query.TypeUnknown{}
			continue
		}
		ref, ok := refFromNonArithmetic(nae)
		if !ok {
			out[i] = query.TypeUnknown{}
			continue
		}
		out[i] = l.refType(ref)
	}
	return out
}

// classifyAggregateCall lowers an aggregate function invocation, whether its
// arguments are bare (var/var.prop/scalar-literal) or rich (arithmetic,
// nested calls, list/map literals, parameters, CASE, comprehensions,
// count(*)). Refs are mined via typeExpressionMining — the same Stage-6
// walker classifyRichExpression uses — so a bare argument mines the same
// Ref{Variable, Property} the old functionArgRefs path produced (spec §1.4,
// bit-identity traced between func refFromNonArithmetic in shape.go and the
// pair of func (l *listener) typeAtom's `case a.OC_Variable() != nil` arm plus
// func (l *listener) typeNonArithmetic's single-lookup property upgrade in
// typing.go), while a rich argument mines every var/var.prop atom in
// depth-first, left-to-right traversal order with duplicates preserved.
// Parameters encountered under the argument sub-tree are registered as
// ExprUse{aggregateResultType(fn, operand), ExprInProjection} — Stage 6 §4
// "no parameter is silently dropped" preserved verbatim, with the aggregate
// call's own result type as the enclosingType (the analogue of
// classifyRichExpression's whole-expression type; critical for count($p)
// where operand=TypeUnknown but the aggregate result is TypeInt).
func (l *listener) classifyAggregateCall(fi gen.IOC_FunctionInvocationContext, fn query.AggregateFunc) query.Projection {
	var operand query.Type
	var refs []query.Ref
	var params []antlr.Tree
	args := fi.AllOC_Expression()
	for i, arg := range args {
		t, more, moreParams := l.typeExpressionMining(arg)
		if i == 0 {
			operand = t
		}
		refs = append(refs, more...)
		params = append(params, moreParams...)
	}
	resultType := aggregateResultType(fn, operand)
	l.addExprUses(params, resultType, query.ExprInProjection)
	distinct := fi.DISTINCT() != nil
	return query.NewAggregateProjectionWithAxes(fn, refs, distinct, resultType, aggregateLeavesAreRefs(fn, args))
}

// aggregateArity is the number of arguments each aggregate takes. openCypher
// fixes it per function; count(*) is a separate grammar alternative, not a
// zero-argument count.
func aggregateArity(fn query.AggregateFunc) int {
	if fn == query.AggPercentile {
		return 2
	}
	return 1
}

// refuseCallArity fails the parse when any unnamespaced function call in the
// tree is applied to the wrong number of arguments or nests an aggregate: an
// aggregate whose argument count differs from its arity (ErrAggregateArity), an
// aggregate inside another aggregate's arguments (ErrNestedAggregate), or a
// built-in scalar function outside its arity range (ErrFunctionArity). The
// grammar admits any count, including none, and the aggregate classifier and
// typer read their operand from the first argument. bd gqlc-jjot2.12 extended
// the refusal from too few aggregate arguments to the exact count.
//
// It is a pre-walk sweep, like refuseEmptyIdentifiers, so one check covers
// every position a call reaches — RETURN, WITH, ORDER BY, a rich expression,
// an EXISTS subquery — instead of one check per read site, and so EXISTS
// suppression inside the collection walk cannot drop it.
func (l *listener) refuseCallArity(t antlr.Tree) {
	if t == nil || l.err != nil {
		return
	}
	if fi, ok := t.(gen.IOC_FunctionInvocationContext); ok {
		if name, ok := functionName(fi); ok {
			if fn, ok := aggregateFunc(name); ok {
				want, got := aggregateArity(fn), len(fi.AllOC_Expression())
				if got != want {
					l.fail(fmt.Errorf("%w: %s expects %d argument(s), got %d", ErrAggregateArity, name, want, got))
					return
				}
				l.refuseNestedAggregate(name, fi)
			} else {
				l.refuseScalarArity(name, fi)
			}
		}
	}
	// No stop at a match, unlike findNodesOfType: calls nest (toString(sum())).
	// A failure above ends the descent at the next call's l.err check.
	for i := 0; i < t.GetChildCount(); i++ {
		l.refuseCallArity(t.GetChild(i))
	}
}

// refuseNestedAggregate fails the parse when an aggregate call's arguments
// contain another aggregate: a call by name, or the count(*) atom. openCypher
// refuses count(count(n)) as SyntaxError: NestedAggregation. An EXISTS
// subquery is a query of its own, so an aggregate inside one is not nested in
// the enclosing call and the search does not enter it.
func (l *listener) refuseNestedAggregate(outer string, fi gen.IOC_FunctionInvocationContext) {
	for _, arg := range fi.AllOC_Expression() {
		if inner := findAggregate(arg); inner != "" {
			l.fail(fmt.Errorf("%w: %s inside %s", ErrNestedAggregate, inner, outer))
			return
		}
	}
}

// findAggregate returns the name of the first aggregate call in t, count(*)
// included, or "" when there is none. It does not enter an EXISTS subquery.
func findAggregate(t antlr.Tree) string {
	switch n := t.(type) {
	case gen.IOC_ExistentialSubqueryContext:
		return ""
	case gen.IOC_FunctionInvocationContext:
		if name, ok := functionName(n); ok {
			if _, ok := aggregateFunc(name); ok {
				return name
			}
		}
	case gen.IOC_AtomContext:
		if n.COUNT() != nil {
			return "count(*)"
		}
	}
	for i := 0; i < t.GetChildCount(); i++ {
		if name := findAggregate(t.GetChild(i)); name != "" {
			return name
		}
	}
	return ""
}

// scalarArity is the argument count range of each built-in scalar function
// refuseScalarArity checks, keyed by lowercased name; max < 0 means no upper
// bound. It is the openCypher 9 function set plus the Neo4j 5 built-ins that
// carry no namespace, and where the two disagree the range admits both — a
// name absent here is not refused at any count, so the table can only
// under-refuse. The temporal constructors take an optional argument
// (date() is today).
var scalarArity = map[string]struct{ min, max int }{
	// Scalar.
	"coalesce": {1, -1}, "elementid": {1, 1}, "endnode": {1, 1}, "head": {1, 1},
	"id": {1, 1}, "last": {1, 1}, "length": {1, 1}, "nullif": {2, 2},
	"properties": {1, 1}, "randomuuid": {0, 0}, "size": {1, 1}, "startnode": {1, 1},
	"timestamp": {0, 0}, "type": {1, 1}, "valuetype": {1, 1},
	"char_length": {1, 1}, "character_length": {1, 1},
	"toboolean": {1, 1}, "tobooleanornull": {1, 1}, "tofloat": {1, 1},
	"tofloatornull": {1, 1}, "tointeger": {1, 1}, "tointegerornull": {1, 1},
	// List.
	"keys": {1, 1}, "labels": {1, 1}, "nodes": {1, 1}, "range": {2, 3},
	"relationships": {1, 1}, "reverse": {1, 1}, "tail": {1, 1},
	"tobooleanlist": {1, 1}, "tofloatlist": {1, 1}, "tointegerlist": {1, 1},
	"tostringlist": {1, 1}, "isempty": {1, 1},
	// Mathematical.
	"abs": {1, 1}, "ceil": {1, 1}, "floor": {1, 1}, "isnan": {1, 1}, "rand": {0, 0},
	"round": {1, 3}, "sign": {1, 1}, "e": {0, 0}, "exp": {1, 1}, "log": {1, 1},
	"log10": {1, 1}, "sqrt": {1, 1}, "acos": {1, 1}, "asin": {1, 1}, "atan": {1, 1},
	"atan2": {2, 2}, "cos": {1, 1}, "cosh": {1, 1}, "cot": {1, 1}, "coth": {1, 1},
	"degrees": {1, 1}, "haversin": {1, 1}, "pi": {0, 0}, "radians": {1, 1},
	"sin": {1, 1}, "sinh": {1, 1}, "tan": {1, 1}, "tanh": {1, 1},
	// String.
	"btrim": {1, 2}, "left": {2, 2}, "lower": {1, 1}, "ltrim": {1, 2},
	"normalize": {1, 2}, "replace": {3, 3}, "right": {2, 2}, "rtrim": {1, 2}, //nolint:misspell // a Cypher built-in's name, spelt as the server spells it
	"split": {2, 2}, "substring": {2, 3}, "tolower": {1, 1}, "tostring": {1, 1},
	"tostringornull": {1, 1}, "toupper": {1, 1}, "trim": {1, 2}, "upper": {1, 1},
	// Spatial and temporal.
	"point": {1, 1}, "date": {0, 1}, "datetime": {0, 1}, "localdatetime": {0, 1},
	"localtime": {0, 1}, "time": {0, 1}, "duration": {1, 1},
}

// refuseScalarArity fails the parse when a built-in scalar function in
// scalarArity is applied outside its arity range (ErrFunctionArity). openCypher
// reports it as SyntaxError: InvalidNumberOfArguments, the class
// ErrAggregateArity answers for aggregates.
func (l *listener) refuseScalarArity(name string, fi gen.IOC_FunctionInvocationContext) {
	r, ok := scalarArity[name]
	got := len(fi.AllOC_Expression())
	if !ok || (got >= r.min && (r.max < 0 || got <= r.max)) {
		return
	}
	want := fmt.Sprint(r.min)
	switch {
	case r.max < 0:
		want = "at least " + want
	case r.max != r.min:
		want = fmt.Sprintf("%d to %d", r.min, r.max)
	}
	l.fail(fmt.Errorf("%w: %s expects %s argument(s), got %d", ErrFunctionArity, name, want, got))
}

// aggregateLeavesAreRefs decides whether an aggregate call mints the
// ref-valued-leaf certificate.
//
// collect, min and max mint the ref-valued-leaf certificate, and they mint
// it under different depth conditions because they put refs at the leaf for
// different reasons (spec ruling-p9qgu §3.1).
//
// collect(T) = list<T> puts the operand's values at the result type's
// unknown leaf verbatim, which is what the certificate asserts. ANY depth
// qualifies: collect(p.id) and collect([p.id, p.age]) both put refs at the
// leaf.
//
// min/max SELECT rather than fold — the result is one of the operand's own
// values, unchanged — so a bare `var`/`var.prop` operand makes the result
// exactly as representable as the property is. Depth 0 EXACTLY, and that is
// deliberate: min([p.id, p.age]) orders LISTS, and whether a list ordering
// is well-defined enough to type its result is a question the ruling does
// not open. Depth 0 is what keeps it closed by construction.
//
// sum folds outside the operand's declared width and is declined
// PERMANENTLY, not deferred (ruling §3.2): committing the operand's width
// fails ADR 0037 reads on data the schema permits, and committing a wider
// one is a claim about the driver's accumulator that the schema cannot
// make. avg/stDev/percentile* are engine-dependent by function identity,
// before any operand is looked at. For all of them an unknown means
// something no schema lookup is entitled to overwrite (spec
// model-change-f45qn §1 answer 3).
//
// DISTINCT is orthogonal and does not block minting.
func aggregateLeavesAreRefs(fn query.AggregateFunc, args []gen.IOC_ExpressionContext) bool {
	switch {
	case fn == query.AggCollect && len(args) == 1:
		_, leavesAreRefs := refValuedShape(args[0])
		return leavesAreRefs
	case (fn == query.AggMin || fn == query.AggMax) && len(args) == 1:
		d, ok := refValuedShape(args[0])
		return ok && d == 0
	}
	return false
}

// mineClauseSlotParameter mines a bare $p atom from a SKIP or LIMIT expression,
// recording it as a ClauseSlotUse on the named parameter. Any non-bare $p in
// the expression (e.g. SKIP $p + 1, LIMIT f($p)) is unsupported and surfaces
// as ErrUnsupportedParameter, mirroring rejectClauseParameter's discipline for
// non-bare cases on the remaining accept-and-ignored clause (ORDER BY). The
// approved-tree guard makes the call idempotent: nested EXISTS sweeps that
// revisit the same OC_Skip/OC_Limit node do not double-record; the outer-scope
// path fires exactly once per node and hits the fast path.
func (l *listener) mineClauseSlotParameter(e gen.IOC_ExpressionContext, slot query.ClauseSlot) {
	if e == nil {
		return
	}
	if name, node, ok := parameterFromExpr(e); ok {
		if l.approved[node] {
			return
		}
		l.addParameterUse(name, node, query.NewClauseSlotUse(slot))
		return
	}
	if len(findParameters(e)) > 0 {
		l.fail(fmt.Errorf("%w: %s $param", ErrUnsupportedParameter, slot.ClauseName()))
	}
}

// --- parameters (Cluster D) ---

// mineWhere mines parameter uses from a WHERE predicate. Two layers: (i) the
// comparison-pair miner records a PropertyUse on every var.prop-vs-$p pair
// it recognises (D1a — the honest, resolvable case); (ii) any residual $p the
// pair miner did not approve is recorded as an ExprUse{ enclosingType,
// ExprInPredicate } via the rich-expression typer (Stage 6 §4). The
// enclosingType is the WHERE predicate's result type — TypeBool for a normal
// predicate, TypeUnknown for a shape the typer cannot commit to.
//
// Only parameter mining runs here; the WHERE's refs are NOT recorded on the
// current part (predicate structure is intentionally not modelled — B1,
// ADR 0003). The rich-typer sweep would otherwise append every variable in
// the predicate as a curPart ref and force it into scope, breaking WHERE
// occurrences of names bound by an intermediate WITH's aggregation alias.
// The listener's refs slice is snapshotted around the mining call so any
// varRefs the typer appended for its own recursion are discarded.
func (l *listener) mineWhere(w gen.IOC_WhereContext) {
	if w == nil {
		return
	}
	l.mineComparisons(w.OC_Expression())
	e := w.OC_Expression()
	savedRefs := l.curPart.refs
	t, _, params := l.typeExpressionMining(e)
	l.curPart.refs = savedRefs
	for _, p := range params {
		name := parameterName(p)
		if name == "" {
			continue
		}
		l.addParameterUse(name, p, query.NewExprUse(t, query.ExprInPredicate))
	}
}

// mineComparisons walks the predicate's comparison expressions, recording a
// parameter use when a comparison or string predicate pairs a single-level
// var.prop with a $param (D1a). It does not interpret predicate structure beyond
// finding these pairs; everything else is left for the approval sweep.
//
// Stage 11 §1.2 / §1.5: the walk stops at an EXISTS { ... } or list-quantifier
// (ALL / ANY / NONE / SINGLE) subtree boundary. Comparisons inside a predicate
// subquery / a quantifier filter body live in a nested scope — an inner
// var.prop = $p pair inside them would (a) mint the wrong Use variant on the
// outer parameter (a PropertyUse against an inner var, silently dropping the
// spec §1.5 ExprUse{TypeBool, ExprInPredicate}), and (b) leak the inner
// variable into curPart.refs via pairAddSub, breaking legal queries with
// ErrUnboundVariable at build's referential-integrity sweep. Parameters inside
// these subtrees are mined by their own hooks: EnterOC_ExistentialSubquery for
// EXISTS { ... }, typeQuantifier for the four quantifiers.
func (l *listener) mineComparisons(e antlr.Tree) {
	if e == nil {
		return
	}
	switch e.(type) {
	case gen.IOC_ExistentialSubqueryContext, gen.IOC_QuantifierContext:
		return
	}
	if cmp, ok := e.(gen.IOC_ComparisonExpressionContext); ok {
		l.mineComparison(cmp)
	}
	for i := 0; i < e.GetChildCount(); i++ {
		l.mineComparisons(e.GetChild(i))
	}
}

// mineComparison records uses for one comparison expression: each partial
// comparison ('=' '<>' '<' '<=' '>' '>=') pairs the running left operand with its
// right operand, and a string predicate (STARTS WITH / ENDS WITH / CONTAINS)
// pairs its base with its argument. A pair of (var.prop, $param) in either order
// yields Use=Ref{var, prop}.
func (l *listener) mineComparison(c gen.IOC_ComparisonExpressionContext) {
	left := c.OC_StringListNullPredicateExpression()
	l.mineStringPredicate(left)
	for _, partial := range c.AllOC_PartialComparisonExpression() {
		right := partial.OC_StringListNullPredicateExpression()
		l.pairOperands(left, right)
		l.mineStringPredicate(right)
		left = right
	}
}

// mineStringPredicate records a use for a STARTS WITH / ENDS WITH / CONTAINS
// predicate, pairing its base operand with the predicate argument.
func (l *listener) mineStringPredicate(p gen.IOC_StringListNullPredicateExpressionContext) {
	if p == nil {
		return
	}
	for _, sp := range p.AllOC_StringPredicateExpression() {
		l.pairAddSub(p.OC_AddOrSubtractExpression(), sp.OC_AddOrSubtractExpression())
	}
}

// pairOperands records a use if one of the two comparison operands is a
// single-level var.prop and the other is a $param.
func (l *listener) pairOperands(a, b gen.IOC_StringListNullPredicateExpressionContext) {
	l.pairAddSub(stringListNullBase(a), stringListNullBase(b))
}

// pairAddSub records a use if one operand is a single-level var.prop on a bound
// variable and the other is a parameter $name: it adds a PropertyUse{Ref{var,
// prop}} to that parameter's uses and approves the parameter node.
func (l *listener) pairAddSub(a, b gen.IOC_AddOrSubtractExpressionContext) {
	if a == nil || b == nil {
		return
	}
	if ref, ok := propertyRefFromAddSub(a); ok {
		if param, node, ok := parameterFromAddSub(b); ok {
			l.addParameterUse(param, node, query.NewPropertyUse(query.Ref{Variable: ref.Variable, Property: ref.Property}))
			l.appendRef(varRef{name: ref.Variable})
		}
		return
	}
	if ref, ok := propertyRefFromAddSub(b); ok {
		if param, node, ok := parameterFromAddSub(a); ok {
			l.addParameterUse(param, node, query.NewPropertyUse(query.Ref{Variable: ref.Variable, Property: ref.Property}))
			l.appendRef(varRef{name: ref.Variable})
		}
	}
}

// mineInlineMap mines parameter uses from an inline property map on a pattern
// element bound to variable (D1b): each key whose value is a $param yields a
// PropertyUse{Ref{variable, key}}. A parameter standing for the whole map
// ((a {$p})) is unsupported, as is a $param in the map of an anonymous element
// (no variable to bind the property to) — both surface as ErrUnsupportedParameter.
// mineInlineMap records refs and parameter uses that an inline property map
// carries. The fast path (Stage 12) handles bare-$param values — each records
// a PropertyUse{Ref{variable, key}} and does not push a ref to curPart.refs
// (a parameter is not a binding). The widening (Stage 13 §4.3): every other
// value shape (bare variable, var.prop, rich expression) routes through the
// Stage-6 rich typer so its var/var.prop atoms flow onto curPart.refs via
// typeAtom, and any nested parameters record PropertyUse{Ref{variable, key}}
// — the same shape the fast path uses, because the inline-map key gives the
// parser a concrete property target the SET-value case does not have.
//
// Motivated by MERGE (Merge1[11]: `MERGE (city:City {name: person.bornIn})`
// — without the widening, `person` is silently absent from curPart.refs and
// buildPart's referential-integrity sweep does not press). Applies uniformly
// to MATCH / CREATE / MERGE because the same mining function services all
// three, so the widening is consistent-recording, not a MERGE-specific
// carve-out. Also converts `CREATE (a {name: b.c})` (b unbound) from a
// silent parse to an ErrUnboundVariable rejection at the buildPart sweep.
func (l *listener) mineInlineMap(variable string, p gen.IOC_PropertiesContext) {
	if p == nil {
		return
	}
	if p.OC_Parameter() != nil {
		l.fail(fmt.Errorf("%w: parameter as a whole property map", ErrUnsupportedParameter))
		return
	}
	m := p.OC_MapLiteral()
	if m == nil {
		return
	}
	keys := m.AllOC_PropertyKeyName()
	exprs := m.AllOC_Expression()
	for i := range keys {
		if !l.mineInlineMapEntry(variable, keys[i], exprs[i]) {
			return
		}
	}
	// Any parameter under this map that was not a direct key value (e.g. nested in
	// a list) is unsupported.
	l.requireAllParametersApproved(m)
}

// mineInlineMapEntry mines one key: value pair of an inline property map and
// reports false once a parameter has no variable to bind to, at which point
// the map's remaining entries are not mined.
func (l *listener) mineInlineMapEntry(variable string, key gen.IOC_PropertyKeyNameContext, value gen.IOC_ExpressionContext) bool {
	// Fast path: value is a bare $param → PropertyUse{Ref{var, key}}.
	if param, node, ok := parameterFromExpr(value); ok {
		if variable == "" {
			l.fail(fmt.Errorf("%w: %s in an anonymous pattern element", ErrUnsupportedParameter, param))
			return false
		}
		l.addParameterUse(param, node, query.NewPropertyUse(query.Ref{Variable: variable, Property: propertyKeyName(key)}))
		return true
	}
	// Widening (§4.3): route the value expression through the rich typer so
	// var / var.prop atoms flow onto curPart.refs, and any nested parameters
	// record PropertyUse{Ref{var, key}} — the same shape the fast path uses.
	_, _, params := l.typeExpressionMining(value)
	for _, node := range params {
		name := parameterName(node)
		if name == "" {
			continue
		}
		if variable == "" {
			l.fail(fmt.Errorf("%w: %s in an anonymous pattern element", ErrUnsupportedParameter, name))
			return false
		}
		l.addParameterUse(name, node, query.NewPropertyUse(query.Ref{Variable: variable, Property: propertyKeyName(key)}))
	}
	return true
}

// requireAllParametersApproved fails if any parameter under e was not mined into
// a property Use: a parameter that is not bindable to a single-level property is
// unsupported (D1).
func (l *listener) requireAllParametersApproved(e antlr.Tree) {
	for _, node := range findParameters(e) {
		if !l.approved[node] {
			l.fail(fmt.Errorf("%w: %s", ErrUnsupportedParameter, parameterName(node)))
			return
		}
	}
}

// addParameterUse appends a Use to the named parameter — creating it in
// first-appearance order on first sight — and marks the parameter node
// approved. The single chokepoint for parameter dedup-by-Name across both
// Use variants: every caller (a property predicate, an inline property map,
// a SKIP/LIMIT clause slot) flows through here so the dedup-and-order
// discipline lives in exactly one place. Stamps the branch-relative Part
// index (fvo per ADR 0008 amendment 2026-07-06) and the query-level branch
// index (gqlc-qcc per ADR 0008 amendment 2026-07-12) via attributeUse at
// emission time.
func (l *listener) addParameterUse(name string, node antlr.Tree, use query.Use) {
	if l.suppressed() {
		return
	}
	idx, ok := l.byParam[name]
	if !ok {
		idx = len(l.params)
		l.byParam[name] = idx
		l.params = append(l.params, &query.Parameter{Name: name})
	}
	l.params[idx].Uses = append(l.params[idx].Uses, attributeUse(use, l.currentPartIndex(), l.currentBranchIndex()))
	l.approved[node] = true
}

// addExprUses records an ExprUse{enclosing, position} on every named
// parameter the rich typer mined, in mined order.
func (l *listener) addExprUses(params []antlr.Tree, enclosing query.Type, position query.ExprPosition) {
	for _, p := range params {
		name := parameterName(p)
		if name == "" {
			continue
		}
		l.addParameterUse(name, p, query.NewExprUse(enclosing, position))
	}
}

// currentPartIndex returns the branch-relative index of the Part collection
// handlers currently write into — len(curBranch.parts)-1 by construction of
// the priming discipline at listener.go:EnterOC_SingleQuery and
// EnterOC_StandaloneCall (fvo per ADR 0008 amendment 2026-07-06). Every
// addParameterUse call site runs under a non-nil curBranch and non-nil
// curPart, so the subtraction is well-defined.
func (l *listener) currentPartIndex() int {
	return len(l.curBranch.parts) - 1
}

// currentBranchIndex returns the query-level index of the branch collection
// handlers currently write into — len(branches)-1, well-defined under the
// same priming discipline as currentPartIndex: curBranch is always the last
// element of l.branches (EnterOC_SingleQuery and EnterOC_StandaloneCall
// append-then-point, and EXISTS suppression appends no phantom branch).
func (l *listener) currentBranchIndex() int {
	return len(l.branches) - 1
}

// attributeUse returns the Use with its (branch, part) attribution coordinate
// populated. Sum-preserving: the returned Use has the same variant as u. Used
// by addParameterUse to stamp both indices onto every Use at emission time.
//
// The default arm panics rather than returning u. query.Use's unexported marker
// seals DECLARATION of the sum, not INHABITATION of it: `*query.PropertyUse`
// and `struct{ query.Use }` satisfy the interface from any package in the
// module and match none of the arms above, so control reaches the default
// (bd gqlc-vt45, from PR #916; TestQuerySumsAreNotClosed measures the same
// claim in internal/query). Returning u there is the one answer that is
// silently WRONG — the Use keeps whatever coordinate it arrived with, and that
// coordinate is what the resolver keys parameter-type unification on, so the
// parameter unifies against the wrong Part and the query still compiles.
//
// The limit that makes a panic affordable is not that the arm is unreachable.
// It is that every Use reaching either call site (addParameterUse here,
// addParameterUseUnsuppressed in listener.go) is constructed inside this
// package from the three variants above, so reaching the arm takes a change to
// this package's code and not a query. There is no error channel to refuse
// through: neither call site returns one.
func attributeUse(u query.Use, part, branch int) query.Use {
	switch uu := u.(type) {
	case query.PropertyUse:
		return query.NewPropertyUseAt(uu.Ref(), part, branch)
	case query.ExprUse:
		return query.NewExprUseAt(uu.EnclosingType(), uu.Position(), part, branch)
	case query.ClauseSlotUse:
		return query.NewClauseSlotUseAt(uu.Slot(), part, branch)
	default:
		panic(fmt.Sprintf("cypher bug: attributeUse cannot stamp a coordinate onto query.Use variant %T", u))
	}
}

// --- write clauses (Stage 12) ---

// collectSetItem dispatches one SET item into the appropriate Effect variant
// (Stage 12 spec §4.3). The four grammar alternatives are:
//
//  1. propertyExpression = expression → SetPropertyEffect
//  2. variable = expression           → SetEntityEffect{op: Replace}
//  3. variable += expression          → SetEntityEffect{op: Merge}
//  4. variable :Labels                → SetLabelsEffect
//
// Cases 1 and (2/3) both carry a value expression; both mine parameters via
// the Stage-6 rich typer against the value's Stage-6 result type. Value
// parameters record ExprInSetValue — SET values are producers of values the
// engine writes to the graph, semantically opposite to a projection column's
// consumer role, so the position discriminator distinguishes the roles the
// resolver may key on (spec §1.5 amend). Case 1 rejects a nested LHS
// (n.a.b) via ErrNestedPropertyTarget: the model's Ref carries a single
// Property, so a nested LHS has no honest single-Ref shape.
func (l *listener) collectSetItem(item gen.IOC_SetItemContext) {
	switch {
	case item.OC_PropertyExpression() != nil && item.OC_Expression() != nil:
		l.collectSetProperty(item)
	case item.OC_Variable() != nil && item.OC_NodeLabels() != nil:
		l.collectSetLabels(item)
	case item.OC_Variable() != nil && item.OC_Expression() != nil:
		l.collectSetEntity(item)
	}
}

func (l *listener) collectSetProperty(item gen.IOC_SetItemContext) {
	target, ok := propertyExpressionRef(item.OC_PropertyExpression())
	if !ok {
		l.fail(fmt.Errorf("%w: SET %s", ErrNestedPropertyTarget, originalText(item.OC_PropertyExpression())))
		return
	}
	l.appendRef(varRef{name: target.Variable})
	valueType, refs, params := l.typeExpressionMining(item.OC_Expression())
	l.addExprUses(params, valueType, query.ExprInSetValue)
	eff, err := query.NewSetPropertyEffect(target, valueType, refs)
	if err != nil {
		l.fail(err)
		return
	}
	l.appendEffect(eff)
}

func (l *listener) collectSetLabels(item gen.IOC_SetItemContext) {
	variable := variableName(item.OC_Variable())
	l.appendRef(varRef{name: variable})
	labels := nodeLabels(item.OC_NodeLabels())
	eff, err := query.NewSetLabelsEffect(variable, labels)
	if err != nil {
		l.fail(err)
		return
	}
	l.appendEffect(eff)
}

func (l *listener) collectSetEntity(item gen.IOC_SetItemContext) {
	variable := variableName(item.OC_Variable())
	l.appendRef(varRef{name: variable})
	op := setItemOp(item)
	valueType, refs, params := l.typeExpressionMining(item.OC_Expression())
	l.addExprUses(params, valueType, query.ExprInSetValue)
	eff, err := query.NewSetEntityEffect(variable, op, valueType, refs)
	if err != nil {
		l.fail(err)
		return
	}
	l.appendEffect(eff)
}

// collectRemoveItem dispatches one REMOVE item (Stage 12 spec §4.4). Two
// grammar alternatives: variable :Labels → RemoveLabelsEffect,
// propertyExpression → RemovePropertyEffect. A nested propertyExpression
// (n.a.b) rejects via ErrNestedPropertyTarget — same shape rule as SET
// (spec §1.6 amend).
func (l *listener) collectRemoveItem(item gen.IOC_RemoveItemContext) {
	if item.OC_Variable() != nil && item.OC_NodeLabels() != nil {
		variable := variableName(item.OC_Variable())
		l.appendRef(varRef{name: variable})
		labels := nodeLabels(item.OC_NodeLabels())
		eff, err := query.NewRemoveLabelsEffect(variable, labels)
		if err != nil {
			l.fail(err)
			return
		}
		l.appendEffect(eff)
		return
	}
	if pe := item.OC_PropertyExpression(); pe != nil {
		target, ok := propertyExpressionRef(pe)
		if !ok {
			l.fail(fmt.Errorf("%w: REMOVE %s", ErrNestedPropertyTarget, originalText(pe)))
			return
		}
		l.appendRef(varRef{name: target.Variable})
		eff, err := query.NewRemovePropertyEffect(target)
		if err != nil {
			l.fail(err)
			return
		}
		l.appendEffect(eff)
	}
}
