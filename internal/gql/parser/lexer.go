package parser

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// tokenKind classifies a token. Keywords are not kinds of their own: a keyword
// is a tokWord, matched case-insensitively by the parser (keywords.go), because
// whether a word is a keyword or a name depends on where it stands.
type tokenKind int

const (
	tokEOF tokenKind = iota
	// tokError is a lexical error, carried in err. The cursor turns it into the
	// parse's error once the parser reaches it (parser.go).
	tokError
	// tokWord is a word: <identifier start> then <identifier extend>s. It is a
	// <regular identifier> unless it is a reserved word, and a keyword wherever
	// the grammar names it.
	tokWord
	// tokDelimited is a <double quoted character sequence> or an <accent quoted
	// character sequence>: a <delimited identifier>, or a double-quoted
	// <character string literal>, which the grammar tells apart. value is what
	// it denotes, form says which quote delimited it, and noEscape says whether
	// a <no escape> preceded it, in which case its reverse solidi are ordinary
	// characters and value keeps them.
	tokDelimited
	// tokInteger is an <unsigned integer>, in base.
	tokInteger
	// tokNumber is any other <unsigned numeric literal>: one with a period, an
	// exponent or a suffix. text is the literal as written; area LIT reads its
	// structure.
	tokNumber
	// tokString is a single-quoted <character string literal>, with an @ before
	// it when it suppresses escapes. text is the literal as written; area LIT
	// decodes it. A double-quoted character string is a tokDelimited, because
	// it is spelled exactly as a double-quoted identifier is.
	tokString
	// tokByteString is a <byte string literal>: X, then quoted hex digits, in one
	// or more parts separated by separators. text is the literal as written;
	// area LIT reads its digits.
	tokByteString
	// tokSubstitutedParameter is a <substituted parameter reference>, $$ then a
	// <parameter name>, which ISO makes one token; value and form describe the
	// name.
	tokSubstitutedParameter
	// tokGeneralParameter is a <general parameter reference>, $ then a
	// <parameter name>; value and form describe the name.
	tokGeneralParameter
	// tokSymbol is a symbol, one of symbols; text is its spelling.
	tokSymbol
)

// token is one token of the source. text is always the source spelling.
type token struct {
	kind  tokenKind
	pos   ast.Pos
	text  string
	value string
	form  ast.IdentifierForm
	base  ast.IntegerBase
	err   error
	// noEscape marks a tokDelimited after a <no escape>.
	noEscape bool
}

// describe renders t for SyntaxError.Found.
func (t token) describe() string {
	if t.kind == tokEOF || t.kind == tokError {
		return "end of input"
	}
	return strconv.Quote(t.text)
}

// symbols are the delimiter tokens ISO spells with symbols only, longest first
// so that the first match is the longest. Every ISO delimiter token made of
// symbols is here, not only the ones graph-type DDL uses, so that the input
// splits into the tokens ISO says it has: `<>` is one token, not < then >.
var symbols = []string{
	// three
	"]->", "]~>", "<-[", "<~[", "<->", "<-/", "<~/", "/->", "/~>", "|+|",
	// two
	"]-", "]~", "<-", "<~", "<=", "<>", "->", "-[", "-/", "~[", "~>", "~/",
	"/-", "/~", "=>", ">=", "::", "..", "||",
	// one: the <GQL special character>s other than space, the quotes, @, $ and
	// _, which the lexer reads as parts of longer tokens.
	"&", "*", ":", "=", ",", "!", ">", "{", "[", "(", "<", "-", ".", "+", "?",
	"'", "\\", "}", "]", ")", "/", "|", "%", "~",
}

