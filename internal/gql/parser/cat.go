package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area CAT, bead gqlc-ie2fj.6.3.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area CAT owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area CAT writes it;
// area CAT replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// The foundation wrote the productions below so that ParseProgram reads the
// catalog statements the schema parser reads today, in ISO's shape, and hands
// the graph type statements to area STMT. Area CAT owns them from here.

// parseLinearCatalogModifyingStatement parses a <linear catalog-modifying
// statement>: simple catalog-modifying statements, one after another, as many
// as open with CREATE, DROP or CALL.
func (p *parser) parseLinearCatalogModifyingStatement() (*ast.LinearCatalogModifyingStatement, error) {
	stmt := &ast.LinearCatalogModifyingStatement{Pos: p.pos()}
	for {
		simple, err := p.parseSimpleCatalogModifyingStatement()
		if err != nil {
			return nil, err
		}
		stmt.Statements = append(stmt.Statements, simple)
		if p.statementStart() != "linear catalog-modifying statement" {
			return stmt, nil
		}
	}
}

// parseSimpleCatalogModifyingStatement parses a <simple catalog-modifying
// statement>: a CALL statement, or a primitive one.
func (p *parser) parseSimpleCatalogModifyingStatement() (ast.SimpleCatalogModifyingStatement, error) {
	if p.atKeyword("CALL") || p.atKeyword("OPTIONAL") {
		return widen[ast.SimpleCatalogModifyingStatement](p.parseCallCatalogModifyingProcedureStatement())
	}
	return widen[ast.SimpleCatalogModifyingStatement](p.parsePrimitiveCatalogModifyingStatement())
}

// parseCallCatalogModifyingProcedureStatement parses a <call catalog-modifying
// procedure statement>, which is a <call procedure statement>.
func (p *parser) parseCallCatalogModifyingProcedureStatement() (*ast.CallCatalogModifyingProcedureStatement, error) {
	pos := p.pos()
	call, err := p.parseCallProcedureStatement()
	if err != nil {
		return nil, err
	}
	return &ast.CallCatalogModifyingProcedureStatement{Pos: pos, Call: call}, nil
}

// parsePrimitiveCatalogModifyingStatement parses a <primitive catalog-modifying
// statement>. primitiveAhead decides which of the six statements opens here;
// the graph type statements go to area STMT.
func (p *parser) parsePrimitiveCatalogModifyingStatement() (ast.PrimitiveCatalogModifyingStatement, error) {
	which, err := p.primitiveAhead()
	if err != nil {
		return nil, err
	}
	switch which {
	case "create graph type statement":
		return widen[ast.PrimitiveCatalogModifyingStatement](p.parseCreateGraphTypeStatement())
	case "drop graph type statement":
		return widen[ast.PrimitiveCatalogModifyingStatement](p.parseDropGraphTypeStatement())
	case "create schema statement":
		return widen[ast.PrimitiveCatalogModifyingStatement](p.parseCreateSchemaStatement())
	case "drop schema statement":
		return widen[ast.PrimitiveCatalogModifyingStatement](p.parseDropSchemaStatement())
	case "create graph statement":
		return widen[ast.PrimitiveCatalogModifyingStatement](p.parseCreateGraphStatement())
	}
	return widen[ast.PrimitiveCatalogModifyingStatement](p.parseDropGraphStatement())
}

