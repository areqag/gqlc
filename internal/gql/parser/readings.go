package parser

import (
	"path/filepath"
	"runtime"
)

// reading is gqlc's reading of a production whose ISO body defers, in whole or
// in one alternative, to the Syntax Rules (isobnf.ProseOnly). gqlc has not
// bought that prose (gqlc-lir), so there is nothing to transcribe: what the
// parser does there is gqlc's own decision, as ADR 0049 settles the questions
// held for the paid text, and none is a claim about what ISO says.
//
// Each decision is listed next to the code that carries it, registered from an
// init function in the source file of the area that owns the production, and
// pinned by a test. The production gate counts a prose-only production as
// implemented when, and only when, its reading is registered, by its owner,
// with a pin that exists (gate_test.go); a parse function alone does not count.
type reading struct {
	// production is the ISO production, spelled as ISO spells it.
	production string
	// decision is the reading: what the parser accepts there and what it
	// denotes, and why, where the free BNF does not say.
	decision string
	// pin is the test function that holds the parser to the decision.
	pin string
	// file is the source file that registered the reading; registerReadings
	// sets it.
	file string
}

// readings are the registered readings, in registration order.
var readings []reading

// registerReadings registers rs as readings of the calling source file's area.
// Call it from an init function.
func registerReadings(rs ...reading) {
	_, file, _, _ := runtime.Caller(1)
	for _, r := range rs {
		r.file = filepath.Base(file)
		readings = append(readings, r)
	}
}

// lexicalFunction registers a token-level production that an area implements
// as a plain function rather than a parse method: one whose text lies inside
// a single token, such as <exponent> inside a numeric literal or <escaped tab>
// inside a string. A parse method starts at the current token, so it cannot
// read one; a lexical function scans or decodes the token's text, and the
// lexer or the area's parse functions call it.
//
// The gate counts the production as implemented when, and only when, it is
// registered with registerLexical, by its owner, naming a function that exists
// in a source file of its owner or of area F, whose shared lexical functions
// (unescape) an area reuses rather than duplicates, and a Test function that
// pins it (gate_test.go).
type lexicalFunction struct {
	// production is the ISO production, spelled as ISO spells it.
	production string
	// function is the name of the function, or lexer method, that reads it.
	function string
	// pin is the test function that holds the function to the production.
	pin string
	// file is the source file that registered it; registerLexical sets it.
	file string
}

// lexicalFunctions are the registered lexical functions, in registration
// order.
var lexicalFunctions []lexicalFunction

// registerLexical registers fs as lexical functions of the calling source
// file's area. Call it from an init function.
func registerLexical(fs ...lexicalFunction) {
	_, file, _, _ := runtime.Caller(1)
	for _, f := range fs {
		f.file = filepath.Base(file)
		lexicalFunctions = append(lexicalFunctions, f)
	}
}
