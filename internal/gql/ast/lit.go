package ast

import (
	"encoding/hex"
	"strconv"
)

// Area LIT, bead gqlc-ie2fj.6.15.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area LIT owns this file. It declares the node of each of the
// area's productions: the literals. A production that is a choice between
// alternatives is a sealed interface; the marker methods below the types make
// each alternative's node satisfy it (doc.go).
//
// A literal's node records what the source says: a numeric literal keeps its
// spelling beside its parts, a character string its decoded value, a byte
// string its hex digits. What a literal's value means, whether a date string
// names a date, whether a number fits a type, is not syntax and is not decided
// here.

// Literal is a <literal>, a choice: a SignedNumericLiteral or a GeneralLiteral.
// Area VEXP names it.
type Literal interface {
	ValueSpecification
	isLiteral()
}

// UnsignedLiteral is an <unsigned literal>, a choice: an
// UnsignedNumericLiteral or a GeneralLiteral. Area VEXP names it.
type UnsignedLiteral interface {
	UnsignedValueSpecification
	isUnsignedLiteral()
}

// GeneralLiteral is a <general literal>, a choice: a BooleanLiteral,
// CharacterStringLiteral, ByteStringLiteral, TemporalLiteral, DurationLiteral,
// NullLiteral, ListLiteral or RecordLiteral. It is an alternative of both
// Literal and UnsignedLiteral.
type GeneralLiteral interface {
	Literal
	UnsignedLiteral
	isGeneralLiteral()
}

// BooleanLiteral is a <boolean literal>. Value is TRUE, FALSE or UNKNOWN, in
// upper case whatever the source's case.
type BooleanLiteral struct {
	Pos
	Value string
}

// QuoteForm says which quote delimits a <character string literal>.
type QuoteForm int

// The two alternatives of <character string literal>.
const (
	// SingleQuoted is a <single quoted character sequence>.
	SingleQuoted QuoteForm = iota + 1
	// DoubleQuoted is a <double quoted character sequence>.
	DoubleQuoted
)

// String names the form after its ISO production.
func (f QuoteForm) String() string {
	switch f {
	case SingleQuoted:
		return "single-quoted"
	case DoubleQuoted:
		return "double-quoted"
	}
	return "QuoteForm(" + strconv.Itoa(int(f)) + ")"
}

// CharacterStringLiteral is a <character string literal>, and the node of
// <single quoted character sequence>.
//
// Value is what the literal denotes: the quotes are gone, a doubled delimiter
// is one, and escapes are resolved. NoEscape records a <no escape> (@) before
// the sequence, after which a reverse solidus is an ordinary character and
// Value keeps it.
type CharacterStringLiteral struct {
	Pos
	Value    string
	Quote    QuoteForm
	NoEscape bool
}

// ByteStringLiteral is a <byte string literal>. Hex is its hex digits as
// written, in order, with the X, the quotes, the spaces and the separators
// between its parts gone; their count is even.
type ByteStringLiteral struct {
	Pos
	Hex string
}

// Bytes returns the bytes the literal denotes.
func (n *ByteStringLiteral) Bytes() []byte {
	b, err := hex.DecodeString(n.Hex)
	if err != nil {
		panic("ast: ByteStringLiteral.Hex is not pairs of hex digits: " + strconv.Quote(n.Hex))
	}
	return b
}

// SignedNumericLiteral is a <signed numeric literal>: an optional sign and an
// unsigned numeric literal. Sign is nil when there is none.
type SignedNumericLiteral struct {
	Pos
	Sign   *Sign
	Number UnsignedNumericLiteral
}

// Sign is a <sign>: a plus sign, or a minus sign when Minus is set.
type Sign struct {
	Pos
	Minus bool
}

// UnsignedNumericLiteral is an <unsigned numeric literal>, a choice: an
// ExactNumericLiteral or an ApproximateNumericLiteral.
type UnsignedNumericLiteral interface {
	UnsignedLiteral
	Literal
	isUnsignedNumericLiteral()
}

// NumberParts are the parts a numeric literal is spelled with. Text is the
// literal as written, so that a printer can reproduce it. Base is the radix of
// an <unsigned integer>, Decimal for every other literal. Mantissa is the
// digits before any exponent, with any period, without underscores or a 0x, 0o
// or 0b prefix: "1.5", ".5", "1.", "ff". Exponent is the signed decimal integer
// after E, without underscores, or "" when there is none. Suffix is the exact
// or approximate number suffix in upper case, M, F or D, or "".
type NumberParts struct {
	Text     string
	Base     IntegerBase
	Mantissa string
	Exponent string
	Suffix   string
}

