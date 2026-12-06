package ast

// Area EDGE, bead gqlc-ie2fj.2.5: <edge type specification> and the productions
// under it (ISO/IEC 39075 18.3).
//
// <source node type alias> and <destination node type alias> are wrappers
// around a <regular identifier>, so they have no node of their own: they are
// the Identifier, as the name wrappers are (base.go).
//
// Every choice is a sealed interface, and the filler productions are shaped as
// their 18.2 mirrors in node.go are. An alternative ISO does not name is named
// after its production and what it opens with, as area NODE names
// NodeTypeFillerKeyLabelSet: EdgeTypePhraseFillerName,
// EdgeTypeFillerKeyLabelSet, EdgeTypeImpliedContentLabelSet, and
// NodeTypeReferenceAlias and NodeTypeReferenceFiller, the two alternatives
// that <source node type reference> and <destination node type reference>
// share.

// EdgeSynonym is an <edge synonym>: EDGE, or RELATIONSHIP when Relationship is
// set.
type EdgeSynonym struct {
	Pos
	Relationship bool
}

// EdgeKind is an <edge kind>: DIRECTED, or UNDIRECTED when Undirected is set.
type EdgeKind struct {
	Pos
	Undirected bool
}

// EdgeTypeSpecification is an <edge type specification>: an EdgeTypePattern or
// an EdgeTypePhrase. Areas NEST and VCON name it.
type EdgeTypeSpecification interface {
	ElementTypeSpecification
	isEdgeTypeSpecification()
}

// EdgeTypePattern is an <edge type pattern>, as in
// DIRECTED EDGE TYPE Knows (a :Person)-[:KNOWS]->(b :Person).
//
// The prefix before the endpoints is optional as a whole: Synonym and Name are
// set together or not at all, and Kind and Type only with them. Type says the
// keyword TYPE was written.
type EdgeTypePattern struct {
	Pos
	Kind      *EdgeKind
	Synonym   *EdgeSynonym
	Type      bool
	Name      *Identifier
	Endpoints EdgeTypePatternEndpoints
}

// EdgeTypePatternEndpoints is the choice an <edge type pattern> ends with, an
// <edge type pattern directed> or an <edge type pattern undirected>. ISO names
// no production for it; its alternatives are EdgeTypePatternPointingRight,
// EdgeTypePatternPointingLeft and EdgeTypePatternUndirected.
type EdgeTypePatternEndpoints interface {
	Node
	isEdgeTypePatternEndpoints()
}

// EdgeTypePatternDirected is an <edge type pattern directed>: an
// EdgeTypePatternPointingRight or an EdgeTypePatternPointingLeft.
type EdgeTypePatternDirected interface {
	EdgeTypePatternEndpoints
	isEdgeTypePatternDirected()
}

// EdgeTypePatternPointingRight is an <edge type pattern pointing right>:
// (source)-[filler]->(destination).
type EdgeTypePatternPointingRight struct {
	Pos
	Source      SourceNodeTypeReference
	Arc         *ArcTypePointingRight
	Destination DestinationNodeTypeReference
}

// EdgeTypePatternPointingLeft is an <edge type pattern pointing left>:
// (destination)<-[filler]-(source). The destination comes first, as written.
type EdgeTypePatternPointingLeft struct {
	Pos
	Destination DestinationNodeTypeReference
	Arc         *ArcTypePointingLeft
	Source      SourceNodeTypeReference
}

// EdgeTypePatternUndirected is an <edge type pattern undirected>:
// (source)~[filler]~(destination).
type EdgeTypePatternUndirected struct {
	Pos
	Source      SourceNodeTypeReference
	Arc         *ArcTypeUndirected
	Destination DestinationNodeTypeReference
}

// ArcTypePointingRight is an <arc type pointing right>: -[ filler ]->.
type ArcTypePointingRight struct {
	Pos
	Filler EdgeTypeFiller
}

// ArcTypePointingLeft is an <arc type pointing left>: <-[ filler ]-.
type ArcTypePointingLeft struct {
	Pos
	Filler EdgeTypeFiller
}

// ArcTypeUndirected is an <arc type undirected>: ~[ filler ]~.
type ArcTypeUndirected struct {
	Pos
	Filler EdgeTypeFiller
}

