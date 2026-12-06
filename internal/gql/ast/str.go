package ast

// Area STR, bead gqlc-ie2fj.6.13.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area STR owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area STR adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// NormalForm is a <normal form>. Area PRED names it.
type NormalForm struct {
	Pos
}
