package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area STMT, bead gqlc-ie2fj.2.2: the graph type statements of ISO 12.6, the
// graph type's name and source, <graph expression> and <typed>.
//
// <graph expression> is where the graph-type DDL closure meets the rest of the
// grammar: of its four alternatives, <object name or binding variable> is a
// regular identifier, and the other three belong to areas PROC and CAT, which
// reach value expressions and so query expressions. parseGraphExpression only
// decides which alternative opens at the current token (graphExpressionAhead)
// and calls its parse function, so LIKE CURRENT_GRAPH, LIKE /s/g and LIKE
// VARIABLE x report those areas' productions as unimplemented until they land,
// and LIKE g parses today.

// parseCreateGraphTypeStatement parses a <create graph type statement>:
//
//	CREATE [PROPERTY] GRAPH TYPE [IF NOT EXISTS] <name> <source>
//	CREATE OR REPLACE [PROPERTY] GRAPH TYPE <name> <source>
//
// Area CAT calls it.
func (p *parser) parseCreateGraphTypeStatement() (*ast.CreateGraphTypeStatement, error) {
	t, err := p.expectKeyword("CREATE")
	if err != nil {
		return nil, err
	}
	stmt := &ast.CreateGraphTypeStatement{Pos: t.pos}
	if p.acceptKeyword("OR") {
		if _, err := p.expectKeyword("REPLACE"); err != nil {
			return nil, err
		}
		stmt.OrReplace = true
	}
	stmt.Property = p.acceptKeyword("PROPERTY")
	if _, err := p.expectKeywords("GRAPH", "TYPE"); err != nil {
		return nil, err
	}
	if !stmt.OrReplace && p.acceptKeyword("IF") {
		if _, err := p.expectKeywords("NOT", "EXISTS"); err != nil {
			return nil, err
		}
		stmt.IfNotExists = true
	}
	if stmt.Name, err = p.parseCatalogGraphTypeParentAndName(); err != nil {
		return nil, err
	}
	if stmt.Source, err = p.parseGraphTypeSource(); err != nil {
		return nil, err
	}
	return stmt, nil
}

// parseDropGraphTypeStatement parses a <drop graph type statement>: DROP
// [PROPERTY] GRAPH TYPE [IF EXISTS] and the graph type's name. Area CAT calls
// it.
func (p *parser) parseDropGraphTypeStatement() (*ast.DropGraphTypeStatement, error) {
	t, err := p.expectKeyword("DROP")
	if err != nil {
		return nil, err
	}
	stmt := &ast.DropGraphTypeStatement{Pos: t.pos}
	stmt.Property = p.acceptKeyword("PROPERTY")
	if _, err := p.expectKeywords("GRAPH", "TYPE"); err != nil {
		return nil, err
	}
	if p.acceptKeyword("IF") {
		if _, err := p.expectKeyword("EXISTS"); err != nil {
			return nil, err
		}
		stmt.IfExists = true
	}
	if stmt.Name, err = p.parseCatalogGraphTypeParentAndName(); err != nil {
		return nil, err
	}
	return stmt, nil
}

// parseGraphTypeSource parses a <graph type source>: [AS] COPY OF ..., LIKE
// ..., or [AS] and a nested graph type specification. LIKE takes no AS.
func (p *parser) parseGraphTypeSource() (*ast.GraphTypeSource, error) {
	src := &ast.GraphTypeSource{Pos: p.pos()}
	src.As = p.acceptKeyword("AS")
	var err error
	switch {
	case p.atKeyword("COPY"):
		src.Copy, err = p.parseCopyOfGraphType()
	case p.atSymbol("{"):
		src.Nested, err = p.parseNestedGraphTypeSpecification()
	case p.atKeyword("LIKE") && !src.As:
		src.Like, err = p.parseGraphTypeLikeGraph()
	case src.As:
		return nil, p.unexpected("COPY", quoteSymbol("{"))
	default:
		return nil, p.unexpected("AS", "COPY", "LIKE", quoteSymbol("{"))
	}
	if err != nil {
		return nil, err
	}
	return src, nil
}

