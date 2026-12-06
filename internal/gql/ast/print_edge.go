package ast

// The printer's cases for area EDGE. Each arc's opening and closing brackets
// (-[ and ]->, <-[ and ]-, ~[ and ]~) are single tokens of the lexer, so each
// is written as one.

func (n *EdgeSynonym) printTo(p *printer) {
	if n.Relationship {
		p.kw("RELATIONSHIP")
	} else {
		p.kw("EDGE")
	}
}

func (n *EdgeKind) printTo(p *printer) {
	if n.Undirected {
		p.kw("UNDIRECTED")
	} else {
		p.kw("DIRECTED")
	}
}

func (n *EdgeTypePattern) printTo(p *printer) {
	p.opt(n.Kind)
	if n.Synonym != nil {
		p.node(n.Synonym)
		p.kwIf(n.Type, "TYPE")
		p.opt(n.Name)
	}
	p.node(n.Endpoints)
}

func (n *EdgeTypePatternPointingRight) printTo(p *printer) {
	p.node(n.Source)
	p.node(n.Arc)
	p.node(n.Destination)
}

func (n *EdgeTypePatternPointingLeft) printTo(p *printer) {
	p.node(n.Destination)
	p.node(n.Arc)
	p.node(n.Source)
}

func (n *EdgeTypePatternUndirected) printTo(p *printer) {
	p.node(n.Source)
	p.node(n.Arc)
	p.node(n.Destination)
}

func (n *ArcTypePointingRight) printTo(p *printer) { edgeArc(p, "-[", n.Filler, "]->") }

func (n *ArcTypePointingLeft) printTo(p *printer) { edgeArc(p, "<-[", n.Filler, "]-") }

func (n *ArcTypeUndirected) printTo(p *printer) { edgeArc(p, "~[", n.Filler, "]~") }

// edgeArc writes an arc type: its opening symbol, its filler, and its closing
// symbol.
func edgeArc(p *printer, open string, filler EdgeTypeFiller, closing string) {
	p.token(open)
	p.opt(filler)
	p.token(closing)
}

func (n *NodeTypeReferenceAlias) printTo(p *printer) { p.parens(n.Alias) }

func (n *NodeTypeReferenceFiller) printTo(p *printer) {
	p.token("(")
	p.opt(n.Filler)
	p.token(")")
}

func (n *EdgeTypePhrase) printTo(p *printer) {
	p.node(n.Kind)
	p.node(n.Synonym)
	p.kwIf(n.Type, "TYPE")
	p.node(n.Filler)
	p.node(n.Endpoints)
}

func (n *EdgeTypePhraseFillerName) printTo(p *printer) {
	p.node(n.Name)
	p.opt(n.Filler)
}

func (n *EdgeTypeFillerKeyLabelSet) printTo(p *printer) {
	p.node(n.Key)
	p.opt(n.ImpliedContent)
}

func (n *EdgeTypeKeyLabelSet) printTo(p *printer) {
	p.opt(n.LabelSet)
	p.node(n.Implies)
}

func (n *EdgeTypeLabelSet) printTo(p *printer) { p.node(n.LabelSet) }

func (n *EdgeTypePropertyTypes) printTo(p *printer) { p.node(n.PropertyTypes) }

func (n *EdgeTypeImpliedContentLabelSet) printTo(p *printer) {
	p.node(n.LabelSet)
	p.node(n.PropertyTypes)
}

func (n *EndpointPairPhrase) printTo(p *printer) {
	p.kw("CONNECTING")
	p.node(n.Pair)
}

func (n *EndpointPairPointingRight) printTo(p *printer) {
	p.token("(")
	p.node(n.Source)
	p.node(n.Connector)
	p.node(n.Destination)
	p.token(")")
}

func (n *EndpointPairPointingLeft) printTo(p *printer) {
	p.token("(")
	p.node(n.Destination)
	p.token("<-")
	p.node(n.Source)
	p.token(")")
}

func (n *EndpointPairUndirected) printTo(p *printer) {
	p.token("(")
	p.node(n.Source)
	p.node(n.Connector)
	p.node(n.Destination)
	p.token(")")
}

func (n *ConnectorPointingRight) printTo(p *printer) {
	if n.To {
		p.kw("TO")
	} else {
		p.kw("->")
	}
}

func (n *ConnectorUndirected) printTo(p *printer) {
	if n.To {
		p.kw("TO")
	} else {
		p.kw("~")
	}
}
