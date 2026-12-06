package ast

// Area PROC, bead gqlc-ie2fj.6.2: procedure specifications, the procedure
// body, binding variable definitions, statement blocks, and the binding table
// and object expressions.

// ProcedureSpecification is a <procedure specification>. Each of its three ISO
// alternatives, the catalog-modifying, data-modifying and query procedure
// specifications, is a <procedure body>; ISO tells them apart by what the body
// contains, not by how it is spelled, so the tree holds the body alone.
type ProcedureSpecification struct {
	Pos
	Body *ProcedureBody
}

// CatalogModifyingProcedureSpecification is a <catalog-modifying procedure
// specification>, which is a <procedure body>.
type CatalogModifyingProcedureSpecification struct {
	Pos
	Body *ProcedureBody
}

// DataModifyingProcedureSpecification is a <data-modifying procedure
// specification>, which is a <procedure body>.
type DataModifyingProcedureSpecification struct {
	Pos
	Body *ProcedureBody
}

// QuerySpecification is a <query specification>, which is a <procedure body>.
type QuerySpecification struct {
	Pos
	Body *ProcedureBody
}

// NestedProcedureSpecification is a <nested procedure specification>: a
// <procedure specification> in braces. Pos is the left brace's.
type NestedProcedureSpecification struct {
	Pos
	Procedure *ProcedureSpecification
}

// NestedDataModifyingProcedureSpecification is a <nested data-modifying
// procedure specification>: a <data-modifying procedure specification> in
// braces. Pos is the left brace's.
type NestedDataModifyingProcedureSpecification struct {
	Pos
	Procedure *DataModifyingProcedureSpecification
}

// NestedQuerySpecification is a <nested query specification>: a <query
// specification> in braces. Pos is the left brace's. It is also the node of a
// <nested binding table query specification>, which is one.
type NestedQuerySpecification struct {
	Pos
	Query *QuerySpecification
}

// ProcedureBody is a <procedure body>.
type ProcedureBody struct {
	Pos
	AtSchema   *AtSchemaClause
	Bindings   *BindingVariableDefinitionBlock
	Statements *StatementBlock
}

// BindingVariableDefinitionBlock is a <binding variable definition block>:
// each <binding variable definition> in order.
type BindingVariableDefinitionBlock struct {
	Pos
	Definitions []BindingVariableDefinition
}

// BindingVariableDefinition is a <binding variable definition>: a
// GraphVariableDefinition, a BindingTableVariableDefinition or a
// ValueVariableDefinition.
type BindingVariableDefinition interface {
	Node
	isBindingVariableDefinition()
}

// GraphVariableDefinition is a <graph variable definition>. Property says
// whether it opens with PROPERTY GRAPH rather than GRAPH alone.
type GraphVariableDefinition struct {
	Pos
	Property    bool
	Variable    *Identifier
	Initializer *OptTypedGraphInitializer
}

// OptTypedGraphInitializer is an <opt typed graph initializer>. Typed is set
// only when the type is introduced by a <typed>, and Type only when there is a
// type.
type OptTypedGraphInitializer struct {
	Pos
	Typed       *Typed
	Type        GraphReferenceValueType
	Initializer *GraphInitializer
}

// GraphInitializer is a <graph initializer>: = and a <graph expression>.
type GraphInitializer struct {
	Pos
	Expression GraphExpression
}

// BindingTableVariableDefinition is a <binding table variable definition>.
// Binding says whether it opens with BINDING TABLE rather than TABLE alone.
type BindingTableVariableDefinition struct {
	Pos
	Binding     bool
	Variable    *Identifier
	Initializer *OptTypedBindingTableInitializer
}

// OptTypedBindingTableInitializer is an <opt typed binding table
// initializer>, shaped as OptTypedGraphInitializer is.
type OptTypedBindingTableInitializer struct {
	Pos
	Typed       *Typed
	Type        *BindingTableReferenceValueType
	Initializer *BindingTableInitializer
}

// BindingTableInitializer is a <binding table initializer>: = and a <binding
// table expression>.
type BindingTableInitializer struct {
	Pos
	Expression BindingTableExpression
}

// ValueVariableDefinition is a <value variable definition>. Area QLIN names
// it.
type ValueVariableDefinition struct {
	Pos
	Variable    *Identifier
	Initializer *OptTypedValueInitializer
}

// OptTypedValueInitializer is an <opt typed value initializer>, shaped as
// OptTypedGraphInitializer is.
type OptTypedValueInitializer struct {
	Pos
	Typed       *Typed
	Type        ValueType
	Initializer *ValueInitializer
}

// ValueInitializer is a <value initializer>: = and a <value expression>.
type ValueInitializer struct {
	Pos
	Expression ValueExpression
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

// BindingTableExpression is a <binding table expression>: a
// NestedQuerySpecification (its <nested binding table query specification>),
// an ObjectExpressionPrimary, a BindingTableReference (area CAT), or an
// Identifier (its <object name or binding variable>).
type BindingTableExpression interface {
	Node
	isBindingTableExpression()
}

// CurrentGraph is a <current graph>. Property says whether it is spelled
// CURRENT_PROPERTY_GRAPH rather than CURRENT_GRAPH.
type CurrentGraph struct {
	Pos
	Property bool
}

// ObjectExpressionPrimary is an <object expression primary>: a
// VariablePrimary, a ParenthesizedObjectExpression, or a
// NonParenthesizedValueExpressionPrimarySpecialCase (area VEXP).
type ObjectExpressionPrimary interface {
	BindingTableExpression
	GraphExpression
	isObjectExpressionPrimary()
}

// VariablePrimary is the alternative of <object expression primary> that is
// VARIABLE and a <value expression primary>. Pos is VARIABLE's.
type VariablePrimary struct {
	Pos
	Primary ValueExpression
}

// ParenthesizedObjectExpression is the alternative of <object expression
// primary> that is a <parenthesized value expression>. Pos is the left
// parenthesis's, and Expression the value expression inside.
type ParenthesizedObjectExpression struct {
	Pos
	Expression ValueExpression
}

func (*GraphVariableDefinition) isBindingVariableDefinition()        {}
func (*BindingTableVariableDefinition) isBindingVariableDefinition() {}
func (*ValueVariableDefinition) isBindingVariableDefinition()        {}
func (*NestedQuerySpecification) isBindingTableExpression()          {}
func (*VariablePrimary) isBindingTableExpression()                   {}
func (*VariablePrimary) isObjectExpressionPrimary()                  {}
func (*ParenthesizedObjectExpression) isBindingTableExpression()     {}
func (*ParenthesizedObjectExpression) isObjectExpressionPrimary()    {}

// ObjectExpressionPrimary embeds area STMT's GraphExpression, so each of this
// area's alternatives of it is a graph expression too. Their markers for it sit
// beside their types rather than in stmt.go, so that this area does not edit
// area STMT's file.
func (*VariablePrimary) isGraphExpression()               {}
func (*ParenthesizedObjectExpression) isGraphExpression() {}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*CompositeQueryStatement) isStatement()                      {}
func (*ElementIDFunction) isBindingTableExpression()               {}
func (*ElementIDFunction) isObjectExpressionPrimary()              {}
func (*Identifier) isBindingTableExpression()                      {}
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
