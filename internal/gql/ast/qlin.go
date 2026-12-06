package ast

// Area QLIN, bead gqlc-ie2fj.6.5: composite and linear query statements, the
// primitive query statements (MATCH, LET, FOR, FILTER, ORDER BY and page), and
// the WHERE, YIELD, GROUP BY, ORDER BY, LIMIT and OFFSET clauses.
//
// A node an ISO alternative needs but ISO does not name, such as the first
// alternative of <ambient linear query statement>, is named after the
// alternative's parts.

// CompositeQueryStatement is a <composite query statement>.
type CompositeQueryStatement struct {
	Pos
	Expression *CompositeQueryExpression
}

// CompositeQueryExpression is a <composite query expression>. ISO spells it
// left-recursively, and the tree keeps that shape: Left is the expression
// before the last conjunction, nil when the expression is a single primary, so
// a UNION b EXCEPT c is (a UNION b) EXCEPT c. The parser builds it in a loop,
// so a long chain costs no recursion.
type CompositeQueryExpression struct {
	Pos
	Left        *CompositeQueryExpression
	Conjunction QueryConjunction
	Primary     LinearQueryStatement
}

// QueryConjunction is a <query conjunction>, a choice: a SetOperator or an
// Otherwise.
type QueryConjunction interface {
	Node
	isQueryConjunction()
}

// Otherwise is the OTHERWISE alternative of <query conjunction>.
type Otherwise struct {
	Pos
}

// SetOperator is a <set operator>. Operator is UNION, EXCEPT or INTERSECT.
type SetOperator struct {
	Pos
	Operator   string
	Quantifier *SetQuantifier
}

// LinearQueryStatement is a <linear query statement> and a <composite query
// primary>: a FocusedLinearQueryStatement or an AmbientLinearQueryStatement.
type LinearQueryStatement interface {
	Node
	isLinearQueryStatement()
}

// FocusedLinearQueryStatement is a <focused linear query statement>, a choice:
// each alternative's node implements it. Its alternatives include nodes of area
// QRES.
type FocusedLinearQueryStatement interface {
	LinearQueryStatement
	isFocusedLinearQueryStatement()
}

// FocusedLinearQueryStatementParts is the first alternative of <focused linear
// query statement>: each <focused linear query statement part>, then the
// <focused linear query and primitive result statement part>.
type FocusedLinearQueryStatementParts struct {
	Pos
	Parts []*FocusedLinearQueryStatementPart
	Last  *FocusedLinearQueryAndPrimitiveResultStatementPart
}

// FocusedLinearQueryStatementPart is a <focused linear query statement part>.
type FocusedLinearQueryStatementPart struct {
	Pos
	UseGraph  *UseGraphClause
	Statement *SimpleLinearQueryStatement
}

// FocusedLinearQueryAndPrimitiveResultStatementPart is a <focused linear query
// and primitive result statement part>.
type FocusedLinearQueryAndPrimitiveResultStatementPart struct {
	Pos
	UseGraph  *UseGraphClause
	Statement *SimpleLinearQueryStatement
	Result    PrimitiveResultStatement
}

// FocusedPrimitiveResultStatement is a <focused primitive result statement>.
type FocusedPrimitiveResultStatement struct {
	Pos
	UseGraph *UseGraphClause
	Result   PrimitiveResultStatement
}

// FocusedNestedQuerySpecification is a <focused nested query specification>.
type FocusedNestedQuerySpecification struct {
	Pos
	UseGraph *UseGraphClause
	Query    *NestedQuerySpecification
}

// AmbientLinearQueryStatement is an <ambient linear query statement>, a choice:
// each alternative's node implements it. Its alternatives include nodes of area
// PROC.
type AmbientLinearQueryStatement interface {
	LinearQueryStatement
	isAmbientLinearQueryStatement()
}

// AmbientLinearQueryAndPrimitiveResult is the first alternative of <ambient
// linear query statement>: an optional <simple linear query statement>, nil
// when absent, and a <primitive result statement>.
type AmbientLinearQueryAndPrimitiveResult struct {
	Pos
	Statement *SimpleLinearQueryStatement
	Result    PrimitiveResultStatement
}

// SimpleLinearQueryStatement is a <simple linear query statement>: its <simple
// query statement>s in order.
type SimpleLinearQueryStatement struct {
	Pos
	Statements []SimpleQueryStatement
}

// SimpleQueryStatement is a <simple query statement>, a choice: each
// alternative's node implements it. Area DML names it.
type SimpleQueryStatement interface {
	SimpleDataAccessingStatement
	isSimpleQueryStatement()
}

// PrimitiveQueryStatement is a <primitive query statement>: a MatchStatement,
// a LetStatement, a ForStatement, a FilterStatement or an
// OrderByAndPageStatement.
type PrimitiveQueryStatement interface {
	SimpleQueryStatement
	isPrimitiveQueryStatement()
}

// MatchStatement is a <match statement>, a choice: each alternative's node
// implements it. Area QRES names it.
type MatchStatement interface {
	PrimitiveQueryStatement
	isMatchStatement()
}

