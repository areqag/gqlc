package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area NEST, bead gqlc-ie2fj.2.2: the nested graph type specification of ISO
// 18.1, the braces and the comma-separated list of node and edge types inside
// them. The node and edge types themselves are areas NODE and EDGE's;
// elementTypeAhead decides which of the two each element is.

// parseNestedGraphTypeSpecification parses a <nested graph type
// specification>: a graph type specification body between braces. Areas CAT,
// STMT and VCON call it.
func (p *parser) parseNestedGraphTypeSpecification() (*ast.NestedGraphTypeSpecification, error) {
	pos := p.pos()
	if err := p.openBracket("{"); err != nil {
		return nil, err
	}
	body, err := p.parseGraphTypeSpecificationBody()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return &ast.NestedGraphTypeSpecification{Pos: pos, Body: body}, nil
}

// parseGraphTypeSpecificationBody parses a <graph type specification body>,
// which is an <element type list>, and returns that list's node.
func (p *parser) parseGraphTypeSpecificationBody() (*ast.ElementTypeList, error) {
	return p.parseElementTypeList()
}

// parseElementTypeList parses an <element type list>: element type
// specifications separated by commas. ISO allows no comma after the last.
func (p *parser) parseElementTypeList() (*ast.ElementTypeList, error) {
	list := &ast.ElementTypeList{Pos: p.pos()}
	for {
		e, err := p.parseElementTypeSpecification()
		if err != nil {
			return nil, err
		}
		list.Elements = append(list.Elements, e)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseElementTypeSpecification parses an <element type specification>: a node
// type specification or an edge type specification. A keyword says which,
// and an element that opens with a parenthesis is read by
// parenthesizedElementType.
func (p *parser) parseElementTypeSpecification() (ast.ElementTypeSpecification, error) {
	t := p.tok()
	switch {
	case isKeyword(t, "NODE") || isKeyword(t, "VERTEX"):
		return widen[ast.ElementTypeSpecification](p.parseNodeTypeSpecification())
	case isKeyword(t, "EDGE") || isKeyword(t, "RELATIONSHIP") ||
		isKeyword(t, "DIRECTED") || isKeyword(t, "UNDIRECTED"):
		return widen[ast.ElementTypeSpecification](p.parseEdgeTypeSpecification())
	case isSymbol(t, "("):
		return p.parenthesizedElementType()
	}
	return nil, p.unexpected(production("element type specification"))
}

// parenthesizedElementType parses an element that opens with the ( at the
// current token: a <node type pattern>, or an <edge type pattern> whose first
// node type reference that parenthesis opens. Areas NEST and VCON call it. The
// node is a *ast.NodeTypePattern or a *ast.EdgeTypePattern.
//
// Decision (bd gqlc-ie2fj.2.22): the parenthesis is read once, as a node type
// pattern, and the token after its ) decides: an arc, -[ <-[ or ~[, makes it the
// edge's first node type reference, and the edge is read on from there. What a
// <source node type reference> or <destination node type reference> holds in
// its parentheses, an alias or an optional filler, a node type pattern holds
// too, so nothing an edge accepts is lost. The alternative, finding the
// matching ) by lookahead before parsing either, lexed and buffered every
// token to that ), or to the end of input when there is none, so a graph type
// refused at its start still read all of its input first. The cost of the
// decision is in the errors: a parenthesis that fails inside reports a node
// type pattern's error, and one that holds an alias and a filler and is
// followed by an arc fails at the filler, expecting the ) that would have
// ended an alias-only reference (TestParenthesizedElement).
func (p *parser) parenthesizedElementType() (ast.ElementTypeSpecification, error) {
	pos := p.pos()
	n, err := p.parseNodeTypePattern()
	if err != nil {
		return nil, err
	}
	if !p.peekArc(0) {
		return n, nil
	}
	if n.Alias != nil && n.Filler != nil {
		at := n.Filler.Position()
		return nil, &SyntaxError{Pos: at, Found: p.tokenAt(at).describe(), Expected: []string{quoteSymbol(")")}}
	}
	endpoints, err := p.edgeEndpointsAfter(pos, n)
	if err != nil {
		return nil, err
	}
	return &ast.EdgeTypePattern{Pos: pos, Endpoints: endpoints}, nil
}

// edgeEndpointsAfter reads the rest of an edge type pattern's endpoints, at
// pos, from the arc at the current token, after first, the node type pattern
// that spells its first node type reference: the source of an edge pointing
// right or undirected, and the destination of one pointing left.
func (p *parser) edgeEndpointsAfter(pos ast.Pos, first *ast.NodeTypePattern) (ast.EdgeTypePatternEndpoints, error) {
	var err error
	switch {
	case p.atSymbol("-["):
		e := &ast.EdgeTypePatternPointingRight{Pos: pos}
		if e.Source, err = nodeTypeReferenceOf[ast.SourceNodeTypeReference](pos, first); err != nil {
			return nil, err
		}
		if e.Arc, err = p.parseArcTypePointingRight(); err != nil {
			return nil, err
		}
		e.Destination, err = p.parseDestinationNodeTypeReference()
		return e, err
	case p.atSymbol("<-["):
		e := &ast.EdgeTypePatternPointingLeft{Pos: pos}
		if e.Destination, err = nodeTypeReferenceOf[ast.DestinationNodeTypeReference](pos, first); err != nil {
			return nil, err
		}
		if e.Arc, err = p.parseArcTypePointingLeft(); err != nil {
			return nil, err
		}
		e.Source, err = p.parseSourceNodeTypeReference()
		return e, err
	}
	e := &ast.EdgeTypePatternUndirected{Pos: pos}
	if e.Source, err = nodeTypeReferenceOf[ast.SourceNodeTypeReference](pos, first); err != nil {
		return nil, err
	}
	if e.Arc, err = p.parseArcTypeUndirected(); err != nil {
		return nil, err
	}
	e.Destination, err = p.parseDestinationNodeTypeReference()
	return e, err
}

// nodeTypeReferenceOf returns, as R, the node type reference at pos that the
// node type pattern n, which holds no more than an alias or a filler, spells:
// a *ast.NodeTypeReferenceAlias or a *ast.NodeTypeReferenceFiller, which are
// alternatives of both <source node type reference> and <destination node
// type reference>.
func nodeTypeReferenceOf[R ast.Node](pos ast.Pos, n *ast.NodeTypePattern) (R, error) {
	if n.Alias != nil {
		return widen[R](&ast.NodeTypeReferenceAlias{Pos: pos, Alias: n.Alias}, nil)
	}
	return widen[R](&ast.NodeTypeReferenceFiller{Pos: pos, Filler: n.Filler}, nil)
}

// tokenAt lexes again the token at pos, which the parse has consumed. It is a
// lexer's next, not the cursor's: the cursor does not move.
func (p *parser) tokenAt(pos ast.Pos) token {
	return p.relex(token{pos: pos}).next()
}
