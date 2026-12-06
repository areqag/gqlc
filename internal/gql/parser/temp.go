package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area TEMP, bead gqlc-ie2fj.6.14.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area TEMP owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area TEMP writes it;
// area TEMP replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseDatetimeValueExpression parses a <datetime value expression>. Area VEXP
// calls it.
func (p *parser) parseDatetimeValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("datetime value expression")
}

// parseDurationValueExpression parses a <duration value expression>. Area VEXP
// calls it.
func (p *parser) parseDurationValueExpression() (ast.ValueExpression, error) {
	return nil, p.unimplemented("duration value expression")
}
