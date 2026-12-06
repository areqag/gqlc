package ast

// Area DML, bead gqlc-ie2fj.6.4.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area DML owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area DML adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// AmbientLinearDataModifyingStatement is an <ambient linear data-modifying
// statement>, a choice: each alternative's node implements it. Its alternatives
// include nodes of area PROC.
type AmbientLinearDataModifyingStatement interface {
	LinearDataModifyingStatement
	isAmbientLinearDataModifyingStatement()
}

// LinearDataModifyingStatement is a <linear data-modifying statement>, a
// choice: each alternative's node implements it. Area PROC names it.
type LinearDataModifyingStatement interface {
	Statement
	isLinearDataModifyingStatement()
}

// SimpleDataAccessingStatement is a <simple data-accessing statement>, a
// choice: each alternative's node implements it. Its alternatives include nodes
// of area QLIN.
type SimpleDataAccessingStatement interface {
	Node
	isSimpleDataAccessingStatement()
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*NestedDataModifyingProcedureSpecification) isAmbientLinearDataModifyingStatement() {}
func (*NestedDataModifyingProcedureSpecification) isLinearDataModifyingStatement()        {}
