package ast

// Area STMT, bead gqlc-ie2fj.2.2.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area STMT owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area STMT adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// CatalogGraphTypeParentAndName is a <catalog graph type parent and name>. Area
// REF names it.
type CatalogGraphTypeParentAndName struct {
	Pos
}

// CreateGraphTypeStatement is a <create graph type statement>. Area CAT names
// it.
type CreateGraphTypeStatement struct {
	Pos
}

// DropGraphTypeStatement is a <drop graph type statement>. Area CAT names it.
type DropGraphTypeStatement struct {
	Pos
}

// GraphExpression is a <graph expression>, a choice: each alternative's node
// implements it. Areas CAT, PROC, PROG, QRES and VEXP name it.
type GraphExpression interface {
	Node
	isGraphExpression()
}

// GraphTypeLikeGraph is a <graph type like graph>. Area CAT names it.
type GraphTypeLikeGraph struct {
	Pos
}

// Typed is a <typed>. Areas CAT, LABEL, PRED, PROC and VCON name it.
type Typed struct {
	Pos
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*CurrentGraph) isGraphExpression()                    {}
func (*ElementIDFunction) isGraphExpression()               {}
func (*ListValueConstructor) isGraphExpression()            {}
func (*PathValueConstructor) isGraphExpression()            {}
func (*PropertyReference) isGraphExpression()               {}
func (*RecordConstructor) isGraphExpression()               {}
func (*ReferenceParameterSpecification) isGraphExpression() {}
