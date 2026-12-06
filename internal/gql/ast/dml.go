package ast

import "strconv"

// Area DML, bead gqlc-ie2fj.6.4: the data-modifying statements, INSERT, SET,
// REMOVE and DELETE, the linear statements that carry them, and the insert
// graph pattern.

// LinearDataModifyingStatement is a <linear data-modifying statement>: a
// FocusedLinearDataModifyingStatement or an
// AmbientLinearDataModifyingStatement.
type LinearDataModifyingStatement interface {
	Statement
	isLinearDataModifyingStatement()
}

// FocusedLinearDataModifyingStatement is a <focused linear data-modifying
// statement>, one that opens with a <use graph clause>: a
// FocusedLinearDataModifyingStatementBody or a
// FocusedNestedDataModifyingProcedureSpecification.
type FocusedLinearDataModifyingStatement interface {
	LinearDataModifyingStatement
	isFocusedLinearDataModifyingStatement()
}

// AmbientLinearDataModifyingStatement is an <ambient linear data-modifying
// statement>, one that works on the current graph: an
// AmbientLinearDataModifyingStatementBody or a
// NestedDataModifyingProcedureSpecification (area PROC).
type AmbientLinearDataModifyingStatement interface {
	LinearDataModifyingStatement
	isAmbientLinearDataModifyingStatement()
}

// FocusedLinearDataModifyingStatementBody is a <focused linear data-modifying
// statement body>: a <use graph clause>, the statements, and the <primitive
// result statement> when there is one.
type FocusedLinearDataModifyingStatementBody struct {
	Pos
	UseGraph   *UseGraphClause
	Statements *SimpleLinearDataAccessingStatement
	Result     PrimitiveResultStatement
}

// FocusedNestedDataModifyingProcedureSpecification is a <focused nested
// data-modifying procedure specification>: a <use graph clause> and a braced
// procedure.
type FocusedNestedDataModifyingProcedureSpecification struct {
	Pos
	UseGraph  *UseGraphClause
	Procedure *NestedDataModifyingProcedureSpecification
}

// AmbientLinearDataModifyingStatementBody is an <ambient linear data-modifying
// statement body>: the statements, and the <primitive result statement> when
// there is one.
type AmbientLinearDataModifyingStatementBody struct {
	Pos
	Statements *SimpleLinearDataAccessingStatement
	Result     PrimitiveResultStatement
}

// SimpleLinearDataAccessingStatement is a <simple linear data-accessing
// statement>: one or more statements, in order.
type SimpleLinearDataAccessingStatement struct {
	Pos
	Statements []SimpleDataAccessingStatement
}

// SimpleDataAccessingStatement is a <simple data-accessing statement>: a
// SimpleQueryStatement (area QLIN) or a SimpleDataModifyingStatement.
type SimpleDataAccessingStatement interface {
	Node
	isSimpleDataAccessingStatement()
}

// SimpleDataModifyingStatement is a <simple data-modifying statement>: a
// PrimitiveDataModifyingStatement or a CallDataModifyingProcedureStatement.
type SimpleDataModifyingStatement interface {
	SimpleDataAccessingStatement
	isSimpleDataModifyingStatement()
}

// PrimitiveDataModifyingStatement is a <primitive data-modifying statement>:
// an InsertStatement, SetStatement, RemoveStatement or DeleteStatement.
type PrimitiveDataModifyingStatement interface {
	SimpleDataModifyingStatement
	isPrimitiveDataModifyingStatement()
}

// CallDataModifyingProcedureStatement is a <call data-modifying procedure
// statement>, which is a <call procedure statement>. The parser takes every
// CALL inside a linear data-modifying statement as this one rather than as a
// <call query statement>: the two are spelled alike, and ISO tells them apart
// by what the procedure does, which is not syntax.
type CallDataModifyingProcedureStatement struct {
	Pos
	Call *CallProcedureStatement
}

// InsertStatement is an <insert statement>: INSERT and an <insert graph
// pattern>.
type InsertStatement struct {
	Pos
	Pattern *InsertGraphPattern
}

