package ast

// Area VCON, bead gqlc-ie2fj.2.8: the constructed value types (path, list and
// record), the dynamic union types, the reference value types, and the
// binding table type, of ISO 18.8 and 18.9.
//
// A NotNull field is the optional <not null> that ends most of these types;
// nil when the source does not write it.
//
// Marker methods. The marker that makes an alternative satisfy an interface
// of this area lives beside the alternative. The markers an alternative here
// inherits from area VPRE's interfaces, ValueType and PredefinedType, live
// here too, below the types: they are markers of this area's own types, and
// keeping them here means area VCON edits no other area's file. The two the
// foundation laid down for BindingTableReferenceValueType stay in vpre.go.

// ConstructedValueType is a <constructed value type>, a choice: each
// alternative's node implements it. Area VPRE names it.
type ConstructedValueType interface {
	ValueType
	isConstructedValueType()
}

// PathValueType is a <path value type>: PATH.
type PathValueType struct {
	Pos
	NotNull *NotNull
}

// ListValueType is a <list value type>. It is written in one of three forms:
// the name with the element type in angle brackets after it, as in
// LIST<INT>; the element type before the name, as in INT LIST, where Postfix
// is set; or the name alone, as in LIST, where ElementType is nil.
type ListValueType struct {
	Pos
	Name        *ListValueTypeName
	ElementType ValueType
	Postfix     bool
	MaxLength   *MaxLength
	NotNull     *NotNull
}

// ListValueTypeName is a <list value type name>: [ GROUP ] LIST or ARRAY.
// Area AGGL names it.
type ListValueTypeName struct {
	Pos
	Group   bool
	Synonym *ListValueTypeNameSynonym
}

// ListValueTypeNameSynonym is a <list value type name synonym>: Keyword is
// LIST or ARRAY, in upper case.
type ListValueTypeNameSynonym struct {
	Pos
	Keyword string
}

// RecordType is a <record type>. The open form is RECORD with no field types
// after it, optionally ANY RECORD, and leaves Fields nil. The closed form is
// a <field types specification>, optionally after RECORD.
type RecordType struct {
	Pos
	Any     bool
	Record  bool
	Fields  *FieldTypesSpecification
	NotNull *NotNull
}

// FieldTypesSpecification is a <field types specification>: a braced,
// possibly empty, field type list. List is nil for {}.
type FieldTypesSpecification struct {
	Pos
	List *FieldTypeList
}

// FieldTypeList is a <field type list>.
type FieldTypeList struct {
	Pos
	Fields []*FieldType
}

// FieldType is a <field type>: a field name, an optional <typed>, and the
// field's value type.
type FieldType struct {
	Pos
	Name  *Identifier
	Typed *Typed
	Type  ValueType
}

// DynamicUnionType is a <dynamic union type>, a choice: each alternative's node
// implements it. Area VPRE names it.
type DynamicUnionType interface {
	ValueType
	isDynamicUnionType()
}

// OpenDynamicUnionType is an <open dynamic union type>: ANY [ VALUE ].
type OpenDynamicUnionType struct {
	Pos
	Value   bool
	NotNull *NotNull
}

// DynamicPropertyValueType is a <dynamic property value type>: [ ANY ]
// PROPERTY VALUE.
type DynamicPropertyValueType struct {
	Pos
	Any     bool
	NotNull *NotNull
}

// ClosedDynamicUnionType is a <closed dynamic union type>. It is written
// either as ANY [ VALUE ] with its component types in angle brackets, where
// Angled is set, or as the bare component types joined by vertical bars, as
// in INT | STRING.
type ClosedDynamicUnionType struct {
	Pos
	Angled     bool
	Value      bool
	Components *ComponentTypeList
}

// ComponentTypeList is a <component type list>. Each element is a <component
// type>, which is a <value type>.
type ComponentTypeList struct {
	Pos
	Types []ValueType
}

// ReferenceValueType is a <reference value type>, a choice: each alternative's
// node implements it. Area VPRE names it.
type ReferenceValueType interface {
	PredefinedType
	isReferenceValueType()
}

// GraphReferenceValueType is a <graph reference value type>, a choice: each
// alternative's node implements it. Area PROC names it.
type GraphReferenceValueType interface {
	ReferenceValueType
	isGraphReferenceValueType()
}

// OpenGraphReferenceValueType is an <open graph reference value type>: [ ANY ]
// [ PROPERTY ] GRAPH.
type OpenGraphReferenceValueType struct {
	Pos
	Any      bool
	Property bool
	NotNull  *NotNull
}

