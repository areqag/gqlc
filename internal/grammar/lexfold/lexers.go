package lexfold

import (
	cyphergen "github.com/chibidi-io/gqlc/internal/grammar/cypher/gen"
)

// This file is the only non-test code allowed to build a generated lexer, so
// that every lexer reads through a Stream; TestEveryLexerIsBuiltHere holds it
// to that. A lexer over an unfolded stream still yields every token, only
// slowly, so the type of s is what keeps the parsers fast (bd gqlc-9lw6g).

// NewCypherLexer returns the Cypher lexer over s, which must have been made
// with the Cypher table.
func NewCypherLexer(s *Stream) *cyphergen.CypherLexer {
	s.mustUse(Cypher)
	return cyphergen.NewCypherLexer(s)
}

// mustUse panics unless s folds through t. Cypher is the only grammar left
// (the GQL one went with ADR 0052's cutover), but a Stream over a Table built
// anywhere else would still lex every token, only slowly, so nothing
// downstream would notice.
func (s *Stream) mustUse(t Table) {
	if &s.table[0] != &t[0] {
		panic("lexfold: lexer built over a Stream for another grammar's table")
	}
}