// primitiveAhead reads ahead from the CREATE or DROP at the current token,
// without consuming anything, and returns the name of the <primitive
// catalog-modifying statement> that opens here, or a *SyntaxError when none
// does.
//
// ISO's grammar is ambiguous here. TYPE is non-reserved, so CREATE GRAPH TYPE t
// ... can also be a <create graph statement> creating a graph named TYPE, and
// DROP GRAPH TYPE t a <drop graph statement>. The graph type reading is taken
// whenever the token after TYPE can open what a graph type statement needs
// next, IF or a <catalog graph type parent and name>, as the schema parser
// does (bd gqlc-jjot2.37). Only a token that cannot (ANY, TYPED, ::, {, LIKE,
// or the end of the statement) leaves the graph reading.
func (p *parser) primitiveAhead() (string, error) {
	create := p.atKeyword("CREATE")
	if !create && !p.atKeyword("DROP") {
		return "", p.unexpected("CREATE", "DROP")
	}
	if p.peekKeyword(1, "SCHEMA") {
		return map[bool]string{true: "create schema statement", false: "drop schema statement"}[create], nil
	}
	n, err := p.graphKeywordAhead(create)
	if err != nil {
		return "", err
	}
	graphType := p.peekKeyword(n+1, "TYPE") && p.atGraphTypeNameAhead(n+2)
	switch {
	case create && graphType:
		return "create graph type statement", nil
	case create:
		return "create graph statement", nil
	case graphType:
		return "drop graph type statement", nil
	}
	return "drop graph statement", nil
}

// graphKeywordAhead returns how many tokens past the current CREATE or DROP
// its GRAPH stands, past an OR REPLACE after CREATE and a PROPERTY, or a
// *SyntaxError when no GRAPH stands there.
func (p *parser) graphKeywordAhead(create bool) (int, error) {
	n := 1
	expected := []string{"SCHEMA", "PROPERTY", "GRAPH"}
	if create {
		expected = append(expected, "OR")
		if p.peekKeyword(n, "OR") && p.peekKeyword(n+1, "REPLACE") {
			n += 2
		}
	}
	if p.peekKeyword(n, "PROPERTY") {
		n++
	}
	if !p.peekKeyword(n, "GRAPH") {
		return 0, p.unexpectedAhead(n, expected...)
	}
	return n, nil
}

// atGraphTypeNameAhead reports whether the token n places ahead can open what a
// graph type statement wants after GRAPH TYPE: IF, or a <catalog graph type
// parent and name>, which opens with an identifier, a $$ parameter, or the
// / .. . HOME_SCHEMA CURRENT_SCHEMA that open a schema reference.
func (p *parser) atGraphTypeNameAhead(n int) bool {
	return p.peekKeyword(n, "IF") || p.catalogReferenceAhead(n)
}

// parseCreateSchemaStatement parses a <create schema statement>.
func (p *parser) parseCreateSchemaStatement() (*ast.CreateSchemaStatement, error) {
	t, err := p.expectKeywords("CREATE", "SCHEMA")
	if err != nil {
		return nil, err
	}
	stmt := &ast.CreateSchemaStatement{Pos: t.pos}
	if stmt.IfNotExists, err = p.ifNotExists(); err != nil {
		return nil, err
	}
	if stmt.Schema, err = p.parseCatalogSchemaParentAndName(); err != nil {
		return nil, err
	}
	return stmt, nil
}

// parseDropSchemaStatement parses a <drop schema statement>.
func (p *parser) parseDropSchemaStatement() (*ast.DropSchemaStatement, error) {
	t, err := p.expectKeywords("DROP", "SCHEMA")
	if err != nil {
		return nil, err
	}
	stmt := &ast.DropSchemaStatement{Pos: t.pos}
	if stmt.IfExists, err = p.ifExists(); err != nil {
		return nil, err
	}
	if stmt.Schema, err = p.parseCatalogSchemaParentAndName(); err != nil {
		return nil, err
	}
	return stmt, nil
}

// parseCatalogSchemaParentAndName parses a <catalog schema parent and name>: an
// <absolute directory path> (area REF) and a <schema name>. The directory path
// takes every directory and solidus there is, which leaves the schema name the
// last name, the one no solidus follows.
//
// A directory path always opens with a solidus, which is checked here, before
// area REF is called, so that the refusal of anything else reads the same
// whether or not area REF has landed.
func (p *parser) parseCatalogSchemaParentAndName() (*ast.CatalogSchemaParentAndName, error) {
	t := p.tok()
	if !isSymbol(t, "/") {
		return nil, p.unexpected(quoteSymbol("/"))
	}
	dir, err := p.parseAbsoluteDirectoryPath()
	if err != nil {
		return nil, err
	}
	name, err := p.parseSchemaName()
	if err != nil {
		return nil, err
	}
	return &ast.CatalogSchemaParentAndName{Pos: t.pos, Directory: dir, Name: name}, nil
}