// SimpleMatchStatement is a <simple match statement>.
type SimpleMatchStatement struct {
	Pos
	Pattern *GraphPatternBindingTable
}

// OptionalMatchStatement is an <optional match statement>.
type OptionalMatchStatement struct {
	Pos
	Operand OptionalOperand
}

// OptionalOperand is an <optional operand>, a choice: a SimpleMatchStatement,
// a BracedMatchStatementBlock or a ParenthesizedMatchStatementBlock.
type OptionalOperand interface {
	Node
	isOptionalOperand()
}

// BracedMatchStatementBlock is the alternative of <optional operand> that holds
// a <match statement block> in braces. Pos is the left brace's.
type BracedMatchStatementBlock struct {
	Pos
	Block *MatchStatementBlock
}

// ParenthesizedMatchStatementBlock is the alternative of <optional operand>
// that holds a <match statement block> in parentheses. Pos is the left
// parenthesis's.
type ParenthesizedMatchStatementBlock struct {
	Pos
	Block *MatchStatementBlock
}

// MatchStatementBlock is a <match statement block>: its match statements in
// order.
type MatchStatementBlock struct {
	Pos
	Statements []MatchStatement
}

// CallQueryStatement is a <call query statement>.
type CallQueryStatement struct {
	Pos
	Call *CallProcedureStatement
}

// FilterStatement is a <filter statement>: FILTER and either a <where clause>,
// in Where, or a <search condition>, in Condition.
type FilterStatement struct {
	Pos
	Where     *WhereClause
	Condition ValueExpression
}

// LetStatement is a <let statement>.
type LetStatement struct {
	Pos
	Definitions *LetVariableDefinitionList
}

// LetVariableDefinitionList is a <let variable definition list>.
type LetVariableDefinitionList struct {
	Pos
	Definitions []LetVariableDefinition
}

// LetVariableDefinition is a <let variable definition>: a
// ValueVariableDefinition (area PROC) or a LetValueAssignment.
type LetVariableDefinition interface {
	Node
	isLetVariableDefinition()
}

// LetValueAssignment is the second alternative of <let variable definition>: a
// binding variable, =, and a value expression.
type LetValueAssignment struct {
	Pos
	Variable *Identifier
	Value    ValueExpression
}

// ForStatement is a <for statement>.
type ForStatement struct {
	Pos
	Item               *ForItem
	OrdinalityOrOffset *ForOrdinalityOrOffset
}

// ForItem is a <for item>. Alias is the binding variable of its <for item
// alias>. Source is its <for item source>, whose two alternatives the syntax
// tells apart only partly (parser, parseForItemSource), so the tree holds the
// value expression either reads.
type ForItem struct {
	Pos
	Alias  *Identifier
	Source ValueExpression
}

// ForOrdinalityOrOffset is a <for ordinality or offset>. Keyword is ORDINALITY
// or OFFSET.
type ForOrdinalityOrOffset struct {
	Pos
	Keyword  string
	Variable *Identifier
}

// OrderByAndPageStatement is an <order by and page statement>, a choice: an
// OrderByAndPage, an OffsetAndLimit, or a LimitClause. Area QRES names it.
type OrderByAndPageStatement interface {
	PrimitiveQueryStatement
	isOrderByAndPageStatement()
}

// OrderByAndPage is the first alternative of <order by and page statement>: an
// <order by clause>, then an optional <offset clause> and <limit clause>.
type OrderByAndPage struct {
	Pos
	OrderBy *OrderByClause
	Offset  *OffsetClause
	Limit   *LimitClause
}

// OffsetAndLimit is the second alternative of <order by and page statement>:
// an <offset clause>, then an optional <limit clause>.
type OffsetAndLimit struct {
	Pos
	Offset *OffsetClause
	Limit  *LimitClause
}

// WhereClause is a <where clause>.
type WhereClause struct {
	Pos
	Condition ValueExpression
}

// YieldClause is a <yield clause>.
type YieldClause struct {
	Pos
	Items *YieldItemList
}

// YieldItemList is a <yield item list>.
type YieldItemList struct {
	Pos
	Items []*YieldItem
}

// YieldItem is a <yield item>: its <yield item name>, a field name, and the
// binding variable of its <yield item alias>, nil when absent.
type YieldItem struct {
	Pos
	Name  *Identifier
	Alias *Identifier
}

// GroupByClause is a <group by clause>.
type GroupByClause struct {
	Pos
	Elements GroupingElementList
}

// GroupingElementList is a <grouping element list>, a choice: GroupingElements
// or an EmptyGroupingSet.
type GroupingElementList interface {
	Node
	isGroupingElementList()
}

// GroupingElements is the first alternative of <grouping element list>: its
// <grouping element>s, each a <binding variable reference>.
type GroupingElements struct {
	Pos
	Elements []*BindingVariableReference
}

// EmptyGroupingSet is an <empty grouping set>, ().
type EmptyGroupingSet struct {
	Pos
}

// OrderByClause is an <order by clause>.
type OrderByClause struct {
	Pos
	Specifications *SortSpecificationList
}

