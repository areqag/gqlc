package ast

func (n *FocusedLinearDataModifyingStatementBody) printTo(p *printer) {
	p.node(n.UseGraph)
	p.node(n.Statements)
	p.opt(n.Result)
}

func (n *FocusedNestedDataModifyingProcedureSpecification) printTo(p *printer) {
	p.node(n.UseGraph)
	p.node(n.Procedure)
}

func (n *AmbientLinearDataModifyingStatementBody) printTo(p *printer) {
	p.node(n.Statements)
	p.opt(n.Result)
}

func (n *SimpleLinearDataAccessingStatement) printTo(p *printer) {
	for _, s := range n.Statements {
		p.node(s)
	}
}

func (n *CallDataModifyingProcedureStatement) printTo(p *printer) { p.node(n.Call) }

func (n *InsertStatement) printTo(p *printer) {
	p.kw("INSERT")
	p.node(n.Pattern)
}

func (n *InsertGraphPattern) printTo(p *printer) { list(p, ",", n.Paths) }

// printTo writes the nodes with each edge between the two it joins.
func (n *InsertPathPattern) printTo(p *printer) {
	for i, node := range n.Nodes {
		if i > 0 {
			p.node(n.Edges[i-1])
		}
		p.node(node)
	}
}

func (n *InsertNodePattern) printTo(p *printer) { p.dmlBracketedFiller("(", n.Filler, ")") }

func (n *InsertEdgePointingLeft) printTo(p *printer) { p.dmlBracketedFiller("<-[", n.Filler, "]-") }

func (n *InsertEdgePointingRight) printTo(p *printer) { p.dmlBracketedFiller("-[", n.Filler, "]->") }

func (n *InsertEdgeUndirected) printTo(p *printer) { p.dmlBracketedFiller("~[", n.Filler, "]~") }

// dmlBracketedFiller writes an insert node or edge pattern: its opening
// bracket, the filler when there is one, and its closing bracket, each bracket
// one token.
func (p *printer) dmlBracketedFiller(open string, filler *InsertElementPatternFiller, closeSym string) {
	p.kw(open)
	if filler != nil {
		p.node(filler)
	}
	p.kw(closeSym)
}

func (n *InsertElementPatternFiller) printTo(p *printer) {
	if n.Variable != nil {
		p.node(n.Variable)
	}
	if n.LabelsAndProperties != nil {
		p.node(n.LabelsAndProperties)
	}
}

func (n *LabelAndPropertySetSpecification) printTo(p *printer) {
	if n.IsOrColon != nil {
		p.node(n.IsOrColon)
	}
	if n.Labels != nil {
		p.node(n.Labels)
	}
	if n.Properties != nil {
		p.node(n.Properties)
	}
}

func (n *SetStatement) printTo(p *printer) {
	p.kw("SET")
	p.node(n.Items)
}

func (n *SetItemList) printTo(p *printer) { list(p, ",", n.Items) }

func (n *SetPropertyItem) printTo(p *printer) {
	p.node(n.Variable)
	p.kw(".")
	p.node(n.Property)
	p.kw("=")
	p.node(n.Value)
}

func (n *SetAllPropertiesItem) printTo(p *printer) {
	p.node(n.Variable)
	p.kw("=", "{")
	if n.Properties != nil {
		p.node(n.Properties)
	}
	p.kw("}")
}

func (n *SetLabelItem) printTo(p *printer) { p.dmlLabelItem(n.Variable, n.IsOrColon, n.Label) }

func (n *RemoveStatement) printTo(p *printer) {
	p.kw("REMOVE")
	p.node(n.Items)
}

func (n *RemoveItemList) printTo(p *printer) { list(p, ",", n.Items) }

func (n *RemovePropertyItem) printTo(p *printer) {
	p.node(n.Variable)
	p.kw(".")
	p.node(n.Property)
}

func (n *RemoveLabelItem) printTo(p *printer) { p.dmlLabelItem(n.Variable, n.IsOrColon, n.Label) }

// dmlLabelItem writes a set or remove label item: the variable, its <is or
// colon> and the label.
func (p *printer) dmlLabelItem(v *BindingVariableReference, ioc *IsOrColon, label *Identifier) {
	p.node(v)
	p.node(ioc)
	p.node(label)
}

// printTo writes DETACH or NODETACH before DELETE when Mode records one, and
// DELETE alone otherwise.
func (n *DeleteStatement) printTo(p *printer) {
	if n.Mode != 0 {
		p.kw(n.Mode.String())
	}
	p.kw("DELETE")
	p.node(n.Items)
}

func (n *DeleteItemList) printTo(p *printer) { list(p, ",", n.Items) }

func (n *DeleteItem) printTo(p *printer) { p.node(n.Value) }
