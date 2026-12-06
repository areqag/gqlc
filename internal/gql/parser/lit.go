package parser

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area LIT, bead gqlc-ie2fj.6.15: the literals.
//
// The lexer splits the input into tokens, and learns where a literal ends from
// the scanning functions at the top of this file. The parse functions below
// read a literal's structure from its token: they decode a character string,
// check a byte string's digits, and split a numeric literal into its parts.
// The productions that lie inside one token, such as <exponent> or <escaped
// tab>, are lexical functions registered with registerLexical; the escapes are
// F's unescape, which delimited identifiers share. The six that defer to the
// Syntax Rules are readings, registered at the foot of this file.
//
// A literal's node records what the source says, not what its value means:
// whether a date string names a date, or a number fits a type, is not syntax.
//
// In a value expression an unsigned literal is a primary, which this area adds
// to the engine. A list or record literal is spelled exactly as area AGGL's
// list value constructor by enumeration or record constructor, and the
// engine's rules must not overlap, so the primary leaves those to AGGL's
// constructor. parseUnsignedLiteral and parseLiteral, which other areas call
// where only a literal can stand, read every alternative.
//
// A double-quoted sequence is the primary's: a <character string literal>.
// It is also a <delimited identifier>, but no primary takes an identifier
// there: the one a value expression opens with is a <binding variable
// reference>, and ISO makes a <binding variable> a <regular identifier>, so
// a = "x" compares a with a string (bd gqlc-ie2fj.6.20's decision;
// TestLiteralPrimary pins it).

// Lexical errors of area LIT's. They classify a *SyntaxError for a reader, not
// for errors.Is.
var (
	errStringEscape      = errors.New("unrecognised escape in a character string literal")
	errStringEscapeValue = errors.New("escape in a character string literal denotes no character")
	errByteStringDigit   = errors.New("a byte string literal holds hex digits and spaces only")
	errByteStringOdd     = errors.New("a byte string literal's part holds an odd number of hex digits")
)

// The scanning functions below find where area LIT's literal tokens end. The
// lexer calls them, so the input splits into the tokens ISO says it has. The
// foundation wrote them; the parse functions further down read the structure
// of the tokens they find.

// quoted scans a single-quoted <character string literal> whose opening quote
// is at the cursor; start is earlier when an @ precedes it. With escapes, a
// reverse solidus takes the character after it along, so \' does not close
// the literal; without, after @, it does not. Either way a doubled quote stands
// for one and a line break is not allowed. The lexer only finds the literal's
// end: area LIT decodes it.
func (lx *lexer) quoted(start ast.Pos, escapes bool) token {
	quote := lx.pos()
	lx.advanceBytes(1)
	for {
		r, w := lx.peekRune()
		switch {
		case w == 0 || isLineBreak(r):
			return lx.fail(quote, `"'"`, errUnterminatedString)
		case r == utf8.RuneError && w == 1:
			t, _ := lx.failBadByte(r, w)
			return t
		case r == '\'' && lx.peekByte(1) == '\'':
			lx.advanceBytes(2)
		case r == '\'':
			lx.advanceBytes(1)
			return token{kind: tokString, pos: start, text: string(lx.src[start.Offset:lx.off])}
		default:
			lx.stringCharacter(r, w, escapes)
		}
	}
}

// stringCharacter moves past the character r, w bytes long, in a quoted
// literal. With escapes, a reverse solidus takes the character after it along,
// unless that is a line break, a byte that is not UTF-8 or the end of input,
// which the literal then fails on.
func (lx *lexer) stringCharacter(r rune, w int, escapes bool) {
	lx.advance(r, w)
	if r != '\\' || !escapes {
		return
	}
	if r, w := lx.peekRune(); w > 0 && !isLineBreak(r) && (r != utf8.RuneError || w > 1) {
		lx.advance(r, w)
	}
}

// byteString scans a <byte string literal>, whose X has been read: a quoted
// part, then any number of further quoted parts, each after a separator. The
// lexer only finds the literal's end; area LIT checks its hex digits.
func (lx *lexer) byteString(start ast.Pos) token {
	for {
		quote := lx.pos()
		lx.advanceBytes(1)
		for lx.peekByte(0) != '\'' {
			r, w := lx.peekRune()
			if w == 0 || isLineBreak(r) {
				return lx.fail(quote, `"'"`, errUnterminatedString)
			}
			if t, failed := lx.failBadByte(r, w); failed {
				return t
			}
			lx.advance(r, w)
		}
		lx.advanceBytes(1)
		end := lx.off
		saved := *lx
		if _, failed := lx.skipSeparators(); failed || lx.off == end || lx.peekByte(0) != '\'' {
			*lx = saved
			return token{kind: tokByteString, pos: start, text: string(lx.src[start.Offset:end])}
		}
	}
}

// decimalTail reads what may follow a decimal literal's integer part, or open a
// literal that starts with a period: a period and an optional fraction, an
// exponent E with an optional sign, and a suffix M, F or D. It returns
// tokNumber when it read any of them, and false when a fraction or an exponent
// it started is malformed.
func (lx *lexer) decimalTail() (tokenKind, bool) {
	fraction, ok := lx.fraction()
	if !ok {
		return tokNumber, false
	}
	exponent, ok := lx.exponent()
	if !ok {
		return tokNumber, false
	}
	if lx.numberSuffix() || fraction || exponent {
		return tokNumber, true
	}
	return tokInteger, true
}

