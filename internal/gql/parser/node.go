package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area NODE, bead gqlc-ie2fj.2.4: node type specification (ISO 18.2) and
// <node synonym>.
//
// # Non-reserved words
//
// NODE, VERTEX, TYPE, LABEL and LABELS are non-reserved, so each can also be a
// <node type name> or a <local node type alias>, and ISO's BNF is ambiguous
// where one stands next to a name: NODE TYPE {...} is TYPE the keyword and a
// filler, or TYPE the name and a filler. The parser settles every such case
// with a few tokens of lookahead, by one rule: a word is read as the
// keyword the grammar names there whenever the rest can still parse that way,
// and as a name only when it cannot. So:
//
//   - TYPE after a node synonym is the keyword when the token after it can
//     begin what follows TYPE (a name, a filler, or for a pattern a name and a
//     left paren), and otherwise the node type name: NODE TYPE AS t names a
//     node type TYPE.
//   - LABEL or LABELS opens a <label set phrase> only when an identifier follows
//     it, as one must (atNodeLabelSetPhrase).
//   - Where a name or alias may stand before a filler, a word that opens a label
//     set phrase is the name only when what follows it can begin a filler:
//     (LABEL x) is a filler, (LABEL LABEL x) an alias LABEL and a filler. (LABEL)
//     is an alias by the rule above, since LABEL followed by ) opens no label
//     set phrase.
//
// Area LABEL owns <label set phrase> and <property types specification>; this
// area only looks at their first tokens to decide which alternative it is in,
// and calls their parse functions for the rest.

// parseNodeSynonym parses a <node synonym>: NODE or VERTEX.
func (p *parser) parseNodeSynonym() (*ast.NodeSynonym, error) {
	t := p.tok()
	switch {
	case p.atKeyword("NODE"):
	case p.atKeyword("VERTEX"):
	default:
		return nil, p.unexpected("NODE", "VERTEX")
	}
	p.next()
	return &ast.NodeSynonym{Pos: t.pos, Vertex: isKeyword(t, "VERTEX")}, nil
}

// atNodeSynonym reports whether the token n places ahead is a <node synonym>.
func (p *parser) atNodeSynonym(n int) bool {
	return p.peekKeyword(n, "NODE") || p.peekKeyword(n, "VERTEX")
}

// parseNodeTypeSpecification parses a <node type specification>: a <node type
// pattern> or a <node type phrase>. A pattern opens with a left paren, or with
// a synonym, an optional TYPE, a name and a left paren; anything else after a
// synonym is a phrase.
func (p *parser) parseNodeTypeSpecification() (ast.NodeTypeSpecification, error) {
	switch {
	case p.atSymbol("("):
		return widen[ast.NodeTypeSpecification](p.parseNodeTypePattern())
	case p.atNodeSynonym(0):
		if p.nodePatternHeadAhead() {
			return widen[ast.NodeTypeSpecification](p.parseNodeTypePattern())
		}
		return widen[ast.NodeTypeSpecification](p.parseNodeTypePhrase())
	}
	return nil, p.unexpected(quoteSymbol("("), "NODE", "VERTEX")
}

// nodePatternHeadAhead reports whether the node synonym at the current token
// opens the head of a <node type pattern>: [TYPE] <node type name> (.
func (p *parser) nodePatternHeadAhead() bool {
	return p.nodePatternTypeAt(1) || p.nodeIdentifierAt(1) && p.peekSymbol(2, "(")
}

// nodePatternTypeAt reports whether the token n places ahead is the keyword
// TYPE of a <node type pattern>'s head: TYPE, a node type name and a left
// paren. Otherwise a TYPE there is the name.
func (p *parser) nodePatternTypeAt(n int) bool {
	return p.peekKeyword(n, "TYPE") && p.nodeIdentifierAt(n+1) && p.peekSymbol(n+2, "(")
}

