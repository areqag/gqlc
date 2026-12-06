package parser

import (
	"errors"
	"fmt"
	"strings"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// SyntaxError is input that is not ISO GQL: at Pos the parser found Found, and
// one of Expected would have been acceptable there.
//
// Found describes the token: a quoted spelling such as "GRAPH" or "]->", or
// "end of input". Each entry of Expected is a keyword (GRAPH), a quoted symbol
// ("{"), or an ISO production in angle brackets (<graph type name>). Expected
// may be empty when no short list is honest.
//
// Err, when set, is the sentinel that classifies the error, such as
// ErrIdentifierEscape or ErrTooDeep; errors.Is reaches it through Unwrap. The
// parser stops at its first error, so it returns one SyntaxError; several can
// be combined with errors.Join, and errors.As finds the first.
type SyntaxError struct {
	Pos      ast.Pos
	Found    string
	Expected []string
	Err      error
}

func (e *SyntaxError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: syntax error", e.Pos)
	if e.Err != nil {
		fmt.Fprintf(&b, ": %v", e.Err)
	}
	if e.Found != "" {
		fmt.Fprintf(&b, ": found %s", e.Found)
	}
	if len(e.Expected) > 0 {
		fmt.Fprintf(&b, ", expected %s", orList(e.Expected))
	}
	return b.String()
}

// Unwrap returns the sentinel that classifies e, or nil.
func (e *SyntaxError) Unwrap() error { return e.Err }

// orList joins items as "a", "a or b", "a, b or c".
func orList(items []string) string {
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}

// ErrUnimplemented is a construct the parser recognises but does not parse yet:
// at Pos the input reaches the ISO production named Production, and no parse
// function for it has been written. It keeps an unwritten construct apart from
// malformed input while the parser grows (ADR 0052 decision 1).
//
// Production is the ISO name exactly as the BNF spells it, without angle
// brackets: "create graph statement".
type ErrUnimplemented struct {
	Production string
	Pos        ast.Pos
}

func (e ErrUnimplemented) Error() string {
	return fmt.Sprintf("%s: ISO production <%s> is not implemented", e.Pos, e.Production)
}

// The sentinels a *SyntaxError can carry in Err.
var (
	// ErrIdentifierEscape classifies a delimited identifier whose \u or \U escape
	// denotes no character: an unpaired surrogate, or a value above U+10FFFF.
	// A double-quoted sequence, which may be a string literal, carries it
	// under a neutral wording (quotedError, lexer.go).
	// Writing it out as U+FFFD would give it a name it shares with every other
	// unreadable escape.
	ErrIdentifierEscape = errors.New("escape in a delimited identifier denotes no character")

	// ErrNoEscapeIdentifier classifies a delimited identifier after a <no
	// escape>, as in @"name". The BNF admits one, and the lexer reads it, as it
	// reads @"..." as a string literal; refusing it as a name is gqlc's
	// decision (bd gqlc-ie2fj.2.1), so that every name has one spelling with its
	// escapes decoded and none in which a reverse solidus is a character.
	ErrNoEscapeIdentifier = errors.New("delimited identifier after a no escape (@): gqlc does not take one as a name")

	// ErrTooDeep classifies a bracket that opens past the MaxDepth bound.
	ErrTooDeep = errors.New("brackets nested too deep")

	// ErrPathTooLong classifies a path separator that takes a path past the
	// MaxPathLength bound.
	ErrPathTooLong = errors.New("path has too many segments")
)
