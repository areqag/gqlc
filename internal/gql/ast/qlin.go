package ast

// Area QLIN, bead gqlc-ie2fj.6.5.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area QLIN owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area QLIN adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// AmbientLinearQueryStatement is an <ambient linear query statement>, a choice:
// each alternative's node implements it. Its alternatives include nodes of area
// PROC.
type AmbientLinearQueryStatement interface {
	Node
	isAmbientLinearQueryStatement()
}

// CompositeQueryStatement is a <composite query statement>. Area PROC names it.
type CompositeQueryStatement struct {
	Pos
}

// FocusedLinearQueryStatement is a <focused linear query statement>, a choice:
// each alternative's node implements it. Its alternatives include nodes of area
// QRES.
type FocusedLinearQueryStatement interface {
	Node
	isFocusedLinearQueryStatement()
}

// ForItemSource is a <for item source>, a choice: each alternative's node
// implements it. Its alternatives include nodes of area AGGL and VEXP.
type ForItemSource interface {
	Node
	isForItemSource()
}

// GroupByClause is a <group by clause>. Area QRES names it.
type GroupByClause struct {
	Pos
}

// LetVariableDefinition is a <let variable definition>, a choice: each
// alternative's node implements it. Its alternatives include nodes of area
// PROC.
type LetVariableDefinition interface {
	Node
	isLetVariableDefinition()
}

// LetVariableDefinitionList is a <let variable definition list>. Area VEXP
// names it.
type LetVariableDefinitionList struct {
	Pos
}

// LimitClause is a <limit clause>. Area QRES names it.
type LimitClause struct {
	Pos
}

// MatchStatement is a <match statement>, a choice: each alternative's node
// implements it. Area QRES names it.
type MatchStatement interface {
	Node
	isMatchStatement()
}

// MatchStatementBlock is a <match statement block>. Area PRED names it.
type MatchStatementBlock struct {
	Pos
}

// OffsetClause is an <offset clause>. Area QRES names it.
type OffsetClause struct {
	Pos
}

// OrderByAndPageStatement is an <order by and page statement>, a choice: each
// alternative's node implements it. Area QRES names it.
type OrderByAndPageStatement interface {
	Node
	isOrderByAndPageStatement()
}

// OrderByClause is an <order by clause>. Area QRES names it.
type OrderByClause struct {
	Pos
}

// SimpleQueryStatement is a <simple query statement>, a choice: each
// alternative's node implements it. Area DML names it.
type SimpleQueryStatement interface {
	SimpleDataAccessingStatement
	isSimpleQueryStatement()
}

// WhereClause is a <where clause>. Area QRES names it.
type WhereClause struct {
	Pos
}

// YieldClause is a <yield clause>. Areas PROC and QRES name it.
type YieldClause struct {
	Pos
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*LimitClause) isOrderByAndPageStatement()                  {}
func (*NestedQuerySpecification) isAmbientLinearQueryStatement() {}
func (*SelectStatement) isFocusedLinearQueryStatement()          {}
func (*ValueVariableDefinition) isLetVariableDefinition()        {}
