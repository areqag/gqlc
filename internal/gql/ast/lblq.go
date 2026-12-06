package ast

// Area LBLQ, bead gqlc-ie2fj.6.8.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area LBLQ owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area LBLQ adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// ElementVariableReference is an <element variable reference>. Areas AGGL,
// PRED, QRES and VEXP name it.
type ElementVariableReference struct {
	Pos
}

// GraphPatternQuantifier is a <graph pattern quantifier>, a choice: each
// alternative's node implements it. Area PAT names it.
type GraphPatternQuantifier interface {
	Node
	isGraphPatternQuantifier()
}

// LabelExpression is a <label expression>, a choice: each alternative's node
// implements it. Areas PAT and PRED name it.
type LabelExpression interface {
	Node
	isLabelExpression()
}

// PathVariableReference is a <path variable reference>. Area QRES names it.
type PathVariableReference struct {
	Pos
}

// SimplifiedPathPatternExpression is a <simplified path pattern expression>, a
// choice: each alternative's node implements it. Area PAT names it.
type SimplifiedPathPatternExpression interface {
	PathPrimary
	isSimplifiedPathPatternExpression()
}
