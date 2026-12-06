package ast

// Area QRES, bead gqlc-ie2fj.6.6.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area QRES owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area QRES adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// AtSchemaClause is an <at schema clause>.
type AtSchemaClause struct {
	Pos
	Schema SchemaReference
}

// CallProcedureStatement is a <call procedure statement>. Areas CAT, DML and
// QLIN name it.
type CallProcedureStatement struct {
	Pos
}

// GraphPatternBindingTable is a <graph pattern binding table>. Area QLIN names
// it.
type GraphPatternBindingTable struct {
	Pos
}

// GraphPatternYieldItem is a <graph pattern yield item>, a choice: each
// alternative's node implements it. Its alternatives include nodes of area
// LBLQ.
type GraphPatternYieldItem interface {
	Node
	isGraphPatternYieldItem()
}

// PrimitiveResultStatement is a <primitive result statement>, a choice: each
// alternative's node implements it. Areas DML and QLIN name it.
type PrimitiveResultStatement interface {
	Node
	isPrimitiveResultStatement()
}

// SelectQuerySpecification is a <select query specification>, a choice: each
// alternative's node implements it. Its alternatives include nodes of area
// PROC.
type SelectQuerySpecification interface {
	Node
	isSelectQuerySpecification()
}

// SelectStatement is a <select statement>. Area QLIN names it.
type SelectStatement struct {
	Pos
}

// UseGraphClause is an <use graph clause>. Areas DML and QLIN name it.
type UseGraphClause struct {
	Pos
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*ElementVariableReference) isGraphPatternYieldItem()    {}
func (*NestedQuerySpecification) isSelectQuerySpecification() {}
func (*PathVariableReference) isGraphPatternYieldItem()       {}
