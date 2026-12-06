package ast_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

func TestDump(t *testing.T) {
	require.Equal(t, "nil\n", ast.Dump(nil))
	require.Equal(t, "nil\n", ast.Dump((*ast.Identifier)(nil)))
	require.Equal(t, "IdentifierForm(9)", ast.IdentifierForm(9).String())
	n := &ast.BinaryExpression{
		Pos:      ast.Pos{Line: 1, Column: 1},
		Operator: "+",
		Left:     &ast.UnaryExpression{Pos: ast.Pos{Line: 1, Column: 1}, Operator: "-"},
		Right: &ast.UnaryExpression{
			Pos:      ast.Pos{Line: 1, Column: 5},
			Operator: "NOT",
			Operand:  &ast.BinaryExpression{Pos: ast.Pos{Line: 2, Column: 1}, Operator: `"`},
		},
	}
	require.Equal(t, `BinaryExpression @1:1
  Operator: "+"
  Left: UnaryExpression @1:1
    Operator: "-"
  Right: UnaryExpression @1:5
    Operator: "NOT"
    Operand: BinaryExpression @2:1
      Operator: "\""
`, ast.Dump(n))
	require.Equal(t, "Identifier @1:2\n  Name: \"a\"\n  Form: accent-quoted\n",
		ast.Dump(&ast.Identifier{Pos: ast.Pos{Line: 1, Column: 2}, Name: "a", Form: ast.AccentQuotedIdentifier}))
	require.Equal(t, "Implies @1:1\n  Keyword: true\n", ast.Dump(&ast.Implies{Pos: ast.Pos{Line: 1, Column: 1}, Keyword: true}))
}

func TestUnsignedIntegerUint64(t *testing.T) {
	for text, base := range map[string]ast.IntegerBase{"1_000": ast.Decimal, "0x_FF": ast.Hexadecimal, "0o17": ast.Octal, "0b1_0": ast.Binary} {
		v, err := (&ast.UnsignedInteger{Text: text, Base: base}).Uint64()
		require.NoError(t, err, text)
		require.Equal(t, map[string]uint64{"1_000": 1000, "0x_FF": 255, "0o17": 15, "0b1_0": 2}[text], v, text)
	}
	v, err := (&ast.UnsignedInteger{Text: "18446744073709551615", Base: ast.Decimal}).Uint64()
	require.NoError(t, err)
	require.Equal(t, uint64(math.MaxUint64), v)
	_, err = (&ast.UnsignedInteger{Text: "18446744073709551616", Base: ast.Decimal}).Uint64()
	require.Error(t, err)
}

func TestPos(t *testing.T) {
	p := ast.Pos{Offset: 9, Line: 2, Column: 4}
	require.Equal(t, "2:4", p.String())
	require.Equal(t, p, (&ast.Identifier{Pos: p}).Position())
}
