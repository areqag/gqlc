package ast

// The printer's cases for area VPRE. A type's Name holds its keywords upper
// case and space-separated, so writing it as one token reads back the same
// keyword sequence.

func (*NotNull) printTo(p *printer) { p.kw("NOT", "NULL") }

func (n *BooleanType) printTo(p *printer) {
	p.token(n.Name)
	p.opt(n.NotNull)
}

func (n *CharacterStringType) printTo(p *printer) {
	vpreStringType(p, n.Name, n.MinLength, n.MaxLength, n.FixedLength, n.NotNull)
}

func (n *ByteStringType) printTo(p *printer) {
	vpreStringType(p, n.Name, n.MinLength, n.MaxLength, n.FixedLength, n.NotNull)
}

// vpreStringType writes a character or byte string type: its name, the
// parenthesised length or lengths when there are any, and NOT NULL.
func vpreStringType(p *printer, name string, minLen *MinLength, maxLen *MaxLength, fixLen *FixedLength, notNull *NotNull) {
	p.token(name)
	switch {
	case fixLen != nil:
		p.parens(fixLen)
	case minLen != nil:
		p.token("(")
		p.node(minLen)
		p.token(",")
		p.opt(maxLen)
		p.token(")")
	case maxLen != nil:
		p.parens(maxLen)
	}
	p.opt(notNull)
}

func (n *MinLength) printTo(p *printer) { p.node(n.Value) }

func (n *MaxLength) printTo(p *printer) { p.node(n.Value) }

func (n *FixedLength) printTo(p *printer) { p.node(n.Value) }

func (n *SignedBinaryExactNumericType) printTo(p *printer) {
	if n.Verbose != nil {
		p.kwIf(n.Signed, "SIGNED")
		p.node(n.Verbose)
		return
	}
	vpreNamedPrecision(p, n.Name, n.Precision, n.NotNull)
}

func (n *UnsignedBinaryExactNumericType) printTo(p *printer) {
	if n.Verbose != nil {
		p.kw("UNSIGNED")
		p.node(n.Verbose)
		return
	}
	vpreNamedPrecision(p, n.Name, n.Precision, n.NotNull)
}

func (n *VerboseBinaryExactNumericType) printTo(p *printer) {
	vpreNamedPrecision(p, n.Name, n.Precision, n.NotNull)
}

// vpreNamedPrecision writes a type name, its parenthesised precision when it
// has one, and NOT NULL.
func vpreNamedPrecision(p *printer, name string, prec *Precision, notNull *NotNull) {
	p.token(name)
	if prec != nil {
		p.parens(prec)
	}
	p.opt(notNull)
}

func (n *DecimalExactNumericType) printTo(p *printer) {
	vpreNamedPrecisionScale(p, n.Name, n.Precision, n.Scale, n.NotNull)
}

func (n *ApproximateNumericType) printTo(p *printer) {
	vpreNamedPrecisionScale(p, n.Name, n.Precision, n.Scale, n.NotNull)
}

// vpreNamedPrecisionScale writes a type name, its parenthesised precision and
// optional scale when it has a precision, and NOT NULL.
func vpreNamedPrecisionScale(p *printer, name string, prec *Precision, scale *Scale, notNull *NotNull) {
	p.token(name)
	if prec != nil {
		p.token("(")
		p.node(prec)
		if scale != nil {
			p.token(",")
			p.node(scale)
		}
		p.token(")")
	}
	p.opt(notNull)
}

func (n *Precision) printTo(p *printer) { p.node(n.Value) }

func (n *Scale) printTo(p *printer) { p.node(n.Value) }

func (n *DatetimeType) printTo(p *printer) { vpreNamed(p, n.Name, n.NotNull) }

func (n *LocaldatetimeType) printTo(p *printer) { vpreNamed(p, n.Name, n.NotNull) }

func (n *DateType) printTo(p *printer) { vpreNamed(p, "DATE", n.NotNull) }

func (n *TimeType) printTo(p *printer) { vpreNamed(p, n.Name, n.NotNull) }

func (n *LocaltimeType) printTo(p *printer) { vpreNamed(p, n.Name, n.NotNull) }

// vpreNamed writes a type that is its keywords and NOT NULL.
func vpreNamed(p *printer, name string, notNull *NotNull) {
	p.token(name)
	p.opt(notNull)
}

func (n *TemporalDurationType) printTo(p *printer) {
	p.kw("DURATION")
	p.parens(n.Qualifier)
	p.opt(n.NotNull)
}

func (n *TemporalDurationQualifier) printTo(p *printer) { p.token(n.Name) }

func (*NullType) printTo(p *printer) { p.kw("NULL") }

func (n *EmptyType) printTo(p *printer) { vpreNamed(p, n.Name, n.NotNull) }

func (n *UUIDType) printTo(p *printer) { vpreNamed(p, "UUID", n.NotNull) }

func (n *VectorType) printTo(p *printer) {
	p.kw("VECTOR", "<")
	p.node(n.Element)
	p.kw(">")
	p.parens(n.Dimension)
	p.opt(n.NotNull)
}
