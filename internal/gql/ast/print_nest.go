package ast

func (n *NestedGraphTypeSpecification) printTo(p *printer) {
	p.kw("{")
	p.node(n.Body)
	p.kw("}")
}

func (n *ElementTypeList) printTo(p *printer) { list(p, ",", n.Elements) }