// fraction reads a period and the digits after it, if any, and reports whether
// it read a period and whether the digits are well formed. A period before
// another is the .. symbol, not a fraction.
func (lx *lexer) fraction() (read, ok bool) {
	if lx.peekByte(0) != '.' || lx.peekByte(1) == '.' {
		return false, true
	}
	lx.advanceBytes(1)
	return true, !isDecimalDigit(lx.peekByte(0)) || lx.digitGroups(isDecimalDigit, false)
}

// exponent reads E, an optional sign and digits, and reports whether it read
// one and whether its digits are well formed. An E without a digit after it is
// left alone, for the suffix check to refuse.
func (lx *lexer) exponent() (read, ok bool) {
	if c := lx.peekByte(0); c != 'e' && c != 'E' {
		return false, true
	}
	n := 1
	if s := lx.peekByte(1); s == '+' || s == '-' {
		n = 2
	}
	if !isDecimalDigit(lx.peekByte(n)) {
		return false, true
	}
	lx.advanceBytes(n)
	return true, lx.digitGroups(isDecimalDigit, false)
}

// numberSuffix reads an exact or approximate number suffix, M, F or D in either
// case, when no identifier character follows it, and reports whether it did.
func (lx *lexer) numberSuffix() bool {
	if !strings.ContainsRune("mMfFdD", rune(lx.peekByte(0))) || lx.peekByte(0) == 0 {
		return false
	}
	if r, w := utf8.DecodeRune(lx.src[lx.off+1:]); w > 0 && isIdentifierExtend(r) {
		return false
	}
	lx.advanceBytes(1)
	return true
}

// relex returns a lexer over the source at t, so that a parse function can read
// the text of t with positions, as the lexer did.
func (p *parser) relex(t token) *lexer {
	return &lexer{src: p.lx.src, off: t.pos.Offset, line: t.pos.Line, col: t.pos.Column}
}

// parseLiteral parses a <literal>: a signed numeric literal, or a general
// literal. Area VEXP calls it.
func (p *parser) parseLiteral() (ast.Literal, error) {
	switch {
	case p.atSign() || p.atUnsignedNumericLiteral():
		return widen[ast.Literal](p.parseSignedNumericLiteral())
	case p.atGeneralLiteral():
		return widen[ast.Literal](p.parseGeneralLiteral())
	}
	return nil, p.unexpected(production("literal"))
}

// parseUnsignedLiteral parses an <unsigned literal>: an unsigned numeric
// literal, or a general literal. Area VEXP calls it.
func (p *parser) parseUnsignedLiteral() (ast.UnsignedLiteral, error) {
	switch {
	case p.atUnsignedNumericLiteral():
		return widen[ast.UnsignedLiteral](p.parseUnsignedNumericLiteral())
	case p.atGeneralLiteral():
		return widen[ast.UnsignedLiteral](p.parseGeneralLiteral())
	}
	return nil, p.unexpected(production("unsigned literal"))
}

// atGeneralLiteral reports whether a <general literal> opens at the current
// token. A temporal or duration literal's keyword is enough: what follows it
// must be its string.
func (p *parser) atGeneralLiteral() bool {
	return p.generalLiteralAhead() != nil
}

// generalLiteralAhead returns the parse function of the <general literal>
// alternative that opens at the current token, or nil.
func (p *parser) generalLiteralAhead() func(*parser) (ast.GeneralLiteral, error) {
	t := p.tok()
	switch {
	case p.atKeyword("TRUE"), p.atKeyword("FALSE"), p.atKeyword("UNKNOWN"):
		return func(p *parser) (ast.GeneralLiteral, error) { return widen[ast.GeneralLiteral](p.parseBooleanLiteral()) }
	case t.kind == tokString, t.kind == tokDelimited && t.form == ast.DoubleQuotedIdentifier:
		return func(p *parser) (ast.GeneralLiteral, error) {
			return widen[ast.GeneralLiteral](p.parseCharacterStringLiteral())
		}
	case t.kind == tokByteString:
		return func(p *parser) (ast.GeneralLiteral, error) {
			return widen[ast.GeneralLiteral](p.parseByteStringLiteral())
		}
	case p.atTemporalLiteral():
		return func(p *parser) (ast.GeneralLiteral, error) {
			return widen[ast.GeneralLiteral](p.parseTemporalLiteral())
		}
	case p.atKeyword("DURATION"):
		return func(p *parser) (ast.GeneralLiteral, error) {
			return widen[ast.GeneralLiteral](p.parseDurationLiteral())
		}
	case p.atKeyword("NULL"):
		return func(p *parser) (ast.GeneralLiteral, error) { return widen[ast.GeneralLiteral](p.parseNullLiteral()) }
	case p.atSymbol("["), p.atKeyword("LIST"), p.atKeyword("ARRAY"), p.atKeyword("GROUP"):
		return func(p *parser) (ast.GeneralLiteral, error) { return widen[ast.GeneralLiteral](p.parseListLiteral()) }
	case p.atSymbol("{"), p.atKeyword("RECORD"):
		return func(p *parser) (ast.GeneralLiteral, error) { return widen[ast.GeneralLiteral](p.parseRecordLiteral()) }
	}
	return nil
}

