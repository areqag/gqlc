package cypher

import (
	"errors"
	"slices"
)

// The category-grained sentinels Parse returns for valid openCypher that
// affects the type interface but the current model cannot faithfully
// represent (spec §3/B3), or for a bucket-1 parse-shape rejection the
// type-interface boundary owns. They are category-grained, not per-
// construct: when a later stage supports a construct we delete one Enter*
// handler, never rename a sentinel. Each is wrapped with text naming the
// offending construct at the failing site, so callers branch with
// errors.Is while reading a concrete message. A sentinel-reachability
// sweep (parser_test.go) guards the set. Stage 6 retired
// ErrUnsupportedProjection: rich scalar expressions at RETURN / WITH
// position now parse to an ExprProjection, so the sentinel has no
// fail-site. Stage 8 retired ErrUnsupportedPattern. Stage 11 added
// ErrPatternInProjection for pattern predicates at projection position.
// Stage 14 retires ErrUnsupportedClause entirely (its last fail-site was
// CALL, which is supported after Stage 14) and adds two new sentinels
// covering CALL: ErrUnknownProcedure (registry miss on procedure name
// OR YIELD result field) and ErrProcedureArity (explicit invocation
// with a statically-wrong argument count).
var (
	// ErrUnsupportedParameter rejects a parameter that cannot be bound to a
	// binding property or a clause slot: SKIP/LIMIT $n non-bare, bare-predicate
	// params that mine can't approve, and params nested in lists or maps that
	// escape the mining sweep. Stage 6 accepts a $p inside a rich projection or
	// WHERE expression as an ExprUse on the parameter, so this sentinel no
	// longer fires on those shapes.
	ErrUnsupportedParameter = errors.New("unsupported parameter")

	// ErrUnboundVariable rejects a variable that reaches the model — a return item,
	// a parameter use, or an edge endpoint — without a binding in any MATCH. It
	// does not cover a variable that appears only inside an ignored WHERE predicate
	// (e.g. b in WHERE a.x = b.y with no parameter): predicate structure is not
	// modelled (B1), so such a variable is never tracked.
	ErrUnboundVariable = errors.New("unbound variable")

	// ErrVariableKindConflict rejects a variable bound once as a node and once as
	// an edge (or as a path). Stage 8 extends the check to the three-way kind
	// space (node/edge/path). Stage 14 extends the check to CALL YIELD binding
	// collisions (intra-YIELD name reuse and cross-scope shadowing of an
	// imported name) — the operative semantic is "binding collision in scope,"
	// not strictly node/edge/path (Q4 ruling, matching the Stage-9 unwind-vs-
	// unwind precedent: the `if unwindByVar[v]` arm of func addUnwindScope
	// in build.go). A path variable bound twice in one part is the same
	// collision (bd gqlc-jjot2.15, partScope). The message text mirrors that
	// broader semantic; the sentinel identity (not the text) is the stable
	// contract.
	ErrVariableKindConflict = errors.New("variable bound with conflicting kinds")

	// ErrPatternInProjection rejects a pattern predicate at RETURN or WITH
	// projection position — a bucket-1 parse-shape rule (ADR 0007 §I). Pattern
	// predicates are legal openCypher only inside a boolean position
	// (WHERE / EXISTS / rich-expression predicate); using one as a scalar
	// column (MATCH (n) RETURN (n)-[]->()) is SyntaxError:UnexpectedSyntax per
	// the TCK (Pattern1 [22]/[23]). Stage 11 adds the fail-site; the sentinel
	// is durable — pattern predicates never become legal projection
	// atoms.
	ErrPatternInProjection = errors.New("pattern predicate in projection position")

	// ErrNestedPropertyTarget rejects a SET or REMOVE whose propertyExpression
	// target is nested (n.a.b instead of n.a). The write model's Ref carries a
	// single Property, so a nested LHS has no honest single-Ref shape — accept-
	// and-truncate would claim SET target n.a when the query says n.a.b. Real
	// engines reject this at parse ("only directly attached properties can be
	// set"), so the fail-site aligns parser semantics with runtime semantics.
	// The pinned-tag TCK exercises zero such shapes (grep on
	// SET .*\.\w+\.\w+ / REMOVE .*\.\w+\.\w+ returned nothing), so the
	// rejection is a bucket-1 posture with zero corpus fallout. Fail-sites are
	// EnterOC_Set / EnterOC_Remove via propertyExpressionRef.
	ErrNestedPropertyTarget = errors.New("nested property target")

	// ErrUnknownProcedure rejects a CALL clause whose procedure name is not
	// declared in the procedure signature registry (procsig.Registry supplied
	// via cypher.WithRegistry). Stage 14 introduces the sentinel as CALL's
	// registry-miss category — one sentinel covers both sub-cases:
	//
	//   - Procedure-name miss: "unknown procedure: <name>". The registry has
	//     no signature under <name> (or the registry is empty).
	//   - Unknown YIELD result field: "unknown procedure result field: <field>
	//     on <procedure>". The signature is registered but does not declare
	//     the field the YIELD item references.
	//
	// The two sub-cases share the sentinel identity because both are
	// "registry miss" semantically; the wrapped message disambiguates. Codegen
	// callers that want to distinguish read the message text. Q1/Q4 ruling.
	ErrUnknownProcedure = errors.New("unknown procedure")

	// ErrProcedureArity rejects an explicit CALL invocation (parens present)
	// whose argument count does not match the signature's declared parameter
	// count. Wrapped message: "procedure arity mismatch: <name> expects
	// <expected> arguments, got <actual>". Fires only on explicit
	// invocations — implicit invocations (`CALL foo` without parens) bind
	// arguments from parameters at runtime, so their arity is uncountable at
	// parse time (Q4 ruling). Stage 14 introduces the sentinel as a bucket-1
	// rejection: the mismatch is statically provable from the registry, so
	// accepting-and-deferring would drop a fact the parser can honestly
	// detect. Call1 [7]-[10] exercise the sentinel across the standalone-vs-
	// in-query axis and the too-few / too-many arity axis.
	ErrProcedureArity = errors.New("procedure arity mismatch")

	// ErrUnsatisfiableRelationshipType rejects a part that re-binds one
	// relationship variable to disjoint sets of relationship types. Within a
	// single pattern occurrence the types are alternatives (`[r:A|B]` matches
	// either); across occurrences of the same variable they are conjunctive —
	// one relationship must satisfy them all — and openCypher gives a
	// relationship exactly one type. Requiring two therefore admits no
	// relationship at all, so the query returns no rows on every backend and
	// the type interface would describe candidates the query excludes. The
	// wrapped message names both conflicting type sets. The sentinel is
	// durable: the constraint is a fact about the language, not a gap in this
	// model.
	ErrUnsatisfiableRelationshipType = errors.New("unsatisfiable relationship type")

	// ErrEmptyIdentifier rejects a delimited identifier that denotes the empty
	// name — a pair of backticks with nothing between them, in any of the
	// positions oC_SymbolicName reaches. The refusal mirrors the schema front
	// end's gql.ErrEmptyIdentifier, so a name no schema can declare is a name no
	// query can name.
	//
	// It is a refusal and not a quoting because the model has no spelling for
	// the empty name: "" is the model's own sentinel for ABSENCE at two
	// positions a decoded identifier reaches — an anonymous pattern element's
	// rawBinding.variable, and a bare variable reference's query.Ref.Property —
	// so accepting one would report a different query rather than a name the
	// model cannot hold. That is the opposite of the ruling gqlc-649co executes
	// for an ampersand-bearing label, which IS representable once
	// graph.LabelSetKey quotes it.
	//
	// The sentinel is durable, and its fail-site is the pre-walk sweep
	// refuseEmptyIdentifiers rather than any one read site: the check is total
	// over the parse tree, so a read site added later cannot forget it.
	ErrEmptyIdentifier = errors.New("empty delimited identifier")

	// ErrAggregateArity rejects an aggregate function call whose argument
	// count differs from the function's arity: count, sum, avg, min, max,
	// collect, stDev and stDevP take one argument, percentileCont and
	// percentileDisc take two. Wrapped message: "aggregate arity mismatch:
	// <name> expects <expected> argument(s), got <actual>". The grammar
	// admits any argument count, including none; openCypher reports a wrong
	// one as a compile-time SyntaxError: InvalidNumberOfArguments, the TCK
	// class ErrProcedureArity already answers for CALL. count(*) is a
	// separate grammar alternative and never reaches this check. bd
	// gqlc-jjot2.1: before the refusal, `RETURN count()` panicked the
	// aggregate classifier. bd gqlc-jjot2.12 extended it from too few
	// arguments to too many: min(a, b) was typed from its first argument.
	//
	// The sentinel is durable — the arity is a fact about the language — and
	// its fail-site is the pre-walk sweep refuseCallArity, total over the
	// parse tree, so an aggregate at any position (RETURN, WITH, ORDER BY, a
	// rich expression, an EXISTS subquery) is refused by the same check.
	ErrAggregateArity = errors.New("aggregate arity mismatch")

	// ErrIntegerOverflow rejects an integer literal the grammar admits but
	// the model cannot hold: a variable-length relationship's hop bound past
	// the platform int (`*9227000000000000000`). openCypher reports an
	// out-of-range literal as SyntaxError: IntegerOverflow. The fail-site is
	// edgeHopsFromRangeLiteral, the one place the parser reads an integer
	// literal's value rather than only its type. bd gqlc-jjot2.16: before
	// the sentinel, the refusal was a plain strconv error.
	ErrIntegerOverflow = errors.New("integer literal out of range")

	// ErrNestedAggregate rejects an aggregate call among another aggregate
	// call's arguments: count(count(n)), sum(count(*)). openCypher reports it
	// as SyntaxError: NestedAggregation. An aggregate inside an EXISTS
	// subquery in the arguments belongs to the subquery and is not refused.
	// Fail-site: refuseNestedAggregate, under the pre-walk sweep
	// refuseCallArity. bd gqlc-jjot2.12.
	ErrNestedAggregate = errors.New("nested aggregate function")

	// ErrFunctionArity rejects a built-in scalar function call whose argument
	// count is outside the function's arity range: size(), substring('a'),
	// atan2(1). Wrapped message: "function arity mismatch: <name> expects
	// <expected> argument(s), got <actual>". It covers only the unnamespaced
	// names the parser's scalarArity table lists — a name absent there, or a
	// namespaced one, is never refused at any count — so it is the scalar
	// sibling of ErrAggregateArity, under the same openCypher class
	// (SyntaxError: InvalidNumberOfArguments). Fail-site: refuseScalarArity,
	// under the pre-walk sweep refuseCallArity. bd gqlc-jjot2.12.
	ErrFunctionArity = errors.New("function arity mismatch")

	// ErrNestingTooDeep rejects a query whose ( [ { nest deeper than
	// nesting.MaxDepth. It is a refusal for time, not a reading of
	// openCypher, which sets no depth limit: ANTLR's prediction costs
	// superlinear time in bracket depth, so a few thousand unclosed brackets
	// took seconds. Wrapped message names the line and column of the first
	// bracket past the limit. Fail-site: Parse, on the lexed tokens before the
	// parser runs. bd gqlc-jjot2.31. Brackets after a lexer error are never
	// counted, since lexing stops at that error (bd gqlc-jjot2.44): Parse
	// reports the first error before them instead, that lexer error or a
	// parser error earlier still.
	ErrNestingTooDeep = errors.New("brackets nested too deep")
)

// allSentinels is the canonical closed set of sentinels Parse may return
// for user input. errNotImplemented is deliberately absent — it is a stub,
// not a contract sentinel — as is the query package's ErrEmptyPart, which
// guards a model invariant no parse can violate. A sentinel added here must
// be paired with at least one negative case; a retired one must be dropped
// from both.
var allSentinels = []error{
	ErrUnsupportedParameter,
	ErrUnboundVariable,
	ErrVariableKindConflict,
	ErrPatternInProjection,
	ErrNestedPropertyTarget,
	ErrUnknownProcedure,
	ErrProcedureArity,
	ErrUnsatisfiableRelationshipType,
	ErrEmptyIdentifier,
	ErrAggregateArity,
	ErrIntegerOverflow,
	ErrNestedAggregate,
	ErrFunctionArity,
	ErrNestingTooDeep,
}

// AllSentinels returns a copy of the cypher package's user-input-reachable
// sentinels. Exported for cross-package harnesses (e.g. codegen's fixture
// loader) that need to map fully-qualified sentinel names back to values.
// Callers must not rely on ordering — the slice is copy-returned so a
// mutation cannot leak into the canonical set.
func AllSentinels() []error { return slices.Clone(allSentinels) }
