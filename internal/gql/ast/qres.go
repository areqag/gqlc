package ast

// Area QRES, bead gqlc-ie2fj.6.6.
//
// The nodes of the result statements (RETURN, FINISH, SELECT), the procedure
// calls, the USE and AT clauses, and the graph pattern binding table. Area
// QRES owns this file (doc.go).

// AtSchemaClause is an <at schema clause>.
type AtSchemaClause struct {
	Pos
	Schema SchemaReference
}

// UseGraphClause is a <use graph clause>: USE and a graph expression.
type UseGraphClause struct {
	Pos
	Graph GraphExpression
}

// PrimitiveResultStatement is a <primitive result statement>: a
// ReturnResultStatement or a FinishStatement. Areas DML and QLIN name it.
type PrimitiveResultStatement interface {
	Node
	isPrimitiveResultStatement()
}

// ReturnResultStatement is the first alternative of <primitive result
// statement>, which has no production of its own: a <return statement> and an
// optional <order by and page statement>.
type ReturnResultStatement struct {
	Pos
	Return         *ReturnStatement
	OrderByAndPage OrderByAndPageStatement
}

// FinishStatement is the FINISH alternative of <primitive result statement>,
// which has no production of its own.
type FinishStatement struct {
	Pos
}

// ReturnStatement is a <return statement>: RETURN and its body.
type ReturnStatement struct {
	Pos
	Body *ReturnStatementBody
}

// ReturnStatementBody is a <return statement body>. Its alternative NO
// BINDINGS sets NoBindings and nothing else. The other sets Asterisk or Items,
// one of the two, with an optional Quantifier and GroupBy.
type ReturnStatementBody struct {
	Pos
	Quantifier *SetQuantifier
	Asterisk   bool
	Items      *ReturnItemList
	GroupBy    *GroupByClause
	NoBindings bool
}

// ReturnItemList is a <return item list>.
type ReturnItemList struct {
	Pos
	Items []*ReturnItem
}

// ReturnItem is a <return item>: an aggregating value expression and an
// optional <return item alias>, whose node is the alias's identifier.
type ReturnItem struct {
	Pos
	Value ValueExpression
	Alias *Identifier
}

// SelectStatement is a <select statement>. Area QLIN names it.
//
// Asterisk or Items is set, one of the two. ISO nests the clauses after the
// select list inside the optional FROM body, so Where, GroupBy, Having,
// OrderBy, Offset and Limit are set only when Body is.
type SelectStatement struct {
	Pos
	Quantifier *SetQuantifier
	Asterisk   bool
	Items      *SelectItemList
	Body       *SelectStatementBody
	Where      *WhereClause
	GroupBy    *GroupByClause
	Having     *HavingClause
	OrderBy    *OrderByClause
	Offset     *OffsetClause
	Limit      *LimitClause
}

// SelectItemList is a <select item list>.
type SelectItemList struct {
	Pos
	Items []*SelectItem
}

// SelectItem is a <select item>: an aggregating value expression and an
// optional <select item alias>, whose node is the alias's identifier.
type SelectItem struct {
	Pos
	Value ValueExpression
	Alias *Identifier
}

// HavingClause is a <having clause>: HAVING and a search condition.
type HavingClause struct {
	Pos
	Condition ValueExpression
}

// SelectStatementBody is a <select statement body>: FROM and either a <select
// graph match list> (Matches) or a <select query specification> (Query), one
// of the two.
type SelectStatementBody struct {
	Pos
	Matches *SelectGraphMatchList
	Query   SelectQuerySpecification
}

// SelectGraphMatchList is a <select graph match list>.
type SelectGraphMatchList struct {
	Pos
	Matches []*SelectGraphMatch
}

// SelectGraphMatch is a <select graph match>: a graph expression and a match
// statement.
type SelectGraphMatch struct {
	Pos
	Graph GraphExpression
	Match MatchStatement
}

// SelectQuerySpecification is a <select query specification>: a
// NestedQuerySpecification (area PROC) or a GraphQuerySpecification.
type SelectQuerySpecification interface {
	Node
	isSelectQuerySpecification()
}

// GraphQuerySpecification is the second alternative of <select query
// specification>, which has no production of its own: a graph expression and
// a nested query specification.
type GraphQuerySpecification struct {
	Pos
	Graph GraphExpression
	Query *NestedQuerySpecification
}

// CallProcedureStatement is a <call procedure statement>. Areas CAT, DML and
// QLIN name it.
type CallProcedureStatement struct {
	Pos
	Optional bool
	Call     ProcedureCall
}

// ProcedureCall is a <procedure call>: an InlineProcedureCall or a
// NamedProcedureCall.
type ProcedureCall interface {
	Node
	isProcedureCall()
}

// InlineProcedureCall is an <inline procedure call>: an optional <variable
// scope clause> and a nested procedure specification.
type InlineProcedureCall struct {
	Pos
	Scope     *VariableScopeClause
	Procedure *NestedProcedureSpecification
}

// VariableScopeClause is a <variable scope clause>: parentheses around an
// optional <binding variable reference list>. Variables is nil for ().
type VariableScopeClause struct {
	Pos
	Variables *BindingVariableReferenceList
}

// BindingVariableReferenceList is a <binding variable reference list>.
type BindingVariableReferenceList struct {
	Pos
	Variables []*BindingVariableReference
}

// NamedProcedureCall is a <named procedure call>: a procedure reference, its
// parenthesised arguments, and an optional yield clause. Arguments is nil for
// ().
type NamedProcedureCall struct {
	Pos
	Procedure ProcedureReference
	Arguments *ProcedureArgumentList
	Yield     *YieldClause
}

// ProcedureArgumentList is a <procedure argument list>. Each <procedure
// argument> is a value expression, which is its node.
type ProcedureArgumentList struct {
	Pos
	Arguments []ValueExpression
}

// GraphPatternBindingTable is a <graph pattern binding table>. Area QLIN names
// it.
type GraphPatternBindingTable struct {
	Pos
	Pattern *GraphPattern
	Yield   *GraphPatternYieldClause
}

// GraphPatternYieldClause is a <graph pattern yield clause>: YIELD and its
// item list.
type GraphPatternYieldClause struct {
	Pos
	Items *GraphPatternYieldItemList
}

// GraphPatternYieldItemList is a <graph pattern yield item list>: Items, or
// NO BINDINGS when NoBindings is set.
type GraphPatternYieldItemList struct {
	Pos
	Items      []GraphPatternYieldItem
	NoBindings bool
}

// GraphPatternYieldItem is a <graph pattern yield item>: an
// ElementVariableReference or a PathVariableReference (area LBLQ). Both are
// spelled as a binding variable reference, so the parser cannot tell them
// apart and reads every item as an ElementVariableReference
// (parseGraphPatternYieldItem).
type GraphPatternYieldItem interface {
	Node
	isGraphPatternYieldItem()
}

func (*ReturnResultStatement) isPrimitiveResultStatement()   {}
func (*FinishStatement) isPrimitiveResultStatement()         {}
func (*GraphQuerySpecification) isSelectQuerySpecification() {}
func (*InlineProcedureCall) isProcedureCall()                {}
func (*NamedProcedureCall) isProcedureCall()                 {}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*ElementVariableReference) isGraphPatternYieldItem()    {}
func (*NestedQuerySpecification) isSelectQuerySpecification() {}
func (*PathVariableReference) isGraphPatternYieldItem()       {}