// parseCreateGraphStatement parses a <create graph statement>: CREATE, then
// [PROPERTY] GRAPH [IF NOT EXISTS] or OR REPLACE [PROPERTY] GRAPH, the graph,
// its type, open or of, and an optional source.
func (p *parser) parseCreateGraphStatement() (*ast.CreateGraphStatement, error) {
	stmt, err := p.createGraphHead()
	if err != nil {
		return nil, err
	}
	if stmt.Graph, err = p.createdGraphName(); err != nil {
		return nil, err
	}
	if stmt.Open, stmt.Of, err = p.createdGraphType(); err != nil {
		return nil, err
	}
	if p.atKeyword("AS") {
		if stmt.Source, err = p.parseGraphSource(); err != nil {
			return nil, err
		}
	}
	return stmt, nil
}

// createdGraphName reads the <catalog graph parent and name> of a <create
// graph statement>.
//
// gqlc's reading (bd gqlc-ie2fj.2.13): TYPED is optional in an <of graph
// type>, so a graph type reference may follow the graph's name directly, and
// ISO's grammar then lets the parent reference end in two places. In CREATE
// GRAPH /g gt the parent is either the root, with graph g of type gt, or schema
// g, with graph gt and no type, which the statement refuses. Area REF takes the
// longer parent wherever its caller does not say otherwise (ref.go); here the
// longer parent is taken only if the graph's type can open after the name it
// leaves (graphNameThenTypeAhead), so /g gt is the root, graph g and type gt,
// and /s g gt still schema s, graph g and type gt. Where both readings parse,
// as in /g PROPERTY GRAPH { ... }, [PROPERTY] GRAPH before a brace is read as
// the keywords of a nested graph type specification, not a graph named
// PROPERTY or GRAPH. Pinned by TestCreateGraphParentEndsBeforeTheType.
func (p *parser) createdGraphName() (*ast.CatalogGraphParentAndName, error) {
	pos, parent, name, err := p.catalogParentAndNameThen("catalog graph parent and name", p.parseGraphName, p.graphNameThenTypeAhead)
	if err != nil {
		return nil, err
	}
	return &ast.CatalogGraphParentAndName{Pos: pos, Parent: parent, Name: name}, nil
}

// graphNameThenTypeAhead reports whether a graph name can stand n tokens ahead
// with the created graph's type after it: the name is not the [PROPERTY] GRAPH
// that opens a nested graph type specification, and what follows it opens an
// <open graph type> or an <of graph type>, as createdGraphType decides it
// (createdGraphTypeAhead), so the parent split and the type parser cannot
// disagree (bd gqlc-ie2fj.2.26; TestGraphNameThenTypeMatchesCreatedGraphType).
func (p *parser) graphNameThenTypeAhead(n int) bool {
	if p.nestedGraphTypeAhead(n) > 0 {
		return false
	}
	_, open, of := p.createdGraphTypeAhead(n + 1)
	return open || of
}

// createGraphHead reads a <create graph statement> up to the graph: CREATE,
// and [PROPERTY] GRAPH [IF NOT EXISTS] or OR REPLACE [PROPERTY] GRAPH.
func (p *parser) createGraphHead() (*ast.CreateGraphStatement, error) {
	t, err := p.expectKeyword("CREATE")
	if err != nil {
		return nil, err
	}
	stmt := &ast.CreateGraphStatement{Pos: t.pos}
	if p.acceptKeyword("OR") {
		if _, err := p.expectKeyword("REPLACE"); err != nil {
			return nil, err
		}
		stmt.OrReplace = true
	}
	if stmt.Property, err = p.propertyGraph(); err != nil {
		return nil, err
	}
	if !stmt.OrReplace {
		if stmt.IfNotExists, err = p.ifNotExists(); err != nil {
			return nil, err
		}
	}
	return stmt, nil
}

