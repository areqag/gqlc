package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area DML, bead gqlc-ie2fj.6.4: the linear data-modifying statements, the
// INSERT, SET, REMOVE and DELETE statements, and the insert graph pattern.
//
// Where ISO's alternatives open alike and part only after a production another
// area reads, such as a <use graph clause> or a <binding variable reference>,
// the choice reads that production once and hands it to a function named
// after the alternative with After, which reads the rest. The parse function of
// each alternative reads the shared part itself and calls the same function, so
// every parse function still consumes exactly its production.

// dataModifyingKeywords are the keywords a <primitive data-modifying statement>
// opens with.
var dataModifyingKeywords = []string{"INSERT", "SET", "REMOVE", "DELETE", "DETACH", "NODETACH"}

// simpleQueryKeywords are the keywords a <simple query statement> opens with,
// other than the CALL of a <call query statement>, which this area reads as a
// <call data-modifying procedure statement> (atCall).
var simpleQueryKeywords = []string{"MATCH", "OPTIONAL", "LET", "FOR", "FILTER", "ORDER", "OFFSET", "SKIP", "LIMIT"}

// atCall reports whether the current token opens a <call procedure statement>:
// CALL, or OPTIONAL CALL.
//
// Inside a linear data-modifying statement, a <simple data-accessing statement>
// that is a <call procedure statement> may be either a <call query statement>
// or a <call data-modifying procedure statement>: both are a <call procedure
// statement>, and ISO tells them apart by what the procedure does, which is
// not syntax. The parser takes it as a <call data-modifying procedure
// statement>, and says so in the tree (ast.CallDataModifyingProcedureStatement),
// so that a reader of the tree that knows the procedure can decide otherwise.
func (p *parser) atCall() bool {
	return p.atKeyword("CALL") || p.atKeyword("OPTIONAL") && p.peekKeyword(1, "CALL")
}

// atPrimitiveDataModifying reports whether the current token opens a
// <primitive data-modifying statement>.
func (p *parser) atPrimitiveDataModifying() bool { return p.atAnyKeyword(dataModifyingKeywords) }

// atSimpleQuery reports whether the current token opens a <simple query
// statement> that is not a <call procedure statement>.
func (p *parser) atSimpleQuery() bool { return !p.atCall() && p.atAnyKeyword(simpleQueryKeywords) }

// atSimpleDataAccessing reports whether the current token opens a <simple
// data-accessing statement>.
func (p *parser) atSimpleDataAccessing() bool {
	return p.atCall() || p.atPrimitiveDataModifying() || p.atSimpleQuery()
}

// atAnyKeyword reports whether the current token is one of kws.
func (p *parser) atAnyKeyword(kws []string) bool {
	for _, kw := range kws {
		if p.atKeyword(kw) {
			return true
		}
	}
	return false
}

// parseLinearDataModifyingStatement parses a <linear data-modifying
// statement>: a focused one when it opens with USE, else an ambient one.
func (p *parser) parseLinearDataModifyingStatement() (ast.LinearDataModifyingStatement, error) {
	if p.atKeyword("USE") {
		return widen[ast.LinearDataModifyingStatement](p.parseFocusedLinearDataModifyingStatement())
	}
	return widen[ast.LinearDataModifyingStatement](p.parseAmbientLinearDataModifyingStatement())
}

// parseFocusedLinearDataModifyingStatement parses a <focused linear
// data-modifying statement>: a <use graph clause>, then a braced procedure or
// the statements of a body.
func (p *parser) parseFocusedLinearDataModifyingStatement() (ast.FocusedLinearDataModifyingStatement, error) {
	pos := p.pos()
	use, err := p.parseUseGraphClause()
	if err != nil {
		return nil, err
	}
	if p.atSymbol("{") {
		return widen[ast.FocusedLinearDataModifyingStatement](p.focusedNestedAfter(pos, use))
	}
	return widen[ast.FocusedLinearDataModifyingStatement](p.focusedBodyAfter(pos, use))
}

// parseFocusedLinearDataModifyingStatementBody parses a <focused linear
// data-modifying statement body>.
func (p *parser) parseFocusedLinearDataModifyingStatementBody() (*ast.FocusedLinearDataModifyingStatementBody, error) {
	pos := p.pos()
	use, err := p.parseUseGraphClause()
	if err != nil {
		return nil, err
	}
	return p.focusedBodyAfter(pos, use)
}

