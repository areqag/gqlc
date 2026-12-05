package lexfold

import (
	cyphergen "github.com/chibidi-io/gqlc/internal/grammar/cypher/gen"
	gqlgen "github.com/chibidi-io/gqlc/internal/grammar/gql/gen"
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

// NewGQLLexer returns the GQL lexer over s, which must have been made with the
// GQL table.
func NewGQLLexer(s *Stream) *gqlgen.GQLLexer {
	s.mustUse(GQL)
	return gqlgen.NewGQLLexer(s)
}

// mustUse panics unless s folds through t: the other grammar's table keeps
// every token too, so nothing downstream would notice.
func (s *Stream) mustUse(t Table) {
	if &s.table[0] != &t[0] {
		panic("lexfold: lexer built over a Stream for another grammar's table")
	}
}
