package ast

import (
	"fmt"
	"strconv"
	"strings"
)

// Pos is a position in the source: Line and Column count from 1, and Column
// counts Unicode code points, not bytes. Offset is the byte offset from the
// start of the source, counting from 0.
//
// Every node embeds a Pos, the position of its first token, and so satisfies
// Node through Position.
type Pos struct {
	Offset int
	Line   int
	Column int
}

// Position returns p. Embedding a Pos in a node promotes it, which is how every
// node satisfies Node.
func (p Pos) Position() Pos { return p }

// String renders p as line:column.
func (p Pos) String() string { return fmt.Sprintf("%d:%d", p.Line, p.Column) }

// Node is implemented by every node of the tree.
type Node interface {
	Position() Pos
}

// IdentifierForm says how an identifier was spelled.
type IdentifierForm int

// The forms of <identifier>, and the form of <extended identifier>, which only
// a <parameter name> can take.
const (
	// RegularIdentifier is a <regular identifier>: a word that is not a reserved
	// word.
	RegularIdentifier IdentifierForm = iota + 1
	// DoubleQuotedIdentifier is a <delimited identifier> spelled as a <double
	// quoted character sequence>.
	DoubleQuotedIdentifier
	// AccentQuotedIdentifier is a <delimited identifier> spelled as an <accent
	// quoted character sequence>.
	AccentQuotedIdentifier
	// ExtendedIdentifier is an <extended identifier>, which may open with a
	// digit.
	ExtendedIdentifier
)

// String names the form after its ISO production.
func (f IdentifierForm) String() string {
	switch f {
	case RegularIdentifier:
		return "regular"
	case DoubleQuotedIdentifier:
		return "double-quoted"
	case AccentQuotedIdentifier:
		return "accent-quoted"
	case ExtendedIdentifier:
		return "extended"
	}
	return "IdentifierForm(" + strconv.Itoa(int(f)) + ")"
}

// Identifier is an <identifier>, and the node of every production that is only
// a wrapper around one (<graph type name>, <label name>, <property name> and
// the rest), and of <separated identifier> and <regular identifier>.
//
// Name is the name the identifier denotes. For a delimited identifier that is
// the decoded content: the delimiters are gone, a doubled delimiter is one, and
// escapes are resolved. So city, "city" and `city` all have Name "city". Case
// is kept as written. A delimited identifier may decode to the empty name; the
// parser accepts it, and whether that is an error is the schema layer's
// business (ADR 0052 decision 1).
type Identifier struct {
	Pos
	Name string
	Form IdentifierForm
}

// IntegerBase is the radix an <unsigned integer> is written in.
type IntegerBase int

// The four alternatives of <unsigned integer>.
const (
	Decimal     IntegerBase = 10
	Hexadecimal IntegerBase = 16
	Octal       IntegerBase = 8
	Binary      IntegerBase = 2
)

// UnsignedInteger is an <unsigned integer>. Text is the literal as written,
// prefix and underscores included, so that a printer can reproduce it.
type UnsignedInteger struct {
	Pos
	Text string
	Base IntegerBase
}

// Uint64 returns the value the literal denotes, or an error when it does not
// fit in 64 bits. The literal itself has no bound; the caller decides what is
// too large.
func (n *UnsignedInteger) Uint64() (uint64, error) {
	digits := strings.ReplaceAll(n.Text, "_", "")
	if n.Base != Decimal {
		digits = digits[2:] // 0x, 0o, 0b
	}
	return strconv.ParseUint(digits, int(n.Base), 64)
}

// Implies is an <implies>: the => symbol, or the keyword IMPLIES when Keyword
// is set.
type Implies struct {
	Pos
	Keyword bool
}

// GeneralParameterReference is a <general parameter reference>: $ and a
// parameter name, as in $limit.
type GeneralParameterReference struct {
	Pos
	Name *Identifier
}