// parseGeneralLiteral parses a <general literal>.
func (p *parser) parseGeneralLiteral() (ast.GeneralLiteral, error) {
	if parse := p.generalLiteralAhead(); parse != nil {
		return parse(p)
	}
	return nil, p.unexpected(production("general literal"))
}

// parseBooleanLiteral parses a <boolean literal>: TRUE, FALSE or UNKNOWN.
func (p *parser) parseBooleanLiteral() (*ast.BooleanLiteral, error) {
	for _, kw := range []string{"TRUE", "FALSE", "UNKNOWN"} {
		if p.atKeyword(kw) {
			t := p.next()
			return &ast.BooleanLiteral{Pos: t.pos, Value: kw}, nil
		}
	}
	return nil, p.unexpected(production("boolean literal"))
}

// parseCharacterStringLiteral parses a <character string literal>: a single
// quoted character sequence, or a double quoted one, which the lexer has
// decoded already, as it does a delimited identifier.
func (p *parser) parseCharacterStringLiteral() (*ast.CharacterStringLiteral, error) {
	t := p.tok()
	switch {
	case t.kind == tokString:
		return p.parseSingleQuotedCharacterSequence()
	case t.kind == tokDelimited && t.form == ast.DoubleQuotedIdentifier:
		p.next()
		return &ast.CharacterStringLiteral{Pos: t.pos, Value: t.value, Quote: ast.DoubleQuoted, NoEscape: t.noEscape}, nil
	}
	return nil, p.unexpected(production("character string literal"))
}

// parseSingleQuotedCharacterSequence parses a <single quoted character
// sequence>: an optional <no escape>, then an unbroken single quoted character
// sequence, which it decodes.
func (p *parser) parseSingleQuotedCharacterSequence() (*ast.CharacterStringLiteral, error) {
	t := p.tok()
	if t.kind != tokString {
		return nil, p.unexpected(production("single quoted character sequence"))
	}
	lx := p.relex(t)
	noEscape := lx.peekByte(0) == '@'
	if noEscape {
		lx.advanceBytes(1)
	}
	value, err := lx.unbrokenSingleQuoted(!noEscape)
	if err != nil {
		return nil, err
	}
	p.next()
	return &ast.CharacterStringLiteral{Pos: t.pos, Value: value, Quote: ast.SingleQuoted, NoEscape: noEscape}, nil
}

// unbrokenSingleQuoted decodes the <unbroken single quoted character sequence>
// whose opening quote is at the cursor, which the lexer has scanned already
// (quoted), and returns what it denotes: a <double single quote> stands for one
// quote, and with escapes each <escaped character> is decoded by unescape. It
// fails at an escape unescape does not recognise, or whose value is no
// character.
func (lx *lexer) unbrokenSingleQuoted(escapes bool) (string, error) {
	lx.advanceBytes(1)
	var b strings.Builder
	for {
		r, w := lx.peekRune()
		switch {
		case w == 0:
			return "", &SyntaxError{Pos: lx.pos(), Found: "end of input", Err: errUnterminatedString}
		case r == '\'' && lx.peekByte(1) == '\'':
			b.WriteByte('\'')
			lx.advanceBytes(2)
		case r == '\'':
			lx.advanceBytes(1)
			return b.String(), nil
		case r == '\\' && escapes:
			at := lx.pos()
			c, n, err := unescape(lx.src[lx.off:])
			if err != nil {
				found := strconv.Quote(string(lx.src[lx.off:min(lx.off+max(n, 2), len(lx.src))]))
				return "", &SyntaxError{Pos: at, Found: found, Err: stringEscapeError(err)}
			}
			b.WriteRune(c)
			lx.advanceBytes(n)
		default:
			b.WriteRune(r)
			lx.advance(r, w)
		}
	}
}

// stringEscapeError words an error of unescape's for a character string
// literal, since unescape words its own for a delimited identifier.
func stringEscapeError(err error) error {
	if errors.Is(err, ErrIdentifierEscape) {
		return errStringEscapeValue
	}
	return errStringEscape
}

// parseByteStringLiteral parses a <byte string literal>, whose extent the
// lexer has found (byteString), and checks its digits: hex digits and spaces
// between the quotes of each part, an even count of digits in each.
func (p *parser) parseByteStringLiteral() (*ast.ByteStringLiteral, error) {
	t := p.tok()
	if t.kind != tokByteString {
		return nil, p.unexpected(production("byte string literal"))
	}
	digits, err := p.relex(t).byteStringDigits(t.pos.Offset + len(t.text))
	if err != nil {
		return nil, err
	}
	p.next()
	return &ast.ByteStringLiteral{Pos: t.pos, Hex: digits}, nil
}

// byteStringDigits reads the <byte string literal> at the cursor, which ends at
// the byte offset end, and returns its hex digits.
func (lx *lexer) byteStringDigits(end int) (string, error) {
	lx.advanceBytes(1) // X
	var digits strings.Builder
	for {
		lx.advanceBytes(1) // the opening quote
		n := 0
		for c := lx.peekByte(0); c != '\''; c = lx.peekByte(0) {
			switch {
			case c == ' ':
			case isHexDigit(c):
				digits.WriteByte(c)
				n++
			default:
				r, _ := lx.peekRune()
				return "", &SyntaxError{Pos: lx.pos(), Found: strconv.Quote(string(r)), Err: errByteStringDigit}
			}
			lx.advanceBytes(1)
		}
		if n%2 == 1 {
			return "", &SyntaxError{Pos: lx.pos(), Found: `"'"`, Expected: []string{production("hex digit")}, Err: errByteStringOdd}
		}
		lx.advanceBytes(1)
		if lx.off >= end {
			return digits.String(), nil
		}
		lx.skipSeparators()
	}
}