// createdGraphType reads the type of a <create graph statement>: an <open
// graph type> or an <of graph type>, of which exactly one is returned. Past a
// <typed>, ANY decides between them.
func (p *parser) createdGraphType() (*ast.OpenGraphType, ast.OfGraphType, error) {
	n, open, of := p.createdGraphTypeAhead(0)
	switch {
	case open:
		t, err := p.parseOpenGraphType()
		return t, nil, err
	case of:
		of, err := p.parseOfGraphType()
		return nil, of, err
	case n == 0:
		return nil, nil, p.unexpected(production("open graph type"), production("of graph type"))
	}
	return nil, nil, p.unexpectedAhead(n, "ANY", "PROPERTY", "GRAPH", quoteSymbol("{"), production("graph type reference"))
}

// createdGraphTypeAhead looks at the type of a <create graph statement> that
// opens n tokens ahead: it returns how many tokens its <typed> takes, and
// whether ANY after that opens an <open graph type> or the rest opens an <of
// graph type>. createdGraphType and graphNameThenTypeAhead both decide by it.
func (p *parser) createdGraphTypeAhead(n int) (typed int, open, of bool) {
	typed = p.typedAt(n)
	open = p.peekKeyword(n+typed, "ANY")
	return typed, open, !open && p.ofGraphTypeAt(n+typed, typed > 0)
}

// parseOpenGraphType parses an <open graph type>: an optional <typed> (area
// STMT), ANY, and an optional [PROPERTY] GRAPH.
func (p *parser) parseOpenGraphType() (*ast.OpenGraphType, error) {
	open := &ast.OpenGraphType{Pos: p.pos()}
	switch n := p.typedAhead(); {
	case n == 0 && !p.atKeyword("ANY"):
		return nil, p.unexpected(quoteSymbol("::"), "TYPED", "ANY")
	case !p.peekKeyword(n, "ANY"):
		return nil, p.unexpectedAhead(n, "ANY")
	case n > 0:
		typed, err := p.parseTyped()
		if err != nil {
			return nil, err
		}
		open.Typed = typed
	}
	p.next() // ANY
	if p.atKeyword("PROPERTY") || p.atKeyword("GRAPH") {
		property, err := p.propertyGraph()
		if err != nil {
			return nil, err
		}
		open.Graph, open.Property = true, property
	}
	return open, nil
}

// parseOfGraphType parses an <of graph type>: a <graph type like graph> (area
// STMT), or an optional <typed> and then a <graph type reference> (area REF) or
// an optional [PROPERTY] GRAPH and a <nested graph type specification> (area
// NEST).
//
// PROPERTY and GRAPH are non-reserved, so they can also name a graph type: they
// are the keywords only before the left brace that opens the nested
// specification, and otherwise the start of a graph type reference.
func (p *parser) parseOfGraphType() (ast.OfGraphType, error) {
	t := p.tok()
	n := p.typedAhead()
	if !p.ofGraphTypeAhead(n) {
		if n == 0 {
			return nil, p.unexpected(production("of graph type"))
		}
		return nil, p.unexpectedAhead(n, "PROPERTY", "GRAPH", quoteSymbol("{"), production("graph type reference"))
	}
	if n == 0 && p.atKeyword("LIKE") {
		return widen[ast.OfGraphType](p.parseGraphTypeLikeGraph())
	}
	var typed *ast.Typed
	if n > 0 {
		var err error
		if typed, err = p.parseTyped(); err != nil {
			return nil, err
		}
	}
	if m := p.nestedGraphTypeAhead(0); m >= 0 {
		return widen[ast.OfGraphType](p.typedNestedGraphTypeSpecification(t.pos, typed, m))
	}
	ref, err := p.parseGraphTypeReference()
	if err != nil {
		return nil, err
	}
	return &ast.TypedGraphTypeReference{Pos: t.pos, Typed: typed, Reference: ref}, nil
}

