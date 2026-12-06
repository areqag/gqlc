package parser

import (
	"slices"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// lexCase is source whose first token must be want, compared on kind, text,
// value, form and base, and which must hold no other token.
type lexCase struct {
	src  string
	want token
}

func sym(s string) token  { return token{kind: tokSymbol, text: s} }
func word(s string) token { return token{kind: tokWord, text: s} }
func dec(s string) token  { return token{kind: tokInteger, text: s, base: ast.Decimal} }
func integer(s string, b ast.IntegerBase) token {
	return token{kind: tokInteger, text: s, base: b}
}

func num(s string) token { return token{kind: tokNumber, text: s, base: ast.Decimal} }
func str(s string) token { return token{kind: tokString, text: s} }

func dq(text, value string) token {
	return token{kind: tokDelimited, text: text, value: value, form: ast.DoubleQuotedIdentifier}
}

func aq(text, value string) token {
	return token{kind: tokDelimited, text: text, value: value, form: ast.AccentQuotedIdentifier}
}

// lexicalProductions are the foundation's productions that the lexer reads
// rather than a parse function, each with the cases that show it does. The
// production gate counts a production here as implemented (gate_test.go).
var lexicalProductions = map[string][]lexCase{
	"no escape":                       {{"@'a\\'", str("@'a\\'")}},
	"GQL language character":          {{"a", word("a")}},
	"GQL special character":           {{"&", sym("&")}},
	"GQL terminal character":          {{"a", word("a")}, {`"ü"`, dq(`"ü"`, "ü")}},
	"simple Latin letter":             {{"q", word("q")}},
	"simple Latin lower-case letter":  {{"q", word("q")}},
	"simple Latin upper-case letter":  {{"Q", word("Q")}},
	"asterisk":                        {{"*", sym("*")}},
	"dollar sign":                     {{"$p", token{kind: tokGeneralParameter, text: "$p", value: "p", form: ast.ExtendedIdentifier}}},
	"equals operator":                 {{"=", sym("=")}},
	"exclamation mark":                {{"!", sym("!")}},
	"minus sign":                      {{"-", sym("-")}},
	"percent":                         {{"%", sym("%")}},
	"plus sign":                       {{"+", sym("+")}},
	"question mark":                   {{"?", sym("?")}},
	"quote":                           {{"'a'", str("'a'")}},
	"reverse solidus":                 {{`\`, sym(`\`)}},
	"space":                           {{" ( ", sym("(")}},
	"bracket tilde right arrow":       {{"]~>", sym("]~>")}},
	"concatenation operator":          {{"||", sym("||")}},
	"multiset alternation operator":   {{"|+|", sym("|+|")}},
	"greater than operator":           {{">", sym(">")}},
	"greater than or equals operator": {{">=", sym(">=")}},
	"less than operator":              {{"<", sym("<")}},
	"less than or equals operator":    {{"<=", sym("<=")}},
	"not equals operator":             {{"<>", sym("<>")}},
	"left arrow tilde":                {{"<~", sym("<~")}},
	"left arrow tilde bracket":        {{"<~[", sym("<~[")}},
	"left minus right":                {{"<->", sym("<->")}},
	"left minus slash":                {{"<-/", sym("<-/")}},
	"left tilde slash":                {{"<~/", sym("<~/")}},
	"minus slash":                     {{"-/", sym("-/")}},
	"slash minus":                     {{"/-", sym("/-")}},
	"slash minus right":               {{"/->", sym("/->")}},
	"slash tilde":                     {{"/~", sym("/~")}},
	"slash tilde right":               {{"/~>", sym("/~>")}},
	"tilde right arrow":               {{"~>", sym("~>")}},
	"tilde slash":                     {{"~/", sym("~/")}},
	"comment":                         {{"/* a */ x", word("x")}, {"-- a\nx", word("x")}},
	"simple comment":                  {{"// a\nx", word("x")}},
	"simple comment introducer":       {{"--\nx", word("x")}, {"//\nx", word("x")}},
	"double minus sign":               {{"--\nx", word("x")}},
	"double solidus":                  {{"//\nx", word("x")}},
	"bracketed comment":               {{"/* a\nb */x", word("x")}},
	"bracketed comment introducer":    {{"/**/x", word("x")}},
	"bracketed comment terminator":    {{"/* */x", word("x")}},
	"separator":                       {{" /* a */\t-- b\n x", word("x")}},
	"keyword":                         {{"MATCH", word("MATCH")}},
	"reserved word":                   {{"match", word("match")}},
	"pre-reserved word":               {{"ABSTRACT", word("ABSTRACT")}},
	"non-reserved word":               {{"graph", word("graph")}},
	"edges synonym":                   {{"EDGES", word("EDGES")}},
	"token":                           {{"x", word("x")}, {"(", sym("(")}},
	"non-delimiter token":             {{"x", word("x")}, {"1.5", num("1.5")}},
	"delimiter token":                 {{"(", sym("(")}, {"'s'", str("'s'")}},
	"ampersand":                       {{"&", sym("&")}},
	"bracket right arrow":             {{"]->", sym("]->")}},
	"colon":                           {{":", sym(":")}},
	"comma":                           {{",", sym(",")}},
	"commercial at":                   {{"@", sym("@")}},
	"double colon":                    {{"::", sym("::")}},
	"double period":                   {{"..", sym("..")}},
	"left angle bracket":              {{"<", sym("<")}},
	"left arrow":                      {{"<-", sym("<-")}},
	"left arrow bracket":              {{"<-[", sym("<-[")}},
	"left brace":                      {{"{", sym("{")}},
	"left bracket":                    {{"[", sym("[")}},
	"left paren":                      {{"(", sym("(")}},
	"minus left bracket":              {{"-[", sym("-[")}},
	"period":                          {{".", sym(".")}},
	"right angle bracket":             {{">", sym(">")}},
	"right arrow":                     {{"->", sym("->")}},
	"right brace":                     {{"}", sym("}")}},
	"right bracket":                   {{"]", sym("]")}},
	"right bracket minus":             {{"]-", sym("]-")}},
	"right bracket tilde":             {{"]~", sym("]~")}},
	"right double arrow":              {{"=>", sym("=>")}},
	"right paren":                     {{")", sym(")")}},
	"solidus":                         {{"/", sym("/")}},
	"tilde":                           {{"~", sym("~")}},
	"tilde left bracket":              {{"~[", sym("~[")}},
	"vertical bar":                    {{"|", sym("|")}},
	"digit":                           {{"7", dec("7")}},
	"standard digit":                  {{"9", dec("9")}},
	"octal digit":                     {{"0o17", integer("0o17", ast.Octal)}},
	"binary digit":                    {{"0b10", integer("0b10", ast.Binary)}},
	"hex digit":                       {{"0x9aF", integer("0x9aF", ast.Hexadecimal)}},
	"underscore":                      {{"1_000", dec("1_000")}, {"_x", word("_x")}},
	"unsigned binary integer":         {{"0b1_0", integer("0b1_0", ast.Binary)}, {"0b_1", integer("0b_1", ast.Binary)}},
	"unsigned octal integer":          {{"0o7_7", integer("0o7_7", ast.Octal)}, {"0o_7", integer("0o_7", ast.Octal)}},
	"unsigned hexadecimal integer": {
		{"0xFF_ff", integer("0xFF_ff", ast.Hexadecimal)}, {"0x_1", integer("0x_1", ast.Hexadecimal)},
	},
	"extended identifier": {
		{"$$1a", token{kind: tokSubstitutedParameter, text: "$$1a", value: "1a", form: ast.ExtendedIdentifier}},
	},
	"double dollar sign": {
		{"$$p", token{kind: tokSubstitutedParameter, text: "$$p", value: "p", form: ast.ExtendedIdentifier}},
	},
	"double quote":                              {{`"x"`, dq(`"x"`, "x")}},
	"grave accent":                              {{"`x`", aq("`x`", "x")}},
	"double quoted character sequence":          {{`"a b"`, dq(`"a b"`, "a b")}},
	"unbroken double quoted character sequence": {{`""`, dq(`""`, "")}},
	"accent quoted character sequence":          {{"`a b`", aq("`a b`", "a b")}},
	"unbroken accent quoted character sequence": {{"``", aq("``", "")}},
}

func TestLexicalProductions(t *testing.T) {
	for prod, cases := range lexicalProductions {
		for _, c := range cases {
			lx := newLexer([]byte(c.src))
			got := lx.next()
			mustNoError(t, got.err, "<%s> %q", prod, c.src)
			got.pos = ast.Pos{}
			mustEqual(t, c.want, got, "<%s> %q", prod, c.src)
			mustEqual(t, tokEOF, lx.next().kind, "<%s> %q is one token", prod, c.src)
		}
	}
}

// lex returns every token of src up to end of input, or up to and including a
// lexical error.
func lex(src string) []token {
	lx := newLexer([]byte(src))
	var toks []token
	for {
		t := lx.next()
		toks = append(toks, t)
		if t.kind == tokEOF || t.kind == tokError {
			return toks
		}
	}
}

func TestLexerSplitsLongestFirst(t *testing.T) {
	for src, want := range map[string][]string{
		"<-[":     {"<-["},
		"<- [":    {"<-", "["},
		"]->(":    {"]->", "("},
		"]-(":     {"]-", "("},
		"-[a]->":  {"-[", "a", "]->"},
		"<>":      {"<>"},
		"a.b..c":  {"a", ".", "b", "..", "c"},
		"x=>y":    {"x", "=>", "y"},
		"a::b":    {"a", "::", "b"},
		"LIST<a>": {"LIST", "<", "a", ">"},
	} {
		var got []string
		for _, tk := range lex(src) {
			if tk.kind != tokEOF {
				got = append(got, tk.text)
			}
		}
		mustEqual(t, want, got, "%q", src)
	}
}

func TestLexerSeparators(t *testing.T) {
	toks := lex("a // to the end\n-- also\r\nb /* across\nlines */ c\u3000d\u00a0e")
	var got []string
	for _, tk := range toks[:len(toks)-1] {
		got = append(got, tk.text)
	}
	mustEqual(t, []string{"a", "b", "c", "d", "e"}, got)
}

// TestLexerPositions pins line and column: both count from 1, a column counts
// code points, and only a line feed starts a line.
func TestLexerPositions(t *testing.T) {
	toks := lex("a\n  é b\r\n/*x\n*/ \"q\"")
	want := []ast.Pos{
		{Offset: 0, Line: 1, Column: 1},
		{Offset: 4, Line: 2, Column: 3},
		{Offset: 7, Line: 2, Column: 5},
		{Offset: 17, Line: 4, Column: 4},
		{Offset: 20, Line: 4, Column: 7},
	}
	var got []ast.Pos
	for _, tk := range toks {
		got = append(got, tk.pos)
	}
	mustEqual(t, want, got)
}

func TestLexerKeepsCase(t *testing.T) {
	mustEqual(t, "CrEaTe", lex("CrEaTe")[0].text)
}

func TestLexerParameters(t *testing.T) {
	toks := lex("$x $$`a b` $\"q\"")
	mustEqual(t, token{kind: tokGeneralParameter, pos: ast.Pos{Line: 1, Column: 1}, text: "$x", value: "x", form: ast.ExtendedIdentifier}, toks[0])
	mustEqual(t, token{kind: tokSubstitutedParameter, pos: ast.Pos{Offset: 3, Line: 1, Column: 4}, text: "$$`a b`", value: "a b", form: ast.AccentQuotedIdentifier}, toks[1])
	mustEqual(t, token{kind: tokGeneralParameter, pos: ast.Pos{Offset: 11, Line: 1, Column: 12}, text: `$"q"`, value: "q", form: ast.DoubleQuotedIdentifier}, toks[2])
}

func TestLexerEscapes(t *testing.T) {
	for src, want := range map[string]string{
		`"\\\'\"\` + "`" + `"`: "\\'\"`",
		`"\t\b\n\r\f"`:         "\t\b\n\r\f",
		`"\u0041\U00004A"`:     "AJ",
		"`\"\"`":               `""`,
		"\"``\"":               "``",
		`"\u00e9x"`:            "éx",
		"\"\u00e9\u0301\"":     "\u00e9\u0301",
		"`with \\` inside`":    "with ` inside",
		`"tab	inside"`:         "tab\tinside",
		`"\u1234\u5678\u9abc"`: "\u1234\u5678\u9abc",
	} {
		toks := lex(src)
		mustEqual(t, tokDelimited, toks[0].kind, "%q: %v", src, toks[0].err)
		mustEqual(t, want, toks[0].value, "%q", src)
	}
}

// TestLexerErrors pins every lexical error: its text, so its position, and its
// sentinel where it has one.
func TestLexerErrors(t *testing.T) {
	for _, c := range []struct {
		src string
		err string
		is  error
	}{
		{`"\uD800"`, `1:2: syntax error: escape in a double-quoted sequence denotes no character: found "\\uD800"`, ErrIdentifierEscape},
		{"`\\U110000`", "1:2: syntax error: escape in a delimited identifier denotes no character: found \"\\\\U110000\"", ErrIdentifierEscape},
		{`a "\q"`, `1:4: syntax error: unrecognised escape in a double-quoted sequence: found "\\q"`, nil},
		{"a `\\q`", "1:4: syntax error: unrecognised escape in a delimited identifier: found \"\\\\q\"", nil},
		{`"\u12"`, `1:2: syntax error: unrecognised escape in a double-quoted sequence: found "\\u"`, nil},
		{`"\uzzzz"`, `1:2: syntax error: unrecognised escape in a double-quoted sequence: found "\\u"`, nil},
		{`"\`, `1:2: syntax error: unrecognised escape in a double-quoted sequence: found "\\"`, nil},
		// The escaped character whole, not its first byte (bd gqlc-ie2fj.6.15.1).
		{"`\\é`", `1:2: syntax error: unrecognised escape in a delimited identifier: found "\\é"`, nil},
		{"\"open\nx\"", `1:1: syntax error: double-quoted sequence is not closed on its line: found "\""`, nil},
		{"`open", "1:1: syntax error: delimited identifier is not closed on its line: found \"`\"", nil},
		{"a /* never", `1:3: syntax error: bracketed comment is not closed: found "/*"`, nil},
		{"a\n #", `2:2: syntax error: character cannot begin a token: found "#"`, nil},
		{"\xff", `1:1: syntax error: source is not valid UTF-8: found "\xff"`, nil},
		{"\"a\xffb\"", `1:3: syntax error: source is not valid UTF-8: found "\xff"`, nil},
		{"0x", `1:1: syntax error: malformed numeric literal: found "0x"`, nil},
		{"1_", `1:1: syntax error: malformed numeric literal: found "1"`, nil},
		{"1__0", `1:1: syntax error: malformed numeric literal: found "1"`, nil},
		{"0b2", `1:1: syntax error: malformed numeric literal: found "0b"`, nil},
		{"0x.5", `1:1: syntax error: malformed numeric literal: found "0x"`, nil},
		{"1.5_", `1:1: syntax error: malformed numeric literal: found "1.5"`, nil},
		{"1e5x", `1:4: syntax error: a numeric literal must be followed by a separator or a symbol: found "x"`, nil},
		{"7mx", `1:2: syntax error: a numeric literal must be followed by a separator or a symbol: found "m"`, nil},
		{"12ab", `1:3: syntax error: a numeric literal must be followed by a separator or a symbol: found "a"`, nil},
		{"0x1g", `1:4: syntax error: a numeric literal must be followed by a separator or a symbol: found "g"`, nil},
		{"$$", `1:1: syntax error: parameter reference has no parameter name: found "$$"`, nil},
		{"$ x", `1:1: syntax error: parameter reference has no parameter name: found "$"`, nil},
	} {
		toks := lex(c.src)
		last := toks[len(toks)-1]
		mustEqual(t, tokError, last.kind, "%q", c.src)
		mustErrorText(t, last.err, c.err, "%q", c.src)
		var se *SyntaxError
		mustErrorAs(t, last.err, &se)
		if c.is != nil {
			mustErrorIs(t, last.err, c.is, "%q", c.src)
		}
	}
}

// TestLexerStopsAtItsFirstError holds that nothing past a lexical error is
// read: the lexer reports end of input from then on.
func TestLexerStopsAtItsFirstError(t *testing.T) {
	lx := newLexer([]byte("# b"))
	mustEqual(t, tokError, lx.next().kind)
	mustEqual(t, tokEOF, lx.next().kind)
	mustEqual(t, tokEOF, lx.next().kind)
}

func TestTokenDescribe(t *testing.T) {
	mustEqual(t, "end of input", token{kind: tokEOF}.describe())
	mustEqual(t, `"GRAPH"`, word("GRAPH").describe())
	mustEqual(t, `"]->"`, sym("]->").describe())
	mustEqual(t, `"\"a\"\"b\""`, dq(`"a""b"`, `a"b`).describe())
}

func TestUnescapeIsNotReachedShort(t *testing.T) {
	_, n, err := unescape([]byte(`\`))
	mustErrorIs(t, err, errBadEscape)
	mustEqual(t, 1, n)
}

func TestLexerNumericLiterals(t *testing.T) {
	for src, want := range map[string]token{
		"12":        dec("12"),
		"1.":        num("1."),
		"1.5":       num("1.5"),
		".5":        num(".5"),
		"1_000.2_5": num("1_000.2_5"),
		"1e10":      num("1e10"),
		"1.5E-3":    num("1.5E-3"),
		"2e+1":      num("2e+1"),
		"7m":        num("7m"),
		"7.0F":      num("7.0F"),
		"1e3d":      num("1e3d"),
		"0x1F":      integer("0x1F", ast.Hexadecimal),
	} {
		toks := lex(src)
		mustLen(t, toks, 2, "%q: %v", src, toks[0].err)
		toks[0].pos = ast.Pos{}
		mustEqual(t, want, toks[0], "%q", src)
	}
	for src, want := range map[string][]string{
		"1..2":  {"1", "..", "2"},
		"a.5":   {"a", ".5"},
		"x.y":   {"x", ".", "y"},
		"1 mod": {"1", "mod"},
	} {
		var got []string
		for _, tk := range lex(src) {
			if tk.kind != tokEOF {
				got = append(got, tk.text)
			}
		}
		mustEqual(t, want, got, "%q", src)
	}
}

func TestLexerStringLiterals(t *testing.T) {
	for src, want := range map[string]token{
		`'a b'`:          str(`'a b'`),
		`'it''s'`:        str(`'it''s'`),
		`'a\'b'`:         str(`'a\'b'`),
		`'\\'`:           str(`'\\'`),
		`@'a\'`:          str(`@'a\'`),
		`X'0A 1b'`:       {kind: tokByteString, text: `X'0A 1b'`},
		"x'00'\n 'ff'":   {kind: tokByteString, text: "x'00'\n 'ff'"},
		"X'' /* c */ ''": {kind: tokByteString, text: "X'' /* c */ ''"},
	} {
		toks := lex(src)
		mustLen(t, toks, 2, "%q: %v", src, toks[0].err)
		toks[0].pos = ast.Pos{}
		mustEqual(t, want, toks[0], "%q", src)
	}
	// A byte string's next part needs a separator, and only a quote continues
	// it.
	var got []string
	for _, tk := range lex("X'00' x X'00''ab'") {
		got = append(got, tk.text)
	}
	mustEqual(t, []string{"X'00'", "x", "X'00'", "'ab'", ""}, got)
	for src, want := range map[string]string{
		"'open":     `1:1: syntax error: string literal is not closed on its line: found "'"`,
		"'a\nb'":    `1:1: syntax error: string literal is not closed on its line: found "'"`,
		"x '\\":     `1:3: syntax error: string literal is not closed on its line: found "'"`,
		"X'0\n'":    `1:2: syntax error: string literal is not closed on its line: found "'"`,
		"X'00' 'ab": `1:7: syntax error: string literal is not closed on its line: found "'"`,
	} {
		toks := lex(src)
		mustErrorText(t, toks[len(toks)-1].err, want, "%q", src)
	}
}

// readingCase is one case of a reading's pin: the tokens src lexes to, with
// positions only where pos is set, or the error the lexer stops with.
type readingCase struct {
	src  string
	toks []token
	pos  []ast.Pos
	err  string
}

func w(s string) token { return word(s) }

// lexerReadings are the cases that pin each of the lexer's readings of a
// production ISO defers to its Syntax Rules (readings.go), keyed by production.
var lexerReadings = map[string][]readingCase{
	"character representation": {
		{src: "\"a\tb\u0007 \u00e9\U0001F600\"", toks: []token{dq("\"a\tb\u0007 \u00e9\U0001F600\"", "a\tb\u0007 \u00e9\U0001F600")}},
		{src: `"a\nb"`, toks: []token{dq(`"a\nb"`, "a\nb")}},
		{src: "'a\\'b'", toks: []token{str("'a\\'b'")}},
		{src: "@'a\\'", toks: []token{str("@'a\\'")}},
		{src: "\"a\nb\"", err: `1:1: syntax error: double-quoted sequence is not closed on its line: found "\""`},
		{src: "\"a\xffb\"", err: `1:3: syntax error: source is not valid UTF-8: found "\xff"`},
		{src: "'a\xff'", err: `1:3: syntax error: source is not valid UTF-8: found "\xff"`},
		{src: "'\\\xff'", err: `1:3: syntax error: source is not valid UTF-8: found "\xff"`},
		{src: "X'\xff'", err: `1:3: syntax error: source is not valid UTF-8: found "\xff"`},
		{src: "-- \xff\nx", err: `1:4: syntax error: source is not valid UTF-8: found "\xff"`},
		{src: "/* \xff */ x", err: `1:4: syntax error: source is not valid UTF-8: found "\xff"`},
	},
	"double quoted character representation": {
		{src: "\"a`b'c\"", toks: []token{dq("\"a`b'c\"", "a`b'c")}},
	},
	"accent quoted character representation": {
		{src: "`a\"b'c`", toks: []token{aq("`a\"b'c`", "a\"b'c")}},
	},
	"double double quote": {
		{src: `"a""b"`, toks: []token{dq(`"a""b"`, `a"b`)}},
		{src: `""""`, toks: []token{dq(`""""`, `"`)}},
		{src: `"" x`, toks: []token{dq(`""`, ""), w("x")}},
	},
	"double grave accent": {
		{src: "`a``b`", toks: []token{aq("`a``b`", "a`b")}},
		{src: "`a\"\"b`", toks: []token{aq("`a\"\"b`", `a""b`)}},
	},
	"identifier start": {
		{src: "_a \u00e9 \u03a91 \u203fx \u65e5", toks: []token{w("_a"), w("\u00e9"), w("\u03a91"), w("\u203fx"), w("\u65e5")}},
		{src: "\u00b7a", err: `1:1: syntax error: character cannot begin a token: found "·"`},
	},
	"identifier extend": {
		{src: "a1 a\u0301 a\u0663 a\u00b7b", toks: []token{w("a1"), w("a\u0301"), w("a\u0663"), w("a\u00b7b")}},
	},
	"whitespace": {
		{
			src:  "a\tb\nc\vd\fe\rf\x1cg\x1dh\x1ei\x1fj k\u00a0l\u1680m\u180en\u2000o\u200ap\u2028q\u2029r\u202fs\u205ft\u3000u",
			toks: []token{w("a"), w("b"), w("c"), w("d"), w("e"), w("f"), w("g"), w("h"), w("i"), w("j"), w("k"), w("l"), w("m"), w("n"), w("o"), w("p"), w("q"), w("r"), w("s"), w("t"), w("u")},
		},
		{src: "a\u200bb", err: `1:2: syntax error: character cannot begin a token: found "\u200b"`},
	},
	"truncating whitespace": {
		{src: "'a  ' \"b\t\"", toks: []token{str("'a  '"), dq("\"b\t\"", "b\t")}},
	},
	"bidirectional control character": {
		{src: "\u202ex", err: `1:1: syntax error: character cannot begin a token: found "\u202e"`},
		{src: "a\u2066", err: `1:2: syntax error: character cannot begin a token: found "\u2066"`},
		{src: "\"a\u202eb\" '\u200f' /* \u061c */ -- \u2069\nx", toks: []token{dq("\"a\u202eb\"", "a\u202eb"), str("'\u200f'"), w("x")}},
	},
	"simple comment character": {
		{src: "-- \u00fc ' \" /* \u2028 \u2029 \t\nx", toks: []token{w("x")}, pos: []ast.Pos{{Offset: 23, Line: 2, Column: 1}}},
		{src: "// a\rx", toks: []token{w("x")}},
	},
	"bracketed comment contents": {
		{src: "/* a\n-- b\n*/x", toks: []token{w("x")}, pos: []ast.Pos{{Offset: 12, Line: 3, Column: 3}}},
		{src: "/* /* */ x", toks: []token{w("x")}},
		{src: "/* a */ */", toks: []token{sym("*"), sym("/")}},
		{src: "/* a", err: `1:1: syntax error: bracketed comment is not closed: found "/*"`},
	},
	"newline": {
		{src: "--a\nx", toks: []token{w("x")}, pos: []ast.Pos{{Offset: 4, Line: 2, Column: 1}}},
		{src: "--a\r\nx", toks: []token{w("x")}, pos: []ast.Pos{{Offset: 5, Line: 2, Column: 1}}},
		{src: "--a\rx", toks: []token{w("x")}, pos: []ast.Pos{{Offset: 4, Line: 1, Column: 5}}},
		{src: "x --a", toks: []token{w("x")}},
	},
	"other digit": {
		{src: "\u0661", err: `1:1: syntax error: character cannot begin a token: found "١"`},
		{src: "1\u0661", err: `1:2: syntax error: a numeric literal must be followed by a separator or a symbol: found "١"`},
		{src: "x\u0661", toks: []token{w("x\u0661")}},
	},
	"other language character": {
		{src: "'\u2211' \"\u65e5\u672c\" \u65e5\u672c /* \u2211 */", toks: []token{str("'\u2211'"), dq("\"\u65e5\u672c\"", "\u65e5\u672c"), w("\u65e5\u672c")}},
	},
}

// TestLexerReadings is the pin of every reading the lexer registers: each has
// cases here, and each case holds.
func TestLexerReadings(t *testing.T) {
	for _, r := range readings {
		if r.pin != "TestLexerReadings" {
			continue
		}
		mustNotEmpty(t, lexerReadings[r.production], "<%s> has a reading and no case that pins it", r.production)
	}
	for prod, cases := range lexerReadings {
		mustTrue(t, slices.ContainsFunc(readings, func(r reading) bool { return r.production == prod }), "<%s> is pinned but has no reading", prod)
		for _, c := range cases {
			toks := lex(c.src)
			last := toks[len(toks)-1]
			if c.err != "" {
				mustErrorText(t, last.err, c.err, "<%s> %q", prod, c.src)
				continue
			}
			mustNoError(t, last.err, "<%s> %q", prod, c.src)
			toks = toks[:len(toks)-1]
			for i := range toks {
				if i < len(c.pos) {
					mustEqual(t, c.pos[i], toks[i].pos, "<%s> %q token %d", prod, c.src, i)
				}
				toks[i].pos = ast.Pos{}
			}
			mustEqual(t, c.toks, toks, "<%s> %q", prod, c.src)
		}
	}
}

// TestLexerNoEscape holds that a <no escape> before any quote lexes: the
// sequence after it is read without escapes, and the token says so.
func TestLexerNoEscape(t *testing.T) {
	for src, want := range map[string]token{
		`@"a\b"`:  {kind: tokDelimited, text: `@"a\b"`, value: `a\b`, form: ast.DoubleQuotedIdentifier, noEscape: true},
		`@"a""b"`: {kind: tokDelimited, text: `@"a""b"`, value: `a"b`, form: ast.DoubleQuotedIdentifier, noEscape: true},
		"@`a\\`":  {kind: tokDelimited, text: "@`a\\`", value: `a\`, form: ast.AccentQuotedIdentifier, noEscape: true},
		`"a\tb"`:  {kind: tokDelimited, text: `"a\tb"`, value: "a\tb", form: ast.DoubleQuotedIdentifier},
	} {
		toks := lex(src)
		mustLen(t, toks, 2, "%q: %v", src, toks[0].err)
		toks[0].pos = ast.Pos{}
		mustEqual(t, want, toks[0], "%q", src)
	}
	toks := lex(`x @"a`)
	mustErrorText(t, toks[len(toks)-1].err, `1:4: syntax error: double-quoted sequence is not closed on its line: found "\""`)
}
