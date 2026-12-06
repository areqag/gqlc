package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area NEST, bead gqlc-ie2fj.2.2.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area NEST owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area NEST writes it;
// area NEST replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseNestedGraphTypeSpecification parses a <nested graph type specification>.
// Areas CAT, STMT and VCON call it.
func (p *parser) parseNestedGraphTypeSpecification() (*ast.NestedGraphTypeSpecification, error) {
	return nil, p.unimplemented("nested graph type specification")
}
