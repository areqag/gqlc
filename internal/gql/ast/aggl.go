package ast

// Area AGGL, bead gqlc-ie2fj.6.11: aggregate functions, <element_id
// function>, <property reference>, <binding variable reference>, and the path,
// list and record values.
//
// A production that is a value expression at one operator level, such as
// <list value expression> or <path value primary>, has no node of its own:
// the parser reads it with the expression engine, which builds the operators'
// nodes (expr.go), so its node is whatever that reading built.

// AggregateFunction is an <aggregate function>, a choice: each alternative's
// node implements it. Area VEXP names it.
type AggregateFunction interface {
	NonParenthesizedValueExpressionPrimarySpecialCase
	isAggregateFunction()
}

// CountAll is the <aggregate function> alternative COUNT(*).
type CountAll struct {
	Pos
}

// GeneralSetFunction is a <general set function>: a set function type applied
// to a value expression, such as AVG(DISTINCT n.age).
type GeneralSetFunction struct {
	Pos
	Type       *GeneralSetFunctionType
	Quantifier *SetQuantifier
	Operand    ValueExpression
}

// GeneralSetFunctionType is a <general set function type>. Keyword is the
// function's name in upper case: AVG, COUNT, MAX, MIN, SUM, COLLECT_LIST,
// STDDEV_SAMP or STDDEV_POP.
type GeneralSetFunctionType struct {
	Pos
	Keyword string
}

// BinarySetFunction is a <binary set function>, such as
// PERCENTILE_CONT(n.age, 0.5).
type BinarySetFunction struct {
	Pos
	Type        *BinarySetFunctionType
	Dependent   *DependentValueExpression
	Independent ValueExpression
}

// BinarySetFunctionType is a <binary set function type>. Keyword is
// PERCENTILE_CONT or PERCENTILE_DISC.
type BinarySetFunctionType struct {
	Pos
	Keyword string
}

// DependentValueExpression is a <dependent value expression>: the first
// argument of a binary set function, with its optional set quantifier.
type DependentValueExpression struct {
	Pos
	Quantifier *SetQuantifier
	Expression ValueExpression
}

// SetQuantifier is a <set quantifier>. Keyword is DISTINCT or ALL. Areas QLIN
// and QRES name it.
type SetQuantifier struct {
	Pos
	Keyword string
}

// BindingVariableReference is a <binding variable reference>. Areas DML, LBLQ,
// QLIN, QRES and VEXP name it.
type BindingVariableReference struct {
	Pos
	Variable *Identifier
}

// ElementIDFunction is an <element_id function>. Area VEXP names it.
type ElementIDFunction struct {
	Pos
	Variable *ElementVariableReference
}

// PropertyReference is a <property reference>: Source . Name. Source is the
// <property source>, a node or edge reference value expression or a record
// expression, each of which is a <value expression primary>, so Source is the
// node of whatever primary the parser read there; a.b.c is (a.b).c. Area VEXP
// names it.
type PropertyReference struct {
	Pos
	Source ValueExpression
	Name   *Identifier
}

// PathValueConstructor is a <path value constructor>. Area VEXP names it.
type PathValueConstructor struct {
	Pos
	ByEnumeration *PathValueConstructorByEnumeration
}

// PathValueConstructorByEnumeration is a <path value constructor by
// enumeration>: PATH [ a, e, b ].
type PathValueConstructorByEnumeration struct {
	Pos
	Elements *PathElementList
}

// PathElementList is a <path element list>: a node reference value
// expression, then a step for each edge and the node it reaches.
type PathElementList struct {
	Pos
	Start ValueExpression
	Steps []*PathElementListStep
}

// PathElementListStep is a <path element list step>: , edge , node.
type PathElementListStep struct {
	Pos
	Edge ValueExpression
	Node ValueExpression
}

// ListValueFunction is a <list value function>, a choice: each alternative's
// node implements it.
type ListValueFunction interface {
	ValueExpression
	isListValueFunction()
}

// TrimListFunction is a <trim list function>: TRIM(list, count).
type TrimListFunction struct {
	Pos
	List  ValueExpression
	Count ValueExpression
}

// ElementsFunction is an <elements function>: ELEMENTS(path).
type ElementsFunction struct {
	Pos
	Path ValueExpression
}

// ListValueConstructor is a <list value constructor>. Area VEXP names it.
type ListValueConstructor struct {
	Pos
	ByEnumeration *ListValueConstructorByEnumeration
}

// ListValueConstructorByEnumeration is a <list value constructor by
// enumeration>: an optional list value type name, then the elements between
// brackets. Area LIT names it.
type ListValueConstructorByEnumeration struct {
	Pos
	TypeName *ListValueTypeName
	Elements *ListElementList
}

// ListElementList is a <list element list>. Each element is a <list element>,
// which is a <value expression>.
type ListElementList struct {
	Pos
	Elements []ValueExpression
}

// RecordConstructor is a <record constructor>. Record says whether the
// keyword RECORD was written. Areas LIT, TEMP and VEXP name it.
type RecordConstructor struct {
	Pos
	Record bool
	Fields *FieldsSpecification
}

// FieldsSpecification is a <fields specification>: braces around an optional
// field list.
type FieldsSpecification struct {
	Pos
	Fields *FieldList
}

// FieldList is a <field list>.
type FieldList struct {
	Pos
	Fields []*Field
}

// Field is a <field>: name : value.
type Field struct {
	Pos
	Name  *Identifier
	Value ValueExpression
}

func (*CountAll) isBindingTableExpression()                                      {}
func (*CountAll) isGraphExpression()                                             {}
func (*CountAll) isAggregateFunction()                                           {}
func (*CountAll) isNonParenthesizedValueExpressionPrimarySpecialCase()           {}
func (*CountAll) isObjectExpressionPrimary()                                     {}
func (*CountAll) isValueExpression()                                             {}
func (*GeneralSetFunction) isBindingTableExpression()                            {}
func (*GeneralSetFunction) isGraphExpression()                                   {}
func (*GeneralSetFunction) isAggregateFunction()                                 {}
func (*GeneralSetFunction) isNonParenthesizedValueExpressionPrimarySpecialCase() {}
func (*GeneralSetFunction) isObjectExpressionPrimary()                           {}
func (*GeneralSetFunction) isValueExpression()                                   {}
func (*BinarySetFunction) isBindingTableExpression()                             {}
func (*BinarySetFunction) isGraphExpression()                                    {}
func (*BinarySetFunction) isAggregateFunction()                                  {}
func (*BinarySetFunction) isNonParenthesizedValueExpressionPrimarySpecialCase()  {}
func (*BinarySetFunction) isObjectExpressionPrimary()                            {}
func (*BinarySetFunction) isValueExpression()                                    {}
func (*TrimListFunction) isListValueFunction()                                   {}
func (*TrimListFunction) isValueExpression()                                     {}
func (*ElementsFunction) isListValueFunction()                                   {}
func (*ElementsFunction) isValueExpression()                                     {}
