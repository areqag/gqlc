package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area LABEL, bead gqlc-ie2fj.2.6.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area LABEL owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area LABEL writes it;
// area LABEL replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseIsOrColon parses an <is or colon>. Areas DML and PAT call it.
func (p *parser) parseIsOrColon() (*ast.IsOrColon, error) {
	return nil, p.unimplemented("is or colon")
}

// parseLabelSetPhrase parses a <label set phrase>. Areas EDGE and NODE call it.
func (p *parser) parseLabelSetPhrase() (ast.LabelSetPhrase, error) {
	return nil, p.unimplemented("label set phrase")
}

// parseLabelSetSpecification parses a <label set specification>. Area DML calls
// it.
func (p *parser) parseLabelSetSpecification() (*ast.LabelSetSpecification, error) {
	return nil, p.unimplemented("label set specification")
}

// parsePropertyTypesSpecification parses a <property types specification>.
// Areas EDGE and NODE call it.
func (p *parser) parsePropertyTypesSpecification() (*ast.PropertyTypesSpecification, error) {
	return nil, p.unimplemented("property types specification")
}
