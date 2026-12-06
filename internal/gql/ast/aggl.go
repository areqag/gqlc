package ast

// Area AGGL, bead gqlc-ie2fj.6.11.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area AGGL owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area AGGL adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// AggregateFunction is an <aggregate function>, a choice: each alternative's
// node implements it. Area VEXP names it.
type AggregateFunction interface {
	NonParenthesizedValueExpressionPrimarySpecialCase
	isAggregateFunction()
}

// BindingVariableReference is a <binding variable reference>. Areas DML, LBLQ,
// QLIN, QRES and VEXP name it.
type BindingVariableReference struct {
	Pos
}

// ElementIDFunction is an <element_id function>. Area VEXP names it.
type ElementIDFunction struct {
	Pos
}

// ListValueConstructor is a <list value constructor>. Area VEXP names it.
type ListValueConstructor struct {
	Pos
}

// ListValueConstructorByEnumeration is a <list value constructor by
// enumeration>. Area LIT names it.
type ListValueConstructorByEnumeration struct {
	Pos
}

// PathValueConstructor is a <path value constructor>. Area VEXP names it.
type PathValueConstructor struct {
	Pos
}

// PropertyReference is a <property reference>. Area VEXP names it.
type PropertyReference struct {
	Pos
}

// PropertySource is a <property source>, a choice: each alternative's node
// implements it. Its alternatives include nodes of area VEXP.
type PropertySource interface {
	Node
	isPropertySource()
}

// RecordConstructor is a <record constructor>. Areas LIT, TEMP and VEXP name
// it.
type RecordConstructor struct {
	Pos
}

// SetQuantifier is a <set quantifier>. Areas QLIN and QRES name it.
type SetQuantifier struct {
	Pos
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*RecordExpression) isPropertySource() {}
