package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area NODE, bead gqlc-ie2fj.2.4.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area NODE owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area NODE writes it;
// area NODE replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseNodeSynonym parses a <node synonym>. Area VCON calls it.
func (p *parser) parseNodeSynonym() (*ast.NodeSynonym, error) {
	return nil, p.unimplemented("node synonym")
}

// parseNodeTypeFiller parses a <node type filler>. Area EDGE calls it.
func (p *parser) parseNodeTypeFiller() (ast.NodeTypeFiller, error) {
	return nil, p.unimplemented("node type filler")
}

// parseNodeTypeSpecification parses a <node type specification>. Areas NEST and
// VCON call it.
func (p *parser) parseNodeTypeSpecification() (ast.NodeTypeSpecification, error) {
	return nil, p.unimplemented("node type specification")
}
