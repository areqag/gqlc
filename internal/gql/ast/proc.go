package ast

// Area PROC, bead gqlc-ie2fj.6.2.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area PROC owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area PROC adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// ProcedureSpecification is a <procedure specification>. Each of its three ISO
// alternatives, the catalog-modifying, data-modifying and query procedure
// specifications, is a <procedure body>; ISO tells them apart by what the body
// contains, not by how it is spelled, so the tree holds the body alone.
type ProcedureSpecification struct {
	Pos
	Body *ProcedureBody
}

// ProcedureBody is a <procedure body>. Its <binding variable definition block>
// is not written yet.
type ProcedureBody struct {
	Pos
	AtSchema   *AtSchemaClause
	Statements *StatementBlock
}

// StatementBlock is a <statement block>: a statement, then each <next
// statement> in order.
type StatementBlock struct {
	Pos
	First Statement
	Next  []*NextStatement
}

// NextStatement is a <next statement>.
type NextStatement struct {
	Pos
	Yield     *YieldClause
	Statement Statement
}

// Statement is a <statement>: a LinearCatalogModifyingStatement (area CAT), a
// LinearDataModifyingStatement (area DML) or a CompositeQueryStatement (area
// QLIN).
type Statement interface {
	Node
	isStatement()
}

// BindingTableExpression is a <binding table expression>, a choice: each
// alternative's node implements it. Area VEXP names it.
type BindingTableExpression interface {
	Node
	isBindingTableExpression()
}

// CurrentGraph is a <current graph>. Area STMT names it.
type CurrentGraph struct {
	Pos
}

// NestedDataModifyingProcedureSpecification is a <nested data-modifying
// procedure specification>. Area DML names it.
type NestedDataModifyingProcedureSpecification struct {
	Pos
}

// NestedProcedureSpecification is a <nested procedure specification>. Area QRES
// names it.
type NestedProcedureSpecification struct {
	Pos
}

// NestedQuerySpecification is a <nested query specification>. Areas PRED, QLIN,
// QRES and VEXP name it.
type NestedQuerySpecification struct {
	Pos
}

// ObjectExpressionPrimary is an <object expression primary>, a choice: each
// alternative's node implements it. Area STMT names it.
type ObjectExpressionPrimary interface {
	BindingTableExpression
	GraphExpression
	isObjectExpressionPrimary()
}

// OptTypedBindingTableInitializer is an <opt typed binding table initializer>.
// Area PROG names it.
type OptTypedBindingTableInitializer struct {
	Pos
}

// OptTypedGraphInitializer is an <opt typed graph initializer>. Area PROG names
// it.
type OptTypedGraphInitializer struct {
	Pos
}

// OptTypedValueInitializer is an <opt typed value initializer>. Area PROG names
// it.
type OptTypedValueInitializer struct {
	Pos
}

// ValueVariableDefinition is a <value variable definition>. Area QLIN names it.
type ValueVariableDefinition struct {
	Pos
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*CompositeQueryStatement) isStatement()                      {}
func (*ElementIDFunction) isBindingTableExpression()               {}
func (*ElementIDFunction) isObjectExpressionPrimary()              {}
func (*LinearCatalogModifyingStatement) isStatement()              {}
func (*ListValueConstructor) isBindingTableExpression()            {}
func (*ListValueConstructor) isObjectExpressionPrimary()           {}
func (*NestedDataModifyingProcedureSpecification) isStatement()    {}
func (*PathValueConstructor) isBindingTableExpression()            {}
func (*PathValueConstructor) isObjectExpressionPrimary()           {}
func (*PropertyReference) isBindingTableExpression()               {}
func (*PropertyReference) isObjectExpressionPrimary()              {}
func (*RecordConstructor) isBindingTableExpression()               {}
func (*RecordConstructor) isObjectExpressionPrimary()              {}
func (*ReferenceParameterSpecification) isBindingTableExpression() {}
