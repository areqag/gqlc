package ast

// Area REF, bead gqlc-ie2fj.2.3.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area REF owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area REF adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// AbsoluteDirectoryPath is an <absolute directory path>. Area CAT names it.
type AbsoluteDirectoryPath struct {
	Pos
}

// CatalogObjectParentReference is a <catalog object parent reference>, a
// choice: each alternative's node implements it. Areas CAT and STMT name it.
type CatalogObjectParentReference interface {
	Node
	isCatalogObjectParentReference()
}

// ExternalObjectReference is an <external object reference>. Area STMT names
// it.
type ExternalObjectReference struct {
	Pos
}

// GraphTypeReference is a <graph type reference>, a choice: each alternative's
// node implements it. Areas CAT and STMT name it.
type GraphTypeReference interface {
	Node
	isGraphTypeReference()
}

// ReferenceParameterSpecification is a <reference parameter specification>.
// Area CAT names it.
type ReferenceParameterSpecification struct {
	Pos
}

// SchemaReference is a <schema reference>, a choice: each alternative's node
// implements it. Areas PROG and QRES name it.
type SchemaReference interface {
	Node
	isSchemaReference()
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*CatalogGraphTypeParentAndName) isGraphTypeReference()   {}
func (*ReferenceParameterSpecification) isGraphTypeReference() {}
func (*ReferenceParameterSpecification) isSchemaReference()    {}