// ExactNumericLiteral is an <exact numeric literal>: an <unsigned integer> in
// any base, a decimal in common notation, or a literal with the exact number
// suffix M.
type ExactNumericLiteral struct {
	Pos
	NumberParts
}

// ApproximateNumericLiteral is an <approximate numeric literal>: a decimal in
// scientific notation without a suffix, or one with the approximate number
// suffix F or D.
type ApproximateNumericLiteral struct {
	Pos
	NumberParts
}

// TemporalLiteral is a <temporal literal>, a choice: a DateLiteral, a
// TimeLiteral or a DatetimeLiteral. <SQL-datetime literal> has no node: gqlc's
// reading of it gives it no syntax of its own (internal/gql/parser, lit.go).
type TemporalLiteral interface {
	GeneralLiteral
	isTemporalLiteral()
}

// DateLiteral is a <date literal>: DATE and a date string.
type DateLiteral struct {
	Pos
	String *DateString
}

// TimeLiteral is a <time literal>: TIME and a time string.
type TimeLiteral struct {
	Pos
	String *TimeString
}

// DatetimeLiteral is a <datetime literal>: DATETIME, or TIMESTAMP when
// Timestamp is set, and a datetime string.
type DatetimeLiteral struct {
	Pos
	Timestamp bool
	String    *DatetimeString
}

// DateString is a <date string>: a character string literal. Whether its
// value names a date is not syntax, and is not checked. Area TEMP names it.
type DateString struct {
	Pos
	Literal *CharacterStringLiteral
}

// TimeString is a <time string>: a character string literal. Area TEMP names
// it.
type TimeString struct {
	Pos
	Literal *CharacterStringLiteral
}

// DatetimeString is a <datetime string>: a character string literal. Area TEMP
// names it.
type DatetimeString struct {
	Pos
	Literal *CharacterStringLiteral
}

// TimeZoneString is a <time zone string>: a character string literal. Area
// PROG names it.
type TimeZoneString struct {
	Pos
	Literal *CharacterStringLiteral
}

// DurationLiteral is a <duration literal>: DURATION and a duration string.
// <SQL-interval literal> has no node: gqlc's reading of it gives it no syntax
// of its own (internal/gql/parser, lit.go).
type DurationLiteral struct {
	Pos
	String *DurationString
}

// DurationString is a <duration string>: a character string literal. ISO8601
// is its value read as an <iso8601 years and months> or an <iso8601 days and
// time>, or nil when the value is neither. A value that is neither is not
// refused: <duration string> is any character string literal in the BNF, and
// what may stand in one is the Syntax Rules' to say. Area TEMP names it.
type DurationString struct {
	Pos
	Literal *CharacterStringLiteral
	ISO8601 *ISO8601Duration
}

// DurationForm says which ISO 8601 production a duration's value takes.
type DurationForm int

// The two forms of an ISO 8601 duration ISO's BNF spells.
const (
	// YearsAndMonths is an <iso8601 years and months>: P, then years, then
	// months, each optional.
	YearsAndMonths DurationForm = iota + 1
	// DaysAndTime is an <iso8601 days and time>: P, optional days, T, then
	// hours, minutes and seconds, each optional.
	DaysAndTime
)

// String names the form after its ISO production.
func (f DurationForm) String() string {
	switch f {
	case YearsAndMonths:
		return "years and months"
	case DaysAndTime:
		return "days and time"
	}
	return "DurationForm(" + strconv.Itoa(int(f)) + ")"
}

// ISO8601Duration is a duration string's value read as ISO's BNF spells an ISO
// 8601 duration. Each component is the number written before its designator,
// an <iso8601 sint>, minus sign included, or "" when the component is absent;
// Seconds may carry a period and a fraction. It is not a node: it lies inside
// one token, and has no position of its own.
type ISO8601Duration struct {
	Form    DurationForm
	Years   string
	Months  string
	Days    string
	Hours   string
	Minutes string
	Seconds string
}

// NullLiteral is a <null literal>. Area VEXP names it.
type NullLiteral struct {
	Pos
}

// ListLiteral is a <list literal>: a list value constructor by enumeration,
// which area AGGL reads.
type ListLiteral struct {
	Pos
	Constructor *ListValueConstructorByEnumeration
}

// RecordLiteral is a <record literal>: a record constructor, which area AGGL
// reads.
type RecordLiteral struct {
	Pos
	Constructor *RecordConstructor
}

// The markers. A general literal is a literal, an unsigned literal and, up the
// chain of <unsigned value specification>, a value expression and an object
// expression primary; so is an unsigned numeric literal. A signed numeric
// literal is only a literal. They all live here, since every type that needs
// them is area LIT's.

