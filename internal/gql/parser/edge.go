package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area EDGE, bead gqlc-ie2fj.2.5: <edge type specification> and the productions
// under it (ISO/IEC 39075 18.3).
//
// The BNF of this clause is ambiguous in three places, and each is settled here
// by a rule that looks ahead, never by which alternative is tried first:
//
//   - TYPE after the <edge synonym> is optional, and TYPE is a non-reserved
//     word, so it can also be the <edge type name>. Once the production is
//     known it is the name only where the keyword reading cannot go on: in a
//     pattern, whose name is followed by the parenthesis of a node type
//     reference, TYPE is the name right before ( (patternTypeIsName); in a
//     phrase, which cannot go from its synonym straight to CONNECTING, TYPE is
//     the name right before CONNECTING ( (phraseTypeIsName). So
//     EDGE TYPE (a)-[=>]->(b) names the edge type TYPE, and
//     DIRECTED EDGE TYPE {..} CONNECTING (a -> b), which parses either way, has
//     no name: an edge type called TYPE is still written EDGE TYPE TYPE.
//   - Which production it is, after an <edge kind> and a synonym, is
//     edgeTypeIsPattern's decision: a pattern has its name and then a
//     parenthesis. CONNECTING is non-reserved too, so DIRECTED EDGE TYPE
//     CONNECTING ( opens either a pattern named CONNECTING or a phrase named
//     TYPE; the token after the parenthesis closes settles it, an arc for the
//     pattern and anything else for the phrase.
//   - An <edge type phrase filler> may open with an <edge type name> or with an
//     <edge type filler>, and LABEL and LABELS open a <label set phrase> but are
//     also non-reserved words that can be the name. The phrase has no name when
//     the filler alone reaches CONNECTING ( (phraseHasName).
//   - TO is both a <connector pointing right> and a <connector undirected>, so
//     (a TO b) matches both <endpoint pair pointing right> and <endpoint pair
//     undirected> (internal/grammar/gql/SOURCE.md, adaptation 2, where the
//     ANTLR grammar's alternative order made it always directed). Here the
//     phrase's <edge kind>, which the phrase cannot omit, decides: TO is
//     pointing right under DIRECTED and undirected under UNDIRECTED. The ISO
//     Syntax Rules that settle the overlap are in text gqlc has not bought
//     (gqlc-lir), so this is gqlc's reading, not a citation: it is the one
//     reading under which the kind and the connector never disagree.
//
// Where the edge kind and an unambiguous arc or connector disagree, as in
// UNDIRECTED EDGE E CONNECTING (a -> b), the tree records both as written:
// refusing the mismatch is the schema layer's policy (ADR 0052 decision 1).

// parseEdgeTypeSpecification parses an <edge type specification>: an <edge type
// pattern> or an <edge type phrase>. A phrase opens with its <edge kind>; a
// pattern opens with its node type reference, its synonym, or a kind too, and
// then it has an <edge type name> followed by its first node type reference.
func (p *parser) parseEdgeTypeSpecification() (ast.EdgeTypeSpecification, error) {
	if !p.atEdgeKind() {
		if !p.atSymbol("(") && !p.peekEdgeSynonym(0) {
			return nil, p.unexpected(production("edge type specification"))
		}
		return widen[ast.EdgeTypeSpecification](p.parseEdgeTypePattern())
	}
	if !p.peekEdgeSynonym(1) {
		return nil, p.unexpectedAhead(1, "EDGE", "RELATIONSHIP")
	}
	if p.edgeTypeIsPattern(2) {
		return widen[ast.EdgeTypeSpecification](p.parseEdgeTypePattern())
	}
	return widen[ast.EdgeTypeSpecification](p.parseEdgeTypePhrase())
}

// edgeTypeIsPattern reports whether the <edge type specification> whose <edge
// kind> and <edge synonym> come before offset n is a pattern. A pattern goes on
// with an optional TYPE, its name, and the parenthesis of a node type
// reference; a phrase never puts a parenthesis there, except in TYPE
// CONNECTING (, a phrase named TYPE with no filler, which a pattern named
// CONNECTING also opens with. There the phrase's <endpoint pair> reads an
// identifier, a connector (-> <- ~ or TO) and an identifier after the
// parenthesis, which no node type reference spells: after an alias comes its
// ), and a filler opens with IS, a colon, LABEL, LABELS, a brace or an
// <implies>, and LABEL or LABELS then a label TO is followed by no second
// name. So those three tokens decide, within a fixed window: finding the
// reference's ) by lookahead would lex to the end of input when there is
// none (bd gqlc-ie2fj.2.28).
func (p *parser) edgeTypeIsPattern(n int) bool {
	if isIdentifier(p.peek(n)) && p.peekSymbol(n+1, "(") {
		return true
	}
	if !p.peekKeyword(n, "TYPE") || !isIdentifier(p.peek(n+1)) || !p.peekSymbol(n+2, "(") {
		return false
	}
	if !p.peekKeyword(n+1, "CONNECTING") {
		return true
	}
	return !p.endpointPairAt(n + 2)
}

