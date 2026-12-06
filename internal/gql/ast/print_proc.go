package ast

func (n *ProcedureSpecification) printTo(p *printer) { p.node(n.Body) }

func (n *CatalogModifyingProcedureSpecification) printTo(p *printer) { p.node(n.Body) }

func (n *DataModifyingProcedureSpecification) printTo(p *printer) { p.node(n.Body) }

func (n *QuerySpecification) printTo(p *printer) { p.node(n.Body) }

func (n *NestedProcedureSpecification) printTo(p *printer) { p.procBraces(n.Procedure) }

func (n *NestedDataModifyingProcedureSpecification) printTo(p *printer) { p.procBraces(n.Procedure) }

func (n *NestedQuerySpecification) printTo(p *printer) { p.procBraces(n.Query) }

// procBraces writes n, a procedure specification, in braces.
func (p *printer) procBraces(n Node) {
	p.kw("{")
	p.node(n)
	p.kw("}")
}

func (n *ProcedureBody) printTo(p *printer) {
	if n.AtSchema != nil {
		p.node(n.AtSchema)
	}
	if n.Bindings != nil {
		p.node(n.Bindings)
	}
	p.node(n.Statements)
}

func (n *BindingVariableDefinitionBlock) printTo(p *printer) {
	for _, d := range n.Definitions {
		p.node(d)
	}
}

func (n *GraphVariableDefinition) printTo(p *printer) {
	p.kwIf(n.Property, "PROPERTY")
	p.kw("GRAPH")
	p.node(n.Variable)
	p.node(n.Initializer)
}

func (n *OptTypedGraphInitializer) printTo(p *printer) {
	p.procOptTyped(n.Typed, n.Type)
	p.node(n.Initializer)
}

// procOptTyped writes the type of an opt typed initializer, after its <typed>
// when one was written; it writes nothing when there is no type.
func (p *printer) procOptTyped(typed *Typed, typ Node) {
	if typed != nil {
		p.node(typed)
	}
	p.opt(typ)
}

func (n *GraphInitializer) printTo(p *printer) {
	p.kw("=")
	p.node(n.Expression)
}

func (n *BindingTableVariableDefinition) printTo(p *printer) {
	p.kwIf(n.Binding, "BINDING")
	p.kw("TABLE")
	p.node(n.Variable)
	p.node(n.Initializer)
}

func (n *OptTypedBindingTableInitializer) printTo(p *printer) {
	p.procOptTyped(n.Typed, n.Type)
	p.node(n.Initializer)
}

func (n *BindingTableInitializer) printTo(p *printer) {
	p.kw("=")
	p.node(n.Expression)
}

func (n *ValueVariableDefinition) printTo(p *printer) {
	p.kw("VALUE")
	p.node(n.Variable)
	p.node(n.Initializer)
}

func (n *OptTypedValueInitializer) printTo(p *printer) {
	p.procOptTyped(n.Typed, n.Type)
	p.node(n.Initializer)
}

func (n *ValueInitializer) printTo(p *printer) {
	p.kw("=")
	p.node(n.Expression)
}

func (n *StatementBlock) printTo(p *printer) {
	p.node(n.First)
	for _, next := range n.Next {
		p.node(next)
	}
}

func (n *NextStatement) printTo(p *printer) {
	p.kw("NEXT")
	if n.Yield != nil {
		p.node(n.Yield)
	}
	p.node(n.Statement)
}

func (n *CurrentGraph) printTo(p *printer) {
	if n.Property {
		p.kw("CURRENT_PROPERTY_GRAPH")
	} else {
		p.kw("CURRENT_GRAPH")
	}
}

// printTo writes VARIABLE and the primary, parenthesised when it is an
// operator expression or a postfix form, which a <value expression primary>
// cannot be unbracketed.
func (n *VariablePrimary) printTo(p *printer) {
	p.kw("VARIABLE")
	p.operand(n.Primary)
}

func (n *ParenthesizedObjectExpression) printTo(p *printer) { p.parens(n.Expression) }