// Lexical errors that carry no exported sentinel. They classify a *SyntaxError
// for a reader, not for errors.Is.
var (
	errUnterminatedIdentifier = errors.New("delimited identifier is not closed on its line")
	errBadEscape              = errors.New("unrecognised escape in a delimited identifier")
	errUnterminatedQuoted     = errors.New("double-quoted sequence is not closed on its line")
	errBadQuotedEscape        = errors.New("unrecognised escape in a double-quoted sequence")
	errUnterminatedComment    = errors.New("bracketed comment is not closed")
	errBadCharacter           = errors.New("character cannot begin a token")
	errBadNumber              = errors.New("malformed numeric literal")
	errNumberSuffix           = errors.New("a numeric literal must be followed by a separator or a symbol")
	errUnterminatedString     = errors.New("string literal is not closed on its line")
	errBadParameter           = errors.New("parameter reference has no parameter name")
	errBadUTF8                = errors.New("source is not valid UTF-8")
)

// lexer splits source into tokens, one at a time, on demand. It stops at the
// first lexical error: after a tokError it returns only tokEOF.
type lexer struct {
	src    []byte
	off    int
	line   int
	col    int
	failed bool
}

func newLexer(src []byte) *lexer {
	return &lexer{src: src, line: 1, col: 1}
}

func (lx *lexer) pos() ast.Pos {
	return ast.Pos{Offset: lx.off, Line: lx.line, Column: lx.col}
}

// peekRune returns the rune at the cursor and its width, or utf8.RuneError and
// 0 at the end. An invalid byte decodes as utf8.RuneError with width 1.
func (lx *lexer) peekRune() (rune, int) {
	if lx.off >= len(lx.src) {
		return utf8.RuneError, 0
	}
	return utf8.DecodeRune(lx.src[lx.off:])
}

// peekByte returns the byte n bytes past the cursor, or 0 past the end.
func (lx *lexer) peekByte(n int) byte {
	if lx.off+n >= len(lx.src) {
		return 0
	}
	return lx.src[lx.off+n]
}

// advance moves past one rune of width w, keeping line and column.
func (lx *lexer) advance(r rune, w int) {
	lx.off += w
	if r == '\n' {
		lx.line++
		lx.col = 1
		return
	}
	lx.col++
}

// advanceBytes moves past n bytes that are all ASCII and none a newline.
func (lx *lexer) advanceBytes(n int) {
	lx.off += n
	lx.col += n
}

func (lx *lexer) fail(pos ast.Pos, found string, err error) token {
	lx.failed = true
	return token{kind: tokError, pos: pos, err: &SyntaxError{Pos: pos, Found: found, Err: err}}
}

// failBadByte fails at the cursor if the rune r of width w there is a byte that
// is not UTF-8, which the lexer refuses wherever it stands.
func (lx *lexer) failBadByte(r rune, w int) (token, bool) {
	if r == utf8.RuneError && w == 1 {
		return lx.fail(lx.pos(), strconv.Quote(string(lx.src[lx.off:lx.off+1])), errBadUTF8), true
	}
	return token{}, false
}

// next returns the next token.
func (lx *lexer) next() token {
	if lx.failed {
		return token{kind: tokEOF, pos: lx.pos()}
	}
	if t, failed := lx.skipSeparators(); failed {
		return t
	}
	start := lx.pos()
	r, w := lx.peekRune()
	if w == 0 {
		return token{kind: tokEOF, pos: start}
	}
	if t, failed := lx.failBadByte(r, w); failed {
		return t
	}
	return lx.token(start, r)
}

// token reads the token that opens with r, at start.
func (lx *lexer) token(start ast.Pos, r rune) token {
	switch {
	case isIdentifierStart(r):
		return lx.word(start)
	case r >= '0' && r <= '9', r == '.' && isDecimalDigit(lx.peekByte(1)):
		return lx.number(start)
	case r == '\'':
		return lx.quoted(start, true)
	case r == '"' || r == '`':
		return lx.delimited(start, start, true)
	case r == '@':
		return lx.commercialAt(start)
	case r == '$':
		return lx.parameter(start)
	}
	return lx.symbol(start, r)
}

