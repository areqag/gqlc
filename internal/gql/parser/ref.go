package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area REF, bead gqlc-ie2fj.2.3.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area REF owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area REF writes it;
// area REF replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseAbsoluteDirectoryPath parses an <absolute directory path>. Area CAT
// calls it.
func (p *parser) parseAbsoluteDirectoryPath() (*ast.AbsoluteDirectoryPath, error) {
	return nil, p.unimplemented("absolute directory path")
}

// parseCatalogObjectParentReference parses a <catalog object parent reference>.
// Areas CAT and STMT call it.
func (p *parser) parseCatalogObjectParentReference() (ast.CatalogObjectParentReference, error) {
	return nil, p.unimplemented("catalog object parent reference")
}

// parseExternalObjectReference parses an <external object reference>. Area STMT
// calls it.
func (p *parser) parseExternalObjectReference() (*ast.ExternalObjectReference, error) {
	return nil, p.unimplemented("external object reference")
}

// parseGraphTypeReference parses a <graph type reference>. Areas CAT and STMT
// call it.
func (p *parser) parseGraphTypeReference() (ast.GraphTypeReference, error) {
	return nil, p.unimplemented("graph type reference")
}

// parseReferenceParameterSpecification parses a <reference parameter
// specification>. Area CAT calls it.
func (p *parser) parseReferenceParameterSpecification() (*ast.ReferenceParameterSpecification, error) {
	return nil, p.unimplemented("reference parameter specification")
}

// parseSchemaReference parses a <schema reference>. Areas PROG and QRES call
// it.
func (p *parser) parseSchemaReference() (ast.SchemaReference, error) {
	return nil, p.unimplemented("schema reference")
}
