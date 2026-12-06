package ast

// Area BNUM, bead gqlc-ie2fj.6.12.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area BNUM owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area BNUM adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// CardinalityExpressionArgument is a <cardinality expression argument>, a
// choice: each alternative's node implements it. Its alternatives include nodes
// of area AGGL and VEXP.
type CardinalityExpressionArgument interface {
	Node
	isCardinalityExpressionArgument()
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*RecordExpression) isCardinalityExpressionArgument() {}