// atSign reports whether a <sign> is the current token.
func (p *parser) atSign() bool { return p.atSymbol("+") || p.atSymbol("-") }

// parseSign parses a <sign>. Areas BNUM and TEMP call it.
func (p *parser) parseSign() (*ast.Sign, error) {
	if !p.atSign() {
		return nil, p.unexpected(production("sign"))
	}
	t := p.next()
	return &ast.Sign{Pos: t.pos, Minus: t.text == "-"}, nil
}

// parseSignedNumericLiteral parses a <signed numeric literal>: an optional
// sign, then an unsigned numeric literal. They are two tokens, so a separator
// may stand between them.
func (p *parser) parseSignedNumericLiteral() (*ast.SignedNumericLiteral, error) {
	pos := p.pos()
	if !p.atSign() && !p.atUnsignedNumericLiteral() {
		return nil, p.unexpected(production("signed numeric literal"))
	}
	var sign *ast.Sign
	if p.atSign() {
		var err error
		if sign, err = p.parseSign(); err != nil {
			return nil, err
		}
	}
	n, err := p.parseUnsignedNumericLiteral()
	if err != nil {
		return nil, err
	}
	return &ast.SignedNumericLiteral{Pos: pos, Sign: sign, Number: n}, nil
}

// atUnsignedNumericLiteral reports whether an <unsigned numeric literal> is
// the current token.
func (p *parser) atUnsignedNumericLiteral() bool {
	k := p.tok().kind
	return k == tokInteger || k == tokNumber
}

// parseUnsignedNumericLiteral parses an <unsigned numeric literal>: an exact
// numeric literal or an approximate one, which its token's spelling tells
// apart.
func (p *parser) parseUnsignedNumericLiteral() (ast.UnsignedNumericLiteral, error) {
	t := p.tok()
	if !p.atUnsignedNumericLiteral() {
		return nil, p.unexpected(production("unsigned numeric literal"))
	}
	if _, exact, _ := tokenNumberParts(t); exact {
		return widen[ast.UnsignedNumericLiteral](p.parseExactNumericLiteral())
	}
	return widen[ast.UnsignedNumericLiteral](p.parseApproximateNumericLiteral())
}

// parseExactNumericLiteral parses an <exact numeric literal>: an <unsigned
// integer>, a decimal in common notation without a suffix, or any decimal with
// the exact number suffix M.
func (p *parser) parseExactNumericLiteral() (*ast.ExactNumericLiteral, error) {
	t := p.tok()
	parts, exact, ok := tokenNumberParts(t)
	if !ok || !exact {
		return nil, p.unexpected(production("exact numeric literal"))
	}
	p.next()
	return &ast.ExactNumericLiteral{Pos: t.pos, NumberParts: parts}, nil
}

// parseApproximateNumericLiteral parses an <approximate numeric literal>: a
// decimal in scientific notation without a suffix, or any decimal with the
// approximate number suffix F or D.
func (p *parser) parseApproximateNumericLiteral() (*ast.ApproximateNumericLiteral, error) {
	t := p.tok()
	parts, exact, ok := tokenNumberParts(t)
	if !ok || exact {
		return nil, p.unexpected(production("approximate numeric literal"))
	}
	p.next()
	return &ast.ApproximateNumericLiteral{Pos: t.pos, NumberParts: parts}, nil
}

// tokenNumberParts splits the numeric literal t into its parts, and reports
// whether it is exact, and whether t is a numeric literal at all.
func tokenNumberParts(t token) (ast.NumberParts, bool, bool) {
	switch t.kind {
	case tokInteger:
		digits := strings.ReplaceAll(t.text, "_", "")
		if t.base != ast.Decimal {
			digits = digits[2:]
		}
		return ast.NumberParts{Text: t.text, Base: t.base, Mantissa: digits}, true, true
	case tokNumber:
		return numberParts(t.text)
	default:
		return ast.NumberParts{}, false, false
	}
}

// numberParts splits a decimal numeric literal, as the lexer reads one, into a
// <mantissa>, an optional E and <exponent>, and an optional suffix, and
// reports whether it is an <exact numeric literal>, and whether it is a
// numeric literal at all. Without a suffix, a literal with an exponent is an
// <unsigned decimal in scientific notation>, and approximate; one without is
// exact.
func numberParts(text string) (ast.NumberParts, bool, bool) {
	parts := ast.NumberParts{Text: text, Base: ast.Decimal}
	m := mantissaLength(text)
	if m == 0 {
		return parts, false, false
	}
	parts.Mantissa = strings.ReplaceAll(text[:m], "_", "")
	rest := text[m:]
	if rest != "" && (rest[0] == 'e' || rest[0] == 'E') {
		e := exponentLength(rest[1:])
		if e == 0 {
			return parts, false, false
		}
		parts.Exponent = strings.ReplaceAll(rest[1:1+e], "_", "")
		rest = rest[1+e:]
	}
	switch {
	case rest == "":
		return parts, parts.Exponent == "", true
	case isExactNumberSuffix(rest):
		parts.Suffix = "M"
		return parts, true, true
	case isApproximateNumberSuffix(rest):
		parts.Suffix = asciiUpper(rest)
		return parts, false, true
	}
	return parts, false, false
}

