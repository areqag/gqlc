package ast

// Area EDGE, bead gqlc-ie2fj.2.5.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area EDGE owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area EDGE adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// EdgeSynonym is an <edge synonym>. Areas PAT and VCON name it.
type EdgeSynonym struct {
	Pos
}

// EdgeTypeSpecification is an <edge type specification>, a choice: each
// alternative's node implements it. Areas NEST and VCON name it.
type EdgeTypeSpecification interface {
	ElementTypeSpecification
	isEdgeTypeSpecification()
}
