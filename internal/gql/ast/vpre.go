package ast

// Area VPRE, bead gqlc-ie2fj.2.7: the predefined value types of ISO 18.9, and
// gqlc's two type extensions, UUID and VECTOR.
//
// A type written with one or more keywords records them in Name, upper case and
// separated by single spaces, whatever case and spacing the source used: bool
// is "BOOL", double   precision is "DOUBLE PRECISION", timestamp without time
// zone is "TIMESTAMP WITHOUT TIME ZONE". Name tells apart the spellings ISO
// gives one production; whether two spellings denote the same type is the
// schema layer's business, not the tree's (ADR 0052 decision 1).
//
// A type that may end in <not null> holds it in NotNull, nil when absent.

// ValueType is a <value type>, a choice: each alternative's node implements it.
// Areas LABEL, PRED, PROC, VCON and VEXP name it.
type ValueType interface {
	Node
	isValueType()
}

// PredefinedType is a <predefined type>, a choice: each alternative's node
// implements it. Its alternatives include nodes of area VCON.
type PredefinedType interface {
	ValueType
	isPredefinedType()
}

// GQLCExtension is implemented by the nodes of the value types gqlc adds to
// ISO's grammar, UUID and VECTOR (ADR 0047, ADR 0051, ADR 0052 decision 3).
// Neither has an ISO production; the parser accepts both by default, and a
// consumer that wants ISO alone tells them apart with a type assertion.
type GQLCExtension interface {
	PredefinedType
	isGQLCExtension()
}

// NotNull is a <not null>: the keywords NOT NULL. Area VCON names it.
type NotNull struct {
	Pos
}

// BooleanType is a <boolean type>: BOOL or BOOLEAN.
type BooleanType struct {
	Pos
	Name    string
	NotNull *NotNull
}

// CharacterStringType is a <character string type>: STRING, CHAR or VARCHAR.
// STRING may carry MinLength and MaxLength, CHAR FixedLength, and VARCHAR
// MaxLength.
type CharacterStringType struct {
	Pos
	Name        string
	MinLength   *MinLength
	MaxLength   *MaxLength
	FixedLength *FixedLength
	NotNull     *NotNull
}

// ByteStringType is a <byte string type>: BYTES, BINARY or VARBINARY, with
// lengths as CharacterStringType has them.
type ByteStringType struct {
	Pos
	Name        string
	MinLength   *MinLength
	MaxLength   *MaxLength
	FixedLength *FixedLength
	NotNull     *NotNull
}

// MinLength is a <min length>.
type MinLength struct {
	Pos
	Value *UnsignedInteger
}

// MaxLength is a <max length>. Area VCON names it.
type MaxLength struct {
	Pos
	Value *UnsignedInteger
}

// FixedLength is a <fixed length>.
type FixedLength struct {
	Pos
	Value *UnsignedInteger
}

// NumericType is a <numeric type>, a choice: each alternative's node
// implements it.
type NumericType interface {
	PredefinedType
	isNumericType()
}

// ExactNumericType is an <exact numeric type>, a choice: each alternative's
// node implements it.
type ExactNumericType interface {
	NumericType
	isExactNumericType()
}

// BinaryExactNumericType is a <binary exact numeric type>, a choice: each
// alternative's node implements it.
type BinaryExactNumericType interface {
	ExactNumericType
	isBinaryExactNumericType()
}

// SignedBinaryExactNumericType is a <signed binary exact numeric type>. It is
// either a keyword, in Name (INT8 to INT256, SMALLINT, INT, BIGINT), with
// Precision only for INT; or a <verbose binary exact numeric type>, in Verbose,
// with Signed set when the keyword SIGNED came before it. The verbose form
// holds its own NotNull.
type SignedBinaryExactNumericType struct {
	Pos
	Name      string
	Precision *Precision
	NotNull   *NotNull
	Signed    bool
	Verbose   *VerboseBinaryExactNumericType
}