// decimalIntegerLength returns the length of the <unsigned decimal integer> at
// the head of s, as the lexer reads one (digitGroups), or 0 when none is.
func decimalIntegerLength(s string) int {
	if s == "" || !isDecimalDigit(s[0]) {
		return 0
	}
	i := 1
	for i < len(s) {
		switch {
		case isDecimalDigit(s[i]):
			i++
		case s[i] == '_' && i+1 < len(s) && isDecimalDigit(s[i+1]):
			i += 2
		default:
			return i
		}
	}
	return i
}

// commonNotationLength returns the length of the <unsigned decimal in common
// notation> at the head of s, or 0: an integer, a period and an optional
// integer, or a period and an integer.
func commonNotationLength(s string) int {
	if n := decimalIntegerLength(s); n > 0 {
		if n < len(s) && s[n] == '.' {
			return n + 1 + decimalIntegerLength(s[n+1:])
		}
		return 0
	}
	if s != "" && s[0] == '.' {
		if n := decimalIntegerLength(s[1:]); n > 0 {
			return 1 + n
		}
	}
	return 0
}

// mantissaLength returns the length of the <mantissa> at the head of s, or 0:
// a decimal in common notation, or else an unsigned decimal integer.
func mantissaLength(s string) int {
	if n := commonNotationLength(s); n > 0 {
		return n
	}
	return decimalIntegerLength(s)
}

// signedDecimalIntegerLength returns the length of the <signed decimal
// integer> at the head of s, or 0: an optional sign, then an unsigned decimal
// integer.
func signedDecimalIntegerLength(s string) int {
	i := 0
	if s != "" && (s[0] == '+' || s[0] == '-') {
		i = 1
	}
	n := decimalIntegerLength(s[i:])
	if n == 0 {
		return 0
	}
	return i + n
}

// exponentLength returns the length of the <exponent> at the head of s, or 0:
// a signed decimal integer.
func exponentLength(s string) int { return signedDecimalIntegerLength(s) }

// isExactNumberSuffix reports whether s is the <exact number suffix>, M in
// either case, as the lexer reads it (numberSuffix).
func isExactNumberSuffix(s string) bool { return s == "M" || s == "m" }

// isApproximateNumberSuffix reports whether s is an <approximate number
// suffix>, F or D in either case.
func isApproximateNumberSuffix(s string) bool {
	return s == "F" || s == "f" || s == "D" || s == "d"
}

// atTemporalLiteral reports whether a <temporal literal> opens at the current
// token: its keyword is.
func (p *parser) atTemporalLiteral() bool {
	return p.atKeyword("DATE") || p.atKeyword("TIME") || p.atKeyword("DATETIME") || p.atKeyword("TIMESTAMP")
}

// parseTemporalLiteral parses a <temporal literal>: a date, time or datetime
// literal. Its fourth alternative, <SQL-datetime literal>, has no syntax of its
// own in gqlc's reading (readings, below).
func (p *parser) parseTemporalLiteral() (ast.TemporalLiteral, error) {
	switch {
	case p.atKeyword("DATE"):
		return widen[ast.TemporalLiteral](p.parseDateLiteral())
	case p.atKeyword("TIME"):
		return widen[ast.TemporalLiteral](p.parseTimeLiteral())
	case p.atKeyword("DATETIME"), p.atKeyword("TIMESTAMP"):
		return widen[ast.TemporalLiteral](p.parseDatetimeLiteral())
	}
	return nil, p.unexpected(production("temporal literal"))
}

// parseDateLiteral parses a <date literal>: DATE, then a date string.
func (p *parser) parseDateLiteral() (*ast.DateLiteral, error) {
	t, err := p.expectKeyword("DATE")
	if err != nil {
		return nil, err
	}
	s, err := p.parseDateString()
	if err != nil {
		return nil, err
	}
	return &ast.DateLiteral{Pos: t.pos, String: s}, nil
}

// parseTimeLiteral parses a <time literal>: TIME, then a time string.
func (p *parser) parseTimeLiteral() (*ast.TimeLiteral, error) {
	t, err := p.expectKeyword("TIME")
	if err != nil {
		return nil, err
	}
	s, err := p.parseTimeString()
	if err != nil {
		return nil, err
	}
	return &ast.TimeLiteral{Pos: t.pos, String: s}, nil
}

// parseDatetimeLiteral parses a <datetime literal>: DATETIME or TIMESTAMP, then
// a datetime string.
func (p *parser) parseDatetimeLiteral() (*ast.DatetimeLiteral, error) {
	pos := p.pos()
	timestamp := p.atKeyword("TIMESTAMP")
	if !timestamp && !p.atKeyword("DATETIME") {
		return nil, p.unexpected("DATETIME", "TIMESTAMP")
	}
	p.next()
	s, err := p.parseDatetimeString()
	if err != nil {
		return nil, err
	}
	return &ast.DatetimeLiteral{Pos: pos, Timestamp: timestamp, String: s}, nil
}

