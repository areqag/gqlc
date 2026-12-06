package ast

// The printer cases of area QLIN (qlin.go). A composite query expression is
// written in the order the parser's loop reads it, left operand first, so the
// left-nested tree comes back as it was; every primary ends in a result
// statement or a closing brace, which is where the next conjunction starts.

func (n *CompositeQueryStatement) printTo(p *printer) { p.node(n.Expression) }

func (n *CompositeQueryExpression) printTo(p *printer) {
	p.opt(n.Left)
	p.opt(n.Conjunction)
	p.node(n.Primary)
}

func (n *Otherwise) printTo(p *printer) { p.kw("OTHERWISE") }

func (n *SetOperator) printTo(p *printer) {
	p.kw(n.Operator)
	p.opt(n.Quantifier)
}

func (n *FocusedLinearQueryStatementParts) printTo(p *printer) {
	for _, part := range n.Parts {
		p.node(part)
	}
	p.node(n.Last)
}

func (n *FocusedLinearQueryStatementPart) printTo(p *printer) {
	p.node(n.UseGraph)
	p.node(n.Statement)
}

func (n *FocusedLinearQueryAndPrimitiveResultStatementPart) printTo(p *printer) {
	p.node(n.UseGraph)
	p.node(n.Statement)
	p.node(n.Result)
}

func (n *FocusedPrimitiveResultStatement) printTo(p *printer) {
	p.node(n.UseGraph)
	p.node(n.Result)
}

func (n *FocusedNestedQuerySpecification) printTo(p *printer) {
	p.node(n.UseGraph)
	p.node(n.Query)
}

func (n *AmbientLinearQueryAndPrimitiveResult) printTo(p *printer) {
	p.opt(n.Statement)
	p.node(n.Result)
}

func (n *SimpleLinearQueryStatement) printTo(p *printer) { qlinEach(p, n.Statements) }

func (n *SimpleMatchStatement) printTo(p *printer) {
	p.kw("MATCH")
	p.node(n.Pattern)
}

func (n *OptionalMatchStatement) printTo(p *printer) {
	p.kw("OPTIONAL")
	p.node(n.Operand)
}

func (n *BracedMatchStatementBlock) printTo(p *printer) {
	p.kw("{")
	p.node(n.Block)
	p.kw("}")
}

func (n *ParenthesizedMatchStatementBlock) printTo(p *printer) { p.parens(n.Block) }

func (n *MatchStatementBlock) printTo(p *printer) { qlinEach(p, n.Statements) }

func (n *CallQueryStatement) printTo(p *printer) { p.node(n.Call) }

func (n *FilterStatement) printTo(p *printer) {
	p.kw("FILTER")
	p.opt(n.Where)
	p.opt(n.Condition)
}

func (n *LetStatement) printTo(p *printer) {
	p.kw("LET")
	p.node(n.Definitions)
}

func (n *LetVariableDefinitionList) printTo(p *printer) { list(p, ",", n.Definitions) }

func (n *LetValueAssignment) printTo(p *printer) {
	p.node(n.Variable)
	p.kw("=")
	p.node(n.Value)
}

func (n *ForStatement) printTo(p *printer) {
	p.kw("FOR")
	p.node(n.Item)
	p.opt(n.OrdinalityOrOffset)
}

func (n *ForItem) printTo(p *printer) {
	p.node(n.Alias)
	p.kw("IN")
	p.node(n.Source)
}

func (n *ForOrdinalityOrOffset) printTo(p *printer) {
	p.kw("WITH", n.Keyword)
	p.node(n.Variable)
}

func (n *OrderByAndPage) printTo(p *printer) {
	p.node(n.OrderBy)
	p.opt(n.Offset)
	p.opt(n.Limit)
}

func (n *OffsetAndLimit) printTo(p *printer) {
	p.node(n.Offset)
	p.opt(n.Limit)
}

func (n *WhereClause) printTo(p *printer) {
	p.kw("WHERE")
	p.node(n.Condition)
}

func (n *YieldClause) printTo(p *printer) {
	p.kw("YIELD")
	p.node(n.Items)
}

func (n *YieldItemList) printTo(p *printer) { list(p, ",", n.Items) }

func (n *YieldItem) printTo(p *printer) {
	p.node(n.Name)
	qlinAlias(p, n.Alias)
}

func (n *GroupByClause) printTo(p *printer) {
	p.kw("GROUP", "BY")
	p.node(n.Elements)
}

func (n *GroupingElements) printTo(p *printer) { list(p, ",", n.Elements) }

func (n *EmptyGroupingSet) printTo(p *printer) { p.kw("(", ")") }

func (n *OrderByClause) printTo(p *printer) {
	p.kw("ORDER", "BY")
	p.node(n.Specifications)
}

func (n *SortSpecificationList) printTo(p *printer) { list(p, ",", n.Specifications) }

func (n *SortSpecification) printTo(p *printer) {
	p.node(n.Key)
	p.opt(n.Ordering)
	p.opt(n.NullOrdering)
}

// printTo writes the ordering keyword as it was spelled: ASC, ASCENDING, DESC
// or DESCENDING.
func (n *OrderingSpecification) printTo(p *printer) { p.kw(n.Keyword) }

func (n *NullOrdering) printTo(p *printer) { p.kw("NULLS", n.Keyword) }

func (n *LimitClause) printTo(p *printer) {
	p.kw("LIMIT")
	p.node(n.Count)
}

func (n *OffsetClause) printTo(p *printer) {
	p.node(n.Synonym)
	p.node(n.Count)
}

// printTo writes the synonym as it was spelled: OFFSET or SKIP.
func (n *OffsetSynonym) printTo(p *printer) { p.kw(n.Keyword) }

// qlinEach writes each of items in order, with nothing between them but the
// space every token is written after.
func qlinEach[N Node](p *printer, items []N) {
	for _, n := range items {
		p.node(n)
	}
}

// qlinAlias writes AS and alias when alias is present: the alias of a yield,
// return or select item.
func qlinAlias(p *printer, alias *Identifier) {
	if alias != nil {
		p.kw("AS")
		p.node(alias)
	}
}
