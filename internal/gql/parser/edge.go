package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area EDGE, bead gqlc-ie2fj.2.5.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area EDGE owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area EDGE writes it;
// area EDGE replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseEdgeSynonym parses an <edge synonym>. Areas PAT and VCON call it.
func (p *parser) parseEdgeSynonym() (*ast.EdgeSynonym, error) {
	return nil, p.unimplemented("edge synonym")
}

// parseEdgeTypeSpecification parses an <edge type specification>. Areas NEST
// and VCON call it.
func (p *parser) parseEdgeTypeSpecification() (ast.EdgeTypeSpecification, error) {
	return nil, p.unimplemented("edge type specification")
}