// parseNodeTypePattern parses a <node type pattern>.
func (p *parser) parseNodeTypePattern() (*ast.NodeTypePattern, error) {
	n := &ast.NodeTypePattern{Pos: p.pos()}
	if p.atNodeSynonym(0) {
		if err := p.nodeTypePatternHead(n); err != nil {
			return nil, err
		}
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	if err := p.nodeTypePatternContent(n); err != nil {
		return nil, err
	}
	if !p.atSymbol(")") {
		switch {
		case n.Alias == nil && n.Filler == nil:
			return nil, p.unexpected(production("local node type alias"), production("node type filler"), quoteSymbol(")"))
		case n.Filler == nil:
			return nil, p.unexpected(production("node type filler"), quoteSymbol(")"))
		}
		return nil, p.unexpected(quoteSymbol(")"))
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return n, nil
}

// nodeTypePatternHead reads the head of a <node type pattern> into n: a node
// synonym, an optional TYPE and a node type name.
func (p *parser) nodeTypePatternHead(n *ast.NodeTypePattern) error {
	syn, err := p.parseNodeSynonym()
	if err != nil {
		return err
	}
	n.Synonym = syn
	if p.nodePatternTypeAt(0) {
		p.next()
		n.Type = true
	}
	n.Name, err = p.parseNodeTypeName()
	return err
}

// nodeTypePatternContent reads what a <node type pattern> holds between its
// parens into n: an optional local alias, then an optional filler.
func (p *parser) nodeTypePatternContent(n *ast.NodeTypePattern) error {
	var err error
	if p.nodeRegularIdentifierAt(0) && (!p.atNodeLabelSetPhrase(0) || p.atNodeTypeFiller(1)) {
		if n.Alias, err = p.parseLocalNodeTypeAlias(); err != nil {
			return err
		}
	}
	if p.atNodeTypeFiller(0) {
		n.Filler, err = p.parseNodeTypeFiller()
	}
	return err
}

// parseNodeTypePhrase parses a <node type phrase>.
func (p *parser) parseNodeTypePhrase() (*ast.NodeTypePhrase, error) {
	syn, err := p.parseNodeSynonym()
	if err != nil {
		return nil, err
	}
	n := &ast.NodeTypePhrase{Pos: syn.Pos, Synonym: syn}
	if p.atKeyword("TYPE") && (p.nodeIdentifierAt(1) || p.atNodeTypeFiller(1)) {
		p.next()
		n.Type = true
	}
	if n.Filler, err = p.parseNodeTypePhraseFiller(); err != nil {
		return nil, err
	}
	if p.acceptKeyword("AS") {
		if n.Alias, err = p.parseLocalNodeTypeAlias(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// parseNodeTypePhraseFiller parses a <node type phrase filler>: a node type
// name and an optional filler, or a filler alone.
func (p *parser) parseNodeTypePhraseFiller() (ast.NodeTypePhraseFiller, error) {
	if p.atIdentifier() && (!p.atNodeLabelSetPhrase(0) || p.atNodeTypeFiller(1)) {
		return widen[ast.NodeTypePhraseFiller](p.nodeTypePhraseFillerName())
	}
	if !p.atNodeTypeFiller(0) {
		return nil, p.unexpected(production("node type phrase filler"))
	}
	return widen[ast.NodeTypePhraseFiller](p.parseNodeTypeFiller())
}

// nodeTypePhraseFillerName parses the first alternative of <node type phrase
// filler>: a node type name and an optional filler.
func (p *parser) nodeTypePhraseFillerName() (*ast.NodeTypePhraseFillerName, error) {
	name, err := p.parseNodeTypeName()
	if err != nil {
		return nil, err
	}
	n := &ast.NodeTypePhraseFillerName{Pos: name.Pos, Name: name}
	if p.atNodeTypeFiller(0) {
		if n.Filler, err = p.parseNodeTypeFiller(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// parseNodeTypeFiller parses a <node type filler>: a key label set and
// optional implied content, or implied content alone. Which one is known only
// after a leading label set phrase, by whether an <implies> follows it.
func (p *parser) parseNodeTypeFiller() (ast.NodeTypeFiller, error) {
	start := p.pos()
	var labels ast.LabelSetPhrase
	switch {
	case p.atImplies():
	case p.atNodeLabelSetPhrase(0):
		var err error
		if labels, err = p.parseLabelSetPhrase(); err != nil {
			return nil, err
		}
		if !p.atImplies() {
			set := &ast.NodeTypeLabelSet{Pos: start, LabelSet: labels}
			return widen[ast.NodeTypeFiller](p.nodeTypeImpliedContentAfter(set))
		}
	case p.atSymbol("{"):
		return widen[ast.NodeTypeFiller](p.parseNodeTypeImpliedContent())
	default:
		return nil, p.unexpected(production("node type filler"))
	}
	key, err := p.nodeTypeKeyLabelSetAfter(start, labels)
	if err != nil {
		return nil, err
	}
	n := &ast.NodeTypeFillerKeyLabelSet{Pos: start, Key: key}
	if p.atNodeTypeImpliedContent(0) {
		if n.ImpliedContent, err = p.parseNodeTypeImpliedContent(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// atNodeTypeFiller reports whether the token n places ahead can begin a <node
// type filler>.
func (p *parser) atNodeTypeFiller(n int) bool {
	return p.peekSymbol(n, "=>") || p.peekKeyword(n, "IMPLIES") || p.atNodeTypeImpliedContent(n)
}

// atNodeTypeImpliedContent reports whether the token n places ahead can begin
// a <node type implied content>.
func (p *parser) atNodeTypeImpliedContent(n int) bool {
	return p.atNodeLabelSetPhrase(n) || p.peekSymbol(n, "{")
}

// atNodeLabelSetPhrase reports whether the token n places ahead begins a
// <label set phrase>: IS or a colon, or LABEL or LABELS followed by the
// identifier each needs.
func (p *parser) atNodeLabelSetPhrase(n int) bool {
	switch {
	case p.peekKeyword(n, "IS"), p.peekSymbol(n, ":"):
		return true
	case p.peekKeyword(n, "LABEL"), p.peekKeyword(n, "LABELS"):
		return p.nodeIdentifierAt(n + 1)
	}
	return false
}

// parseNodeTypeKeyLabelSet parses a <node type key label set>: an optional
// label set phrase and an <implies>.
func (p *parser) parseNodeTypeKeyLabelSet() (*ast.NodeTypeKeyLabelSet, error) {
	start := p.pos()
	var labels ast.LabelSetPhrase
	if !p.atImplies() {
		if !p.atNodeLabelSetPhrase(0) {
			return nil, p.unexpected(production("label set phrase"), quoteSymbol("=>"), "IMPLIES")
		}
		var err error
		if labels, err = p.parseLabelSetPhrase(); err != nil {
			return nil, err
		}
	}
	return p.nodeTypeKeyLabelSetAfter(start, labels)
}

// nodeTypeKeyLabelSetAfter finishes a <node type key label set> that began at
// start with the label set phrase labels, nil when there was none.
func (p *parser) nodeTypeKeyLabelSetAfter(start ast.Pos, labels ast.LabelSetPhrase) (*ast.NodeTypeKeyLabelSet, error) {
	implies, err := p.parseImplies()
	if err != nil {
		return nil, err
	}
	return &ast.NodeTypeKeyLabelSet{Pos: start, LabelSet: labels, Implies: implies}, nil
}

// parseNodeTypeImpliedContent parses a <node type implied content>: a node
// type label set, node type property types, or the first then the second.
func (p *parser) parseNodeTypeImpliedContent() (ast.NodeTypeImpliedContent, error) {
	switch {
	case p.atNodeLabelSetPhrase(0):
		set, err := p.parseNodeTypeLabelSet()
		if err != nil {
			return nil, err
		}
		return p.nodeTypeImpliedContentAfter(set)
	case p.atSymbol("{"):
		return p.nodeTypeImpliedContentAfter(nil)
	}
	return nil, p.unexpected(production("node type label set"), production("node type property types"))
}

// nodeTypeImpliedContentAfter finishes a <node type implied content> that
// began with the node type label set set, nil when there was none: it reads
// the property types that may follow, which must when set is nil.
func (p *parser) nodeTypeImpliedContentAfter(set *ast.NodeTypeLabelSet) (ast.NodeTypeImpliedContent, error) {
	if set == nil {
		return widen[ast.NodeTypeImpliedContent](p.parseNodeTypePropertyTypes())
	}
	if !p.atSymbol("{") {
		return set, nil
	}
	props, err := p.parseNodeTypePropertyTypes()
	if err != nil {
		return nil, err
	}
	return &ast.NodeTypeImpliedContentLabelSet{Pos: set.Pos, LabelSet: set, PropertyTypes: props}, nil
}

// parseNodeTypeLabelSet parses a <node type label set>, which is a <label set
// phrase>.
func (p *parser) parseNodeTypeLabelSet() (*ast.NodeTypeLabelSet, error) {
	start := p.pos()
	labels, err := p.parseLabelSetPhrase()
	if err != nil {
		return nil, err
	}
	return &ast.NodeTypeLabelSet{Pos: start, LabelSet: labels}, nil
}

// parseNodeTypePropertyTypes parses a <node type property types>, which is a
// <property types specification>.
func (p *parser) parseNodeTypePropertyTypes() (*ast.NodeTypePropertyTypes, error) {
	start := p.pos()
	props, err := p.parsePropertyTypesSpecification()
	if err != nil {
		return nil, err
	}
	return &ast.NodeTypePropertyTypes{Pos: start, PropertyTypes: props}, nil
}

// parseLocalNodeTypeAlias parses a <local node type alias>, which is a
// <regular identifier>.
func (p *parser) parseLocalNodeTypeAlias() (*ast.Identifier, error) {
	return p.regularAs("local node type alias")
}

// nodeIdentifierAt reports whether the token n places ahead is an <identifier>.
func (p *parser) nodeIdentifierAt(n int) bool {
	t := p.peek(n)
	return t.kind == tokDelimited || (t.kind == tokWord && !isReserved(t.text))
}

// nodeRegularIdentifierAt reports whether the token n places ahead is a <regular
// identifier>.
func (p *parser) nodeRegularIdentifierAt(n int) bool {
	t := p.peek(n)
	return t.kind == tokWord && !isReserved(t.text)
}
