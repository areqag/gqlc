package ast

// The label expressions and the simplified contents need no parentheses of
// the printer's: each level's node admits only the next tighter level on its
// right (LabelDisjunction.Right is a LabelTerm, not a disjunction), and the
// parentheses the source wrote are nodes of their own
// (ParenthesizedLabelExpression, SimplifiedParenthesizedContents). So writing
// each node's operands in order gives back its grouping.

func (n *LabelDisjunction) printTo(p *printer) {
	p.node(n.Left)
	p.kw("|")
	p.node(n.Right)
}

func (n *LabelConjunction) printTo(p *printer) {
	p.node(n.Left)
	p.kw("&")
	p.node(n.Right)
}

func (n *LabelNegation) printTo(p *printer) {
	p.kw("!")
	p.node(n.Primary)
}

func (*WildcardLabel) printTo(p *printer) { p.kw("%") }

func (n *ParenthesizedLabelExpression) printTo(p *printer) { p.parens(n.Expression) }

func (n *ElementVariableReference) printTo(p *printer) { p.node(n.Reference) }

func (n *PathVariableReference) printTo(p *printer) { p.node(n.Reference) }

func (*QuantifierAsterisk) printTo(p *printer) { p.kw("*") }

func (*QuantifierPlusSign) printTo(p *printer) { p.kw("+") }

func (n *FixedQuantifier) printTo(p *printer) {
	p.kw("{")
	p.node(n.Count)
	p.kw("}")
}

func (n *GeneralQuantifier) printTo(p *printer) {
	p.kw("{")
	p.opt(n.Lower)
	p.kw(",")
	p.opt(n.Upper)
	p.kw("}")
}

// lblqDelimited writes contents between the opening and closing delimiters of
// a <simplified defaulting ...> production, each one token.
func lblqDelimited(p *printer, open string, contents SimplifiedContents, closing string) {
	p.kw(open)
	p.node(contents)
	p.kw(closing)
}

func (n *SimplifiedDefaultingLeft) printTo(p *printer) {
	lblqDelimited(p, "<-/", n.Contents, "/-")
}

func (n *SimplifiedDefaultingUndirected) printTo(p *printer) {
	lblqDelimited(p, "~/", n.Contents, "/~")
}

func (n *SimplifiedDefaultingRight) printTo(p *printer) {
	lblqDelimited(p, "-/", n.Contents, "/->")
}

func (n *SimplifiedDefaultingLeftOrUndirected) printTo(p *printer) {
	lblqDelimited(p, "<~/", n.Contents, "/~")
}

func (n *SimplifiedDefaultingUndirectedOrRight) printTo(p *printer) {
	lblqDelimited(p, "~/", n.Contents, "/~>")
}

func (n *SimplifiedDefaultingLeftOrRight) printTo(p *printer) {
	lblqDelimited(p, "<-/", n.Contents, "/->")
}

func (n *SimplifiedDefaultingAnyDirection) printTo(p *printer) {
	lblqDelimited(p, "-/", n.Contents, "/-")
}

func (n *SimplifiedPathUnion) printTo(p *printer) { list(p, "|", n.Terms) }

func (n *SimplifiedMultisetAlternation) printTo(p *printer) { list(p, "|+|", n.Terms) }

func (n *SimplifiedConcatenation) printTo(p *printer) {
	p.node(n.Left)
	p.node(n.Right)
}

func (n *SimplifiedConjunction) printTo(p *printer) {
	p.node(n.Left)
	p.kw("&")
	p.node(n.Right)
}

func (n *SimplifiedQuantified) printTo(p *printer) {
	p.node(n.Tertiary)
	p.node(n.Quantifier)
}

func (n *SimplifiedQuestioned) printTo(p *printer) {
	p.node(n.Tertiary)
	p.kw("?")
}

// lblqOverride writes a <simplified direction override>: the secondary s
// after prefix and before suffix, either of which may be empty.
func lblqOverride(p *printer, prefix string, s SimplifiedSecondary, suffix string) {
	p.kwIf(prefix != "", prefix)
	p.node(s)
	p.kwIf(suffix != "", suffix)
}

func (n *SimplifiedOverrideLeft) printTo(p *printer) { lblqOverride(p, "<", n.Secondary, "") }

func (n *SimplifiedOverrideUndirected) printTo(p *printer) { lblqOverride(p, "~", n.Secondary, "") }

func (n *SimplifiedOverrideRight) printTo(p *printer) { lblqOverride(p, "", n.Secondary, ">") }

func (n *SimplifiedOverrideLeftOrUndirected) printTo(p *printer) {
	lblqOverride(p, "<~", n.Secondary, "")
}

func (n *SimplifiedOverrideUndirectedOrRight) printTo(p *printer) {
	lblqOverride(p, "~", n.Secondary, ">")
}

func (n *SimplifiedOverrideLeftOrRight) printTo(p *printer) { lblqOverride(p, "<", n.Secondary, ">") }

func (n *SimplifiedOverrideAnyDirection) printTo(p *printer) { lblqOverride(p, "-", n.Secondary, "") }

func (n *SimplifiedNegation) printTo(p *printer) {
	p.kw("!")
	p.node(n.Primary)
}

func (n *SimplifiedParenthesizedContents) printTo(p *printer) { p.parens(n.Contents) }
