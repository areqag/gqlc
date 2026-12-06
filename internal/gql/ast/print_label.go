package ast

// The printer's cases for area LABEL.

func (n *IsOrColon) printTo(p *printer) {
	if n.Keyword {
		p.kw("IS")
	} else {
		p.kw(":")
	}
}

func (n *LabelSetPhraseLabel) printTo(p *printer) {
	p.kw("LABEL")
	p.node(n.Name)
}

func (n *LabelSetPhraseLabels) printTo(p *printer) {
	p.kw("LABELS")
	p.node(n.Labels)
}

func (n *LabelSetPhraseIsOrColon) printTo(p *printer) {
	p.node(n.IsOrColon)
	p.node(n.Labels)
}

func (n *LabelSetSpecification) printTo(p *printer) { list(p, "&", n.Names) }

func (n *PropertyTypesSpecification) printTo(p *printer) {
	p.token("{")
	p.opt(n.List)
	p.token("}")
}

func (n *PropertyTypeList) printTo(p *printer) { list(p, ",", n.Types) }

func (n *PropertyType) printTo(p *printer) {
	p.node(n.Name)
	p.opt(n.Typed)
	p.node(n.Type)
}
