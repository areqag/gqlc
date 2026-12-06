package ast

// Area PRED, bead gqlc-ie2fj.6.9: <search condition> and the predicates.
//
// A <search condition> is a <boolean value expression>, and a <comparison
// predicate> is the BinaryExpression the expression engine builds for a
// comparison operator (expr.go), so neither has a node here. Each other
// predicate has a node holding its operand and its second part, as ISO
// splits it: the second part stands alone as a <when operand> of a simple
// CASE, so it is a node of its own.
//
// An operand ISO spells as an <element variable reference> is, before a
// second part, whatever the engine read as a primary, as it reads every
// operand before it sees what follows: a *BindingVariableReference. Inside a
// predicate's parentheses or after OF it is an *ElementVariableReference.

// ComparisonPredicatePart2 is a <comparison predicate part 2>: a <comp op> and
// its right <comparison predicand>. Area VEXP names it.
type ComparisonPredicatePart2 struct {
	Pos
	Op    *CompOp
	Right ValueExpression
}

// CompOp is a <comp op>: one of = <> < > <= >=, as written.
type CompOp struct {
	Pos
	Operator string
}

// ExistsPredicate is an <exists predicate>: EXISTS and exactly one of a graph
// pattern, a match statement block, or a nested query specification.
// Parenthesized says whether the graph pattern or match statement block is in
// parentheses rather than braces; a nested query specification brings its own
// braces.
type ExistsPredicate struct {
	Pos
	Parenthesized            bool
	GraphPattern             *GraphPattern
	MatchStatementBlock      *MatchStatementBlock
	NestedQuerySpecification *NestedQuerySpecification
}

// NullPredicate is a <null predicate>: a <value expression primary> and IS
// [NOT] NULL.
type NullPredicate struct {
	Pos
	Operand ValueExpression
	Part2   *NullPredicatePart2
}

// NullPredicatePart2 is a <null predicate part 2>, IS [NOT] NULL. Area VEXP
// names it.
type NullPredicatePart2 struct {
	Pos
	Not bool
}

// ValueTypePredicate is a <value type predicate>: a <value expression
// primary> and IS [NOT] TYPED <value type>.
type ValueTypePredicate struct {
	Pos
	Operand ValueExpression
	Part2   *ValueTypePredicatePart2
}

// ValueTypePredicatePart2 is a <value type predicate part 2>: IS [NOT], a
// <typed>, and a <value type>. Area VEXP names it.
type ValueTypePredicatePart2 struct {
	Pos
	Not   bool
	Typed *Typed
	Type  ValueType
}

// NormalizedPredicate is a <normalized predicate>: a <string value
// expression> and IS [NOT] [<normal form>] NORMALIZED.
type NormalizedPredicate struct {
	Pos
	Operand ValueExpression
	Part2   *NormalizedPredicatePart2
}

// NormalizedPredicatePart2 is a <normalized predicate part 2>. NormalForm is
// nil when the source names none. Area VEXP names it.
type NormalizedPredicatePart2 struct {
	Pos
	Not        bool
	NormalForm *NormalForm
}

// DirectedPredicate is a <directed predicate>: an element variable reference
// and IS [NOT] DIRECTED.
type DirectedPredicate struct {
	Pos
	Operand ValueExpression
	Part2   *DirectedPredicatePart2
}

// DirectedPredicatePart2 is a <directed predicate part 2>, IS [NOT] DIRECTED.
// Area VEXP names it.
type DirectedPredicatePart2 struct {
	Pos
	Not bool
}

// LabeledPredicate is a <labeled predicate>: an element variable reference,
// IS [NOT] LABELED or a colon, and a label expression.
type LabeledPredicate struct {
	Pos
	Operand ValueExpression
	Part2   *LabeledPredicatePart2
}

// LabeledPredicatePart2 is a <labeled predicate part 2>. Area VEXP names it.
type LabeledPredicatePart2 struct {
	Pos
	IsLabeledOrColon *IsLabeledOrColon
	Label            LabelExpression
}

// IsLabeledOrColon is an <is labeled or colon>: IS [NOT] LABELED, or, when
// Colon is set, a colon.
type IsLabeledOrColon struct {
	Pos
	Colon bool
	Not   bool
}

// SourceDestinationPredicate is a <source/destination predicate>: a node
// reference and exactly one of a <source predicate part 2> and a <destination
// predicate part 2>.
type SourceDestinationPredicate struct {
	Pos
	Node        ValueExpression
	Source      *SourcePredicatePart2
	Destination *DestinationPredicatePart2
}

// SourcePredicatePart2 is a <source predicate part 2>, IS [NOT] SOURCE OF
// <edge reference>. Area VEXP names it.
type SourcePredicatePart2 struct {
	Pos
	Not  bool
	Edge *ElementVariableReference
}

// DestinationPredicatePart2 is a <destination predicate part 2>, IS [NOT]
// DESTINATION OF <edge reference>. Area VEXP names it.
type DestinationPredicatePart2 struct {
	Pos
	Not  bool
	Edge *ElementVariableReference
}

// AllDifferentPredicate is an <all_different predicate>: two or more element
// variable references.
type AllDifferentPredicate struct {
	Pos
	References []*ElementVariableReference
}

// SamePredicate is a <same predicate>: two or more element variable
// references.
type SamePredicate struct {
	Pos
	References []*ElementVariableReference
}

// PropertyExistsPredicate is a <property_exists predicate>: an element
// variable reference and a property name.
type PropertyExistsPredicate struct {
	Pos
	Reference *ElementVariableReference
	Property  *Identifier
}

func (*ExistsPredicate) isValueExpression()            {}
func (*NullPredicate) isValueExpression()              {}
func (*ValueTypePredicate) isValueExpression()         {}
func (*NormalizedPredicate) isValueExpression()        {}
func (*DirectedPredicate) isValueExpression()          {}
func (*LabeledPredicate) isValueExpression()           {}
func (*SourceDestinationPredicate) isValueExpression() {}
func (*AllDifferentPredicate) isValueExpression()      {}
func (*SamePredicate) isValueExpression()              {}
func (*PropertyExistsPredicate) isValueExpression()    {}
