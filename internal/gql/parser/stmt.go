package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area STMT, bead gqlc-ie2fj.2.2.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area STMT owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area STMT writes it;
// area STMT replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseCatalogGraphTypeParentAndName parses a <catalog graph type parent and
// name>. Area REF calls it.
func (p *parser) parseCatalogGraphTypeParentAndName() (*ast.CatalogGraphTypeParentAndName, error) {
	return nil, p.unimplemented("catalog graph type parent and name")
}

// parseCreateGraphTypeStatement parses a <create graph type statement>. Area
// CAT calls it.
func (p *parser) parseCreateGraphTypeStatement() (*ast.CreateGraphTypeStatement, error) {
	return nil, p.unimplemented("create graph type statement")
}

// parseDropGraphTypeStatement parses a <drop graph type statement>. Area CAT
// calls it.
func (p *parser) parseDropGraphTypeStatement() (*ast.DropGraphTypeStatement, error) {
	return nil, p.unimplemented("drop graph type statement")
}

// parseGraphExpression parses a <graph expression>. Areas CAT, PROC, PROG, QRES
// and VEXP call it.
func (p *parser) parseGraphExpression() (ast.GraphExpression, error) {
	return nil, p.unimplemented("graph expression")
}

// parseGraphTypeLikeGraph parses a <graph type like graph>. Area CAT calls it.
func (p *parser) parseGraphTypeLikeGraph() (*ast.GraphTypeLikeGraph, error) {
	return nil, p.unimplemented("graph type like graph")
}

// parseTyped parses a <typed>. Areas CAT, LABEL, PRED, PROC and VCON call it.
func (p *parser) parseTyped() (*ast.Typed, error) {
	return nil, p.unimplemented("typed")
}
