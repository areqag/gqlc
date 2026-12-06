package ast

// callOperands writes a function call: name, then its operands in parentheses,
// separated by commas. Each operand is read at a level below the full value
// expression, so it goes through operand, which parenthesises an operator
// expression.
func callOperands(p *printer, name string, operands ...ValueExpression) {
	p.kw(name, "(")
	for i, v := range operands {
		if i > 0 {
			p.kw(",")
		}
		p.operand(v)
	}
	p.kw(")")
}

// A BooleanTest without an Operand stands for its <truth value> alone, as
// area BNUM's tests build one, and is written as that word. A truth test does
// not chain: one that is the operand of another is parenthesised.
func (n *BooleanTest) printTo(p *printer) {
	if n.Operand == nil {
		p.kw(n.TruthValue)
		return
	}
	if _, ok := n.Operand.(*BooleanTest); ok {
		p.parens(n.Operand)
	} else {
		p.operand(n.Operand)
	}
	p.kw("IS")
	p.kwIf(n.Not, "NOT")
	p.kw(n.TruthValue)
}

func (n *CharLengthExpression) printTo(p *printer) {
	callOperands(p, bnumSpelling(n.Character, "CHARACTER_LENGTH", "CHAR_LENGTH"), n.Operand)
}

func (n *ByteLengthExpression) printTo(p *printer) {
	callOperands(p, bnumSpelling(n.Octet, "OCTET_LENGTH", "BYTE_LENGTH"), n.Operand)
}

func (n *PathLengthExpression) printTo(p *printer) { callOperands(p, "PATH_LENGTH", n.Operand) }

func (n *CardinalityExpression) printTo(p *printer) {
	callOperands(p, bnumSpelling(n.Size, "SIZE", "CARDINALITY"), n.Argument)
}

func (n *AbsoluteValueExpression) printTo(p *printer) { callOperands(p, "ABS", n.Operand) }

func (n *ModulusExpression) printTo(p *printer) { callOperands(p, "MOD", n.Dividend, n.Divisor) }

func (n *TrigonometricFunction) printTo(p *printer) { callOperands(p, n.Name, n.Operand) }

func (n *GeneralLogarithmFunction) printTo(p *printer) {
	callOperands(p, "LOG", n.Base, n.Argument)
}

func (n *CommonLogarithm) printTo(p *printer) { callOperands(p, "LOG10", n.Operand) }

func (n *NaturalLogarithm) printTo(p *printer) { callOperands(p, "LN", n.Operand) }

func (n *ExponentialFunction) printTo(p *printer) { callOperands(p, "EXP", n.Operand) }

func (n *PowerFunction) printTo(p *printer) { callOperands(p, "POWER", n.Base, n.Exponent) }

func (n *SquareRoot) printTo(p *printer) { callOperands(p, "SQRT", n.Operand) }

func (n *FloorFunction) printTo(p *printer) { callOperands(p, "FLOOR", n.Operand) }

func (n *CeilingFunction) printTo(p *printer) {
	callOperands(p, bnumSpelling(n.Ceiling, "CEILING", "CEIL"), n.Operand)
}

// bnumSpelling picks a function's name by the synonym flag the tree records.
func bnumSpelling(flag bool, set, unset string) string {
	if flag {
		return set
	}
	return unset
}
