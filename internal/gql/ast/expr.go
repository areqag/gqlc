package ast

// The nodes the precedence reading of value expressions builds for operators
// (internal/gql/parser, expr.go). ISO spells each operator level as its own
// production, typed by its operands (<numeric value expression>, <datetime
// value expression>, <boolean term> and the rest), and tells several of them
// apart only by the types of their operands: a - b is numeric or temporal
// depending on what a and b are. The syntax cannot, so the tree records the
// operator and leaves typing to a later stage.

// BinaryExpression is an infix operator and its two operands: OR, XOR, AND,
// the comparison operators = <> < > <= >=, the concatenation operator ||, and
// the arithmetic operators + - * /. Operator is the operator as ISO spells it,
// keywords in upper case.
type BinaryExpression struct {
	Pos
	Operator string
	Left     ValueExpression
	Right    ValueExpression
}

func (*BinaryExpression) isValueExpression() {}

// UnaryExpression is a prefix operator and its operand: NOT, or the sign + or
// -.
type UnaryExpression struct {
	Pos
	Operator string
	Operand  ValueExpression
}

func (*UnaryExpression) isValueExpression() {}
