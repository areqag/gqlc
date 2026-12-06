package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// The foundation's productions above the lexer: identifiers, the names that
// wrap them, <unsigned integer> and <implies>. Every other lexical production
// the foundation owns is a token, or a part of one, and lexer.go reads it.

// parseIdentifier parses an <identifier>: a <regular identifier> or a
// <delimited identifier>.
func (p *parser) parseIdentifier() (*ast.Identifier, error) {
	return p.identifierAs("identifier")
}

// parseRegularIdentifier parses a <regular identifier>: a word that is not a
// reserved word.
func (p *parser) parseRegularIdentifier() (*ast.Identifier, error) {
	t := p.tok()
	if t.kind != tokWord || isReserved(t.text) {
		return nil, p.unexpected(production("regular identifier"))
	}
	p.next()
	return &ast.Identifier{Pos: t.pos, Name: t.text, Form: ast.RegularIdentifier}, nil
}

// parseDelimitedIdentifier parses a <delimited identifier>. The lexer has
// decoded it already. One after a <no escape> it refuses (ErrNoEscapeIdentifier).
func (p *parser) parseDelimitedIdentifier() (*ast.Identifier, error) {
	t := p.tok()
	if t.kind != tokDelimited {
		return nil, p.unexpected(production("delimited identifier"))
	}
	if t.noEscape {
		return nil, &SyntaxError{Pos: t.pos, Found: t.describe(), Err: ErrNoEscapeIdentifier}
	}
	p.next()
	return &ast.Identifier{Pos: t.pos, Name: t.value, Form: t.form}, nil
}

// atIdentifier reports whether the current token is an <identifier>.
func (p *parser) atIdentifier() bool {
	t := p.tok()
	return t.kind == tokDelimited || (t.kind == tokWord && !isReserved(t.text))
}

// identifierAs parses an <identifier> standing for the production named name,
// which a syntax error then expects.
func (p *parser) identifierAs(name string) (*ast.Identifier, error) {
	if !p.atIdentifier() {
		return nil, p.unexpected(production(name))
	}
	if p.tok().kind == tokDelimited {
		return p.parseDelimitedIdentifier()
	}
	return p.parseRegularIdentifier()
}

// parseObjectName parses an <object name>.
func (p *parser) parseObjectName() (*ast.Identifier, error) { return p.identifierAs("object name") }

// parseGraphTypeName parses a <graph type name>.
func (p *parser) parseGraphTypeName() (*ast.Identifier, error) {
	return p.identifierAs("graph type name")
}

// parseNodeTypeName parses a <node type name>.
func (p *parser) parseNodeTypeName() (*ast.Identifier, error) {
	return p.identifierAs("node type name")
}

// parseEdgeTypeName parses an <edge type name>.
func (p *parser) parseEdgeTypeName() (*ast.Identifier, error) {
	return p.identifierAs("edge type name")
}

// parseLabelName parses a <label name>.
func (p *parser) parseLabelName() (*ast.Identifier, error) { return p.identifierAs("label name") }

// parsePropertyName parses a <property name>.
func (p *parser) parsePropertyName() (*ast.Identifier, error) {
	return p.identifierAs("property name")
}

// parseFieldName parses a <field name>.
func (p *parser) parseFieldName() (*ast.Identifier, error) { return p.identifierAs("field name") }

// parseSchemaName parses a <schema name>.
func (p *parser) parseSchemaName() (*ast.Identifier, error) { return p.identifierAs("schema name") }

// parseDirectoryName parses a <directory name>.
func (p *parser) parseDirectoryName() (*ast.Identifier, error) {
	return p.identifierAs("directory name")
}

// parseParameterName parses the <parameter name> of the parameter reference
// that is the current token, and consumes the token. ISO makes a <substituted
// parameter reference> one token, $$ and its name together, so the name is not
// a token of its own: area REF's <substituted parameter reference> takes the
// reference's position from the current token, then calls this for the name.
// The name's position is just past the $ or $$.
func (p *parser) parseParameterName() (*ast.Identifier, error) {
	t := p.tok()
	if t.kind != tokSubstitutedParameter && t.kind != tokGeneralParameter {
		return nil, p.unexpected(production("parameter name"))
	}
	p.next()
	skip := 1
	if t.kind == tokSubstitutedParameter {
		skip = 2
	}
	pos := t.pos
	pos.Offset += skip
	pos.Column += skip
	return &ast.Identifier{Pos: pos, Name: t.value, Form: t.form}, nil
}

// parseSeparatedIdentifier parses a <separated identifier>. It is only ever a
// <parameter name>, so it shares that production's reading.
func (p *parser) parseSeparatedIdentifier() (*ast.Identifier, error) {
	return p.parseParameterName()
}

// parseUnsignedInteger parses an <unsigned integer>.
func (p *parser) parseUnsignedInteger() (*ast.UnsignedInteger, error) {
	t := p.tok()
	if t.kind != tokInteger {
		return nil, p.unexpected(production("unsigned integer"))
	}
	p.next()
	return &ast.UnsignedInteger{Pos: t.pos, Text: t.text, Base: t.base}, nil
}

