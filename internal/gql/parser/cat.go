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
// the graph type statements go to area STMT, and the schema and graph
// statements are not written.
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
		return nil, p.unimplemented("create schema statement")
	case "drop schema statement":
		return nil, p.unimplemented("drop schema statement")
	case "create graph statement":
		return nil, p.unimplemented("create graph statement")
	}
	return nil, p.unimplemented("drop graph statement")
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
	t := p.peek(n)
	switch t.kind {
	case tokDelimited, tokSubstitutedParameter:
		return true
	case tokWord:
		return !isReserved(t.text) || isKeyword(t, "IF") || isKeyword(t, "HOME_SCHEMA") || isKeyword(t, "CURRENT_SCHEMA")
	default:
	}
	return isSymbol(t, "/") || isSymbol(t, "..") || isSymbol(t, ".")
}

// parseBindingTableReference parses a <binding table reference>. Area PROC
// calls it.
func (p *parser) parseBindingTableReference() (ast.BindingTableReference, error) {
	return nil, p.unimplemented("binding table reference")
}

// parseGraphReference parses a <graph reference>. Area STMT calls it.
func (p *parser) parseGraphReference() (ast.GraphReference, error) {
	return nil, p.unimplemented("graph reference")
}

// parseProcedureReference parses a <procedure reference>. Area QRES calls it.
func (p *parser) parseProcedureReference() (ast.ProcedureReference, error) {
	return nil, p.unimplemented("procedure reference")
}
