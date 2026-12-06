package parser

import (
	"slices"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area STR, bead gqlc-ie2fj.6.13: character and byte string expressions and
// functions.
//
// The string expressions are levels of the engine (expr.go): a <character
// string value expression> is a concatenation or a primary, expression of
// setStringValueExpression, and the engine's || builds the concatenation. A
// <character string primary> is a <value expression primary> or a <character
// string function>, which is registered below as a value function, at
// bpValueFunction: an operand of || and of a comparison, never of IS NULL.
//
// The byte string functions are spelled as the character string ones are:
// LEFT ( s , n ), RIGHT ( s , n ) and TRIM ( ... ) read the same whichever
// type s has, and the syntax does not know the type. So one rule reads them
// all as <character string function> and builds the node the byte string
// production would build too (ast/str.go), and the type of the string is left
// to resolution. The byte string parse functions below are the same readings
// under their own productions' names.
//
// TRIM ( opens area AGGL's <trim list function> as well, which has a comma at
// the top level of its parentheses where a <single-character trim function>
// never has one. This area's rule declines a TRIM ( whose parentheses hold one
// (atTrimListFunction), so the order the two files register in does not
// matter; TestPrimaryRulesDoNotDependOnOrder pins it.

func init() {
	for _, r := range strPrimaryRules {
		registerPrimary(r)
	}
}

// strPrimaryRules are area STR's rules in the expression engine.
var strPrimaryRules = []primaryRule{{
	production: "character string function",
	level:      bpValueFunction,
	at:         (*parser).atCharacterStringFunction,
	parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		e, err := widen[ast.ValueExpression](p.parseCharacterStringFunction())
		return e, 0, err
	},
}}

// The keywords that open each function, before its left parenthesis.
var (
	substringFunctions          = []string{"LEFT", "RIGHT"}
	foldFunctions               = []string{"UPPER", "LOWER"}
	multiCharacterTrimFunctions = []string{"BTRIM", "LTRIM", "RTRIM"}
	trimSpecifications          = []string{"LEADING", "TRAILING", "BOTH"}
	normalFormKeywords          = []string{"NFC", "NFD", "NFKC", "NFKD"}
)

// atStringCall reports whether one of the keywords kws and a left parenthesis
// are next.
func (p *parser) atStringCall(kws []string) bool {
	return slices.ContainsFunc(kws, p.atKeyword) && p.peekSymbol(1, "(")
}

// atCharacterStringFunction reports whether a <character string function>, or
// a <byte string function>, opens at the current token. It declines a TRIM (
// that opens area AGGL's <trim list function> (atTrimListFunction), so the
// two rules do not overlap whichever registers first (bd gqlc-ie2fj.6.13.2).
func (p *parser) atCharacterStringFunction() bool {
	return p.atStringCall(substringFunctions) || p.atStringCall(foldFunctions) ||
		p.atStringCall([]string{"NORMALIZE"}) || p.atStringCall(multiCharacterTrimFunctions) ||
		p.atStringCall([]string{"TRIM"}) && !p.atTrimListFunction()
}

// parseStringValueExpression parses a <string value expression>. Areas PRED and
// VEXP call it.
func (p *parser) parseStringValueExpression() (ast.ValueExpression, error) {
	return p.expression(setStringValueExpression)
}

// parseCharacterStringValueExpression parses a <character string value
// expression>. Area BNUM calls it.
func (p *parser) parseCharacterStringValueExpression() (ast.ValueExpression, error) {
	return p.expression(setStringValueExpression)
}

// parseCharacterStringConcatenation parses a <character string
// concatenation>: a string value expression built by ||.
func (p *parser) parseCharacterStringConcatenation() (ast.ValueExpression, error) {
	return p.expression(levels(bpConcatenation))
}

// parseCharacterStringPrimary parses a <character string primary>.
func (p *parser) parseCharacterStringPrimary() (ast.ValueExpression, error) {
	return p.expression(setNumericPrimary)
}

// parseByteStringValueExpression parses a <byte string value expression>. Area
// BNUM calls it.
func (p *parser) parseByteStringValueExpression() (ast.ValueExpression, error) {
	return p.expression(setStringValueExpression)
}

// parseByteStringPrimary parses a <byte string primary>.
func (p *parser) parseByteStringPrimary() (ast.ValueExpression, error) {
	return p.expression(setNumericPrimary)
}

// parseByteStringConcatenation parses a <byte string concatenation>.
func (p *parser) parseByteStringConcatenation() (ast.ValueExpression, error) {
	return p.expression(levels(bpConcatenation))
}