// parseUnsignedDecimalInteger parses an <unsigned decimal integer>.
func (p *parser) parseUnsignedDecimalInteger() (*ast.UnsignedInteger, error) {
	if t := p.tok(); t.kind != tokInteger || t.base != ast.Decimal {
		return nil, p.unexpected(production("unsigned decimal integer"))
	}
	return p.parseUnsignedInteger()
}

// atImplies reports whether the current token opens an <implies>.
func (p *parser) atImplies() bool { return p.atSymbol("=>") || p.atKeyword("IMPLIES") }

// parseImplies parses an <implies>: => or IMPLIES.
func (p *parser) parseImplies() (*ast.Implies, error) {
	if !p.atImplies() {
		return nil, p.unexpected(quoteSymbol("=>"), "IMPLIES")
	}
	t := p.next()
	return &ast.Implies{Pos: t.pos, Keyword: t.kind == tokWord}, nil
}

// parseAuthorizationIdentifier parses an <authorization identifier>.
func (p *parser) parseAuthorizationIdentifier() (*ast.Identifier, error) {
	return p.identifierAs("authorization identifier")
}

// parseProcedureName parses a <procedure name>.
func (p *parser) parseProcedureName() (*ast.Identifier, error) {
	return p.identifierAs("procedure name")
}

// parseGraphName parses a <graph name>: a <regular identifier> or a <delimited
// graph name>.
func (p *parser) parseGraphName() (*ast.Identifier, error) { return p.identifierAs("graph name") }

// parseDelimitedGraphName parses a <delimited graph name>, which is a <delimited
// identifier>.
func (p *parser) parseDelimitedGraphName() (*ast.Identifier, error) {
	return p.delimitedAs("delimited graph name")
}

// parseBindingTableName parses a <binding table name>: a <regular identifier> or
// a <delimited binding table name>.
func (p *parser) parseBindingTableName() (*ast.Identifier, error) {
	return p.identifierAs("binding table name")
}

// parseDelimitedBindingTableName parses a <delimited binding table name>, which
// is a <delimited identifier>.
func (p *parser) parseDelimitedBindingTableName() (*ast.Identifier, error) {
	return p.delimitedAs("delimited binding table name")
}

// parseNonDelimitedIdentifier parses a <non-delimited identifier>: a <regular
// identifier>, or an <extended identifier>. An extended identifier that is not
// also a regular one opens with a digit, and the lexer reads one only as a
// parameter name, so here it is a regular identifier.
func (p *parser) parseNonDelimitedIdentifier() (*ast.Identifier, error) {
	return p.regularAs("non-delimited identifier")
}

// parseBindingVariable parses a <binding variable>, which is a <regular
// identifier>.
func (p *parser) parseBindingVariable() (*ast.Identifier, error) {
	return p.regularAs("binding variable")
}

// parseObjectNameOrBindingVariable parses an <object name or binding variable>,
// which is a <regular identifier>.
func (p *parser) parseObjectNameOrBindingVariable() (*ast.Identifier, error) {
	return p.regularAs("object name or binding variable")
}

// parseElementVariable parses an <element variable>, which is a <binding
// variable>.
func (p *parser) parseElementVariable() (*ast.Identifier, error) {
	return p.regularAs("element variable")
}

// parsePathVariable parses a <path variable>, which is a <binding variable>.
func (p *parser) parsePathVariable() (*ast.Identifier, error) { return p.regularAs("path variable") }

// parseSubpathVariable parses a <subpath variable>, which is a <regular
// identifier>.
func (p *parser) parseSubpathVariable() (*ast.Identifier, error) {
	return p.regularAs("subpath variable")
}

// parsePathOrSubpathVariable parses a <path or subpath variable>. Its two
// alternatives are both regular identifiers, so the syntax cannot tell them
// apart; where the variable stands decides, and the caller knows that.
func (p *parser) parsePathOrSubpathVariable() (*ast.Identifier, error) {
	return p.regularAs("path or subpath variable")
}

// parseGraphPatternVariable parses a <graph pattern variable>: an <element
// variable> or a <path or subpath variable>, all regular identifiers, told
// apart by where they stand.
func (p *parser) parseGraphPatternVariable() (*ast.Identifier, error) {
	return p.regularAs("graph pattern variable")
}

// regularAs parses a <regular identifier> standing for the production named
// name, which a syntax error then expects.
func (p *parser) regularAs(name string) (*ast.Identifier, error) {
	if t := p.tok(); t.kind != tokWord || isReserved(t.text) {
		return nil, p.unexpected(production(name))
	}
	return p.parseRegularIdentifier()
}

// delimitedAs parses a <delimited identifier> standing for the production named
// name, which a syntax error then expects.
func (p *parser) delimitedAs(name string) (*ast.Identifier, error) {
	if p.tok().kind != tokDelimited {
		return nil, p.unexpected(production(name))
	}
	return p.parseDelimitedIdentifier()
}

// parseGeneralParameterReference parses a <general parameter reference>: $ and
// a <parameter name>, which ISO makes one token.
func (p *parser) parseGeneralParameterReference() (*ast.GeneralParameterReference, error) {
	t := p.tok()
	if t.kind != tokGeneralParameter {
		return nil, p.unexpected(production("general parameter reference"))
	}
	name, err := p.parseParameterName()
	if err != nil {
		return nil, err
	}
	return &ast.GeneralParameterReference{Pos: t.pos, Name: name}, nil
}
