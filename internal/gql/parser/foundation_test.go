package parser

// Area F's registration with the ISO production gate (gate_test.go). F is the
// foundation: the lexer, the tokens, the names and variables, and the shared
// machinery.
//
// Its absent productions, which the ratchet counts, are the ones whose ISO body
// is only "See the Syntax Rules", prose gqlc has not bought (gqlc-lir), and for
// which the lexer takes no deliberate reading:
//
//   - <other digit>: the lexer reads no digit but 0 to 9.
//   - <bidirectional control character> and <truncating whitespace>: the lexer
//     gives them no meaning of their own.
//   - <no escape>: before a delimited identifier the lexer refuses it with
//     ErrNoEscapeIdentifier, because what the contents then denote is settled
//     only in that prose. Before a single-quoted string it scans the literal,
//     and area LIT decides what it denotes.

func init() {
	registerArea(gateArea{
		name: "F",
		bead: "gqlc-ie2fj.2.1",
		files: []string{
			"doc.go", "errors.go", "expr.go", "keywords.go", "lexer.go", "names.go",
			"options.go", "parser.go",
		},
		absentRatchet: 4,
	})
}
