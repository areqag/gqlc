package ast

// Area VEXP, bead gqlc-ie2fj.6.10: the value expression core, its primaries,
// the value specifications, CASE and CAST.
//
// The expression engine (internal/gql/parser, expr.go) reads value expressions
// by precedence, so <value expression>, <common value expression>,
// <aggregating value expression>, <value expression primary> and the reference
// value expressions that are a <value expression primary> have no node of
// their own: each is whatever node the engine built. A production that
// differs from a value expression only by admitting <null literal>, <result>
// and <cast operand>, is a ValueExpression too, because <null literal> is
// itself an <unsigned literal> and so a value expression; for the same reason
// a <case operand> spelled as an <element variable reference> is read as the
// <binding variable reference> it is spelled the same as.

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

// GraphReferenceValueExpression is the keyword alternative of a <graph
// reference value expression>: [ PROPERTY ] GRAPH and a <graph expression>.
// Property says whether PROPERTY was written. The other alternative, a
// <value expression primary>, is the primary's own node.
type GraphReferenceValueExpression struct {
	Pos
	Property bool
	Graph    GraphExpression
}

// BindingTableReferenceValueExpression is the keyword alternative of a
// <binding table reference value expression>: [ BINDING ] TABLE and a
// <binding table expression>. Binding says whether BINDING was written. The
// other alternative, a <value expression primary>, is the primary's own node.
type BindingTableReferenceValueExpression struct {
	Pos
	Binding bool
	Table   BindingTableExpression
}

// RecordExpression is a <record expression>: a <value expression primary>,
// which areas AGGL and BNUM read where a record is wanted. Primary is the
// primary's node.
type RecordExpression struct {
	Pos
	Primary ValueExpression
}

// ParenthesizedValueExpression is a <parenthesized value expression>, a
// value expression in parentheses, and so also a <parenthesized boolean value
// expression>, which the engine reads by the same rule.
type ParenthesizedValueExpression struct {
	Pos
	Expression ValueExpression
}

// NonNegativeIntegerSpecification is a <non-negative integer specification>, a
// choice: an *UnsignedInteger or a *DynamicParameterSpecification.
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

// UnsignedValueSpecification is an <unsigned value specification>, a choice:
// an UnsignedLiteral or a GeneralValueSpecification.
type UnsignedValueSpecification interface {
	NonParenthesizedValueExpressionPrimarySpecialCase
	isUnsignedValueSpecification()
}

// ValueSpecification is a <value specification>, a choice: a Literal or a
// GeneralValueSpecification.
type ValueSpecification interface {
	Node
	isValueSpecification()
}

// GeneralValueSpecification is a <general value specification>, a choice: a
// *DynamicParameterSpecification or a *SessionUser.
type GeneralValueSpecification interface {
	UnsignedValueSpecification
	ValueSpecification
	isGeneralValueSpecification()
}

// DynamicParameterSpecification is a <dynamic parameter specification>: a
// <general parameter reference>, as in $limit.
type DynamicParameterSpecification struct {
	Pos
	Reference *GeneralParameterReference
}

// SessionUser is the SESSION_USER alternative of a <general value
// specification>.
type SessionUser struct {
	Pos
}

// LetValueExpression is a <let value expression>: LET, its definitions, IN,
// the expression they are in scope for, and END.
type LetValueExpression struct {
	Pos
	Definitions *LetVariableDefinitionList
	Expression  ValueExpression
}

// ValueQueryExpression is a <value query expression>: VALUE and a <nested
// query specification>.
type ValueQueryExpression struct {
	Pos
	Query *NestedQuerySpecification
}

// CaseExpression is a <case expression>, a choice: a CaseAbbreviation or a
// CaseSpecification.
type CaseExpression interface {
	NonParenthesizedValueExpressionPrimarySpecialCase
	isCaseExpression()
}

// CaseAbbreviation is a <case abbreviation>, a choice: a *NullIfExpression or a
// *CoalesceExpression.
type CaseAbbreviation interface {
	CaseExpression
	isCaseAbbreviation()
}

// NullIfExpression is the NULLIF alternative of a <case abbreviation>:
// NULLIF(Left, Right).
type NullIfExpression struct {
	Pos
	Left  ValueExpression
	Right ValueExpression
}

// CoalesceExpression is the COALESCE alternative of a <case abbreviation>:
// COALESCE and two or more value expressions.
type CoalesceExpression struct {
	Pos
	Expressions []ValueExpression
}

