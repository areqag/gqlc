package parser

import (
	"fmt"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// u4 opens a <unicode 4 digit escape value> in a test's source. It is spelled
// in two parts because tooling that writes this file has decoded the six
// characters of such an escape, written whole, into the character they name
// (review of PR #3229).
const u4 = `\` + "u"

// Area LIT's tests, and its registration with the ISO production gate
// (gate_test.go). Area LIT owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.
//
// A list or record literal runs on into area AGGL's constructors, whose trees
// its rows pin too.

func init() {
	registerArea(gateArea{name: "LIT", bead: "gqlc-ie2fj.6.15", files: []string{"lit.go"}, absentRatchet: 0})
}

func TestParseLiteral(t *testing.T) {
	testProduction(t, (*parser).parseLiteral, []productionCase{
		{name: "unsigned integer", src: "42", want: `
			SignedNumericLiteral @1:1
			  Number: ExactNumericLiteral @1:1
			    NumberParts: NumberParts
			      Text: "42"
			      Base: 10
			      Mantissa: "42"
		`},
		{name: "minus sign", src: "-1.5e3", want: `
			SignedNumericLiteral @1:1
			  Sign: Sign @1:1
			    Minus: true
			  Number: ApproximateNumericLiteral @1:2
			    NumberParts: NumberParts
			      Text: "1.5e3"
			      Base: 10
			      Mantissa: "1.5"
			      Exponent: "3"
		`},
		{name: "plus sign then a separator", src: "+ /* c */ 7M", want: `
			SignedNumericLiteral @1:1
			  Sign: Sign @1:1
			  Number: ExactNumericLiteral @1:11
			    NumberParts: NumberParts
			      Text: "7M"
			      Base: 10
			      Mantissa: "7"
			      Suffix: "M"
		`},
		{name: "general", src: "true", want: `
			BooleanLiteral @1:1
			  Value: "TRUE"
		`},
		{name: "sign alone", src: "-", err: `1:2: syntax error: found end of input, expected <unsigned numeric literal>`},
		{name: "sign before a string", src: "-'a'", err: `1:2: syntax error: found "'a'", expected <unsigned numeric literal>`},
		{name: "two signs", src: "- -1", err: `1:3: syntax error: found "-", expected <unsigned numeric literal>`},
		{name: "two minus signs open a comment", src: "--1", err: `1:4: syntax error: found end of input, expected <literal>`},
		{name: "not a literal", src: "a", err: `1:1: syntax error: found "a", expected <literal>`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected <literal>`},
	})
}

func TestParseUnsignedLiteral(t *testing.T) {
	testProduction(t, (*parser).parseUnsignedLiteral, []productionCase{
		{name: "hexadecimal", src: "0xFF_ff", want: `
			ExactNumericLiteral @1:1
			  NumberParts: NumberParts
			    Text: "0xFF_ff"
			    Base: 16
			    Mantissa: "FFff"
		`},
		{name: "null", src: "NULL", want: `NullLiteral @1:1`},
		{name: "a sign is not unsigned", src: "-1", err: `1:1: syntax error: found "-", expected <unsigned literal>`},
		{name: "accent quoted is no string", src: "`a`", err: "1:1: syntax error: found \"`a`\", expected <unsigned literal>"},
		{name: "a name", src: "a", err: `1:1: syntax error: found "a", expected <unsigned literal>`},
	})
}

func TestParseGeneralLiteral(t *testing.T) {
	testProduction(t, (*parser).parseGeneralLiteral, []productionCase{
		{name: "boolean", src: "Unknown", want: `
			BooleanLiteral @1:1
			  Value: "UNKNOWN"
		`},
		{name: "single quoted", src: "'a'", want: `
			CharacterStringLiteral @1:1
			  Value: "a"
			  Quote: single-quoted
		`},
		{name: "double quoted", src: `"a"`, want: `
			CharacterStringLiteral @1:1
			  Value: "a"
			  Quote: double-quoted
		`},
		{name: "byte string", src: "X'0a'", want: `
			ByteStringLiteral @1:1
			  Hex: "0a"
		`},
		{name: "date", src: "DATE '2024-01-01'", want: `
			DateLiteral @1:1
			  String: DateString @1:6
			    Literal: CharacterStringLiteral @1:6
			      Value: "2024-01-01"
			      Quote: single-quoted
		`},
		{name: "duration", src: "DURATION 'P1Y'", want: `
			DurationLiteral @1:1
			  String: DurationString @1:10
			    Literal: CharacterStringLiteral @1:10
			      Value: "P1Y"
			      Quote: single-quoted
			    ISO8601: ISO8601Duration
			      Form: years and months
			      Years: "1"
		`},
		{name: "null", src: "null", want: `NullLiteral @1:1`},
		{name: "list", src: "[1, 2]", want: `
			ListLiteral @1:1
			  Constructor: ListValueConstructorByEnumeration @1:1
			    Elements: ListElementList @1:2
			      Elements: [2]
			        [0] ExactNumericLiteral @1:2
			          NumberParts: NumberParts
			            Text: "1"
			            Base: 10
			            Mantissa: "1"
			        [1] ExactNumericLiteral @1:5
			          NumberParts: NumberParts
			            Text: "2"
			            Base: 10
			            Mantissa: "2"
		`},
		{name: "list with a type name", src: "GROUP LIST []", want: `
			ListLiteral @1:1
			  Constructor: ListValueConstructorByEnumeration @1:1
			    TypeName: ListValueTypeName @1:1
			      Group: true
			      Synonym: ListValueTypeNameSynonym @1:7
			        Keyword: "LIST"
		`},
		{name: "array", src: "ARRAY [1]", want: `
			ListLiteral @1:1
			  Constructor: ListValueConstructorByEnumeration @1:1
			    TypeName: ListValueTypeName @1:1
			      Synonym: ListValueTypeNameSynonym @1:1
			        Keyword: "ARRAY"
			    Elements: ListElementList @1:8
			      Elements: [1]
			        [0] ExactNumericLiteral @1:8
			          NumberParts: NumberParts
			            Text: "1"
			            Base: 10
			            Mantissa: "1"
		`},
		{name: "record", src: "{a: 1}", want: `
			RecordLiteral @1:1
			  Constructor: RecordConstructor @1:1
			    Fields: FieldsSpecification @1:1
			      Fields: FieldList @1:2
			        Fields: [1]
			          [0] Field @1:2
			            Name: Identifier @1:2
			              Name: "a"
			              Form: regular
			            Value: ExactNumericLiteral @1:5
			              NumberParts: NumberParts
			                Text: "1"
			                Base: 10
			                Mantissa: "1"
		`},
		{name: "record keyword", src: "RECORD {}", want: `
			RecordLiteral @1:1
			  Constructor: RecordConstructor @1:1
			    Record: true
			    Fields: FieldsSpecification @1:8
		`},
		{name: "a number is not general", src: "1", err: `1:1: syntax error: found "1", expected <general literal>`},
		{name: "date without its string", src: "DATE 1", err: `1:6: syntax error: found "1", expected <date string>`},
	})
}