// endpointPairAt reports whether the left parenthesis n places ahead opens what
// only an <endpoint pair> spells there: an identifier, a connector (-> <- ~ or
// TO) and an identifier.
func (p *parser) endpointPairAt(n int) bool {
	c := p.peek(n + 2)
	connector := isSymbol(c, "->") || isSymbol(c, "<-") || isSymbol(c, "~") || isKeyword(c, "TO")
	return connector && isIdentifier(p.peek(n+1)) && isIdentifier(p.peek(n+3))
}

// peekArc reports whether the token n places ahead opens an arc type.
func (p *parser) peekArc(n int) bool {
	return p.peekSymbol(n, "-[") || p.peekSymbol(n, "<-[") || p.peekSymbol(n, "~[")
}

// parseEdgeTypePattern parses an <edge type pattern>.
func (p *parser) parseEdgeTypePattern() (*ast.EdgeTypePattern, error) {
	n := &ast.EdgeTypePattern{Pos: p.pos()}
	if p.atEdgeKind() || p.peekEdgeSynonym(0) {
		var err error
		if p.atEdgeKind() {
			if n.Kind, err = p.parseEdgeKind(); err != nil {
				return nil, err
			}
		}
		if n.Synonym, err = p.parseEdgeSynonym(); err != nil {
			return nil, err
		}
		n.Type = p.atKeyword("TYPE") && !p.patternTypeIsName()
		if n.Type {
			p.next()
		}
		if n.Name, err = p.parseEdgeTypeName(); err != nil {
			return nil, err
		}
	}
	endpoints, err := p.edgeTypePatternEndpoints()
	if err != nil {
		return nil, err
	}
	n.Endpoints = endpoints
	return n, nil
}

// edgeTypePatternEndpoints parses the choice an <edge type pattern> ends with,
// which ISO does not name: an <edge type pattern directed> or an <edge type
// pattern undirected>. Both open with a node type reference, so it is read
// first and the arc after it decides (edgeTypePatternEndpointsAfter).
func (p *parser) edgeTypePatternEndpoints() (ast.EdgeTypePatternEndpoints, error) {
	pos := p.pos()
	first, err := p.firstNodeTypeReference()
	if err != nil {
		return nil, err
	}
	return p.edgeTypePatternEndpointsAfter(pos, first)
}

// firstNodeTypeReference reads the node type reference an edge type pattern's
// endpoints open with, before the arc that says whether it is the source or
// the destination. The two read the same; only an alias's production name,
// which no error here can name, differs between them.
func (p *parser) firstNodeTypeReference() (ast.Node, error) {
	return p.nodeTypeReference(p.parseSourceNodeTypeAlias)
}

// nodeTypeReference is what an edge type pattern's first node type reference
// is before its arc says which of the two it is: *ast.NodeTypeReferenceAlias
// or *ast.NodeTypeReferenceFiller, each an alternative of both.
type nodeTypeReference interface {
	ast.SourceNodeTypeReference
	ast.DestinationNodeTypeReference
}

// edgeTypePatternEndpointsAfter parses the rest of an edge type pattern's
// endpoints, which open at pos, from the arc at the current token: first is
// their first node type reference, a *ast.NodeTypeReferenceAlias or a
// *ast.NodeTypeReferenceFiller, already read. Area NEST calls it for an
// element whose parenthesis it read as a node type pattern before an arc
// showed it to be an edge's (parenthesizedElementType, nest.go).
//
// Reading the reference before the arc, rather than finding the arc by
// lookahead first, keeps the parse from lexing past where it fails (bd
// gqlc-ie2fj.2.28, the edge-side twin of gqlc-ie2fj.2.22).
func (p *parser) edgeTypePatternEndpointsAfter(pos ast.Pos, node ast.Node) (ast.EdgeTypePatternEndpoints, error) {
	first, err := widen[nodeTypeReference](node, nil)
	if err != nil {
		return nil, err
	}
	switch {
	case p.atSymbol("~["):
		return widen[ast.EdgeTypePatternEndpoints](p.edgeTypePatternUndirectedAfter(pos, first))
	case p.atSymbol("-["), p.atSymbol("<-["):
		return widen[ast.EdgeTypePatternEndpoints](p.edgeTypePatternDirectedAfter(pos, first))
	}
	return nil, p.unexpected(quoteSymbol("-["), quoteSymbol("<-["), quoteSymbol("~["))
}

