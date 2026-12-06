package ast

// Area LABEL, bead gqlc-ie2fj.2.6.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area LABEL owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area LABEL adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// IsOrColon is an <is or colon>. Areas DML and PAT name it.
type IsOrColon struct {
	Pos
}

// LabelSetPhrase is a <label set phrase>, a choice: each alternative's node
// implements it. Areas EDGE and NODE name it.
type LabelSetPhrase interface {
	Node
	isLabelSetPhrase()
}

// LabelSetSpecification is a <label set specification>. Area DML names it.
type LabelSetSpecification struct {
	Pos
}

// PropertyTypesSpecification is a <property types specification>. Areas EDGE
// and NODE name it.
type PropertyTypesSpecification struct {
	Pos
}