// InsertGraphPattern is an <insert graph pattern>, which is an <insert path
// pattern list>: its paths, in order. It is the node of both productions.
type InsertGraphPattern struct {
	Pos
	Paths []*InsertPathPattern
}

// InsertPathPattern is an <insert path pattern>: nodes joined by edges.
// Edges[i] joins Nodes[i] to Nodes[i+1], so there is always one more node
// than there are edges.
type InsertPathPattern struct {
	Pos
	Nodes []*InsertNodePattern
	Edges []InsertEdgePattern
}

// InsertNodePattern is an <insert node pattern>: ( and ), and the filler
// between them when there is one.
type InsertNodePattern struct {
	Pos
	Filler *InsertElementPatternFiller
}

// InsertEdgePattern is an <insert edge pattern>: an InsertEdgePointingLeft,
// InsertEdgePointingRight or InsertEdgeUndirected.
type InsertEdgePattern interface {
	Node
	isInsertEdgePattern()
}

// InsertEdgePointingLeft is an <insert edge pointing left>: <-[ and ]-, and
// the filler between them when there is one.
type InsertEdgePointingLeft struct {
	Pos
	Filler *InsertElementPatternFiller
}

// InsertEdgePointingRight is an <insert edge pointing right>: -[ and ]->, and
// the filler between them when there is one.
type InsertEdgePointingRight struct {
	Pos
	Filler *InsertElementPatternFiller
}

// InsertEdgeUndirected is an <insert edge undirected>: ~[ and ]~, and the
// filler between them when there is one.
type InsertEdgeUndirected struct {
	Pos
	Filler *InsertElementPatternFiller
}

// InsertElementPatternFiller is an <insert element pattern filler>: an element
// variable, labels and properties, or both. At least one is set.
type InsertElementPatternFiller struct {
	Pos
	Variable            *ElementVariableDeclaration
	LabelsAndProperties *LabelAndPropertySetSpecification
}

// LabelAndPropertySetSpecification is a <label and property set
// specification>: labels after an <is or colon>, properties in braces, or
// both. Labels is set exactly when IsOrColon is, and at least one of Labels and
// Properties is.
type LabelAndPropertySetSpecification struct {
	Pos
	IsOrColon  *IsOrColon
	Labels     *LabelSetSpecification
	Properties *ElementPropertySpecification
}

// SetStatement is a <set statement>: SET and a <set item list>.
type SetStatement struct {
	Pos
	Items *SetItemList
}

// SetItemList is a <set item list>: its items, in order.
type SetItemList struct {
	Pos
	Items []SetItem
}

// SetItem is a <set item>: a SetPropertyItem, SetAllPropertiesItem or
// SetLabelItem.
type SetItem interface {
	Node
	isSetItem()
}

// SetPropertyItem is a <set property item>: variable.property = value.
type SetPropertyItem struct {
	Pos
	Variable *BindingVariableReference
	Property *Identifier
	Value    ValueExpression
}

// SetAllPropertiesItem is a <set all properties item>: variable = { ... }.
// Properties is nil for empty braces.
type SetAllPropertiesItem struct {
	Pos
	Variable   *BindingVariableReference
	Properties *PropertyKeyValuePairList
}

// SetLabelItem is a <set label item>: variable IS label, or variable:label.
type SetLabelItem struct {
	Pos
	Variable  *BindingVariableReference
	IsOrColon *IsOrColon
	Label     *Identifier
}

// RemoveStatement is a <remove statement>: REMOVE and a <remove item list>.
type RemoveStatement struct {
	Pos
	Items *RemoveItemList
}

// RemoveItemList is a <remove item list>: its items, in order.
type RemoveItemList struct {
	Pos
	Items []RemoveItem
}

// RemoveItem is a <remove item>: a RemovePropertyItem or RemoveLabelItem.
type RemoveItem interface {
	Node
	isRemoveItem()
}

// RemovePropertyItem is a <remove property item>: variable.property.
type RemovePropertyItem struct {
	Pos
	Variable *BindingVariableReference
	Property *Identifier
}

