package ast

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDump(t *testing.T) {
	require.Equal(t, "nil\n", Dump(nil))
	require.Equal(t, "nil\n", Dump((*Identifier)(nil)))
	require.Equal(t, "IdentifierForm(9)", IdentifierForm(9).String())
	n := &BinaryExpression{
		Pos:      Pos{Line: 1, Column: 1},
		Operator: "+",
		Left:     &UnaryExpression{Pos: Pos{Line: 1, Column: 1}, Operator: "-"},
		Right: &UnaryExpression{
			Pos:      Pos{Line: 1, Column: 5},
			Operator: "NOT",
			Operand:  &BinaryExpression{Pos: Pos{Line: 2, Column: 1}, Operator: `"`},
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
`, Dump(n))
	require.Equal(t, "Identifier @1:2\n  Name: \"a\"\n  Form: accent-quoted\n",
		Dump(&Identifier{Pos: Pos{Line: 1, Column: 2}, Name: "a", Form: AccentQuotedIdentifier}))
	require.Equal(t, "Implies @1:1\n  Keyword: true\n", Dump(&Implies{Pos: Pos{Line: 1, Column: 1}, Keyword: true}))
}

func TestUnsignedIntegerUint64(t *testing.T) {
	for text, base := range map[string]IntegerBase{"1_000": Decimal, "0x_FF": Hexadecimal, "0o17": Octal, "0b1_0": Binary} {
		v, err := (&UnsignedInteger{Text: text, Base: base}).Uint64()
		require.NoError(t, err, text)
		require.Equal(t, map[string]uint64{"1_000": 1000, "0x_FF": 255, "0o17": 15, "0b1_0": 2}[text], v, text)
	}
	v, err := (&UnsignedInteger{Text: "18446744073709551615", Base: Decimal}).Uint64()
	require.NoError(t, err)
	require.Equal(t, uint64(math.MaxUint64), v)
	_, err = (&UnsignedInteger{Text: "18446744073709551616", Base: Decimal}).Uint64()
	require.Error(t, err)
}

func TestPos(t *testing.T) {
	p := Pos{Offset: 9, Line: 2, Column: 4}
	require.Equal(t, "2:4", p.String())
	require.Equal(t, p, (&Identifier{Pos: p}).Position())
}