// stringAs parses a <character string literal> standing for the production
// named name, which a syntax error then expects.
func (p *parser) stringAs(name string) (*ast.CharacterStringLiteral, error) {
	t := p.tok()
	if t.kind != tokString && (t.kind != tokDelimited || t.form != ast.DoubleQuotedIdentifier) {
		return nil, p.unexpected(production(name))
	}
	return p.parseCharacterStringLiteral()
}

// parseDateString parses a <date string>: a character string literal. Area
// TEMP calls it.
func (p *parser) parseDateString() (*ast.DateString, error) {
	s, err := p.stringAs("date string")
	if err != nil {
		return nil, err
	}
	return &ast.DateString{Pos: s.Pos, Literal: s}, nil
}

// parseTimeString parses a <time string>: a character string literal. Area
// TEMP calls it.
func (p *parser) parseTimeString() (*ast.TimeString, error) {
	s, err := p.stringAs("time string")
	if err != nil {
		return nil, err
	}
	return &ast.TimeString{Pos: s.Pos, Literal: s}, nil
}

// parseDatetimeString parses a <datetime string>: a character string literal.
// Area TEMP calls it.
func (p *parser) parseDatetimeString() (*ast.DatetimeString, error) {
	s, err := p.stringAs("datetime string")
	if err != nil {
		return nil, err
	}
	return &ast.DatetimeString{Pos: s.Pos, Literal: s}, nil
}

// parseTimeZoneString parses a <time zone string>: a character string
// literal. Area PROG calls it.
func (p *parser) parseTimeZoneString() (*ast.TimeZoneString, error) {
	s, err := p.stringAs("time zone string")
	if err != nil {
		return nil, err
	}
	return &ast.TimeZoneString{Pos: s.Pos, Literal: s}, nil
}

// parseDurationLiteral parses a <duration literal>: DURATION, then a duration
// string. Its other alternative, <SQL-interval literal>, has no syntax of its
// own in gqlc's reading (readings, below).
func (p *parser) parseDurationLiteral() (*ast.DurationLiteral, error) {
	t, err := p.expectKeyword("DURATION")
	if err != nil {
		return nil, err
	}
	s, err := p.parseDurationString()
	if err != nil {
		return nil, err
	}
	return &ast.DurationLiteral{Pos: t.pos, String: s}, nil
}

// parseDurationString parses a <duration string>: a character string literal,
// whose value it reads as an ISO 8601 duration when the value is one
// (iso8601Duration). Area TEMP calls it.
func (p *parser) parseDurationString() (*ast.DurationString, error) {
	s, err := p.stringAs("duration string")
	if err != nil {
		return nil, err
	}
	return &ast.DurationString{Pos: s.Pos, Literal: s, ISO8601: iso8601Duration(s.Value)}, nil
}

// iso8601Duration reads s as an <iso8601 years and months> or an <iso8601 days
// and time>, the whole of it, and returns nil when it is neither. The BNF
// defines both and names them in no other production: a duration string's
// value is the place they describe.
//
// The designators P, T, Y, M, D, H and S match in upper case only (bd
// gqlc-ie2fj.6.15.2). The lexer folds the case of a key word, a numeric
// literal's E and its suffix, which are letters of tokens; a designator is a
// character of a string's value, where that rule does not reach, and the BNF
// spells each one upper case. ISO8601 is a claim a consumer may trust, so it is
// made only for the spelling the BNF gives: 'p1y' is still a duration string,
// with ISO8601 nil. TestISO8601Duration pins it.
func iso8601Duration(s string) *ast.ISO8601Duration {
	for _, read := range []func(*iso8601Reader) (*ast.ISO8601Duration, bool){
		(*iso8601Reader).iso8601YearsAndMonths,
		(*iso8601Reader).iso8601DaysAndTime,
	} {
		r := &iso8601Reader{s: s}
		if d, ok := read(r); ok && r.i == len(s) {
			return d
		}
	}
	return nil
}

// iso8601Reader reads an ISO 8601 duration, the value of a duration string, as
// ISO's BNF spells one. Each method reads one production at i, and moves past
// it only when it reads it.
type iso8601Reader struct {
	s string
	i int
}

// designator moves past the designator c, upper case, when it is next.
func (r *iso8601Reader) designator(c byte) bool {
	if r.i < len(r.s) && r.s[r.i] == c {
		r.i++
		return true
	}
	return false
}

// iso8601YearsAndMonths reads an <iso8601 years and months>: P, then optional
// years, then optional months.
func (r *iso8601Reader) iso8601YearsAndMonths() (*ast.ISO8601Duration, bool) {
	if !r.designator('P') {
		return nil, false
	}
	d := &ast.ISO8601Duration{Form: ast.YearsAndMonths}
	d.Years, _ = r.iso8601Years()
	d.Months, _ = r.iso8601Months()
	return d, true
}

// iso8601DaysAndTime reads an <iso8601 days and time>: P, optional days, T,
// then optional hours, minutes and seconds.
func (r *iso8601Reader) iso8601DaysAndTime() (*ast.ISO8601Duration, bool) {
	if !r.designator('P') {
		return nil, false
	}
	d := &ast.ISO8601Duration{Form: ast.DaysAndTime}
	d.Days, _ = r.iso8601Days()
	if !r.designator('T') {
		return nil, false
	}
	d.Hours, _ = r.iso8601Hours()
	d.Minutes, _ = r.iso8601Minutes()
	d.Seconds, _ = r.iso8601Seconds()
	return d, true
}

