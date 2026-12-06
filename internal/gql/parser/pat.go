package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PAT, bead gqlc-ie2fj.6.7: graph patterns, path patterns, and element,
// node and edge patterns (ISO/IEC 39075 16.4 to 16.7).
//
// Most of the area is plain recursive descent. Three places need more than one
// token of lookahead, and each is settled from the tokens alone:
//
//   - A word followed by = opens a path or subpath variable declaration, since
//     no other production of the area puts = after a word. So in p = WALK (a),
//     p is a variable, and WALK, which is non-reserved, is a path mode; and
//     in REPEATABLE ELEMENT BINDINGS = (a), BINDINGS is the path variable,
//     not the optional keyword of the match mode.
//   - A left paren opens either a node pattern or a parenthesized path pattern
//     expression; atParenthesizedPathPatternExpression tells them apart by
//     what follows it.
//   - SHORTEST opens a counted shortest path search or a counted shortest group
//     search, which differ only in a trailing GROUP or GROUPS; the parts
//     between are each one token, so shortestIsGroupSearch looks ahead for it.
//   - A comma after a path pattern may open the next <select graph match>
//     (area QRES) instead of another path pattern, since a select graph match
//     list and a path pattern list both separate with commas, and a select
//     graph match ends in a graph pattern. pathPatternAfterComma settles it
//     with at most four tokens past the comma, and only directly inside a
//     select graph match, the one place where a graph expression can follow
//     (bd gqlc-ie2fj.6.7.1). A word followed by MATCH, OPTIONAL or a period
//     opens a graph expression and its match statement, since no path
//     pattern opens that way: FROM g MATCH (n), h MATCH (m) is two matches.
//     A left paren, one token and a right paren are both a node pattern and
//     a parenthesized graph expression, as in FROM g MATCH (n), (h) MATCH
//     (m). There MATCH or OPTIONAL after the right paren decides it: nothing
//     in a <select statement> lets a match statement follow a graph pattern,
//     so the path pattern reading can never complete, and the select graph
//     match wins. Followed by anything else, (h) is a node pattern. A
//     parenthesized graph expression longer than one token, as in (s.h)
//     MATCH, is read as a path pattern and fails, because telling it apart
//     would take unbounded lookahead to the matching paren; written without
//     the parens, it parses. Past those, the comma goes on to a path pattern
//     whenever what follows can open one, and otherwise leaves the comma to
//     the select graph match list.
//
// ISO's left-recursive levels are read iteratively: a <path term> is read as
// a run of path factors, a <path concatenation> when there is more than one,
// and the |+| and | levels as runs of terms (ast/pat.go). Several productions
// are never reached by name from the dispatch, because the production they
// belong to cannot be known until after their shared prefix has been read:
// parseFullEdgePattern cannot know which of its seven directions it reads
// until it reaches the closing delimiter. Each such function still reads
// exactly its own production, through the same helper the dispatch uses.

// pathPrimaryOpeners are the symbols a <path primary> can open with: a node
// pattern's or a parenthesized path pattern expression's left paren, every edge
// pattern's first token, and the first token of each <simplified path pattern
// expression>, which is area LBLQ's.
var pathPrimaryOpeners = map[string]bool{
	"(": true,
	// full edge patterns
	"<-[": true, "~[": true, "-[": true, "<~[": true,
	// abbreviated edge patterns
	"<-": true, "~": true, "->": true, "<~": true, "~>": true, "<->": true, "-": true,
	// simplified path pattern expressions
	"<-/": true, "~/": true, "-/": true, "<~/": true,
}

// simplifiedOpeners are the symbols a <simplified path pattern expression>
// opens with.
var simplifiedOpeners = map[string]bool{"<-/": true, "~/": true, "-/": true, "<~/": true}

// abbreviatedEdges maps each <abbreviated edge pattern> token to its direction.
var abbreviatedEdges = map[string]ast.EdgeDirection{
	"<-":  ast.EdgePointingLeft,
	"~":   ast.EdgeUndirected,
	"->":  ast.EdgePointingRight,
	"<~":  ast.EdgeLeftOrUndirected,
	"~>":  ast.EdgeUndirectedOrRight,
	"<->": ast.EdgeLeftOrRight,
	"-":   ast.EdgeAnyDirection,
}

// edgeCloser is one way a full edge pattern can close after its opener, and
// the direction that makes it.
type edgeCloser struct {
	symbol    string
	direction ast.EdgeDirection
}

// fullEdges maps each full edge pattern opener to the closers it pairs with.
var fullEdges = map[string][]edgeCloser{
	"<-[": {{"]-", ast.EdgePointingLeft}, {"]->", ast.EdgeLeftOrRight}},
	"~[":  {{"]~", ast.EdgeUndirected}, {"]~>", ast.EdgeUndirectedOrRight}},
	"-[":  {{"]->", ast.EdgePointingRight}, {"]-", ast.EdgeAnyDirection}},
	"<~[": {{"]~", ast.EdgeLeftOrUndirected}},
}

// pathModes maps each <path mode> keyword to its node's value.
var pathModes = map[string]ast.PathModeKeyword{
	"WALK": ast.PathModeWalk, "TRAIL": ast.PathModeTrail,
	"SIMPLE": ast.PathModeSimple, "ACYCLIC": ast.PathModeAcyclic,
}

// isRegularWord reports whether t is a word that is not reserved, so a
// <regular identifier>.
func isRegularWord(t token) bool { return t.kind == tokWord && !isReserved(t.text) }

