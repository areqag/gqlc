package ast

// patFullEdgeDelimiters spells the opening and closing delimiters of the full
// edge pattern of each direction, each one token.
var patFullEdgeDelimiters = map[EdgeDirection][2]string{
	EdgePointingLeft:      {"<-[", "]-"},
	EdgeUndirected:        {"~[", "]~"},
	EdgePointingRight:     {"-[", "]->"},
	EdgeLeftOrUndirected:  {"<~[", "]~"},
	EdgeUndirectedOrRight: {"~[", "]~>"},
	EdgeLeftOrRight:       {"<-[", "]->"},
	EdgeAnyDirection:      {"-[", "]-"},
}

// patAbbreviatedEdges spells the abbreviated edge pattern of each direction,
// one token.
var patAbbreviatedEdges = map[EdgeDirection]string{
	EdgePointingLeft:      "<-",
	EdgeUndirected:        "~",
	EdgePointingRight:     "->",
	EdgeLeftOrUndirected:  "<~",
	EdgeUndirectedOrRight: "~>",
	EdgeLeftOrRight:       "<->",
	EdgeAnyDirection:      "-",
}

func (n *GraphPattern) printTo(p *printer) {
	p.opt(n.MatchMode)
	p.node(n.Paths)
	p.opt(n.Keep)
	p.opt(n.Where)
}

func (n *RepeatableElementsMatchMode) printTo(p *printer) {
	p.kw("REPEATABLE")
	p.node(n.Elements)
}

func (n *DifferentEdgesMatchMode) printTo(p *printer) {
	p.kw("DIFFERENT")
	p.node(n.Edges)
}

func (n *ElementBindingsOrElements) printTo(p *printer) {
	switch {
	case n.Elements:
		p.kw("ELEMENTS")
	case n.Bindings:
		p.kw("ELEMENT", "BINDINGS")
	default:
		p.kw("ELEMENT")
	}
}

func (n *EdgeBindingsOrEdges) printTo(p *printer) {
	if n.Synonym == nil {
		p.kw(n.EdgesSynonym)
		return
	}
	p.node(n.Synonym)
	p.kwIf(n.Bindings, "BINDINGS")
}

func (n *PathPatternList) printTo(p *printer) { list(p, ",", n.Patterns) }

func (n *PathPattern) printTo(p *printer) {
	p.opt(n.Variable)
	p.opt(n.Prefix)
	p.node(n.Expression)
}

func (n *PathVariableDeclaration) printTo(p *printer) {
	p.node(n.Variable)
	p.kw("=")
}

func (n *KeepClause) printTo(p *printer) {
	p.kw("KEEP")
	p.node(n.Prefix)
}

func (n *GraphPatternWhereClause) printTo(p *printer) {
	p.kw("WHERE")
	p.node(n.Condition)
}

func (n *PathModePrefix) printTo(p *printer) {
	p.node(n.Mode)
	p.opt(n.PathOrPaths)
}

func (n *PathMode) printTo(p *printer) { p.kw(n.Mode.String()) }

func (n *PathOrPaths) printTo(p *printer) {
	if n.Paths {
		p.kw("PATHS")
	} else {
		p.kw("PATH")
	}
}

// patModeAndPaths writes the optional path mode and PATH or PATHS that end a
// path search.
func patModeAndPaths(p *printer, mode *PathMode, paths *PathOrPaths) {
	p.opt(mode)
	p.opt(paths)
}

func (n *AllPathSearch) printTo(p *printer) {
	p.kw("ALL")
	patModeAndPaths(p, n.Mode, n.PathOrPaths)
}

func (n *AnyPathSearch) printTo(p *printer) {
	p.kw("ANY")
	p.opt(n.NumberOfPaths)
	patModeAndPaths(p, n.Mode, n.PathOrPaths)
}

func (n *NumberOfPaths) printTo(p *printer) { p.node(n.Value) }

func (n *AllShortestPathSearch) printTo(p *printer) {
	p.kw("ALL", "SHORTEST")
	patModeAndPaths(p, n.Mode, n.PathOrPaths)
}

func (n *AnyShortestPathSearch) printTo(p *printer) {
	p.kw("ANY", "SHORTEST")
	patModeAndPaths(p, n.Mode, n.PathOrPaths)
}

func (n *CountedShortestPathSearch) printTo(p *printer) {
	p.kw("SHORTEST")
	p.node(n.NumberOfPaths)
	patModeAndPaths(p, n.Mode, n.PathOrPaths)
}

func (n *CountedShortestGroupSearch) printTo(p *printer) {
	p.kw("SHORTEST")
	p.opt(n.NumberOfGroups)
	patModeAndPaths(p, n.Mode, n.PathOrPaths)
	if n.Groups {
		p.kw("GROUPS")
	} else {
		p.kw("GROUP")
	}
}

func (n *NumberOfGroups) printTo(p *printer) { p.node(n.Value) }

// A path term of a union or a multiset alternation needs no parentheses: a
// term holds no union, and one nested in a term is a parenthesized path
// pattern expression, which writes its own.
func (n *PathMultisetAlternation) printTo(p *printer) { list(p, "|+|", n.Terms) }

func (n *PathPatternUnion) printTo(p *printer) { list(p, "|", n.Terms) }

func (n *PathTerm) printTo(p *printer) {
	for _, f := range n.Factors {
		p.node(f)
	}
}

func (n *PathFactor) printTo(p *printer) {
	p.node(n.Primary)
	p.opt(n.Quantifier)
	p.kwIf(n.Questioned, "?")
}

func (n *NodePattern) printTo(p *printer) {
	p.kw("(")
	p.node(n.Filler)
	p.kw(")")
}

func (n *ElementPatternFiller) printTo(p *printer) {
	p.opt(n.Variable)
	p.opt(n.Label)
	p.opt(n.Predicate)
}

func (n *ElementVariableDeclaration) printTo(p *printer) {
	p.kwIf(n.Temp, "TEMP")
	p.node(n.Variable)
}

func (n *IsLabelExpression) printTo(p *printer) {
	p.node(n.IsOrColon)
	p.node(n.Label)
}

func (n *ElementPatternWhereClause) printTo(p *printer) {
	p.kw("WHERE")
	p.node(n.Condition)
}

func (n *ElementPropertySpecification) printTo(p *printer) {
	p.kw("{")
	p.node(n.Pairs)
	p.kw("}")
}

func (n *PropertyKeyValuePairList) printTo(p *printer) { list(p, ",", n.Pairs) }

func (n *PropertyKeyValuePair) printTo(p *printer) {
	p.node(n.Name)
	p.kw(":")
	p.node(n.Value)
}

func (n *FullEdgePattern) printTo(p *printer) {
	d := patFullEdgeDelimiters[n.Direction]
	p.kw(d[0])
	p.node(n.Filler)
	p.kw(d[1])
}

func (n *AbbreviatedEdgePattern) printTo(p *printer) { p.kw(patAbbreviatedEdges[n.Direction]) }

func (n *ParenthesizedPathPatternExpression) printTo(p *printer) {
	p.kw("(")
	p.opt(n.Subpath)
	p.opt(n.Mode)
	p.node(n.Expression)
	p.opt(n.Where)
	p.kw(")")
}

func (n *SubpathVariableDeclaration) printTo(p *printer) {
	p.node(n.Variable)
	p.kw("=")
}

func (n *ParenthesizedPathPatternWhereClause) printTo(p *printer) {
	p.kw("WHERE")
	p.node(n.Condition)
}
