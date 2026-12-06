package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area VCON, bead gqlc-ie2fj.2.8: the constructed value types (path, list and
// record), the dynamic union types, the reference value types and the binding
// table type, of ISO 18.8 and 18.9.
//
// # The two forms that open with a <value type>
//
// A postfix <list value type>, as in INT LIST, and a <closed dynamic union
// type> written without ANY, as in INT | STRING, both open with a <value
// type> of their own. Area VPRE's parseValueType reads a value type that does
// not, then continues it with the suffixes registered with it
// (registerValueTypeSuffix). The init function below registers this area's
// two: listValueTypeSuffix, opened where atListValueTypeName holds, and
// closedDynamicUnionSuffix, opened at a vertical bar.
//
// # Decisions
//
// ISO's BNF is ambiguous in four places here. Each is settled the way written
// below, and vcon_test.go pins each decision (bounds_test.go pins decision 5):
//
//  1. A list suffix binds tighter than a vertical bar: INT | STRING LIST is a
//     union of INT and a list of STRING. The bare union form cannot take a
//     list suffix at all, so a list of a union is written LIST<INT | STRING>.
//  2. A bare union is flat. INT | STRING | BOOL is one <closed dynamic union
//     type> with three components, not a union nested inside a union.
//  3. GROUP continues a value type only when LIST or ARRAY follows it, so INT
//     GROUP BY leaves GROUP BY to the caller.
//  4. After a [ ANY ] node or edge synonym, the reference is closed (a node or
//     edge type specification) when the next token can continue a node type
//     specification: TYPE, an identifier, a left parenthesis, LABEL, LABELS,
//     IS before an identifier, a colon, a left brace, or an <implies>.
//     Otherwise it is open. ANY never opens a closed one. Edges take the same
//     set although fewer of it can continue an edge: an <edge type phrase>
//     puts an <edge kind> before its synonym, which makes the reference closed
//     before the synonym is reached, and an <edge type pattern> puts TYPE or a
//     name after it. So after a bare EDGE or RELATIONSHIP, a colon, a brace,
//     a parenthesis, IS or an <implies> opens the closed form, which then
//     fails at that token for want of an <edge type name>; LABEL and LABELS
//     are not reserved, so there they are read as that name. Open would fail
//     at the same token, with a less telling message, so the set is not
//     narrowed for edges. A bare left parenthesis is read as area NEST
//     reads one in a graph type (parenthesizedElementType, nest.go): as a
//     node type pattern, which an arc after its right parenthesis turns into
//     an edge type pattern's first node type reference.
//
// Each component after a vertical bar is read as a whole <value type>. That
// value type continues with any further bars, so the components nest as they
// are read and are then flattened (decision 2). Each bar counts one level of
// nesting against MaxDepth, which keeps the recursion bounded. The cost is
// that a bare union of more than MaxDepth components fails with ErrTooDeep.
//
// One more decision is about MaxDepth rather than the BNF:
//
//  5. Each postfix list counts one level against MaxDepth, reported at its
//     list value type name, as each bar of a bare union does. INT LIST LIST
//     nests a list in a list without a bracket: the parser reads the run in a
//     loop, but the tree it builds is as deep as the run is long, and a
//     recursive walker of the tree (Dump, lowering) recurses that deep (bd
//     gqlc-ie2fj.5.3). The levels are held until the run ends, so a run that
//     opens d deep fails at its list past MaxDepth - d, and a list's max
//     length bracket opens one below the lists before it. They are not held
//     past the run: in LIST<INT LIST> LIST each run counts from where it
//     opens, so no single run or bracket passes MaxDepth but their sum can.
//     Runs inside nested angle brackets add up: k brackets deep, a run may be
//     MaxDepth - k long, so a list type nests at most about MaxDepth²/2 deep,
//     6109 lists on one path at the default (bounds_test.go). Carrying a
//     run's levels out through the brackets around it would make the bound
//     MaxDepth; it is quadratic instead, which bounds a walker's recursion
//     independently of the input's length. A left-associative operator chain
//     is not counted at all; options.go says why.

func init() {
	registerValueTypeSuffix(valueTypeSuffix{
		production: "list value type",
		at:         (*parser).atListValueTypeName,
		parse: func(p *parser, left ast.ValueType) (ast.ValueType, error) {
			return widen[ast.ValueType](p.listValueTypeSuffix(left))
		},
	})
	registerValueTypeSuffix(valueTypeSuffix{
		production: "closed dynamic union type",
		at:         (*parser).atClosedDynamicUnionSuffix,
		parse: func(p *parser, left ast.ValueType) (ast.ValueType, error) {
			return widen[ast.ValueType](p.closedDynamicUnionSuffix(left))
		},
	})
}

// angled reads a production between angle brackets: the < at the current
// token, then inner, then the >. The pair counts one level against MaxDepth.
func (p *parser) angled(inner func() error) error {
	if err := p.openBracket("<"); err != nil {
		return err
	}
	if err := inner(); err != nil {
		return err
	}
	return p.closeBracket(">")
}

// parseConstructedValueType parses a <constructed value type>. Area VPRE
// calls it. A postfix <list value type> opens with a value type, and is read
// as a suffix of one (listValueTypeSuffix).
func (p *parser) parseConstructedValueType() (ast.ConstructedValueType, error) {
	switch {
	case p.atKeyword("PATH"):
		return widen[ast.ConstructedValueType](p.parsePathValueType())
	case p.atListValueTypeName():
		return widen[ast.ConstructedValueType](p.parseListValueType())
	case p.atRecordType():
		return widen[ast.ConstructedValueType](p.parseRecordType())
	}
	return nil, p.unexpected(production("constructed value type"))
}

// parsePathValueType parses a <path value type>.
func (p *parser) parsePathValueType() (*ast.PathValueType, error) {
	t, err := p.expectKeyword("PATH")
	if err != nil {
		return nil, err
	}
	nn, err := p.optionalNotNull()
	if err != nil {
		return nil, err
	}
	return &ast.PathValueType{Pos: t.pos, NotNull: nn}, nil
}

// atListValueTypeName reports whether the current token opens a <list value
// type name>: LIST, ARRAY, or GROUP before either (decision 3).
func (p *parser) atListValueTypeName() bool {
	if p.atKeyword("GROUP") {
		return p.peekKeyword(1, "LIST") || p.peekKeyword(1, "ARRAY")
	}
	return p.atKeyword("LIST") || p.atKeyword("ARRAY")
}

// parseListValueType parses a <list value type>, in any of its three forms.
// When the current token is not a <list value type name>, it reads a value
// type, which must then end as a postfix list.
func (p *parser) parseListValueType() (*ast.ListValueType, error) {
	if !p.atListValueTypeName() {
		return p.postfixListValueType()
	}
	pos := p.pos()
	name, err := p.parseListValueTypeName()
	if err != nil {
		return nil, err
	}
	var elem ast.ValueType
	if p.atSymbol("<") {
		err := p.angled(func() error {
			var err error
			elem, err = p.parseValueType()
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	l, err := p.listValueTypeTail(&ast.ListValueType{Pos: pos, Name: name, ElementType: elem})
	if err != nil {
		return nil, err
	}
	// LIST LIST is a list of lists: the first LIST is the element type of a
	// postfix list.
	if p.atListValueTypeName() {
		return p.listValueTypeSuffix(l)
	}
	return l, nil
}

// postfixListValueType reads a <list value type> that opens with its element
// type: a value type, which must end as a postfix list.
func (p *parser) postfixListValueType() (*ast.ListValueType, error) {
	vt, err := p.parseValueType()
	if err != nil {
		return nil, err
	}
	if l, ok := vt.(*ast.ListValueType); ok && l.Postfix {
		return l, nil
	}
	return nil, p.unexpected(production("list value type name"))
}

// listValueTypeSuffix reads the run of postfix <list value type>s that
// follows left, an element type already read: each a list value type name and
// the rest, and each the element type of the next. It is called where
// atListValueTypeName holds, and area VPRE registers it as a suffix of <value
// type>. Each list of the run counts one level against MaxDepth, reported at
// its name and held until the run ends (decision 5).
func (p *parser) listValueTypeSuffix(left ast.ValueType) (*ast.ListValueType, error) {
	held := 0
	defer func() {
		for range held {
			p.ascend()
		}
	}()
	for {
		at := p.tok()
		name, err := p.parseListValueTypeName()
		if err != nil {
			return nil, err
		}
		l, err := p.listValueTypeTail(&ast.ListValueType{Pos: left.Position(), Name: name, ElementType: left, Postfix: true})
		if err != nil {
			return nil, err
		}
		// Counted after the tail, so the tail's max length bracket opens at
		// the depth the list does: the bracket is the list's own, not a level
		// below it.
		if err := p.descend(at); err != nil {
			return nil, err
		}
		held++
		if !p.atListValueTypeName() {
			return l, nil
		}
		left = l
	}
}

// listValueTypeTail reads what ends every form of <list value type>: the
// optional bracketed max length and the optional <not null>.
func (p *parser) listValueTypeTail(l *ast.ListValueType) (*ast.ListValueType, error) {
	if p.atSymbol("[") {
		if err := p.openBracket("["); err != nil {
			return nil, err
		}
		ml, err := p.parseMaxLength()
		if err != nil {
			return nil, err
		}
		if err := p.closeBracket("]"); err != nil {
			return nil, err
		}
		l.MaxLength = ml
	}
	nn, err := p.optionalNotNull()
	if err != nil {
		return nil, err
	}
	l.NotNull = nn
	return l, nil
}

// parseListValueTypeName parses a <list value type name>. Area AGGL calls it.
func (p *parser) parseListValueTypeName() (*ast.ListValueTypeName, error) {
	pos := p.pos()
	group := p.acceptKeyword("GROUP")
	syn, err := p.parseListValueTypeNameSynonym()
	if err != nil {
		return nil, err
	}
	return &ast.ListValueTypeName{Pos: pos, Group: group, Synonym: syn}, nil
}

// parseListValueTypeNameSynonym parses a <list value type name synonym>.
func (p *parser) parseListValueTypeNameSynonym() (*ast.ListValueTypeNameSynonym, error) {
	if !p.atKeyword("LIST") && !p.atKeyword("ARRAY") {
		return nil, p.unexpected("LIST", "ARRAY")
	}
	t := p.next()
	return &ast.ListValueTypeNameSynonym{Pos: t.pos, Keyword: asciiUpper(t.text)}, nil
}

// atRecordType reports whether the current token opens a <record type>:
// RECORD, ANY RECORD, or a left brace.
func (p *parser) atRecordType() bool {
	return p.atKeyword("RECORD") || p.atSymbol("{") || (p.atKeyword("ANY") && p.peekKeyword(1, "RECORD"))
}

// parseRecordType parses a <record type>. RECORD before a left brace is the
// closed form; RECORD before anything else is the open one.
func (p *parser) parseRecordType() (*ast.RecordType, error) {
	r := &ast.RecordType{Pos: p.pos()}
	switch {
	case p.acceptKeyword("ANY"):
		if _, err := p.expectKeyword("RECORD"); err != nil {
			return nil, err
		}
		r.Any, r.Record = true, true
	case p.acceptKeyword("RECORD"):
		r.Record = true
		if p.atSymbol("{") {
			fs, err := p.parseFieldTypesSpecification()
			if err != nil {
				return nil, err
			}
			r.Fields = fs
		}
	default:
		fs, err := p.parseFieldTypesSpecification()
		if err != nil {
			return nil, err
		}
		r.Fields = fs
	}
	nn, err := p.optionalNotNull()
	if err != nil {
		return nil, err
	}
	r.NotNull = nn
	return r, nil
}

// parseFieldTypesSpecification parses a <field types specification>.
func (p *parser) parseFieldTypesSpecification() (*ast.FieldTypesSpecification, error) {
	fs := &ast.FieldTypesSpecification{Pos: p.pos()}
	if err := p.openBracket("{"); err != nil {
		return nil, err
	}
	if !p.atSymbol("}") {
		var err error
		if fs.List, err = p.parseFieldTypeList(); err != nil {
			return nil, err
		}
		if !p.atSymbol("}") {
			return nil, p.unexpected(quoteSymbol(","), quoteSymbol("}"))
		}
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return fs, nil
}

// parseFieldTypeList parses a <field type list>.
func (p *parser) parseFieldTypeList() (*ast.FieldTypeList, error) {
	l := &ast.FieldTypeList{Pos: p.pos()}
	for {
		f, err := p.parseFieldType()
		if err != nil {
			return nil, err
		}
		l.Fields = append(l.Fields, f)
		if !p.acceptSymbol(",") {
			return l, nil
		}
	}
}

// parseFieldType parses a <field type>.
func (p *parser) parseFieldType() (*ast.FieldType, error) {
	name, err := p.parseFieldName()
	if err != nil {
		return nil, err
	}
	f := &ast.FieldType{Pos: name.Pos, Name: name}
	if p.atSymbol("::") || p.atKeyword("TYPED") {
		if f.Typed, err = p.parseTyped(); err != nil {
			return nil, err
		}
	}
	if f.Type, err = p.parseValueType(); err != nil {
		return nil, err
	}
	return f, nil
}

// parseDynamicUnionType parses a <dynamic union type>. Area VPRE calls it.
// [ ANY ] PROPERTY VALUE is a dynamic property value type. ANY [ VALUE ] is
// closed before a left angle bracket and open otherwise. Anything else is
// the bare form of a closed dynamic union type.
func (p *parser) parseDynamicUnionType() (ast.DynamicUnionType, error) {
	switch {
	case p.atKeyword("PROPERTY"), p.atKeyword("ANY") && p.peekKeyword(1, "PROPERTY"):
		return widen[ast.DynamicUnionType](p.parseDynamicPropertyValueType())
	case p.atKeyword("ANY") && (p.peekSymbol(1, "<") || p.peekKeyword(1, "VALUE") && p.peekSymbol(2, "<")):
		return widen[ast.DynamicUnionType](p.parseClosedDynamicUnionType())
	case p.atKeyword("ANY"):
		return widen[ast.DynamicUnionType](p.parseOpenDynamicUnionType())
	}
	return widen[ast.DynamicUnionType](p.parseClosedDynamicUnionType())
}

// parseOpenDynamicUnionType parses an <open dynamic union type>.
func (p *parser) parseOpenDynamicUnionType() (*ast.OpenDynamicUnionType, error) {
	t, err := p.expectKeyword("ANY")
	if err != nil {
		return nil, err
	}
	u := &ast.OpenDynamicUnionType{Pos: t.pos, Value: p.acceptKeyword("VALUE")}
	if u.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return u, nil
}

// parseDynamicPropertyValueType parses a <dynamic property value type>.
func (p *parser) parseDynamicPropertyValueType() (*ast.DynamicPropertyValueType, error) {
	d := &ast.DynamicPropertyValueType{Pos: p.pos(), Any: p.acceptKeyword("ANY")}
	if _, err := p.expectKeywords("PROPERTY", "VALUE"); err != nil {
		return nil, err
	}
	nn, err := p.optionalNotNull()
	if err != nil {
		return nil, err
	}
	d.NotNull = nn
	return d, nil
}

// parseClosedDynamicUnionType parses a <closed dynamic union type>, angled
// after ANY [ VALUE ] or bare.
func (p *parser) parseClosedDynamicUnionType() (*ast.ClosedDynamicUnionType, error) {
	pos := p.pos()
	if !p.acceptKeyword("ANY") {
		l, err := p.parseComponentTypeList()
		if err != nil {
			return nil, err
		}
		return &ast.ClosedDynamicUnionType{Pos: pos, Components: l}, nil
	}
	u := &ast.ClosedDynamicUnionType{Pos: pos, Angled: true, Value: p.acceptKeyword("VALUE")}
	err := p.angled(func() error {
		var err error
		u.Components, err = p.parseComponentTypeList()
		return err
	})
	if err != nil {
		return nil, err
	}
	return u, nil
}

// parseComponentTypeList parses a <component type list>. The first component
// reads every bar after it (decision 2), so the loop here only flattens what
// that read.
func (p *parser) parseComponentTypeList() (*ast.ComponentTypeList, error) {
	l := &ast.ComponentTypeList{Pos: p.pos()}
	for {
		c, err := p.parseComponentType()
		if err != nil {
			return nil, err
		}
		l.Types = appendComponent(l.Types, c)
		if !p.acceptSymbol("|") {
			return l, nil
		}
	}
}

// appendComponent appends c to types, or the components of c when c is a
// bare union, which a bar after it read.
func appendComponent(types []ast.ValueType, c ast.ValueType) []ast.ValueType {
	if u, ok := c.(*ast.ClosedDynamicUnionType); ok && !u.Angled {
		return append(types, u.Components.Types...)
	}
	return append(types, c)
}

// parseComponentType parses a <component type>, which is a <value type>.
func (p *parser) parseComponentType() (ast.ValueType, error) {
	return p.parseValueType()
}

// atClosedDynamicUnionSuffix reports whether the current token continues a
// value type as a bare <closed dynamic union type>: a vertical bar.
func (p *parser) atClosedDynamicUnionSuffix() bool { return p.atSymbol("|") }

// closedDynamicUnionSuffix reads a bare <closed dynamic union type> whose
// first component, left, has been read: the bar and the components after it.
// Area VPRE registers it as a suffix of <value type>. Each bar counts one
// level against MaxDepth, because the components after it are read by
// recursion.
func (p *parser) closedDynamicUnionSuffix(left ast.ValueType) (*ast.ClosedDynamicUnionType, error) {
	bar, err := p.expectSymbol("|")
	if err != nil {
		return nil, err
	}
	if err := p.descend(bar); err != nil {
		return nil, err
	}
	rest, err := p.parseComponentTypeList()
	p.ascend()
	if err != nil {
		return nil, err
	}
	types := append(appendComponent(nil, left), rest.Types...)
	pos := left.Position()
	return &ast.ClosedDynamicUnionType{Pos: pos, Components: &ast.ComponentTypeList{Pos: pos, Types: types}}, nil
}

// The alternatives of <reference value type>, as referenceKind chooses them.
const (
	refNone = iota
	refGraph
	refBindingTable
	refNode
	refEdge
	refParenthesized
)

// parseReferenceValueType parses a <reference value type>. Area VPRE calls
// it.
func (p *parser) parseReferenceValueType() (ast.ReferenceValueType, error) {
	kind, at := p.referenceKind()
	switch kind {
	case refGraph:
		return widen[ast.ReferenceValueType](p.parseGraphReferenceValueType())
	case refBindingTable:
		return widen[ast.ReferenceValueType](p.parseBindingTableReferenceValueType())
	case refNode:
		return widen[ast.ReferenceValueType](p.parseNodeReferenceValueType())
	case refEdge:
		return widen[ast.ReferenceValueType](p.parseEdgeReferenceValueType())
	case refParenthesized:
		return widen[ast.ReferenceValueType](p.parenthesizedReferenceValueType())
	}
	return nil, p.unexpectedAhead(at, production("reference value type"))
}

// referenceKind says which alternative of <reference value type> the current
// token opens, from the token after ANY if ANY comes first, or refNone and
// the token, counted ahead, that opens none.
func (p *parser) referenceKind() (kind, at int) {
	if p.atKeyword("ANY") {
		at = 1
	}
	t := p.peek(at)
	switch {
	case isKeyword(t, "GRAPH"), isKeyword(t, "PROPERTY"):
		return refGraph, at
	case isNodeSynonym(t):
		return refNode, at
	case isEdgeSynonym(t):
		return refEdge, at
	case at == 1:
		return refNone, at
	case isKeyword(t, "BINDING"), isKeyword(t, "TABLE"):
		return refBindingTable, at
	case isKeyword(t, "DIRECTED"), isKeyword(t, "UNDIRECTED"):
		return refEdge, at
	case isSymbol(t, "("):
		return refParenthesized, at
	}
	return refNone, at
}

func isNodeSynonym(t token) bool { return isKeyword(t, "NODE") || isKeyword(t, "VERTEX") }
func isEdgeSynonym(t token) bool { return isKeyword(t, "EDGE") || isKeyword(t, "RELATIONSHIP") }

// parenthesizedReferenceValueType parses a <closed node reference value type>
// or a <closed edge reference value type> that opens with a bare left
// parenthesis, which area NEST's parenthesizedElementType reads as a node type
// pattern or an edge type pattern (decision 4).
func (p *parser) parenthesizedReferenceValueType() (ast.ReferenceValueType, error) {
	pos := p.pos()
	spec, err := p.parenthesizedElementType()
	if err != nil {
		return nil, err
	}
	nn, err := p.optionalNotNull()
	if err != nil {
		return nil, err
	}
	if edge, ok := spec.(*ast.EdgeTypePattern); ok {
		return &ast.ClosedEdgeReferenceValueType{Pos: pos, Spec: edge, NotNull: nn}, nil
	}
	node, err := widen[ast.NodeTypeSpecification](spec, nil)
	if err != nil {
		return nil, err
	}
	return &ast.ClosedNodeReferenceValueType{Pos: pos, Spec: node, NotNull: nn}, nil
}

// atClosedAfterSynonym reports whether the token after a node or edge
// synonym, n places ahead, continues a node or edge type specification
// (decision 4).
func (p *parser) atClosedAfterSynonym(n int) bool {
	t := p.peek(n)
	switch {
	case t.kind == tokDelimited, t.kind == tokWord && !isReserved(t.text):
		// TYPE is non-reserved, so this case takes it.
		return true
	case isSymbol(t, "("), isSymbol(t, ":"), isSymbol(t, "{"), isSymbol(t, "=>"):
		return true
	case isKeyword(t, "LABEL"), isKeyword(t, "LABELS"), isKeyword(t, "IMPLIES"):
		return true
	case isKeyword(t, "IS"):
		a := p.peek(n + 1)
		return a.kind == tokDelimited || a.kind == tokWord && !isReserved(a.text)
	}
	return false
}

// parseGraphReferenceValueType parses a <graph reference value type>. Area
// PROC calls it. It is closed when GRAPH is followed by a left brace and no
// ANY came before it.
func (p *parser) parseGraphReferenceValueType() (ast.GraphReferenceValueType, error) {
	if !p.atKeyword("ANY") {
		i := 0
		if p.atKeyword("PROPERTY") {
			i = 1
		}
		if p.peekKeyword(i, "GRAPH") && p.peekSymbol(i+1, "{") {
			return widen[ast.GraphReferenceValueType](p.parseClosedGraphReferenceValueType())
		}
	}
	return widen[ast.GraphReferenceValueType](p.parseOpenGraphReferenceValueType())
}

// parseClosedGraphReferenceValueType parses a <closed graph reference value
// type>.
func (p *parser) parseClosedGraphReferenceValueType() (*ast.ClosedGraphReferenceValueType, error) {
	g := &ast.ClosedGraphReferenceValueType{Pos: p.pos(), Property: p.acceptKeyword("PROPERTY")}
	if _, err := p.expectKeyword("GRAPH"); err != nil {
		return nil, err
	}
	var err error
	if g.Spec, err = p.parseNestedGraphTypeSpecification(); err != nil {
		return nil, err
	}
	if g.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return g, nil
}

// parseOpenGraphReferenceValueType parses an <open graph reference value
// type>.
func (p *parser) parseOpenGraphReferenceValueType() (*ast.OpenGraphReferenceValueType, error) {
	g := &ast.OpenGraphReferenceValueType{Pos: p.pos(), Any: p.acceptKeyword("ANY"), Property: p.acceptKeyword("PROPERTY")}
	if !p.atKeyword("GRAPH") {
		// Each optional word not yet read may stand where GRAPH is expected.
		var expected []string
		if !g.Any && !g.Property {
			expected = append(expected, "ANY")
		}
		if !g.Property {
			expected = append(expected, "PROPERTY")
		}
		return nil, p.unexpected(append(expected, "GRAPH")...)
	}
	if _, err := p.expectKeyword("GRAPH"); err != nil {
		return nil, err
	}
	var err error
	if g.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return g, nil
}

// parseBindingTableReferenceValueType parses a <binding table reference value
// type>. Area PROC calls it.
func (p *parser) parseBindingTableReferenceValueType() (*ast.BindingTableReferenceValueType, error) {
	bt, err := p.parseBindingTableType()
	if err != nil {
		return nil, err
	}
	nn, err := p.optionalNotNull()
	if err != nil {
		return nil, err
	}
	return &ast.BindingTableReferenceValueType{Pos: bt.Pos, Type: bt, NotNull: nn}, nil
}

// parseBindingTableType parses a <binding table type>.
func (p *parser) parseBindingTableType() (*ast.BindingTableType, error) {
	bt := &ast.BindingTableType{Pos: p.pos(), Binding: p.acceptKeyword("BINDING")}
	if _, err := p.expectKeyword("TABLE"); err != nil {
		return nil, err
	}
	var err error
	if bt.Fields, err = p.parseFieldTypesSpecification(); err != nil {
		return nil, err
	}
	return bt, nil
}

// parseNodeReferenceValueType parses a <node reference value type>: open
// after ANY, or after a node synonym that nothing continues (decision 4);
// closed otherwise.
func (p *parser) parseNodeReferenceValueType() (ast.NodeReferenceValueType, error) {
	if p.atKeyword("ANY") || isNodeSynonym(p.tok()) && !p.atClosedAfterSynonym(1) {
		return widen[ast.NodeReferenceValueType](p.parseOpenNodeReferenceValueType())
	}
	return widen[ast.NodeReferenceValueType](p.parseClosedNodeReferenceValueType())
}

// parseClosedNodeReferenceValueType parses a <closed node reference value
// type>.
func (p *parser) parseClosedNodeReferenceValueType() (*ast.ClosedNodeReferenceValueType, error) {
	pos := p.pos()
	spec, err := p.parseNodeTypeSpecification()
	if err != nil {
		return nil, err
	}
	nn, err := p.optionalNotNull()
	if err != nil {
		return nil, err
	}
	return &ast.ClosedNodeReferenceValueType{Pos: pos, Spec: spec, NotNull: nn}, nil
}

// parseOpenNodeReferenceValueType parses an <open node reference value type>.
func (p *parser) parseOpenNodeReferenceValueType() (*ast.OpenNodeReferenceValueType, error) {
	n := &ast.OpenNodeReferenceValueType{Pos: p.pos(), Any: p.acceptKeyword("ANY")}
	var err error
	if n.Synonym, err = p.parseNodeSynonym(); err != nil {
		return nil, err
	}
	if n.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseEdgeReferenceValueType parses an <edge reference value type>: open
// after ANY, or after an edge synonym that nothing continues (decision 4);
// closed otherwise.
func (p *parser) parseEdgeReferenceValueType() (ast.EdgeReferenceValueType, error) {
	if p.atKeyword("ANY") || isEdgeSynonym(p.tok()) && !p.atClosedAfterSynonym(1) {
		return widen[ast.EdgeReferenceValueType](p.parseOpenEdgeReferenceValueType())
	}
	return widen[ast.EdgeReferenceValueType](p.parseClosedEdgeReferenceValueType())
}

// parseClosedEdgeReferenceValueType parses a <closed edge reference value
// type>.
func (p *parser) parseClosedEdgeReferenceValueType() (*ast.ClosedEdgeReferenceValueType, error) {
	pos := p.pos()
	spec, err := p.parseEdgeTypeSpecification()
	if err != nil {
		return nil, err
	}
	nn, err := p.optionalNotNull()
	if err != nil {
		return nil, err
	}
	return &ast.ClosedEdgeReferenceValueType{Pos: pos, Spec: spec, NotNull: nn}, nil
}

// parseOpenEdgeReferenceValueType parses an <open edge reference value type>.
func (p *parser) parseOpenEdgeReferenceValueType() (*ast.OpenEdgeReferenceValueType, error) {
	e := &ast.OpenEdgeReferenceValueType{Pos: p.pos(), Any: p.acceptKeyword("ANY")}
	var err error
	if e.Synonym, err = p.parseEdgeSynonym(); err != nil {
		return nil, err
	}
	if e.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return e, nil
}
