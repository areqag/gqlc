package ast

// Area STMT, bead gqlc-ie2fj.2.2.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area STMT owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area STMT adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// CatalogGraphTypeParentAndName is a <catalog graph type parent and name>: the
// name of a graph type, and the schema and objects it lives under when the
// source names them. Parent is nil when it does not. Area REF names it.
type CatalogGraphTypeParentAndName struct {
	Pos
	Parent CatalogObjectParentReference
	Name   *Identifier
}

// CreateGraphTypeStatement is a <create graph type statement>: CREATE, then
// either OR REPLACE or an optional IF NOT EXISTS around [PROPERTY] GRAPH TYPE,
// then the graph type's name and its source. The grammar never sets both
// OrReplace and IfNotExists. Area CAT names it.
type CreateGraphTypeStatement struct {
	Pos
	OrReplace   bool
	Property    bool
	IfNotExists bool
	Name        *CatalogGraphTypeParentAndName
	Source      *GraphTypeSource
}

// DropGraphTypeStatement is a <drop graph type statement>: DROP [PROPERTY]
// GRAPH TYPE [IF EXISTS] and the graph type's name. Area CAT names it.
type DropGraphTypeStatement struct {
	Pos
	Property bool
	IfExists bool
	Name     *CatalogGraphTypeParentAndName
}

// GraphTypeSource is a <graph type source>: exactly one of Copy, Like and
// Nested is set. As records the AS that may stand before a copy or a nested
// specification.
//
// <graph type source> is a choice, but it is a struct and not a sealed
// interface, because the optional AS belongs to the source and not to any of
// its alternatives: <nested graph type specification> stands without it
// elsewhere in the grammar, so the AS has no other node to live on.
type GraphTypeSource struct {
	Pos
	As     bool
	Copy   *CopyOfGraphType
	Like   *GraphTypeLikeGraph
	Nested *NestedGraphTypeSpecification
}

// CopyOfGraphType is a <copy of graph type>: COPY OF and either a graph type
// reference or an external object reference. Exactly one of Reference and
// External is set.
type CopyOfGraphType struct {
	Pos
	Reference GraphTypeReference
	External  *ExternalObjectReference
}

// GraphExpression is a <graph expression>, a choice: each alternative's node
// implements it. Its <object name or binding variable> alternative is an
// Identifier. Areas CAT, PROC, PROG, QRES and VEXP name it.
type GraphExpression interface {
	Node
	isGraphExpression()
}

// GraphTypeLikeGraph is a <graph type like graph>: LIKE and the graph whose
// type is meant. Area CAT names it.
type GraphTypeLikeGraph struct {
	Pos
	Graph GraphExpression
}

// Typed is a <typed>: the :: symbol, or the keyword TYPED when Keyword is set.
// Areas CAT, LABEL, PRED, PROC and VCON name it.
type Typed struct {
	Pos
	Keyword bool
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*CurrentGraph) isGraphExpression()                    {}
func (*ElementIDFunction) isGraphExpression()               {}
func (*Identifier) isGraphExpression()                      {}
func (*ListValueConstructor) isGraphExpression()            {}
func (*PathValueConstructor) isGraphExpression()            {}
func (*PropertyReference) isGraphExpression()               {}
func (*RecordConstructor) isGraphExpression()               {}
func (*ReferenceParameterSpecification) isGraphExpression() {}