// parseCharacterStringFunction parses a <character string function>, and so
// also a <byte string function>, whose forms it shares.
func (p *parser) parseCharacterStringFunction() (ast.CharacterStringFunction, error) {
	switch {
	case p.atStringCall(substringFunctions):
		return widen[ast.CharacterStringFunction](p.parseSubstringFunction())
	case p.atStringCall(foldFunctions):
		return widen[ast.CharacterStringFunction](p.parseFold())
	case p.atStringCall([]string{"NORMALIZE"}):
		return widen[ast.CharacterStringFunction](p.parseNormalizeFunction())
	case p.atStringCall([]string{"TRIM"}) || p.atStringCall(multiCharacterTrimFunctions):
		return widen[ast.CharacterStringFunction](p.parseTrimFunction())
	}
	return nil, p.unexpected(production("character string function"))
}

// parseSubstringFunction parses a <substring function>.
func (p *parser) parseSubstringFunction() (*ast.SubstringFunction, error) {
	return p.substringOf(p.parseCharacterStringValueExpression)
}

// parseByteStringSubstringFunction parses a <byte string substring function>.
func (p *parser) parseByteStringSubstringFunction() (*ast.SubstringFunction, error) {
	return p.substringOf(p.parseByteStringValueExpression)
}

// substringOf reads LEFT or RIGHT ( source , <string length> ), with source read
// by the given parse function.
func (p *parser) substringOf(source func() (ast.ValueExpression, error)) (*ast.SubstringFunction, error) {
	t, err := p.stringFunctionKeyword(substringFunctions, "substring function")
	if err != nil {
		return nil, err
	}
	f := &ast.SubstringFunction{Pos: t.pos, Function: asciiUpper(t.text)}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	if f.Source, err = source(); err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol(","); err != nil {
		return nil, err
	}
	if f.Length, err = p.parseStringLength(); err != nil {
		return nil, err
	}
	return f, p.closeBracket(")")
}

// stringFunctionKeyword consumes one of the keywords kws that opens a function, or
// fails expecting the production name.
func (p *parser) stringFunctionKeyword(kws []string, name string) (token, error) {
	if !slices.ContainsFunc(kws, p.atKeyword) {
		return token{}, p.unexpected(production(name))
	}
	return p.next(), nil
}

// parseFold parses a <fold>.
func (p *parser) parseFold() (*ast.Fold, error) {
	t, err := p.stringFunctionKeyword(foldFunctions, "fold")
	if err != nil {
		return nil, err
	}
	f := &ast.Fold{Pos: t.pos, Function: asciiUpper(t.text)}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	if f.Operand, err = p.parseCharacterStringValueExpression(); err != nil {
		return nil, err
	}
	return f, p.closeBracket(")")
}

// parseTrimFunction parses a <trim function>.
func (p *parser) parseTrimFunction() (ast.TrimFunction, error) {
	if p.atKeyword("TRIM") {
		return widen[ast.TrimFunction](p.parseSingleCharacterTrimFunction())
	}
	return widen[ast.TrimFunction](p.parseMultiCharacterTrimFunction())
}

// parseSingleCharacterTrimFunction parses a <single-character trim function>.
func (p *parser) parseSingleCharacterTrimFunction() (*ast.SingleCharacterTrimFunction, error) {
	return p.trimOf(p.parseTrimOperands)
}

// parseByteStringTrimFunction parses a <byte string trim function>.
func (p *parser) parseByteStringTrimFunction() (*ast.SingleCharacterTrimFunction, error) {
	return p.trimOf(p.parseByteStringTrimOperands)
}

// trimOf reads TRIM ( operands ), with the operands read by the given parse
// function.
func (p *parser) trimOf(operands func() (*ast.TrimOperands, error)) (*ast.SingleCharacterTrimFunction, error) {
	t, err := p.expectKeyword("TRIM")
	if err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	f := &ast.SingleCharacterTrimFunction{Pos: t.pos}
	if f.Operands, err = operands(); err != nil {
		return nil, err
	}
	return f, p.closeBracket(")")
}

// parseMultiCharacterTrimFunction parses a <multi-character trim function>.
func (p *parser) parseMultiCharacterTrimFunction() (*ast.MultiCharacterTrimFunction, error) {
	t, err := p.stringFunctionKeyword(multiCharacterTrimFunctions, "multi-character trim function")
	if err != nil {
		return nil, err
	}
	f := &ast.MultiCharacterTrimFunction{Pos: t.pos, Function: asciiUpper(t.text)}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	if f.Source, err = p.parseTrimSource(); err != nil {
		return nil, err
	}
	if p.acceptSymbol(",") {
		if f.Character, err = p.parseTrimCharacterString(); err != nil {
			return nil, err
		}
	}
	return f, p.closeBracket(")")
}

