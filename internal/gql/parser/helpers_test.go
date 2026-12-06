package parser

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// productionCase is one row of a per-production table test: src parsed as one
// production must give the tree want, as ast.Dump prints it, or fail with the
// error whose text is err. Exactly one of want and err is set.
//
// want is compared after dedent, so it can be written as an indented raw
// string. err is the whole error text, so its leading line:col pins the
// position; for an ErrUnimplemented it reads "1:1: ISO production <x> is not
// implemented".
type productionCase struct {
	name string
	src  string
	want string
	err  string
	opts []Option
}

// testProduction runs cases against parse, one subtest each. A parse that
// succeeds must also consume the whole of src: a production that stops short
// fails the case, naming the token it stopped at.
//
// The error is the one ParseProgram would return, so a lexical or bound error
// the parse met replaces the failure it caused.
func testProduction[N ast.Node](t *testing.T, parse func(*parser) (N, error), cases []productionCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.NotEqual(t, c.want == "", c.err == "", "set exactly one of want and err")
			p, err := newParser([]byte(c.src), c.opts)
			require.NoError(t, err)
			n, err := parse(p)
			err = p.finish(err)
			if err == nil && !p.atEOF() {
				err = p.unexpected("end of input")
			}
			if c.err != "" {
				require.EqualError(t, err, c.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, dedent(c.want), ast.Dump(n))
		})
	}
}

// dedent removes the indentation common to the non-blank lines of s and its
// leading and trailing blank lines, and ends it with one newline.
func dedent(s string) string {
	lines := strings.Split(strings.TrimRight(strings.TrimLeft(s, "\n"), " \t\n"), "\n")
	indent := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " \t"))
		if indent < 0 || n < indent {
			indent = n
		}
	}
	for i, l := range lines {
		if len(l) >= indent {
			lines[i] = l[indent:]
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestDedent(t *testing.T) {
	require.Equal(t, "a\n  b\n", dedent("\n\t\ta\n\t\t  b\n\t"))
}

// testStubs calls each stub, named by its production, on empty input, where
// it must report that production as unimplemented at 1:1.
func testStubs(t *testing.T, stubs map[string]func(*parser) error) {
	t.Helper()
	for name, call := range stubs {
		p, err := newParser(nil, nil)
		require.NoError(t, err)
		require.EqualError(t, call(p), "1:1: ISO production <"+name+"> is not implemented", "stub for <%s>", name)
	}
}
