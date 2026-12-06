package ast

func (n *SubstringFunction) printTo(p *printer) {
	callOperands(p, n.Function, n.Source, n.Length)
}

func (n *Fold) printTo(p *printer) { callOperands(p, n.Function, n.Operand) }

func (n *SingleCharacterTrimFunction) printTo(p *printer) {
	p.kw("TRIM", "(")
	p.node(n.Operands)
	p.kw(")")
}

func (n *TrimOperands) printTo(p *printer) {
	p.opt(n.Specification)
	if n.Character != nil {
		p.operand(n.Character)
	}
	p.kwIf(n.From, "FROM")
	p.operand(n.Source)
}

func (n *TrimSpecification) printTo(p *printer) { p.kw(n.Specification) }

func (n *MultiCharacterTrimFunction) printTo(p *printer) {
	if n.Character == nil {
		callOperands(p, n.Function, n.Source)
		return
	}
	callOperands(p, n.Function, n.Source, n.Character)
}

func (n *NormalizeFunction) printTo(p *printer) {
	p.kw("NORMALIZE", "(")
	p.operand(n.Operand)
	if n.NormalForm != nil {
		p.kw(",")
		p.node(n.NormalForm)
	}
	p.kw(")")
}

func (n *NormalForm) printTo(p *printer) { p.kw(n.Form) }
