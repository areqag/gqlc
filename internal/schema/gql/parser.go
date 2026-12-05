package gql

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/antlr4-go/antlr/v4"

	"github.com/chibidi-io/gqlc/internal/grammar/dfacache"
	"github.com/chibidi-io/gqlc/internal/grammar/gql/gen"
	"github.com/chibidi-io/gqlc/internal/grammar/lexfold"
	"github.com/chibidi-io/gqlc/internal/grammar/lexonce"
	"github.com/chibidi-io/gqlc/internal/grammar/nesting"
	"github.com/chibidi-io/gqlc/internal/schema"
)

type parser struct{}

var prediction = dfacache.New(maxDFAStates)

// maxDFAStates bounds the GQL parser's DFA (bd gqlc-jjot2.49). Without it, a
// process that parses many distinct nested inputs keeps every state they build:
// measured 2026-12-05 at 6aba78d8, unclosed 110-deep property types left about
// 8 MB each, and 1500 of them 12 GB. The same day, every .gql file in the tree
// (419) left 1342 states, about 12 MB, and states built over nesting cost about
// 18 KB each, so the bound holds the DFA near 75 MB.
const maxDFAStates = 4096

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
// It parses the part of a gqlProgram that reaches no expression or query rule,
// statement by statement, not a whole gqlProgram: GQL.g4's queries,
// data-modifying statements, session parameters and expressions cost about 0.1
// to 0.4 ms a token in ANTLR prediction, and some shapes far more (bd
// gqlc-jjot2.34, .35, .37). Measured over GQL.g4 at d88656cf, the statements
// admitted (see statements) reach an expression only through LIKE's
// graphExpression and a CREATE GRAPH statement's AS COPY OF graph source, so
// both are refused before the parser reaches them, as is every other
// statement.
//
// The refusals run in this order, each before the parser reaches the input it
// refuses: nesting depth, path length and LIKE over the lexed tokens, ahead of
// any parser error; then, at each statement's first token, a statement gqlc
// does not read, after any parser error in the statements before it. Lexing
// stops at a lexer error (bd gqlc-jjot2.44), so none of them sees input after
// one, and Parse reports an error from before it instead: that lexer error, a
// parser error before it, or a bound broken before it.
func parse(r io.Reader) (rawSchema, error) {
	lex := lexfold.NewGQLLexer(lexfold.NewStream(r, lexfold.GQL))
	lexed := lexonce.Lex(lex)
	if t := nesting.TooDeepWithAngles(lex.GetLiteralNames(), lexed.Tokens); t != nil {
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
	gp.SetErrorHandler(noInlineRecovery{antlr.NewDefaultErrorStrategy()})

	// Every parse predicts through prediction, not the generated parser's own
	// DFA, which keeps every state it builds (bd gqlc-jjot2.49);
	// TestEveryGQLParserIsBuiltHere holds where a parser may be built.
	var err error
	prediction.Parse(gp, &gp.Interpreter, func() { err = l.statements(lexed.Tokens, gp) })
	if err != nil {
		return rawSchema{}, err
	}
	return l.raw, nil
}

// statements reads the gqlProgram shape
//
//	[START TRANSACTION ...] [AT schema] catalog (NEXT [YIELD ...] catalog)* [COMMIT | ROLLBACK] [SESSION CLOSE]
//
// where catalog is one or more CREATE or DROP statements on schemas, graphs
// and graph types: every gqlProgram whose statements reach no expression. Only
// CREATE GRAPH TYPE statements are walked; the rest are parsed and ignored.
func (l *listener) statements(toks []antlr.Token, gp *gen.GQLParser) error {
	l.opening(gp)
	for l.err == nil && l.catalogStatement(toks, gp) {
		l.next(gp)
	}
	l.closing(gp)
	if !l.seenGraphType {
		l.fail(ErrNoGraphType)
	}
	return l.err
}

// opening reads a START TRANSACTION and an AT schema clause ahead, each if
// present.
func (l *listener) opening(gp *gen.GQLParser) {
	ts := gp.GetTokenStream()
	if ts.LA(1) == gen.GQLParserSTART {
		gp.StartTransactionCommand()
	}
	if l.err == nil && ts.LA(1) == gen.GQLParserAT {
		gp.AtSchemaClause()
	}
}

// closing reads a COMMIT or ROLLBACK and a SESSION CLOSE ahead, each if
// present, and fails unless EOF follows.
func (l *listener) closing(gp *gen.GQLParser) {
	ts := gp.GetTokenStream()
	if l.err == nil && (ts.LA(1) == gen.GQLParserCOMMIT || ts.LA(1) == gen.GQLParserROLLBACK) {
		gp.EndTransactionCommand()
	}
	if l.err == nil && ts.LA(1) == gen.GQLParserSESSION && ts.LA(2) == gen.GQLParserCLOSE {
		gp.SessionCloseCommand()
	}
	if l.err == nil && ts.LA(1) != antlr.TokenEOF {
		l.unread(ts)
	}
}

// next reads a NEXT [YIELD ...] ahead, and fails unless a catalog statement
// follows it.
func (l *listener) next(gp *gen.GQLParser) {
	ts := gp.GetTokenStream()
	if l.err != nil || ts.LA(1) != gen.GQLParserNEXT {
		return
	}
	ts.Consume()
	if ts.LA(1) == gen.GQLParserYIELD {
		gp.YieldClause()
	}
	if l.err == nil && ts.LA(1) != gen.GQLParserCREATE && ts.LA(1) != gen.GQLParserDROP {
		l.unread(ts)
	}
}

// catalogStatement parses the CREATE or DROP statement ahead, walking it if it
// is a graph type, and reports whether there was one.
//
// `CREATE GRAPH TYPE t AS COPY OF g` is a graph type here. As a gqlProgram it
// is also a createGraphStatement, for a graph named TYPE, and ANTLR read it
// that way, so it was ErrNoGraphType until gqlc-jjot2.37
// (TestCorpusSpellingTraps still pins the gqlProgram reading). Here it is the
// AS? COPY OF source ISO's graphTypeSource spells, the one reading under which
// gqlc can do anything with it. A CREATE that opens no statement at all goes
// to primitiveCatalogModifyingStatement with the others, whose prediction
// reports it without reading past the token it fails on.
func (l *listener) catalogStatement(toks []antlr.Token, gp *gen.GQLParser) bool {
	ts := gp.GetTokenStream()
	switch ts.LA(1) {
	case gen.GQLParserCREATE:
		if graphTypeAhead(ts.LA) {
			l.fail(l.walk(gp.CreateGraphTypeStatement()))
			return true
		}
		if t := graphCopySource(toks[ts.LT(1).GetTokenIndex():]); t != nil {
			l.fail(fmt.Errorf("%w: AS COPY OF at %d:%d copies a graph expression into a CREATE GRAPH statement", ErrUnsupportedStatement, t.GetLine(), t.GetColumn()))
			return true
		}
	case gen.GQLParserDROP:
	default:
		return false
	}
	gp.PrimitiveCatalogModifyingStatement()
	return true
}

// graphTypeAhead reports whether the CREATE ahead opens a
// createGraphTypeStatement: CREATE [OR REPLACE] [PROPERTY] GRAPH TYPE.
func graphTypeAhead(la func(int) int) bool {
	i := 2
	if la(i) == gen.GQLParserOR && la(i+1) == gen.GQLParserREPLACE {
		i += 2
	}
	if la(i) == gen.GQLParserPROPERTY {
		i++
	}
	return la(i) == gen.GQLParserGRAPH && la(i+1) == gen.GQLParserTYPE
}

// graphCopySource returns the AS of an AS COPY OF in the CREATE GRAPH statement
// that toks opens with, or nil. COPY is a reserved word, so AS COPY occurs in a
// CREATE GRAPH statement only as its graph source; the scan stops at the first
// token after toks[0] that opens the next statement.
func graphCopySource(toks []antlr.Token) antlr.Token {
	for i, t := range toks {
		if t.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		switch t.GetTokenType() {
		case gen.GQLParserAS:
			if nextDefault(toks[i+1:]) == gen.GQLParserCOPY {
				return t
			}
		case gen.GQLParserCREATE, gen.GQLParserDROP, gen.GQLParserNEXT, gen.GQLParserCOMMIT,
			gen.GQLParserROLLBACK, gen.GQLParserSESSION, antlr.TokenEOF:
			if i > 0 {
				return nil
			}
		}
	}
	return nil
}

// nextDefault returns the type of the first default-channel token in toks.
func nextDefault(toks []antlr.Token) int {
	for _, t := range toks {
		if t.GetChannel() == antlr.TokenDefaultChannel {
			return t.GetTokenType()
		}
	}
	return antlr.TokenEOF
}

// unread fails on the token ahead in ts, which nothing parse admits may open:
// ErrUnsupportedStatement when it opens a statement gqlc does not read, and a
// syntax error otherwise, including for a statement parse admits but not
// here. NEXT is only ever out of place here: next reads it after a catalog
// statement.
func (l *listener) unread(ts antlr.TokenStream) {
	t := ts.LT(1)
	switch tt := ts.LA(1); {
	case tt == gen.GQLParserSESSION && ts.LA(2) != gen.GQLParserSET && ts.LA(2) != gen.GQLParserRESET:
		t = ts.LT(2)
		l.SyntaxError(nil, t, t.GetLine(), t.GetColumn(), "expected SET, RESET or CLOSE after SESSION", nil)
	case admittedOpeners[tt], !programStarts()[tt]:
		l.SyntaxError(nil, t, t.GetLine(), t.GetColumn(), "expected a statement gqlc reads, or the end of the input", nil)
	default:
		l.fail(fmt.Errorf("%w: %q at %d:%d opens one", ErrUnsupportedStatement, t.GetText(), t.GetLine(), t.GetColumn()))
	}
}

// admittedOpeners are the tokens that open a statement statements reads.
var admittedOpeners = map[int]bool{
	gen.GQLParserSTART: true, gen.GQLParserAT: true, gen.GQLParserCREATE: true,
	gen.GQLParserDROP: true, gen.GQLParserCOMMIT: true, gen.GQLParserROLLBACK: true,
}

// noInlineRecovery is ANTLR's default error strategy without single-token
// recovery at a failed match. That recovery reads the token after the wrong
// one before the parser reports it, and the read replays a lexer error just
// past the wrong token first, so the later error was reported instead of the
// earlier one (`CREATE GRAPH TYPE t AS COPY PERTY # x`). The parser's error
// is the first one parse keeps, so recovering from it buys nothing.
type noInlineRecovery struct {
	*antlr.DefaultErrorStrategy
}

func (noInlineRecovery) RecoverInline(p antlr.Parser) antlr.Token {
	p.SetError(antlr.NewInputMisMatchException(p))
	return nil
}

// likeToken returns the first LIKE in toks, or nil. LIKE opens only
// graphTypeLikeGraph, whose graphExpression reaches GQL's expression and query
// rules.
func likeToken(toks []antlr.Token) antlr.Token {
	for _, t := range toks {
		if t.GetTokenType() == gen.GQLLexerLIKE {
			return t
		}
	}
	return nil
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