// parseTrimOperands parses a <trim operands>.
func (p *parser) parseTrimOperands() (*ast.TrimOperands, error) {
	return p.trimOperandsOf(p.parseTrimCharacterString, p.parseTrimSource)
}

// parseByteStringTrimOperands parses a <byte string trim operands>.
func (p *parser) parseByteStringTrimOperands() (*ast.TrimOperands, error) {
	return p.trimOperandsOf(p.parseTrimByteString, p.parseByteStringTrimSource)
}

// trimOperandsOf reads [ [ <trim specification> ] [ character ] FROM ] source.
//
// FROM and the trim specifications are reserved words, so neither continues
// an expression: an expression followed by FROM was the trim characters, and
// one followed by anything else the source.
func (p *parser) trimOperandsOf(character, source func() (ast.ValueExpression, error)) (*ast.TrimOperands, error) {
	o := &ast.TrimOperands{Pos: p.pos()}
	var err error
	if slices.ContainsFunc(trimSpecifications, p.atKeyword) {
		if o.Specification, err = p.parseTrimSpecification(); err != nil {
			return nil, err
		}
	}
	if !p.atKeyword("FROM") {
		first, err := character()
		if err != nil {
			return nil, err
		}
		if o.Specification == nil && !p.atKeyword("FROM") {
			o.Source = first
			return o, nil
		}
		o.Character = first
	}
	if _, err := p.expectKeyword("FROM"); err != nil {
		return nil, err
	}
	o.From = true
	if o.Source, err = source(); err != nil {
		return nil, err
	}
	return o, nil
}

// parseTrimSource parses a <trim source>.
func (p *parser) parseTrimSource() (ast.ValueExpression, error) {
	return p.parseCharacterStringValueExpression()
}

// parseTrimSpecification parses a <trim specification>.
func (p *parser) parseTrimSpecification() (*ast.TrimSpecification, error) {
	t, err := p.stringFunctionKeyword(trimSpecifications, "trim specification")
	if err != nil {
		return nil, err
	}
	return &ast.TrimSpecification{Pos: t.pos, Specification: asciiUpper(t.text)}, nil
}

// parseTrimCharacterString parses a <trim character string>.
func (p *parser) parseTrimCharacterString() (ast.ValueExpression, error) {
	return p.parseCharacterStringValueExpression()
}

// parseNormalizeFunction parses a <normalize function>.
func (p *parser) parseNormalizeFunction() (*ast.NormalizeFunction, error) {
	t, err := p.expectKeyword("NORMALIZE")
	if err != nil {
		return nil, err
	}
	f := &ast.NormalizeFunction{Pos: t.pos}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	if f.Operand, err = p.parseCharacterStringValueExpression(); err != nil {
		return nil, err
	}
	if p.acceptSymbol(",") {
		if f.NormalForm, err = p.parseNormalForm(); err != nil {
			return nil, err
		}
	}
	return f, p.closeBracket(")")
}

// parseNormalForm parses a <normal form>. Area PRED calls it.
func (p *parser) parseNormalForm() (*ast.NormalForm, error) {
	t, err := p.stringFunctionKeyword(normalFormKeywords, "normal form")
	if err != nil {
		return nil, err
	}
	return &ast.NormalForm{Pos: t.pos, Form: asciiUpper(t.text)}, nil
}

// parseStringLength parses a <string length>.
func (p *parser) parseStringLength() (ast.ValueExpression, error) {
	return p.expression(setNumericValueExpression)
}

// parseByteStringFunction parses a <byte string function>. Its forms are the
// <character string function>'s LEFT, RIGHT and TRIM, and the engine reads
// them as that.
func (p *parser) parseByteStringFunction() (ast.CharacterStringFunction, error) {
	switch {
	case p.atStringCall(substringFunctions):
		return widen[ast.CharacterStringFunction](p.parseByteStringSubstringFunction())
	case p.atStringCall([]string{"TRIM"}):
		return widen[ast.CharacterStringFunction](p.parseByteStringTrimFunction())
	}
	return nil, p.unexpected(production("byte string function"))
}

// parseByteStringTrimSource parses a <byte string trim source>.
func (p *parser) parseByteStringTrimSource() (ast.ValueExpression, error) {
	return p.parseByteStringValueExpression()
}

// parseTrimByteString parses a <trim byte string>.
func (p *parser) parseTrimByteString() (ast.ValueExpression, error) {
	return p.parseByteStringValueExpression()
}
