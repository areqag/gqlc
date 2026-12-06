package parser

import (
	"testing"

	"github.com/stretchr/testify/require"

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
	"GQL language character":          {{"a", word("a")}},
	"GQL special character":           {{"&", sym("&")}},
	"GQL terminal character":          {{"a", word("a")}, {`"ü"`, dq(`"ü"`, "ü")}},
	"other language character":        {{`"ü"`, dq(`"ü"`, "ü")}, {"'∑'", str("'∑'")}},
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
	"simple comment character":        {{"-- ü ' \" /*\nx", word("x")}},
	"double minus sign":               {{"--\nx", word("x")}},
	"double solidus":                  {{"//\nx", word("x")}},
	"newline":                         {{"--a\nx", word("x")}},
	"bracketed comment":               {{"/* a\nb */x", word("x")}},
	"bracketed comment introducer":    {{"/**/x", word("x")}},
	"bracketed comment terminator":    {{"/* */x", word("x")}},
	"bracketed comment contents":      {{"/* -- ' * / */x", word("x")}},
	"separator":                       {{" /* a */\t-- b\n x", word("x")}},
	"whitespace":                      {{"　 \tx", word("x")}},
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
	"identifier start":  {{"a", word("a")}, {"_", word("_")}, {"é", word("é")}, {"Ω1", word("Ω1")}, {"‿x", word("‿x")}},
	"identifier extend": {{"a1", word("a1")}, {"a\u0301", word("a\u0301")}, {"a٣", word("a٣")}},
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
	"double quoted character representation":    {{`"\t\u00e9"`, dq(`"\t\u00e9"`, "\té")}},
	"double double quote":                       {{`"a""b"`, dq(`"a""b"`, `a"b`)}},
	"accent quoted character sequence":          {{"`a b`", aq("`a b`", "a b")}},
	"unbroken accent quoted character sequence": {{"``", aq("``", "")}},
	"accent quoted character representation":    {{"`\\U01F600`", aq("`\\U01F600`", "😀")}},
	"double grave accent":                       {{"`a``b`", aq("`a``b`", "a`b")}},
	"character representation":                  {{`"ü ∑"`, dq(`"ü ∑"`, "ü ∑")}},
}

func TestLexicalProductions(t *testing.T) {
	for prod, cases := range lexicalProductions {
		for _, c := range cases {
			lx := newLexer([]byte(c.src))
			got := lx.next()
			require.NoError(t, got.err, "<%s> %q", prod, c.src)
			got.pos = ast.Pos{}
			require.Equal(t, c.want, got, "<%s> %q", prod, c.src)
			require.Equal(t, tokEOF, lx.next().kind, "<%s> %q is one token", prod, c.src)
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
		require.Equal(t, want, got, "%q", src)
	}
}

func TestLexerSeparators(t *testing.T) {
	toks := lex("a // to the end\n-- also\r\nb /* across\nlines */ c\u3000d\u00a0e")
	var got []string
	for _, tk := range toks[:len(toks)-1] {
		got = append(got, tk.text)
	}
	require.Equal(t, []string{"a", "b", "c", "d", "e"}, got)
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
	require.Equal(t, want, got)
}

func TestLexerKeepsCase(t *testing.T) {
	require.Equal(t, "CrEaTe", lex("CrEaTe")[0].text)
}

func TestLexerParameters(t *testing.T) {
	toks := lex("$x $$`a b` $\"q\"")
	require.Equal(t, token{kind: tokGeneralParameter, pos: ast.Pos{Line: 1, Column: 1}, text: "$x", value: "x", form: ast.ExtendedIdentifier}, toks[0])
	require.Equal(t, token{kind: tokSubstitutedParameter, pos: ast.Pos{Offset: 3, Line: 1, Column: 4}, text: "$$`a b`", value: "a b", form: ast.AccentQuotedIdentifier}, toks[1])
	require.Equal(t, token{kind: tokGeneralParameter, pos: ast.Pos{Offset: 11, Line: 1, Column: 12}, text: `$"q"`, value: "q", form: ast.DoubleQuotedIdentifier}, toks[2])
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
		require.Equal(t, tokDelimited, toks[0].kind, "%q: %v", src, toks[0].err)
		require.Equal(t, want, toks[0].value, "%q", src)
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
		{`"\uD800"`, `1:2: syntax error: escape in a delimited identifier denotes no character: found "\\uD800"`, ErrIdentifierEscape},
		{"`\\U110000`", "1:2: syntax error: escape in a delimited identifier denotes no character: found \"\\\\U110000\"", ErrIdentifierEscape},
		{`a "\q"`, `1:4: syntax error: unrecognised escape in a delimited identifier: found "\\q"`, nil},
		{`"\u12"`, `1:2: syntax error: unrecognised escape in a delimited identifier: found "\\u"`, nil},
		{`"\uzzzz"`, `1:2: syntax error: unrecognised escape in a delimited identifier: found "\\u"`, nil},
		{`"\`, `1:2: syntax error: unrecognised escape in a delimited identifier: found "\\"`, nil},
		{`@"x"`, `1:1: syntax error: @-prefixed delimited identifier: what its contents denote is not settled by the ISO BNF: found "@\""`, ErrNoEscapeIdentifier},
		{"x @`y`", "1:3: syntax error: @-prefixed delimited identifier: what its contents denote is not settled by the ISO BNF: found \"@`\"", ErrNoEscapeIdentifier},
		{"\"open\nx\"", `1:1: syntax error: delimited identifier is not closed on its line: found "\""`, nil},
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
		require.Equal(t, tokError, last.kind, "%q", c.src)
		require.EqualError(t, last.err, c.err, "%q", c.src)
		var se *SyntaxError
		require.ErrorAs(t, last.err, &se)
		if c.is != nil {
			require.ErrorIs(t, last.err, c.is, "%q", c.src)
		}
	}
}