// commercialAt reads an @: a symbol on its own, but a <no escape> before a
// quote. The quoted sequence after it is then read without escapes, whichever
// quote opens it: the grammar decides whether it is a string literal or a
// delimited identifier, and the identifier productions refuse it
// (ErrNoEscapeIdentifier).
func (lx *lexer) commercialAt(start ast.Pos) token {
	q := lx.peekByte(1)
	if q == '\'' {
		lx.advanceBytes(1)
		return lx.quoted(start, false)
	}
	if q == '"' || q == '`' {
		lx.advanceBytes(1)
		return lx.delimited(start, lx.pos(), false)
	}
	lx.advanceBytes(1)
	return token{kind: tokSymbol, pos: start, text: "@"}
}

// symbol reads the longest symbol at the cursor, whose first rune is r.
func (lx *lexer) symbol(start ast.Pos, r rune) token {
	for _, s := range symbols {
		if bytes.HasPrefix(lx.src[lx.off:], []byte(s)) {
			lx.advanceBytes(len(s))
			return token{kind: tokSymbol, pos: start, text: s}
		}
	}
	return lx.fail(start, strconv.Quote(string(r)), errBadCharacter)
}

// skipSeparators moves past whitespace and comments: a <separator>. It returns
// a tokError, and true, for a bracketed comment that is never closed.
func (lx *lexer) skipSeparators() (token, bool) {
	for {
		r, w := lx.peekRune()
		switch {
		case w == 0:
			return token{}, false
		case isWhitespace(r):
			lx.advance(r, w)
		case lx.atSimpleComment():
			if t, failed := lx.skipLine(); failed {
				return t, true
			}
		case r == '/' && lx.peekByte(1) == '*':
			if t, failed := lx.skipBracketedComment(); failed {
				return t, true
			}
		default:
			return token{}, false
		}
	}
}

// atSimpleComment reports whether a <simple comment introducer>, // or --, is
// at the cursor.
func (lx *lexer) atSimpleComment() bool {
	c := lx.peekByte(0)
	return (c == '/' || c == '-') && lx.peekByte(1) == c
}

// skipLine moves past a <simple comment> up to, not including, the line break
// that ends it. It returns a tokError, and true, at a byte that is not UTF-8.
func (lx *lexer) skipLine() (token, bool) {
	for {
		r, w := lx.peekRune()
		if w == 0 || isLineBreak(r) {
			return token{}, false
		}
		if t, failed := lx.failBadByte(r, w); failed {
			return t, true
		}
		lx.advance(r, w)
	}
}

func (lx *lexer) skipBracketedComment() (token, bool) {
	start := lx.pos()
	lx.advanceBytes(2)
	for {
		r, w := lx.peekRune()
		if w == 0 {
			return lx.fail(start, `"/*"`, errUnterminatedComment), true
		}
		if r == '*' && lx.peekByte(1) == '/' {
			lx.advanceBytes(2)
			return token{}, false
		}
		if t, failed := lx.failBadByte(r, w); failed {
			return t, true
		}
		lx.advance(r, w)
	}
}

// word reads a word: an <identifier start> then <identifier extend>s.
func (lx *lexer) word(start ast.Pos) token {
	from := lx.off
	lx.extendWhile(isIdentifierExtend)
	if lx.off == from+1 && (lx.src[from] == 'X' || lx.src[from] == 'x') && lx.peekByte(0) == '\'' {
		return lx.byteString(start)
	}
	return token{kind: tokWord, pos: start, text: string(lx.src[from:lx.off])}
}

// isLineBreak reports whether r ends a line.
func isLineBreak(r rune) bool { return r == '\n' || r == '\r' }

// extendWhile moves past runes while ok holds.
func (lx *lexer) extendWhile(ok func(rune) bool) {
	for {
		r, w := lx.peekRune()
		if w == 0 || !ok(r) {
			return
		}
		lx.advance(r, w)
	}
}

