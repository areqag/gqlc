package ast

// The printer's cases for area VCON.

func (n *PathValueType) printTo(p *printer) {
	p.kw("PATH")
	p.opt(n.NotNull)
}

// A postfix list type writes its element type first, as in INT LIST; the
// parser reads that element back as the value type before the name, and a
// nested postfix list (INT LIST LIST) as the left operand of the outer one.
func (n *ListValueType) printTo(p *printer) {
	if n.Postfix {
		p.node(n.ElementType)
		p.node(n.Name)
	} else {
		p.node(n.Name)
		if n.ElementType != nil {
			p.token("<")
			p.node(n.ElementType)
			p.token(">")
		}
	}
	if n.MaxLength != nil {
		p.token("[")
		p.node(n.MaxLength)
		p.token("]")
	}
	p.opt(n.NotNull)
}

func (n *ListValueTypeName) printTo(p *printer) {
	p.kwIf(n.Group, "GROUP")
	p.node(n.Synonym)
}

func (n *ListValueTypeNameSynonym) printTo(p *printer) { p.token(n.Keyword) }

func (n *RecordType) printTo(p *printer) {
	p.kwIf(n.Any, "ANY")
	p.kwIf(n.Record, "RECORD")
	p.opt(n.Fields)
	p.opt(n.NotNull)
}

func (n *FieldTypesSpecification) printTo(p *printer) {
	p.token("{")
	p.opt(n.List)
	p.token("}")
}

func (n *FieldTypeList) printTo(p *printer) { list(p, ",", n.Fields) }

func (n *FieldType) printTo(p *printer) {
	p.node(n.Name)
	p.opt(n.Typed)
	p.node(n.Type)
}

func (n *OpenDynamicUnionType) printTo(p *printer) {
	p.kw("ANY")
	p.kwIf(n.Value, "VALUE")
	p.opt(n.NotNull)
}

func (n *DynamicPropertyValueType) printTo(p *printer) {
	p.kwIf(n.Any, "ANY")
	p.kw("PROPERTY", "VALUE")
	p.opt(n.NotNull)
}

func (n *ClosedDynamicUnionType) printTo(p *printer) {
	if !n.Angled {
		p.node(n.Components)
		return
	}
	p.kw("ANY")
	p.kwIf(n.Value, "VALUE")
	p.token("<")
	p.node(n.Components)
	p.token(">")
}

func (n *ComponentTypeList) printTo(p *printer) { list(p, "|", n.Types) }

func (n *OpenGraphReferenceValueType) printTo(p *printer) {
	p.kwIf(n.Any, "ANY")
	p.kwIf(n.Property, "PROPERTY")
	p.kw("GRAPH")
	p.opt(n.NotNull)
}

func (n *ClosedGraphReferenceValueType) printTo(p *printer) {
	p.kwIf(n.Property, "PROPERTY")
	p.kw("GRAPH")
	p.node(n.Spec)
	p.opt(n.NotNull)
}

func (n *BindingTableReferenceValueType) printTo(p *printer) {
	p.node(n.Type)
	p.opt(n.NotNull)
}

func (n *BindingTableType) printTo(p *printer) {
	p.kwIf(n.Binding, "BINDING")
	p.kw("TABLE")
	p.node(n.Fields)
}

func (n *OpenNodeReferenceValueType) printTo(p *printer) {
	p.kwIf(n.Any, "ANY")
	p.node(n.Synonym)
	p.opt(n.NotNull)
}

func (n *ClosedNodeReferenceValueType) printTo(p *printer) {
	p.node(n.Spec)
	p.opt(n.NotNull)
}

func (n *OpenEdgeReferenceValueType) printTo(p *printer) {
	p.kwIf(n.Any, "ANY")
	p.node(n.Synonym)
	p.opt(n.NotNull)
}

func (n *ClosedEdgeReferenceValueType) printTo(p *printer) {
	p.node(n.Spec)
	p.opt(n.NotNull)
}