// component reads an <iso8601 sint> then the designator c, or nothing.
func (r *iso8601Reader) component(c byte) (string, bool) {
	from := r.i
	if v, ok := r.iso8601Sint(); ok && r.designator(c) {
		return v, true
	}
	r.i = from
	return "", false
}

// iso8601Years reads an <iso8601 years>: an <iso8601 sint>, then Y.
func (r *iso8601Reader) iso8601Years() (string, bool) { return r.component('Y') }

// iso8601Months reads an <iso8601 months>: an <iso8601 sint>, then M.
func (r *iso8601Reader) iso8601Months() (string, bool) { return r.component('M') }

// iso8601Days reads an <iso8601 days>: an <iso8601 sint>, then D.
func (r *iso8601Reader) iso8601Days() (string, bool) { return r.component('D') }

// iso8601Hours reads an <iso8601 hours>: an <iso8601 sint>, then H.
func (r *iso8601Reader) iso8601Hours() (string, bool) { return r.component('H') }

// iso8601Minutes reads an <iso8601 minutes>: an <iso8601 sint>, then M.
func (r *iso8601Reader) iso8601Minutes() (string, bool) { return r.component('M') }

// iso8601Seconds reads an <iso8601 seconds>: an <iso8601 sint>, an optional
// period and <iso8601 uint>, then S. The value keeps the period.
func (r *iso8601Reader) iso8601Seconds() (string, bool) {
	from := r.i
	v, ok := r.iso8601Sint()
	if ok && r.i < len(r.s) && r.s[r.i] == '.' {
		r.i++
		var frac string
		if frac, ok = r.iso8601Uint(); ok {
			v += "." + frac
		}
	}
	if ok && r.designator('S') {
		return v, true
	}
	r.i = from
	return "", false
}

// iso8601Sint reads an <iso8601 sint>: an optional minus sign, then an
// <iso8601 uint>.
func (r *iso8601Reader) iso8601Sint() (string, bool) {
	from := r.i
	minus := r.i < len(r.s) && r.s[r.i] == '-'
	if minus {
		r.i++
	}
	v, ok := r.iso8601Uint()
	if !ok {
		r.i = from
		return "", false
	}
	if minus {
		v = "-" + v
	}
	return v, true
}

// iso8601Uint reads an <iso8601 uint>: an unsigned decimal integer, whose
// underscores the value drops.
func (r *iso8601Reader) iso8601Uint() (string, bool) {
	n := decimalIntegerLength(r.s[r.i:])
	if n == 0 {
		return "", false
	}
	v := r.s[r.i : r.i+n]
	r.i += n
	return strings.ReplaceAll(v, "_", ""), true
}

// parseNullLiteral parses a <null literal>: NULL. Area VEXP calls it.
func (p *parser) parseNullLiteral() (*ast.NullLiteral, error) {
	t, err := p.expectKeyword("NULL")
	if err != nil {
		return nil, err
	}
	return &ast.NullLiteral{Pos: t.pos}, nil
}

// parseListLiteral parses a <list literal>: a list value constructor by
// enumeration, which area AGGL reads.
func (p *parser) parseListLiteral() (*ast.ListLiteral, error) {
	pos := p.pos()
	c, err := p.parseListValueConstructorByEnumeration()
	if err != nil {
		return nil, err
	}
	return &ast.ListLiteral{Pos: pos, Constructor: c}, nil
}

// parseRecordLiteral parses a <record literal>: a record constructor, which
// area AGGL reads.
func (p *parser) parseRecordLiteral() (*ast.RecordLiteral, error) {
	pos := p.pos()
	c, err := p.parseRecordConstructor()
	if err != nil {
		return nil, err
	}
	return &ast.RecordLiteral{Pos: pos, Constructor: c}, nil
}

// atLiteralPrimary reports whether the unsigned literal that opens at the
// current token is one the engine takes as a primary: every alternative but a
// list or record literal, which are area AGGL's primaries (the comment at the
// head of this file). A temporal or
// duration keyword opens one only before a character string, since before a
// parenthesis it opens area TEMP's function.
func (p *parser) atLiteralPrimary() bool {
	t := p.tok()
	switch {
	case t.kind == tokInteger, t.kind == tokNumber, t.kind == tokString, t.kind == tokByteString:
		return true
	case t.kind == tokDelimited && t.form == ast.DoubleQuotedIdentifier:
		return true
	case p.atKeyword("TRUE"), p.atKeyword("FALSE"), p.atKeyword("UNKNOWN"), p.atKeyword("NULL"):
		return true
	case p.atTemporalLiteral(), p.atKeyword("DURATION"):
		next := p.peek(1)
		return next.kind == tokString || (next.kind == tokDelimited && next.form == ast.DoubleQuotedIdentifier)
	}
	return false
}

func init() {
	registerPrimary(primaryRule{
		production: "unsigned literal",
		at:         (*parser).atLiteralPrimary,
		parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
			e, err := widen[ast.ValueExpression](p.parseUnsignedLiteral())
			return e, 0, err
		},
	})
}

