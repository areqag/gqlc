package ast

// postfixForm reports whether v, as an operand, has to be parenthesised
// although it is no operator expression. Two kinds of form do:
//
//   - a form with an operand of its own standing unbracketed at its edge: a
//     predicate's second part (IS NULL, IS LABELED, a colon and a label
//     expression, IS SOURCE OF ...) and the truth test IS TRUE, which bind
//     more loosely than a primary, and the keyword forms of a reference
//     value expression, GRAPH g and TABLE t, whose operand ends them;
//   - a form the parser builds at a level looser than a <value expression
//     primary> although it is bracketed: the keyword predicates (EXISTS,
//     ALL_DIFFERENT, SAME, PROPERTY_EXISTS), which are a <predicate> and
//     nothing tighter, the value functions such as ABS(a) or UPPER(a), which
//     are no <value expression primary>, and DURATION_BETWEEN, which is a
//     <duration value expression>. Written bare as the operand of a property
//     reference or a predicate, each is refused, so the parentheses that
//     made it one were in the source and are kept.
//
// A property reference is neither: its operand is at its left edge, but it
// binds as tightly as a primary, and parenthesising it would make a boolean
// one a <parenthesized value expression>, which no boolean operator takes.
func postfixForm(v ValueExpression) bool {
	switch v.(type) {
	case *NullPredicate, *ValueTypePredicate, *NormalizedPredicate, *DirectedPredicate,
		*LabeledPredicate, *SourceDestinationPredicate, *BooleanTest,
		*GraphReferenceValueExpression, *BindingTableReferenceValueExpression:
		return true
	case *ExistsPredicate, *AllDifferentPredicate, *SamePredicate, *PropertyExistsPredicate:
		return true
	case CharacterStringFunction, ListValueFunction, DatetimeValueFunction, DurationValueFunction, *DatetimeSubtraction:
		return true
	case *CharLengthExpression, *ByteLengthExpression, *PathLengthExpression, *CardinalityExpression,
		*AbsoluteValueExpression, *ModulusExpression, *TrigonometricFunction, *GeneralLogarithmFunction,
		*CommonLogarithm, *NaturalLogarithm, *ExponentialFunction, *PowerFunction, *SquareRoot,
		*FloorFunction, *CeilingFunction:
		return true
	}
	return false
}

// predIsNot writes IS, and NOT when not is set: the head of most predicates'
// second parts.
func predIsNot(p *printer, not bool) {
	p.kw("IS")
	p.kwIf(not, "NOT")
}

// The right <comparison predicand> is an operand of the <comp op>.
func (n *ComparisonPredicatePart2) printTo(p *printer) {
	p.node(n.Op)
	p.operand(n.Right)
}

func (n *CompOp) printTo(p *printer) { p.kw(n.Operator) }

// An ExistsPredicate holds one of its three bodies. A nested query
// specification brings its own braces; the others are in parentheses or in
// braces as Parenthesized says.
func (n *ExistsPredicate) printTo(p *printer) {
	p.kw("EXISTS")
	if n.NestedQuerySpecification != nil {
		p.node(n.NestedQuerySpecification)
		return
	}
	open, closing := "{", "}"
	if n.Parenthesized {
		open, closing = "(", ")"
	}
	p.kw(open)
	if n.MatchStatementBlock != nil {
		p.node(n.MatchStatementBlock)
	} else {
		p.node(n.GraphPattern)
	}
	p.kw(closing)
}

func (n *NullPredicate) printTo(p *printer) {
	p.operand(n.Operand)
	p.node(n.Part2)
}

func (n *NullPredicatePart2) printTo(p *printer) {
	predIsNot(p, n.Not)
	p.kw("NULL")
}

func (n *ValueTypePredicate) printTo(p *printer) {
	p.operand(n.Operand)
	p.node(n.Part2)
}

func (n *ValueTypePredicatePart2) printTo(p *printer) {
	predIsNot(p, n.Not)
	p.node(n.Typed)
	p.node(n.Type)
}

func (n *NormalizedPredicate) printTo(p *printer) {
	p.operand(n.Operand)
	p.node(n.Part2)
}

func (n *NormalizedPredicatePart2) printTo(p *printer) {
	predIsNot(p, n.Not)
	if n.NormalForm != nil {
		p.node(n.NormalForm)
	}
	p.kw("NORMALIZED")
}

func (n *DirectedPredicate) printTo(p *printer) {
	p.operand(n.Operand)
	p.node(n.Part2)
}

func (n *DirectedPredicatePart2) printTo(p *printer) {
	predIsNot(p, n.Not)
	p.kw("DIRECTED")
}

func (n *LabeledPredicate) printTo(p *printer) {
	p.operand(n.Operand)
	p.node(n.Part2)
}

func (n *LabeledPredicatePart2) printTo(p *printer) {
	p.node(n.IsLabeledOrColon)
	p.node(n.Label)
}

func (n *IsLabeledOrColon) printTo(p *printer) {
	if n.Colon {
		p.kw(":")
		return
	}
	predIsNot(p, n.Not)
	p.kw("LABELED")
}

func (n *SourceDestinationPredicate) printTo(p *printer) {
	p.operand(n.Node)
	if n.Source != nil {
		p.node(n.Source)
		return
	}
	p.node(n.Destination)
}

func (n *SourcePredicatePart2) printTo(p *printer) {
	predIsNot(p, n.Not)
	p.kw("SOURCE", "OF")
	p.node(n.Edge)
}

func (n *DestinationPredicatePart2) printTo(p *printer) {
	predIsNot(p, n.Not)
	p.kw("DESTINATION", "OF")
	p.node(n.Edge)
}

func (n *AllDifferentPredicate) printTo(p *printer) {
	p.kw("ALL_DIFFERENT", "(")
	list(p, ",", n.References)
	p.kw(")")
}

func (n *SamePredicate) printTo(p *printer) {
	p.kw("SAME", "(")
	list(p, ",", n.References)
	p.kw(")")
}

func (n *PropertyExistsPredicate) printTo(p *printer) {
	p.kw("PROPERTY_EXISTS", "(")
	p.node(n.Reference)
	p.kw(",")
	p.node(n.Property)
	p.kw(")")
}