func (*SignedNumericLiteral) isLiteral()            {}
func (*SignedNumericLiteral) isValueSpecification() {}

func (*ExactNumericLiteral) isUnsignedNumericLiteral()       {}
func (*ApproximateNumericLiteral) isUnsignedNumericLiteral() {}

func (*DateLiteral) isTemporalLiteral()     {}
func (*TimeLiteral) isTemporalLiteral()     {}
func (*DatetimeLiteral) isTemporalLiteral() {}

func (*BooleanLiteral) isGeneralLiteral()         {}
func (*CharacterStringLiteral) isGeneralLiteral() {}
func (*ByteStringLiteral) isGeneralLiteral()      {}
func (*DateLiteral) isGeneralLiteral()            {}
func (*TimeLiteral) isGeneralLiteral()            {}
func (*DatetimeLiteral) isGeneralLiteral()        {}
func (*DurationLiteral) isGeneralLiteral()        {}
func (*NullLiteral) isGeneralLiteral()            {}
func (*ListLiteral) isGeneralLiteral()            {}
func (*RecordLiteral) isGeneralLiteral()          {}

// The assertions hold the marker lists complete.
var (
	_ GeneralLiteral         = (*BooleanLiteral)(nil)
	_ GeneralLiteral         = (*CharacterStringLiteral)(nil)
	_ GeneralLiteral         = (*ByteStringLiteral)(nil)
	_ TemporalLiteral        = (*DateLiteral)(nil)
	_ TemporalLiteral        = (*TimeLiteral)(nil)
	_ TemporalLiteral        = (*DatetimeLiteral)(nil)
	_ GeneralLiteral         = (*DurationLiteral)(nil)
	_ GeneralLiteral         = (*NullLiteral)(nil)
	_ GeneralLiteral         = (*ListLiteral)(nil)
	_ GeneralLiteral         = (*RecordLiteral)(nil)
	_ UnsignedNumericLiteral = (*ExactNumericLiteral)(nil)
	_ UnsignedNumericLiteral = (*ApproximateNumericLiteral)(nil)
	_ Literal                = (*SignedNumericLiteral)(nil)
)

