package ast

func (n *CountAll) printTo(p *printer) { p.kw("COUNT", "(", "*", ")") }

func (n *GeneralSetFunction) printTo(p *printer) {
	p.node(n.Type)
	p.kw("(")
	p.opt(n.Quantifier)
	p.node(n.Operand)
	p.kw(")")
}

func (n *GeneralSetFunctionType) printTo(p *printer) { p.kw(n.Keyword) }

func (n *BinarySetFunction) printTo(p *printer) {
	p.node(n.Type)
	p.kw("(")
	p.node(n.Dependent)
	p.kw(",")
	p.operand(n.Independent)
	p.kw(")")
}

func (n *BinarySetFunctionType) printTo(p *printer) { p.kw(n.Keyword) }

func (n *DependentValueExpression) printTo(p *printer) {
	p.opt(n.Quantifier)
	p.operand(n.Expression)
}

func (n *SetQuantifier) printTo(p *printer) { p.kw(n.Keyword) }

// A reference whose Variable is nil records no name, as the stand-ins some
// areas' tests read a word into do; any regular identifier reads back to it,
// so one fixed name is written.
func (n *BindingVariableReference) printTo(p *printer) {
	if n.Variable == nil {
		p.token("v")
		return
	}
	p.identifier(n.Variable)
}

func (n *ElementIDFunction) printTo(p *printer) {
	p.kw("ELEMENT_ID", "(")
	p.node(n.Variable)
	p.kw(")")
}

func (n *PropertyReference) printTo(p *printer) {
	agglPrimary(p, n.Source)
	p.kw(".")
	p.identifier(n.Name)
}

func (n *PathValueConstructor) printTo(p *printer) { p.node(n.ByEnumeration) }

func (n *PathValueConstructorByEnumeration) printTo(p *printer) {
	p.kw("PATH", "[")
	p.node(n.Elements)
	p.kw("]")
}

func (n *PathElementList) printTo(p *printer) {
	agglPrimary(p, n.Start)
	for _, s := range n.Steps {
		p.node(s)
	}
}

func (n *PathElementListStep) printTo(p *printer) {
	p.kw(",")
	agglPrimary(p, n.Edge)
	p.kw(",")
	agglPrimary(p, n.Node)
}

func (n *TrimListFunction) printTo(p *printer) { callOperands(p, "TRIM", n.List, n.Count) }

func (n *ElementsFunction) printTo(p *printer) { callOperands(p, "ELEMENTS", n.Path) }

func (n *ListValueConstructor) printTo(p *printer) { p.node(n.ByEnumeration) }

func (n *ListValueConstructorByEnumeration) printTo(p *printer) {
	p.opt(n.TypeName)
	p.kw("[")
	p.opt(n.Elements)
	p.kw("]")
}

func (n *ListElementList) printTo(p *printer) { list(p, ",", n.Elements) }

func (n *RecordConstructor) printTo(p *printer) {
	p.kwIf(n.Record, "RECORD")
	p.node(n.Fields)
}

func (n *FieldsSpecification) printTo(p *printer) {
	p.kw("{")
	p.opt(n.Fields)
	p.kw("}")
}

func (n *FieldList) printTo(p *printer) { list(p, ",", n.Fields) }

func (n *Field) printTo(p *printer) {
	p.identifier(n.Name)
	p.kw(":")
	p.node(n.Value)
}

// agglPrimary writes v where only a <value expression primary> stands, as a
// property source or a path element: in parentheses when it is an operator
// expression (operand), or a function the engine reads above the primary
// level, which a primary position does not admit bare.
func agglPrimary(p *printer, v ValueExpression) {
	if agglAbovePrimary(v) {
		p.parens(v)
		return
	}
	p.operand(v)
}

// agglAbovePrimary reports whether v is a value function, or a datetime
// subtraction, which the engine reads at a level above <value expression
// primary>.
func agglAbovePrimary(v ValueExpression) bool {
	switch v.(type) {
	case CharacterStringFunction, DatetimeValueFunction, DurationValueFunction, ListValueFunction,
		*DatetimeSubtraction, *CharLengthExpression, *ByteLengthExpression, *PathLengthExpression,
		*CardinalityExpression, *AbsoluteValueExpression, *ModulusExpression, *TrigonometricFunction,
		*GeneralLogarithmFunction, *CommonLogarithm, *NaturalLogarithm, *ExponentialFunction,
		*PowerFunction, *SquareRoot, *FloorFunction, *CeilingFunction:
		return true
	}
	return false
}