// UnsignedBinaryExactNumericType is an <unsigned binary exact numeric type>.
// It is either a keyword, in Name (UINT8 to UINT256, USMALLINT, UINT, UBIGINT),
// with Precision only for UINT; or UNSIGNED and a <verbose binary exact numeric
// type>, in Verbose, which holds its own NotNull.
type UnsignedBinaryExactNumericType struct {
	Pos
	Name      string
	Precision *Precision
	NotNull   *NotNull
	Verbose   *VerboseBinaryExactNumericType
}

// VerboseBinaryExactNumericType is a <verbose binary exact numeric type>:
// INTEGER8 to INTEGER256, SMALL INTEGER, INTEGER, or BIG INTEGER, with
// Precision only for INTEGER.
type VerboseBinaryExactNumericType struct {
	Pos
	Name      string
	Precision *Precision
	NotNull   *NotNull
}

// DecimalExactNumericType is a <decimal exact numeric type>: DECIMAL or DEC.
// ISO admits its <not null> only after a parenthesised precision, so NotNull
// is never set without Precision.
type DecimalExactNumericType struct {
	Pos
	Name      string
	Precision *Precision
	Scale     *Scale
	NotNull   *NotNull
}

// Precision is a <precision>, an <unsigned decimal integer>.
type Precision struct {
	Pos
	Value *UnsignedInteger
}

// Scale is a <scale>, an <unsigned decimal integer>.
type Scale struct {
	Pos
	Value *UnsignedInteger
}

// ApproximateNumericType is an <approximate numeric type>: FLOAT16 to
// FLOAT256, FLOAT, REAL, DOUBLE or DOUBLE PRECISION, with Precision and Scale
// only for FLOAT.
type ApproximateNumericType struct {
	Pos
	Name      string
	Precision *Precision
	Scale     *Scale
	NotNull   *NotNull
}

// TemporalType is a <temporal type>, a choice: each alternative's node
// implements it.
type TemporalType interface {
	PredefinedType
	isTemporalType()
}

// TemporalInstantType is a <temporal instant type>, a choice: each
// alternative's node implements it.
type TemporalInstantType interface {
	TemporalType
	isTemporalInstantType()
}

// DatetimeType is a <datetime type>: ZONED DATETIME or TIMESTAMP WITH TIME
// ZONE.
type DatetimeType struct {
	Pos
	Name    string
	NotNull *NotNull
}

// LocaldatetimeType is a <localdatetime type>: LOCAL DATETIME, TIMESTAMP, or
// TIMESTAMP WITHOUT TIME ZONE.
type LocaldatetimeType struct {
	Pos
	Name    string
	NotNull *NotNull
}

// DateType is a <date type>: DATE.
type DateType struct {
	Pos
	NotNull *NotNull
}

// TimeType is a <time type>: ZONED TIME or TIME WITH TIME ZONE.
type TimeType struct {
	Pos
	Name    string
	NotNull *NotNull
}

// LocaltimeType is a <localtime type>: LOCAL TIME or TIME WITHOUT TIME ZONE.
type LocaltimeType struct {
	Pos
	Name    string
	NotNull *NotNull
}

// TemporalDurationType is a <temporal duration type>: DURATION and a
// parenthesised qualifier.
type TemporalDurationType struct {
	Pos
	Qualifier *TemporalDurationQualifier
	NotNull   *NotNull
}

// TemporalDurationQualifier is a <temporal duration qualifier>: Name is
// "YEAR TO MONTH" or "DAY TO SECOND". Area TEMP names it.
type TemporalDurationQualifier struct {
	Pos
	Name string
}

// ImmaterialValueType is an <immaterial value type>, a choice: each
// alternative's node implements it.
type ImmaterialValueType interface {
	PredefinedType
	isImmaterialValueType()
}

// NullType is a <null type>: NULL.
type NullType struct {
	Pos
}

// EmptyType is an <empty type>: NOTHING, or NULL NOT NULL, which sets
// NotNull. Name is "NOTHING" or "NULL".
type EmptyType struct {
	Pos
	Name    string
	NotNull *NotNull
}

// UUIDType is gqlc's UUID value type (ADR 0047): the non-reserved word UUID,
// with no parameters. It has no ISO production.
type UUIDType struct {
	Pos
	NotNull *NotNull
}