// RemoveLabelItem is a <remove label item>: variable IS label, or
// variable:label.
type RemoveLabelItem struct {
	Pos
	Variable  *BindingVariableReference
	IsOrColon *IsOrColon
	Label     *Identifier
}

// DeleteMode is the keyword before DELETE in a <delete statement>, or the zero
// DeleteMode when there is none.
type DeleteMode int

// The keywords a <delete statement> may open with.
const (
	// DetachDelete is DETACH DELETE.
	DetachDelete DeleteMode = iota + 1
	// NodetachDelete is NODETACH DELETE.
	NodetachDelete
)

// String spells the keyword.
func (m DeleteMode) String() string {
	switch m {
	case DetachDelete:
		return "DETACH"
	case NodetachDelete:
		return "NODETACH"
	}
	return "DeleteMode(" + strconv.Itoa(int(m)) + ")"
}

// DeleteStatement is a <delete statement>: DELETE and a <delete item list>,
// after DETACH or NODETACH when Mode is set.
type DeleteStatement struct {
	Pos
	Mode  DeleteMode
	Items *DeleteItemList
}

// DeleteItemList is a <delete item list>: its items, in order.
type DeleteItemList struct {
	Pos
	Items []*DeleteItem
}

// DeleteItem is a <delete item>, which is a <value expression>.
type DeleteItem struct {
	Pos
	Value ValueExpression
}

func (*FocusedLinearDataModifyingStatementBody) isStatement()                                    {}
func (*FocusedLinearDataModifyingStatementBody) isLinearDataModifyingStatement()                 {}
func (*FocusedLinearDataModifyingStatementBody) isFocusedLinearDataModifyingStatement()          {}
func (*FocusedNestedDataModifyingProcedureSpecification) isStatement()                           {}
func (*FocusedNestedDataModifyingProcedureSpecification) isLinearDataModifyingStatement()        {}
func (*FocusedNestedDataModifyingProcedureSpecification) isFocusedLinearDataModifyingStatement() {}

func (*AmbientLinearDataModifyingStatementBody) isStatement()                           {}
func (*AmbientLinearDataModifyingStatementBody) isLinearDataModifyingStatement()        {}
func (*AmbientLinearDataModifyingStatementBody) isAmbientLinearDataModifyingStatement() {}

func (*CallDataModifyingProcedureStatement) isSimpleDataAccessingStatement() {}
func (*CallDataModifyingProcedureStatement) isSimpleDataModifyingStatement() {}

func (*InsertStatement) isSimpleDataAccessingStatement()    {}
func (*InsertStatement) isSimpleDataModifyingStatement()    {}
func (*InsertStatement) isPrimitiveDataModifyingStatement() {}
func (*SetStatement) isSimpleDataAccessingStatement()       {}
func (*SetStatement) isSimpleDataModifyingStatement()       {}
func (*SetStatement) isPrimitiveDataModifyingStatement()    {}
func (*RemoveStatement) isSimpleDataAccessingStatement()    {}
func (*RemoveStatement) isSimpleDataModifyingStatement()    {}
func (*RemoveStatement) isPrimitiveDataModifyingStatement() {}
func (*DeleteStatement) isSimpleDataAccessingStatement()    {}
func (*DeleteStatement) isSimpleDataModifyingStatement()    {}
func (*DeleteStatement) isPrimitiveDataModifyingStatement() {}

func (*InsertEdgePointingLeft) isInsertEdgePattern()  {}
func (*InsertEdgePointingRight) isInsertEdgePattern() {}
func (*InsertEdgeUndirected) isInsertEdgePattern()    {}

func (*SetPropertyItem) isSetItem()       {}
func (*SetAllPropertiesItem) isSetItem()  {}
func (*SetLabelItem) isSetItem()          {}
func (*RemovePropertyItem) isRemoveItem() {}
func (*RemoveLabelItem) isRemoveItem()    {}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*NestedDataModifyingProcedureSpecification) isAmbientLinearDataModifyingStatement() {}
func (*NestedDataModifyingProcedureSpecification) isLinearDataModifyingStatement()        {}
