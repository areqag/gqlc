package ast

// Area VEXP, bead gqlc-ie2fj.6.10.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area VEXP owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area VEXP adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// ValueExpression is the family of every value expression: a <value
// expression> and each production under it that the operator grammar folds
// together, from <boolean value expression> down to the primaries. The parser
// reads value expressions by precedence (internal/gql/parser, expr.go), so a
// node of this family is whatever that reading builds: BinaryExpression and
// UnaryExpression (expr.go) for operators, and a primary's own node, which its
// area declares with an isValueExpression marker, for the rest.
type ValueExpression interface {
	Node
	isValueExpression()
}

// CaseOperand is a <case operand>, a choice: each alternative's node implements
// it. Its alternatives include nodes of area LBLQ.
type CaseOperand interface {
	Node
	isCaseOperand()
}

// CastOperand is a <cast operand>, a choice: each alternative's node implements
// it. Its alternatives include nodes of area LIT.
type CastOperand interface {
	Node
	isCastOperand()
}

// NonNegativeIntegerSpecification is a <non-negative integer specification>, a
// choice: each alternative's node implements it. Areas PAT and QLIN name it.
type NonNegativeIntegerSpecification interface {
	Node
	isNonNegativeIntegerSpecification()
}

// NonParenthesizedValueExpressionPrimarySpecialCase is a <non-parenthesized
// value expression primary special case>, a choice: each alternative's node
// implements it. Area PROC names it.
type NonParenthesizedValueExpressionPrimarySpecialCase interface {
	ObjectExpressionPrimary
	ValueExpression
	isNonParenthesizedValueExpressionPrimarySpecialCase()
}

// RecordExpression is a <record expression>. Areas AGGL and BNUM name it.
type RecordExpression struct {
	Pos
}

// Result is a <result>, a choice: each alternative's node implements it. Its
// alternatives include nodes of area LIT.
type Result interface {
	Node
	isResult()
}

// UnsignedValueSpecification is an <unsigned value specification>, a choice:
// each alternative's node implements it. Its alternatives include nodes of area
// LIT.
type UnsignedValueSpecification interface {
	NonParenthesizedValueExpressionPrimarySpecialCase
	isUnsignedValueSpecification()
}

// ValueSpecification is a <value specification>, a choice: each alternative's
// node implements it. Its alternatives include nodes of area LIT.
type ValueSpecification interface {
	Node
	isValueSpecification()
}

// WhenOperand is a <when operand>, a choice: each alternative's node implements
// it. Its alternatives include nodes of area PRED.
type WhenOperand interface {
	Node
	isWhenOperand()
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*BindingVariableReference) isValueExpression()                               {}
func (*ComparisonPredicatePart2) isWhenOperand()                                   {}
func (*DestinationPredicatePart2) isWhenOperand()                                  {}
func (*DirectedPredicatePart2) isWhenOperand()                                     {}
func (*ElementIDFunction) isNonParenthesizedValueExpressionPrimarySpecialCase()    {}
func (*ElementIDFunction) isValueExpression()                                      {}
func (*ElementVariableReference) isCaseOperand()                                   {}
func (*LabeledPredicatePart2) isWhenOperand()                                      {}
func (*ListValueConstructor) isNonParenthesizedValueExpressionPrimarySpecialCase() {}
func (*ListValueConstructor) isValueExpression()                                   {}
func (*NormalizedPredicatePart2) isWhenOperand()                                   {}
func (*NullLiteral) isCastOperand()                                                {}
func (*NullLiteral) isResult()                                                     {}
func (*NullPredicatePart2) isWhenOperand()                                         {}
func (*PathValueConstructor) isNonParenthesizedValueExpressionPrimarySpecialCase() {}
func (*PathValueConstructor) isValueExpression()                                   {}
func (*PropertyReference) isNonParenthesizedValueExpressionPrimarySpecialCase()    {}
func (*PropertyReference) isValueExpression()                                      {}
func (*RecordConstructor) isNonParenthesizedValueExpressionPrimarySpecialCase()    {}
func (*RecordConstructor) isValueExpression()                                      {}
func (*RecordExpression) isValueExpression()                                       {}
func (*SourcePredicatePart2) isWhenOperand()                                       {}
func (*ValueTypePredicatePart2) isWhenOperand()                                    {}
