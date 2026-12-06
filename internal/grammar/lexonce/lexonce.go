// Package lexonce lexes a source once, for every reader of its tokens.
//
// A parser here first runs bounds checks over the token stream (package
// nesting) and only then parses. Each check used to lex the whole input with a
// throwaway lexer, so the ANTLR GQL pipeline (deleted at ADR 0052's cutover)
// lexed its input four times and Cypher twice. Lexing is linear but not cheap on input the lexer refuses:
// each refused rune is an ANTLR LexerNoViableAltException raised and recovered,
// about 0.5 µs a rune a pass, and 256 KiB of it took 2.1 to 3.0 s on CI
// runners in four passes (bd gqlc-jjot2.38).
//
// Lex reads the lexer once, up to its first syntax error, recording that
// error instead of reporting it. The checks read Tokens; the parser reads
// Source, which hands the same tokens out one at a time and reports the
// recorded error just before the token whose NextToken call raised it. The
// parser pulls tokens lazily, so it may report its own error before the lexer
// error further on; the replay keeps that interleaving exactly as a live lexer
// would have.
package lexonce

import "github.com/antlr4-go/antlr/v4"

// Lexed is one lexer's whole output.
type Lexed struct {
	lex antlr.Lexer

	// Tokens is every token the lexer produced up to EOF or its first error,
	// on every channel, ending with an EOF token.
	Tokens []antlr.Token

	err *lexError // the first lexer error, if any
}

// lexError is the recorded lexer syntax error. The NextToken call that raised
// it returned the EOF token that ends Tokens, so Source reports it just before
// handing that EOF out.
type lexError struct {
	offendingSymbol any
	line, column    int
	msg             string
	e               antlr.RecognitionException
}

// recorder is the error listener Lex installs while it reads the lexer.
type recorder struct {
	*antlr.DefaultErrorListener
	x *Lexed
}

// SyntaxError records the error and moves the lexer's input to its end, so the
// NextToken call that raised it returns EOF and no second error is raised. Source never
// hands out a token past the first lexer error, since every sink here fails on
// its first error, so the parse cannot change. What the cut saves is lexing
// the rest: the lexer recovers from each refused rune inside one NextToken
// call, so 256 KiB of invalid UTF-8 was one call of 262 144 errors (bd
// gqlc-jjot2.44). The bounds checks over Tokens then see nothing past the
// first lexer error, so that error wins over a bound broken further on.
//
// The seek leaves the lexer's line and column where the error was, so the EOF
// token after it carries the error's line:col rather than the source's end.
// Nothing reports that EOF's position today: the sink has already failed on
// the lexer error when the parser pulls it, and the bounds checks skip EOF.
func (r recorder) SyntaxError(_ antlr.Recognizer, offendingSymbol any, line, column int, msg string, e antlr.RecognitionException) {
	r.x.err = &lexError{offendingSymbol, line, column, msg, e}
	in := r.x.lex.GetInputStream()
	in.Seek(in.Size())
}

// Lex reads lex up to EOF or its first error. lex's error listeners are
// replaced: its first error is recorded, for Source to report.
func Lex(lex antlr.Lexer) *Lexed {
	x := &Lexed{lex: lex}
	lex.RemoveErrorListeners()
	lex.AddErrorListener(recorder{antlr.NewDefaultErrorListener(), x})
	for {
		t := lex.NextToken()
		x.Tokens = append(x.Tokens, t)
		if t.GetTokenType() == antlr.TokenEOF {
			return x
		}
	}
}

// Source returns a token source for a parser's token stream that hands out
// Tokens in order, reporting the recorded lexer error to sink before the token
// it precedes. Once failed reports true it hands out the EOF token instead:
// the sinks here keep only the first error, and without that cut a parser
// recovers from every later parser error, each recovery computing a follow set
// over the whole rule stack — 2 KiB of commas after one stray token took over 2 s on a
// runner (bd gqlc-jjot2.38). The first error is reported with the tokens the
// parser had already pulled, so the cut cannot change it.
//
// Source may be called once per Lexed.
func (x *Lexed) Source(sink antlr.ErrorListener, failed func() bool) antlr.Lexer {
	return &source{Lexer: x.lex, x: x, sink: sink, failed: failed}
}

// source embeds the lexer for the rest of antlr.Lexer, which a token stream
// and a parser's error recovery reach for (the token factory, the input
// stream); only NextToken is replaced.
type source struct {
	antlr.Lexer
	x      *Lexed
	sink   antlr.ErrorListener
	failed func() bool
	next   int // index in x.Tokens of the next token to hand out
}

func (s *source) NextToken() antlr.Token {
	eof := s.x.Tokens[len(s.x.Tokens)-1]
	if s.next == len(s.x.Tokens) {
		return eof
	}
	if e := s.x.err; e != nil && s.next == len(s.x.Tokens)-1 {
		s.sink.SyntaxError(s.x.lex, e.offendingSymbol, e.line, e.column, e.msg, e.e)
	}
	if s.failed() {
		s.next = len(s.x.Tokens)
		return eof
	}
	t := s.x.Tokens[s.next]
	s.next++
	return t
}
