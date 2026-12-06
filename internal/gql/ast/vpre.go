package ast

// Area VPRE, bead gqlc-ie2fj.2.7.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area VPRE owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area VPRE adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// MaxLength is a <max length>. Area VCON names it.
type MaxLength struct {
	Pos
}

// NotNull is a <not null>. Area VCON names it.
type NotNull struct {
	Pos
}

// PredefinedType is a <predefined type>, a choice: each alternative's node
// implements it. Its alternatives include nodes of area VCON.
type PredefinedType interface {
	ValueType
	isPredefinedType()
}

// TemporalDurationQualifier is a <temporal duration qualifier>. Area TEMP names
// it.
type TemporalDurationQualifier struct {
	Pos
}

// ValueType is a <value type>, a choice: each alternative's node implements it.
// Areas LABEL, PRED, PROC, VCON and VEXP name it.
type ValueType interface {
	Node
	isValueType()
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*BindingTableReferenceValueType) isPredefinedType() {}
func (*BindingTableReferenceValueType) isValueType()      {}