// ClosedGraphReferenceValueType is a <closed graph reference value type>:
// [ PROPERTY ] GRAPH and a nested graph type specification.
type ClosedGraphReferenceValueType struct {
	Pos
	Property bool
	Spec     *NestedGraphTypeSpecification
	NotNull  *NotNull
}

// BindingTableReferenceValueType is a <binding table reference value type>.
// Area PROC names it.
type BindingTableReferenceValueType struct {
	Pos
	Type    *BindingTableType
	NotNull *NotNull
}

// BindingTableType is a <binding table type>: [ BINDING ] TABLE and a field
// types specification.
type BindingTableType struct {
	Pos
	Binding bool
	Fields  *FieldTypesSpecification
}

// NodeReferenceValueType is a <node reference value type>, a choice: each
// alternative's node implements it.
type NodeReferenceValueType interface {
	ReferenceValueType
	isNodeReferenceValueType()
}

// OpenNodeReferenceValueType is an <open node reference value type>: [ ANY ]
// and a node synonym.
type OpenNodeReferenceValueType struct {
	Pos
	Any     bool
	Synonym *NodeSynonym
	NotNull *NotNull
}

// ClosedNodeReferenceValueType is a <closed node reference value type>: a node
// type specification.
type ClosedNodeReferenceValueType struct {
	Pos
	Spec    NodeTypeSpecification
	NotNull *NotNull
}

// EdgeReferenceValueType is an <edge reference value type>, a choice: each
// alternative's node implements it.
type EdgeReferenceValueType interface {
	ReferenceValueType
	isEdgeReferenceValueType()
}

// OpenEdgeReferenceValueType is an <open edge reference value type>: [ ANY ]
// and an edge synonym.
type OpenEdgeReferenceValueType struct {
	Pos
	Any     bool
	Synonym *EdgeSynonym
	NotNull *NotNull
}

// ClosedEdgeReferenceValueType is a <closed edge reference value type>: an
// edge type specification.
type ClosedEdgeReferenceValueType struct {
	Pos
	Spec    EdgeTypeSpecification
	NotNull *NotNull
}

func (*PathValueType) isConstructedValueType() {}
func (*ListValueType) isConstructedValueType() {}
func (*RecordType) isConstructedValueType()    {}

func (*OpenDynamicUnionType) isDynamicUnionType()     {}
func (*DynamicPropertyValueType) isDynamicUnionType() {}
func (*ClosedDynamicUnionType) isDynamicUnionType()   {}

func (*OpenGraphReferenceValueType) isGraphReferenceValueType()   {}
func (*ClosedGraphReferenceValueType) isGraphReferenceValueType() {}
func (*OpenNodeReferenceValueType) isNodeReferenceValueType()     {}
func (*ClosedNodeReferenceValueType) isNodeReferenceValueType()   {}
func (*OpenEdgeReferenceValueType) isEdgeReferenceValueType()     {}
func (*ClosedEdgeReferenceValueType) isEdgeReferenceValueType()   {}

func (*OpenGraphReferenceValueType) isReferenceValueType()    {}
func (*ClosedGraphReferenceValueType) isReferenceValueType()  {}
func (*BindingTableReferenceValueType) isReferenceValueType() {}
func (*OpenNodeReferenceValueType) isReferenceValueType()     {}
func (*ClosedNodeReferenceValueType) isReferenceValueType()   {}
func (*OpenEdgeReferenceValueType) isReferenceValueType()     {}
func (*ClosedEdgeReferenceValueType) isReferenceValueType()   {}

// The markers this area's types inherit from area VPRE's interfaces.

func (*PathValueType) isValueType()            {}
func (*ListValueType) isValueType()            {}
func (*RecordType) isValueType()               {}
func (*OpenDynamicUnionType) isValueType()     {}
func (*DynamicPropertyValueType) isValueType() {}
func (*ClosedDynamicUnionType) isValueType()   {}

func (*OpenGraphReferenceValueType) isValueType()   {}
func (*ClosedGraphReferenceValueType) isValueType() {}
func (*OpenNodeReferenceValueType) isValueType()    {}
func (*ClosedNodeReferenceValueType) isValueType()  {}
func (*OpenEdgeReferenceValueType) isValueType()    {}
func (*ClosedEdgeReferenceValueType) isValueType()  {}

func (*OpenGraphReferenceValueType) isPredefinedType()   {}
func (*ClosedGraphReferenceValueType) isPredefinedType() {}
func (*OpenNodeReferenceValueType) isPredefinedType()    {}
func (*ClosedNodeReferenceValueType) isPredefinedType()  {}
func (*OpenEdgeReferenceValueType) isPredefinedType()    {}
func (*ClosedEdgeReferenceValueType) isPredefinedType()  {}
