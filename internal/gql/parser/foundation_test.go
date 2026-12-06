package parser

// Area F's registration with the ISO production gate (gate_test.go). F is the
// foundation: the lexer, the tokens, the names and variables, and the shared
// machinery.
//
// The productions ISO defers to its Syntax Rules count through their readings,
// which lexer.go registers and TestLexerReadings pins (readings.go).

func init() {
	registerArea(gateArea{
		name: "F",
		bead: "gqlc-ie2fj.2.1",
		files: []string{
			"doc.go", "errors.go", "expr.go", "keywords.go", "lexer.go", "names.go",
			"options.go", "parser.go", "readings.go",
		},
		absentRatchet: 0,
	})
}
