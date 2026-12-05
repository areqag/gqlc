package lexfold_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
	"github.com/stretchr/testify/require"

	cyphergen "github.com/chibidi-io/gqlc/internal/grammar/cypher/gen"
	gqlgen "github.com/chibidi-io/gqlc/internal/grammar/gql/gen"
	"github.com/chibidi-io/gqlc/internal/grammar/lexfold"
)

// pieces mixes the syntax that opens each lexer context with a rune from every
// class in both tables, folded, kept and default, and an invalid byte.
var pieces = []string{
	"a", "Z", "_", "1", " ", "\n", "\"", "'", "`", "\\", "@", "$", "-", "<", ">", "/", "*",
	"//", "/*", "*/", "--", "MATCH ", "NODE ", "x'", "\\u00e9",
	"\u00e9", "\u00ff", "\u00aa", "\u00b7", "\u00a0", "\u00a2", "\u00ad", "\u0080", // Latin-1, unfolded
	"\u6f22", "\u0300", "\u203f", "\ufe4d", "\u1680", "\u3000", "\u20ac", "\u2014", "\u2212", // folded
	"\u27e8", "\uff1e", // kept (Cypher)
	"\U0001f600", "\U00016800", "\ufffd", "\x9f", "\xff",
}

type lexed struct {
	Type, Channel, Start, Stop, Line, Column int
	Text                                     string
}

func tokens(lex antlr.Lexer) []lexed {
	var out []lexed
	for {
		t := lex.NextToken()
		out = append(out, lexed{t.GetTokenType(), t.GetChannel(), t.GetStart(), t.GetStop(), t.GetLine(), t.GetColumn(), t.GetText()})
		if t.GetTokenType() == antlr.TokenEOF {
			return out
		}
	}
}

// errorLog records the lexer's own error reports, which carry the offending
// text.
type errorLog struct {
	*antlr.DefaultErrorListener
	msgs []string
}

func (e *errorLog) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	e.msgs = append(e.msgs, fmt.Sprintf("%d:%d %s", line, column, msg))
}

func run(newLexer func(antlr.CharStream) antlr.Lexer, in antlr.CharStream) ([]lexed, []string) {
	lex := newLexer(in)
	log := &errorLog{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lex.RemoveErrorListeners()
	lex.AddErrorListener(log)
	return tokens(lex), log.msgs
}

// TestFoldPreservesTokens is the check that does not trust the derivation:
// every token and every lexer error, with its text and position, is the same
// through a Stream as through the stream the parsers used before.
func TestFoldPreservesTokens(t *testing.T) {
	lexers := []struct {
		name  string
		table lexfold.Table
		new   func(antlr.CharStream) antlr.Lexer
	}{
		{"gql", lexfold.GQL, func(s antlr.CharStream) antlr.Lexer { return gqlgen.NewGQLLexer(s) }},
		{"cypher", lexfold.Cypher, func(s antlr.CharStream) antlr.Lexer { return cyphergen.NewCypherLexer(s) }},
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for _, l := range lexers {
		for i := range 3000 {
			var b strings.Builder
			for range 1 + rng.IntN(24) {
				b.WriteString(pieces[rng.IntN(len(pieces))])
			}
			src := b.String()
			wantToks, wantErrs := run(l.new, antlr.NewIoStream(strings.NewReader(src)))
			gotToks, gotErrs := run(l.new, lexfold.NewStream(strings.NewReader(src), l.table))
			require.Equal(t, wantToks, gotToks, "%s #%d tokens of %q", l.name, i, src)
			require.Equal(t, wantErrs, gotErrs, "%s #%d errors of %q", l.name, i, src)
		}
	}
}

// TestStreamFoldsEveryClass pins the fold itself, which TestFoldPreservesTokens
// cannot: a rune left unfolded keeps every token too, and only costs time. It
// checks the raised DFA-edge bound and, for one rune per class in each table,
// the symbol the lexer is shown. Class 0 is probed with U+FFFD and with an
// invalid byte, which decodes to it. Whether the parsers read through Stream at
// all is TestEveryLexerIsBuiltHere's.
func TestStreamFoldsEveryClass(t *testing.T) {
	require.Equal(t, lexfold.MaxDFAEdge, antlr.LexerATNSimulatorMaxDFAEdge)
	probes := map[uint8][]string{0: {"�", "\x9f"}}
	for _, rg := range lexfold.Ranges {
		if _, ok := probes[rg.Class]; !ok {
			probes[rg.Class] = []string{string(rg.Lo)}
		}
	}
	for name, table := range map[string]lexfold.Table{"gql": lexfold.GQL, "cypher": lexfold.Cypher} {
		require.Len(t, probes, len(table), "%s: a class with no range to probe", name)
		for class, ins := range probes {
			for _, in := range ins {
				want := table[class]
				if want == lexfold.Keep {
					want = []rune(in)[0]
				}
				got := lexfold.NewStream(strings.NewReader(in), table).LA(1)
				require.Equal(t, int(want), got, "%s class %d input %q", name, class, in)
			}
		}
	}
}

// TestKeptRunes names every rune each table leaves on the lexer's slow path,
// at 4 to 9 us a rune where a folded one costs what ASCII does. Cypher's
// arrowheads are kept because no Latin-1 code point lexes as one; its dashes
// were kept too, one literal token each, until Cypher.g4 made them one lexer
// set that U+00AD belongs to (bd gqlc-jjot2.22).
func TestKeptRunes(t *testing.T) {
	kept := func(table lexfold.Table) []rune {
		out := []rune{}
		for _, rg := range lexfold.Ranges {
			if table[rg.Class] == lexfold.Keep {
				for r := rg.Lo; r <= rg.Hi; r++ {
					out = append(out, r)
				}
			}
		}
		return out
	}
	require.Empty(t, kept(lexfold.GQL), "gql")
	require.Equal(t, []rune{0x27e8, 0x27e9, 0x3008, 0x3009, 0xfe64, 0xfe65, 0xff1c, 0xff1e}, kept(lexfold.Cypher), "cypher")
	// Class 0 is every rune no range covers, so kept cannot list it.
	require.NotEqual(t, lexfold.Keep, lexfold.GQL[0])
	require.NotEqual(t, lexfold.Keep, lexfold.Cypher[0])
}
