package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area NEST, bead gqlc-ie2fj.2.2: the nested graph type specification of ISO
// 18.1, the braces and the comma-separated list of node and edge types inside
// them. The node and edge types themselves are areas NODE and EDGE's;
// parseElementTypeSpecification and parenthesizedElementType decide which of
// the two each element is.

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
// decision is in the errors. Input an edge accepts gives the tree EDGE's own
// parse gives, but a parenthesis that fails inside reports a node type
// pattern's error, which may stand at another position, and in other words,
// than the error a node type reference would have reported: (a b) fails at b
// rather than at a, (LABEL LABEL x) at the first LABEL rather than at x. One
// that holds an alias and a filler and is followed by an arc fails at the
// alias, as nodeTypeReference fails it (TestParenthesizedElement,
// TestParenthesizedEdgeMatchesEdge).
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
		at := n.Alias.Position()
		return nil, &SyntaxError{Pos: at, Found: p.tokenAt(at).describe(), Expected: []string{production("node type filler")}}
	}
	endpoints, err := p.edgeTypePatternEndpointsAfter(pos, nodeTypeReferenceOf(pos, n))
	if err != nil {
		return nil, err
	}
	return &ast.EdgeTypePattern{Pos: pos, Endpoints: endpoints}, nil
}

// tokenAt lexes again the token at pos, which the parse has consumed. It is a
// lexer's next, not the cursor's: the cursor does not move.
func (p *parser) tokenAt(pos ast.Pos) token {
	return p.relex(token{pos: pos}).next()
}