// SourceNodeTypeReference is a <source node type reference>: a
// NodeTypeReferenceAlias or a NodeTypeReferenceFiller.
type SourceNodeTypeReference interface {
	Node
	isSourceNodeTypeReference()
}

// DestinationNodeTypeReference is a <destination node type reference>: a
// NodeTypeReferenceAlias or a NodeTypeReferenceFiller.
type DestinationNodeTypeReference interface {
	Node
	isDestinationNodeTypeReference()
}

// NodeTypeReferenceAlias is the first alternative of <source node type
// reference> and of <destination node type reference>, which ISO does not
// name: the endpoint's alias in parentheses, as in (a).
type NodeTypeReferenceAlias struct {
	Pos
	Alias *Identifier
}

// NodeTypeReferenceFiller is the second alternative of <source node type
// reference> and of <destination node type reference>, which ISO does not
// name: an optional <node type filler> in parentheses, as in (:Person) or ().
type NodeTypeReferenceFiller struct {
	Pos
	Filler NodeTypeFiller
}

// EdgeTypePhrase is an <edge type phrase>, as in
// DIRECTED EDGE Knows {since DATE} CONNECTING (Person -> Person).
// Type says the keyword TYPE was written.
type EdgeTypePhrase struct {
	Pos
	Kind      *EdgeKind
	Synonym   *EdgeSynonym
	Type      bool
	Filler    EdgeTypePhraseFiller
	Endpoints *EndpointPairPhrase
}

// EdgeTypePhraseFiller is an <edge type phrase filler>: an
// EdgeTypePhraseFillerName, its first alternative, or an EdgeTypeFiller, its
// second.
type EdgeTypePhraseFiller interface {
	Node
	isEdgeTypePhraseFiller()
}

// EdgeTypePhraseFillerName is the first alternative of <edge type phrase
// filler>: an edge type name and an optional filler.
type EdgeTypePhraseFillerName struct {
	Pos
	Name   *Identifier
	Filler EdgeTypeFiller
}

// EdgeTypeFiller is an <edge type filler>: an EdgeTypeFillerKeyLabelSet, its
// first alternative, or an EdgeTypeImpliedContent, its second. It is also the
// second alternative of <edge type phrase filler>.
type EdgeTypeFiller interface {
	EdgeTypePhraseFiller
	isEdgeTypeFiller()
}

// EdgeTypeFillerKeyLabelSet is the first alternative of <edge type filler>: an
// edge type key label set and optional implied content.
type EdgeTypeFillerKeyLabelSet struct {
	Pos
	Key            *EdgeTypeKeyLabelSet
	ImpliedContent EdgeTypeImpliedContent
}

// EdgeTypeKeyLabelSet is an <edge type key label set>: an optional <label set
// phrase>, then <implies>.
type EdgeTypeKeyLabelSet struct {
	Pos
	LabelSet LabelSetPhrase
	Implies  *Implies
}

// EdgeTypeImpliedContent is an <edge type implied content>: an
// EdgeTypeLabelSet, an EdgeTypePropertyTypes, or an
// EdgeTypeImpliedContentLabelSet, which is the first then the second. It is
// also the second alternative of <edge type filler>.
type EdgeTypeImpliedContent interface {
	EdgeTypeFiller
	isEdgeTypeImpliedContent()
}

// EdgeTypeLabelSet is an <edge type label set>: a label set phrase.
type EdgeTypeLabelSet struct {
	Pos
	LabelSet LabelSetPhrase
}

// EdgeTypePropertyTypes is an <edge type property types>: a property types
// specification.
type EdgeTypePropertyTypes struct {
	Pos
	PropertyTypes *PropertyTypesSpecification
}

// EdgeTypeImpliedContentLabelSet is the third alternative of <edge type implied
// content>: an edge type label set, then edge type property types.
type EdgeTypeImpliedContentLabelSet struct {
	Pos
	LabelSet      *EdgeTypeLabelSet
	PropertyTypes *EdgeTypePropertyTypes
}

// EndpointPairPhrase is an <endpoint pair phrase>: CONNECTING and an
// EndpointPair.
type EndpointPairPhrase struct {
	Pos
	Pair EndpointPair
}

