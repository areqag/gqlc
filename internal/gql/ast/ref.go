package ast

import "strconv"

// Area REF, bead gqlc-ie2fj.2.3: references to schemas, directories, catalog
// objects and graph types, and substituted parameters (ISO clause 17).
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area REF owns this file (doc.go).

// SchemaReference is a <schema reference>, a choice: an
// AbsoluteCatalogSchemaReference, a RelativeCatalogSchemaReference or a
// *ReferenceParameterSpecification. Areas PROG and QRES name it.
type SchemaReference interface {
	Node
	isSchemaReference()
}

// AbsoluteCatalogSchemaReference is an <absolute catalog schema reference>: a
// schema named from the root of the catalog's directories. It is a choice: a
// *RootSchemaReference, the bare solidus, or an
// *AbsoluteDirectorySchemaReference.
type AbsoluteCatalogSchemaReference interface {
	SchemaReference
	isAbsoluteCatalogSchemaReference()
}

// RootSchemaReference is the alternative of <absolute catalog schema
// reference> that is a bare <solidus>.
type RootSchemaReference struct {
	Pos
}

// AbsoluteDirectorySchemaReference is the alternative of <absolute catalog
// schema reference> that is an <absolute directory path> followed by a <schema
// name>.
type AbsoluteDirectorySchemaReference struct {
	Pos
	Directory *AbsoluteDirectoryPath
	Schema    *Identifier
}

// RelativeCatalogSchemaReference is a <relative catalog schema reference>, a
// choice: a *PredefinedSchemaReference or a *RelativeDirectorySchemaReference.
type RelativeCatalogSchemaReference interface {
	SchemaReference
	isRelativeCatalogSchemaReference()
}

// RelativeDirectorySchemaReference is the alternative of <relative catalog
// schema reference> that is a <relative directory path> followed by a <schema
// name>.
type RelativeDirectorySchemaReference struct {
	Pos
	Directory *RelativeDirectoryPath
	Schema    *Identifier
}

// PredefinedSchema says which <predefined schema reference> was written.
type PredefinedSchema int

// The alternatives of <predefined schema reference>, each named after what the
// source says. Which schema each denotes is the schema layer's business.
const (
	// HomeSchema is HOME_SCHEMA.
	HomeSchema PredefinedSchema = iota + 1
	// CurrentSchema is CURRENT_SCHEMA.
	CurrentSchema
	// PeriodSchema is a <period>.
	PeriodSchema
)

// String spells the alternative as the source does.
func (s PredefinedSchema) String() string {
	switch s {
	case HomeSchema:
		return "HOME_SCHEMA"
	case CurrentSchema:
		return "CURRENT_SCHEMA"
	case PeriodSchema:
		return "."
	}
	return "PredefinedSchema(" + strconv.Itoa(int(s)) + ")"
}

// PredefinedSchemaReference is a <predefined schema reference>.
type PredefinedSchemaReference struct {
	Pos
	Schema PredefinedSchema
}

// AbsoluteDirectoryPath is an <absolute directory path>: a solidus and, when Path
// is set, a <simple directory path>. Area CAT names it.
type AbsoluteDirectoryPath struct {
	Pos
	Path *SimpleDirectoryPath
}

// RelativeDirectoryPath is a <relative directory path>: Parents double periods,
// separated by solidi, and, when Path is set, a <simple directory path>.
// Parents is at least 1. ISO's BNF, read literally, allows the closing solidus
// and a simple directory path only after two double periods or more; gqlc also
// reads them after one (bd gqlc-ie2fj.2.23, relativeDirectoryPath in the
// parser), so Path may be set whatever Parents is: ../a/s has Parents 1 and
// directory a.
//
// Solidus records the solidus that closes the double periods. ISO requires it
// after two or more and admits none after one, so it is set whenever Parents
// is above 1, and with Parents 1 it marks gqlc's extension: ../s sets it and
// ..s, ISO's spelling, does not, so a consumer can tell the two apart (bd
// gqlc-ie2fj.2.25; ADR 0052 §3 marks accepted extensions in the tree).
type RelativeDirectoryPath struct {
	Pos
	Parents int
	Solidus bool
	Path    *SimpleDirectoryPath
}

// SimpleDirectoryPath is a <simple directory path>: one or more <directory
// name>s, each followed by a solidus.
type SimpleDirectoryPath struct {
	Pos
	Directories []*Identifier
}

// CatalogObjectParentReference is a <catalog object parent reference>, a
// choice: a *SchemaObjectParentReference or an *ObjectParentReference. Areas
// CAT and STMT name it.
type CatalogObjectParentReference interface {
	Node
	isCatalogObjectParentReference()
}

// SchemaObjectParentReference is the alternative of <catalog object parent
// reference> that opens with a <schema reference>: the schema, an optional
// solidus, which Solidus records, and zero or more <object name>s, each followed
// by a period.
type SchemaObjectParentReference struct {
	Pos
	Schema  SchemaReference
	Solidus bool
	Objects []*Identifier
}

// ObjectParentReference is the alternative of <catalog object parent reference>
// that names no schema: one or more <object name>s, each followed by a period.
type ObjectParentReference struct {
	Pos
	Objects []*Identifier
}

// GraphTypeReference is a <graph type reference>, a choice: a
// *CatalogGraphTypeParentAndName or a *ReferenceParameterSpecification. Areas
// CAT and STMT name it.
type GraphTypeReference interface {
	Node
	isGraphTypeReference()
}

// ReferenceParameterSpecification is a <reference parameter specification>: a
// <substituted parameter reference> standing for a catalog object. Area CAT
// names it.
type ReferenceParameterSpecification struct {
	Pos
	Parameter *SubstitutedParameterReference
}

// SubstitutedParameterReference is a <substituted parameter reference>: $$ and
// a <parameter name>, one token in the source. Name's position is just past the
// $$.
type SubstitutedParameterReference struct {
	Pos
	Name *Identifier
}

// ExternalObjectReference is an <external object reference>. Area STMT names
// it. ISO defers its syntax to the Syntax Rules, and gqlc reads it as having
// none (internal/gql/parser, ref.go), so the parser never builds one: the type
// exists so that the node of <copy of graph type> can name the alternative.
type ExternalObjectReference struct {
	Pos
}

func (*RootSchemaReference) isSchemaReference()                             {}
func (*RootSchemaReference) isAbsoluteCatalogSchemaReference()              {}
func (*AbsoluteDirectorySchemaReference) isSchemaReference()                {}
func (*AbsoluteDirectorySchemaReference) isAbsoluteCatalogSchemaReference() {}
func (*PredefinedSchemaReference) isSchemaReference()                       {}
func (*PredefinedSchemaReference) isRelativeCatalogSchemaReference()        {}
func (*RelativeDirectorySchemaReference) isSchemaReference()                {}
func (*RelativeDirectorySchemaReference) isRelativeCatalogSchemaReference() {}
func (*SchemaObjectParentReference) isCatalogObjectParentReference()        {}
func (*ObjectParentReference) isCatalogObjectParentReference()              {}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*CatalogGraphTypeParentAndName) isGraphTypeReference()   {}
func (*ReferenceParameterSpecification) isGraphTypeReference() {}
func (*ReferenceParameterSpecification) isSchemaReference()    {}