// focusedBodyAfter reads the rest of a <focused linear data-modifying statement
// body> that opened at pos with use.
func (p *parser) focusedBodyAfter(pos ast.Pos, use *ast.UseGraphClause) (*ast.FocusedLinearDataModifyingStatementBody, error) {
	stmts, err := p.parseSimpleLinearDataAccessingStatement()
	if err != nil {
		return nil, err
	}
	return p.focusedBodyAfterStatements(pos, use, stmts)
}

// focusedBodyAfterStatements finishes a <focused linear data-modifying
// statement body> at pos whose <use graph clause> and <simple linear
// data-accessing statement> have been read. Area PROC calls it (bd
// gqlc-ie2fj.6.18).
func (p *parser) focusedBodyAfterStatements(pos ast.Pos, use *ast.UseGraphClause, stmts *ast.SimpleLinearDataAccessingStatement) (*ast.FocusedLinearDataModifyingStatementBody, error) {
	result, err := p.primitiveResultIfAny()
	if err != nil {
		return nil, err
	}
	return &ast.FocusedLinearDataModifyingStatementBody{Pos: pos, UseGraph: use, Statements: stmts, Result: result}, nil
}

// parseFocusedNestedDataModifyingProcedureSpecification parses a <focused
// nested data-modifying procedure specification>.
func (p *parser) parseFocusedNestedDataModifyingProcedureSpecification() (*ast.FocusedNestedDataModifyingProcedureSpecification, error) {
	pos := p.pos()
	use, err := p.parseUseGraphClause()
	if err != nil {
		return nil, err
	}
	return p.focusedNestedAfter(pos, use)
}

// focusedNestedAfter reads the rest of a <focused nested data-modifying
// procedure specification> that opened at pos with use.
func (p *parser) focusedNestedAfter(pos ast.Pos, use *ast.UseGraphClause) (*ast.FocusedNestedDataModifyingProcedureSpecification, error) {
	proc, err := p.parseNestedDataModifyingProcedureSpecification()
	if err != nil {
		return nil, err
	}
	return &ast.FocusedNestedDataModifyingProcedureSpecification{Pos: pos, UseGraph: use, Procedure: proc}, nil
}

// parseAmbientLinearDataModifyingStatement parses an <ambient linear
// data-modifying statement>: a braced procedure, or a body.
func (p *parser) parseAmbientLinearDataModifyingStatement() (ast.AmbientLinearDataModifyingStatement, error) {
	if p.atSymbol("{") {
		return widen[ast.AmbientLinearDataModifyingStatement](p.parseNestedDataModifyingProcedureSpecification())
	}
	return widen[ast.AmbientLinearDataModifyingStatement](p.parseAmbientLinearDataModifyingStatementBody())
}

// parseAmbientLinearDataModifyingStatementBody parses an <ambient linear
// data-modifying statement body>.
func (p *parser) parseAmbientLinearDataModifyingStatementBody() (*ast.AmbientLinearDataModifyingStatementBody, error) {
	pos := p.pos()
	stmts, result, err := p.statementsAndResult()
	if err != nil {
		return nil, err
	}
	return &ast.AmbientLinearDataModifyingStatementBody{Pos: pos, Statements: stmts, Result: result}, nil
}

// statementsAndResult reads what both bodies end with: a <simple linear
// data-accessing statement>, and a <primitive result statement> when RETURN or
// FINISH follows it.
func (p *parser) statementsAndResult() (*ast.SimpleLinearDataAccessingStatement, ast.PrimitiveResultStatement, error) {
	stmts, err := p.parseSimpleLinearDataAccessingStatement()
	if err != nil {
		return nil, nil, err
	}
	result, err := p.primitiveResultIfAny()
	if err != nil {
		return nil, nil, err
	}
	return stmts, result, nil
}

// primitiveResultIfAny reads a <primitive result statement> when RETURN or
// FINISH opens one, and returns nil otherwise.
func (p *parser) primitiveResultIfAny() (ast.PrimitiveResultStatement, error) {
	if !p.atKeyword("RETURN") && !p.atKeyword("FINISH") {
		return nil, nil
	}
	return p.parsePrimitiveResultStatement()
}

