package ast

// Area EDGE, bead gqlc-ie2fj.2.5: <edge type specification> and the productions
// under it (ISO/IEC 39075 18.3).
//
// Productions that only wrap another add no node: <edge type label set> is its
// LabelSetPhrase, <edge type property types> its PropertyTypesSpecification,
// and <source node type alias> and <destination node type alias> are the
// Identifier they wrap.
//
// <edge type filler>, <edge type implied content>, <edge type phrase filler>,
// <source node type reference> and <destination node type reference> are
// choices in ISO's BNF, but each alternative is the other's parts with one
// more made optional, so a sealed interface would split one shape in two. Each
// is a struct whose optional fields say which alternative the source took.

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
	Source      *SourceNodeTypeReference
	Arc         *ArcTypePointingRight
	Destination *DestinationNodeTypeReference
}

// EdgeTypePatternPointingLeft is an <edge type pattern pointing left>:
// (destination)<-[filler]-(source). The destination comes first, as written.
type EdgeTypePatternPointingLeft struct {
	Pos
	Destination *DestinationNodeTypeReference
	Arc         *ArcTypePointingLeft
	Source      *SourceNodeTypeReference
}

// EdgeTypePatternUndirected is an <edge type pattern undirected>:
// (source)~[filler]~(destination).
type EdgeTypePatternUndirected struct {
	Pos
	Source      *SourceNodeTypeReference
	Arc         *ArcTypeUndirected
	Destination *DestinationNodeTypeReference
}

// ArcTypePointingRight is an <arc type pointing right>: -[ filler ]->.
type ArcTypePointingRight struct {
	Pos
	Filler *EdgeTypeFiller
}

// ArcTypePointingLeft is an <arc type pointing left>: <-[ filler ]-.
type ArcTypePointingLeft struct {
	Pos
	Filler *EdgeTypeFiller
}

// ArcTypeUndirected is an <arc type undirected>: ~[ filler ]~.
type ArcTypeUndirected struct {
	Pos
	Filler *EdgeTypeFiller
}

// SourceNodeTypeReference is a <source node type reference>: in parentheses,
// a <source node type alias>, or a <node type filler>, or nothing. At most one
// of Alias and Filler is set, and neither for ().
type SourceNodeTypeReference struct {
	Pos
	Alias  *Identifier
	Filler NodeTypeFiller
}

// DestinationNodeTypeReference is a <destination node type reference>, shaped
// as SourceNodeTypeReference is.
type DestinationNodeTypeReference struct {
	Pos
	Alias  *Identifier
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
	Filler    *EdgeTypePhraseFiller
	Endpoints *EndpointPairPhrase
}

// EdgeTypePhraseFiller is an <edge type phrase filler>: an <edge type name>, an
// <edge type filler>, or the name and then the filler. At least one is set.
type EdgeTypePhraseFiller struct {
	Pos
	Name   *Identifier
	Filler *EdgeTypeFiller
}

// EdgeTypeFiller is an <edge type filler>: an <edge type key label set>, an
// <edge type implied content>, or the key label set and then the implied
// content. At least one is set.
type EdgeTypeFiller struct {
	Pos
	KeyLabelSet    *EdgeTypeKeyLabelSet
	ImpliedContent *EdgeTypeImpliedContent
}

// EdgeTypeKeyLabelSet is an <edge type key label set>: an optional <label set
// phrase>, then <implies>.
type EdgeTypeKeyLabelSet struct {
	Pos
	LabelSet LabelSetPhrase
	Implies  *Implies
}

// EdgeTypeImpliedContent is an <edge type implied content>: an <edge type label
// set>, an <edge type property types>, or the label set and then the property
// types. At least one is set.
type EdgeTypeImpliedContent struct {
	Pos
	LabelSet      LabelSetPhrase
	PropertyTypes *PropertyTypesSpecification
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

func (*EndpointPairPointingRight) isEndpointPair()         {}
func (*EndpointPairPointingLeft) isEndpointPair()          {}
func (*EndpointPairUndirected) isEndpointPair()            {}
func (*EndpointPairPointingRight) isEndpointPairDirected() {}
func (*EndpointPairPointingLeft) isEndpointPairDirected()  {}