// typedNestedGraphTypeSpecification reads the rest of an <of graph type> that
// starts at pos with typed, or with no <typed> when typed is nil: keywords
// PROPERTY GRAPH, GRAPH or none, as nestedGraphTypeAhead counted them, and
// the <nested graph type specification> (area NEST).
func (p *parser) typedNestedGraphTypeSpecification(pos ast.Pos, typed *ast.Typed, keywords int) (*ast.TypedNestedGraphTypeSpecification, error) {
	nested := &ast.TypedNestedGraphTypeSpecification{Pos: pos, Typed: typed, Graph: keywords > 0, Property: keywords > 1}
	for range keywords {
		p.next() // PROPERTY, GRAPH
	}
	spec, err := p.parseNestedGraphTypeSpecification()
	if err != nil {
		return nil, err
	}
	nested.Specification = spec
	return nested, nil
}

// typedAhead returns how many tokens a <typed> at the current token takes: 1
// for the double colon or TYPED, and 0 when there is none.
func (p *parser) typedAhead() int {
	return p.typedAt(0)
}

// typedAt returns how many tokens a <typed> n tokens ahead takes: 1 for the
// double colon or TYPED, and 0 when there is none.
func (p *parser) typedAt(n int) int {
	if p.peekSymbol(n, "::") || p.peekKeyword(n, "TYPED") {
		return 1
	}
	return 0
}

// ofGraphTypeAhead reports whether what stands n tokens ahead, past a <typed>
// of n tokens, opens the rest of an <of graph type> (ofGraphTypeAt).
func (p *parser) ofGraphTypeAhead(n int) bool {
	return p.ofGraphTypeAt(n, n > 0)
}

// ofGraphTypeAt reports whether what stands n tokens ahead opens the rest of
// an <of graph type>, after a <typed> when typed is set: LIKE when there is no
// <typed>, a nested graph type specification, or a graph type reference.
func (p *parser) ofGraphTypeAt(n int, typed bool) bool {
	return (!typed && p.peekKeyword(n, "LIKE")) || p.nestedGraphTypeAhead(n) >= 0 || p.catalogReferenceAhead(n)
}

// nestedGraphTypeAhead reports whether n tokens ahead stand an optional
// [PROPERTY] GRAPH and the left brace of a <nested graph type specification>,
// returning how many keywords come before the brace, or -1 when they do not.
func (p *parser) nestedGraphTypeAhead(n int) int {
	switch {
	case p.peekSymbol(n, "{"):
		return 0
	case p.peekKeyword(n, "GRAPH") && p.peekSymbol(n+1, "{"):
		return 1
	case p.peekKeyword(n, "PROPERTY") && p.peekKeyword(n+1, "GRAPH") && p.peekSymbol(n+2, "{"):
		return 2
	}
	return -1
}

// catalogReferenceAhead reports whether the token n places ahead can open a
// reference to a catalog object, such as a <graph type reference>: an
// identifier, a $$ parameter, or the / .. . HOME_SCHEMA and CURRENT_SCHEMA
// that open a schema reference.
func (p *parser) catalogReferenceAhead(n int) bool {
	t := p.peek(n)
	return t.kind == tokDelimited || t.kind == tokSubstitutedParameter ||
		(t.kind == tokWord && !isReserved(t.text)) || opensNamedSchemaReference(t)
}

// parseGraphSource parses a <graph source>: AS COPY OF and a <graph expression>
// (area STMT).
func (p *parser) parseGraphSource() (*ast.GraphSource, error) {
	t, err := p.expectKeywords("AS", "COPY", "OF")
	if err != nil {
		return nil, err
	}
	g, err := p.parseGraphExpression()
	if err != nil {
		return nil, err
	}
	return &ast.GraphSource{Pos: t.pos, Graph: g}, nil
}

