package ast

// Area PAT, bead gqlc-ie2fj.6.7.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area PAT owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area PAT adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// ElementPropertySpecification is an <element property specification>. Area DML
// names it.
type ElementPropertySpecification struct {
	Pos
}

// ElementVariableDeclaration is an <element variable declaration>. Area DML
// names it.
type ElementVariableDeclaration struct {
	Pos
}

// GraphPattern is a <graph pattern>. Areas PRED and QRES name it.
type GraphPattern struct {
	Pos
}

// PathPrimary is a <path primary>, a choice: each alternative's node implements
// it. Its alternatives include nodes of area LBLQ.
type PathPrimary interface {
	Node
	isPathPrimary()
}

// PropertyKeyValuePairList is a <property key value pair list>. Area DML names
// it.
type PropertyKeyValuePairList struct {
	Pos
}
