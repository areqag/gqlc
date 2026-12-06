package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area LIT, bead gqlc-ie2fj.6.15.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area LIT owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area LIT writes it;
// area LIT replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// parseDateString parses a <date string>. Area TEMP calls it.
func (p *parser) parseDateString() (*ast.DateString, error) {
	return nil, p.unimplemented("date string")
}

// parseDatetimeString parses a <datetime string>. Area TEMP calls it.
func (p *parser) parseDatetimeString() (*ast.DatetimeString, error) {
	return nil, p.unimplemented("datetime string")
}

// parseDurationString parses a <duration string>. Area TEMP calls it.
func (p *parser) parseDurationString() (*ast.DurationString, error) {
	return nil, p.unimplemented("duration string")
}

// parseLiteral parses a <literal>. Area VEXP calls it.
func (p *parser) parseLiteral() (ast.Literal, error) {
	return nil, p.unimplemented("literal")
}

// parseNullLiteral parses a <null literal>. Area VEXP calls it.
func (p *parser) parseNullLiteral() (*ast.NullLiteral, error) {
	return nil, p.unimplemented("null literal")
}

// parseSign parses a <sign>. Areas BNUM and TEMP call it.
func (p *parser) parseSign() (*ast.Sign, error) {
	return nil, p.unimplemented("sign")
}

// parseTimeString parses a <time string>. Area TEMP calls it.
func (p *parser) parseTimeString() (*ast.TimeString, error) {
	return nil, p.unimplemented("time string")
}

// parseTimeZoneString parses a <time zone string>. Area PROG calls it.
func (p *parser) parseTimeZoneString() (*ast.TimeZoneString, error) {
	return nil, p.unimplemented("time zone string")
}

// parseUnsignedLiteral parses an <unsigned literal>. Area VEXP calls it.
func (p *parser) parseUnsignedLiteral() (ast.UnsignedLiteral, error) {
	return nil, p.unimplemented("unsigned literal")
}
