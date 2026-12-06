package ast

func (n *GQLProgram) printTo(p *printer) {
	p.opt(n.Activity)
	if n.SessionClose != nil {
		p.node(n.SessionClose)
	}
}

func (n *SessionActivity) printTo(p *printer) {
	for _, s := range n.Sets {
		p.node(s)
	}
	for _, r := range n.Resets {
		p.node(r)
	}
}

func (n *TransactionActivity) printTo(p *printer) {
	if n.Start != nil {
		p.node(n.Start)
	}
	if n.Procedure != nil {
		p.node(n.Procedure)
	}
	p.opt(n.End)
}

func (n *SessionSetCommand) printTo(p *printer) {
	p.kw("SESSION", "SET")
	p.node(n.Clause)
}

func (n *SessionSetSchemaClause) printTo(p *printer) {
	p.kw("SCHEMA")
	p.node(n.Schema)
}

func (n *SessionSetGraphClause) printTo(p *printer) {
	p.kwIf(n.Property, "PROPERTY")
	p.kw("GRAPH")
	p.node(n.Graph)
}

func (n *SessionSetTimeZoneClause) printTo(p *printer) {
	p.kw("TIME", "ZONE")
	p.node(n.Value)
}

func (n *SetTimeZoneValue) printTo(p *printer) { p.node(n.String) }

func (n *SessionSetGraphParameterClause) printTo(p *printer) {
	p.kwIf(n.Property, "PROPERTY")
	p.kw("GRAPH")
	p.node(n.Name)
	p.node(n.Initializer)
}

func (n *SessionSetBindingTableParameterClause) printTo(p *printer) {
	p.kwIf(n.Binding, "BINDING")
	p.kw("TABLE")
	p.node(n.Name)
	p.node(n.Initializer)
}

func (n *SessionSetValueParameterClause) printTo(p *printer) {
	p.kw("VALUE")
	p.node(n.Name)
	p.node(n.Initializer)
}

func (n *SessionSetParameterName) printTo(p *printer) {
	p.kwIf(n.IfNotExists, "IF", "NOT", "EXISTS")
	p.node(n.Parameter)
}

func (n *SessionParameterSpecification) printTo(p *printer) { p.node(n.Reference) }

func (n *SessionResetCommand) printTo(p *printer) {
	p.kw("SESSION", "RESET")
	if n.Arguments != nil {
		p.node(n.Arguments)
	}
}

// printTo writes the target with the optional keyword the tree records for
// it: ALL before PARAMETERS or CHARACTERISTICS, PROPERTY before GRAPH, and
// PARAMETER before a parameter.
func (n *SessionResetArguments) printTo(p *printer) {
	switch n.Target {
	case ResetParameters, ResetCharacteristics:
		p.kwIf(n.All, "ALL")
		p.kw(n.Target.String())
	case ResetGraph:
		p.kwIf(n.Property, "PROPERTY")
		p.kw("GRAPH")
	case ResetParameter:
		p.kwIf(n.Keyword, "PARAMETER")
		p.node(n.Parameter)
	default:
		p.kw(progResetWords[n.Target]...)
	}
}

// progResetWords spells the session reset targets that have no optional
// keyword of their own.
var progResetWords = map[SessionResetTarget][]string{
	ResetSchema:   {"SCHEMA"},
	ResetTimeZone: {"TIME", "ZONE"},
}

func (n *StartTransactionCommand) printTo(p *printer) {
	p.kw("START", "TRANSACTION")
	if n.Characteristics != nil {
		p.node(n.Characteristics)
	}
}

func (n *TransactionCharacteristics) printTo(p *printer) { list(p, ",", n.Modes) }

func (n *TransactionAccessMode) printTo(p *printer) { p.kw(progAccessModeWords[n.Mode]...) }

// progAccessModeWords spells each transaction access mode.
var progAccessModeWords = map[AccessMode][]string{
	ReadOnly:  {"READ", "ONLY"},
	ReadWrite: {"READ", "WRITE"},
}

func (*CommitCommand) printTo(p *printer) { p.kw("COMMIT") }

func (*RollbackCommand) printTo(p *printer) { p.kw("ROLLBACK") }

func (*SessionCloseCommand) printTo(p *printer) { p.kw("SESSION", "CLOSE") }
