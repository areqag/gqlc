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
// type specification or an edge type specification, as elementTypeAhead
// decides.
func (p *parser) parseElementTypeSpecification() (ast.ElementTypeSpecification, error) {
	which, err := p.elementTypeAhead()
	if err != nil {
		return nil, err
	}
	if which == "edge type specification" {
		return widen[ast.ElementTypeSpecification](p.parseEdgeTypeSpecification())
	}
	return widen[ast.ElementTypeSpecification](p.parseNodeTypeSpecification())
}

// elementTypeAhead returns the name of the <element type specification>
// alternative that opens at the current token, consuming nothing, or a
// *SyntaxError when neither does.
//
// A <node type specification> opens with NODE or VERTEX, or with the ( of a
// <node type pattern>. An <edge type specification> opens with DIRECTED,
// UNDIRECTED, EDGE or RELATIONSHIP, or with the ( of the source node type
// reference of an <edge type pattern>. Both opening with (, the token after the
// ( 's matching ) decides: an edge's arc opens there, with -[ <-[ or ~[, and a
// node type pattern has ended. Input that ends, or fails to lex, before the )
// is matched is left to the node type pattern to report.
func (p *parser) elementTypeAhead() (string, error) {
	t := p.tok()
	switch {
	case isKeyword(t, "NODE") || isKeyword(t, "VERTEX"):
		return "node type specification", nil
	case isKeyword(t, "EDGE") || isKeyword(t, "RELATIONSHIP") ||
		isKeyword(t, "DIRECTED") || isKeyword(t, "UNDIRECTED"):
		return "edge type specification", nil
	case isSymbol(t, "("):
		return p.parenthesizedElementAhead(), nil
	}
	return "", p.unexpected(production("element type specification"))
}

// parenthesizedElementAhead returns the name of the <element type
// specification> alternative that opens with the ( at the current token, as
// elementTypeAhead describes.
func (p *parser) parenthesizedElementAhead() string {
	depth := 0
	for n := 0; ; n++ {
		t := p.peek(n)
		switch {
		case t.kind == tokEOF || t.kind == tokError:
			return "node type specification"
		case isSymbol(t, "("):
			depth++
		case isSymbol(t, ")"):
			depth--
		}
		if depth > 0 {
			continue
		}
		if after := p.peek(n + 1); isSymbol(after, "-[") || isSymbol(after, "<-[") || isSymbol(after, "~[") {
			return "edge type specification"
		}
		return "node type specification"
	}
}