// parseDropGraphStatement parses a <drop graph statement>.
func (p *parser) parseDropGraphStatement() (*ast.DropGraphStatement, error) {
	t, err := p.expectKeyword("DROP")
	if err != nil {
		return nil, err
	}
	stmt := &ast.DropGraphStatement{Pos: t.pos}
	if stmt.Property, err = p.propertyGraph(); err != nil {
		return nil, err
	}
	if stmt.IfExists, err = p.ifExists(); err != nil {
		return nil, err
	}
	if stmt.Graph, err = p.parseCatalogGraphParentAndName(); err != nil {
		return nil, err
	}
	return stmt, nil
}

// propertyGraph consumes an optional PROPERTY and then GRAPH, and reports
// whether PROPERTY was there.
func (p *parser) propertyGraph() (bool, error) {
	property := p.acceptKeyword("PROPERTY")
	if _, err := p.expectKeyword("GRAPH"); err != nil {
		return false, err
	}
	return property, nil
}

// ifNotExists consumes an optional IF NOT EXISTS, and reports whether it was
// there.
func (p *parser) ifNotExists() (bool, error) {
	if !p.atKeyword("IF") {
		return false, nil
	}
	if _, err := p.expectKeywords("IF", "NOT", "EXISTS"); err != nil {
		return false, err
	}
	return true, nil
}

// ifExists consumes an optional IF EXISTS, and reports whether it was there.
func (p *parser) ifExists() (bool, error) {
	if !p.atKeyword("IF") {
		return false, nil
	}
	if _, err := p.expectKeywords("IF", "EXISTS"); err != nil {
		return false, err
	}
	return true, nil
}

// parseGraphReference parses a <graph reference>: HOME_GRAPH or
// HOME_PROPERTY_GRAPH, a <catalog object parent reference> (area REF) and a
// graph name, a delimited graph name alone, or a $$ <reference parameter
// specification> (area REF). Area STMT calls it.
//
// A regular identifier alone is not a graph reference: where a graph
// expression wants one, it is an <object name or binding variable>.
func (p *parser) parseGraphReference() (ast.GraphReference, error) {
	switch {
	case p.atKeyword("HOME_GRAPH") || p.atKeyword("HOME_PROPERTY_GRAPH"):
		return widen[ast.GraphReference](p.parseHomeGraph())
	case p.atCatalogObjectParentReference() || p.tok().kind == tokDelimited:
		return widen[ast.GraphReference](p.parseCatalogGraphParentAndName())
	case p.tok().kind == tokSubstitutedParameter:
		return widen[ast.GraphReference](p.parseReferenceParameterSpecification())
	}
	return nil, p.unexpected(production("graph reference"))
}

// parseCatalogGraphParentAndName parses a <catalog graph parent and name>: an
// optional <catalog object parent reference> (area REF), and a <graph name>.
func (p *parser) parseCatalogGraphParentAndName() (*ast.CatalogGraphParentAndName, error) {
	pos, parent, name, err := p.catalogParentAndName("catalog graph parent and name", p.parseGraphName)
	if err != nil {
		return nil, err
	}
	return &ast.CatalogGraphParentAndName{Pos: pos, Parent: parent, Name: name}, nil
}

// parseHomeGraph parses a <home graph>: HOME_GRAPH or HOME_PROPERTY_GRAPH.
func (p *parser) parseHomeGraph() (*ast.HomeGraph, error) {
	t := p.tok()
	switch {
	case isKeyword(t, "HOME_GRAPH"):
		p.next()
		return &ast.HomeGraph{Pos: t.pos}, nil
	case isKeyword(t, "HOME_PROPERTY_GRAPH"):
		p.next()
		return &ast.HomeGraph{Pos: t.pos, Property: true}, nil
	}
	return nil, p.unexpected("HOME_GRAPH", "HOME_PROPERTY_GRAPH")
}