// ambientLinearDataModifyingBodyAfter finishes an <ambient linear
// data-modifying statement body> whose <simple linear data-accessing
// statement> has been read. Area PROC calls it (bd gqlc-ie2fj.6.18).
func (p *parser) ambientLinearDataModifyingBodyAfter(stmts *ast.SimpleLinearDataAccessingStatement) (*ast.AmbientLinearDataModifyingStatementBody, error) {
	result, err := p.primitiveResultIfAny()
	if err != nil {
		return nil, err
	}
	return &ast.AmbientLinearDataModifyingStatementBody{Pos: stmts.Pos, Statements: stmts, Result: result}, nil
}

// parseSimpleLinearDataAccessingStatement parses a <simple linear
// data-accessing statement>: simple data-accessing statements, as many as
// follow one another.
func (p *parser) parseSimpleLinearDataAccessingStatement() (*ast.SimpleLinearDataAccessingStatement, error) {
	stmts := &ast.SimpleLinearDataAccessingStatement{Pos: p.pos()}
	for {
		stmt, err := p.parseSimpleDataAccessingStatement()
		if err != nil {
			return nil, err
		}
		stmts.Statements = append(stmts.Statements, stmt)
		if !p.atSimpleDataAccessing() {
			return stmts, nil
		}
	}
}

// parseSimpleDataAccessingStatement parses a <simple data-accessing
// statement>: a data-modifying statement, including every CALL (atCall), or a
// <simple query statement>, which is area QLIN's.
func (p *parser) parseSimpleDataAccessingStatement() (ast.SimpleDataAccessingStatement, error) {
	switch {
	case p.atCall() || p.atPrimitiveDataModifying():
		return widen[ast.SimpleDataAccessingStatement](p.parseSimpleDataModifyingStatement())
	case p.atSimpleQuery():
		return widen[ast.SimpleDataAccessingStatement](p.parseSimpleQueryStatement())
	}
	return nil, p.unexpected(production("simple data-accessing statement"))
}

// parseSimpleDataModifyingStatement parses a <simple data-modifying
// statement>.
func (p *parser) parseSimpleDataModifyingStatement() (ast.SimpleDataModifyingStatement, error) {
	switch {
	case p.atCall():
		return widen[ast.SimpleDataModifyingStatement](p.parseCallDataModifyingProcedureStatement())
	case p.atPrimitiveDataModifying():
		return widen[ast.SimpleDataModifyingStatement](p.parsePrimitiveDataModifyingStatement())
	}
	return nil, p.unexpected(production("simple data-modifying statement"))
}

// parsePrimitiveDataModifyingStatement parses a <primitive data-modifying
// statement>, chosen by its first keyword.
func (p *parser) parsePrimitiveDataModifyingStatement() (ast.PrimitiveDataModifyingStatement, error) {
	switch {
	case p.atKeyword("INSERT"):
		return widen[ast.PrimitiveDataModifyingStatement](p.parseInsertStatement())
	case p.atKeyword("SET"):
		return widen[ast.PrimitiveDataModifyingStatement](p.parseSetStatement())
	case p.atKeyword("REMOVE"):
		return widen[ast.PrimitiveDataModifyingStatement](p.parseRemoveStatement())
	case p.atKeyword("DELETE"), p.atKeyword("DETACH"), p.atKeyword("NODETACH"):
		return widen[ast.PrimitiveDataModifyingStatement](p.parseDeleteStatement())
	}
	return nil, p.unexpected(dataModifyingKeywords...)
}

// parseCallDataModifyingProcedureStatement parses a <call data-modifying
// procedure statement>, which is a <call procedure statement>.
func (p *parser) parseCallDataModifyingProcedureStatement() (*ast.CallDataModifyingProcedureStatement, error) {
	pos := p.pos()
	call, err := p.parseCallProcedureStatement()
	if err != nil {
		return nil, err
	}
	return &ast.CallDataModifyingProcedureStatement{Pos: pos, Call: call}, nil
}