// CaseSpecification is a <case specification>, a choice: a *SimpleCase or a
// *SearchedCase.
type CaseSpecification interface {
	CaseExpression
	isCaseSpecification()
}

// SimpleCase is a <simple case>: CASE, a <case operand>, one or more <simple
// when clause>s, and an optional <else clause>. Else is nil when there is
// none.
type SimpleCase struct {
	Pos
	Operand ValueExpression
	Whens   []*SimpleWhenClause
	Else    *ElseClause
}

// SearchedCase is a <searched case>: CASE, one or more <searched when
// clause>s, and an optional <else clause>. Else is nil when there is none.
type SearchedCase struct {
	Pos
	Whens []*SearchedWhenClause
	Else  *ElseClause
}

// SimpleWhenClause is a <simple when clause>: WHEN, a <when operand list>,
// THEN and a <result>.
type SimpleWhenClause struct {
	Pos
	Operands *WhenOperandList
	Result   ValueExpression
}

// SearchedWhenClause is a <searched when clause>: WHEN, a <search condition>,
// THEN and a <result>.
type SearchedWhenClause struct {
	Pos
	Condition ValueExpression
	Result    ValueExpression
}

// ElseClause is an <else clause>: ELSE and a <result>.
type ElseClause struct {
	Pos
	Result ValueExpression
}

// WhenOperandList is a <when operand list>: one or more <when operand>s,
// separated by commas.
type WhenOperandList struct {
	Pos
	Operands []WhenOperand
}

// WhenOperand is a <when operand>, a choice: a *PrimaryWhenOperand, or the
// second part of a predicate, whose first part is the <case operand>.
type WhenOperand interface {
	Node
	isWhenOperand()
}

// PrimaryWhenOperand is the <non-parenthesized value expression primary>
// alternative of a <when operand>, which the <case operand> is compared to.
// Primary is the primary's node.
type PrimaryWhenOperand struct {
	Pos
	Primary ValueExpression
}

// CastSpecification is a <cast specification>: CAST(Operand AS Target).
type CastSpecification struct {
	Pos
	Operand ValueExpression
	Target  ValueType
}

func (*GraphReferenceValueExpression) isValueExpression()        {}
func (*BindingTableReferenceValueExpression) isValueExpression() {}
func (*ParenthesizedValueExpression) isValueExpression()         {}
func (*RecordExpression) isValueExpression()                     {}
func (*PrimaryWhenOperand) isWhenOperand()                       {}

// The special cases: each is a <non-parenthesized value expression primary
// special case>, and so also an <object expression primary>.
func (*LetValueExpression) isValueExpression()                                              {}
func (*LetValueExpression) isNonParenthesizedValueExpressionPrimarySpecialCase()            {}
func (*LetValueExpression) isObjectExpressionPrimary()                                      {}
func (*LetValueExpression) isBindingTableExpression()                                       {}
func (*LetValueExpression) isGraphExpression()                                              {}
func (*ValueQueryExpression) isValueExpression()                                            {}
func (*ValueQueryExpression) isNonParenthesizedValueExpressionPrimarySpecialCase()          {}
func (*ValueQueryExpression) isObjectExpressionPrimary()                                    {}
func (*ValueQueryExpression) isBindingTableExpression()                                     {}
func (*ValueQueryExpression) isGraphExpression()                                            {}
func (*CastSpecification) isValueExpression()                                               {}
func (*CastSpecification) isNonParenthesizedValueExpressionPrimarySpecialCase()             {}
func (*CastSpecification) isObjectExpressionPrimary()                                       {}
func (*CastSpecification) isBindingTableExpression()                                        {}
func (*CastSpecification) isGraphExpression()                                               {}
func (*DynamicParameterSpecification) isValueExpression()                                   {}
func (*DynamicParameterSpecification) isNonParenthesizedValueExpressionPrimarySpecialCase() {}
func (*DynamicParameterSpecification) isObjectExpressionPrimary()                           {}
func (*DynamicParameterSpecification) isBindingTableExpression()                            {}
func (*DynamicParameterSpecification) isGraphExpression()                                   {}
func (*SessionUser) isValueExpression()                                                     {}
func (*SessionUser) isNonParenthesizedValueExpressionPrimarySpecialCase()                   {}
func (*SessionUser) isObjectExpressionPrimary()                                             {}
func (*SessionUser) isBindingTableExpression()                                              {}
func (*SessionUser) isGraphExpression()                                                     {}
func (*NullIfExpression) isValueExpression()                                                {}
func (*NullIfExpression) isNonParenthesizedValueExpressionPrimarySpecialCase()              {}
func (*NullIfExpression) isObjectExpressionPrimary()                                        {}
func (*NullIfExpression) isBindingTableExpression()                                         {}
func (*NullIfExpression) isGraphExpression()                                                {}
func (*CoalesceExpression) isValueExpression()                                              {}
func (*CoalesceExpression) isNonParenthesizedValueExpressionPrimarySpecialCase()            {}
func (*CoalesceExpression) isObjectExpressionPrimary()                                      {}
func (*CoalesceExpression) isBindingTableExpression()                                       {}
func (*CoalesceExpression) isGraphExpression()                                              {}
func (*SimpleCase) isValueExpression()                                                      {}
func (*SimpleCase) isNonParenthesizedValueExpressionPrimarySpecialCase()                    {}
func (*SimpleCase) isObjectExpressionPrimary()                                              {}
func (*SimpleCase) isBindingTableExpression()                                               {}
func (*SimpleCase) isGraphExpression()                                                      {}
func (*SearchedCase) isValueExpression()                                                    {}
func (*SearchedCase) isNonParenthesizedValueExpressionPrimarySpecialCase()                  {}
func (*SearchedCase) isObjectExpressionPrimary()                                            {}
func (*SearchedCase) isBindingTableExpression()                                             {}
func (*SearchedCase) isGraphExpression()                                                    {}

