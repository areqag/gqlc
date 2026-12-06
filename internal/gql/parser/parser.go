package parser

import (
	"fmt"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// ParseProgram parses src as one <GQL-program> and returns its tree. A schema
// file is a program too: its graph type statements are catalog-modifying
// statements in it, so the schema layer reads them off this tree.
//
// The error, when there is one, is the first the parse meets in source order:
// a *SyntaxError, possibly carrying one of this package's sentinels in Err, or
// an ErrUnimplemented naming the ISO production the input reached before its
// parse function was written. An Option that is out of range is an error
// before anything is parsed.
func ParseProgram(src []byte, opts ...Option) (*ast.GQLProgram, error) {
	p, err := newParser(src, opts)
	if err != nil {
		return nil, err
	}
	prog, err := p.parseGQLProgram()
	if err = p.finish(err); err != nil {
		return nil, err
	}
	return prog, nil
}

// parser is the state of one parse: a cursor over the tokens, and the nesting
// depth that enforces MaxDepth.
//
// Parse functions are methods named after the ISO production they implement,
// parse then the production's name with each word capitalised (doc.go). Each
// one starts at the current token, consumes exactly its production, and returns
// its node, or nil and an error.
type parser struct {
	lx  *lexer
	cfg config

	// buf holds the tokens read ahead; buf[0] is the current token.
	buf []token
	// prev is the last token consumed.
	prev token
	// err is the first lexical error. Once it is set the cursor reports end of
	// input, so whatever production is running fails, and finish returns err in
	// place of that failure.
	err error

	// depth is how many levels of nesting the productions have opened
	// (openBracket, descend).
	depth int

	// selectMatchDepth is one more than the depth at which a <select graph
	// match> reads its <match statement>, and 0 outside one. Area QRES keeps
	// it (qres.go): at that depth, a comma after a <graph pattern yield item>
	// may open the next select graph match rather than another item.
	selectMatchDepth int

	// parenStart maps an expression read in parentheses to the position of
	// its outermost left parenthesis. The parentheses have no node
	// (parenthesizedPrimary), so this is how a node built on the expression
	// finds its first token (startOf), and how a rule tells (a) from a.
	parenStart map[ast.ValueExpression]ast.Pos

	// queryInBraces holds queryStatementInBraces's answer for each bracket its
	// scans have closed, or reached the end of input in, by the offset of the
	// bracket. Area PRED keeps it (pred.go), so a nested EXISTS reads no text
	// an enclosing one has scanned.
	queryInBraces map[int]bool

	// peeks counts calls to peek, for tests that hold a lookahead to a bounded
	// number of looks per token.
	peeks int
}

func newParser(src []byte, opts []Option) (*parser, error) {
	cfg, err := newConfig(opts)
	if err != nil {
		return nil, err
	}
	return &parser{lx: newLexer(src), cfg: cfg}, nil
}

// finish returns the error a parse ends with: the sticky lexical error when
// there is one, which is what made the running production fail, else err.
func (p *parser) finish(err error) error {
	if p.err != nil {
		return p.err
	}
	return err
}

// peek returns the token n places past the current one, reading ahead as
// needed; peek(0) is the current token.
//
// A lexical error is an ordinary token while it is only looked at ahead, and
// matches nothing. Once it is the current token, the parse has reached it: it
// becomes the parse's error, and the cursor reports end of input from then on.
func (p *parser) peek(n int) token {
	p.peeks++
	for len(p.buf) <= n {
		p.buf = append(p.buf, p.lx.next())
	}
	if p.buf[0].kind == tokError {
		p.fail(p.buf[0].err)
	}
	if p.err != nil {
		return token{kind: tokEOF, pos: p.buf[0].pos}
	}
	return p.buf[n]
}

// tok returns the current token.
func (p *parser) tok() token { return p.peek(0) }

// pos returns the position of the current token.
func (p *parser) pos() ast.Pos { return p.tok().pos }

// fail records err as the parse's error, unless one is recorded already.
func (p *parser) fail(err error) {
	if p.err == nil {
		p.err = err
	}
}

// next consumes the current token and returns it. It never consumes end of
// input, and it refuses a bracket token, by a panic, since only a programming
// error reaches it: a bracket is consumed by openBracket or closeBracket alone,
// so MaxDepth sees every one (bd gqlc-ie2fj.2.15). expectSymbol and
// acceptSymbol consume through next, so they refuse a bracket too.
func (p *parser) next() token {
	if t := p.tok(); t.kind == tokSymbol && bracketTokens[t.text] {
		panic(fmt.Sprintf("parser: next at the bracket %q at %s: a production consumes a bracket with openBracket or closeBracket (doc.go)", t.text, t.pos))
	}
	return p.consume()
}

// consume consumes the current token and returns it, whatever it is, but never
// end of input. Only next, openBracket and closeBracket call it: the gate
// refuses a call to it, or a write to buf, outside this file (bd
// gqlc-ie2fj.2.17).
func (p *parser) consume() token {
	t := p.tok()
	if t.kind == tokEOF {
		return t
	}
	p.buf = p.buf[1:]
	p.prev = t
	return t
}

// bracketTokens are the tokens only openBracket and closeBracket consume: every
// ISO token that opens or closes a nesting construct. < and > are not among
// them: they are comparison operators as often as brackets, so the expression
// engine consumes them with next, and a production that takes one as a bracket
// counts it with descend and ascend (doc.go).
var bracketTokens = map[string]bool{
	"(": true, ")": true, "[": true, "]": true, "{": true, "}": true,
	"-[": true, "~[": true, "<-[": true, "<~[": true,
	"]-": true, "]~": true, "]->": true, "]~>": true,
	"-/": true, "~/": true, "<-/": true, "<~/": true,
	"/-": true, "/~": true, "/->": true, "/~>": true,
}

// openBracket consumes the opening bracket sym, such as ( or -[, and counts
// one level of nesting for MaxDepth, which closeBracket gives back. A node that
// starts at the bracket takes p.pos() before the call. The
// production that opens a bracket closes it: the cursor counts nothing, so a <
// that is a comparison operator is never mistaken for one (bd gqlc-ie2fj.2.1,
// review finding 1).
func (p *parser) openBracket(sym string) error {
	if !p.atSymbol(sym) {
		return p.unexpected(quoteSymbol(sym))
	}
	return p.descend(p.consume())
}

// closeBracket consumes the closing bracket sym of a bracket openBracket
// opened, such as ) or ]->, and gives its level of nesting back.
func (p *parser) closeBracket(sym string) error {
	if !p.atSymbol(sym) {
		return p.unexpected(quoteSymbol(sym))
	}
	p.consume()
	p.ascend()
	return nil
}

// descend counts one level of nesting at t, for recursion the grammar opens
// without a bracket, and fails with ErrTooDeep at t past MaxDepth. ascend
// gives the level back.
func (p *parser) descend(t token) error {
	p.depth++
	if p.depth > p.cfg.maxDepth {
		return &SyntaxError{Pos: t.pos, Found: t.describe(), Err: ErrTooDeep}
	}
	return nil
}

// ascend gives back a level of nesting descend counted. Giving back a level
// nothing counted is a programming error, a production closing what it did not
// open, and it panics: a depth below 0 would buy nesting past MaxDepth (bd
// gqlc-ie2fj.2.17).
func (p *parser) ascend() {
	if p.depth <= 0 {
		panic(fmt.Sprintf("parser: ascend at depth %d at %s: a production gave back a level it did not count", p.depth, p.pos()))
	}
	p.depth--
}

// pathRun counts the separators of one path for MaxPathLength. A path
// production, such as <absolute directory path>, starts one with newPathRun and
// passes it each separator it consumes: only a path production counts, so a
// division or a property reference is never mistaken for a path.
type pathRun struct {
	p          *parser
	separators int
}

// newPathRun starts counting the separators of a path.
func (p *parser) newPathRun() *pathRun { return &pathRun{p: p} }

// separator counts the separator t, which the path production has consumed,
// and fails with ErrPathTooLong at t when the path then has more separators
// than MaxPathLength.
func (r *pathRun) separator(t token) error {
	r.separators++
	if r.separators > r.p.cfg.maxPathLength {
		return &SyntaxError{Pos: t.pos, Found: t.describe(), Err: ErrPathTooLong}
	}
	return nil
}

// atEOF reports whether the input is used up.
func (p *parser) atEOF() bool { return p.tok().kind == tokEOF }

// isKeyword reports whether t is the keyword kw, which must be upper case.
// Keywords match in any case.
func isKeyword(t token, kw string) bool {
	return t.kind == tokWord && len(t.text) == len(kw) && asciiUpper(t.text) == kw
}

// isSymbol reports whether t is the symbol sym.
func isSymbol(t token, sym string) bool {
	return t.kind == tokSymbol && t.text == sym
}

// atKeyword reports whether the current token is the keyword kw (upper case).
func (p *parser) atKeyword(kw string) bool { return isKeyword(p.tok(), kw) }

// peekKeyword reports whether the token n places ahead is the keyword kw.
func (p *parser) peekKeyword(n int, kw string) bool { return isKeyword(p.peek(n), kw) }

// atSymbol reports whether the current token is the symbol sym.
func (p *parser) atSymbol(sym string) bool { return isSymbol(p.tok(), sym) }

// peekSymbol reports whether the token n places ahead is the symbol sym.
func (p *parser) peekSymbol(n int, sym string) bool { return isSymbol(p.peek(n), sym) }

// acceptKeyword consumes the current token if it is the keyword kw, and reports
// whether it did.
func (p *parser) acceptKeyword(kw string) bool {
	if p.atKeyword(kw) {
		p.next()
		return true
	}
	return false
}

// acceptSymbol consumes the current token if it is the symbol sym, and reports
// whether it did.
func (p *parser) acceptSymbol(sym string) bool {
	if p.atSymbol(sym) {
		p.next()
		return true
	}
	return false
}

// acceptStandalone consumes the current token if it is the symbol sym, and
// reports whether it did, as acceptSymbol does; it says in addition that sym is
// a < or > that stands alone and nests nothing, which the gate's lint then does
// not take for a bracket.
//
// The decision (bd gqlc-ie2fj.2.16): ISO's <left angle bracket> and <right
// angle bracket> are not always brackets. In the <simplified override ...>
// productions, <simplified override left> has a < and no >, and <simplified
// override right> a > and no <; they nest nothing, since a <simplified
// secondary> nests only through parentheses, so openBracket or closeBracket
// there would unbalance the depth. The exception lives here, in the
// foundation's file, rather than in the area that met it, so the gate exempts
// one helper it owns instead of being blind to one in an area. acceptStandalone
// refuses every bracket token by a panic, whatever the current token, so it can
// never consume a bracket MaxDepth should count. TestAcceptStandalone pins it.
func (p *parser) acceptStandalone(sym string) bool {
	if bracketTokens[sym] {
		panic(fmt.Sprintf("parser: acceptStandalone(%q): a bracket nests, so a production consumes it with openBracket or closeBracket (doc.go)", sym))
	}
	return p.acceptSymbol(sym)
}

// expectKeyword consumes the keyword kw, or fails with a *SyntaxError that
// expects it.
func (p *parser) expectKeyword(kw string) (token, error) {
	if !p.atKeyword(kw) {
		return token{}, p.unexpected(kw)
	}
	return p.next(), nil
}

// expectKeywords consumes the keywords kws in order, as in NOT NULL, or fails
// at the first that is missing.
func (p *parser) expectKeywords(kws ...string) (token, error) {
	first := p.tok()
	for _, kw := range kws {
		if _, err := p.expectKeyword(kw); err != nil {
			return token{}, err
		}
	}
	return first, nil
}

// expectSymbol consumes the symbol sym, or fails with a *SyntaxError that
// expects it.
func (p *parser) expectSymbol(sym string) (token, error) {
	if !p.atSymbol(sym) {
		return token{}, p.unexpected(quoteSymbol(sym))
	}
	return p.next(), nil
}

// quoteSymbol renders a symbol for SyntaxError.Expected.
func quoteSymbol(sym string) string { return `"` + sym + `"` }

// production renders an ISO production name for SyntaxError.Expected.
func production(name string) string { return "<" + name + ">" }

// unexpected returns a *SyntaxError at the current token, which is not one of
// expected. Each entry is a keyword, a quoted symbol (quoteSymbol) or a
// production (production).
func (p *parser) unexpected(expected ...string) error {
	t := p.tok()
	return &SyntaxError{Pos: t.pos, Found: t.describe(), Expected: expected}
}

// unimplemented returns the ErrUnimplemented for the ISO production named name,
// at the current token. A stub returns it; so does a parse function for an
// alternative it does not parse yet. The production gate reads the names passed
// here (gate_test.go), so name must be a string literal spelling the production
// exactly as ISO does.
func (p *parser) unimplemented(name string) error { //nolint:unused // the stub protocol (doc.go): no production is absent once area QLIN lands, and a new one is stubbed with this first
	return ErrUnimplemented{Production: name, Pos: p.pos()}
}

// unexpectedAhead returns a *SyntaxError at the token n places ahead, as
// unexpected does at the current one. A lexical error ahead is returned as it
// is: every token before it is sound, so it is the first error in the input.
func (p *parser) unexpectedAhead(n int, expected ...string) error {
	t := p.peek(n)
	if t.kind == tokError {
		return t.err
	}
	return &SyntaxError{Pos: t.pos, Found: t.describe(), Expected: expected}
}

// widen returns the result of a parse function as the sealed interface I that
// its node implements, as in
//
//	return widen[ast.Statement](p.parseLinearCatalogModifyingStatement())
//
// Returning the concrete result straight through an interface result would
// turn a failed parse's nil pointer into a non-nil interface.
func widen[I ast.Node, N ast.Node](n N, err error) (I, error) {
	var zero I
	if err != nil {
		return zero, err
	}
	i, ok := any(n).(I)
	if !ok {
		panic(fmt.Sprintf("parser: %T does not implement %T", n, &zero))
	}
	return i, nil
}