// number reads an <unsigned numeric literal>. An <unsigned integer> is a
// tokInteger: an <unsigned decimal integer>, or one of the prefixed forms 0x,
// 0o and 0b, whose prefixes are lower case. Digit groups may be separated by
// single underscores, and the prefixed forms may open with one. A decimal
// literal with a period, an exponent or a suffix M, F or D is a tokNumber,
// whose structure area LIT reads; any letter after the literal is an error.
func (lx *lexer) number(start ast.Pos) token {
	from := lx.off
	kind, base, ok := lx.numberBody()
	if !ok {
		return lx.fail(start, strconv.Quote(string(lx.src[from:lx.off])), errBadNumber)
	}
	if r, w := lx.peekRune(); w > 0 && isIdentifierExtend(r) {
		return lx.fail(lx.pos(), strconv.Quote(string(r)), errNumberSuffix)
	}
	return token{kind: kind, pos: start, text: string(lx.src[from:lx.off]), base: base}
}

// numberBody reads a numeric literal's characters, and reports its token kind,
// its base, and whether it is well formed.
func (lx *lexer) numberBody() (tokenKind, ast.IntegerBase, bool) {
	base, isDigit := lx.prefixedBase()
	if base != ast.Decimal {
		lx.advanceBytes(2)
		return tokInteger, base, lx.digitGroups(isDigit, true)
	}
	if lx.peekByte(0) != '.' && !lx.digitGroups(isDecimalDigit, false) {
		return tokInteger, base, false
	}
	kind, ok := lx.decimalTail()
	return kind, base, ok
}

// prefixedBase returns the base that a 0x, 0o or 0b at the cursor opens, and
// its digits, or ast.Decimal when none does.
func (lx *lexer) prefixedBase() (ast.IntegerBase, func(byte) bool) {
	if lx.peekByte(0) == '0' {
		switch lx.peekByte(1) {
		case 'x':
			return ast.Hexadecimal, isHexDigit
		case 'o':
			return ast.Octal, isOctalDigit
		case 'b':
			return ast.Binary, isBinaryDigit
		}
	}
	return ast.Decimal, isDecimalDigit
}

// digitGroups reads { [ _ ] digit }..., where leadingUnderscore says whether
// the first digit may have an underscore before it. It reports whether it read
// at least one digit and ended on one.
func (lx *lexer) digitGroups(isDigit func(byte) bool, leadingUnderscore bool) bool {
	read := false
	for {
		c := lx.peekByte(0)
		if c == '_' && (read || leadingUnderscore) && isDigit(lx.peekByte(1)) {
			lx.advanceBytes(2)
			read = true
			continue
		}
		if !isDigit(c) {
			break
		}
		lx.advanceBytes(1)
		read = true
	}
	return read && lx.peekByte(0) != '_'
}

// parameter reads a <substituted parameter reference> ($$ then a <parameter
// name>) or a <general parameter reference> ($ then one). A <parameter name>
// is a <separated identifier>: an <extended identifier>, which may open with a
// digit, or a <delimited identifier>.
func (lx *lexer) parameter(start ast.Pos) token {
	kind := tokGeneralParameter
	lx.advanceBytes(1)
	if lx.peekByte(0) == '$' {
		kind = tokSubstitutedParameter
		lx.advanceBytes(1)
	}
	from := start.Offset
	r, w := lx.peekRune()
	switch {
	case w > 0 && isIdentifierExtend(r):
		nameFrom := lx.off
		lx.extendWhile(isIdentifierExtend)
		name := string(lx.src[nameFrom:lx.off])
		return token{kind: kind, pos: start, text: string(lx.src[from:lx.off]), value: name, form: ast.ExtendedIdentifier}
	case r == '"' || r == '`':
		t := lx.delimited(start, lx.pos(), true)
		if t.kind == tokDelimited {
			t.kind = kind
		}
		return t
	}
	return lx.fail(start, strconv.Quote(string(lx.src[from:lx.off])), errBadParameter)
}

