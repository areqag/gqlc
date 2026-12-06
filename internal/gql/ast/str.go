package ast

// Area STR, bead gqlc-ie2fj.6.13: character and byte string expressions and
// functions.
//
// A concatenation is a BinaryExpression with the operator ||, as the engine
// builds it (expr.go), and a string primary is whatever value expression it
// is. What is left are the functions.
//
// The byte string functions are spelled as their character string namesakes
// are: LEFT, RIGHT and TRIM take the same operands, and which one a call is
// depends on its operands' types, which the syntax does not know. So a <byte
// string substring function> is a SubstringFunction and a <byte string trim
// function> a SingleCharacterTrimFunction, as the character string forms are,
// and the type of the string is left to resolution.

// CharacterStringFunction is a <character string function>, and also a <byte
// string function>: a SubstringFunction, Fold, SingleCharacterTrimFunction,
// MultiCharacterTrimFunction or NormalizeFunction.
type CharacterStringFunction interface {
	ValueExpression
	isCharacterStringFunction()
}

// TrimFunction is a <trim function>: a SingleCharacterTrimFunction or a
// MultiCharacterTrimFunction.
type TrimFunction interface {
	CharacterStringFunction
	isTrimFunction()
}

// SubstringFunction is a <substring function> or a <byte string substring
// function>: LEFT or RIGHT, the string and the length to keep.
type SubstringFunction struct {
	Pos
	// Function is LEFT or RIGHT, in upper case.
	Function string
	Source   ValueExpression
	// Length is the <string length>.
	Length ValueExpression
}

// Fold is a <fold>: UPPER or LOWER and the string.
type Fold struct {
	Pos
	// Function is UPPER or LOWER, in upper case.
	Function string
	Operand  ValueExpression
}

// SingleCharacterTrimFunction is a <single-character trim function> or a
// <byte string trim function>: TRIM and its operands.
type SingleCharacterTrimFunction struct {
	Pos
	Operands *TrimOperands
}

// TrimOperands is a <trim operands> or a <byte string trim operands>. From
// says whether FROM was written; Specification and Character are nil when
// absent, and are absent when From is false.
type TrimOperands struct {
	Pos
	Specification *TrimSpecification
	// Character is the <trim character string> or <trim byte string>.
	Character ValueExpression
	From      bool
	// Source is the <trim source> or <byte string trim source>.
	Source ValueExpression
}

// TrimSpecification is a <trim specification>.
type TrimSpecification struct {
	Pos
	// Specification is LEADING, TRAILING or BOTH, in upper case.
	Specification string
}

// MultiCharacterTrimFunction is a <multi-character trim function>: BTRIM,
// LTRIM or RTRIM, the <trim source>, and the <trim character string>, nil
// when absent.
type MultiCharacterTrimFunction struct {
	Pos
	// Function is BTRIM, LTRIM or RTRIM, in upper case.
	Function  string
	Source    ValueExpression
	Character ValueExpression
}

// NormalizeFunction is a <normalize function>: the string, and the <normal
// form>, nil when absent.
type NormalizeFunction struct {
	Pos
	Operand    ValueExpression
	NormalForm *NormalForm
}

// NormalForm is a <normal form>. Area PRED names it.
type NormalForm struct {
	Pos
	// Form is NFC, NFD, NFKC or NFKD, in upper case.
	Form string
}

func (*SubstringFunction) isValueExpression()                   {}
func (*SubstringFunction) isCharacterStringFunction()           {}
func (*Fold) isValueExpression()                                {}
func (*Fold) isCharacterStringFunction()                        {}
func (*SingleCharacterTrimFunction) isValueExpression()         {}
func (*SingleCharacterTrimFunction) isCharacterStringFunction() {}
func (*SingleCharacterTrimFunction) isTrimFunction()            {}
func (*MultiCharacterTrimFunction) isValueExpression()          {}
func (*MultiCharacterTrimFunction) isCharacterStringFunction()  {}
func (*MultiCharacterTrimFunction) isTrimFunction()             {}
func (*NormalizeFunction) isValueExpression()                   {}
func (*NormalizeFunction) isCharacterStringFunction()           {}