// isPathMode reports whether t is a <path mode> keyword.
func isPathMode(t token) bool {
	_, ok := pathModes[operatorName(t)]
	return ok && t.kind == tokWord
}

// isPathOrPaths reports whether t is PATH or PATHS.
func isPathOrPaths(t token) bool { return isKeyword(t, "PATH") || isKeyword(t, "PATHS") }

// isPathPrimaryOpener reports whether t can open a <path primary>.
func isPathPrimaryOpener(t token) bool { return t.kind == tokSymbol && pathPrimaryOpeners[t.text] }

// isNonNegativeIntegerSpecification reports whether t is a <non-negative
// integer specification>: an <unsigned integer>, or a <dynamic parameter
// specification>, which is a <general parameter reference>. Each is one token.
func isNonNegativeIntegerSpecification(t token) bool {
	return t.kind == tokInteger || t.kind == tokGeneralParameter
}

// atVariableDeclaration reports whether a word and = come next: a <path
// variable declaration> or a <subpath variable declaration>.
func (p *parser) atVariableDeclaration() bool {
	return isRegularWord(p.tok()) && p.peekSymbol(1, "=")
}

// parseGraphPattern parses a <graph pattern>. Areas PRED and QRES call it.
//
// REPEATABLE and DIFFERENT are non-reserved, so either could be a path
// variable (DIFFERENT = (a)); each opens a match mode only when the keyword
// that has to follow it does.
func (p *parser) parseGraphPattern() (*ast.GraphPattern, error) {
	n := &ast.GraphPattern{Pos: p.pos()}
	if p.atMatchMode() {
		m, err := p.parseMatchMode()
		if err != nil {
			return nil, err
		}
		n.MatchMode = m
	}
	var err error
	if n.Paths, err = p.parsePathPatternList(); err != nil {
		return nil, err
	}
	if p.atKeyword("KEEP") {
		if n.Keep, err = p.parseKeepClause(); err != nil {
			return nil, err
		}
	}
	if p.atKeyword("WHERE") {
		if n.Where, err = p.parseGraphPatternWhereClause(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

func (p *parser) atMatchMode() bool {
	switch {
	case p.atKeyword("REPEATABLE"):
		return p.peekKeyword(1, "ELEMENT") || p.peekKeyword(1, "ELEMENTS")
	case p.atKeyword("DIFFERENT"):
		return p.peekKeyword(1, "EDGE") || p.peekKeyword(1, "RELATIONSHIP") ||
			p.peekKeyword(1, "EDGES") || p.peekKeyword(1, "RELATIONSHIPS")
	}
	return false
}

// parseMatchMode parses a <match mode>.
func (p *parser) parseMatchMode() (ast.MatchMode, error) {
	switch {
	case p.atKeyword("REPEATABLE"):
		return widen[ast.MatchMode](p.parseRepeatableElementsMatchMode())
	case p.atKeyword("DIFFERENT"):
		return widen[ast.MatchMode](p.parseDifferentEdgesMatchMode())
	}
	return nil, p.unexpected("REPEATABLE", "DIFFERENT")
}

// parseRepeatableElementsMatchMode parses a <repeatable elements match mode>.
func (p *parser) parseRepeatableElementsMatchMode() (*ast.RepeatableElementsMatchMode, error) {
	t, err := p.expectKeyword("REPEATABLE")
	if err != nil {
		return nil, err
	}
	e, err := p.parseElementBindingsOrElements()
	if err != nil {
		return nil, err
	}
	return &ast.RepeatableElementsMatchMode{Pos: t.pos, Elements: e}, nil
}

// parseDifferentEdgesMatchMode parses a <different edges match mode>.
func (p *parser) parseDifferentEdgesMatchMode() (*ast.DifferentEdgesMatchMode, error) {
	t, err := p.expectKeyword("DIFFERENT")
	if err != nil {
		return nil, err
	}
	e, err := p.parseEdgeBindingsOrEdges()
	if err != nil {
		return nil, err
	}
	return &ast.DifferentEdgesMatchMode{Pos: t.pos, Edges: e}, nil
}

// acceptBindings consumes the optional BINDINGS after ELEMENT or an <edge
// synonym>, and reports whether it did. BINDINGS is non-reserved, so it may be
// the path variable of the path pattern that follows, as in REPEATABLE
// ELEMENT BINDINGS = (a); followed by =, it is that variable and is left alone.
func (p *parser) acceptBindings() bool {
	if p.atKeyword("BINDINGS") && !p.peekSymbol(1, "=") {
		p.next()
		return true
	}
	return false
}

// parseElementBindingsOrElements parses an <element bindings or elements>.
func (p *parser) parseElementBindingsOrElements() (*ast.ElementBindingsOrElements, error) {
	n := &ast.ElementBindingsOrElements{Pos: p.pos()}
	switch {
	case p.acceptKeyword("ELEMENTS"):
		n.Elements = true
	case p.acceptKeyword("ELEMENT"):
		n.Bindings = p.acceptBindings()
	default:
		return nil, p.unexpected("ELEMENT", "ELEMENTS")
	}
	return n, nil
}

// parseEdgeBindingsOrEdges parses an <edge bindings or edges>. The <edges
// synonym> is a keyword the foundation owns; the <edge synonym> is area
// EDGE's production.
func (p *parser) parseEdgeBindingsOrEdges() (*ast.EdgeBindingsOrEdges, error) {
	n := &ast.EdgeBindingsOrEdges{Pos: p.pos()}
	switch {
	case p.atKeyword("EDGES") || p.atKeyword("RELATIONSHIPS"):
		n.EdgesSynonym = asciiUpper(p.next().text)
	case p.atKeyword("EDGE") || p.atKeyword("RELATIONSHIP"):
		s, err := p.parseEdgeSynonym()
		if err != nil {
			return nil, err
		}
		n.Synonym = s
		n.Bindings = p.acceptBindings()
	default:
		return nil, p.unexpected(production("edge synonym"), production("edges synonym"))
	}
	return n, nil
}

// parsePathPatternList parses a <path pattern list>.
func (p *parser) parsePathPatternList() (*ast.PathPatternList, error) {
	n := &ast.PathPatternList{Pos: p.pos()}
	for {
		pp, err := p.parsePathPattern()
		if err != nil {
			return nil, err
		}
		n.Patterns = append(n.Patterns, pp)
		if !p.atSymbol(",") || !p.pathPatternAfterComma() {
			return n, nil
		}
		p.next()
	}
}

// pathPatternAfterComma reports whether the comma at the current token goes on
// to another path pattern rather than to the next <select graph match> (the
// file comment says how it decides).
func (p *parser) pathPatternAfterComma() bool {
	if p.selectMatchDepth != p.depth+1 {
		return true
	}
	t := p.peek(1)
	switch {
	case isIdentifierToken(t) || t.kind == tokWord:
		return p.wordAfterCommaOpensPathPattern(t)
	case p.parenthesizedGraphAfterComma():
		return false
	}
	return isPathPrimaryOpener(t)
}

// wordAfterCommaOpensPathPattern reports whether t, the word after a comma,
// opens a path pattern: a path variable declaration or a path pattern prefix,
// and not a graph expression followed by MATCH, OPTIONAL or a period.
func (p *parser) wordAfterCommaOpensPathPattern(t token) bool {
	if p.peekKeyword(2, "MATCH") || p.peekKeyword(2, "OPTIONAL") || p.peekSymbol(2, ".") {
		return false
	}
	if isRegularWord(t) && p.peekSymbol(2, "=") {
		return true
	}
	return isPathPatternPrefixOpener(t)
}

// parenthesizedGraphAfterComma reports whether a left paren, one token that is
// not a symbol, a right paren, and MATCH or OPTIONAL follow a comma.
func (p *parser) parenthesizedGraphAfterComma() bool {
	return p.peekSymbol(1, "(") && p.peek(2).kind != tokSymbol && p.peekSymbol(3, ")") &&
		(p.peekKeyword(4, "MATCH") || p.peekKeyword(4, "OPTIONAL"))
}

// parsePathPattern parses a <path pattern>.
func (p *parser) parsePathPattern() (*ast.PathPattern, error) {
	n := &ast.PathPattern{Pos: p.pos()}
	var err error
	if p.atVariableDeclaration() {
		if n.Variable, err = p.parsePathVariableDeclaration(); err != nil {
			return nil, err
		}
	}
	if p.atPathPatternPrefix() {
		if n.Prefix, err = p.parsePathPatternPrefix(); err != nil {
			return nil, err
		}
	}
	if n.Expression, err = p.parsePathPatternExpression(); err != nil {
		return nil, err
	}
	return n, nil
}

// parsePathVariableDeclaration parses a <path variable declaration>.
func (p *parser) parsePathVariableDeclaration() (*ast.PathVariableDeclaration, error) {
	v, err := p.parsePathVariable()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol("="); err != nil {
		return nil, err
	}
	return &ast.PathVariableDeclaration{Pos: v.Pos, Variable: v}, nil
}

// parseKeepClause parses a <keep clause>.
func (p *parser) parseKeepClause() (*ast.KeepClause, error) {
	t, err := p.expectKeyword("KEEP")
	if err != nil {
		return nil, err
	}
	prefix, err := p.parsePathPatternPrefix()
	if err != nil {
		return nil, err
	}
	return &ast.KeepClause{Pos: t.pos, Prefix: prefix}, nil
}

// parseGraphPatternWhereClause parses a <graph pattern where clause>.
func (p *parser) parseGraphPatternWhereClause() (*ast.GraphPatternWhereClause, error) {
	pos, cond, err := p.whereClause()
	if err != nil {
		return nil, err
	}
	return &ast.GraphPatternWhereClause{Pos: pos, Condition: cond}, nil
}

// whereClause reads WHERE and a <search condition>: the body shared by the
// area's three where clauses.
func (p *parser) whereClause() (ast.Pos, ast.ValueExpression, error) {
	t, err := p.expectKeyword("WHERE")
	if err != nil {
		return ast.Pos{}, nil, err
	}
	cond, err := p.parseSearchCondition()
	if err != nil {
		return ast.Pos{}, nil, err
	}
	return t.pos, cond, nil
}

// atPathPatternPrefix reports whether a <path pattern prefix> opens here. Its
// keywords that are non-reserved (the path modes, SHORTEST) cannot be read as
// anything else where a prefix may stand, because a path pattern expression
// opens with a symbol.
func (p *parser) atPathPatternPrefix() bool { return isPathPatternPrefixOpener(p.tok()) }

// isPathPatternPrefixOpener reports whether t can open a <path pattern prefix>.
func isPathPatternPrefixOpener(t token) bool {
	return isPathMode(t) || isKeyword(t, "ALL") || isKeyword(t, "ANY") || isKeyword(t, "SHORTEST")
}

// parsePathPatternPrefix parses a <path pattern prefix>.
func (p *parser) parsePathPatternPrefix() (ast.PathPatternPrefix, error) {
	if isPathMode(p.tok()) {
		return widen[ast.PathPatternPrefix](p.parsePathModePrefix())
	}
	if p.atKeyword("ALL") || p.atKeyword("ANY") || p.atKeyword("SHORTEST") {
		return widen[ast.PathPatternPrefix](p.parsePathSearchPrefix())
	}
	return nil, p.unexpected(production("path mode prefix"), production("path search prefix"))
}

// parsePathModePrefix parses a <path mode prefix>.
func (p *parser) parsePathModePrefix() (*ast.PathModePrefix, error) {
	mode, err := p.parsePathMode()
	if err != nil {
		return nil, err
	}
	n := &ast.PathModePrefix{Pos: mode.Pos, Mode: mode}
	if isPathOrPaths(p.tok()) {
		if n.PathOrPaths, err = p.parsePathOrPaths(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// parsePathMode parses a <path mode>.
func (p *parser) parsePathMode() (*ast.PathMode, error) {
	t := p.tok()
	if !isPathMode(t) {
		return nil, p.unexpected(production("path mode"))
	}
	p.next()
	return &ast.PathMode{Pos: t.pos, Mode: pathModes[asciiUpper(t.text)]}, nil
}

// parsePathOrPaths parses a <path or paths>.
func (p *parser) parsePathOrPaths() (*ast.PathOrPaths, error) {
	t := p.tok()
	if !isPathOrPaths(t) {
		return nil, p.unexpected("PATH", "PATHS")
	}
	p.next()
	return &ast.PathOrPaths{Pos: t.pos, Paths: isKeyword(t, "PATHS")}, nil
}

// modeAndPathOrPaths reads the [ <path mode> ] [ <path or paths> ] tail that
// every path search ends with, or nearly ends with.
func (p *parser) modeAndPathOrPaths() (*ast.PathMode, *ast.PathOrPaths, error) {
	var (
		mode  *ast.PathMode
		paths *ast.PathOrPaths
		err   error
	)
	if isPathMode(p.tok()) {
		if mode, err = p.parsePathMode(); err != nil {
			return nil, nil, err
		}
	}
	if isPathOrPaths(p.tok()) {
		if paths, err = p.parsePathOrPaths(); err != nil {
			return nil, nil, err
		}
	}
	return mode, paths, nil
}

// parsePathSearchPrefix parses a <path search prefix>.
func (p *parser) parsePathSearchPrefix() (ast.PathSearchPrefix, error) {
	switch {
	case p.atKeyword("ALL") && !p.peekKeyword(1, "SHORTEST"):
		return widen[ast.PathSearchPrefix](p.parseAllPathSearch())
	case p.atKeyword("ANY") && !p.peekKeyword(1, "SHORTEST"):
		return widen[ast.PathSearchPrefix](p.parseAnyPathSearch())
	case p.atKeyword("ALL") || p.atKeyword("ANY") || p.atKeyword("SHORTEST"):
		return widen[ast.PathSearchPrefix](p.parseShortestPathSearch())
	}
	return nil, p.unexpected("ALL", "ANY", "SHORTEST")
}

// parseAllPathSearch parses an <all path search>.
func (p *parser) parseAllPathSearch() (*ast.AllPathSearch, error) {
	t, err := p.expectKeyword("ALL")
	if err != nil {
		return nil, err
	}
	mode, paths, err := p.modeAndPathOrPaths()
	if err != nil {
		return nil, err
	}
	return &ast.AllPathSearch{Pos: t.pos, Mode: mode, PathOrPaths: paths}, nil
}

// parseAnyPathSearch parses an <any path search>.
func (p *parser) parseAnyPathSearch() (*ast.AnyPathSearch, error) {
	t, err := p.expectKeyword("ANY")
	if err != nil {
		return nil, err
	}
	n := &ast.AnyPathSearch{Pos: t.pos}
	if isNonNegativeIntegerSpecification(p.tok()) {
		if n.NumberOfPaths, err = p.parseNumberOfPaths(); err != nil {
			return nil, err
		}
	}
	if n.Mode, n.PathOrPaths, err = p.modeAndPathOrPaths(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseNumberOfPaths parses a <number of paths>.
func (p *parser) parseNumberOfPaths() (*ast.NumberOfPaths, error) {
	pos := p.pos()
	v, err := p.parseNonNegativeIntegerSpecification()
	if err != nil {
		return nil, err
	}
	return &ast.NumberOfPaths{Pos: pos, Value: v}, nil
}

// parseShortestPathSearch parses a <shortest path search>.
func (p *parser) parseShortestPathSearch() (ast.ShortestPathSearch, error) {
	switch {
	case p.atKeyword("ALL"):
		return widen[ast.ShortestPathSearch](p.parseAllShortestPathSearch())
	case p.atKeyword("ANY"):
		return widen[ast.ShortestPathSearch](p.parseAnyShortestPathSearch())
	case p.atKeyword("SHORTEST") && p.shortestIsGroupSearch():
		return widen[ast.ShortestPathSearch](p.parseCountedShortestGroupSearch())
	case p.atKeyword("SHORTEST"):
		return widen[ast.ShortestPathSearch](p.parseCountedShortestPathSearch())
	}
	return nil, p.unexpected("ALL", "ANY", "SHORTEST")
}

// shortestIsGroupSearch reports, at SHORTEST, whether a <counted shortest
// group search> follows rather than a <counted shortest path search>. The two
// share SHORTEST [ <count> ] [ <path mode> ] [ <path or paths> ], each part one
// token, and only the group search goes on to GROUP or GROUPS. Without a
// count, only the group search is possible, so it is taken, and reports the
// missing GROUP itself.
func (p *parser) shortestIsGroupSearch() bool {
	i := 1
	counted := isNonNegativeIntegerSpecification(p.peek(i))
	if counted {
		i++
	}
	if isPathMode(p.peek(i)) {
		i++
	}
	if isPathOrPaths(p.peek(i)) {
		i++
	}
	return !counted || isKeyword(p.peek(i), "GROUP") || isKeyword(p.peek(i), "GROUPS")
}

// parseAllShortestPathSearch parses an <all shortest path search>.
func (p *parser) parseAllShortestPathSearch() (*ast.AllShortestPathSearch, error) {
	t, err := p.expectKeywords("ALL", "SHORTEST")
	if err != nil {
		return nil, err
	}
	mode, paths, err := p.modeAndPathOrPaths()
	if err != nil {
		return nil, err
	}
	return &ast.AllShortestPathSearch{Pos: t.pos, Mode: mode, PathOrPaths: paths}, nil
}

// parseAnyShortestPathSearch parses an <any shortest path search>.
func (p *parser) parseAnyShortestPathSearch() (*ast.AnyShortestPathSearch, error) {
	t, err := p.expectKeywords("ANY", "SHORTEST")
	if err != nil {
		return nil, err
	}
	mode, paths, err := p.modeAndPathOrPaths()
	if err != nil {
		return nil, err
	}
	return &ast.AnyShortestPathSearch{Pos: t.pos, Mode: mode, PathOrPaths: paths}, nil
}

// parseCountedShortestPathSearch parses a <counted shortest path search>.
func (p *parser) parseCountedShortestPathSearch() (*ast.CountedShortestPathSearch, error) {
	t, err := p.expectKeyword("SHORTEST")
	if err != nil {
		return nil, err
	}
	if !isNonNegativeIntegerSpecification(p.tok()) {
		return nil, p.unexpected(production("number of paths"))
	}
	n := &ast.CountedShortestPathSearch{Pos: t.pos}
	if n.NumberOfPaths, err = p.parseNumberOfPaths(); err != nil {
		return nil, err
	}
	if n.Mode, n.PathOrPaths, err = p.modeAndPathOrPaths(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseCountedShortestGroupSearch parses a <counted shortest group search>.
func (p *parser) parseCountedShortestGroupSearch() (*ast.CountedShortestGroupSearch, error) {
	t, err := p.expectKeyword("SHORTEST")
	if err != nil {
		return nil, err
	}
	n := &ast.CountedShortestGroupSearch{Pos: t.pos}
	if isNonNegativeIntegerSpecification(p.tok()) {
		if n.NumberOfGroups, err = p.parseNumberOfGroups(); err != nil {
			return nil, err
		}
	}
	if n.Mode, n.PathOrPaths, err = p.modeAndPathOrPaths(); err != nil {
		return nil, err
	}
	// What could have come instead of the token that is not GROUP: each
	// optional part drops out once it, or a part after it, has been read.
	expected := []string{production("number of groups"), production("path mode"), "PATH", "PATHS", "GROUP", "GROUPS"}
	switch {
	case n.PathOrPaths != nil:
		expected = expected[4:]
	case n.Mode != nil:
		expected = expected[2:]
	case n.NumberOfGroups != nil:
		expected = expected[1:]
	}
	switch {
	case p.acceptKeyword("GROUPS"):
		n.Groups = true
	case p.acceptKeyword("GROUP"):
	default:
		return nil, p.unexpected(expected...)
	}
	return n, nil
}

// parseNumberOfGroups parses a <number of groups>.
func (p *parser) parseNumberOfGroups() (*ast.NumberOfGroups, error) {
	pos := p.pos()
	v, err := p.parseNonNegativeIntegerSpecification()
	if err != nil {
		return nil, err
	}
	return &ast.NumberOfGroups{Pos: pos, Value: v}, nil
}

// parsePathPatternExpression parses a <path pattern expression>: one path
// term, or a run of them joined by |+| or by |, which do not mix.
func (p *parser) parsePathPatternExpression() (ast.PathPatternExpression, error) {
	first, err := p.parsePathTerm()
	if err != nil {
		return nil, err
	}
	switch {
	case p.atSymbol("|+|"):
		return widen[ast.PathPatternExpression](p.multisetAlternationAfter(first))
	case p.atSymbol("|"):
		return widen[ast.PathPatternExpression](p.unionAfter(first))
	}
	return first, nil
}

// parsePathMultisetAlternation parses a <path multiset alternation>.
func (p *parser) parsePathMultisetAlternation() (*ast.PathMultisetAlternation, error) {
	first, err := p.parsePathTerm()
	if err != nil {
		return nil, err
	}
	if !p.atSymbol("|+|") {
		return nil, p.unexpected(quoteSymbol("|+|"))
	}
	return p.multisetAlternationAfter(first)
}

// multisetAlternationAfter reads the |+| <path term> pairs, one or more, that
// follow first.
func (p *parser) multisetAlternationAfter(first *ast.PathTerm) (*ast.PathMultisetAlternation, error) {
	terms, err := p.termsAfter(first, true)
	if err != nil {
		return nil, err
	}
	return &ast.PathMultisetAlternation{Pos: first.Pos, Terms: terms}, nil
}

// parsePathPatternUnion parses a <path pattern union>.
func (p *parser) parsePathPatternUnion() (*ast.PathPatternUnion, error) {
	first, err := p.parsePathTerm()
	if err != nil {
		return nil, err
	}
	if !p.atSymbol("|") {
		return nil, p.unexpected(quoteSymbol("|"))
	}
	return p.unionAfter(first)
}

// unionAfter reads the | <path term> pairs, one or more, that follow first.
func (p *parser) unionAfter(first *ast.PathTerm) (*ast.PathPatternUnion, error) {
	terms, err := p.termsAfter(first, false)
	if err != nil {
		return nil, err
	}
	return &ast.PathPatternUnion{Pos: first.Pos, Terms: terms}, nil
}

// termsAfter reads the <path term>s after first while their operator follows:
// |+| when multiset is set, and | otherwise. ISO gives the two operators no
// precedence over each other, so the other one may not follow: it is refused
// where it stands.
func (p *parser) termsAfter(first *ast.PathTerm, multiset bool) ([]*ast.PathTerm, error) {
	op, other := "|", "|+|"
	if multiset {
		op, other = other, op
	}
	terms := []*ast.PathTerm{first}
	for p.acceptPathTermOperator(multiset) {
		t, err := p.parsePathTerm()
		if err != nil {
			return nil, err
		}
		terms = append(terms, t)
	}
	if p.atSymbol(other) {
		return nil, p.unexpected(quoteSymbol(op))
	}
	return terms, nil
}

// acceptPathTermOperator consumes |+| when multiset is set, | otherwise, and
// reports whether it did.
func (p *parser) acceptPathTermOperator(multiset bool) bool {
	if multiset {
		return p.acceptSymbol("|+|")
	}
	return p.acceptSymbol("|")
}

// parsePathTerm parses a <path term>: path factors, as many as follow one
// another.
func (p *parser) parsePathTerm() (*ast.PathTerm, error) {
	f, err := p.parsePathFactor()
	if err != nil {
		return nil, err
	}
	return p.factorsAfter(f)
}

// parsePathConcatenation parses a <path concatenation>: a path term of two
// factors or more.
func (p *parser) parsePathConcatenation() (*ast.PathTerm, error) {
	f, err := p.parsePathFactor()
	if err != nil {
		return nil, err
	}
	if !isPathPrimaryOpener(p.tok()) {
		return nil, p.unexpected(production("path factor"))
	}
	return p.factorsAfter(f)
}

// factorsAfter reads the path factors that follow first, if any.
func (p *parser) factorsAfter(first *ast.PathFactor) (*ast.PathTerm, error) {
	n := &ast.PathTerm{Pos: first.Pos, Factors: []*ast.PathFactor{first}}
	for isPathPrimaryOpener(p.tok()) {
		f, err := p.parsePathFactor()
		if err != nil {
			return nil, err
		}
		n.Factors = append(n.Factors, f)
	}
	return n, nil
}

// atGraphPatternQuantifier reports whether a <graph pattern quantifier>, area
// LBLQ's, opens here: *, + or a left brace.
func (p *parser) atGraphPatternQuantifier() bool {
	return p.atSymbol("*") || p.atSymbol("+") || p.atSymbol("{")
}

// parsePathFactor parses a <path factor>.
func (p *parser) parsePathFactor() (*ast.PathFactor, error) {
	primary, err := p.parsePathPrimary()
	if err != nil {
		return nil, err
	}
	n := &ast.PathFactor{Pos: primary.Position(), Primary: primary}
	switch {
	case p.atSymbol("?"):
		p.next()
		n.Questioned = true
	case p.atGraphPatternQuantifier():
		if n.Quantifier, err = p.parseGraphPatternQuantifier(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// parseQuantifiedPathPrimary parses a <quantified path primary>.
func (p *parser) parseQuantifiedPathPrimary() (*ast.PathFactor, error) {
	primary, err := p.parsePathPrimary()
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
	return &ast.PathFactor{Pos: primary.Position(), Primary: primary, Quantifier: q}, nil
}

// parseQuestionedPathPrimary parses a <questioned path primary>.
func (p *parser) parseQuestionedPathPrimary() (*ast.PathFactor, error) {
	primary, err := p.parsePathPrimary()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol("?"); err != nil {
		return nil, err
	}
	return &ast.PathFactor{Pos: primary.Position(), Primary: primary, Questioned: true}, nil
}

// parsePathPrimary parses a <path primary>.
func (p *parser) parsePathPrimary() (ast.PathPrimary, error) {
	t := p.tok()
	switch {
	case isSymbol(t, "(") && p.atParenthesizedPathPatternExpression():
		return widen[ast.PathPrimary](p.parseParenthesizedPathPatternExpression())
	case t.kind == tokSymbol && simplifiedOpeners[t.text]:
		return widen[ast.PathPrimary](p.parseSimplifiedPathPatternExpression())
	case isPathPrimaryOpener(t):
		return widen[ast.PathPrimary](p.parseElementPattern())
	}
	return nil, p.unexpected(production("path primary"))
}

// atParenthesizedPathPatternExpression reports, at a left paren, whether it
// opens a <parenthesized path pattern expression> rather than a <node
// pattern>. Inside a node pattern's parens stands an element pattern filler,
// whose first token is a word, IS, a colon, WHERE, a left brace, or the right
// paren. So the left paren opens a parenthesized path pattern expression when
// the token after it opens a path primary, or is a word followed by = (a
// subpath variable declaration), or is a path mode followed by PATH, PATHS or
// a path primary (a path mode prefix). In (WALK) and (WALK IS L), WALK is an
// element variable.
func (p *parser) atParenthesizedPathPatternExpression() bool {
	next := p.peek(1)
	switch {
	case isPathPrimaryOpener(next):
		return true
	case isRegularWord(next) && p.peekSymbol(2, "="):
		return true
	case isPathMode(next):
		after := p.peek(2)
		return isPathOrPaths(after) || isPathPrimaryOpener(after)
	}
	return false
}

// parseElementPattern parses an <element pattern>.
func (p *parser) parseElementPattern() (ast.ElementPattern, error) {
	if p.atSymbol("(") {
		return widen[ast.ElementPattern](p.parseNodePattern())
	}
	return widen[ast.ElementPattern](p.parseEdgePattern())
}

// parseNodePattern parses a <node pattern>.
func (p *parser) parseNodePattern() (*ast.NodePattern, error) {
	pos := p.pos()
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	filler, err := p.parseElementPatternFiller()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return &ast.NodePattern{Pos: pos, Filler: filler}, nil
}

// parseElementPatternFiller parses an <element pattern filler>. Every part is
// optional, so it may read nothing.
func (p *parser) parseElementPatternFiller() (*ast.ElementPatternFiller, error) {
	n := &ast.ElementPatternFiller{Pos: p.pos()}
	var err error
	if isRegularWord(p.tok()) {
		if n.Variable, err = p.parseElementVariableDeclaration(); err != nil {
			return nil, err
		}
	}
	if p.atKeyword("IS") || p.atSymbol(":") {
		if n.Label, err = p.parseIsLabelExpression(); err != nil {
			return nil, err
		}
	}
	if p.atKeyword("WHERE") || p.atSymbol("{") {
		if n.Predicate, err = p.parseElementPatternPredicate(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// parseElementVariableDeclaration parses an <element variable declaration>.
// TEMP is non-reserved, so it is the keyword only when an element variable
// follows it; alone, as in (TEMP), it is the variable. Area DML calls it.
func (p *parser) parseElementVariableDeclaration() (*ast.ElementVariableDeclaration, error) {
	n := &ast.ElementVariableDeclaration{Pos: p.pos()}
	if p.atKeyword("TEMP") && isRegularWord(p.peek(1)) {
		p.next()
		n.Temp = true
	}
	v, err := p.parseElementVariable()
	if err != nil {
		return nil, err
	}
	n.Variable = v
	return n, nil
}

// parseIsLabelExpression parses an <is label expression>. Its <is or colon>
// is area LABEL's production and its <label expression> area LBLQ's.
func (p *parser) parseIsLabelExpression() (*ast.IsLabelExpression, error) {
	pos := p.pos()
	isOrColon, err := p.parseIsOrColon()
	if err != nil {
		return nil, err
	}
	label, err := p.parseLabelExpression()
	if err != nil {
		return nil, err
	}
	return &ast.IsLabelExpression{Pos: pos, IsOrColon: isOrColon, Label: label}, nil
}

// parseElementPatternPredicate parses an <element pattern predicate>.
func (p *parser) parseElementPatternPredicate() (ast.ElementPatternPredicate, error) {
	switch {
	case p.atKeyword("WHERE"):
		return widen[ast.ElementPatternPredicate](p.parseElementPatternWhereClause())
	case p.atSymbol("{"):
		return widen[ast.ElementPatternPredicate](p.parseElementPropertySpecification())
	}
	return nil, p.unexpected("WHERE", quoteSymbol("{"))
}

// parseElementPatternWhereClause parses an <element pattern where clause>.
func (p *parser) parseElementPatternWhereClause() (*ast.ElementPatternWhereClause, error) {
	pos, cond, err := p.whereClause()
	if err != nil {
		return nil, err
	}
	return &ast.ElementPatternWhereClause{Pos: pos, Condition: cond}, nil
}

// parseElementPropertySpecification parses an <element property
// specification>. Area DML calls it.
func (p *parser) parseElementPropertySpecification() (*ast.ElementPropertySpecification, error) {
	pos := p.pos()
	if err := p.openBracket("{"); err != nil {
		return nil, err
	}
	pairs, err := p.parsePropertyKeyValuePairList()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return &ast.ElementPropertySpecification{Pos: pos, Pairs: pairs}, nil
}

// parsePropertyKeyValuePairList parses a <property key value pair list>. Area
// DML calls it.
func (p *parser) parsePropertyKeyValuePairList() (*ast.PropertyKeyValuePairList, error) {
	n := &ast.PropertyKeyValuePairList{Pos: p.pos()}
	for {
		pair, err := p.parsePropertyKeyValuePair()
		if err != nil {
			return nil, err
		}
		n.Pairs = append(n.Pairs, pair)
		if !p.acceptSymbol(",") {
			return n, nil
		}
	}
}

// parsePropertyKeyValuePair parses a <property key value pair>.
func (p *parser) parsePropertyKeyValuePair() (*ast.PropertyKeyValuePair, error) {
	name, err := p.parsePropertyName()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol(":"); err != nil {
		return nil, err
	}
	v, err := p.parseValueExpression()
	if err != nil {
		return nil, err
	}
	return &ast.PropertyKeyValuePair{Pos: name.Pos, Name: name, Value: v}, nil
}

// parseEdgePattern parses an <edge pattern>.
func (p *parser) parseEdgePattern() (ast.EdgePattern, error) {
	t := p.tok()
	if t.kind == tokSymbol {
		if _, ok := fullEdges[t.text]; ok {
			return widen[ast.EdgePattern](p.parseFullEdgePattern())
		}
		if _, ok := abbreviatedEdges[t.text]; ok {
			return widen[ast.EdgePattern](p.parseAbbreviatedEdgePattern())
		}
	}
	return nil, p.unexpected(production("edge pattern"))
}

// parseFullEdgePattern parses a <full edge pattern>. Its opener narrows the
// direction to one or two, and its closer settles it.
func (p *parser) parseFullEdgePattern() (*ast.FullEdgePattern, error) {
	t := p.tok()
	closers, ok := fullEdges[t.text]
	if t.kind != tokSymbol || !ok {
		return nil, p.unexpected(production("full edge pattern"))
	}
	return p.fullEdge(t.text, closers...)
}

// fullEdge reads a full edge pattern that opens with opener and closes with
// one of closers, which gives its direction. The two delimiters are a bracket
// pair for MaxDepth.
func (p *parser) fullEdge(opener string, closers ...edgeCloser) (*ast.FullEdgePattern, error) {
	pos := p.pos()
	if err := p.openBracket(opener); err != nil {
		return nil, err
	}
	filler, err := p.parseElementPatternFiller()
	if err != nil {
		return nil, err
	}
	expected := make([]string, len(closers))
	for i, c := range closers {
		if p.atSymbol(c.symbol) {
			if err := p.closeBracket(c.symbol); err != nil {
				return nil, err
			}
			return &ast.FullEdgePattern{Pos: pos, Direction: c.direction, Filler: filler}, nil
		}
		expected[i] = quoteSymbol(c.symbol)
	}
	return nil, p.unexpected(expected...)
}

// parseFullEdgePointingLeft parses a <full edge pointing left>.
func (p *parser) parseFullEdgePointingLeft() (*ast.FullEdgePattern, error) {
	return p.fullEdge("<-[", edgeCloser{"]-", ast.EdgePointingLeft})
}

// parseFullEdgeUndirected parses a <full edge undirected>.
func (p *parser) parseFullEdgeUndirected() (*ast.FullEdgePattern, error) {
	return p.fullEdge("~[", edgeCloser{"]~", ast.EdgeUndirected})
}

// parseFullEdgePointingRight parses a <full edge pointing right>.
func (p *parser) parseFullEdgePointingRight() (*ast.FullEdgePattern, error) {
	return p.fullEdge("-[", edgeCloser{"]->", ast.EdgePointingRight})
}

// parseFullEdgeLeftOrUndirected parses a <full edge left or undirected>.
func (p *parser) parseFullEdgeLeftOrUndirected() (*ast.FullEdgePattern, error) {
	return p.fullEdge("<~[", edgeCloser{"]~", ast.EdgeLeftOrUndirected})
}

// parseFullEdgeUndirectedOrRight parses a <full edge undirected or right>.
func (p *parser) parseFullEdgeUndirectedOrRight() (*ast.FullEdgePattern, error) {
	return p.fullEdge("~[", edgeCloser{"]~>", ast.EdgeUndirectedOrRight})
}

// parseFullEdgeLeftOrRight parses a <full edge left or right>.
func (p *parser) parseFullEdgeLeftOrRight() (*ast.FullEdgePattern, error) {
	return p.fullEdge("<-[", edgeCloser{"]->", ast.EdgeLeftOrRight})
}

// parseFullEdgeAnyDirection parses a <full edge any direction>.
func (p *parser) parseFullEdgeAnyDirection() (*ast.FullEdgePattern, error) {
	return p.fullEdge("-[", edgeCloser{"]-", ast.EdgeAnyDirection})
}

// parseAbbreviatedEdgePattern parses an <abbreviated edge pattern>.
func (p *parser) parseAbbreviatedEdgePattern() (*ast.AbbreviatedEdgePattern, error) {
	t := p.tok()
	d, ok := abbreviatedEdges[t.text]
	if t.kind != tokSymbol || !ok {
		return nil, p.unexpected(production("abbreviated edge pattern"))
	}
	p.next()
	return &ast.AbbreviatedEdgePattern{Pos: t.pos, Direction: d}, nil
}

// parseParenthesizedPathPatternExpression parses a <parenthesized path pattern
// expression>.
func (p *parser) parseParenthesizedPathPatternExpression() (*ast.ParenthesizedPathPatternExpression, error) {
	n := &ast.ParenthesizedPathPatternExpression{Pos: p.pos()}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	var err error
	if p.atVariableDeclaration() {
		if n.Subpath, err = p.parseSubpathVariableDeclaration(); err != nil {
			return nil, err
		}
	}
	if isPathMode(p.tok()) {
		if n.Mode, err = p.parsePathModePrefix(); err != nil {
			return nil, err
		}
	}
	if n.Expression, err = p.parsePathPatternExpression(); err != nil {
		return nil, err
	}
	if p.atKeyword("WHERE") {
		if n.Where, err = p.parseParenthesizedPathPatternWhereClause(); err != nil {
			return nil, err
		}
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return n, nil
}

// parseSubpathVariableDeclaration parses a <subpath variable declaration>.
func (p *parser) parseSubpathVariableDeclaration() (*ast.SubpathVariableDeclaration, error) {
	v, err := p.parseSubpathVariable()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol("="); err != nil {
		return nil, err
	}
	return &ast.SubpathVariableDeclaration{Pos: v.Pos, Variable: v}, nil
}

// parseParenthesizedPathPatternWhereClause parses a <parenthesized path pattern
// where clause>.
func (p *parser) parseParenthesizedPathPatternWhereClause() (*ast.ParenthesizedPathPatternWhereClause, error) {
	pos, cond, err := p.whereClause()
	if err != nil {
		return nil, err
	}
	return &ast.ParenthesizedPathPatternWhereClause{Pos: pos, Condition: cond}, nil
}
