package ast

// The printer's cases for area NODE.

func (n *NodeSynonym) printTo(p *printer) {
	if n.Vertex {
		p.kw("VERTEX")
	} else {
		p.kw("NODE")
	}
}

func (n *NodeTypePattern) printTo(p *printer) {
	if n.Synonym != nil {
		p.node(n.Synonym)
		p.kwIf(n.Type, "TYPE")
		p.opt(n.Name)
	}
	p.token("(")
	p.opt(n.Alias)
	p.opt(n.Filler)
	p.token(")")
}

func (n *NodeTypePhrase) printTo(p *printer) {
	p.node(n.Synonym)
	p.kwIf(n.Type, "TYPE")
	p.node(n.Filler)
	if n.Alias != nil {
		p.kw("AS")
		p.node(n.Alias)
	}
}

func (n *NodeTypePhraseFillerName) printTo(p *printer) {
	p.node(n.Name)
	p.opt(n.Filler)
}

func (n *NodeTypeFillerKeyLabelSet) printTo(p *printer) {
	p.node(n.Key)
	p.opt(n.ImpliedContent)
}

func (n *NodeTypeKeyLabelSet) printTo(p *printer) {
	p.opt(n.LabelSet)
	p.node(n.Implies)
}

func (n *NodeTypeLabelSet) printTo(p *printer) { p.node(n.LabelSet) }

func (n *NodeTypePropertyTypes) printTo(p *printer) { p.node(n.PropertyTypes) }

func (n *NodeTypeImpliedContentLabelSet) printTo(p *printer) {
	p.node(n.LabelSet)
	p.node(n.PropertyTypes)
}