// parseCopyOfGraphType parses a <copy of graph type>: COPY OF and a graph type
// reference or an external object reference.
//
// The two are told apart by the token after OF: a <graph type reference> opens
// where atGraphTypeReference (area REF) says, and anything else goes to
// <external object reference>. Area REF reads that production as having no
// syntax, so it opens with no token at all and the two cannot overlap: no
// tie-break is needed here, and the else-branch always refuses, expecting the
// production by name (bd gqlc-ie2fj.2.9, pinned by TestParseCopyOfGraphType).
func (p *parser) parseCopyOfGraphType() (*ast.CopyOfGraphType, error) {
	t, err := p.expectKeywords("COPY", "OF")
	if err != nil {
		return nil, err
	}
	cp := &ast.CopyOfGraphType{Pos: t.pos}
	if p.atGraphTypeReference() {
		cp.Reference, err = p.parseGraphTypeReference()
	} else {
		cp.External, err = p.parseExternalObjectReference()
	}
	if err != nil {
		return nil, err
	}
	return cp, nil
}

// parseGraphTypeLikeGraph parses a <graph type like graph>: LIKE and a graph
// expression. Area CAT calls it.
func (p *parser) parseGraphTypeLikeGraph() (*ast.GraphTypeLikeGraph, error) {
	t, err := p.expectKeyword("LIKE")
	if err != nil {
		return nil, err
	}
	g, err := p.parseGraphExpression()
	if err != nil {
		return nil, err
	}
	return &ast.GraphTypeLikeGraph{Pos: t.pos, Graph: g}, nil
}

// parseCatalogGraphTypeParentAndName parses a <catalog graph type parent and
// name>: an optional catalog object parent reference (area REF), then a graph
// type name, as catalogParentAndName (area CAT) reads every <catalog ... parent
// and name>. Area REF calls it.
func (p *parser) parseCatalogGraphTypeParentAndName() (*ast.CatalogGraphTypeParentAndName, error) {
	pos, parent, name, err := p.catalogParentAndName("catalog graph type parent and name", p.parseGraphTypeName)
	if err != nil {
		return nil, err
	}
	return &ast.CatalogGraphTypeParentAndName{Pos: pos, Parent: parent, Name: name}, nil
}

// parseGraphExpression parses a <graph expression>, calling the parse function
// of the alternative graphExpressionAhead says opens here. Areas CAT, PROC,
// PROG, QRES and VEXP call it.
func (p *parser) parseGraphExpression() (ast.GraphExpression, error) {
	switch p.graphExpressionAhead() {
	case "current graph":
		return widen[ast.GraphExpression](p.parseCurrentGraph())
	case "graph reference":
		return widen[ast.GraphExpression](p.parseGraphReference())
	case "object name or binding variable":
		return widen[ast.GraphExpression](p.parseObjectNameOrBindingVariable())
	}
	return widen[ast.GraphExpression](p.parseObjectExpressionPrimary())
}

// graphExpressionAhead returns the name of the <graph expression> alternative
// that opens at the current token, consuming nothing:
//
//   - <current graph>: CURRENT_GRAPH or CURRENT_PROPERTY_GRAPH.
//   - <graph reference>: HOME_GRAPH, HOME_PROPERTY_GRAPH, a <delimited graph
//     name>, a $$ <reference parameter specification>, or a <catalog object
//     parent reference> (atCatalogObjectParentReference, area REF) before a
//     graph name.
//   - <object name or binding variable>: any other regular identifier.
//   - <object expression primary>: everything else, VARIABLE and ( among it;
//     area PROC's parse function reports what cannot open one.
//
// ISO's grammar is ambiguous at x.y: a <graph reference> naming graph y under
// object x, or a <property reference> (an <object expression primary>) to
// property y of x. The graph reference is taken. The property reading is still
// written VARIABLE x.y or (x.y), which is what ISO's VARIABLE prefix is for.
func (p *parser) graphExpressionAhead() string {
	t := p.tok()
	switch {
	case isKeyword(t, "CURRENT_GRAPH") || isKeyword(t, "CURRENT_PROPERTY_GRAPH"):
		return "current graph"
	case isKeyword(t, "HOME_GRAPH") || isKeyword(t, "HOME_PROPERTY_GRAPH"):
		return "graph reference"
	case t.kind == tokDelimited || t.kind == tokSubstitutedParameter || p.atCatalogObjectParentReference():
		return "graph reference"
	case t.kind == tokWord && !isReserved(t.text):
		return "object name or binding variable"
	}
	return "object expression primary"
}

// parseTyped parses a <typed>: the <double colon> or TYPED. Areas CAT, LABEL,
// PRED, PROC and VCON call it.
func (p *parser) parseTyped() (*ast.Typed, error) {
	t := p.tok()
	switch {
	case isSymbol(t, "::"):
		p.next()
		return &ast.Typed{Pos: t.pos}, nil
	case isKeyword(t, "TYPED"):
		p.next()
		return &ast.Typed{Pos: t.pos, Keyword: true}, nil
	}
	return nil, p.unexpected(quoteSymbol("::"), "TYPED")
}