// parseEdgeTypePatternDirected parses an <edge type pattern directed>. Its two
// alternatives both open with a node type reference; the arc after it says
// which.
func (p *parser) parseEdgeTypePatternDirected() (ast.EdgeTypePatternDirected, error) {
	pos := p.pos()
	first, err := widen[nodeTypeReference](p.firstNodeTypeReference())
	if err != nil {
		return nil, err
	}
	return p.edgeTypePatternDirectedAfter(pos, first)
}

// edgeTypePatternDirectedAfter parses the rest of an <edge type pattern
// directed> at pos, whose first node type reference, first, has been read.
func (p *parser) edgeTypePatternDirectedAfter(pos ast.Pos, first nodeTypeReference) (ast.EdgeTypePatternDirected, error) {
	if p.atSymbol("<-[") {
		return widen[ast.EdgeTypePatternDirected](p.edgeTypePatternPointingLeftAfter(pos, first))
	}
	return widen[ast.EdgeTypePatternDirected](p.edgeTypePatternPointingRightAfter(pos, first))
}

// parseEdgeTypePatternPointingRight parses an <edge type pattern pointing
// right>.
func (p *parser) parseEdgeTypePatternPointingRight() (*ast.EdgeTypePatternPointingRight, error) {
	pos := p.pos()
	first, err := widen[nodeTypeReference](p.firstNodeTypeReference())
	if err != nil {
		return nil, err
	}
	return p.edgeTypePatternPointingRightAfter(pos, first)
}

