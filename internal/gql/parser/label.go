package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area LABEL, bead gqlc-ie2fj.2.6: label set phrases and property types, the
// parts of a node or edge type's filler (ISO 18.4). The value type of a
// property type is area VPRE's, and its <typed> area STMT's.

// parseIsOrColon parses an <is or colon>. Areas DML and PAT call it.
func (p *parser) parseIsOrColon() (*ast.IsOrColon, error) {
	pos := p.pos()
	switch {
	case p.acceptKeyword("IS"):
		return &ast.IsOrColon{Pos: pos, Keyword: true}, nil
	case p.acceptSymbol(":"):
		return &ast.IsOrColon{Pos: pos}, nil
	}
	return nil, p.unexpected("IS", quoteSymbol(":"))
}

// parseLabelSetPhrase parses a <label set phrase>. Areas EDGE and NODE call it.
func (p *parser) parseLabelSetPhrase() (ast.LabelSetPhrase, error) {
	pos := p.pos()
	switch {
	case p.acceptKeyword("LABEL"):
		name, err := p.parseLabelName()
		if err != nil {
			return nil, err
		}
		return &ast.LabelSetPhraseLabel{Pos: pos, Name: name}, nil
	case p.acceptKeyword("LABELS"):
		labels, err := p.parseLabelSetSpecification()
		if err != nil {
			return nil, err
		}
		return &ast.LabelSetPhraseLabels{Pos: pos, Labels: labels}, nil
	case p.atKeyword("IS") || p.atSymbol(":"):
		ioc, err := p.parseIsOrColon()
		if err != nil {
			return nil, err
		}
		labels, err := p.parseLabelSetSpecification()
		if err != nil {
			return nil, err
		}
		return &ast.LabelSetPhraseIsOrColon{Pos: pos, IsOrColon: ioc, Labels: labels}, nil
	}
	return nil, p.unexpected("LABEL", "LABELS", "IS", quoteSymbol(":"))
}

// parseLabelSetSpecification parses a <label set specification>. Area DML calls
// it.
func (p *parser) parseLabelSetSpecification() (*ast.LabelSetSpecification, error) {
	pos := p.pos()
	var names []*ast.Identifier
	for {
		name, err := p.parseLabelName()
		if err != nil {
			return nil, err
		}
		names = append(names, name)
		if !p.acceptSymbol("&") {
			return &ast.LabelSetSpecification{Pos: pos, Names: names}, nil
		}
	}
}

// parsePropertyTypesSpecification parses a <property types specification>.
// Areas EDGE and NODE call it.
func (p *parser) parsePropertyTypesSpecification() (*ast.PropertyTypesSpecification, error) {
	pos := p.pos()
	if err := p.openBracket("{"); err != nil {
		return nil, err
	}
	spec := &ast.PropertyTypesSpecification{Pos: pos}
	if !p.atSymbol("}") {
		if !p.atIdentifier() {
			return nil, p.unexpected(production("property type"), quoteSymbol("}"))
		}
		list, err := p.parsePropertyTypeList()
		if err != nil {
			return nil, err
		}
		if !p.atSymbol("}") {
			return nil, p.unexpected(quoteSymbol(","), quoteSymbol("}"))
		}
		spec.List = list
	}
	if err := p.closeBracket("}"); err != nil {
		return nil, err
	}
	return spec, nil
}

// parsePropertyTypeList parses a <property type list>.
func (p *parser) parsePropertyTypeList() (*ast.PropertyTypeList, error) {
	pos := p.pos()
	var types []*ast.PropertyType
	for {
		pt, err := p.parsePropertyType()
		if err != nil {
			return nil, err
		}
		types = append(types, pt)
		if !p.acceptSymbol(",") {
			return &ast.PropertyTypeList{Pos: pos, Types: types}, nil
		}
	}
}

// parsePropertyType parses a <property type>. Whether a <typed> follows the
// name is decided on its first token, :: or TYPED, which no <value type> can
// begin with.
func (p *parser) parsePropertyType() (*ast.PropertyType, error) {
	pos := p.pos()
	name, err := p.parsePropertyName()
	if err != nil {
		return nil, err
	}
	pt := &ast.PropertyType{Pos: pos, Name: name}
	if p.atSymbol("::") || p.atKeyword("TYPED") {
		if pt.Typed, err = p.parseTyped(); err != nil {
			return nil, err
		}
	}
	if pt.Type, err = p.parsePropertyValueType(); err != nil {
		return nil, err
	}
	return pt, nil
}

// parsePropertyValueType parses a <property value type>, which is only a
// <value type>.
func (p *parser) parsePropertyValueType() (ast.ValueType, error) {
	return p.parseValueType()
}