// delimited reads a <delimited identifier> whose opening quote is at quote; the
// token starts at start, which is earlier when a $ or $$ precedes the quote.
//
// Between the quotes, a doubled delimiter stands for one, a reverse solidus
// opens an escape when escapes is set, and a line break is not allowed. Only
// the sequence's own delimiter doubles: the other quote is ordinary content.
// The escapes are \\ \' \" \` \t \b \n \r \f, \u with four hex digits and \U
// with six. Without escapes, after a <no escape>, a reverse solidus is an
// ordinary character, as the <character representation> reading says.
func (lx *lexer) delimited(start, quote ast.Pos, escapes bool) token {
	delim := lx.peekByte(0)
	form := ast.DoubleQuotedIdentifier
	if delim == '`' {
		form = ast.AccentQuotedIdentifier
	}
	lx.advanceBytes(1)
	var name strings.Builder
	for {
		r, w := lx.peekRune()
		if t, failed := lx.delimitedBreak(quote, delim, r, w); failed {
			return t
		}
		switch {
		case r == rune(delim) && lx.peekByte(1) == delim:
			name.WriteByte(delim)
			lx.advanceBytes(2)
		case r == rune(delim):
			lx.advanceBytes(1)
			return token{kind: tokDelimited, pos: start, text: string(lx.src[start.Offset:lx.off]), value: name.String(), form: form, noEscape: !escapes}
		case r == '\\' && escapes:
			if t, failed := lx.escape(&name, delim); failed {
				return t
			}
		default:
			name.WriteRune(r)
			lx.advance(r, w)
		}
	}
}

// delimitedBreak fails a delimited identifier whose quote is at quote at the
// rune r of width w, if r cannot stand inside one: the end of input, a line
// break, or a byte that is not UTF-8.
func (lx *lexer) delimitedBreak(quote ast.Pos, delim byte, r rune, w int) (token, bool) {
	switch {
	case w == 0 || r == '\n' || r == '\r':
		return lx.fail(quote, strconv.Quote(string(delim)), quotedError(delim, errUnterminatedIdentifier)), true
	case r == utf8.RuneError && w == 1:
		return lx.fail(lx.pos(), strconv.Quote(string(lx.src[lx.off:lx.off+1])), errBadUTF8), true
	}
	return token{}, false
}

// escape decodes the escape at the cursor, inside a sequence that delim
// quotes, into name, or fails at it.
func (lx *lexer) escape(name *strings.Builder, delim byte) (token, bool) {
	at := lx.pos()
	c, n, err := unescape(lx.src[lx.off:])
	if err != nil {
		return lx.fail(at, strconv.Quote(string(lx.src[lx.off:min(lx.off+max(n, 2), len(lx.src))])), quotedError(delim, err)), true
	}
	name.WriteRune(c)
	lx.advanceBytes(n)
	return token{}, false
}

// quotedError words err, an error of a delimited identifier's, for the
// sequence delim quotes. An accent-quoted sequence is only ever a <delimited
// identifier>, so its errors say so. A double-quoted one may as well be a
// <character string literal>, as in DATE "2024-01-01", and the lexer cannot
// tell which: the grammar decides once the parser reaches it, and the lexer
// decodes it before then. So its errors name neither and say "double-quoted
// sequence" (bd gqlc-ie2fj.2.18, decision (a): word the error neutrally rather
// than defer decoding to the parse function). ErrIdentifierEscape stays
// reachable through errors.Is either way, so a caller that tests for it
// still finds it.
func quotedError(delim byte, err error) error {
	if delim != '"' {
		return err
	}
	switch {
	case errors.Is(err, errUnterminatedIdentifier):
		return errUnterminatedQuoted
	case errors.Is(err, errBadEscape):
		return errBadQuotedEscape
	case errors.Is(err, ErrIdentifierEscape):
		return errQuotedEscapeValue
	}
	return err
}

// errQuotedEscapeValue is ErrIdentifierEscape, worded for a double-quoted
// sequence (quotedError).
var errQuotedEscapeValue error = rewordedError{"escape in a double-quoted sequence denotes no character", ErrIdentifierEscape}

// rewordedError is a sentinel with the text of its own and the identity, for
// errors.Is, of another.
type rewordedError struct {
	text string
	is   error
}

func (e rewordedError) Error() string { return e.text }
func (e rewordedError) Unwrap() error { return e.is }

