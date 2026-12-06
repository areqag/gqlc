package parser

import (
	"fmt"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area LBLQ, bead gqlc-ie2fj.6.8: label expressions, the element and path
// variable references, graph pattern quantifiers, and the simplified path
// pattern expressions.
//
// ISO spells the operator levels of a label expression and of simplified
// contents as left-recursive productions: <label disjunction> is a <label
// expression>, |, and a <label term>. Each level is read here as a loop over
// the next tighter one that folds to the left, so a | b | c is (a | b) | c, as
// the BNF groups it. The parse function of the level's own operator production
// (parseLabelDisjunction and the rest) reads the level and then refuses a
// result that has no operator: the loop has consumed every operator there was,
// so the token it stops at is the one that should have been the operator.
//
// Every bracket, the parentheses, a quantifier's braces and the delimiters of a
// simplified path pattern expression, goes through openBracket and
// closeBracket, which count it towards MaxDepth.
// Nesting happens only through parentheses: no production here nests its own
// kind without one, so none calls descend.

// parseLabelExpression parses a <label expression>: a <label term>, or a
// <label disjunction>.
func (p *parser) parseLabelExpression() (ast.LabelExpression, error) {
	term, err := p.parseLabelTerm()
	if err != nil {
		return nil, err
	}
	var left ast.LabelExpression = term
	for p.atSymbol("|") {
		p.next()
		right, err := p.parseLabelTerm()
		if err != nil {
			return nil, err
		}
		left = &ast.LabelDisjunction{Pos: left.Position(), Left: left, Right: right}
	}
	return left, nil
}

// parseLabelDisjunction parses a <label disjunction>: a <label expression>, |,
// and a <label term>.
func (p *parser) parseLabelDisjunction() (*ast.LabelDisjunction, error) {
	e, err := p.parseLabelExpression()
	if err != nil {
		return nil, err
	}
	d, ok := e.(*ast.LabelDisjunction)
	if !ok {
		return nil, p.unexpected(quoteSymbol("|"))
	}
	return d, nil
}

// parseLabelTerm parses a <label term>: a <label factor>, or a <label
// conjunction>.
func (p *parser) parseLabelTerm() (ast.LabelTerm, error) {
	factor, err := p.parseLabelFactor()
	if err != nil {
		return nil, err
	}
	var left ast.LabelTerm = factor
	for p.atSymbol("&") {
		p.next()
		right, err := p.parseLabelFactor()
		if err != nil {
			return nil, err
		}
		left = &ast.LabelConjunction{Pos: left.Position(), Left: left, Right: right}
	}
	return left, nil
}

// parseLabelConjunction parses a <label conjunction>: a <label term>, &, and a
// <label factor>.
func (p *parser) parseLabelConjunction() (*ast.LabelConjunction, error) {
	t, err := p.parseLabelTerm()
	if err != nil {
		return nil, err
	}
	c, ok := t.(*ast.LabelConjunction)
	if !ok {
		return nil, p.unexpected(quoteSymbol("&"))
	}
	return c, nil
}

// parseLabelFactor parses a <label factor>: a <label primary>, or a <label
// negation>.
func (p *parser) parseLabelFactor() (ast.LabelFactor, error) {
	if p.atSymbol("!") {
		return widen[ast.LabelFactor](p.parseLabelNegation())
	}
	if !p.atLabelPrimary() {
		return nil, p.unexpected(labelPrimaryExpected("!")...)
	}
	primary, err := p.parseLabelPrimary()
	if err != nil {
		return nil, err
	}
	return primary, nil
}

// parseLabelNegation parses a <label negation>: ! and a <label primary>.
func (p *parser) parseLabelNegation() (*ast.LabelNegation, error) {
	t, err := p.expectSymbol("!")
	if err != nil {
		return nil, err
	}
	primary, err := p.parseLabelPrimary()
	if err != nil {
		return nil, err
	}
	return &ast.LabelNegation{Pos: t.pos, Primary: primary}, nil
}

// parseLabelPrimary parses a <label primary>: a <label name>, a <wildcard
// label>, or a <parenthesized label expression>.
func (p *parser) parseLabelPrimary() (ast.LabelPrimary, error) {
	switch {
	case p.atSymbol("%"):
		return widen[ast.LabelPrimary](p.parseWildcardLabel())
	case p.atSymbol("("):
		return widen[ast.LabelPrimary](p.parseParenthesizedLabelExpression())
	case p.atIdentifier():
		return widen[ast.LabelPrimary](p.parseLabelName())
	}
	return nil, p.unexpected(labelPrimaryExpected()...)
}

// atLabelPrimary reports whether the current token opens a <label primary>.
func (p *parser) atLabelPrimary() bool {
	return p.atIdentifier() || p.atSymbol("%") || p.atSymbol("(")
}

// labelPrimaryExpected spells what may open a <label primary>, then more.
func labelPrimaryExpected(more ...string) []string {
	expected := []string{production("label name"), quoteSymbol("%"), quoteSymbol("(")}
	for _, m := range more {
		expected = append(expected, quoteSymbol(m))
	}
	return expected
}

// parseWildcardLabel parses a <wildcard label>: %.
func (p *parser) parseWildcardLabel() (*ast.WildcardLabel, error) {
	t, err := p.expectSymbol("%")
	if err != nil {
		return nil, err
	}
	return &ast.WildcardLabel{Pos: t.pos}, nil
}

// parseParenthesizedLabelExpression parses a <parenthesized label expression>.
func (p *parser) parseParenthesizedLabelExpression() (*ast.ParenthesizedLabelExpression, error) {
	pos := p.pos()
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	e, err := p.parseLabelExpression()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return &ast.ParenthesizedLabelExpression{Pos: pos, Expression: e}, nil
}

// parsePathVariableReference parses a <path variable reference>, which is a
// <binding variable reference>.
func (p *parser) parsePathVariableReference() (*ast.PathVariableReference, error) {
	r, err := p.parseBindingVariableReference()
	if err != nil {
		return nil, err
	}
	return &ast.PathVariableReference{Pos: r.Pos, Reference: r}, nil
}

// parseElementVariableReference parses an <element variable reference>, which
// is a <binding variable reference>.
func (p *parser) parseElementVariableReference() (*ast.ElementVariableReference, error) {
	r, err := p.parseBindingVariableReference()
	if err != nil {
		return nil, err
	}
	return &ast.ElementVariableReference{Pos: r.Pos, Reference: r}, nil
}

// atGraphPatternQuantifier reports whether the current token opens a <graph
// pattern quantifier>.
func (p *parser) atGraphPatternQuantifier() bool {
	return p.atSymbol("*") || p.atSymbol("+") || p.atSymbol("{")
}

// parseGraphPatternQuantifier parses a <graph pattern quantifier>: *, +, a
// <fixed quantifier> or a <general quantifier>. A brace holding one integer
// and nothing else is the fixed one.
func (p *parser) parseGraphPatternQuantifier() (ast.GraphPatternQuantifier, error) {
	pos := p.pos()
	switch {
	case p.acceptSymbol("*"):
		return &ast.QuantifierAsterisk{Pos: pos}, nil
	case p.acceptSymbol("+"):
		return &ast.QuantifierPlusSign{Pos: pos}, nil
	case p.atSymbol("{"):
		switch {
		case p.peek(1).kind == tokInteger && p.peekSymbol(2, "}"):
			return widen[ast.GraphPatternQuantifier](p.parseFixedQuantifier())
		case p.peek(1).kind == tokInteger && !p.peekSymbol(2, ","):
			return nil, p.unexpectedAhead(2, quoteSymbol("}"), quoteSymbol(","))
		case p.peek(1).kind != tokInteger && !p.peekSymbol(1, ","):
			return nil, p.unexpectedAhead(1, production("unsigned integer"), quoteSymbol(","))
		}
		return widen[ast.GraphPatternQuantifier](p.parseGeneralQuantifier())
	}
	return nil, p.unexpected(quoteSymbol("*"), quoteSymbol("+"), quoteSymbol("{"))
}

// parseFixedQuantifier parses a <fixed quantifier>: { <unsigned integer> }.
func (p *parser) parseFixedQuantifier() (*ast.FixedQuantifier, error) {
	pos := p.pos()
	if err := p.openBracket("{"); err != nil {
		return nil, err
	}
	n, err := p.parseUnsignedInteger()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return &ast.FixedQuantifier{Pos: pos, Count: n}, nil
}

// parseGeneralQuantifier parses a <general quantifier>: { [ <lower bound> ] ,
// [ <upper bound> ] }.
func (p *parser) parseGeneralQuantifier() (*ast.GeneralQuantifier, error) {
	q := &ast.GeneralQuantifier{Pos: p.pos()}
	err := p.openBracket("{")
	if err != nil {
		return nil, err
	}
	if p.tok().kind == tokInteger {
		if q.Lower, err = p.parseLowerBound(); err != nil {
			return nil, err
		}
	}
	if _, err := p.expectSymbol(","); err != nil {
		return nil, err
	}
	if p.tok().kind == tokInteger {
		if q.Upper, err = p.parseUpperBound(); err != nil {
			return nil, err
		}
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return q, nil
}

// parseLowerBound parses a <lower bound>, which is an <unsigned integer>.
func (p *parser) parseLowerBound() (*ast.UnsignedInteger, error) {
	return p.unsignedIntegerAs("lower bound")
}

// parseUpperBound parses an <upper bound>, which is an <unsigned integer>.
func (p *parser) parseUpperBound() (*ast.UnsignedInteger, error) {
	return p.unsignedIntegerAs("upper bound")
}

// unsignedIntegerAs parses an <unsigned integer> standing for the production
// named name, which a syntax error then expects.
func (p *parser) unsignedIntegerAs(name string) (*ast.UnsignedInteger, error) {
	if p.tok().kind != tokInteger {
		return nil, p.unexpected(production(name))
	}
	return p.parseUnsignedInteger()
}

// The simplified path pattern expressions. A <simplified defaulting ...>
// production is named by its opening and closing delimiters together, and
// three openers each admit two closers, so the opener alone does not say which
// production is being read until its contents end.

// defaultingForm is one <simplified defaulting ...> production as its opener
// sees it: the closer that ends it, and its node. accept closes the bracket
// with the closer spelled out, so the production gate can see which it is.
type defaultingForm struct {
	closer string
	accept func(*parser) bool
	build  func(ast.Pos, ast.SimplifiedContents) ast.SimplifiedPathPatternExpression
}

// defaultingForms are the forms each opening delimiter admits, in the order a
// syntax error lists their closers.
var defaultingForms = map[string][]defaultingForm{
	"<-/": {{"/-", acceptSlashMinus, buildDefaultingLeft}, {"/->", acceptSlashMinusRight, buildDefaultingLeftOrRight}},
	"~/":  {{"/~", acceptSlashTilde, buildDefaultingUndirected}, {"/~>", acceptSlashTildeRight, buildDefaultingUndirectedOrRight}},
	"-/":  {{"/->", acceptSlashMinusRight, buildDefaultingRight}, {"/-", acceptSlashMinus, buildDefaultingAnyDirection}},
	"<~/": {{"/~", acceptSlashTilde, buildDefaultingLeftOrUndirected}},
}

// The closers of the <simplified defaulting ...> productions. Each closes the
// bracket its opener opened, and reports whether it was there.
func acceptSlashMinus(p *parser) bool      { return p.acceptCloser("/-") }
func acceptSlashMinusRight(p *parser) bool { return p.acceptCloser("/->") }
func acceptSlashTilde(p *parser) bool      { return p.acceptCloser("/~") }
func acceptSlashTildeRight(p *parser) bool { return p.acceptCloser("/~>") }

// acceptCloser closes the bracket sym if it is the current token, and reports
// whether it did.
func (p *parser) acceptCloser(sym string) bool {
	return p.atSymbol(sym) && p.closeBracket(sym) == nil
}

// The nodes of the <simplified defaulting ...> productions.
func buildDefaultingLeft(pos ast.Pos, c ast.SimplifiedContents) ast.SimplifiedPathPatternExpression {
	return &ast.SimplifiedDefaultingLeft{Pos: pos, Contents: c}
}

func buildDefaultingUndirected(pos ast.Pos, c ast.SimplifiedContents) ast.SimplifiedPathPatternExpression {
	return &ast.SimplifiedDefaultingUndirected{Pos: pos, Contents: c}
}

func buildDefaultingRight(pos ast.Pos, c ast.SimplifiedContents) ast.SimplifiedPathPatternExpression {
	return &ast.SimplifiedDefaultingRight{Pos: pos, Contents: c}
}

func buildDefaultingLeftOrUndirected(pos ast.Pos, c ast.SimplifiedContents) ast.SimplifiedPathPatternExpression {
	return &ast.SimplifiedDefaultingLeftOrUndirected{Pos: pos, Contents: c}
}

func buildDefaultingUndirectedOrRight(pos ast.Pos, c ast.SimplifiedContents) ast.SimplifiedPathPatternExpression {
	return &ast.SimplifiedDefaultingUndirectedOrRight{Pos: pos, Contents: c}
}

func buildDefaultingLeftOrRight(pos ast.Pos, c ast.SimplifiedContents) ast.SimplifiedPathPatternExpression {
	return &ast.SimplifiedDefaultingLeftOrRight{Pos: pos, Contents: c}
}

func buildDefaultingAnyDirection(pos ast.Pos, c ast.SimplifiedContents) ast.SimplifiedPathPatternExpression {
	return &ast.SimplifiedDefaultingAnyDirection{Pos: pos, Contents: c}
}

// parseSimplifiedPathPatternExpression parses a <simplified path pattern
// expression>: one of the seven <simplified defaulting ...> productions.
func (p *parser) parseSimplifiedPathPatternExpression() (ast.SimplifiedPathPatternExpression, error) {
	t := p.tok()
	if _, ok := defaultingForms[t.text]; t.kind != tokSymbol || !ok {
		return nil, p.unexpected(production("simplified path pattern expression"))
	}
	return p.simplifiedDefaulting(t.text, "")
}

// simplifiedDefaulting reads the opening delimiter open, <simplified contents>,
// and the closer of one of open's forms, or only the form closed by closer when
// closer is set, and returns that form's node.
func (p *parser) simplifiedDefaulting(open, closer string) (ast.SimplifiedPathPatternExpression, error) {
	pos := p.pos()
	if err := p.openBracket(open); err != nil {
		return nil, err
	}
	c, err := p.parseSimplifiedContents()
	if err != nil {
		return nil, err
	}
	var expected []string
	for _, f := range defaultingForms[open] {
		if closer != "" && f.closer != closer {
			continue
		}
		if f.accept(p) {
			return f.build(pos, c), nil
		}
		expected = append(expected, quoteSymbol(f.closer))
	}
	return nil, p.unexpected(expected...)
}

// narrow returns the node of a parse function that returns an interface as the
// concrete type N it is known to hold.
func narrow[N ast.Node, I ast.Node](n I, err error) (N, error) {
	var zero N
	if err != nil {
		return zero, err
	}
	v, ok := any(n).(N)
	if !ok {
		panic(fmt.Sprintf("parser: %T is not %T", n, zero))
	}
	return v, nil
}

// parseSimplifiedDefaultingLeft parses a <simplified defaulting left>.
func (p *parser) parseSimplifiedDefaultingLeft() (*ast.SimplifiedDefaultingLeft, error) {
	return narrow[*ast.SimplifiedDefaultingLeft](p.simplifiedDefaulting("<-/", "/-"))
}

// parseSimplifiedDefaultingUndirected parses a <simplified defaulting
// undirected>.
func (p *parser) parseSimplifiedDefaultingUndirected() (*ast.SimplifiedDefaultingUndirected, error) {
	return narrow[*ast.SimplifiedDefaultingUndirected](p.simplifiedDefaulting("~/", "/~"))
}

// parseSimplifiedDefaultingRight parses a <simplified defaulting right>.
func (p *parser) parseSimplifiedDefaultingRight() (*ast.SimplifiedDefaultingRight, error) {
	return narrow[*ast.SimplifiedDefaultingRight](p.simplifiedDefaulting("-/", "/->"))
}

// parseSimplifiedDefaultingLeftOrUndirected parses a <simplified defaulting
// left or undirected>.
func (p *parser) parseSimplifiedDefaultingLeftOrUndirected() (*ast.SimplifiedDefaultingLeftOrUndirected, error) {
	return narrow[*ast.SimplifiedDefaultingLeftOrUndirected](p.simplifiedDefaulting("<~/", "/~"))
}

// parseSimplifiedDefaultingUndirectedOrRight parses a <simplified defaulting
// undirected or right>.
func (p *parser) parseSimplifiedDefaultingUndirectedOrRight() (*ast.SimplifiedDefaultingUndirectedOrRight, error) {
	return narrow[*ast.SimplifiedDefaultingUndirectedOrRight](p.simplifiedDefaulting("~/", "/~>"))
}

// parseSimplifiedDefaultingLeftOrRight parses a <simplified defaulting left or
// right>.
func (p *parser) parseSimplifiedDefaultingLeftOrRight() (*ast.SimplifiedDefaultingLeftOrRight, error) {
	return narrow[*ast.SimplifiedDefaultingLeftOrRight](p.simplifiedDefaulting("<-/", "/->"))
}

// parseSimplifiedDefaultingAnyDirection parses a <simplified defaulting any
// direction>.
func (p *parser) parseSimplifiedDefaultingAnyDirection() (*ast.SimplifiedDefaultingAnyDirection, error) {
	return narrow[*ast.SimplifiedDefaultingAnyDirection](p.simplifiedDefaulting("-/", "/-"))
}

// parseSimplifiedContents parses a <simplified contents>: a <simplified term>,
// a <simplified path union>, or a <simplified multiset alternation>. One
// contents does not mix | and |+|.
func (p *parser) parseSimplifiedContents() (ast.SimplifiedContents, error) {
	first, err := p.parseSimplifiedTerm()
	if err != nil {
		return nil, err
	}
	switch {
	case p.atSymbol("|"):
		terms, err := p.simplifiedTerms(first, acceptVerticalBar)
		if err != nil {
			return nil, err
		}
		return &ast.SimplifiedPathUnion{Pos: first.Position(), Terms: terms}, nil
	case p.atSymbol("|+|"):
		terms, err := p.simplifiedTerms(first, acceptMultisetAlternation)
		if err != nil {
			return nil, err
		}
		return &ast.SimplifiedMultisetAlternation{Pos: first.Position(), Terms: terms}, nil
	}
	return first, nil
}

// simplifiedTerms reads the terms after first that each follow a separator,
// which sep consumes, and returns them all, first included.
func (p *parser) simplifiedTerms(first ast.SimplifiedTerm, sep func(*parser) bool) ([]ast.SimplifiedTerm, error) {
	terms := []ast.SimplifiedTerm{first}
	for sep(p) {
		term, err := p.parseSimplifiedTerm()
		if err != nil {
			return nil, err
		}
		terms = append(terms, term)
	}
	return terms, nil
}

// acceptVerticalBar and acceptMultisetAlternation consume the separators of a
// <simplified path union> and a <simplified multiset alternation>.
func acceptVerticalBar(p *parser) bool         { return p.acceptSymbol("|") }
func acceptMultisetAlternation(p *parser) bool { return p.acceptSymbol("|+|") }

// parseSimplifiedPathUnion parses a <simplified path union>: two or more
// <simplified term>s separated by |.
func (p *parser) parseSimplifiedPathUnion() (*ast.SimplifiedPathUnion, error) {
	first, err := p.parseSimplifiedTerm()
	if err != nil {
		return nil, err
	}
	if !p.atSymbol("|") {
		return nil, p.unexpected(quoteSymbol("|"))
	}
	terms, err := p.simplifiedTerms(first, acceptVerticalBar)
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedPathUnion{Pos: first.Position(), Terms: terms}, nil
}

// parseSimplifiedMultisetAlternation parses a <simplified multiset
// alternation>: two or more <simplified term>s separated by |+|.
func (p *parser) parseSimplifiedMultisetAlternation() (*ast.SimplifiedMultisetAlternation, error) {
	first, err := p.parseSimplifiedTerm()
	if err != nil {
		return nil, err
	}
	if !p.atSymbol("|+|") {
		return nil, p.unexpected(quoteSymbol("|+|"))
	}
	terms, err := p.simplifiedTerms(first, acceptMultisetAlternation)
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedMultisetAlternation{Pos: first.Position(), Terms: terms}, nil
}

// parseSimplifiedTerm parses a <simplified term>: a <simplified factor low>, or
// a <simplified concatenation>. A concatenation has no operator: the term goes
// on while the next token can open another factor.
func (p *parser) parseSimplifiedTerm() (ast.SimplifiedTerm, error) {
	factor, err := p.parseSimplifiedFactorLow()
	if err != nil {
		return nil, err
	}
	var left ast.SimplifiedTerm = factor
	for p.atSimplifiedFactor() {
		right, err := p.parseSimplifiedFactorLow()
		if err != nil {
			return nil, err
		}
		left = &ast.SimplifiedConcatenation{Pos: left.Position(), Left: left, Right: right}
	}
	return left, nil
}

// parseSimplifiedConcatenation parses a <simplified concatenation>: a
// <simplified term> and a <simplified factor low>.
func (p *parser) parseSimplifiedConcatenation() (*ast.SimplifiedConcatenation, error) {
	t, err := p.parseSimplifiedTerm()
	if err != nil {
		return nil, err
	}
	c, ok := t.(*ast.SimplifiedConcatenation)
	if !ok {
		return nil, p.unexpected(simplifiedFactorExpected...)
	}
	return c, nil
}

// parseSimplifiedFactorLow parses a <simplified factor low>: a <simplified
// factor high>, or a <simplified conjunction>.
func (p *parser) parseSimplifiedFactorLow() (ast.SimplifiedFactorLow, error) {
	factor, err := p.parseSimplifiedFactorHigh()
	if err != nil {
		return nil, err
	}
	var left ast.SimplifiedFactorLow = factor
	for p.atSymbol("&") {
		p.next()
		right, err := p.parseSimplifiedFactorHigh()
		if err != nil {
			return nil, err
		}
		left = &ast.SimplifiedConjunction{Pos: left.Position(), Left: left, Right: right}
	}
	return left, nil
}

// parseSimplifiedConjunction parses a <simplified conjunction>: a <simplified
// factor low>, &, and a <simplified factor high>.
func (p *parser) parseSimplifiedConjunction() (*ast.SimplifiedConjunction, error) {
	f, err := p.parseSimplifiedFactorLow()
	if err != nil {
		return nil, err
	}
	c, ok := f.(*ast.SimplifiedConjunction)
	if !ok {
		return nil, p.unexpected(quoteSymbol("&"))
	}
	return c, nil
}

// parseSimplifiedFactorHigh parses a <simplified factor high>: a <simplified
// tertiary>, a <simplified quantified>, or a <simplified questioned>.
func (p *parser) parseSimplifiedFactorHigh() (ast.SimplifiedFactorHigh, error) {
	t, err := p.parseSimplifiedTertiary()
	if err != nil {
		return nil, err
	}
	switch {
	case p.atGraphPatternQuantifier():
		q, err := p.parseGraphPatternQuantifier()
		if err != nil {
			return nil, err
		}
		return &ast.SimplifiedQuantified{Pos: t.Position(), Tertiary: t, Quantifier: q}, nil
	case p.atSymbol("?"):
		p.next()
		return &ast.SimplifiedQuestioned{Pos: t.Position(), Tertiary: t}, nil
	}
	return t, nil
}

// parseSimplifiedQuantified parses a <simplified quantified>: a <simplified
// tertiary> and a <graph pattern quantifier>.
func (p *parser) parseSimplifiedQuantified() (*ast.SimplifiedQuantified, error) {
	t, err := p.parseSimplifiedTertiary()
	if err != nil {
		return nil, err
	}
	if !p.atGraphPatternQuantifier() {
		return nil, p.unexpected(production("graph pattern quantifier"))
	}
	q, err := p.parseGraphPatternQuantifier()
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedQuantified{Pos: t.Position(), Tertiary: t, Quantifier: q}, nil
}

// parseSimplifiedQuestioned parses a <simplified questioned>: a <simplified
// tertiary> and ?.
func (p *parser) parseSimplifiedQuestioned() (*ast.SimplifiedQuestioned, error) {
	t, err := p.parseSimplifiedTertiary()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol("?"); err != nil {
		return nil, err
	}
	return &ast.SimplifiedQuestioned{Pos: t.Position(), Tertiary: t}, nil
}

// overridePrefixes are the symbols that open a <simplified direction
// override>. <simplified override right> has none, and is a <simplified
// secondary> followed by >.
var overridePrefixes = map[string]bool{"<": true, "~": true, "<~": true, "-": true}

// simplifiedFactorExpected spells what may open a <simplified factor low>.
var simplifiedFactorExpected = []string{
	production("label name"), quoteSymbol("("), quoteSymbol("!"),
	quoteSymbol("<"), quoteSymbol("~"), quoteSymbol("<~"), quoteSymbol("-"),
}

// atSimplifiedFactor reports whether the current token opens a <simplified
// factor low>, and so another factor of a concatenation.
func (p *parser) atSimplifiedFactor() bool {
	t := p.tok()
	return p.atIdentifier() || (t.kind == tokSymbol && (overridePrefixes[t.text] || t.text == "(" || t.text == "!"))
}

// parseSimplifiedTertiary parses a <simplified tertiary>: a <simplified
// direction override>, or a <simplified secondary>.
//
// An override is a secondary with a prefix, a > after it, or both; which of
// the seven it is shows only once the secondary has been read.
func (p *parser) parseSimplifiedTertiary() (ast.SimplifiedTertiary, error) {
	if !p.atSimplifiedFactor() {
		return nil, p.unexpected(simplifiedFactorExpected...)
	}
	start := p.tok()
	prefix := ""
	if start.kind == tokSymbol && overridePrefixes[start.text] && p.acceptStandalone(start.text) {
		prefix = start.text
	}
	s, err := p.parseSimplifiedSecondary()
	if err != nil {
		return nil, err
	}
	form := prefix
	if _, ok := overrideForms[prefix+">"]; ok && p.acceptStandalone(">") {
		form += ">"
	}
	build, ok := overrideForms[form]
	if !ok {
		return s, nil
	}
	return build(start.pos, s), nil
}

// overrideForms builds each <simplified override ...> production, keyed by the
// prefix before its secondary followed by the > after it, if any.
var overrideForms = map[string]func(ast.Pos, ast.SimplifiedSecondary) ast.SimplifiedDirectionOverride{
	"<": func(pos ast.Pos, s ast.SimplifiedSecondary) ast.SimplifiedDirectionOverride {
		return &ast.SimplifiedOverrideLeft{Pos: pos, Secondary: s}
	},
	"~": func(pos ast.Pos, s ast.SimplifiedSecondary) ast.SimplifiedDirectionOverride {
		return &ast.SimplifiedOverrideUndirected{Pos: pos, Secondary: s}
	},
	">": func(pos ast.Pos, s ast.SimplifiedSecondary) ast.SimplifiedDirectionOverride {
		return &ast.SimplifiedOverrideRight{Pos: pos, Secondary: s}
	},
	"<~": func(pos ast.Pos, s ast.SimplifiedSecondary) ast.SimplifiedDirectionOverride {
		return &ast.SimplifiedOverrideLeftOrUndirected{Pos: pos, Secondary: s}
	},
	"~>": func(pos ast.Pos, s ast.SimplifiedSecondary) ast.SimplifiedDirectionOverride {
		return &ast.SimplifiedOverrideUndirectedOrRight{Pos: pos, Secondary: s}
	},
	"<>": func(pos ast.Pos, s ast.SimplifiedSecondary) ast.SimplifiedDirectionOverride {
		return &ast.SimplifiedOverrideLeftOrRight{Pos: pos, Secondary: s}
	},
	"-": func(pos ast.Pos, s ast.SimplifiedSecondary) ast.SimplifiedDirectionOverride {
		return &ast.SimplifiedOverrideAnyDirection{Pos: pos, Secondary: s}
	},
}

// parseSimplifiedDirectionOverride parses a <simplified direction override>:
// one of the seven <simplified override ...> productions.
func (p *parser) parseSimplifiedDirectionOverride() (ast.SimplifiedDirectionOverride, error) {
	t, err := p.parseSimplifiedTertiary()
	if err != nil {
		return nil, err
	}
	o, ok := t.(ast.SimplifiedDirectionOverride)
	if !ok {
		return nil, p.unexpected(quoteSymbol(">"))
	}
	return o, nil
}

// simplifiedOverride reads a <simplified secondary> after the symbol prefix,
// when prefix is not empty, and before >, when right is set.
func (p *parser) simplifiedOverride(prefix string, right bool) (ast.Pos, ast.SimplifiedSecondary, error) {
	pos := p.pos()
	if prefix != "" && !p.acceptStandalone(prefix) {
		return ast.Pos{}, nil, p.unexpected(quoteSymbol(prefix))
	}
	s, err := p.parseSimplifiedSecondary()
	if err != nil {
		return ast.Pos{}, nil, err
	}
	if right && !p.acceptStandalone(">") {
		return ast.Pos{}, nil, p.unexpected(quoteSymbol(">"))
	}
	return pos, s, nil
}

// acceptStandalone consumes the current token if it is sym, one of the symbols
// of a <simplified direction override>, and reports whether it did.
//
// There < and > are ISO's <left angle bracket> and <right angle bracket>, but
// they stand alone: <simplified override left> has a < and no >, and
// <simplified override right> a > and no <. They nest nothing, since a
// <simplified secondary> nests only through parentheses, so they are not
// brackets MaxDepth counts, and openBracket or closeBracket would unbalance the
// depth. acceptStandalone refuses any other symbol, so it cannot consume a
// bracket that should have been counted.
func (p *parser) acceptStandalone(sym string) bool {
	if !overridePrefixes[sym] && sym != ">" {
		panic("parser: acceptStandalone(" + sym + "): not a symbol of a simplified direction override")
	}
	if t := p.tok(); t.kind != tokSymbol || t.text != sym {
		return false
	}
	p.next()
	return true
}

// parseSimplifiedOverrideLeft parses a <simplified override left>: < and a
// <simplified secondary>.
func (p *parser) parseSimplifiedOverrideLeft() (*ast.SimplifiedOverrideLeft, error) {
	pos, s, err := p.simplifiedOverride("<", false)
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedOverrideLeft{Pos: pos, Secondary: s}, nil
}

// parseSimplifiedOverrideUndirected parses a <simplified override undirected>:
// ~ and a <simplified secondary>.
func (p *parser) parseSimplifiedOverrideUndirected() (*ast.SimplifiedOverrideUndirected, error) {
	pos, s, err := p.simplifiedOverride("~", false)
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedOverrideUndirected{Pos: pos, Secondary: s}, nil
}

// parseSimplifiedOverrideRight parses a <simplified override right>: a
// <simplified secondary> and >.
func (p *parser) parseSimplifiedOverrideRight() (*ast.SimplifiedOverrideRight, error) {
	pos, s, err := p.simplifiedOverride("", true)
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedOverrideRight{Pos: pos, Secondary: s}, nil
}

// parseSimplifiedOverrideLeftOrUndirected parses a <simplified override left or
// undirected>: <~ and a <simplified secondary>.
func (p *parser) parseSimplifiedOverrideLeftOrUndirected() (*ast.SimplifiedOverrideLeftOrUndirected, error) {
	pos, s, err := p.simplifiedOverride("<~", false)
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedOverrideLeftOrUndirected{Pos: pos, Secondary: s}, nil
}

// parseSimplifiedOverrideUndirectedOrRight parses a <simplified override
// undirected or right>: ~, a <simplified secondary>, and >.
func (p *parser) parseSimplifiedOverrideUndirectedOrRight() (*ast.SimplifiedOverrideUndirectedOrRight, error) {
	pos, s, err := p.simplifiedOverride("~", true)
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedOverrideUndirectedOrRight{Pos: pos, Secondary: s}, nil
}

// parseSimplifiedOverrideLeftOrRight parses a <simplified override left or
// right>: <, a <simplified secondary>, and >.
func (p *parser) parseSimplifiedOverrideLeftOrRight() (*ast.SimplifiedOverrideLeftOrRight, error) {
	pos, s, err := p.simplifiedOverride("<", true)
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedOverrideLeftOrRight{Pos: pos, Secondary: s}, nil
}

// parseSimplifiedOverrideAnyDirection parses a <simplified override any
// direction>: - and a <simplified secondary>.
func (p *parser) parseSimplifiedOverrideAnyDirection() (*ast.SimplifiedOverrideAnyDirection, error) {
	pos, s, err := p.simplifiedOverride("-", false)
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedOverrideAnyDirection{Pos: pos, Secondary: s}, nil
}

// parseSimplifiedSecondary parses a <simplified secondary>: a <simplified
// primary>, or a <simplified negation>.
func (p *parser) parseSimplifiedSecondary() (ast.SimplifiedSecondary, error) {
	if p.atSymbol("!") {
		return widen[ast.SimplifiedSecondary](p.parseSimplifiedNegation())
	}
	primary, err := p.parseSimplifiedPrimary()
	if err != nil {
		return nil, err
	}
	return primary, nil
}

// parseSimplifiedNegation parses a <simplified negation>: ! and a <simplified
// primary>.
func (p *parser) parseSimplifiedNegation() (*ast.SimplifiedNegation, error) {
	t, err := p.expectSymbol("!")
	if err != nil {
		return nil, err
	}
	primary, err := p.parseSimplifiedPrimary()
	if err != nil {
		return nil, err
	}
	return &ast.SimplifiedNegation{Pos: t.pos, Primary: primary}, nil
}

// parseSimplifiedPrimary parses a <simplified primary>: a <label name>, or
// <simplified contents> in parentheses.
func (p *parser) parseSimplifiedPrimary() (ast.SimplifiedPrimary, error) {
	if p.atIdentifier() {
		return widen[ast.SimplifiedPrimary](p.parseLabelName())
	}
	if !p.atSymbol("(") {
		return nil, p.unexpected(production("label name"), quoteSymbol("("))
	}
	pos := p.pos()
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	c, err := p.parseSimplifiedContents()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return &ast.SimplifiedParenthesizedContents{Pos: pos, Contents: c}, nil
}