// SortSpecificationList is a <sort specification list>.
type SortSpecificationList struct {
	Pos
	Specifications []*SortSpecification
}

// SortSpecification is a <sort specification>. Key is its <sort key>, an
// <aggregating value expression>.
type SortSpecification struct {
	Pos
	Key          ValueExpression
	Ordering     *OrderingSpecification
	NullOrdering *NullOrdering
}

// OrderingSpecification is an <ordering specification>. Keyword is ASC,
// ASCENDING, DESC or DESCENDING, as spelled.
type OrderingSpecification struct {
	Pos
	Keyword string
}

// NullOrdering is a <null ordering>, NULLS FIRST or NULLS LAST. Keyword is
// FIRST or LAST.
type NullOrdering struct {
	Pos
	Keyword string
}

// LimitClause is a <limit clause>. Area QRES names it.
type LimitClause struct {
	Pos
	Count NonNegativeIntegerSpecification
}

// OffsetClause is an <offset clause>.
type OffsetClause struct {
	Pos
	Synonym *OffsetSynonym
	Count   NonNegativeIntegerSpecification
}

// OffsetSynonym is an <offset synonym>. Keyword is OFFSET or SKIP.
type OffsetSynonym struct {
	Pos
	Keyword string
}

// The markers of this area's nodes.

func (*FocusedLinearQueryStatementParts) isLinearQueryStatement()        {}
func (*FocusedLinearQueryStatementParts) isFocusedLinearQueryStatement() {}
func (*FocusedPrimitiveResultStatement) isLinearQueryStatement()         {}
func (*FocusedPrimitiveResultStatement) isFocusedLinearQueryStatement()  {}
func (*FocusedNestedQuerySpecification) isLinearQueryStatement()         {}
func (*FocusedNestedQuerySpecification) isFocusedLinearQueryStatement()  {}

func (*AmbientLinearQueryAndPrimitiveResult) isLinearQueryStatement()        {}
func (*AmbientLinearQueryAndPrimitiveResult) isAmbientLinearQueryStatement() {}

func (*SimpleMatchStatement) isSimpleDataAccessingStatement() {}
func (*SimpleMatchStatement) isSimpleQueryStatement()         {}
func (*SimpleMatchStatement) isPrimitiveQueryStatement()      {}
func (*SimpleMatchStatement) isMatchStatement()               {}

func (*OptionalMatchStatement) isSimpleDataAccessingStatement() {}
func (*OptionalMatchStatement) isSimpleQueryStatement()         {}
func (*OptionalMatchStatement) isPrimitiveQueryStatement()      {}
func (*OptionalMatchStatement) isMatchStatement()               {}

func (*LetStatement) isSimpleDataAccessingStatement() {}
func (*LetStatement) isSimpleQueryStatement()         {}
func (*LetStatement) isPrimitiveQueryStatement()      {}

func (*ForStatement) isSimpleDataAccessingStatement() {}
func (*ForStatement) isSimpleQueryStatement()         {}
func (*ForStatement) isPrimitiveQueryStatement()      {}

func (*FilterStatement) isSimpleDataAccessingStatement() {}
func (*FilterStatement) isSimpleQueryStatement()         {}
func (*FilterStatement) isPrimitiveQueryStatement()      {}

func (*OrderByAndPage) isSimpleDataAccessingStatement() {}
func (*OrderByAndPage) isSimpleQueryStatement()         {}
func (*OrderByAndPage) isPrimitiveQueryStatement()      {}
func (*OrderByAndPage) isOrderByAndPageStatement()      {}

func (*OffsetAndLimit) isSimpleDataAccessingStatement() {}
func (*OffsetAndLimit) isSimpleQueryStatement()         {}
func (*OffsetAndLimit) isPrimitiveQueryStatement()      {}
func (*OffsetAndLimit) isOrderByAndPageStatement()      {}

func (*LimitClause) isSimpleDataAccessingStatement() {}
func (*LimitClause) isSimpleQueryStatement()         {}
func (*LimitClause) isPrimitiveQueryStatement()      {}
func (*LimitClause) isOrderByAndPageStatement()      {}

func (*CallQueryStatement) isSimpleDataAccessingStatement() {}
func (*CallQueryStatement) isSimpleQueryStatement()         {}

func (*LetValueAssignment) isLetVariableDefinition() {}

func (*SetOperator) isQueryConjunction() {}
func (*Otherwise) isQueryConjunction()   {}

func (*SimpleMatchStatement) isOptionalOperand()             {}
func (*BracedMatchStatementBlock) isOptionalOperand()        {}
func (*ParenthesizedMatchStatementBlock) isOptionalOperand() {}

func (*GroupingElements) isGroupingElementList() {}
func (*EmptyGroupingSet) isGroupingElementList() {}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*NestedQuerySpecification) isLinearQueryStatement()        {}
func (*NestedQuerySpecification) isAmbientLinearQueryStatement() {}
func (*SelectStatement) isLinearQueryStatement()                 {}
func (*SelectStatement) isFocusedLinearQueryStatement()          {}
func (*ValueVariableDefinition) isLetVariableDefinition()        {}