// TestLexerStopsAtItsFirstError holds that nothing past a lexical error is
// read: the lexer reports end of input from then on.
func TestLexerStopsAtItsFirstError(t *testing.T) {
	lx := newLexer([]byte("# b"))
	require.Equal(t, tokError, lx.next().kind)
	require.Equal(t, tokEOF, lx.next().kind)
	require.Equal(t, tokEOF, lx.next().kind)
}

func TestTokenDescribe(t *testing.T) {
	require.Equal(t, "end of input", token{kind: tokEOF}.describe())
	require.Equal(t, `"GRAPH"`, word("GRAPH").describe())
	require.Equal(t, `"]->"`, sym("]->").describe())
	require.Equal(t, `"\"a\"\"b\""`, dq(`"a""b"`, `a"b`).describe())
}

func TestUnescapeIsNotReachedShort(t *testing.T) {
	_, n, err := unescape([]byte(`\`))
	require.ErrorIs(t, err, errBadEscape)
	require.Equal(t, 1, n)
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
		require.Len(t, toks, 2, "%q: %v", src, toks[0].err)
		toks[0].pos = ast.Pos{}
		require.Equal(t, want, toks[0], "%q", src)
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
		require.Equal(t, want, got, "%q", src)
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
		require.Len(t, toks, 2, "%q: %v", src, toks[0].err)
		toks[0].pos = ast.Pos{}
		require.Equal(t, want, toks[0], "%q", src)
	}
	// A byte string's next part needs a separator, and only a quote continues
	// it.
	var got []string
	for _, tk := range lex("X'00' x X'00''ab'") {
		got = append(got, tk.text)
	}
	require.Equal(t, []string{"X'00'", "x", "X'00'", "'ab'", ""}, got)
	for src, want := range map[string]string{
		"'open":     `1:1: syntax error: string literal is not closed on its line: found "'"`,
		"'a\nb'":    `1:1: syntax error: string literal is not closed on its line: found "'"`,
		"x '\\":     `1:3: syntax error: string literal is not closed on its line: found "'"`,
		"X'0\n'":    `1:2: syntax error: string literal is not closed on its line: found "'"`,
		"X'00' 'ab": `1:7: syntax error: string literal is not closed on its line: found "'"`,
	} {
		toks := lex(src)
		require.EqualError(t, toks[len(toks)-1].err, want, "%q", src)
	}
}
