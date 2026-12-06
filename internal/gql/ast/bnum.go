package ast

// Area BNUM, bead gqlc-ie2fj.6.12: boolean and numeric value expressions and
// the numeric value functions.
//
// The operator levels of both families, OR XOR AND NOT and + - * / and the
// signs, are the foundation's BinaryExpression and UnaryExpression
// (expr.go). The nodes here are the truth test, which the engine reads as a
// postfix form, and the numeric value functions, each a primary.

// BooleanTest is a <boolean test> that has a truth test: Operand IS [NOT]
// TruthValue. Not is set for IS NOT. TruthValue is TRUE, FALSE or UNKNOWN, as
// ISO spells it. A <boolean test> without one is its <boolean primary>.
type BooleanTest struct {
	Pos
	Operand    ValueExpression
	Not        bool
	TruthValue string
}

// CharLengthExpression is a <char length expression>: CHAR_LENGTH, or
// CHARACTER_LENGTH when Character is set, of a <character string value
// expression>.
type CharLengthExpression struct {
	Pos
	Character bool
	Operand   ValueExpression
}

// ByteLengthExpression is a <byte length expression>: BYTE_LENGTH, or
// OCTET_LENGTH when Octet is set, of a <byte string value expression>.
type ByteLengthExpression struct {
	Pos
	Octet   bool
	Operand ValueExpression
}

// PathLengthExpression is a <path length expression>: PATH_LENGTH of a <path
// value expression>.
type PathLengthExpression struct {
	Pos
	Operand ValueExpression
}

// CardinalityExpression is a <cardinality expression>: CARDINALITY of a
// <cardinality expression argument>, or, when Size is set, SIZE of a <list
// value expression>.
type CardinalityExpression struct {
	Pos
	Size     bool
	Argument ValueExpression
}

// AbsoluteValueExpression is an <absolute value expression>: ABS of a <numeric
// value expression>. It is also the syntax of a <duration absolute value
// function>, which the parser cannot tell apart from it: what its operand is
// decides which it is.
type AbsoluteValueExpression struct {
	Pos
	Operand ValueExpression
}

// ModulusExpression is a <modulus expression>: MOD of a dividend and a
// divisor.
type ModulusExpression struct {
	Pos
	Dividend ValueExpression
	Divisor  ValueExpression
}

// TrigonometricFunction is a <trigonometric function>: Name, a <trigonometric
// function name> in upper case such as SIN or RADIANS, of a <numeric value
// expression>.
type TrigonometricFunction struct {
	Pos
	Name    string
	Operand ValueExpression
}

// GeneralLogarithmFunction is a <general logarithm function>: LOG of a base
// and an argument.
type GeneralLogarithmFunction struct {
	Pos
	Base     ValueExpression
	Argument ValueExpression
}

// CommonLogarithm is a <common logarithm>: LOG10 of a <numeric value
// expression>.
type CommonLogarithm struct {
	Pos
	Operand ValueExpression
}

// NaturalLogarithm is a <natural logarithm>: LN of a <numeric value
// expression>.
type NaturalLogarithm struct {
	Pos
	Operand ValueExpression
}

// ExponentialFunction is an <exponential function>: EXP of a <numeric value
// expression>.
type ExponentialFunction struct {
	Pos
	Operand ValueExpression
}

// PowerFunction is a <power function>: POWER of a base and an exponent.
type PowerFunction struct {
	Pos
	Base     ValueExpression
	Exponent ValueExpression
}

// SquareRoot is a <square root>: SQRT of a <numeric value expression>.
type SquareRoot struct {
	Pos
	Operand ValueExpression
}

// FloorFunction is a <floor function>: FLOOR of a <numeric value expression>.
type FloorFunction struct {
	Pos
	Operand ValueExpression
}

// CeilingFunction is a <ceiling function>: CEIL, or CEILING when Ceiling is
// set, of a <numeric value expression>.
type CeilingFunction struct {
	Pos
	Ceiling bool
	Operand ValueExpression
}

func (*BooleanTest) isValueExpression()              {}
func (*CharLengthExpression) isValueExpression()     {}
func (*ByteLengthExpression) isValueExpression()     {}
func (*PathLengthExpression) isValueExpression()     {}
func (*CardinalityExpression) isValueExpression()    {}
func (*AbsoluteValueExpression) isValueExpression()  {}
func (*ModulusExpression) isValueExpression()        {}
func (*TrigonometricFunction) isValueExpression()    {}
func (*GeneralLogarithmFunction) isValueExpression() {}
func (*CommonLogarithm) isValueExpression()          {}
func (*NaturalLogarithm) isValueExpression()         {}
func (*ExponentialFunction) isValueExpression()      {}
func (*PowerFunction) isValueExpression()            {}
func (*SquareRoot) isValueExpression()               {}
func (*FloorFunction) isValueExpression()            {}
func (*CeilingFunction) isValueExpression()          {}
