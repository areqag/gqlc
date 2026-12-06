package ast

// Area NODE, bead gqlc-ie2fj.2.4: node type specification (ISO 18.2) and
// <node synonym>.
//
// <node type label set>, <node type property types> and <local node type
// alias> are wrappers around one other production, so they have no node of
// their own: they are the LabelSetPhrase, PropertyTypesSpecification and
// Identifier they wrap, as the name wrappers are an Identifier (base.go).

// NodeSynonym is a <node synonym>: the keyword NODE, or VERTEX when Vertex is
// set.
type NodeSynonym struct {
	Pos
	Vertex bool
}

// NodeTypeSpecification is a <node type specification>: a NodeTypePattern or a
// NodeTypePhrase. It is one of the alternatives of <element type
// specification>.
type NodeTypeSpecification interface {
	ElementTypeSpecification
	isNodeTypeSpecification()
}

// NodeTypePattern is a <node type pattern>: an optional head, a node synonym,
// TYPE when Type is set, and a node type name, then a parenthesised optional
// local alias and optional filler. Synonym and Name are both set or both nil.
// Pos is the synonym's position when there is a head, else the left paren's.
type NodeTypePattern struct {
	Pos
	Synonym *NodeSynonym
	Type    bool
	Name    *Identifier
	Alias   *Identifier
	Filler  NodeTypeFiller
}

// NodeTypePhrase is a <node type phrase>: a node synonym, TYPE when Type is set,
// a phrase filler, and an optional local alias after AS.
type NodeTypePhrase struct {
	Pos
	Synonym *NodeSynonym
	Type    bool
	Filler  *NodeTypePhraseFiller
	Alias   *Identifier
}

// NodeTypePhraseFiller is a <node type phrase filler>: a node type name with an
// optional filler, or a filler alone. At least one of Name and Filler is set.
type NodeTypePhraseFiller struct {
	Pos
	Name   *Identifier
	Filler NodeTypeFiller
}

// NodeTypeFiller is a <node type filler>: a NodeTypeKeyedFiller, its first
// alternative, or a NodeTypeImpliedContent, its second.
type NodeTypeFiller interface {
	Node
	isNodeTypeFiller()
}

// NodeTypeKeyedFiller is the first alternative of <node type filler>, which ISO
// does not name: a key label set and optional implied content.
type NodeTypeKeyedFiller struct {
	Pos
	Key            *NodeTypeKeyLabelSet
	ImpliedContent *NodeTypeImpliedContent
}

// NodeTypeKeyLabelSet is a <node type key label set>: an optional label set
// phrase, then an <implies>.
type NodeTypeKeyLabelSet struct {
	Pos
	LabelSet LabelSetPhrase
	Implies  *Implies
}

// NodeTypeImpliedContent is a <node type implied content>: a <node type label
// set>, a <node type property types>, or the first then the second. ISO spells
// those as three alternatives; the node is one struct, at least one of whose
// fields is set.
type NodeTypeImpliedContent struct {
	Pos
	LabelSet      LabelSetPhrase
	PropertyTypes *PropertyTypesSpecification
}

func (*NodeTypePattern) isNodeTypeSpecification() {}
func (*NodeTypePhrase) isNodeTypeSpecification()  {}
func (*NodeTypeKeyedFiller) isNodeTypeFiller()    {}
func (*NodeTypeImpliedContent) isNodeTypeFiller() {}

// The concrete alternatives of <node type specification> are this area's, so
// the markers that make them <element type specification>s, area NEST's
// interface, live here too: area NEST cannot name them.
func (*NodeTypePattern) isElementTypeSpecification() {}
func (*NodeTypePhrase) isElementTypeSpecification()  {}
