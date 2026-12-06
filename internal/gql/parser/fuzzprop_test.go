package parser_test

import (
	"errors"
	"strings"
	"testing"

	gqlast "github.com/chibidi-io/gqlc/internal/gql/ast"
	"github.com/chibidi-io/gqlc/internal/gql/parser"
)

// TestResultViolationChecksTheErrorPosition holds resultViolation to the exact
// position property (ADR 0052, Testing 1 and 6): an error's line and column
// must be what its offset is in the source, a column counting code points.
// Each case fabricates an error at pos over src; want is a fragment of the
// violation, or "" when the position is right.
func TestResultViolationChecksTheErrorPosition(t *testing.T) {
	cases := []struct {
		name string
		src  string
		pos  gqlast.Pos
		want string
	}{
		{name: "start", src: "x", pos: gqlast.Pos{Offset: 0, Line: 1, Column: 1}},
		{name: "end of input", src: "ab", pos: gqlast.Pos{Offset: 2, Line: 1, Column: 3}},
		{name: "after a line break", src: "a\nbc", pos: gqlast.Pos{Offset: 3, Line: 2, Column: 2}},
		{name: "a carriage return is a column", src: "a\r\nb", pos: gqlast.Pos{Offset: 3, Line: 2, Column: 1}},
		{name: "a code point is one column", src: "'Ж' x", pos: gqlast.Pos{Offset: 5, Line: 1, Column: 5}},
		{name: "an invalid byte is one column", src: "\x9f\x9fx", pos: gqlast.Pos{Offset: 2, Line: 1, Column: 3}},
		{name: "column counted in bytes", src: "'Ж' x", pos: gqlast.Pos{Offset: 5, Line: 1, Column: 6}, want: "1:5"},
		{name: "line not advanced", src: "a\nb", pos: gqlast.Pos{Offset: 2, Line: 1, Column: 3}, want: "2:1"},
		{name: "column off by one", src: "abc", pos: gqlast.Pos{Offset: 1, Line: 1, Column: 1}, want: "1:2"},
		{name: "inside a code point", src: "Ж", pos: gqlast.Pos{Offset: 1, Line: 1, Column: 2}, want: "inside a code point"},
		{name: "past the end", src: "ab", pos: gqlast.Pos{Offset: 3, Line: 1, Column: 4}, want: "outside"},
		{name: "before the start", src: "ab", pos: gqlast.Pos{Offset: -1, Line: 1, Column: 1}, want: "outside"},
	}
	for _, c := range cases {
		for class, err := range map[string]error{
			"SyntaxError":      &parser.SyntaxError{Pos: c.pos, Found: `"x"`, Err: errors.New("a fabricated error")},
			"ErrUnimplemented": parser.ErrUnimplemented{Production: "a fabricated production", Pos: c.pos},
		} {
			t.Run(c.name+"/"+class, func(t *testing.T) {
				msg := resultViolation(c.src, outcome{err: err})
				switch {
				case c.want == "" && msg != "":
					t.Fatalf("a right position was reported: %s", msg)
				case c.want != "" && !strings.Contains(msg, c.want):
					t.Fatalf("got violation %q, want one containing %q", msg, c.want)
				}
			})
		}
	}
}
