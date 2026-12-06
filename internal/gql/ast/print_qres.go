package ast

// The printer cases of area QRES (qres.go).

func (n *AtSchemaClause) printTo(p *printer) {
	p.kw("AT")
	p.node(n.Schema)
}

func (n *UseGraphClause) printTo(p *printer) {
	p.kw("USE")
	p.node(n.Graph)
}

func (n *ReturnResultStatement) printTo(p *printer) {
	p.node(n.Return)
	p.opt(n.OrderByAndPage)
}

func (n *FinishStatement) printTo(p *printer) { p.kw("FINISH") }

func (n *ReturnStatement) printTo(p *printer) {
	p.kw("RETURN")
	p.node(n.Body)
}

func (n *ReturnStatementBody) printTo(p *printer) {
	if n.NoBindings {
		p.kw("NO", "BINDINGS")
		return
	}
	p.opt(n.Quantifier)
	p.kwIf(n.Asterisk, "*")
	p.opt(n.Items)
	p.opt(n.GroupBy)
}

func (n *ReturnItemList) printTo(p *printer) { list(p, ",", n.Items) }

func (n *ReturnItem) printTo(p *printer) {
	p.node(n.Value)
	qlinAlias(p, n.Alias)
}

func (n *SelectStatement) printTo(p *printer) {
	p.kw("SELECT")
	p.opt(n.Quantifier)
	p.kwIf(n.Asterisk, "*")
	p.opt(n.Items)
	p.opt(n.Body)
	p.opt(n.Where)
	p.opt(n.GroupBy)
	p.opt(n.Having)
	p.opt(n.OrderBy)
	p.opt(n.Offset)
	p.opt(n.Limit)
}

func (n *SelectItemList) printTo(p *printer) { list(p, ",", n.Items) }

func (n *SelectItem) printTo(p *printer) {
	p.node(n.Value)
	qlinAlias(p, n.Alias)
}

func (n *HavingClause) printTo(p *printer) {
	p.kw("HAVING")
	p.node(n.Condition)
}

func (n *SelectStatementBody) printTo(p *printer) {
	p.kw("FROM")
	p.opt(n.Matches)
	p.opt(n.Query)
}

func (n *SelectGraphMatchList) printTo(p *printer) { list(p, ",", n.Matches) }

func (n *SelectGraphMatch) printTo(p *printer) {
	p.node(n.Graph)
	p.node(n.Match)
}

func (n *GraphQuerySpecification) printTo(p *printer) {
	p.node(n.Graph)
	p.node(n.Query)
}

func (n *CallProcedureStatement) printTo(p *printer) {
	p.kwIf(n.Optional, "OPTIONAL")
	p.kw("CALL")
	p.node(n.Call)
}

func (n *InlineProcedureCall) printTo(p *printer) {
	p.opt(n.Scope)
	p.node(n.Procedure)
}

// printTo writes the parentheses, which an empty clause keeps around nothing.
func (n *VariableScopeClause) printTo(p *printer) {
	p.kw("(")
	p.opt(n.Variables)
	p.kw(")")
}

func (n *BindingVariableReferenceList) printTo(p *printer) { list(p, ",", n.Variables) }

func (n *NamedProcedureCall) printTo(p *printer) {
	p.node(n.Procedure)
	p.kw("(")
	p.opt(n.Arguments)
	p.kw(")")
	p.opt(n.Yield)
}

func (n *ProcedureArgumentList) printTo(p *printer) { list(p, ",", n.Arguments) }

func (n *GraphPatternBindingTable) printTo(p *printer) {
	p.node(n.Pattern)
	p.opt(n.Yield)
}

func (n *GraphPatternYieldClause) printTo(p *printer) {
	p.kw("YIELD")
	p.node(n.Items)
}

func (n *GraphPatternYieldItemList) printTo(p *printer) {
	if n.NoBindings {
		p.kw("NO", "BINDINGS")
		return
	}
	list(p, ",", n.Items)
}
