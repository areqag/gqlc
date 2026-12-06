package ast

// Area CAT, bead gqlc-ie2fj.6.3.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area CAT owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area CAT adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// LinearCatalogModifyingStatement is a <linear catalog-modifying statement>:
// one or more simple catalog-modifying statements, one after another with
// nothing between them.
type LinearCatalogModifyingStatement struct {
	Pos
	Statements []SimpleCatalogModifyingStatement
}

// SimpleCatalogModifyingStatement is a <simple catalog-modifying statement>: a
// PrimitiveCatalogModifyingStatement or a
// CallCatalogModifyingProcedureStatement.
type SimpleCatalogModifyingStatement interface {
	Node
	isSimpleCatalogModifyingStatement()
}

// PrimitiveCatalogModifyingStatement is a <primitive catalog-modifying
// statement>. Of its six alternatives the graph type statements are area
// STMT's; the schema and graph statements are this area's and not written yet.
type PrimitiveCatalogModifyingStatement interface {
	SimpleCatalogModifyingStatement
	isPrimitiveCatalogModifyingStatement()
}

// CallCatalogModifyingProcedureStatement is a <call catalog-modifying procedure
// statement>, which is a <call procedure statement> (area QRES) whose procedure
// modifies the catalog. That is a fact about the procedure, not the syntax.
type CallCatalogModifyingProcedureStatement struct {
	Pos
	Call *CallProcedureStatement
}

// BindingTableReference is a <binding table reference>, a choice: each
// alternative's node implements it. Area PROC names it.
type BindingTableReference interface {
	BindingTableExpression
	isBindingTableReference()
}

// GraphReference is a <graph reference>, a choice: each alternative's node
// implements it. Area STMT names it.
type GraphReference interface {
	GraphExpression
	isGraphReference()
}

// OfGraphType is an <of graph type>, a choice: each alternative's node
// implements it. Its alternatives include nodes of area STMT.
type OfGraphType interface {
	Node
	isOfGraphType()
}

// ProcedureReference is a <procedure reference>, a choice: each alternative's
// node implements it. Area QRES names it.
type ProcedureReference interface {
	Node
	isProcedureReference()
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*CallCatalogModifyingProcedureStatement) isSimpleCatalogModifyingStatement() {}
func (*CreateGraphTypeStatement) isPrimitiveCatalogModifyingStatement()            {}
func (*CreateGraphTypeStatement) isSimpleCatalogModifyingStatement()               {}
func (*DropGraphTypeStatement) isPrimitiveCatalogModifyingStatement()              {}
func (*DropGraphTypeStatement) isSimpleCatalogModifyingStatement()                 {}
func (*GraphTypeLikeGraph) isOfGraphType()                                         {}
func (*ReferenceParameterSpecification) isBindingTableReference()                  {}
func (*ReferenceParameterSpecification) isGraphReference()                         {}
func (*ReferenceParameterSpecification) isProcedureReference()                     {}
