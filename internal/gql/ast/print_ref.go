package ast

func (*RootSchemaReference) printTo(p *printer) { p.kw("/") }

func (n *AbsoluteDirectorySchemaReference) printTo(p *printer) {
	p.node(n.Directory)
	p.node(n.Schema)
}

func (n *RelativeDirectorySchemaReference) printTo(p *printer) {
	p.node(n.Directory)
	p.node(n.Schema)
}

func (n *PredefinedSchemaReference) printTo(p *printer) { p.kw(n.Schema.String()) }

func (n *AbsoluteDirectoryPath) printTo(p *printer) {
	p.kw("/")
	p.opt(n.Path)
}

// The tree does not record whether a single double period was followed by a
// solidus (../s and ..s read alike), so the closing solidus is written
// whenever it may be: after more than one double period, where it is
// required, and before a simple directory path.
func (n *RelativeDirectoryPath) printTo(p *printer) {
	p.kw("..")
	for range n.Parents - 1 {
		p.kw("/", "..")
	}
	p.kwIf(n.Parents > 1 || n.Path != nil, "/")
	p.opt(n.Path)
}

func (n *SimpleDirectoryPath) printTo(p *printer) {
	for _, d := range n.Directories {
		p.node(d)
		p.kw("/")
	}
}

func (n *SchemaObjectParentReference) printTo(p *printer) {
	p.node(n.Schema)
	p.kwIf(n.Solidus, "/")
	refObjectNames(p, n.Objects)
}

func (n *ObjectParentReference) printTo(p *printer) { refObjectNames(p, n.Objects) }

// refObjectNames writes the object names of a catalog object parent
// reference, each followed by a period.
func refObjectNames(p *printer, objects []*Identifier) {
	for _, o := range objects {
		p.node(o)
		p.kw(".")
	}
}

func (n *ReferenceParameterSpecification) printTo(p *printer) { p.node(n.Parameter) }

func (n *SubstitutedParameterReference) printTo(p *printer) { p.parameter("$$", n.Name) }

// An external object reference has no syntax in gqlc's reading (the parser
// never builds one), so it writes nothing.
func (*ExternalObjectReference) printTo(*printer) {}