// edgeTypePatternPointingRightAfter parses the rest of an <edge type pattern
// pointing right> at pos, whose source, first, has been read.
func (p *parser) edgeTypePatternPointingRightAfter(pos ast.Pos, first nodeTypeReference) (*ast.EdgeTypePatternPointingRight, error) {
	n := &ast.EdgeTypePatternPointingRight{Pos: pos, Source: first}
	var err error
	if n.Arc, err = p.parseArcTypePointingRight(); err != nil {
		return nil, err
	}
	if n.Destination, err = p.parseDestinationNodeTypeReference(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseEdgeTypePatternPointingLeft parses an <edge type pattern pointing left>.
func (p *parser) parseEdgeTypePatternPointingLeft() (*ast.EdgeTypePatternPointingLeft, error) {
	pos := p.pos()
	first, err := widen[nodeTypeReference](p.nodeTypeReference(p.parseDestinationNodeTypeAlias))
	if err != nil {
		return nil, err
	}
	return p.edgeTypePatternPointingLeftAfter(pos, first)
}

// edgeTypePatternPointingLeftAfter parses the rest of an <edge type pattern
// pointing left> at pos, whose destination, first, has been read.
func (p *parser) edgeTypePatternPointingLeftAfter(pos ast.Pos, first nodeTypeReference) (*ast.EdgeTypePatternPointingLeft, error) {
	n := &ast.EdgeTypePatternPointingLeft{Pos: pos, Destination: first}
	var err error
	if n.Arc, err = p.parseArcTypePointingLeft(); err != nil {
		return nil, err
	}
	if n.Source, err = p.parseSourceNodeTypeReference(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseEdgeTypePatternUndirected parses an <edge type pattern undirected>.
func (p *parser) parseEdgeTypePatternUndirected() (*ast.EdgeTypePatternUndirected, error) {
	pos := p.pos()
	first, err := widen[nodeTypeReference](p.firstNodeTypeReference())
	if err != nil {
		return nil, err
	}
	return p.edgeTypePatternUndirectedAfter(pos, first)
}

// edgeTypePatternUndirectedAfter parses the rest of an <edge type pattern
// undirected> at pos, whose source, first, has been read.
func (p *parser) edgeTypePatternUndirectedAfter(pos ast.Pos, first nodeTypeReference) (*ast.EdgeTypePatternUndirected, error) {
	n := &ast.EdgeTypePatternUndirected{Pos: pos, Source: first}
	var err error
	if n.Arc, err = p.parseArcTypeUndirected(); err != nil {
		return nil, err
	}
	if n.Destination, err = p.parseDestinationNodeTypeReference(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseArcTypePointingRight parses an <arc type pointing right>: -[ <edge type
// filler> ]->.
func (p *parser) parseArcTypePointingRight() (*ast.ArcTypePointingRight, error) {
	pos, filler, err := p.arcType("-[", "]->")
	if err != nil {
		return nil, err
	}
	return &ast.ArcTypePointingRight{Pos: pos, Filler: filler}, nil
}

// parseArcTypePointingLeft parses an <arc type pointing left>: <-[ <edge type
// filler> ]-.
func (p *parser) parseArcTypePointingLeft() (*ast.ArcTypePointingLeft, error) {
	pos, filler, err := p.arcType("<-[", "]-")
	if err != nil {
		return nil, err
	}
	return &ast.ArcTypePointingLeft{Pos: pos, Filler: filler}, nil
}

// parseArcTypeUndirected parses an <arc type undirected>: ~[ <edge type filler>
// ]~.
func (p *parser) parseArcTypeUndirected() (*ast.ArcTypeUndirected, error) {
	pos, filler, err := p.arcType("~[", "]~")
	if err != nil {
		return nil, err
	}
	return &ast.ArcTypeUndirected{Pos: pos, Filler: filler}, nil
}

// arcType parses the three arc types' shared shape: the opening symbol, an
// <edge type filler>, and the closing symbol.
func (p *parser) arcType(open, closing string) (ast.Pos, ast.EdgeTypeFiller, error) {
	pos := p.pos()
	if err := p.openBracket(open); err != nil {
		return ast.Pos{}, nil, err
	}
	filler, err := p.parseEdgeTypeFiller()
	if err != nil {
		return ast.Pos{}, nil, err
	}
	if err := p.closeBracket(closing); err != nil {
		return ast.Pos{}, nil, err
	}
	return pos, filler, nil
}

// parseSourceNodeTypeReference parses a <source node type reference>.
func (p *parser) parseSourceNodeTypeReference() (ast.SourceNodeTypeReference, error) {
	return widen[ast.SourceNodeTypeReference](p.nodeTypeReference(p.parseSourceNodeTypeAlias))
}

// parseDestinationNodeTypeReference parses a <destination node type reference>.
func (p *parser) parseDestinationNodeTypeReference() (ast.DestinationNodeTypeReference, error) {
	return widen[ast.DestinationNodeTypeReference](p.nodeTypeReference(p.parseDestinationNodeTypeAlias))
}

// nodeTypeReference parses what the source and destination node type
// references share: in parentheses, an alias, which parseAlias reads, or an
// optional <node type filler>. A <node type filler> never is a lone <regular
// identifier>, so one alone is the alias. The node is a
// *ast.NodeTypeReferenceAlias or a *ast.NodeTypeReferenceFiller, which are
// both alternatives of both references.
func (p *parser) nodeTypeReference(parseAlias func() (*ast.Identifier, error)) (ast.Node, error) {
	pos := p.pos()
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	var n ast.Node
	switch {
	case p.atSymbol(")"):
		n = &ast.NodeTypeReferenceFiller{Pos: pos}
	case isRegularIdentifier(p.tok()) && p.peekSymbol(1, ")"):
		alias, err := parseAlias()
		if err != nil {
			return nil, err
		}
		n = &ast.NodeTypeReferenceAlias{Pos: pos, Alias: alias}
	default:
		filler, err := p.parseNodeTypeFiller()
		if err != nil {
			return nil, err
		}
		n = &ast.NodeTypeReferenceFiller{Pos: pos, Filler: filler}
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return n, nil
}

// nodeTypeReferenceOf returns the node type reference at pos that the node
// type pattern n, which holds no more than an alias or a filler, spells: a
// *ast.NodeTypeReferenceAlias or a *ast.NodeTypeReferenceFiller, as
// nodeTypeReference would have read the same parenthesis. Area NEST calls it
// when an arc shows that the parenthesis it read as a node type pattern
// (parenthesizedElementType) opens an edge type pattern instead.
func nodeTypeReferenceOf(pos ast.Pos, n *ast.NodeTypePattern) ast.Node {
	if n.Alias != nil {
		return &ast.NodeTypeReferenceAlias{Pos: pos, Alias: n.Alias}
	}
	return &ast.NodeTypeReferenceFiller{Pos: pos, Filler: n.Filler}
}

// parseEdgeTypePhrase parses an <edge type phrase>.
func (p *parser) parseEdgeTypePhrase() (*ast.EdgeTypePhrase, error) {
	n := &ast.EdgeTypePhrase{Pos: p.pos()}
	var err error
	if n.Kind, err = p.parseEdgeKind(); err != nil {
		return nil, err
	}
	if n.Synonym, err = p.parseEdgeSynonym(); err != nil {
		return nil, err
	}
	n.Type = p.atKeyword("TYPE") && !p.phraseTypeIsName()
	if n.Type {
		p.next()
	}
	if n.Filler, err = p.parseEdgeTypePhraseFiller(); err != nil {
		return nil, err
	}
	if n.Endpoints, err = p.parseEndpointPairPhrase(n.Kind.Undirected); err != nil {
		return nil, err
	}
	return n, nil
}

// parseEdgeTypePhraseFiller parses an <edge type phrase filler>: an <edge type
// name>, an <edge type filler>, or both. Whether it opens with a name is
// phraseHasName's decision.
func (p *parser) parseEdgeTypePhraseFiller() (ast.EdgeTypePhraseFiller, error) {
	if !p.atIdentifier() && !p.atEdgeTypeFiller() {
		return nil, p.unexpected(production("edge type name"), production("edge type filler"))
	}
	if p.phraseHasName() {
		return widen[ast.EdgeTypePhraseFiller](p.edgeTypePhraseFillerName())
	}
	return widen[ast.EdgeTypePhraseFiller](p.parseEdgeTypeFiller())
}

// edgeTypePhraseFillerName parses the first alternative of <edge type phrase
// filler>: an <edge type name> and an optional <edge type filler>.
func (p *parser) edgeTypePhraseFillerName() (*ast.EdgeTypePhraseFillerName, error) {
	name, err := p.parseEdgeTypeName()
	if err != nil {
		return nil, err
	}
	n := &ast.EdgeTypePhraseFillerName{Pos: name.Pos, Name: name}
	if p.atEdgeTypeFiller() {
		if n.Filler, err = p.parseEdgeTypeFiller(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// parseEdgeTypeFiller parses an <edge type filler>: an <edge type key label
// set>, an <edge type implied content>, or both. A key label set is the one
// that ends in <implies>, so whether one comes first is whether an <implies>
// follows the optional <label set phrase> at the start.
func (p *parser) parseEdgeTypeFiller() (ast.EdgeTypeFiller, error) {
	if !p.atEdgeTypeFiller() {
		return nil, p.unexpected(production("edge type filler"))
	}
	if e := labelSetPhraseEnd(p, 0); !p.atImplies() && (e < 0 || !p.peekImplies(e)) {
		return widen[ast.EdgeTypeFiller](p.parseEdgeTypeImpliedContent())
	}
	n := &ast.EdgeTypeFillerKeyLabelSet{Pos: p.pos()}
	var err error
	if n.Key, err = p.parseEdgeTypeKeyLabelSet(); err != nil {
		return nil, err
	}
	if !p.atLabelSetPhrase() && !p.atSymbol("{") {
		return n, nil
	}
	if n.ImpliedContent, err = p.parseEdgeTypeImpliedContent(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseEdgeTypeImpliedContent parses an <edge type implied content>: an <edge
// type label set>, an <edge type property types>, or both in that order.
func (p *parser) parseEdgeTypeImpliedContent() (ast.EdgeTypeImpliedContent, error) {
	switch {
	case p.atLabelSetPhrase():
		set, err := p.parseEdgeTypeLabelSet()
		if err != nil {
			return nil, err
		}
		if !p.atSymbol("{") {
			return set, nil
		}
		props, err := p.parseEdgeTypePropertyTypes()
		if err != nil {
			return nil, err
		}
		return &ast.EdgeTypeImpliedContentLabelSet{Pos: set.Pos, LabelSet: set, PropertyTypes: props}, nil
	case p.atSymbol("{"):
		return widen[ast.EdgeTypeImpliedContent](p.parseEdgeTypePropertyTypes())
	}
	return nil, p.unexpected(production("edge type implied content"))
}

// parseEdgeTypeKeyLabelSet parses an <edge type key label set>: an optional
// <label set phrase>, then <implies>.
func (p *parser) parseEdgeTypeKeyLabelSet() (*ast.EdgeTypeKeyLabelSet, error) {
	n := &ast.EdgeTypeKeyLabelSet{Pos: p.pos()}
	var err error
	if !p.atImplies() {
		if !p.atLabelSetPhrase() {
			return nil, p.unexpected(production("label set phrase"), quoteSymbol("=>"), "IMPLIES")
		}
		if n.LabelSet, err = p.parseLabelSetPhrase(); err != nil {
			return nil, err
		}
	}
	if n.Implies, err = p.parseImplies(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseEdgeTypeLabelSet parses an <edge type label set>, which is a <label set
// phrase>.
func (p *parser) parseEdgeTypeLabelSet() (*ast.EdgeTypeLabelSet, error) {
	pos := p.pos()
	set, err := p.parseLabelSetPhrase()
	if err != nil {
		return nil, err
	}
	return &ast.EdgeTypeLabelSet{Pos: pos, LabelSet: set}, nil
}

// parseEdgeTypePropertyTypes parses an <edge type property types>, which is a
// <property types specification>.
func (p *parser) parseEdgeTypePropertyTypes() (*ast.EdgeTypePropertyTypes, error) {
	pos := p.pos()
	props, err := p.parsePropertyTypesSpecification()
	if err != nil {
		return nil, err
	}
	return &ast.EdgeTypePropertyTypes{Pos: pos, PropertyTypes: props}, nil
}

// parseEdgeKind parses an <edge kind>: DIRECTED or UNDIRECTED.
func (p *parser) parseEdgeKind() (*ast.EdgeKind, error) {
	if !p.atEdgeKind() {
		return nil, p.unexpected("DIRECTED", "UNDIRECTED")
	}
	t := p.next()
	return &ast.EdgeKind{Pos: t.pos, Undirected: isKeyword(t, "UNDIRECTED")}, nil
}

// parseEdgeSynonym parses an <edge synonym>: EDGE or RELATIONSHIP. Areas PAT
// and VCON call it.
func (p *parser) parseEdgeSynonym() (*ast.EdgeSynonym, error) {
	if !p.peekEdgeSynonym(0) {
		return nil, p.unexpected("EDGE", "RELATIONSHIP")
	}
	t := p.next()
	return &ast.EdgeSynonym{Pos: t.pos, Relationship: isKeyword(t, "RELATIONSHIP")}, nil
}

// parseEndpointPairPhrase parses an <endpoint pair phrase>: CONNECTING and an
// <endpoint pair>. undirected is the enclosing phrase's <edge kind>, which
// settles what TO means (parseEndpointPair).
func (p *parser) parseEndpointPairPhrase(undirected bool) (*ast.EndpointPairPhrase, error) {
	t, err := p.expectKeyword("CONNECTING")
	if err != nil {
		return nil, err
	}
	pair, err := p.parseEndpointPair(undirected)
	if err != nil {
		return nil, err
	}
	return &ast.EndpointPairPhrase{Pos: t.pos, Pair: pair}, nil
}

// parseEndpointPair parses an <endpoint pair>. Its connector, the third token,
// says which alternative it is: -> and <- are directed, ~ is undirected, and TO
// is either. undirected is the enclosing <edge type phrase>'s <edge kind>, and
// TO takes its direction from it: that is gqlc's reading of the overlap, as
// this file's opening comment says.
func (p *parser) parseEndpointPair(undirected bool) (ast.EndpointPair, error) {
	switch c := p.peek(2); {
	case isSymbol(c, "~"), isKeyword(c, "TO") && undirected:
		return widen[ast.EndpointPair](p.parseEndpointPairUndirected())
	case isSymbol(c, "->"), isSymbol(c, "<-"), isKeyword(c, "TO"):
		return widen[ast.EndpointPair](p.parseEndpointPairDirected())
	}
	// No connector where one belongs: parse up to it, so the error lands on the
	// first token that is wrong. The parse fails either way, so the bracket is
	// never closed.
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	if _, err := p.parseSourceNodeTypeAlias(); err != nil {
		return nil, err
	}
	return nil, p.unexpected("TO", quoteSymbol("->"), quoteSymbol("<-"), quoteSymbol("~"))
}

// parseEndpointPairDirected parses an <endpoint pair directed>: pointing left
// when its connector is <-, else pointing right.
func (p *parser) parseEndpointPairDirected() (ast.EndpointPairDirected, error) {
	if p.peekSymbol(2, "<-") {
		return widen[ast.EndpointPairDirected](p.parseEndpointPairPointingLeft())
	}
	return widen[ast.EndpointPairDirected](p.parseEndpointPairPointingRight())
}

// parseEndpointPairPointingRight parses an <endpoint pair pointing right>.
func (p *parser) parseEndpointPairPointingRight() (*ast.EndpointPairPointingRight, error) {
	n := &ast.EndpointPairPointingRight{}
	var err error
	n.Pos, n.Source, n.Destination, err = p.endpointPair(p.parseSourceNodeTypeAlias, func() (err error) {
		n.Connector, err = p.parseConnectorPointingRight()
		return err
	}, p.parseDestinationNodeTypeAlias)
	if err != nil {
		return nil, err
	}
	return n, nil
}

// parseEndpointPairPointingLeft parses an <endpoint pair pointing left>.
func (p *parser) parseEndpointPairPointingLeft() (*ast.EndpointPairPointingLeft, error) {
	n := &ast.EndpointPairPointingLeft{}
	var err error
	n.Pos, n.Destination, n.Source, err = p.endpointPair(p.parseDestinationNodeTypeAlias, func() error {
		_, err := p.expectSymbol("<-")
		return err
	}, p.parseSourceNodeTypeAlias)
	if err != nil {
		return nil, err
	}
	return n, nil
}

// parseEndpointPairUndirected parses an <endpoint pair undirected>.
func (p *parser) parseEndpointPairUndirected() (*ast.EndpointPairUndirected, error) {
	n := &ast.EndpointPairUndirected{}
	var err error
	n.Pos, n.Source, n.Destination, err = p.endpointPair(p.parseSourceNodeTypeAlias, func() (err error) {
		n.Connector, err = p.parseConnectorUndirected()
		return err
	}, p.parseDestinationNodeTypeAlias)
	if err != nil {
		return nil, err
	}
	return n, nil
}

// endpointPair parses the shape the three endpoint pairs share: in
// parentheses, an alias, a connector and another alias, read by first,
// connector and second in that order. It returns the pair's position and the
// two aliases as written.
func (p *parser) endpointPair(first func() (*ast.Identifier, error), connector func() error, second func() (*ast.Identifier, error)) (ast.Pos, *ast.Identifier, *ast.Identifier, error) {
	pos := p.pos()
	if err := p.openBracket("("); err != nil {
		return ast.Pos{}, nil, nil, err
	}
	a, err := first()
	if err != nil {
		return ast.Pos{}, nil, nil, err
	}
	if err := connector(); err != nil {
		return ast.Pos{}, nil, nil, err
	}
	b, err := second()
	if err != nil {
		return ast.Pos{}, nil, nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return ast.Pos{}, nil, nil, err
	}
	return pos, a, b, nil
}

// parseConnectorPointingRight parses a <connector pointing right>: TO or ->.
func (p *parser) parseConnectorPointingRight() (*ast.ConnectorPointingRight, error) {
	t := p.tok()
	if !p.acceptKeyword("TO") && !p.acceptSymbol("->") {
		return nil, p.unexpected("TO", quoteSymbol("->"))
	}
	return &ast.ConnectorPointingRight{Pos: t.pos, To: t.kind == tokWord}, nil
}

// parseConnectorUndirected parses a <connector undirected>: TO or ~.
func (p *parser) parseConnectorUndirected() (*ast.ConnectorUndirected, error) {
	t := p.tok()
	if !p.acceptKeyword("TO") && !p.acceptSymbol("~") {
		return nil, p.unexpected("TO", quoteSymbol("~"))
	}
	return &ast.ConnectorUndirected{Pos: t.pos, To: t.kind == tokWord}, nil
}

// parseSourceNodeTypeAlias parses a <source node type alias>, which is a
// <regular identifier>.
func (p *parser) parseSourceNodeTypeAlias() (*ast.Identifier, error) {
	return p.regularAs("source node type alias")
}

// parseDestinationNodeTypeAlias parses a <destination node type alias>, which
// is a <regular identifier>.
func (p *parser) parseDestinationNodeTypeAlias() (*ast.Identifier, error) {
	return p.regularAs("destination node type alias")
}

// atEdgeKind reports whether the current token is an <edge kind>.
func (p *parser) atEdgeKind() bool { return p.atKeyword("DIRECTED") || p.atKeyword("UNDIRECTED") }

// peekEdgeSynonym reports whether the token n places ahead is an <edge
// synonym>.
func (p *parser) peekEdgeSynonym(n int) bool {
	return p.peekKeyword(n, "EDGE") || p.peekKeyword(n, "RELATIONSHIP")
}

// patternTypeIsName reports whether TYPE, the current token, just after an
// <edge type pattern>'s synonym, is its <edge type name> rather than the
// optional keyword. A pattern's name is followed by the parenthesis of its
// first node type reference, so TYPE is the name right before (, and the
// keyword anywhere else: EDGE TYPE CONNECTING (a)-[=>]->(b) names the edge
// type CONNECTING.
func (p *parser) patternTypeIsName() bool { return p.peekSymbol(1, "(") }

// phraseTypeIsName reports whether TYPE, the current token, just after an
// <edge type phrase>'s synonym, is the name in its <edge type phrase filler>
// rather than the optional keyword. A phrase filler is not empty, so TYPE is
// the name right before CONNECTING (, and the keyword anywhere else, including
// where both readings parse.
func (p *parser) phraseTypeIsName() bool {
	return p.peekKeyword(1, "CONNECTING") && p.peekSymbol(2, "(")
}

// phraseHasName reports whether the <edge type phrase filler> at the current
// token opens with an <edge type name>. A name is an <identifier>; a filler
// opens with a <label set phrase>, an <implies> or a brace, and of those only
// LABEL and LABELS, non-reserved, are identifiers too. The filler reading wins
// when an <edge type filler> starting here reaches CONNECTING (, which is what
// must follow the phrase filler; otherwise an identifier here is the name. The
// two readings never both parse: under the filler reading LABEL's label name
// is the token the name reading needs to open a filler or be CONNECTING (.
func (p *parser) phraseHasName() bool {
	if !p.atIdentifier() {
		return false
	}
	e := edgeTypeFillerEnd(p, 0)
	return e < 0 || !p.peekKeyword(e, "CONNECTING") || !p.peekSymbol(e+1, "(")
}

// atEdgeTypeFiller reports whether the current token can open an <edge type
// filler>.
func (p *parser) atEdgeTypeFiller() bool {
	return p.atLabelSetPhrase() || p.atImplies() || p.atSymbol("{")
}

// atLabelSetPhrase reports whether the current token opens a <label set
// phrase>: LABEL, LABELS, IS or a colon.
func (p *parser) atLabelSetPhrase() bool {
	return p.atKeyword("LABEL") || p.atKeyword("LABELS") || p.atKeyword("IS") || p.atSymbol(":")
}

// peekImplies reports whether the token n places ahead is an <implies>.
func (p *parser) peekImplies(n int) bool {
	return p.peekSymbol(n, "=>") || p.peekKeyword(n, "IMPLIES")
}

// isIdentifier reports whether t is an <identifier>.
func isIdentifier(t token) bool {
	return t.kind == tokDelimited || isRegularIdentifier(t)
}

// isRegularIdentifier reports whether t is a <regular identifier>.
func isRegularIdentifier(t token) bool {
	return t.kind == tokWord && !isReserved(t.text)
}

// The recognisers below find where a production would end, n tokens ahead,
// without consuming anything or building a node: phraseHasName needs to know
// whether an <edge type filler> reaches CONNECTING ( before it parses either
// reading. Each returns the offset just past the production, or -1 when it does
// not start at n. They read the token shapes of area LABEL's productions only
// as far as finding an end needs; parsing them is still area LABEL's.

// edgeTypeFillerEnd recognises an <edge type filler>: [label set phrase]
// [implies] [label set phrase] [property types], where an <implies> must
// follow a first label set phrase that is not followed by property types.
func edgeTypeFillerEnd(p *parser, n int) int {
	first := labelSetPhraseEnd(p, n)
	if first > 0 {
		n = first
	}
	if p.peekImplies(n) {
		n++
		if e := labelSetPhraseEnd(p, n); e > 0 {
			n = e
		}
		if e := braceEnd(p, n); e > 0 {
			n = e
		}
		return n
	}
	if e := braceEnd(p, n); e > 0 {
		return e
	}
	if first > 0 {
		return first
	}
	return -1
}

// labelSetPhraseEnd recognises a <label set phrase>: LABEL and one label name,
// or LABELS, IS or a colon and label names joined by ampersands.
func labelSetPhraseEnd(p *parser, n int) int {
	switch t := p.peek(n); {
	case isKeyword(t, "LABEL"):
		if isIdentifier(p.peek(n + 1)) {
			return n + 2
		}
	case isKeyword(t, "LABELS"), isKeyword(t, "IS"), isSymbol(t, ":"):
		if !isIdentifier(p.peek(n + 1)) {
			return -1
		}
		n += 2
		for p.peekSymbol(n, "&") && isIdentifier(p.peek(n+1)) {
			n += 2
		}
		return n
	}
	return -1
}

// braceEnd recognises a braced group such as a <property types
// specification>: the offset just past the brace that closes the one at n.
func braceEnd(p *parser, n int) int {
	if !p.peekSymbol(n, "{") {
		return -1
	}
	depth := 0
	for i := n; ; i++ {
		t := p.peek(i)
		switch {
		case t.kind == tokEOF || t.kind == tokError:
			return -1
		case isSymbol(t, "{"):
			depth++
		case isSymbol(t, "}"):
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
}
