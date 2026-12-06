package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area DML, bead gqlc-ie2fj.6.4.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area DML owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area DML writes it;
// area DML replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseLinearDataModifyingStatement parses a <linear data-modifying statement>.
// Area PROC calls it.
func (p *parser) parseLinearDataModifyingStatement() (ast.LinearDataModifyingStatement, error) {
	return nil, p.unimplemented("linear data-modifying statement")
}