// unescape decodes the escape at the head of s, which starts with a reverse
// solidus. It returns the character, the bytes the escape spans, and an error:
// errBadEscape for an escape it does not recognise, ErrIdentifierEscape for a
// \u or \U whose value is no character. Escape letters are case-sensitive: \u
// takes four hex digits and \U six.
func unescape(s []byte) (rune, int, error) {
	if len(s) < 2 {
		return 0, len(s), errBadEscape
	}
	switch s[1] {
	case '\\', '\'', '"', '`':
		return rune(s[1]), 2, nil
	case 't':
		return '\t', 2, nil
	case 'b':
		return '\b', 2, nil
	case 'n':
		return '\n', 2, nil
	case 'r':
		return '\r', 2, nil
	case 'f':
		return '\f', 2, nil
	case 'u':
		return unescapeHex(s, 4)
	case 'U':
		return unescapeHex(s, 6)
	}
	// The span ends with the character after the reverse solidus, so an
	// error's Found never cuts a multi-byte character in half (bd
	// gqlc-ie2fj.6.15.1). A byte that is no UTF-8 spans one.
	_, w := utf8.DecodeRune(s[1:])
	return 0, 1 + w, errBadEscape
}

func unescapeHex(s []byte, digits int) (rune, int, error) {
	width := 2 + digits
	if len(s) < width {
		return 0, 2, errBadEscape
	}
	for _, c := range s[2:width] {
		if !isHexDigit(c) {
			return 0, 2, errBadEscape
		}
	}
	v, err := strconv.ParseUint(string(s[2:width]), 16, 32)
	if err != nil || !utf8.ValidRune(rune(v)) {
		return 0, width, ErrIdentifierEscape
	}
	return rune(v), width, nil
}

// isIdentifierStart reports whether r can open a <regular identifier>. ISO
// defers <identifier start> to its Syntax Rules, which gqlc has not bought. The
// lexer takes Unicode's ID_Start, as UAX #31 defines it, plus the connector
// punctuation (Pc, which includes _): the reading the schema parser's grammar
// takes.
func isIdentifierStart(r rune) bool {
	if r < utf8.RuneSelf {
		return r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z')
	}
	return isIDStart(r) || unicode.Is(unicode.Pc, r)
}

// isIdentifierExtend reports whether r can continue a <regular identifier>, or
// make up an <extended identifier>. ISO defers <identifier extend> to its Syntax
// Rules; the lexer takes Unicode's ID_Continue, as UAX #31 defines it.
func isIdentifierExtend(r rune) bool {
	if r < utf8.RuneSelf {
		return r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || ('0' <= r && r <= '9')
	}
	return isIDStart(r) || (unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc, unicode.Other_ID_Continue) && !isPatternCharacter(r))
}

// isIDStart is UAX #31's ID_Start: letters, letter numbers and Other_ID_Start,
// less Pattern_Syntax and Pattern_White_Space.
func isIDStart(r rune) bool {
	return unicode.In(r, unicode.L, unicode.Nl, unicode.Other_ID_Start) && !isPatternCharacter(r)
}

func isPatternCharacter(r rune) bool {
	return unicode.In(r, unicode.Pattern_Syntax, unicode.Pattern_White_Space)
}

// isWhitespace reports whether r is whitespace. ISO defers <whitespace> to its
// Syntax Rules; this is the set the schema parser's grammar takes.
func isWhitespace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x1f,
		0x1680, 0x180e, 0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006,
		0x2007, 0x2008, 0x2009, 0x200a, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0x00a0:
		return true
	}
	return false
}

// isDecimalDigit is <digit> as the lexer reads it: a <standard digit>. ISO's
// <other digit> is deferred to its Syntax Rules, which gqlc has not bought, so
// no other character is read as a digit.
func isDecimalDigit(c byte) bool { return '0' <= c && c <= '9' }

func isHexDigit(c byte) bool {
	return isDecimalDigit(c) || ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F')
}

func isOctalDigit(c byte) bool { return '0' <= c && c <= '7' }

func isBinaryDigit(c byte) bool { return c == '0' || c == '1' }

