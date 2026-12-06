package parser

import (
	"strings"
	"unicode/utf8"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area LIT, bead gqlc-ie2fj.6.15.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area LIT owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area LIT writes it;
// area LIT replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// The scanning functions below find where area LIT's literal tokens end. The
// lexer calls them, so the input splits into the tokens ISO says it has, and
// area LIT owns them: they read LIT's sub-token productions (<single quoted
// character sequence>, <byte string literal>, <exponent>, <exact number
// suffix> and the rest). The foundation wrote them; they count towards LIT's
// productions only once area LIT registers each production it pins, with
// registerLexical from an init function in this file (doc.go). The escapes
// inside literals are decoded by unescape, which identifiers share and which
// area LIT reuses rather than duplicates.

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

// parseDateString parses a <date string>. Area TEMP calls it.
func (p *parser) parseDateString() (*ast.DateString, error) {
	return nil, p.unimplemented("date string")
}

// parseDatetimeString parses a <datetime string>. Area TEMP calls it.
func (p *parser) parseDatetimeString() (*ast.DatetimeString, error) {
	return nil, p.unimplemented("datetime string")
}

// parseDurationString parses a <duration string>. Area TEMP calls it.
func (p *parser) parseDurationString() (*ast.DurationString, error) {
	return nil, p.unimplemented("duration string")
}

// parseLiteral parses a <literal>. Area VEXP calls it.
func (p *parser) parseLiteral() (ast.Literal, error) {
	return nil, p.unimplemented("literal")
}

// parseNullLiteral parses a <null literal>. Area VEXP calls it.
func (p *parser) parseNullLiteral() (*ast.NullLiteral, error) {
	return nil, p.unimplemented("null literal")
}

// parseSign parses a <sign>. Areas BNUM and TEMP call it.
func (p *parser) parseSign() (*ast.Sign, error) {
	return nil, p.unimplemented("sign")
}

// parseTimeString parses a <time string>. Area TEMP calls it.
func (p *parser) parseTimeString() (*ast.TimeString, error) {
	return nil, p.unimplemented("time string")
}

// parseTimeZoneString parses a <time zone string>. Area PROG calls it.
func (p *parser) parseTimeZoneString() (*ast.TimeZoneString, error) {
	return nil, p.unimplemented("time zone string")
}

// parseUnsignedLiteral parses an <unsigned literal>. Area VEXP calls it.
func (p *parser) parseUnsignedLiteral() (ast.UnsignedLiteral, error) {
	return nil, p.unimplemented("unsigned literal")
}
