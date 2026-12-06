package ast

// Area NODE, bead gqlc-ie2fj.2.4: node type specification (ISO 18.2) and
// <node synonym>.
//
// <local node type alias> is a wrapper around a <regular identifier>, so it
// has no node of its own: it is the Identifier, as the name wrappers are
// (base.go). An alternative ISO does not name is named after its production
// and what it opens with, as area LABEL names LabelSetPhraseLabel.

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
	Filler  NodeTypePhraseFiller
	Alias   *Identifier
}

// NodeTypePhraseFiller is a <node type phrase filler>: a
// NodeTypePhraseFillerName, its first alternative, or a NodeTypeFiller, its
// second.
type NodeTypePhraseFiller interface {
	Node
	isNodeTypePhraseFiller()
}

// NodeTypePhraseFillerName is the first alternative of <node type phrase
// filler>: a node type name and an optional filler.
type NodeTypePhraseFillerName struct {
	Pos
	Name   *Identifier
	Filler NodeTypeFiller
}

// NodeTypeFiller is a <node type filler>: a NodeTypeFillerKeyLabelSet, its
// first alternative, or a NodeTypeImpliedContent, its second. It is also the
// second alternative of <node type phrase filler>.
type NodeTypeFiller interface {
	NodeTypePhraseFiller
	isNodeTypeFiller()
}

// NodeTypeFillerKeyLabelSet is the first alternative of <node type filler>: a
// key label set and optional implied content.
type NodeTypeFillerKeyLabelSet struct {
	Pos
	Key            *NodeTypeKeyLabelSet
	ImpliedContent NodeTypeImpliedContent
}

// NodeTypeKeyLabelSet is a <node type key label set>: an optional label set
// phrase, then an <implies>.
type NodeTypeKeyLabelSet struct {
	Pos
	LabelSet LabelSetPhrase
	Implies  *Implies
}

// NodeTypeImpliedContent is a <node type implied content>: a NodeTypeLabelSet,
// a NodeTypePropertyTypes, or a NodeTypeImpliedContentLabelSet, which is the
// first then the second. It is also the second alternative of <node type
// filler>.
type NodeTypeImpliedContent interface {
	NodeTypeFiller
	isNodeTypeImpliedContent()
}

// NodeTypeLabelSet is a <node type label set>: a label set phrase.
type NodeTypeLabelSet struct {
	Pos
	LabelSet LabelSetPhrase
}

// NodeTypePropertyTypes is a <node type property types>: a property types
// specification.
type NodeTypePropertyTypes struct {
	Pos
	PropertyTypes *PropertyTypesSpecification
}

// NodeTypeImpliedContentLabelSet is the third alternative of <node type implied
// content>: a node type label set, then node type property types.
type NodeTypeImpliedContentLabelSet struct {
	Pos
	LabelSet      *NodeTypeLabelSet
	PropertyTypes *NodeTypePropertyTypes
}

func (*NodeTypePattern) isNodeTypeSpecification() {}
func (*NodeTypePhrase) isNodeTypeSpecification()  {}

func (*NodeTypePhraseFillerName) isNodeTypePhraseFiller()         {}
func (*NodeTypeFillerKeyLabelSet) isNodeTypePhraseFiller()        {}
func (*NodeTypeFillerKeyLabelSet) isNodeTypeFiller()              {}
func (*NodeTypeLabelSet) isNodeTypePhraseFiller()                 {}
func (*NodeTypeLabelSet) isNodeTypeFiller()                       {}
func (*NodeTypeLabelSet) isNodeTypeImpliedContent()               {}
func (*NodeTypePropertyTypes) isNodeTypePhraseFiller()            {}
func (*NodeTypePropertyTypes) isNodeTypeFiller()                  {}
func (*NodeTypePropertyTypes) isNodeTypeImpliedContent()          {}
func (*NodeTypeImpliedContentLabelSet) isNodeTypePhraseFiller()   {}
func (*NodeTypeImpliedContentLabelSet) isNodeTypeFiller()         {}
func (*NodeTypeImpliedContentLabelSet) isNodeTypeImpliedContent() {}

// The concrete alternatives of <node type specification> are this area's, so
// the markers that make them <element type specification>s, area NEST's
// interface, live here too: area NEST cannot name them.
func (*NodeTypePattern) isElementTypeSpecification() {}
func (*NodeTypePhrase) isElementTypeSpecification()  {}
