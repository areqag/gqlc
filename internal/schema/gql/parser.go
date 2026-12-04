package gql

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/antlr4-go/antlr/v4"

	"github.com/areqag/gqlc/internal/grammar/gql/gen"
	"github.com/areqag/gqlc/internal/grammar/lexfold"
	"github.com/areqag/gqlc/internal/grammar/lexonce"
	"github.com/areqag/gqlc/internal/grammar/nesting"
	"github.com/areqag/gqlc/internal/schema"
)

type parser struct{}

// New returns the ANTLR listener-driven GQL schema parser.
func New() schema.Parser {
	return parser{}
}

// Parse reads one schema file with no catalogue behind it, so a COPY OF source
// is lowered and then refused: ErrCopyOfSource says the reference names a graph
// type this call cannot reach, which is literally true of an io.Reader. Load is
// the entry point that has somewhere to look (ADR 0034 §3.6).
func (parser) Parse(r io.Reader) (schema.Schema, error) {
	raw, err := parse(r)
	if err != nil {
		return schema.Schema{}, err
	}
	if raw.copyRef != nil {
		return schema.Schema{}, ErrCopyOfSource
	}
	return raw.resolve()
}

// parse runs the walk and returns the unresolved schema, so that Parse and the
// Loader share one reading of a file and differ only in what they do with a
// reference.
//
// It parses a sequence of createGraphTypeStatement, not a gqlProgram. A schema
// file needs nothing else, and the rest of GQL.g4 is where its prediction is
// slow: a query, a data-modifying statement, a session or transaction command,
// or an expression costs about 0.1 to 0.4 ms a token in ANTLR prediction, and
// some shapes far more (bd gqlc-jjot2.34, .35, .37). Within a
// createGraphTypeStatement the only path to an expression is LIKE's
// graphExpression, so refusing LIKE from the token slice and refusing any other
// statement at its first token leaves the parser no expression or query to
// predict across.
//
// The refusals run in this order, each before the parser reaches the input it
// refuses, so each preempts any syntax error the parser would have reported:
// nesting depth, path length and LIKE over the whole token slice; then, at each
// statement's first token, a statement that is not CREATE GRAPH TYPE.
func parse(r io.Reader) (rawSchema, error) {
	lex := lexfold.NewGQLLexer(lexfold.NewStream(r, lexfold.GQL))
	lexed := lexonce.Lex(lex)
	if t := nesting.TooDeep(lex.GetLiteralNames(), lexed.Tokens); t != nil {
		return rawSchema{}, fmt.Errorf("%w: bracket at %d:%d opens past depth %d", ErrNestingTooDeep, t.GetLine(), t.GetColumn(), nesting.MaxDepth)
	}
	if t := pathRunTooLong(lexed.Tokens); t != nil {
		return rawSchema{}, fmt.Errorf("%w: separator at %d:%d takes a path past %d", ErrPathTooLong, t.GetLine(), t.GetColumn(), maxPathRun)
	}
	if t := likeToken(lexed.Tokens); t != nil {
		return rawSchema{}, fmt.Errorf("%w: LIKE at %d:%d", ErrLikeGraphSource, t.GetLine(), t.GetColumn())
	}

	// The listener is the single error sink: it captures lexer/parser syntax
	// errors (SyntaxError) and the collection errors raised during the walk, all
	// on l.err, and the first of them is the one parse returns. The lexer's
	// errors reach it through the token source, in the order a live lexer would
	// have raised them, so one is reported only once the parser pulls the token
	// it precedes.
	l := newListener(nil)
	ts := antlr.NewCommonTokenStream(lexed.Source(l, func() bool { return l.err != nil }), antlr.TokenDefaultChannel)
	l.ts = ts
	gp := gen.NewGQLParser(ts)
	gp.RemoveErrorListeners()
	gp.AddErrorListener(l)

	if err := l.statements(ts, gp); err != nil {
		return rawSchema{}, err
	}
	return l.raw, nil
}