// The productions of area LIT that lie inside one token, each read by a
// lexical function (readings.go). The escapes are F's unescape, which decodes
// every <escaped character> for delimited identifiers and character strings
// alike.
func init() {
	const escapes = "TestLITEscapes"
	registerLexical(
		lexicalFunction{production: "unbroken single quoted character sequence", function: "unbrokenSingleQuoted", pin: "TestParseCharacterStringLiteral"},
		lexicalFunction{production: "escaped character", function: "unescape", pin: escapes},
		lexicalFunction{production: "escaped reverse solidus", function: "unescape", pin: escapes},
		lexicalFunction{production: "escaped quote", function: "unescape", pin: escapes},
		lexicalFunction{production: "escaped double quote", function: "unescape", pin: escapes},
		lexicalFunction{production: "escaped grave accent", function: "unescape", pin: escapes},
		lexicalFunction{production: "escaped tab", function: "unescape", pin: escapes},
		lexicalFunction{production: "escaped backspace", function: "unescape", pin: escapes},
		lexicalFunction{production: "escaped newline", function: "unescape", pin: escapes},
		lexicalFunction{production: "escaped carriage return", function: "unescape", pin: escapes},
		lexicalFunction{production: "escaped form feed", function: "unescape", pin: escapes},
		lexicalFunction{production: "unicode escape value", function: "unescape", pin: escapes},
		lexicalFunction{production: "unicode 4 digit escape value", function: "unescape", pin: escapes},
		lexicalFunction{production: "unicode 6 digit escape value", function: "unescape", pin: escapes},
	)
	const numbers = "TestNumberParts"
	registerLexical(
		lexicalFunction{production: "exact number suffix", function: "isExactNumberSuffix", pin: numbers},
		lexicalFunction{production: "approximate number suffix", function: "isApproximateNumberSuffix", pin: numbers},
		lexicalFunction{production: "mantissa", function: "mantissaLength", pin: numbers},
		lexicalFunction{production: "exponent", function: "exponentLength", pin: numbers},
		lexicalFunction{production: "unsigned decimal in common notation", function: "commonNotationLength", pin: numbers},
		lexicalFunction{production: "signed decimal integer", function: "signedDecimalIntegerLength", pin: numbers},
	)
	const durations = "TestISO8601Duration"
	registerLexical(
		lexicalFunction{production: "iso8601 years and months", function: "iso8601YearsAndMonths", pin: durations},
		lexicalFunction{production: "iso8601 years", function: "iso8601Years", pin: durations},
		lexicalFunction{production: "iso8601 months", function: "iso8601Months", pin: durations},
		lexicalFunction{production: "iso8601 days", function: "iso8601Days", pin: durations},
		lexicalFunction{production: "iso8601 days and time", function: "iso8601DaysAndTime", pin: durations},
		lexicalFunction{production: "iso8601 hours", function: "iso8601Hours", pin: durations},
		lexicalFunction{production: "iso8601 minutes", function: "iso8601Minutes", pin: durations},
		lexicalFunction{production: "iso8601 seconds", function: "iso8601Seconds", pin: durations},
		lexicalFunction{production: "iso8601 sint", function: "iso8601Sint", pin: durations},
		lexicalFunction{production: "iso8601 uint", function: "iso8601Uint", pin: durations},
	)
}

// Area LIT's readings of the productions that defer to the Syntax Rules
// (readings.go), each pinned by a case of TestLITReadings.
func init() {
	const pin = "TestLITReadings"
	registerReadings(
		reading{production: "single quoted character representation", pin: pin, decision: "" +
			"A <character representation> other than a quote, or a <double single quote>, as the " +
			"double-quoted and accent-quoted representations are read. A double quote or a grave " +
			"accent is ordinary content."},
		reading{production: "double single quote", pin: pin, decision: "" +
			"Two quotes inside a single-quoted sequence stand for one quote in what it denotes, with or " +
			"without a <no escape>."},
		reading{production: "string literal character", pin: pin, decision: "" +
			"No syntax of its own. The BNF defines the production and names it in no other: the " +
			"characters of a <character string literal> are its quoted character representations, and " +
			"any character a <character representation> admits stands for itself in a string."},
		reading{production: "unsigned decimal in scientific notation", pin: pin, decision: "" +
			"A <mantissa>, E in either case, and an <exponent>, with no separator inside, as the lexer " +
			"reads the other letters of a numeric literal (the suffixes, X). Without a suffix it is an " +
			"<approximate numeric literal>; with M an exact one, with F or D an approximate one."},
		reading{production: "SQL-datetime literal", pin: pin, decision: "" +
			"No syntax of its own. DATE, TIME, DATETIME and TIMESTAMP before a character string are the " +
			"<date literal>, <time literal> and <datetime literal> already, and SQL's other spellings, " +
			"such as TIMESTAMP WITH TIME ZONE '...', have no BNF in GQL to transcribe: reading them would " +
			"be inventing syntax, so they are refused."},
		reading{production: "SQL-interval literal", pin: pin, decision: "" +
			"No syntax of its own. SQL spells an interval literal INTERVAL, a string and an <interval " +
			"qualifier>, and GQL's BNF has no <interval qualifier> to end one with, so reading one would " +
			"be inventing syntax: INTERVAL opens no literal and is refused. DURATION and a duration string " +
			"is the duration literal."},
	)
}
