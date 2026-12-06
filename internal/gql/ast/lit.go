package ast

// Area LIT, bead gqlc-ie2fj.6.15.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area LIT owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area LIT adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// DateString is a <date string>. Area TEMP names it.
type DateString struct {
	Pos
}

// DatetimeString is a <datetime string>. Area TEMP names it.
type DatetimeString struct {
	Pos
}

// DurationString is a <duration string>. Area TEMP names it.
type DurationString struct {
	Pos
}

// Literal is a <literal>, a choice: each alternative's node implements it. Area
// VEXP names it.
type Literal interface {
	ValueSpecification
	isLiteral()
}

// NullLiteral is a <null literal>. Area VEXP names it.
type NullLiteral struct {
	Pos
}

// Sign is a <sign>. Areas BNUM and TEMP name it.
type Sign struct {
	Pos
}

// TimeString is a <time string>. Area TEMP names it.
type TimeString struct {
	Pos
}

// TimeZoneString is a <time zone string>. Area PROG names it.
type TimeZoneString struct {
	Pos
}

// UnsignedLiteral is an <unsigned literal>, a choice: each alternative's node
// implements it. Area VEXP names it.
type UnsignedLiteral interface {
	UnsignedValueSpecification
	isUnsignedLiteral()
}
