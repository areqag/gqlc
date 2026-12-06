package ast

// Area CAT, bead gqlc-ie2fj.6.3: the catalog-modifying statements other than
// the graph type statements, and the references to graphs, binding tables and
// procedures.
//
// Laid down by the foundation (gqlc-ie2fj.2.1); area CAT owns this file. A
// production that is a choice between alternatives is a sealed interface; the
// marker methods below the types make each alternative's node satisfy it
// (doc.go).

// LinearCatalogModifyingStatement is a <linear catalog-modifying statement>:
// one or more simple catalog-modifying statements, one after another with
// nothing between them.
type LinearCatalogModifyingStatement struct {
	Pos
	Statements []SimpleCatalogModifyingStatement
}

// SimpleCatalogModifyingStatement is a <simple catalog-modifying statement>: a
// PrimitiveCatalogModifyingStatement or a
// CallCatalogModifyingProcedureStatement.
type SimpleCatalogModifyingStatement interface {
	Node
	isSimpleCatalogModifyingStatement()
}

// PrimitiveCatalogModifyingStatement is a <primitive catalog-modifying
// statement>: a CreateSchemaStatement, DropSchemaStatement,
// CreateGraphStatement or DropGraphStatement, or one of area STMT's graph type
// statements.
type PrimitiveCatalogModifyingStatement interface {
	SimpleCatalogModifyingStatement
	isPrimitiveCatalogModifyingStatement()
}

// CreateSchemaStatement is a <create schema statement>: CREATE SCHEMA, IF NOT
// EXISTS when IfNotExists is set, and the schema.
type CreateSchemaStatement struct {
	Pos
	IfNotExists bool
	Schema      *CatalogSchemaParentAndName
}

// DropSchemaStatement is a <drop schema statement>: DROP SCHEMA, IF EXISTS when
// IfExists is set, and the schema.
type DropSchemaStatement struct {
	Pos
	IfExists bool
	Schema   *CatalogSchemaParentAndName
}

// CatalogSchemaParentAndName is a <catalog schema parent and name>: an absolute
// directory path, and the name of the schema in it.
type CatalogSchemaParentAndName struct {
	Pos
	Directory *AbsoluteDirectoryPath
	Name      *Identifier
}

// CreateGraphStatement is a <create graph statement>. OrReplace is the CREATE OR
// REPLACE form, which takes no IF NOT EXISTS; Property says the source wrote
// PROPERTY GRAPH. Exactly one of Open and Of is set. Source is the optional AS
// COPY OF.
type CreateGraphStatement struct {
	Pos
	OrReplace   bool
	Property    bool
	IfNotExists bool
	Graph       *CatalogGraphParentAndName
	Open        *OpenGraphType
	Of          OfGraphType
	Source      *GraphSource
}

// OpenGraphType is an <open graph type>: an optional <typed>, ANY, and an
// optional GRAPH (Graph), which may be PROPERTY GRAPH (Property).
type OpenGraphType struct {
	Pos
	Typed    *Typed
	Graph    bool
	Property bool
}

// OfGraphType is an <of graph type>: a GraphTypeLikeGraph, a
// TypedGraphTypeReference or a TypedNestedGraphTypeSpecification.
type OfGraphType interface {
	Node
	isOfGraphType()
}

// TypedGraphTypeReference is the alternative of <of graph type> that is an
// optional <typed> and a <graph type reference>. ISO gives it no name of its
// own.
type TypedGraphTypeReference struct {
	Pos
	Typed     *Typed
	Reference GraphTypeReference
}

// TypedNestedGraphTypeSpecification is the alternative of <of graph type> that
// is an optional <typed>, an optional GRAPH (Graph), which may be PROPERTY
// GRAPH (Property), and a <nested graph type specification>. ISO gives it no
// name of its own.
type TypedNestedGraphTypeSpecification struct {
	Pos
	Typed         *Typed
	Graph         bool
	Property      bool
	Specification *NestedGraphTypeSpecification
}

// GraphSource is a <graph source>: AS COPY OF and a graph expression.
type GraphSource struct {
	Pos
	Graph GraphExpression
}

// DropGraphStatement is a <drop graph statement>: DROP, PROPERTY when Property
// is set, GRAPH, IF EXISTS when IfExists is set, and the graph.
type DropGraphStatement struct {
	Pos
	Property bool
	IfExists bool
	Graph    *CatalogGraphParentAndName
}

