package ast

import "strings"

func (n *BooleanLiteral) printTo(p *printer) { p.kw(n.Value) }

func (n *CharacterStringLiteral) printTo(p *printer) { p.token(litStringText(n)) }

func (n *ByteStringLiteral) printTo(p *printer) { p.token("X'" + n.Hex + "'") }

func (n *SignedNumericLiteral) printTo(p *printer) {
	p.opt(n.Sign)
	p.node(n.Number)
}

func (n *Sign) printTo(p *printer) {
	if n.Minus {
		p.kw("-")
	} else {
		p.kw("+")
	}
}

// A numeric literal is written as it was spelled: Text keeps its base prefix,
// underscores, exponent and suffix.

func (n *ExactNumericLiteral) printTo(p *printer) { p.token(n.Text) }

func (n *ApproximateNumericLiteral) printTo(p *printer) { p.token(n.Text) }

func (n *DateLiteral) printTo(p *printer) {
	p.kw("DATE")
	p.node(n.String)
}

func (n *TimeLiteral) printTo(p *printer) {
	p.kw("TIME")
	p.node(n.String)
}

func (n *DatetimeLiteral) printTo(p *printer) {
	if n.Timestamp {
		p.kw("TIMESTAMP")
	} else {
		p.kw("DATETIME")
	}
	p.node(n.String)
}

func (n *DateString) printTo(p *printer) { p.node(n.Literal) }

func (n *TimeString) printTo(p *printer) { p.node(n.Literal) }

func (n *DatetimeString) printTo(p *printer) { p.node(n.Literal) }

func (n *TimeZoneString) printTo(p *printer) { p.node(n.Literal) }

func (n *DurationLiteral) printTo(p *printer) {
	p.kw("DURATION")
	p.node(n.String)
}

// The ISO8601 reading of a duration string is derived from its value, so the
// literal alone writes it.
func (n *DurationString) printTo(p *printer) { p.node(n.Literal) }

func (n *NullLiteral) printTo(p *printer) { p.kw("NULL") }

func (n *ListLiteral) printTo(p *printer) { p.node(n.Constructor) }

func (n *RecordLiteral) printTo(p *printer) { p.node(n.Constructor) }

// litStringText spells a character string literal in its quote form. With
// escapes, the reverse solidus and the line breaks are escaped and the quote
// doubled (quoteDelimited), so that the decoded value comes back. After a <no
// escape> only the doubled quote is available: a reverse solidus is ordinary
// there, and a value that holds a line break cannot have been read from one.
func litStringText(n *CharacterStringLiteral) string {
	q := '\''
	if n.Quote == DoubleQuoted {
		q = '"'
	}
	if !n.NoEscape {
		return quoteDelimited(n.Value, q)
	}
	qs := string(q)
	return "@" + qs + strings.ReplaceAll(n.Value, qs, qs+qs) + qs
}