// statements parses and walks createGraphTypeStatements until EOF or the first
// error, refusing any other statement before the parser reaches it.
func (l *listener) statements(ts antlr.TokenStream, gp *gen.GQLParser) error {
	for l.err == nil && ts.LA(1) != antlr.TokenEOF {
		if otherStatementAhead(ts) {
			t := ts.LT(1)
			l.fail(fmt.Errorf("%w: %q at %d:%d opens another kind of statement", ErrNotGraphTypeStatement, t.GetText(), t.GetLine(), t.GetColumn()))
			break
		}
		if l.walk(gp.CreateGraphTypeStatement()) != nil {
			break
		}
	}
	if !l.seenGraphType {
		l.fail(ErrNoGraphType)
	}
	return l.err
}

// likeToken returns the first LIKE in toks, or nil. Of the statements parse
// admits, LIKE opens only graphTypeLikeGraph, whose graphExpression is the one
// path from a createGraphTypeStatement into GQL's expression and query rules.
func likeToken(toks []antlr.Token) antlr.Token {
	for _, t := range toks {
		if t.GetTokenType() == gen.GQLLexerLIKE {
			return t
		}
	}
	return nil
}

// otherStatementAhead reports whether the tokens ahead in ts open a GQL
// statement or command other than a createGraphTypeStatement. Tokens that open
// nothing in GQL are left to the parser, which reports them as the syntax
// errors they are; so is a CREATE that opens neither a graph type nor another
// catalog statement.
//
// `CREATE GRAPH TYPE t AS COPY OF g` is a graph type here. As a gqlProgram it
// is also a createGraphStatement, for a graph named TYPE, and ANTLR read it
// that way, so it was ErrNoGraphType until gqlc-jjot2.37
// (TestCorpusSpellingTraps still pins the gqlProgram reading). Here it is the
// AS? COPY OF source ISO's graphTypeSource spells, the one reading under which
// gqlc can do anything with it.
func otherStatementAhead(ts antlr.TokenStream) bool {
	switch ts.LA(1) {
	case gen.GQLParserCREATE:
		i := 2
		if ts.LA(i) == gen.GQLParserSCHEMA {
			return true
		}
		if ts.LA(i) == gen.GQLParserOR && ts.LA(i+1) == gen.GQLParserREPLACE {
			i += 2
		}
		if ts.LA(i) == gen.GQLParserPROPERTY {
			i++
		}
		return ts.LA(i) == gen.GQLParserGRAPH && ts.LA(i+1) != gen.GQLParserTYPE
	case gen.GQLParserNEXT:
		return true
	default:
		return programStarts()[ts.LA(1)]
	}
}

// programStarts is the set of tokens a gqlProgram can open with, as the
// generated parser computes it: the expected set of the syntax error an empty
// input raises. A statement after the first can open with any of them too, or
// with NEXT.
var programStarts = sync.OnceValue(func() map[int]bool {
	gp := gen.NewGQLParser(antlr.NewCommonTokenStream(lexfold.NewGQLLexer(lexfold.NewStream(strings.NewReader(""), lexfold.GQL)), antlr.TokenDefaultChannel))
	c := &expectedTokens{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	gp.RemoveErrorListeners()
	gp.AddErrorListener(c)
	gp.GqlProgram()
	return c.set
})

// expectedTokens records the tokens the parser expected at its first syntax
// error.
type expectedTokens struct {
	*antlr.DefaultErrorListener
	set map[int]bool
}

func (c *expectedTokens) SyntaxError(r antlr.Recognizer, _ any, _, _ int, _ string, _ antlr.RecognitionException) {
	if c.set != nil {
		return
	}
	p, ok := r.(antlr.Parser)
	if !ok {
		return
	}
	c.set = map[int]bool{}
	for _, iv := range p.GetExpectedTokens().GetIntervals() {
		for t := iv.Start; t < iv.Stop; t++ {
			c.set[t] = true
		}
	}
}
