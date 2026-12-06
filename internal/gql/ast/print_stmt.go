package ast

func (n *CatalogGraphTypeParentAndName) printTo(p *printer) {
	p.opt(n.Parent)
	p.node(n.Name)
}

func (n *CreateGraphTypeStatement) printTo(p *printer) {
	p.kw("CREATE")
	p.kwIf(n.OrReplace, "OR", "REPLACE")
	p.kwIf(n.Property, "PROPERTY")
	p.kw("GRAPH", "TYPE")
	p.kwIf(n.IfNotExists, "IF", "NOT", "EXISTS")
	p.node(n.Name)
	p.node(n.Source)
}

func (n *DropGraphTypeStatement) printTo(p *printer) {
	p.kw("DROP")
	p.kwIf(n.Property, "PROPERTY")
	p.kw("GRAPH", "TYPE")
	p.kwIf(n.IfExists, "IF", "EXISTS")
	p.node(n.Name)
}

func (n *GraphTypeSource) printTo(p *printer) {
	p.kwIf(n.As, "AS")
	p.opt(n.Copy)
	p.opt(n.Like)
	p.opt(n.Nested)
}

func (n *CopyOfGraphType) printTo(p *printer) {
	p.kw("COPY", "OF")
	p.opt(n.Reference)
	p.opt(n.External)
}

func (n *GraphTypeLikeGraph) printTo(p *printer) {
	p.kw("LIKE")
	p.node(n.Graph)
}

func (n *Typed) printTo(p *printer) {
	if n.Keyword {
		p.kw("TYPED")
	} else {
		p.kw("::")
	}
}