// CallCatalogModifyingProcedureStatement is a <call catalog-modifying procedure
// statement>, which is a <call procedure statement> (area QRES) whose procedure
// modifies the catalog. That is a fact about the procedure, not the syntax.
type CallCatalogModifyingProcedureStatement struct {
	Pos
	Call *CallProcedureStatement
}

// GraphReference is a <graph reference>: a CatalogGraphParentAndName, a
// HomeGraph, or a ReferenceParameterSpecification.
//
// Its first two alternatives, a catalog object parent reference and a graph
// name, or a delimited graph name alone, are both a CatalogGraphParentAndName:
// Parent is set in the first and nil in the second, whose Name is then a
// delimited identifier. A regular identifier alone is not a graph reference.
type GraphReference interface {
	GraphExpression
	isGraphReference()
}

// CatalogGraphParentAndName is a <catalog graph parent and name>: an optional
// catalog object parent reference, and the name of the graph under it.
type CatalogGraphParentAndName struct {
	Pos
	Parent CatalogObjectParentReference
	Name   *Identifier
}

// HomeGraph is a <home graph>: HOME_GRAPH, or HOME_PROPERTY_GRAPH when Property
// is set.
type HomeGraph struct {
	Pos
	Property bool
}

// BindingTableReference is a <binding table reference>: a
// CatalogBindingTableParentAndName or a ReferenceParameterSpecification.
//
// As for GraphReference, a parent and a binding table name, and a delimited
// binding table name alone, are both a CatalogBindingTableParentAndName, with
// and without Parent.
type BindingTableReference interface {
	BindingTableExpression
	isBindingTableReference()
}

// CatalogBindingTableParentAndName is a <catalog binding table parent and
// name>: an optional catalog object parent reference, and the name of the
// binding table under it.
type CatalogBindingTableParentAndName struct {
	Pos
	Parent CatalogObjectParentReference
	Name   *Identifier
}

// ProcedureReference is a <procedure reference>: a
// CatalogProcedureParentAndName or a ReferenceParameterSpecification.
type ProcedureReference interface {
	Node
	isProcedureReference()
}

// CatalogProcedureParentAndName is a <catalog procedure parent and name>: an
// optional catalog object parent reference, and the name of the procedure under
// it.
type CatalogProcedureParentAndName struct {
	Pos
	Parent CatalogObjectParentReference
	Name   *Identifier
}

func (*CreateSchemaStatement) isPrimitiveCatalogModifyingStatement() {}
func (*CreateSchemaStatement) isSimpleCatalogModifyingStatement()    {}
func (*DropSchemaStatement) isPrimitiveCatalogModifyingStatement()   {}
func (*DropSchemaStatement) isSimpleCatalogModifyingStatement()      {}
func (*CreateGraphStatement) isPrimitiveCatalogModifyingStatement()  {}
func (*CreateGraphStatement) isSimpleCatalogModifyingStatement()     {}
func (*DropGraphStatement) isPrimitiveCatalogModifyingStatement()    {}
func (*DropGraphStatement) isSimpleCatalogModifyingStatement()       {}

func (*TypedGraphTypeReference) isOfGraphType()           {}
func (*TypedNestedGraphTypeSpecification) isOfGraphType() {}

// This area's nodes are also alternatives of other areas' interfaces that its
// own embed: a graph reference is a graph expression (area STMT), and a binding
// table reference a binding table expression (area PROC). The markers are
// methods of this area's types, so they live here.
func (*CatalogGraphParentAndName) isGraphReference()                {}
func (*CatalogGraphParentAndName) isGraphExpression()               {}
func (*HomeGraph) isGraphReference()                                {}
func (*HomeGraph) isGraphExpression()                               {}
func (*CatalogBindingTableParentAndName) isBindingTableReference()  {}
func (*CatalogBindingTableParentAndName) isBindingTableExpression() {}
func (*CatalogProcedureParentAndName) isProcedureReference()        {}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*CallCatalogModifyingProcedureStatement) isSimpleCatalogModifyingStatement() {}
func (*CreateGraphTypeStatement) isPrimitiveCatalogModifyingStatement()            {}
func (*CreateGraphTypeStatement) isSimpleCatalogModifyingStatement()               {}
func (*DropGraphTypeStatement) isPrimitiveCatalogModifyingStatement()              {}
func (*DropGraphTypeStatement) isSimpleCatalogModifyingStatement()                 {}
func (*GraphTypeLikeGraph) isOfGraphType()                                         {}
func (*ReferenceParameterSpecification) isBindingTableReference()                  {}
func (*ReferenceParameterSpecification) isGraphReference()                         {}
func (*ReferenceParameterSpecification) isProcedureReference()                     {}
