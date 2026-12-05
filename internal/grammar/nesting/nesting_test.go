package nesting_test

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"
	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/grammar/nesting"
)

// literals is a lexer's literal names: an angle pair, an arrow spelling both,
// and a parenthesis pair.
var literals = []string{"", "'<'", "'>'", "'<->'", "'('", "')'"}

// tok is a token of a type and nothing else, which is all the checks read.
type tok struct {
	antlr.Token
	typ int
}

func (t tok) GetTokenType() int { return t.typ }

func tokens(types ...int) []antlr.Token {
	out := make([]antlr.Token, len(types))
	for i, typ := range types {
		out[i] = tok{typ: typ}
	}
	return out
}

func repeat(typ, n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = typ
	}
	return out
}

// TestAngles pins the one difference between the two checks: only
// TooDeepWithAngles counts a token spelled exactly < or >, and neither counts
// a token that merely contains one.
func TestAngles(t *testing.T) {
	opens := tokens(repeat(1, nesting.MaxDepth+1)...)
	require.Nil(t, nesting.TooDeep(literals, opens), "< is not a bracket to TooDeep")
	require.NotNil(t, nesting.TooDeepWithAngles(literals, opens))

	balanced := tokens(append(repeat(1, nesting.MaxDepth), repeat(2, nesting.MaxDepth)...)...)
	balanced = append(balanced, tokens(repeat(1, nesting.MaxDepth)...)...)
	require.Nil(t, nesting.TooDeepWithAngles(literals, balanced), "> closes")

	arrows := tokens(repeat(3, nesting.MaxDepth+1)...)
	require.Nil(t, nesting.TooDeepWithAngles(literals, arrows), "a compound <-> is not an angle bracket")

	mixed := tokens(append(repeat(1, nesting.MaxDepth/2+1), repeat(4, nesting.MaxDepth/2+1)...)...)
	require.NotNil(t, nesting.TooDeepWithAngles(literals, mixed), "angles and parentheses share one depth")
}