// The lexer's readings of the lexical productions ISO defers to its Syntax
// Rules (readings.go). Each is pinned by TestLexerReadings, which has a case
// for every one.
func init() {
	const pin = "TestLexerReadings"
	registerReadings(
		reading{production: "character representation", pin: pin, decision: "" +
			"Any Unicode scalar value but a line break (U+000A, U+000D) and, unless a <no escape> " +
			"precedes the sequence, the reverse solidus, which opens an escape; the sequence's own delimiter is " +
			"the containing production's business. A tab or any other control character stands for " +
			"itself. A byte that is not UTF-8 is refused, here and everywhere else in the input: the " +
			"free BNF names characters, not bytes."},
		reading{production: "double quoted character representation", pin: pin, decision: "" +
			"A <character representation> other than a double quote, or a <double double quote>. " +
			"A grave accent or a quote is ordinary content."},
		reading{production: "accent quoted character representation", pin: pin, decision: "" +
			"A <character representation> other than a grave accent, or a <double grave accent>. " +
			"A double quote or a quote is ordinary content."},
		reading{production: "double double quote", pin: pin, decision: "" +
			"Two double quotes inside a double-quoted sequence stand for one double quote in what it denotes."},
		reading{production: "double grave accent", pin: pin, decision: "" +
			"Two grave accents inside an accent-quoted sequence stand for one grave accent in what it denotes."},
		reading{production: "identifier start", pin: pin, decision: "" +
			"Unicode's ID_Start, as UAX #31 defines it, plus connector punctuation (Pc, which includes _): " +
			"the reading the schema parser's ANTLR grammar takes, so both parsers agree on which words are names."},
		reading{production: "identifier extend", pin: pin, decision: "" +
			"Unicode's ID_Continue, as UAX #31 defines it. A digit of any script continues a word " +
			"but does not start one."},
		reading{production: "whitespace", pin: pin, decision: "" +
			"U+0009-U+000D, U+001C-U+0020, U+00A0, U+1680, U+180E, U+2000-U+200A, U+2028, U+2029, " +
			"U+202F, U+205F and U+3000: the set the schema parser's ANTLR grammar takes. Every one " +
			"separates tokens alike."},
		reading{production: "truncating whitespace", pin: pin, decision: "" +
			"No character. The BNF defines the production and names it in no other, so it has no " +
			"place in the grammar: whitespace is never truncated, and a quoted sequence keeps " +
			"trailing whitespace as written."},
		reading{production: "bidirectional control character", pin: pin, decision: "" +
			"U+061C, U+200E, U+200F, U+202A-U+202E and U+2066-U+2069, given no syntax of their own: the BNF " +
			"defines the production and names it in no other. One cannot begin a token, so outside a " +
			"quoted sequence or a comment it is refused; inside one it is an ordinary character. Refusing it " +
			"there too would be policy, which this package does not apply (doc.go)."},
		reading{production: "simple comment character", pin: pin, decision: "" +
			"Any Unicode scalar value but U+000A and U+000D. U+2028 and U+2029 do not end a simple comment."},
		reading{production: "bracketed comment contents", pin: pin, decision: "" +
			"Any characters, line breaks included, up to the first */. Bracketed comments do not nest, " +
			"and one never closed is an error."},
		reading{production: "newline", pin: pin, decision: "" +
			"U+000A, U+000D, or U+000D U+000A. It ends a simple comment, and so does the end of input. " +
			"Positions count a line at each U+000A."},
		reading{production: "other digit", pin: pin, decision: "" +
			"No character. A <digit> is a <standard digit>, 0 to 9, so a numeric literal is ASCII. A digit " +
			"of another script continues a word (<identifier extend>) and cannot begin a token."},
		reading{production: "other language character", pin: pin, decision: "" +
			"Any Unicode scalar value that is not a <simple Latin letter>, a <standard digit> or a <GQL " +
			"special character>. It stands for itself inside a quoted sequence or a comment, and is a " +
			"word character where <identifier start> or <identifier extend> admits it."},
	)
}
