package ast

// Area VCON, bead gqlc-ie2fj.2.8.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area VCON owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area VCON adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// BindingTableReferenceValueType is a <binding table reference value type>.
// Area PROC names it.
type BindingTableReferenceValueType struct {
	Pos
}

// ConstructedValueType is a <constructed value type>, a choice: each
// alternative's node implements it. Area VPRE names it.
type ConstructedValueType interface {
	ValueType
	isConstructedValueType()
}

// DynamicUnionType is a <dynamic union type>, a choice: each alternative's node
// implements it. Area VPRE names it.
type DynamicUnionType interface {
	ValueType
	isDynamicUnionType()
}

// GraphReferenceValueType is a <graph reference value type>, a choice: each
// alternative's node implements it. Area PROC names it.
type GraphReferenceValueType interface {
	ReferenceValueType
	isGraphReferenceValueType()
}

// ListValueTypeName is a <list value type name>. Area AGGL names it.
type ListValueTypeName struct {
	Pos
}

// ReferenceValueType is a <reference value type>, a choice: each alternative's
// node implements it. Area VPRE names it.
type ReferenceValueType interface {
	PredefinedType
	isReferenceValueType()
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*BindingTableReferenceValueType) isReferenceValueType() {}
