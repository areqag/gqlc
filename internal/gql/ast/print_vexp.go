package ast

func (n *GraphReferenceValueExpression) printTo(p *printer) {
	p.kwIf(n.Property, "PROPERTY")
	p.kw("GRAPH")
	p.node(n.Graph)
}

func (n *BindingTableReferenceValueExpression) printTo(p *printer) {
	p.kwIf(n.Binding, "BINDING")
	p.kw("TABLE")
	p.node(n.Table)
}

// A <record expression> is a <value expression primary>, so its primary is
// written as an operand: an operator expression or a predicate in it was
// parenthesised in the source.
func (n *RecordExpression) printTo(p *printer) { p.operand(n.Primary) }

func (n *DynamicParameterSpecification) printTo(p *printer) { p.node(n.Reference) }

func (*SessionUser) printTo(p *printer) { p.kw("SESSION_USER") }

func (n *LetValueExpression) printTo(p *printer) {
	p.kw("LET")
	p.node(n.Definitions)
	p.kw("IN")
	p.node(n.Expression)
	p.kw("END")
}

func (n *ValueQueryExpression) printTo(p *printer) {
	p.kw("VALUE")
	p.node(n.Query)
}

func (n *NullIfExpression) printTo(p *printer) {
	p.kw("NULLIF", "(")
	p.node(n.Left)
	p.kw(",")
	p.node(n.Right)
	p.kw(")")
}

func (n *CoalesceExpression) printTo(p *printer) {
	p.kw("COALESCE", "(")
	list(p, ",", n.Expressions)
	p.kw(")")
}

// The <case operand> is a <non-parenthesized value expression primary>, which
// no parenthesis may open, so it is written as it is.
func (n *SimpleCase) printTo(p *printer) {
	p.kw("CASE")
	p.node(n.Operand)
	vexpCaseBody(p, n.Whens, n.Else)
}

func (n *SearchedCase) printTo(p *printer) {
	p.kw("CASE")
	vexpCaseBody(p, n.Whens, n.Else)
}

// vexpCaseBody writes the when clauses of a <case specification>, its
// optional <else clause>, and END.
func vexpCaseBody[W Node](p *printer, whens []W, e *ElseClause) {
	for _, w := range whens {
		p.node(w)
	}
	if e != nil {
		p.node(e)
	}
	p.kw("END")
}

func (n *SimpleWhenClause) printTo(p *printer) {
	p.kw("WHEN")
	p.node(n.Operands)
	p.kw("THEN")
	p.node(n.Result)
}

func (n *SearchedWhenClause) printTo(p *printer) {
	p.kw("WHEN")
	p.node(n.Condition)
	p.kw("THEN")
	p.node(n.Result)
}

func (n *ElseClause) printTo(p *printer) {
	p.kw("ELSE")
	p.node(n.Result)
}

func (n *WhenOperandList) printTo(p *printer) { list(p, ",", n.Operands) }

// The primary of a <when operand> is a <non-parenthesized value expression
// primary>, written as it is, as the <case operand> is.
func (n *PrimaryWhenOperand) printTo(p *printer) { p.node(n.Primary) }

func (n *CastSpecification) printTo(p *printer) {
	p.kw("CAST", "(")
	p.node(n.Operand)
	p.kw("AS")
	p.node(n.Target)
	p.kw(")")
}
