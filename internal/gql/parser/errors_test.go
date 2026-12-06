package parser

import (
	"errors"
	"fmt"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

func TestSyntaxErrorFormat(t *testing.T) {
	at := ast.Pos{Offset: 4, Line: 2, Column: 3}
	for _, c := range []struct {
		err  SyntaxError
		want string
	}{
		{SyntaxError{Pos: at}, "2:3: syntax error"},
		{SyntaxError{Pos: at, Found: `"x"`}, `2:3: syntax error: found "x"`},
		{SyntaxError{Pos: at, Found: `"x"`, Expected: []string{"A"}}, `2:3: syntax error: found "x", expected A`},
		{SyntaxError{Pos: at, Found: `"x"`, Expected: []string{"A", `")"`}}, `2:3: syntax error: found "x", expected A or ")"`},
		{SyntaxError{Pos: at, Expected: []string{"A", "B", "<c>"}}, "2:3: syntax error, expected A, B or <c>"},
		{SyntaxError{Pos: at, Err: ErrTooDeep, Found: `"("`}, `2:3: syntax error: brackets nested too deep: found "("`},
	} {
		mustErrorText(t, &c.err, c.want)
	}
}

func TestSyntaxErrorUnwraps(t *testing.T) {
	err := fmt.Errorf("schema: %w", &SyntaxError{Err: ErrPathTooLong})
	mustErrorIs(t, err, ErrPathTooLong)
	var se *SyntaxError
	mustErrorAs(t, err, &se)
	mustNotErrorIs(t, err, ErrTooDeep)
}

func TestErrUnimplemented(t *testing.T) {
	err := error(ErrUnimplemented{Production: "match statement", Pos: ast.Pos{Line: 3, Column: 7}})
	mustErrorText(t, err, "3:7: ISO production <match statement> is not implemented")
	var u ErrUnimplemented
	mustErrorAs(t, errors.Join(errors.New("other"), err), &u)
	mustEqual(t, "match statement", u.Production)
	var se *SyntaxError
	mustNotErrorAs(t, err, &se, "an unimplemented production is not a syntax error")
}
