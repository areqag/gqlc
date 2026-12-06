package ast

func (n *DateFunction) printTo(p *printer) { tempFunction(p, n.Name, "DATE", n.Parameters) }

func (n *TimeFunction) printTo(p *printer) { tempFunction(p, n.Name, "ZONED_TIME", n.Parameters) }

func (n *LocaltimeFunction) printTo(p *printer) {
	p.kw("LOCAL_TIME")
	if n.Parenthesized {
		tempParameters(p, n.Parameters)
	}
}

func (n *DatetimeFunction) printTo(p *printer) {
	tempFunction(p, n.Name, "ZONED_DATETIME", n.Parameters)
}

func (n *LocaldatetimeFunction) printTo(p *printer) {
	tempFunction(p, n.Name, "LOCAL_DATETIME", n.Parameters)
}

func (n *DatetimeSubtraction) printTo(p *printer) {
	p.kw("DURATION_BETWEEN", "(")
	p.node(n.Parameters)
	p.kw(")")
	p.opt(n.Qualifier)
}

func (n *DatetimeSubtractionParameters) printTo(p *printer) {
	tempDatetimeValue(p, n.First)
	p.kw(",")
	tempDatetimeValue(p, n.Second)
}

// tempDatetimeValue writes v as a <datetime value expression>: a chain of +
// and - whose leftmost operand, or else one of whose added operands, is a
// primary. A chain prints as it is, its leftmost operand parenthesised when it
// is an operator expression (operand), so a primary; anything else that is
// not a primary, such as -a or a * x, is parenthesised to make it one.
func tempDatetimeValue(p *printer, v ValueExpression) {
	if b, ok := v.(*BinaryExpression); ok && (b.Operator == "+" || b.Operator == "-") {
		p.node(v)
		return
	}
	p.operand(v)
}

func (n *DurationFunction) printTo(p *printer) {
	p.kw("DURATION")
	tempParameters(p, n.Parameters)
}

func (n *DurationAbsoluteValueFunction) printTo(p *printer) { callOperands(p, "ABS", n.Operand) }

// tempFunction writes a temporal function called name: the parenthesised form
// when name is named, the one that takes parameters, and the bare keyword,
// such as CURRENT_DATE, otherwise.
func tempFunction(p *printer, name, named string, params Node) {
	p.kw(name)
	if name == named {
		tempParameters(p, params)
	}
}

// tempParameters writes a temporal function's parameters, which may be
// absent, in parentheses.
func tempParameters(p *printer, params Node) {
	p.kw("(")
	p.opt(params)
	p.kw(")")
}
