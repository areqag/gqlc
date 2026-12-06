package ast

// Area NEST, bead gqlc-ie2fj.2.2.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area NEST owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area NEST adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// ElementTypeSpecification is an <element type specification>, a choice: each
// alternative's node implements it. Its alternatives include nodes of area EDGE
// and NODE.
type ElementTypeSpecification interface {
	Node
	isElementTypeSpecification()
}

// NestedGraphTypeSpecification is a <nested graph type specification>: its
// <graph type specification body> between braces. Areas CAT, STMT and VCON
// name it.
type NestedGraphTypeSpecification struct {
	Pos
	Body *ElementTypeList
}

// ElementTypeList is an <element type list>: one or more element type
// specifications, separated by commas, in source order.
//
// It is also the node of <graph type specification body>, whose body is only
// an <element type list>, as Identifier is the node of the productions that
// only wrap an <identifier>.
type ElementTypeList struct {
	Pos
	Elements []ElementTypeSpecification
}