// parseBindingTableReference parses a <binding table reference>: a <catalog
// object parent reference> (area REF) and a binding table name, a delimited
// binding table name alone, or a $$ <reference parameter specification> (area
// REF). Area PROC calls it.
func (p *parser) parseBindingTableReference() (ast.BindingTableReference, error) {
	switch {
	case p.atCatalogObjectParentReference() || p.tok().kind == tokDelimited:
		return widen[ast.BindingTableReference](p.parseCatalogBindingTableParentAndName())
	case p.tok().kind == tokSubstitutedParameter:
		return widen[ast.BindingTableReference](p.parseReferenceParameterSpecification())
	}
	return nil, p.unexpected(production("binding table reference"))
}

// parseCatalogBindingTableParentAndName parses a <catalog binding table parent
// and name>: an optional <catalog object parent reference> (area REF), and a
// <binding table name>.
func (p *parser) parseCatalogBindingTableParentAndName() (*ast.CatalogBindingTableParentAndName, error) {
	pos, parent, name, err := p.catalogParentAndName("catalog binding table parent and name", p.parseBindingTableName)
	if err != nil {
		return nil, err
	}
	return &ast.CatalogBindingTableParentAndName{Pos: pos, Parent: parent, Name: name}, nil
}

// parseProcedureReference parses a <procedure reference>: a <catalog procedure
// parent and name>, or a $$ <reference parameter specification> (area REF).
// Area QRES calls it.
func (p *parser) parseProcedureReference() (ast.ProcedureReference, error) {
	switch {
	case p.atCatalogObjectParentReference() || p.atIdentifier():
		return widen[ast.ProcedureReference](p.parseCatalogProcedureParentAndName())
	case p.tok().kind == tokSubstitutedParameter:
		return widen[ast.ProcedureReference](p.parseReferenceParameterSpecification())
	}
	return nil, p.unexpected(production("procedure reference"))
}

// parseCatalogProcedureParentAndName parses a <catalog procedure parent and
// name>: an optional <catalog object parent reference> (area REF), and a
// <procedure name>.
func (p *parser) parseCatalogProcedureParentAndName() (*ast.CatalogProcedureParentAndName, error) {
	pos, parent, name, err := p.catalogParentAndName("catalog procedure parent and name", p.parseProcedureName)
	if err != nil {
		return nil, err
	}
	return &ast.CatalogProcedureParentAndName{Pos: pos, Parent: parent, Name: name}, nil
}

// catalogParentAndName parses the optional <catalog object parent reference>
// (area REF) and the name of one of the <catalog ... parent and name>
// productions, the production named prod, whose name name reads. It returns
// where the production starts.
//
// When neither a parent nor a name opens here, the refusal expects prod; once a
// parent has been read, the name's own refusal names what is missing.
func (p *parser) catalogParentAndName(prod string, name func() (*ast.Identifier, error)) (ast.Pos, ast.CatalogObjectParentReference, *ast.Identifier, error) {
	return p.catalogParentAndNameThen(prod, name, nil)
}

// catalogParentAndNameThen is catalogParentAndName, whose parent reference
// takes the longer of two readings only if nameThen, when not nil, accepts the
// name it leaves (catalogObjectParentReferenceThen, area REF).
func (p *parser) catalogParentAndNameThen(prod string, name func() (*ast.Identifier, error), nameThen func(n int) bool) (ast.Pos, ast.CatalogObjectParentReference, *ast.Identifier, error) {
	pos := p.pos()
	var parent ast.CatalogObjectParentReference
	switch {
	case p.atCatalogObjectParentReference():
		var err error
		if parent, err = p.catalogObjectParentReferenceThen(nameThen); err != nil {
			return pos, nil, nil, err
		}
	case !p.atIdentifier():
		return pos, nil, nil, p.unexpected(production(prod))
	}
	n, err := name()
	if err != nil {
		return pos, nil, nil, err
	}
	return pos, parent, n, nil
}