// parseInsertStatement parses an <insert statement>.
func (p *parser) parseInsertStatement() (*ast.InsertStatement, error) {
	t, err := p.expectKeyword("INSERT")
	if err != nil {
		return nil, err
	}
	pattern, err := p.parseInsertGraphPattern()
	if err != nil {
		return nil, err
	}
	return &ast.InsertStatement{Pos: t.pos, Pattern: pattern}, nil
}

// parseInsertGraphPattern parses an <insert graph pattern>, which is an
// <insert path pattern list>.
func (p *parser) parseInsertGraphPattern() (*ast.InsertGraphPattern, error) {
	return p.parseInsertPathPatternList()
}

// parseInsertPathPatternList parses an <insert path pattern list>: insert path
// patterns separated by commas.
func (p *parser) parseInsertPathPatternList() (*ast.InsertGraphPattern, error) {
	list := &ast.InsertGraphPattern{Pos: p.pos()}
	for {
		path, err := p.parseInsertPathPattern()
		if err != nil {
			return nil, err
		}
		list.Paths = append(list.Paths, path)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseInsertPathPattern parses an <insert path pattern>: an insert node
// pattern, then an edge and a node as often as an edge follows.
func (p *parser) parseInsertPathPattern() (*ast.InsertPathPattern, error) {
	path := &ast.InsertPathPattern{Pos: p.pos()}
	for {
		node, err := p.parseInsertNodePattern()
		if err != nil {
			return nil, err
		}
		path.Nodes = append(path.Nodes, node)
		if !p.atInsertEdge() {
			return path, nil
		}
		edge, err := p.parseInsertEdgePattern()
		if err != nil {
			return nil, err
		}
		path.Edges = append(path.Edges, edge)
	}
}

// parseInsertNodePattern parses an <insert node pattern>.
func (p *parser) parseInsertNodePattern() (*ast.InsertNodePattern, error) {
	pos := p.pos()
	filler, err := p.bracketedFiller("(", ")")
	if err != nil {
		return nil, err
	}
	return &ast.InsertNodePattern{Pos: pos, Filler: filler}, nil
}

// atInsertEdge reports whether the current token opens an <insert edge
// pattern>.
func (p *parser) atInsertEdge() bool {
	return p.atSymbol("<-[") || p.atSymbol("-[") || p.atSymbol("~[")
}

// parseInsertEdgePattern parses an <insert edge pattern>, chosen by its opening
// bracket.
func (p *parser) parseInsertEdgePattern() (ast.InsertEdgePattern, error) {
	switch {
	case p.atSymbol("<-["):
		return widen[ast.InsertEdgePattern](p.parseInsertEdgePointingLeft())
	case p.atSymbol("-["):
		return widen[ast.InsertEdgePattern](p.parseInsertEdgePointingRight())
	case p.atSymbol("~["):
		return widen[ast.InsertEdgePattern](p.parseInsertEdgeUndirected())
	}
	return nil, p.unexpected(quoteSymbol("<-["), quoteSymbol("-["), quoteSymbol("~["))
}

// parseInsertEdgePointingLeft parses an <insert edge pointing left>.
func (p *parser) parseInsertEdgePointingLeft() (*ast.InsertEdgePointingLeft, error) {
	pos := p.pos()
	filler, err := p.bracketedFiller("<-[", "]-")
	if err != nil {
		return nil, err
	}
	return &ast.InsertEdgePointingLeft{Pos: pos, Filler: filler}, nil
}

// parseInsertEdgePointingRight parses an <insert edge pointing right>.
func (p *parser) parseInsertEdgePointingRight() (*ast.InsertEdgePointingRight, error) {
	pos := p.pos()
	filler, err := p.bracketedFiller("-[", "]->")
	if err != nil {
		return nil, err
	}
	return &ast.InsertEdgePointingRight{Pos: pos, Filler: filler}, nil
}

// parseInsertEdgeUndirected parses an <insert edge undirected>.
func (p *parser) parseInsertEdgeUndirected() (*ast.InsertEdgeUndirected, error) {
	pos := p.pos()
	filler, err := p.bracketedFiller("~[", "]~")
	if err != nil {
		return nil, err
	}
	return &ast.InsertEdgeUndirected{Pos: pos, Filler: filler}, nil
}

// bracketedFiller reads the brackets open and closeSym of an insert node or
// edge pattern, and the <insert element pattern filler> between them when
// there is one, which it returns.
func (p *parser) bracketedFiller(open, closeSym string) (*ast.InsertElementPatternFiller, error) {
	if err := p.openBracket(open); err != nil {
		return nil, err
	}
	var filler *ast.InsertElementPatternFiller
	switch {
	case p.atIdentifier() || p.atLabelAndPropertySet():
		f, err := p.parseInsertElementPatternFiller()
		if err != nil {
			return nil, err
		}
		filler = f
	case !p.atSymbol(closeSym):
		return nil, p.unexpected(production("insert element pattern filler"), quoteSymbol(closeSym))
	}
	if err := p.closeBracket(closeSym); err != nil {
		return nil, err
	}
	return filler, nil
}

// parseInsertElementPatternFiller parses an <insert element pattern filler>:
// an <element variable declaration>, a <label and property set
// specification>, or the one followed by the other.
func (p *parser) parseInsertElementPatternFiller() (*ast.InsertElementPatternFiller, error) {
	filler := &ast.InsertElementPatternFiller{Pos: p.pos()}
	if p.atIdentifier() {
		v, err := p.parseElementVariableDeclaration()
		if err != nil {
			return nil, err
		}
		filler.Variable = v
		if !p.atLabelAndPropertySet() {
			return filler, nil
		}
	}
	if !p.atLabelAndPropertySet() {
		return nil, p.unexpected(production("element variable declaration"), production("label and property set specification"))
	}
	lp, err := p.parseLabelAndPropertySetSpecification()
	if err != nil {
		return nil, err
	}
	filler.LabelsAndProperties = lp
	return filler, nil
}

// atIsOrColon reports whether the current token is an <is or colon>.
func (p *parser) atIsOrColon() bool { return p.atKeyword("IS") || p.atSymbol(":") }

// atLabelAndPropertySet reports whether the current token opens a <label and
// property set specification>: an <is or colon>, or the brace of an <element
// property specification>.
func (p *parser) atLabelAndPropertySet() bool { return p.atIsOrColon() || p.atSymbol("{") }

// parseLabelAndPropertySetSpecification parses a <label and property set
// specification>: an <is or colon> and a <label set specification>, an
// <element property specification>, or the one followed by the other.
func (p *parser) parseLabelAndPropertySetSpecification() (*ast.LabelAndPropertySetSpecification, error) {
	spec := &ast.LabelAndPropertySetSpecification{Pos: p.pos()}
	if p.atIsOrColon() {
		ioc, err := p.parseIsOrColon()
		if err != nil {
			return nil, err
		}
		labels, err := p.parseLabelSetSpecification()
		if err != nil {
			return nil, err
		}
		spec.IsOrColon, spec.Labels = ioc, labels
		if !p.atSymbol("{") {
			return spec, nil
		}
	}
	if !p.atSymbol("{") {
		return nil, p.unexpected("IS", quoteSymbol(":"), quoteSymbol("{"))
	}
	props, err := p.parseElementPropertySpecification()
	if err != nil {
		return nil, err
	}
	spec.Properties = props
	return spec, nil
}

// parseSetStatement parses a <set statement>.
func (p *parser) parseSetStatement() (*ast.SetStatement, error) {
	t, err := p.expectKeyword("SET")
	if err != nil {
		return nil, err
	}
	items, err := p.parseSetItemList()
	if err != nil {
		return nil, err
	}
	return &ast.SetStatement{Pos: t.pos, Items: items}, nil
}

// parseSetItemList parses a <set item list>: set items separated by commas.
func (p *parser) parseSetItemList() (*ast.SetItemList, error) {
	list := &ast.SetItemList{Pos: p.pos()}
	for {
		item, err := p.parseSetItem()
		if err != nil {
			return nil, err
		}
		list.Items = append(list.Items, item)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseSetItem parses a <set item>. Each alternative opens with a <binding
// variable reference>; what follows it chooses: a period, an equals sign, or an
// <is or colon>.
func (p *parser) parseSetItem() (ast.SetItem, error) {
	pos := p.pos()
	v, err := p.parseBindingVariableReference()
	if err != nil {
		return nil, err
	}
	switch {
	case p.atSymbol("."):
		return widen[ast.SetItem](p.setPropertyItemAfter(pos, v))
	case p.atSymbol("="):
		return widen[ast.SetItem](p.setAllPropertiesItemAfter(pos, v))
	case p.atIsOrColon():
		return widen[ast.SetItem](p.setLabelItemAfter(pos, v))
	}
	return nil, p.unexpected(quoteSymbol("."), quoteSymbol("="), "IS", quoteSymbol(":"))
}

// parseSetPropertyItem parses a <set property item>.
func (p *parser) parseSetPropertyItem() (*ast.SetPropertyItem, error) {
	pos := p.pos()
	v, err := p.parseBindingVariableReference()
	if err != nil {
		return nil, err
	}
	return p.setPropertyItemAfter(pos, v)
}

// setPropertyItemAfter reads the rest of a <set property item> that opened at
// pos with the reference v.
func (p *parser) setPropertyItemAfter(pos ast.Pos, v *ast.BindingVariableReference) (*ast.SetPropertyItem, error) {
	if _, err := p.expectSymbol("."); err != nil {
		return nil, err
	}
	name, err := p.parsePropertyName()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol("="); err != nil {
		return nil, err
	}
	value, err := p.parseValueExpression()
	if err != nil {
		return nil, err
	}
	return &ast.SetPropertyItem{Pos: pos, Variable: v, Property: name, Value: value}, nil
}

// parseSetAllPropertiesItem parses a <set all properties item>.
func (p *parser) parseSetAllPropertiesItem() (*ast.SetAllPropertiesItem, error) {
	pos := p.pos()
	v, err := p.parseBindingVariableReference()
	if err != nil {
		return nil, err
	}
	return p.setAllPropertiesItemAfter(pos, v)
}

// setAllPropertiesItemAfter reads the rest of a <set all properties item>
// that opened at pos with the reference v: an equals sign and braces, around a
// <property key value pair list> unless they are empty.
func (p *parser) setAllPropertiesItemAfter(pos ast.Pos, v *ast.BindingVariableReference) (*ast.SetAllPropertiesItem, error) {
	if _, err := p.expectSymbol("="); err != nil {
		return nil, err
	}
	if err := p.openBracket("{"); err != nil {
		return nil, err
	}
	item := &ast.SetAllPropertiesItem{Pos: pos, Variable: v}
	if !p.atSymbol("}") {
		props, err := p.parsePropertyKeyValuePairList()
		if err != nil {
			return nil, err
		}
		item.Properties = props
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return item, nil
}

// parseSetLabelItem parses a <set label item>.
func (p *parser) parseSetLabelItem() (*ast.SetLabelItem, error) {
	pos := p.pos()
	v, err := p.parseBindingVariableReference()
	if err != nil {
		return nil, err
	}
	return p.setLabelItemAfter(pos, v)
}

// setLabelItemAfter reads the rest of a <set label item> that opened at pos
// with the reference v.
func (p *parser) setLabelItemAfter(pos ast.Pos, v *ast.BindingVariableReference) (*ast.SetLabelItem, error) {
	ioc, label, err := p.isOrColonLabel()
	if err != nil {
		return nil, err
	}
	return &ast.SetLabelItem{Pos: pos, Variable: v, IsOrColon: ioc, Label: label}, nil
}

// isOrColonLabel reads the <is or colon> and the <label name> that end a set
// or remove label item.
func (p *parser) isOrColonLabel() (*ast.IsOrColon, *ast.Identifier, error) {
	if !p.atIsOrColon() {
		return nil, nil, p.unexpected("IS", quoteSymbol(":"))
	}
	ioc, err := p.parseIsOrColon()
	if err != nil {
		return nil, nil, err
	}
	label, err := p.parseLabelName()
	if err != nil {
		return nil, nil, err
	}
	return ioc, label, nil
}

// parseRemoveStatement parses a <remove statement>.
func (p *parser) parseRemoveStatement() (*ast.RemoveStatement, error) {
	t, err := p.expectKeyword("REMOVE")
	if err != nil {
		return nil, err
	}
	items, err := p.parseRemoveItemList()
	if err != nil {
		return nil, err
	}
	return &ast.RemoveStatement{Pos: t.pos, Items: items}, nil
}

// parseRemoveItemList parses a <remove item list>: remove items separated by
// commas.
func (p *parser) parseRemoveItemList() (*ast.RemoveItemList, error) {
	list := &ast.RemoveItemList{Pos: p.pos()}
	for {
		item, err := p.parseRemoveItem()
		if err != nil {
			return nil, err
		}
		list.Items = append(list.Items, item)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseRemoveItem parses a <remove item>. Both alternatives open with a
// <binding variable reference>; a period or an <is or colon> after it chooses.
func (p *parser) parseRemoveItem() (ast.RemoveItem, error) {
	pos := p.pos()
	v, err := p.parseBindingVariableReference()
	if err != nil {
		return nil, err
	}
	switch {
	case p.atSymbol("."):
		return widen[ast.RemoveItem](p.removePropertyItemAfter(pos, v))
	case p.atIsOrColon():
		return widen[ast.RemoveItem](p.removeLabelItemAfter(pos, v))
	}
	return nil, p.unexpected(quoteSymbol("."), "IS", quoteSymbol(":"))
}

// parseRemovePropertyItem parses a <remove property item>.
func (p *parser) parseRemovePropertyItem() (*ast.RemovePropertyItem, error) {
	pos := p.pos()
	v, err := p.parseBindingVariableReference()
	if err != nil {
		return nil, err
	}
	return p.removePropertyItemAfter(pos, v)
}

// removePropertyItemAfter reads the rest of a <remove property item> that
// opened at pos with the reference v.
func (p *parser) removePropertyItemAfter(pos ast.Pos, v *ast.BindingVariableReference) (*ast.RemovePropertyItem, error) {
	if _, err := p.expectSymbol("."); err != nil {
		return nil, err
	}
	name, err := p.parsePropertyName()
	if err != nil {
		return nil, err
	}
	return &ast.RemovePropertyItem{Pos: pos, Variable: v, Property: name}, nil
}

// parseRemoveLabelItem parses a <remove label item>.
func (p *parser) parseRemoveLabelItem() (*ast.RemoveLabelItem, error) {
	pos := p.pos()
	v, err := p.parseBindingVariableReference()
	if err != nil {
		return nil, err
	}
	return p.removeLabelItemAfter(pos, v)
}

// removeLabelItemAfter reads the rest of a <remove label item> that opened at
// pos with the reference v.
func (p *parser) removeLabelItemAfter(pos ast.Pos, v *ast.BindingVariableReference) (*ast.RemoveLabelItem, error) {
	ioc, label, err := p.isOrColonLabel()
	if err != nil {
		return nil, err
	}
	return &ast.RemoveLabelItem{Pos: pos, Variable: v, IsOrColon: ioc, Label: label}, nil
}

// parseDeleteStatement parses a <delete statement>: DELETE, after DETACH or
// NODETACH when one is written, and a <delete item list>.
func (p *parser) parseDeleteStatement() (*ast.DeleteStatement, error) {
	stmt := &ast.DeleteStatement{Pos: p.pos()}
	switch {
	case p.acceptKeyword("DETACH"):
		stmt.Mode = ast.DetachDelete
	case p.acceptKeyword("NODETACH"):
		stmt.Mode = ast.NodetachDelete
	}
	if _, err := p.expectKeyword("DELETE"); err != nil {
		return nil, err
	}
	items, err := p.parseDeleteItemList()
	if err != nil {
		return nil, err
	}
	stmt.Items = items
	return stmt, nil
}

// parseDeleteItemList parses a <delete item list>: delete items separated by
// commas.
func (p *parser) parseDeleteItemList() (*ast.DeleteItemList, error) {
	list := &ast.DeleteItemList{Pos: p.pos()}
	for {
		item, err := p.parseDeleteItem()
		if err != nil {
			return nil, err
		}
		list.Items = append(list.Items, item)
		if !p.acceptSymbol(",") {
			return list, nil
		}
	}
}

// parseDeleteItem parses a <delete item>, which is a <value expression>.
func (p *parser) parseDeleteItem() (*ast.DeleteItem, error) {
	pos := p.pos()
	value, err := p.parseValueExpression()
	if err != nil {
		return nil, err
	}
	return &ast.DeleteItem{Pos: pos, Value: value}, nil
}