// EndpointPair is an <endpoint pair>: an EndpointPairDirected or an
// EndpointPairUndirected.
type EndpointPair interface {
	Node
	isEndpointPair()
}

// EndpointPairDirected is an <endpoint pair directed>: an
// EndpointPairPointingRight or an EndpointPairPointingLeft.
type EndpointPairDirected interface {
	EndpointPair
	isEndpointPairDirected()
}

// EndpointPairPointingRight is an <endpoint pair pointing right>:
// (source TO destination) or (source -> destination).
type EndpointPairPointingRight struct {
	Pos
	Source      *Identifier
	Connector   *ConnectorPointingRight
	Destination *Identifier
}

// EndpointPairPointingLeft is an <endpoint pair pointing left>:
// (destination <- source). The destination comes first, as written.
type EndpointPairPointingLeft struct {
	Pos
	Destination *Identifier
	Source      *Identifier
}

// EndpointPairUndirected is an <endpoint pair undirected>:
// (source TO destination) or (source ~ destination).
type EndpointPairUndirected struct {
	Pos
	Source      *Identifier
	Connector   *ConnectorUndirected
	Destination *Identifier
}

// ConnectorPointingRight is a <connector pointing right>: ->, or TO when To is
// set.
type ConnectorPointingRight struct {
	Pos
	To bool
}

// ConnectorUndirected is a <connector undirected>: ~, or TO when To is set.
type ConnectorUndirected struct {
	Pos
	To bool
}

func (*EdgeTypePattern) isEdgeTypeSpecification() {}
func (*EdgeTypePhrase) isEdgeTypeSpecification()  {}

// The markers of <element type specification>, area NEST's, which <edge type
// specification> is an alternative of. They live here rather than in nest.go
// because the types are this area's and EdgeTypeSpecification embeds NEST's
// interface, so this area need not edit NEST's file.
func (*EdgeTypePattern) isElementTypeSpecification() {}
func (*EdgeTypePhrase) isElementTypeSpecification()  {}

func (*EdgeTypePatternPointingRight) isEdgeTypePatternEndpoints() {}
func (*EdgeTypePatternPointingLeft) isEdgeTypePatternEndpoints()  {}
func (*EdgeTypePatternUndirected) isEdgeTypePatternEndpoints()    {}
func (*EdgeTypePatternPointingRight) isEdgeTypePatternDirected()  {}
func (*EdgeTypePatternPointingLeft) isEdgeTypePatternDirected()   {}

func (*NodeTypeReferenceAlias) isSourceNodeTypeReference()       {}
func (*NodeTypeReferenceFiller) isSourceNodeTypeReference()      {}
func (*NodeTypeReferenceAlias) isDestinationNodeTypeReference()  {}
func (*NodeTypeReferenceFiller) isDestinationNodeTypeReference() {}

func (*EdgeTypePhraseFillerName) isEdgeTypePhraseFiller()         {}
func (*EdgeTypeFillerKeyLabelSet) isEdgeTypePhraseFiller()        {}
func (*EdgeTypeFillerKeyLabelSet) isEdgeTypeFiller()              {}
func (*EdgeTypeLabelSet) isEdgeTypePhraseFiller()                 {}
func (*EdgeTypeLabelSet) isEdgeTypeFiller()                       {}
func (*EdgeTypeLabelSet) isEdgeTypeImpliedContent()               {}
func (*EdgeTypePropertyTypes) isEdgeTypePhraseFiller()            {}
func (*EdgeTypePropertyTypes) isEdgeTypeFiller()                  {}
func (*EdgeTypePropertyTypes) isEdgeTypeImpliedContent()          {}
func (*EdgeTypeImpliedContentLabelSet) isEdgeTypePhraseFiller()   {}
func (*EdgeTypeImpliedContentLabelSet) isEdgeTypeFiller()         {}
func (*EdgeTypeImpliedContentLabelSet) isEdgeTypeImpliedContent() {}

func (*EndpointPairPointingRight) isEndpointPair()         {}
func (*EndpointPairPointingLeft) isEndpointPair()          {}
func (*EndpointPairUndirected) isEndpointPair()            {}
func (*EndpointPairPointingRight) isEndpointPairDirected() {}
func (*EndpointPairPointingLeft) isEndpointPairDirected()  {}
