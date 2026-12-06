package ast

// The printer's cases for area CAT.

func (n *LinearCatalogModifyingStatement) printTo(p *printer) {
	for _, s := range n.Statements {
		p.node(s)
	}
}

func (n *CreateSchemaStatement) printTo(p *printer) {
	p.kw("CREATE", "SCHEMA")
	p.kwIf(n.IfNotExists, "IF", "NOT", "EXISTS")
	p.node(n.Schema)
}

func (n *DropSchemaStatement) printTo(p *printer) {
	p.kw("DROP", "SCHEMA")
	p.kwIf(n.IfExists, "IF", "EXISTS")
	p.node(n.Schema)
}

func (n *CatalogSchemaParentAndName) printTo(p *printer) {
	p.node(n.Directory)
	p.node(n.Name)
}

func (n *CreateGraphStatement) printTo(p *printer) {
	p.kw("CREATE")
	p.kwIf(n.OrReplace, "OR", "REPLACE")
	p.kwIf(n.Property, "PROPERTY")
	p.kw("GRAPH")
	p.kwIf(n.IfNotExists, "IF", "NOT", "EXISTS")
	p.node(n.Graph)
	p.opt(n.Open)
	p.opt(n.Of)
	p.opt(n.Source)
}

func (n *OpenGraphType) printTo(p *printer) {
	p.opt(n.Typed)
	p.kw("ANY")
	catGraphKeywords(p, n.Graph, n.Property)
}

// catGraphKeywords writes an optional GRAPH, which may be PROPERTY GRAPH.
func catGraphKeywords(p *printer, graph, property bool) {
	if graph {
		p.kwIf(property, "PROPERTY")
		p.kw("GRAPH")
	}
}

func (n *TypedGraphTypeReference) printTo(p *printer) {
	p.opt(n.Typed)
	p.node(n.Reference)
}

func (n *TypedNestedGraphTypeSpecification) printTo(p *printer) {
	p.opt(n.Typed)
	catGraphKeywords(p, n.Graph, n.Property)
	p.node(n.Specification)
}

func (n *GraphSource) printTo(p *printer) {
	p.kw("AS", "COPY", "OF")
	p.node(n.Graph)
}

func (n *DropGraphStatement) printTo(p *printer) {
	p.kw("DROP")
	p.kwIf(n.Property, "PROPERTY")
	p.kw("GRAPH")
	p.kwIf(n.IfExists, "IF", "EXISTS")
	p.node(n.Graph)
}

func (n *CallCatalogModifyingProcedureStatement) printTo(p *printer) { p.node(n.Call) }

func (n *CatalogGraphParentAndName) printTo(p *printer) { catParentAndName(p, n.Parent, n.Name) }

func (n *HomeGraph) printTo(p *printer) {
	if n.Property {
		p.kw("HOME_PROPERTY_GRAPH")
	} else {
		p.kw("HOME_GRAPH")
	}
}

func (n *CatalogBindingTableParentAndName) printTo(p *printer) {
	catParentAndName(p, n.Parent, n.Name)
}

func (n *CatalogProcedureParentAndName) printTo(p *printer) {
	catParentAndName(p, n.Parent, n.Name)
}

// catParentAndName writes a catalog object's optional parent reference, which
// writes its own trailing separator, and its name.
func catParentAndName(p *printer, parent CatalogObjectParentReference, name *Identifier) {
	p.opt(parent)
	p.node(name)
}
