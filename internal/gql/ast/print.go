package ast

import (
	"fmt"
	"reflect"
	"strings"
)

// Print renders n as GQL source text: text that internal/gql/parser reads, by
// the production n is the node of, back to a tree equal to n in everything but
// positions (ADR 0052, Testing 5). The parser's property test holds it to
// that.
//
// The text is one line, its tokens separated by single spaces. It is not the
// source n was parsed from: the tree keeps neither layout nor comments, nor the
// parentheses that only group (vexp.go), so Print writes parentheses around
// every operand that is an operator expression, and spells what the tree does
// not record, the case of a keyword for one, in one fixed way. What the tree
// does record, such as which of two synonyms was written or how an integer
// was spelled, it writes back as it was.
//
// Print is total over the node types of this package: each has a printTo
// method, in print_<area>.go beside the area's <area>.go (printable), a node
// type without one panics, and TestPrintIsTotal fails while one exists.
func Print(n Node) string {
	var p printer
	p.node(n)
	return p.b.String()
}

// printer accumulates the text of one Print.
type printer struct {
	b strings.Builder
}

// printable is a node the printer has a case for: every node type has a
// printTo method, in the print_*.go file named after the area file the type is
// declared in, which writes the node.
type printable interface {
	Node
	printTo(p *printer)
}

// node writes n. A nil node, which marks an optional part that is absent, is
// the caller's to skip: node refuses one, as it does a type with no printTo.
func (p *printer) node(n Node) {
	if isNil(n) {
		panic("ast.Print: a nil node; the caller skips an absent optional part")
	}
	pr, ok := n.(printable)
	if !ok {
		panic(fmt.Sprintf("ast.Print: no printer case for %T", n))
	}
	pr.printTo(p)
}

// opt writes n when it is present, and nothing when it is nil.
func (p *printer) opt(n Node) {
	if !isNil(n) {
		p.node(n)
	}
}

// isNil reports whether n is nil, or an interface holding a nil pointer.
func isNil(n Node) bool {
	if n == nil {
		return true
	}
	v := reflect.ValueOf(n)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// token writes one token, after a space unless it is the first.
func (p *printer) token(s string) {
	if p.b.Len() > 0 {
		p.b.WriteByte(' ')
	}
	p.b.WriteString(s)
}

// kw writes each of words as a token: keywords, in upper case by convention,
// and symbols.
func (p *printer) kw(words ...string) {
	for _, w := range words {
		p.token(w)
	}
}

// kwIf writes words when cond holds.
func (p *printer) kwIf(cond bool, words ...string) {
	if cond {
		p.kw(words...)
	}
}

// list writes each of items, with sep between them, as in a comma-separated
// list.
func list[N Node](p *printer, sep string, items []N) {
	for i, n := range items {
		if i > 0 {
			p.token(sep)
		}
		p.node(n)
	}
}

// parens writes n in parentheses.
func (p *printer) parens(n Node) {
	p.token("(")
	p.node(n)
	p.token(")")
}

// operand writes v, an operand of an operator or of a postfix form, in
// parentheses when it is itself an operator expression, so that the grouping
// the tree records survives a re-parse whatever the operators' binding powers.
func (p *printer) operand(v ValueExpression) {
	if needsParens(v) {
		p.parens(v)
		return
	}
	p.node(v)
}

// needsParens reports whether v, as an operand, has to be parenthesised to
// keep its grouping: an operator expression, or a form that, like one, has an
// operand of its own to its left or right unbracketed (postfixForm).
func needsParens(v ValueExpression) bool {
	switch v.(type) {
	case *BinaryExpression, *UnaryExpression:
		return true
	}
	return postfixForm(v)
}

func (n *Identifier) printTo(p *printer) { p.identifier(n) }

func (n *UnsignedInteger) printTo(p *printer) { p.token(n.Text) }

func (n *Implies) printTo(p *printer) {
	if n.Keyword {
		p.kw("IMPLIES")
	} else {
		p.kw("=>")
	}
}

func (n *GeneralParameterReference) printTo(p *printer) { p.parameter("$", n.Name) }

func (n *BinaryExpression) printTo(p *printer) {
	p.operand(n.Left)
	p.kw(n.Operator)
	p.operand(n.Right)
}

func (n *UnaryExpression) printTo(p *printer) {
	p.kw(n.Operator)
	p.operand(n.Operand)
}

// identifier writes an <identifier> in the form it was written in.
func (p *printer) identifier(n *Identifier) {
	p.token(identifierText(n))
}

// identifierText spells n in its form. A regular or extended identifier is its
// name; a delimited one is quoted, with its own delimiter doubled, and the
// characters a delimited sequence cannot hold as they are, the reverse solidus
// and the line breaks, escaped.
func identifierText(n *Identifier) string {
	switch n.Form {
	case DoubleQuotedIdentifier:
		return quoteDelimited(n.Name, '"')
	case AccentQuotedIdentifier:
		return quoteDelimited(n.Name, '`')
	case RegularIdentifier, ExtendedIdentifier:
	}
	return n.Name
}

// quoteDelimited spells s as a delimited sequence quoted by q, with escapes.
func quoteDelimited(s string, q rune) string {
	var b strings.Builder
	b.WriteRune(q)
	for _, r := range s {
		switch r {
		case q:
			b.WriteRune(q)
			b.WriteRune(q)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteRune(q)
	return b.String()
}

// parameter writes a parameter reference, sigil and name as one token: $ for a
// <general parameter reference>, $$ for a <substituted parameter reference>.
func (p *printer) parameter(sigil string, name *Identifier) {
	p.token(sigil + identifierText(name))
}