func (*DynamicParameterSpecification) isUnsignedValueSpecification()      {}
func (*DynamicParameterSpecification) isValueSpecification()              {}
func (*DynamicParameterSpecification) isGeneralValueSpecification()       {}
func (*SessionUser) isUnsignedValueSpecification()                        {}
func (*SessionUser) isValueSpecification()                                {}
func (*SessionUser) isGeneralValueSpecification()                         {}
func (*DynamicParameterSpecification) isNonNegativeIntegerSpecification() {}
func (*NullIfExpression) isCaseExpression()                               {}
func (*NullIfExpression) isCaseAbbreviation()                             {}
func (*CoalesceExpression) isCaseExpression()                             {}
func (*CoalesceExpression) isCaseAbbreviation()                           {}
func (*SimpleCase) isCaseExpression()                                     {}
func (*SimpleCase) isCaseSpecification()                                  {}
func (*SearchedCase) isCaseExpression()                                   {}
func (*SearchedCase) isCaseSpecification()                                {}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*BindingVariableReference) isValueExpression()                               {}
func (*ComparisonPredicatePart2) isWhenOperand()                                   {}
func (*DestinationPredicatePart2) isWhenOperand()                                  {}
func (*DirectedPredicatePart2) isWhenOperand()                                     {}
func (*ElementIDFunction) isNonParenthesizedValueExpressionPrimarySpecialCase()    {}
func (*ElementIDFunction) isValueExpression()                                      {}
func (*LabeledPredicatePart2) isWhenOperand()                                      {}
func (*ListValueConstructor) isNonParenthesizedValueExpressionPrimarySpecialCase() {}
func (*ListValueConstructor) isValueExpression()                                   {}
func (*NormalizedPredicatePart2) isWhenOperand()                                   {}
func (*NullPredicatePart2) isWhenOperand()                                         {}
func (*PathValueConstructor) isNonParenthesizedValueExpressionPrimarySpecialCase() {}
func (*PathValueConstructor) isValueExpression()                                   {}
func (*PropertyReference) isNonParenthesizedValueExpressionPrimarySpecialCase()    {}
func (*PropertyReference) isValueExpression()                                      {}
func (*RecordConstructor) isNonParenthesizedValueExpressionPrimarySpecialCase()    {}
func (*RecordConstructor) isValueExpression()                                      {}
func (*SourcePredicatePart2) isWhenOperand()                                       {}
func (*UnsignedInteger) isNonNegativeIntegerSpecification()                        {}
func (*ValueTypePredicatePart2) isWhenOperand()                                    {}

// A <parenthesized value expression> is also an <object expression primary>.
func (*ParenthesizedValueExpression) isObjectExpressionPrimary() {}
func (*ParenthesizedValueExpression) isGraphExpression()         {}
func (*ParenthesizedValueExpression) isBindingTableExpression()  {}