func (*BooleanLiteral) isLiteral()                                                      {}
func (*BooleanLiteral) isValueSpecification()                                           {}
func (*BooleanLiteral) isUnsignedLiteral()                                              {}
func (*BooleanLiteral) isUnsignedValueSpecification()                                   {}
func (*BooleanLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()            {}
func (*BooleanLiteral) isObjectExpressionPrimary()                                      {}
func (*BooleanLiteral) isBindingTableExpression()                                       {}
func (*BooleanLiteral) isGraphExpression()                                              {}
func (*BooleanLiteral) isValueExpression()                                              {}
func (*CharacterStringLiteral) isLiteral()                                              {}
func (*CharacterStringLiteral) isValueSpecification()                                   {}
func (*CharacterStringLiteral) isUnsignedLiteral()                                      {}
func (*CharacterStringLiteral) isUnsignedValueSpecification()                           {}
func (*CharacterStringLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()    {}
func (*CharacterStringLiteral) isObjectExpressionPrimary()                              {}
func (*CharacterStringLiteral) isBindingTableExpression()                               {}
func (*CharacterStringLiteral) isGraphExpression()                                      {}
func (*CharacterStringLiteral) isValueExpression()                                      {}
func (*ByteStringLiteral) isLiteral()                                                   {}
func (*ByteStringLiteral) isValueSpecification()                                        {}
func (*ByteStringLiteral) isUnsignedLiteral()                                           {}
func (*ByteStringLiteral) isUnsignedValueSpecification()                                {}
func (*ByteStringLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()         {}
func (*ByteStringLiteral) isObjectExpressionPrimary()                                   {}
func (*ByteStringLiteral) isBindingTableExpression()                                    {}
func (*ByteStringLiteral) isGraphExpression()                                           {}
func (*ByteStringLiteral) isValueExpression()                                           {}
func (*ExactNumericLiteral) isLiteral()                                                 {}
func (*ExactNumericLiteral) isValueSpecification()                                      {}
func (*ExactNumericLiteral) isUnsignedLiteral()                                         {}
func (*ExactNumericLiteral) isUnsignedValueSpecification()                              {}
func (*ExactNumericLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()       {}
func (*ExactNumericLiteral) isObjectExpressionPrimary()                                 {}
func (*ExactNumericLiteral) isBindingTableExpression()                                  {}
func (*ExactNumericLiteral) isGraphExpression()                                         {}
func (*ExactNumericLiteral) isValueExpression()                                         {}
func (*ApproximateNumericLiteral) isLiteral()                                           {}
func (*ApproximateNumericLiteral) isValueSpecification()                                {}
func (*ApproximateNumericLiteral) isUnsignedLiteral()                                   {}
func (*ApproximateNumericLiteral) isUnsignedValueSpecification()                        {}
func (*ApproximateNumericLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase() {}
func (*ApproximateNumericLiteral) isObjectExpressionPrimary()                           {}
func (*ApproximateNumericLiteral) isBindingTableExpression()                            {}
func (*ApproximateNumericLiteral) isGraphExpression()                                   {}
func (*ApproximateNumericLiteral) isValueExpression()                                   {}
func (*DateLiteral) isLiteral()                                                         {}
func (*DateLiteral) isValueSpecification()                                              {}
func (*DateLiteral) isUnsignedLiteral()                                                 {}
func (*DateLiteral) isUnsignedValueSpecification()                                      {}
func (*DateLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()               {}
func (*DateLiteral) isObjectExpressionPrimary()                                         {}
func (*DateLiteral) isBindingTableExpression()                                          {}
func (*DateLiteral) isGraphExpression()                                                 {}
func (*DateLiteral) isValueExpression()                                                 {}
func (*TimeLiteral) isLiteral()                                                         {}
func (*TimeLiteral) isValueSpecification()                                              {}
func (*TimeLiteral) isUnsignedLiteral()                                                 {}
func (*TimeLiteral) isUnsignedValueSpecification()                                      {}
func (*TimeLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()               {}
func (*TimeLiteral) isObjectExpressionPrimary()                                         {}
func (*TimeLiteral) isBindingTableExpression()                                          {}
func (*TimeLiteral) isGraphExpression()                                                 {}
func (*TimeLiteral) isValueExpression()                                                 {}
func (*DatetimeLiteral) isLiteral()                                                     {}
func (*DatetimeLiteral) isValueSpecification()                                          {}
func (*DatetimeLiteral) isUnsignedLiteral()                                             {}
func (*DatetimeLiteral) isUnsignedValueSpecification()                                  {}
func (*DatetimeLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()           {}
func (*DatetimeLiteral) isObjectExpressionPrimary()                                     {}
func (*DatetimeLiteral) isBindingTableExpression()                                      {}
func (*DatetimeLiteral) isGraphExpression()                                             {}
func (*DatetimeLiteral) isValueExpression()                                             {}
func (*DurationLiteral) isLiteral()                                                     {}
func (*DurationLiteral) isValueSpecification()                                          {}
func (*DurationLiteral) isUnsignedLiteral()                                             {}
func (*DurationLiteral) isUnsignedValueSpecification()                                  {}
func (*DurationLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()           {}
func (*DurationLiteral) isObjectExpressionPrimary()                                     {}
func (*DurationLiteral) isBindingTableExpression()                                      {}
func (*DurationLiteral) isGraphExpression()                                             {}
func (*DurationLiteral) isValueExpression()                                             {}
func (*NullLiteral) isLiteral()                                                         {}
func (*NullLiteral) isValueSpecification()                                              {}
func (*NullLiteral) isUnsignedLiteral()                                                 {}
func (*NullLiteral) isUnsignedValueSpecification()                                      {}
func (*NullLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()               {}
func (*NullLiteral) isObjectExpressionPrimary()                                         {}
func (*NullLiteral) isBindingTableExpression()                                          {}
func (*NullLiteral) isGraphExpression()                                                 {}
func (*NullLiteral) isValueExpression()                                                 {}
func (*ListLiteral) isLiteral()                                                         {}
func (*ListLiteral) isValueSpecification()                                              {}
func (*ListLiteral) isUnsignedLiteral()                                                 {}
func (*ListLiteral) isUnsignedValueSpecification()                                      {}
func (*ListLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()               {}
func (*ListLiteral) isObjectExpressionPrimary()                                         {}
func (*ListLiteral) isBindingTableExpression()                                          {}
func (*ListLiteral) isGraphExpression()                                                 {}
func (*ListLiteral) isValueExpression()                                                 {}
func (*RecordLiteral) isLiteral()                                                       {}
func (*RecordLiteral) isValueSpecification()                                            {}
func (*RecordLiteral) isUnsignedLiteral()                                               {}
func (*RecordLiteral) isUnsignedValueSpecification()                                    {}
func (*RecordLiteral) isNonParenthesizedValueExpressionPrimarySpecialCase()             {}
func (*RecordLiteral) isObjectExpressionPrimary()                                       {}
func (*RecordLiteral) isBindingTableExpression()                                        {}
func (*RecordLiteral) isGraphExpression()                                               {}
func (*RecordLiteral) isValueExpression()                                               {}
