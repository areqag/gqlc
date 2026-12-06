package ast

// Area NODE, bead gqlc-ie2fj.2.4.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area NODE owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area NODE adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// NodeSynonym is a <node synonym>. Area VCON names it.
type NodeSynonym struct {
	Pos
}

// NodeTypeFiller is a <node type filler>, a choice: each alternative's node
// implements it. Area EDGE names it.
type NodeTypeFiller interface {
	Node
	isNodeTypeFiller()
}

// NodeTypeSpecification is a <node type specification>, a choice: each
// alternative's node implements it. Areas NEST and VCON name it.
type NodeTypeSpecification interface {
	ElementTypeSpecification
	isNodeTypeSpecification()
}
