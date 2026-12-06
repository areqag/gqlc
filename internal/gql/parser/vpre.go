package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area VPRE, bead gqlc-ie2fj.2.7.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area VPRE owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area VPRE writes it;
// area VPRE replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseMaxLength parses a <max length>. Area VCON calls it.
func (p *parser) parseMaxLength() (*ast.MaxLength, error) {
	return nil, p.unimplemented("max length")
}

// parseNotNull parses a <not null>. Area VCON calls it.
func (p *parser) parseNotNull() (*ast.NotNull, error) {
	return nil, p.unimplemented("not null")
}

// parseTemporalDurationQualifier parses a <temporal duration qualifier>. Area
// TEMP calls it.
func (p *parser) parseTemporalDurationQualifier() (*ast.TemporalDurationQualifier, error) {
	return nil, p.unimplemented("temporal duration qualifier")
}

// parseValueType parses a <value type>. Areas LABEL, PRED, PROC, VCON and VEXP
// call it.
func (p *parser) parseValueType() (ast.ValueType, error) {
	return nil, p.unimplemented("value type")
}