func TestParseBooleanLiteral(t *testing.T) {
	testProduction(t, (*parser).parseBooleanLiteral, []productionCase{
		{name: "true", src: "TRUE", want: "BooleanLiteral @1:1\n  Value: \"TRUE\""},
		{name: "false, lower case", src: "false", want: "BooleanLiteral @1:1\n  Value: \"FALSE\""},
		{name: "unknown", src: "unknown", want: "BooleanLiteral @1:1\n  Value: \"UNKNOWN\""},
		{name: "null is no boolean", src: "NULL", err: `1:1: syntax error: found "NULL", expected <boolean literal>`},
		{name: "a quoted true is a string", src: "'true'", err: `1:1: syntax error: found "'true'", expected <boolean literal>`},
	})
}

// TestParseCharacterStringLiteral pins the character string literals and
// unbrokenSingleQuoted, which decodes a single-quoted one.
func TestParseCharacterStringLiteral(t *testing.T) {
	str := func(value string, q ast.QuoteForm, noEscape bool) string {
		return ast.Dump(&ast.CharacterStringLiteral{Pos: ast.Pos{Offset: 0, Line: 1, Column: 1}, Value: value, Quote: q, NoEscape: noEscape})
	}
	testProduction(t, (*parser).parseCharacterStringLiteral, []productionCase{
		{name: "empty", src: "''", want: `
			CharacterStringLiteral @1:1
			  Quote: single-quoted
		`},
		{name: "plain", src: "'abc'", want: str("abc", ast.SingleQuoted, false)},
		{name: "doubled quote", src: "'it''s'", want: str("it's", ast.SingleQuoted, false)},
		{name: "only a doubled quote", src: "''''", want: str("'", ast.SingleQuoted, false)},
		{name: "other quotes are content", src: "'\"`'", want: str("\"`", ast.SingleQuoted, false)},
		{name: "escapes", src: `'a\'b\\c` + u4 + `00e9\U01F600'`, want: str("a'b\\cé\U0001F600", ast.SingleQuoted, false)},
		{name: "non-ASCII and a tab", src: "'日本\t語'", want: str("日本\t語", ast.SingleQuoted, false)},
		{name: "no escape", src: `@'a\nb'`, want: str(`a\nb`, ast.SingleQuoted, true)},
		{name: "no escape, doubled quote", src: `@'a''b\'`, want: str(`a'b\`, ast.SingleQuoted, true)},
		{name: "double quoted", src: `"a""b\tc"`, want: str("a\"b\tc", ast.DoubleQuoted, false)},
		{name: "double quoted, no escape", src: `@"a\t"`, want: str(`a\t`, ast.DoubleQuoted, true)},
		{name: "unknown escape", src: `'ab\qc'`, err: `1:4: syntax error: unrecognised escape in a character string literal: found "\\q"`},
		{name: "escape after a doubled quote", src: `'''\x'`, err: `1:4: syntax error: unrecognised escape in a character string literal: found "\\x"`},
		{name: "short unicode escape", src: `'\u12'`, err: `1:2: syntax error: unrecognised escape in a character string literal: found "\\u"`},
		{name: "upper U takes six digits", src: `'\U1234'`, err: `1:2: syntax error: unrecognised escape in a character string literal: found "\\U"`},
		{name: "surrogate", src: `'\uD800'`, err: `1:2: syntax error: escape in a character string literal denotes no character: found "\\uD800"`},
		{name: "past Unicode", src: `'\U110000'`, err: `1:2: syntax error: escape in a character string literal denotes no character: found "\\U110000"`},
		{name: "escape position counts code points", src: "'é\\z'", err: `1:3: syntax error: unrecognised escape in a character string literal: found "\\z"`},
		// Found ends with the escaped character, not inside it (bd
		// gqlc-ie2fj.6.15.1).
		{name: "escape of a two-byte character", src: `'\é'`, err: `1:2: syntax error: unrecognised escape in a character string literal: found "\\é"`},
		{name: "escape of a four-byte character", src: "'a\\\U0001F600'", err: `1:3: syntax error: unrecognised escape in a character string literal: found "\\😀"`},
		{name: "a broken byte after an escape is the lexer's", src: "'\\\xff'", err: `1:3: syntax error: source is not valid UTF-8: found "\xff"`},
		{name: "escape on a later line", src: "\n  'a\\z'", err: `2:5: syntax error: unrecognised escape in a character string literal: found "\\z"`},
		{name: "unclosed", src: "'abc", err: `1:1: syntax error: string literal is not closed on its line: found "'"`},
		{name: "line break", src: "'a\nb'", err: `1:1: syntax error: string literal is not closed on its line: found "'"`},
		{name: "escaped quote does not close", src: `'a\'`, err: `1:1: syntax error: string literal is not closed on its line: found "'"`},
		{name: "accent quoted", src: "`a`", err: "1:1: syntax error: found \"`a`\", expected <character string literal>"},
		{name: "a word", src: "abc", err: `1:1: syntax error: found "abc", expected <character string literal>`},
	})
	testProduction(t, (*parser).parseSingleQuotedCharacterSequence, []productionCase{
		{name: "single", src: "@''", want: `
			CharacterStringLiteral @1:1
			  Quote: single-quoted
			  NoEscape: true
		`},
		{name: "double quoted is not single", src: `"a"`, err: `1:1: syntax error: found "\"a\"", expected <single quoted character sequence>`},
	})
}

// TestLITEscapes pins every <escaped character> in a character string
// literal: unescape decodes them, for strings as for delimited identifiers.
func TestLITEscapes(t *testing.T) {
	for _, c := range []struct{ production, src, value string }{
		{"escaped reverse solidus", `'\\'`, `\`},
		{"escaped quote", `'\''`, `'`},
		{"escaped double quote", `'\"'`, `"`},
		{"escaped grave accent", "'\\`'", "`"},
		{"escaped tab", `'\t'`, "\t"},
		{"escaped backspace", `'\b'`, "\b"},
		{"escaped newline", `'\n'`, "\n"},
		{"escaped carriage return", `'\r'`, "\r"},
		{"escaped form feed", `'\f'`, "\f"},
		{"unicode 4 digit escape value", `'` + u4 + `00Df'`, "ß"},
		{"unicode 4 digit escape value", `'a` + u4 + `0042c'`, "aBc"},
		{"unicode 6 digit escape value", `'\U10FFFF'`, "\U0010FFFF"},
		{"unicode escape value", `'` + u4 + `0041\U000042'`, "AB"},
		{"escaped character", `'\t\\\n'`, "\t\\\n"},
	} {
		p, err := newParser([]byte(c.src), nil)
		mustNoError(t, err)
		s, err := p.parseCharacterStringLiteral()
		mustNoError(t, p.finish(err), "<%s> %s", c.production, c.src)
		mustEqual(t, c.value, s.Value, "<%s> %s", c.production, c.src)
	}
	for _, src := range []string{`'\T'`, `'\N'`, `'\x41'`, `'\ '`, `'\0'`} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		_, err = p.parseCharacterStringLiteral()
		mustErrorText(t, p.finish(err), `1:2: syntax error: unrecognised escape in a character string literal: found "\\`+src[2:3]+`"`, "%s", src)
	}
}

func TestParseByteStringLiteral(t *testing.T) {
	testProduction(t, (*parser).parseByteStringLiteral, []productionCase{
		{name: "empty", src: "X''", want: `ByteStringLiteral @1:1`},
		{name: "spaces only", src: "x'   '", want: `ByteStringLiteral @1:1`},
		{name: "digits", src: "X'00fF'", want: "ByteStringLiteral @1:1\n  Hex: \"00fF\""},
		{name: "spaces anywhere", src: "X' 0 a  1b '", want: "ByteStringLiteral @1:1\n  Hex: \"0a1b\""},
		{name: "parts", src: "X'01'\n  '02' /* ' */ '' -- '\n 'ab'", want: "ByteStringLiteral @1:1\n  Hex: \"0102ab\""},
		{name: "odd digits", src: "X'abc'", err: `1:6: syntax error: a byte string literal's part holds an odd number of hex digits: found "'", expected <hex digit>`},
		{name: "a pair may not span parts", src: "X'a' 'b'", err: `1:4: syntax error: a byte string literal's part holds an odd number of hex digits: found "'", expected <hex digit>`},
		{name: "not hex", src: "X'0g'", err: `1:4: syntax error: a byte string literal holds hex digits and spaces only: found "g"`},
		{name: "a tab is no space", src: "X'0\t1'", err: `1:4: syntax error: a byte string literal holds hex digits and spaces only: found "\t"`},
		{name: "non-ASCII", src: "X'é'", err: `1:3: syntax error: a byte string literal holds hex digits and spaces only: found "é"`},
		{name: "in a later part", src: "X'00'\n'zz'", err: `2:2: syntax error: a byte string literal holds hex digits and spaces only: found "z"`},
		{name: "unclosed", src: "X'00", err: `1:2: syntax error: string literal is not closed on its line: found "'"`},
		{name: "a string", src: "'00'", err: `1:1: syntax error: found "'00'", expected <byte string literal>`},
	})
	b := &ast.ByteStringLiteral{Hex: "00fF7a"}
	mustEqual(t, []byte{0x00, 0xff, 0x7a}, b.Bytes())
}

func TestParseNumericLiterals(t *testing.T) {
	testProduction(t, (*parser).parseSign, []productionCase{
		{name: "plus", src: "+", want: `Sign @1:1`},
		{name: "minus", src: "-", want: "Sign @1:1\n  Minus: true"},
		{name: "not a sign", src: "*", err: `1:1: syntax error: found "*", expected <sign>`},
		{name: "an arrow is no sign", src: "->", err: `1:1: syntax error: found "->", expected <sign>`},
	})
	testProduction(t, (*parser).parseSignedNumericLiteral, []productionCase{
		{name: "unsigned", src: "1", want: `
			SignedNumericLiteral @1:1
			  Number: ExactNumericLiteral @1:1
			    NumberParts: NumberParts
			      Text: "1"
			      Base: 10
			      Mantissa: "1"
		`},
		{name: "a word", src: "a", err: `1:1: syntax error: found "a", expected <signed numeric literal>`},
	})
	exact := func(text, mantissa, exponent, suffix string, base ast.IntegerBase) string {
		return ast.Dump(&ast.ExactNumericLiteral{Pos: ast.Pos{Line: 1, Column: 1}, NumberParts: ast.NumberParts{Text: text, Base: base, Mantissa: mantissa, Exponent: exponent, Suffix: suffix}})
	}
	approx := func(text, mantissa, exponent, suffix string) string {
		return ast.Dump(&ast.ApproximateNumericLiteral{Pos: ast.Pos{Line: 1, Column: 1}, NumberParts: ast.NumberParts{Text: text, Base: ast.Decimal, Mantissa: mantissa, Exponent: exponent, Suffix: suffix}})
	}
	testProduction(t, (*parser).parseUnsignedNumericLiteral, []productionCase{
		{name: "exact", src: "1.5", want: exact("1.5", "1.5", "", "", ast.Decimal)},
		{name: "approximate", src: "1.5d", want: approx("1.5d", "1.5", "", "D")},
		{name: "a word", src: "a", err: `1:1: syntax error: found "a", expected <unsigned numeric literal>`},
	})
	testProduction(t, (*parser).parseExactNumericLiteral, []productionCase{
		{name: "decimal integer", src: "1_000", want: exact("1_000", "1000", "", "", ast.Decimal)},
		{name: "octal", src: "0o_7_7", want: exact("0o_7_7", "77", "", "", ast.Octal)},
		{name: "binary", src: "0b1010", want: exact("0b1010", "1010", "", "", ast.Binary)},
		{name: "common notation", src: "3.14", want: exact("3.14", "3.14", "", "", ast.Decimal)},
		{name: "trailing period", src: "3.", want: exact("3.", "3.", "", "", ast.Decimal)},
		{name: "leading period", src: ".5", want: exact(".5", ".5", "", "", ast.Decimal)},
		{name: "common notation, suffix", src: "1_0.2_5m", want: exact("1_0.2_5m", "10.25", "", "M", ast.Decimal)},
		{name: "integer, suffix", src: "12M", want: exact("12M", "12", "", "M", ast.Decimal)},
		{name: "scientific, suffix", src: "1.5E-3M", want: exact("1.5E-3M", "1.5", "-3", "M", ast.Decimal)},
		{name: "approximate is not exact", src: "1e3", err: `1:1: syntax error: found "1e3", expected <exact numeric literal>`},
		{name: "float suffix is not exact", src: "1F", err: `1:1: syntax error: found "1F", expected <exact numeric literal>`},
	})
	testProduction(t, (*parser).parseApproximateNumericLiteral, []productionCase{
		{name: "scientific", src: "1e10", want: approx("1e10", "1", "10", "")},
		{name: "scientific, signed exponent", src: "2.5E+0_1", want: approx("2.5E+0_1", "2.5", "+01", "")},
		{name: "scientific, trailing period", src: "1.e2", want: approx("1.e2", "1.", "2", "")},
		{name: "scientific, leading period", src: ".1e2", want: approx(".1e2", ".1", "2", "")},
		{name: "scientific, suffix", src: "1e2d", want: approx("1e2d", "1", "2", "D")},
		{name: "common notation, suffix", src: "1.5F", want: approx("1.5F", "1.5", "", "F")},
		{name: "integer, suffix", src: "7d", want: approx("7d", "7", "", "D")},
		{name: "exact is not approximate", src: "1.5", err: `1:1: syntax error: found "1.5", expected <approximate numeric literal>`},
		{name: "integer is not approximate", src: "0x1", err: `1:1: syntax error: found "0x1", expected <approximate numeric literal>`},
	})
	// The lexer refuses what is not a numeric literal, so it never reaches the
	// parse functions.
	testProduction(t, (*parser).parseUnsignedNumericLiteral, []productionCase{
		{name: "letter after", src: "1e2x", err: `1:4: syntax error: a numeric literal must be followed by a separator or a symbol: found "x"`},
		{name: "two suffixes", src: "1MF", err: `1:2: syntax error: a numeric literal must be followed by a separator or a symbol: found "M"`},
		{name: "exponent with no digits", src: "1e", err: `1:2: syntax error: a numeric literal must be followed by a separator or a symbol: found "e"`},
		{name: "trailing underscore", src: "1_", err: `1:1: syntax error: malformed numeric literal: found "1"`},
	})
}

// TestNumberParts pins the lexical functions that split a decimal numeric
// literal: <mantissa>, <unsigned decimal in common notation>, <exponent>,
// <signed decimal integer> and the two suffixes.
func TestNumberParts(t *testing.T) {
	for s, want := range map[string]int{
		"1.5": 3, "1.": 2, ".5": 2, "1_0.0_1e": 7, "1": 0, ".": 0, "._1": 0, "1..": 2, "": 0, "a.1": 0,
	} {
		mustEqual(t, want, commonNotationLength(s), "<unsigned decimal in common notation> %q", s)
	}
	for s, want := range map[string]int{"1.5e": 3, "12e": 2, ".5": 2, "1_2": 3, "1__2": 1, "_1": 0, "e": 0} {
		mustEqual(t, want, mantissaLength(s), "<mantissa> %q", s)
	}
	for s, want := range map[string]int{"+1": 2, "-1_0M": 4, "12": 2, "+": 0, "-_1": 0, "": 0, "1.5": 1} {
		mustEqual(t, want, signedDecimalIntegerLength(s), "<signed decimal integer> %q", s)
		mustEqual(t, want, exponentLength(s), "<exponent> %q", s)
	}
	for s, want := range map[string]bool{"M": true, "m": true, "F": false, "MM": false, "": false} {
		mustEqual(t, want, isExactNumberSuffix(s), "<exact number suffix> %q", s)
	}
	for s, want := range map[string]bool{"F": true, "f": true, "D": true, "d": true, "M": false, "FD": false, "E": false} {
		mustEqual(t, want, isApproximateNumberSuffix(s), "<approximate number suffix> %q", s)
	}
	// Every literal the lexer reads as a tokNumber splits into parts.
	for _, src := range []string{"1.", ".5", "1.5", "1e5", "1E+5", "1e-5", "1.e5", ".5e5", "1M", "1F", "1D", "1.5M", "1e5M", "1e5F", "1_000.000_1e1_0d"} {
		toks := lex(src)
		mustEqual(t, tokNumber, toks[0].kind, "%q", src)
		_, _, ok := numberParts(toks[0].text)
		mustTrue(t, ok, "numberParts refuses %q, which the lexer reads", src)
	}
	_, _, ok := numberParts("1x")
	mustTrue(t, !ok, "numberParts takes 1x")
	_, _, ok = numberParts("1e")
	mustTrue(t, !ok, "numberParts takes 1e")
	_, _, ok = numberParts("x")
	mustTrue(t, !ok, "numberParts takes x")
}

func TestParseTemporalLiterals(t *testing.T) {
	testProduction(t, (*parser).parseTemporalLiteral, []productionCase{
		{name: "time", src: "TIME '12:00'", want: `
			TimeLiteral @1:1
			  String: TimeString @1:6
			    Literal: CharacterStringLiteral @1:6
			      Value: "12:00"
			      Quote: single-quoted
		`},
		{name: "datetime", src: "datetime \"2024-01-01T00:00\"", want: `
			DatetimeLiteral @1:1
			  String: DatetimeString @1:10
			    Literal: CharacterStringLiteral @1:10
			      Value: "2024-01-01T00:00"
			      Quote: double-quoted
		`},
		{name: "timestamp", src: "TIMESTAMP '2024-01-01 00:00'", want: `
			DatetimeLiteral @1:1
			  Timestamp: true
			  String: DatetimeString @1:11
			    Literal: CharacterStringLiteral @1:11
			      Value: "2024-01-01 00:00"
			      Quote: single-quoted
		`},
		{name: "date, no escape", src: "DATE @'x'", want: `
			DateLiteral @1:1
			  String: DateString @1:6
			    Literal: CharacterStringLiteral @1:6
			      Value: "x"
			      Quote: single-quoted
			      NoEscape: true
		`},
		{name: "the value is not checked", src: "DATE 'not a date'", want: `
			DateLiteral @1:1
			  String: DateString @1:6
			    Literal: CharacterStringLiteral @1:6
			      Value: "not a date"
			      Quote: single-quoted
		`},
		{name: "duration is not temporal", src: "DURATION 'P1D'", err: `1:1: syntax error: found "DURATION", expected <temporal literal>`},
		{name: "time without a string", src: "TIME", err: `1:5: syntax error: found end of input, expected <time string>`},
		{name: "date before a parenthesis", src: "DATE ('x')", err: `1:6: syntax error: found "(", expected <date string>`},
		{name: "datetime with a name", src: "DATETIME `x`", err: "1:10: syntax error: found \"`x`\", expected <datetime string>"},
	})
	testProduction(t, (*parser).parseDateLiteral, []productionCase{
		{name: "time is no date", src: "TIME 'x'", err: `1:1: syntax error: found "TIME", expected DATE`},
	})
	testProduction(t, (*parser).parseTimeLiteral, []productionCase{
		{name: "date is no time", src: "DATE 'x'", err: `1:1: syntax error: found "DATE", expected TIME`},
	})
	testProduction(t, (*parser).parseDatetimeLiteral, []productionCase{
		{name: "date is no datetime", src: "DATE 'x'", err: `1:1: syntax error: found "DATE", expected DATETIME or TIMESTAMP`},
	})
	for name, parse := range map[string]func(*parser) (ast.Node, error){
		"date string":      func(p *parser) (ast.Node, error) { return widen[ast.Node](p.parseDateString()) },
		"time string":      func(p *parser) (ast.Node, error) { return widen[ast.Node](p.parseTimeString()) },
		"datetime string":  func(p *parser) (ast.Node, error) { return widen[ast.Node](p.parseDatetimeString()) },
		"time zone string": func(p *parser) (ast.Node, error) { return widen[ast.Node](p.parseTimeZoneString()) },
		"duration string":  func(p *parser) (ast.Node, error) { return widen[ast.Node](p.parseDurationString()) },
	} {
		t.Run(name, func(t *testing.T) {
			testProduction(t, parse, []productionCase{
				{name: "a number", src: "1", err: `1:1: syntax error: found "1", expected <` + name + `>`},
				{name: "accent quoted", src: "`x`", err: "1:1: syntax error: found \"`x`\", expected <" + name + ">"},
				{name: "bad escape", src: `'\q'`, err: `1:2: syntax error: unrecognised escape in a character string literal: found "\\q"`},
			})
			p, err := newParser([]byte(" 'x'"), nil)
			mustNoError(t, err)
			n, err := parse(p)
			mustNoError(t, err)
			mustEqual(t, ast.Pos{Offset: 1, Line: 1, Column: 2}, n.Position())
		})
	}
	testProduction(t, (*parser).parseTimeZoneString, []productionCase{
		{name: "offset", src: "'+05:30'", want: `
			TimeZoneString @1:1
			  Literal: CharacterStringLiteral @1:1
			    Value: "+05:30"
			    Quote: single-quoted
		`},
	})
}

func TestParseDurationLiteral(t *testing.T) {
	testProduction(t, (*parser).parseDurationLiteral, []productionCase{
		{name: "days and time", src: "duration 'P1DT2H3M4.5S'", want: `
			DurationLiteral @1:1
			  String: DurationString @1:10
			    Literal: CharacterStringLiteral @1:10
			      Value: "P1DT2H3M4.5S"
			      Quote: single-quoted
			    ISO8601: ISO8601Duration
			      Form: days and time
			      Days: "1"
			      Hours: "2"
			      Minutes: "3"
			      Seconds: "4.5"
		`},
		{name: "not ISO 8601 is kept, unread", src: "DURATION '1 day'", want: `
			DurationLiteral @1:1
			  String: DurationString @1:10
			    Literal: CharacterStringLiteral @1:10
			      Value: "1 day"
			      Quote: single-quoted
		`},
		{name: "no string", src: "DURATION (1)", err: `1:10: syntax error: found "(", expected <duration string>`},
		{name: "no keyword", src: "'P1D'", err: `1:1: syntax error: found "'P1D'", expected DURATION`},
	})
}

// TestISO8601Duration pins the lexical functions that read a duration
// string's value: <iso8601 years and months>, <iso8601 days and time>, and the
// components and numbers inside them.
func TestISO8601Duration(t *testing.T) {
	ym := func(y, m string) *ast.ISO8601Duration {
		return &ast.ISO8601Duration{Form: ast.YearsAndMonths, Years: y, Months: m}
	}
	dt := func(d, h, m, s string) *ast.ISO8601Duration {
		return &ast.ISO8601Duration{Form: ast.DaysAndTime, Days: d, Hours: h, Minutes: m, Seconds: s}
	}
	for s, want := range map[string]*ast.ISO8601Duration{
		"P":              ym("", ""),
		"P1Y":            ym("1", ""),
		"P2M":            ym("", "2"),
		"P1Y2M":          ym("1", "2"),
		"P-1Y-2M":        ym("-1", "-2"),
		"P1_0Y":          ym("10", ""),
		"PT":             dt("", "", "", ""),
		"P3DT":           dt("3", "", "", ""),
		"PT4H":           dt("", "4", "", ""),
		"PT5M":           dt("", "", "5", ""),
		"PT6S":           dt("", "", "", "6"),
		"PT6.25S":        dt("", "", "", "6.25"),
		"P1DT-2H3M-4S":   dt("1", "-2", "3", "-4"),
		"P1D":            nil, // days need the T
		"P1M1Y":          nil, // years come first
		"P1Y1D":          nil, // the forms do not mix
		"PT1H1H":         nil,
		"PT1.S":          nil, // a period needs digits after it
		"PT.5S":          nil,
		"P+1Y":           nil, // an <iso8601 sint> takes no plus sign
		"P1.5Y":          nil, // only seconds take a fraction
		"PT1S ":          nil,
		" PT1S":          nil,
		"1Y":             nil,
		"":               nil,
		"P1Y2M3DT4H5M6S": nil, // ISO 8601 allows it; GQL's BNF spells no such form
		// The designators are upper case only (bd gqlc-ie2fj.6.15.2): they
		// are characters of a string's value, where the lexer's case rule for
		// key words does not reach.
		"p-1y-2m": nil,
		"pt1h":    nil,
		"p1y":     nil,
		"P1y":     nil,
		"PT1h":    nil,
		"Pt1H":    nil,
	} {
		mustEqual(t, want, iso8601Duration(s), "%q", s)
	}
	r := &iso8601Reader{s: "12Y"}
	v, ok := r.iso8601Years()
	mustTrue(t, ok && v == "12" && r.i == 3, "<iso8601 years> 12Y: %q %v %d", v, ok, r.i)
	r = &iso8601Reader{s: "12M"}
	_, ok = r.iso8601Years()
	mustTrue(t, !ok && r.i == 0, "<iso8601 years> moved past 12M")
	r = &iso8601Reader{s: "-"}
	_, ok = r.iso8601Sint()
	mustTrue(t, !ok && r.i == 0, "<iso8601 sint> moved past a lone minus sign")
	r = &iso8601Reader{s: "-3"}
	v, ok = r.iso8601Sint()
	mustTrue(t, ok && v == "-3", "<iso8601 sint> -3: %q", v)
	r = &iso8601Reader{s: "-3"}
	_, ok = r.iso8601Uint()
	mustTrue(t, !ok, "<iso8601 uint> takes a minus sign")
	r = &iso8601Reader{s: "1.5"}
	_, ok = r.iso8601Seconds()
	mustTrue(t, !ok && r.i == 0, "<iso8601 seconds> without S")
	r = &iso8601Reader{s: "1M"}
	_, ok = r.iso8601Minutes()
	mustTrue(t, ok, "<iso8601 minutes> 1M")
	r = &iso8601Reader{s: "1M"}
	_, ok = r.iso8601Months()
	mustTrue(t, ok, "<iso8601 months> 1M")
	r = &iso8601Reader{s: "1D"}
	_, ok = r.iso8601Days()
	mustTrue(t, ok, "<iso8601 days> 1D")
	r = &iso8601Reader{s: "1H"}
	_, ok = r.iso8601Hours()
	mustTrue(t, ok, "<iso8601 hours> 1H")
	r = &iso8601Reader{s: "P1Y"}
	_, ok = r.iso8601DaysAndTime()
	mustTrue(t, !ok, "<iso8601 days and time> P1Y")
	r = &iso8601Reader{s: "T1H"}
	_, ok = r.iso8601YearsAndMonths()
	mustTrue(t, !ok, "<iso8601 years and months> T1H")
}

func TestParseNullLiteral(t *testing.T) {
	testProduction(t, (*parser).parseNullLiteral, []productionCase{
		{name: "upper", src: "NULL", want: `NullLiteral @1:1`},
		{name: "mixed case", src: "nUlL", want: `NullLiteral @1:1`},
		{name: "quoted", src: "'NULL'", err: `1:1: syntax error: found "'NULL'", expected NULL`},
	})
}

func TestParseListAndRecordLiterals(t *testing.T) {
	testProduction(t, (*parser).parseListLiteral, []productionCase{
		{name: "empty", src: "[]", want: `
			ListLiteral @1:1
			  Constructor: ListValueConstructorByEnumeration @1:1
		`},
		{name: "not a list", src: "1", err: `1:1: syntax error: found "1", expected GROUP, LIST, ARRAY or "["`},
	})
	testProduction(t, (*parser).parseRecordLiteral, []productionCase{
		{name: "empty", src: "{}", want: `
			RecordLiteral @1:1
			  Constructor: RecordConstructor @1:1
			    Fields: FieldsSpecification @1:1
		`},
		{name: "not a record", src: "1", err: `1:1: syntax error: found "1", expected RECORD or "{"`},
	})
}

// TestLiteralPrimary pins the unsigned literals the engine takes as a primary,
// a double-quoted sequence among them, and the ones it leaves to area AGGL: a
// list or record literal (lit.go).
func TestLiteralPrimary(t *testing.T) {
	for src, want := range map[string]bool{
		"1": true, "1.5e3": true, "'a'": true, "@'a'": true, "X'00'": true,
		"TRUE": true, "false": true, "Unknown": true, "NULL": true,
		"DATE '2024-01-01'": true, "TIME \"12:00\"": true, "DATETIME 'x'": true, "TIMESTAMP 'x'": true,
		"DURATION 'P1D'": true,
		`"a"`:            true, "`a`": false, "[1]": false, "LIST [1]": false, "{a: 1}": false, "RECORD {}": false,
		"DATE ('x')": false, "DURATION (x)": false, "DATE": false, "TIME `x`": false, "a": false, "-1": false,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustEqual(t, want, p.atLiteralPrimary(), "%q", src)
	}
	// With every area's rules: a double-quoted sequence is a character string
	// literal, since a <binding variable> is a <regular identifier>; an
	// accent-quoted one is neither, so no primary (bd gqlc-ie2fj.6.20).
	testProduction(t, parseExpression, []productionCase{
		{name: "a double-quoted sequence is a string", src: `a = "x"`, want: `
			BinaryExpression @1:1
			  Operator: "="
			  Left: BindingVariableReference @1:1
			    Variable: Identifier @1:1
			      Name: "a"
			      Form: regular
			  Right: CharacterStringLiteral @1:5
			    Value: "x"
			    Quote: double-quoted
		`},
		{name: "an accent-quoted sequence is no primary", src: "`x`", err: "1:1: syntax error: found \"`x`\", expected <value expression primary>"},
	})
	testProduction(t, (*parser).literalExpression, []productionCase{
		{name: "a literal operand", src: "1 + 2.5", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: ExactNumericLiteral @1:1
			    NumberParts: NumberParts
			      Text: "1"
			      Base: 10
			      Mantissa: "1"
			  Right: ExactNumericLiteral @1:5
			    NumberParts: NumberParts
			      Text: "2.5"
			      Base: 10
			      Mantissa: "2.5"
		`},
		{name: "a negative number is a sign and a literal", src: "-1", want: `
			UnaryExpression @1:1
			  Operator: "-"
			  Operand: ExactNumericLiteral @1:2
			    NumberParts: NumberParts
			      Text: "1"
			      Base: 10
			      Mantissa: "1"
		`},
		{name: "strings and a date", src: "'a' || DATE 'x'", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: CharacterStringLiteral @1:1
			    Value: "a"
			    Quote: single-quoted
			  Right: DateLiteral @1:8
			    String: DateString @1:13
			      Literal: CharacterStringLiteral @1:13
			        Value: "x"
			        Quote: single-quoted
		`},
		{name: "booleans", src: "TRUE AND NOT unknown", want: `
			BinaryExpression @1:1
			  Operator: "AND"
			  Left: BooleanLiteral @1:1
			    Value: "TRUE"
			  Right: UnaryExpression @1:10
			    Operator: "NOT"
			    Operand: BooleanLiteral @1:14
			      Value: "UNKNOWN"
		`},
		{name: "a bad escape in an operand", src: `1 + '\q'`, err: `1:6: syntax error: unrecognised escape in a character string literal: found "\\q"`},
	})
}

// literalExpression reads a value expression whose primaries are literals, for
// TestLiteralPrimary.
func (p *parser) literalExpression() (ast.ValueExpression, error) {
	return p.expression(setValueExpression)
}

// TestLITReadings pins area LIT's readings of the productions that defer to
// the Syntax Rules (lit.go).
func TestLITReadings(t *testing.T) {
	str := func(t *testing.T, src string) (*ast.CharacterStringLiteral, error) {
		t.Helper()
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		s, err := p.parseCharacterStringLiteral()
		return s, p.finish(err)
	}
	t.Run("single quoted character representation", func(t *testing.T) {
		s, err := str(t, "'\"`\t日'")
		mustNoError(t, err)
		mustEqual(t, "\"`\t日", s.Value)
	})
	t.Run("double single quote", func(t *testing.T) {
		for src, want := range map[string]string{"'a''b'": "a'b", "@'a''b'": "a'b", "''''''": "''"} {
			s, err := str(t, src)
			mustNoError(t, err)
			mustEqual(t, want, s.Value, "%s", src)
		}
	})
	t.Run("string literal character", func(t *testing.T) {
		s, err := str(t, "'a 1 _ ü \u200e $ @ \x01'")
		mustNoError(t, err)
		mustEqual(t, "a 1 _ ü \u200e $ @ \x01", s.Value)
	})
	t.Run("unsigned decimal in scientific notation", func(t *testing.T) {
		sci := func(kind, text, suffix string) string {
			s := kind + "NumericLiteral @1:1\n  NumberParts: NumberParts\n    Text: \"" + text +
				"\"\n    Base: 10\n    Mantissa: \"1\"\n    Exponent: \"2\"\n"
			if suffix != "" {
				s += "    Suffix: \"" + suffix + "\"\n"
			}
			return s
		}
		testProduction(t, (*parser).parseUnsignedNumericLiteral, []productionCase{
			{name: "upper E", src: "1E2", want: sci("Approximate", "1E2", "")},
			{name: "lower e", src: "1e2", want: sci("Approximate", "1e2", "")},
			{name: "exact suffix", src: "1e2M", want: sci("Exact", "1e2M", "M")},
			{name: "approximate suffix", src: "1e2F", want: sci("Approximate", "1e2F", "F")},
		})
		toks := lex("1 e2")
		mustEqual(t, tokInteger, toks[0].kind, "a separator ends the mantissa")
		mustEqual(t, tokWord, toks[1].kind, "a separator ends the mantissa")
	})
	t.Run("SQL-datetime literal", func(t *testing.T) {
		x := func(col int) string {
			return fmt.Sprintf("    Literal: CharacterStringLiteral @1:%d\n      Value: \"x\"\n      Quote: single-quoted\n", col)
		}
		testProduction(t, (*parser).parseGeneralLiteral, []productionCase{
			{name: "date", src: "DATE 'x'", want: "DateLiteral @1:1\n  String: DateString @1:6\n" + x(6)},
			{name: "time", src: "TIME 'x'", want: "TimeLiteral @1:1\n  String: TimeString @1:6\n" + x(6)},
			{name: "timestamp", src: "TIMESTAMP 'x'", want: "DatetimeLiteral @1:1\n  Timestamp: true\n  String: DatetimeString @1:11\n" + x(11)},
			{name: "with time zone", src: "TIMESTAMP WITH TIME ZONE 'x'", err: `1:11: syntax error: found "WITH", expected <datetime string>`},
			{name: "without time zone", src: "TIME WITHOUT TIME ZONE 'x'", err: `1:6: syntax error: found "WITHOUT", expected <time string>`},
		})
	})
	t.Run("SQL-interval literal", func(t *testing.T) {
		testProduction(t, (*parser).parseLiteral, []productionCase{
			{name: "interval", src: "INTERVAL '1' DAY", err: `1:1: syntax error: found "INTERVAL", expected <literal>`},
			{name: "duration", src: "DURATION 'PT1H'", want: `
				DurationLiteral @1:1
				  String: DurationString @1:10
				    Literal: CharacterStringLiteral @1:10
				      Value: "PT1H"
				      Quote: single-quoted
				    ISO8601: ISO8601Duration
				      Form: days and time
				      Hours: "1"
			`},
		})
		p, err := newParser([]byte("INTERVAL '1' DAY"), nil)
		mustNoError(t, err)
		mustTrue(t, !p.atLiteralPrimary(), "INTERVAL opens a primary")
	})
}
