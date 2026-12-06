package ast_test

import (
	"math"
	"reflect"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

func TestDump(t *testing.T) {
	equal(t, "nil\n", ast.Dump(nil))
	equal(t, "nil\n", ast.Dump((*ast.Identifier)(nil)))
	equal(t, "IdentifierForm(9)", ast.IdentifierForm(9).String())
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
	equal(t, `BinaryExpression @1:1
  Operator: "+"
  Left: UnaryExpression @1:1
    Operator: "-"
  Right: UnaryExpression @1:5
    Operator: "NOT"
    Operand: BinaryExpression @2:1
      Operator: "\""
`, ast.Dump(n))
	equal(t, "Identifier @1:2\n  Name: \"a\"\n  Form: accent-quoted\n",
		ast.Dump(&ast.Identifier{Pos: ast.Pos{Line: 1, Column: 2}, Name: "a", Form: ast.AccentQuotedIdentifier}))
	equal(t, "Implies @1:1\n  Keyword: true\n", ast.Dump(&ast.Implies{Pos: ast.Pos{Line: 1, Column: 1}, Keyword: true}))
}

func TestUnsignedIntegerUint64(t *testing.T) {
	for text, base := range map[string]ast.IntegerBase{"1_000": ast.Decimal, "0x_FF": ast.Hexadecimal, "0o17": ast.Octal, "0b1_0": ast.Binary} {
		v, err := (&ast.UnsignedInteger{Text: text, Base: base}).Uint64()
		noError(t, err)
		equal(t, map[string]uint64{"1_000": 1000, "0x_FF": 255, "0o17": 15, "0b1_0": 2}[text], v)
	}
	v, err := (&ast.UnsignedInteger{Text: "18446744073709551615", Base: ast.Decimal}).Uint64()
	noError(t, err)
	equal(t, uint64(math.MaxUint64), v)
	_, err = (&ast.UnsignedInteger{Text: "18446744073709551616", Base: ast.Decimal}).Uint64()
	if err == nil {
		t.Fatal("want an error: the value does not fit in 64 bits")
	}
}

func TestPos(t *testing.T) {
	p := ast.Pos{Offset: 9, Line: 2, Column: 4}
	equal(t, "2:4", p.String())
	equal(t, p, (&ast.Identifier{Pos: p}).Position())
}

// equal fails the test unless want and got are deeply equal. The package's
// tests use the standard library alone (bd gqlc-m5rc).
func equal(t *testing.T, want, got any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("not equal:\nwant: %#v\ngot:  %#v", want, got)
	}
}

func noError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