// VectorType is gqlc's VECTOR value type (ADR 0051): the non-reserved word
// VECTOR, an element type in angle brackets and a dimension in parentheses, as
// in VECTOR<FLOAT32>(1024). It has no ISO production. The tree takes any value
// type as the element, and whether the element may be one is the schema
// layer's business.
type VectorType struct {
	Pos
	Element   ValueType
	Dimension *UnsignedInteger
	NotNull   *NotNull
}

func (*BooleanType) isValueType()                                 {}
func (*BooleanType) isPredefinedType()                            {}
func (*CharacterStringType) isValueType()                         {}
func (*CharacterStringType) isPredefinedType()                    {}
func (*ByteStringType) isValueType()                              {}
func (*ByteStringType) isPredefinedType()                         {}
func (*SignedBinaryExactNumericType) isValueType()                {}
func (*SignedBinaryExactNumericType) isPredefinedType()           {}
func (*SignedBinaryExactNumericType) isNumericType()              {}
func (*SignedBinaryExactNumericType) isExactNumericType()         {}
func (*SignedBinaryExactNumericType) isBinaryExactNumericType()   {}
func (*UnsignedBinaryExactNumericType) isValueType()              {}
func (*UnsignedBinaryExactNumericType) isPredefinedType()         {}
func (*UnsignedBinaryExactNumericType) isNumericType()            {}
func (*UnsignedBinaryExactNumericType) isExactNumericType()       {}
func (*UnsignedBinaryExactNumericType) isBinaryExactNumericType() {}
func (*DecimalExactNumericType) isValueType()                     {}
func (*DecimalExactNumericType) isPredefinedType()                {}
func (*DecimalExactNumericType) isNumericType()                   {}
func (*DecimalExactNumericType) isExactNumericType()              {}
func (*ApproximateNumericType) isValueType()                      {}
func (*ApproximateNumericType) isPredefinedType()                 {}
func (*ApproximateNumericType) isNumericType()                    {}
func (*DatetimeType) isValueType()                                {}
func (*DatetimeType) isPredefinedType()                           {}
func (*DatetimeType) isTemporalType()                             {}
func (*DatetimeType) isTemporalInstantType()                      {}
func (*LocaldatetimeType) isValueType()                           {}
func (*LocaldatetimeType) isPredefinedType()                      {}
func (*LocaldatetimeType) isTemporalType()                        {}
func (*LocaldatetimeType) isTemporalInstantType()                 {}
func (*DateType) isValueType()                                    {}
func (*DateType) isPredefinedType()                               {}
func (*DateType) isTemporalType()                                 {}
func (*DateType) isTemporalInstantType()                          {}
func (*TimeType) isValueType()                                    {}
func (*TimeType) isPredefinedType()                               {}
func (*TimeType) isTemporalType()                                 {}
func (*TimeType) isTemporalInstantType()                          {}
func (*LocaltimeType) isValueType()                               {}
func (*LocaltimeType) isPredefinedType()                          {}
func (*LocaltimeType) isTemporalType()                            {}
func (*LocaltimeType) isTemporalInstantType()                     {}
func (*TemporalDurationType) isValueType()                        {}
func (*TemporalDurationType) isPredefinedType()                   {}
func (*TemporalDurationType) isTemporalType()                     {}
func (*NullType) isValueType()                                    {}
func (*NullType) isPredefinedType()                               {}
func (*NullType) isImmaterialValueType()                          {}
func (*EmptyType) isValueType()                                   {}
func (*EmptyType) isPredefinedType()                              {}
func (*EmptyType) isImmaterialValueType()                         {}
func (*UUIDType) isValueType()                                    {}
func (*UUIDType) isPredefinedType()                               {}
func (*UUIDType) isGQLCExtension()                                {}
func (*VectorType) isValueType()                                  {}
func (*VectorType) isPredefinedType()                             {}
func (*VectorType) isGQLCExtension()                              {}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*BindingTableReferenceValueType) isPredefinedType() {}
func (*BindingTableReferenceValueType) isValueType()      {}
