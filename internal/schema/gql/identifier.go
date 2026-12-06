package gql

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// decodeDelimited resolves the body of a delimited identifier — the text between
// the delimiters — to the characters it denotes: a doubled delimiter is one, and
// a reverse solidus opens an escape (<escaped character>).
//
// Only the identifier's OWN delimiter doubles. The other two quote characters are
// ordinary content here, so `""` inside an accent-quoted name is two double
// quotes and not one.
//
// Every byte that triggers a decision is ASCII, and UTF-8 never encodes an ASCII
// byte inside a multi-byte rune, so a byte walk cannot cut a rune in half and
// non-ASCII content copies through verbatim.
func decodeDelimited(body string, delim byte) (string, error) {
	var b strings.Builder
	b.Grow(len(body))
	for i := 0; i < len(body); {
		switch c := body[i]; {
		case c == delim && i+1 < len(body) && body[i+1] == delim:
			b.WriteByte(delim)
			i += 2
		case c == '\\':
			r, width, err := unescape(body[i:])
			if err != nil {
				return "", err
			}
			b.WriteRune(r)
			i += width
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), nil
}

// unescape decodes the escape sequence at the head of s, returning the character
// it denotes and the bytes consumed.
//
// The malformed arms are unreachable through the lexer: an escape it does not
// recognise ends the token, so ESCAPED_CHARACTER's eleven forms are the only ones
// that arrive here. They refuse rather than copy the bytes through, because a
// decoder that passes an escape it could not read mints a name from a shape it
// did not understand.
//
// The \u/\U range check is not of that kind, and is why this can fail at all:
// \uD800 is four hex digits, so it lexes, and it denotes an unpaired surrogate —
// no character. Writing it out would give U+FFFD, a name shared with every other
// unreadable escape and equal to none of them.
func unescape(s string) (rune, int, error) {
	if len(s) < 2 {
		return 0, 0, ErrIdentifierEscape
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
	return 0, 0, ErrIdentifierEscape
}

// unescapeHex decodes \uXXXX (digits == 4) or \UXXXXXX (digits == 6). The lexer
// spells both markers case-sensitively (START_UNICODE4 / START_UNICODE6 set
// caseInsensitive=false), so the two lengths cannot be confused for one another;
// the hex digits themselves are case-insensitive and ParseUint takes either.
func unescapeHex(s string, digits int) (rune, int, error) {
	width := 2 + digits
	if len(s) < width {
		return 0, 0, ErrIdentifierEscape
	}
	v, err := strconv.ParseUint(s[2:width], 16, 32)
	if err != nil {
		return 0, 0, ErrIdentifierEscape
	}
	if r := rune(v); utf8.ValidRune(r) {
		return r, width, nil
	}
	return 0, 0, ErrIdentifierEscape
}
