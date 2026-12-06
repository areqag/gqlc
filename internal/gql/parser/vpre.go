package parser

import (
	"slices"
	"strings"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area VPRE, bead gqlc-ie2fj.2.7: <value type>, the predefined value types of
// ISO 18.9, and gqlc's UUID and VECTOR extensions (ADR 0052 decision 3).
//
// # <value type> and its left recursion
//
// Two of <value type>'s forms open with a <value type> of their own, and both
// belong to area VCON: the postfix <list value type>, as in INT LIST, and the
// <closed dynamic union type> written without ANY, as in INT | STRING.
// Recursive descent cannot follow that left recursion, so parseValueType reads
// a value type that does not open with one, then continues it with whichever
// suffix comes next, for as long as one does.
//
// The suffixes are area VCON's to write. It adds one by calling
// registerValueTypeSuffix from an init function in its own source file, as the
// expression areas add postfix forms to the expression engine, so neither area
// edits the other's file. Until a suffix is registered, the token that would
// open it is left to the caller, which reports it.
//
// # Choosing an alternative
//
// Every alternative of <value type> other than those two opens with a keyword
// or a bracket, and the first token or two say which, so parseValueType and
// parsePredefinedType choose by looking ahead and call the chosen alternative's
// parse function. The start sets of area VCON's alternatives are read off ISO's
// BNF here, because choosing between them is this area's production.

// valueTypeSuffix is a form that continues a <value type> already read.
type valueTypeSuffix struct {
	// production is the ISO production the suffix completes.
	production string
	// at reports whether the current token opens the suffix.
	at func(*parser) bool
	// parse reads the suffix, given the value type before it, and returns the
	// value type the two make.
	parse func(p *parser, left ast.ValueType) (ast.ValueType, error)
}

// valueTypeSuffixes are the registered suffixes, in registration order. The
// first whose at matches is taken.
var valueTypeSuffixes []valueTypeSuffix

// registerValueTypeSuffix adds a suffix to <value type>. Call it from an init
// function.
func registerValueTypeSuffix(s valueTypeSuffix) {
	valueTypeSuffixes = append(valueTypeSuffixes, s)
}

// parseValueType parses a <value type>. Areas LABEL, PRED, PROC, VCON and VEXP
// call it.
func (p *parser) parseValueType() (ast.ValueType, error) {
	var (
		vt  ast.ValueType
		err error
	)
	switch {
	case p.atPredefinedType():
		vt, err = widen[ast.ValueType](p.parsePredefinedType())
	case p.atConstructedValueType():
		vt, err = widen[ast.ValueType](p.parseConstructedValueType())
	case p.atDynamicUnionType():
		vt, err = widen[ast.ValueType](p.parseDynamicUnionType())
	default:
		return nil, p.unexpected(production("value type"))
	}
	if err != nil {
		return nil, err
	}
	return p.continueValueType(vt)
}

// continueValueType reads the registered suffixes that follow vt, each
// continuing what came before it, and returns the value type they make.
func (p *parser) continueValueType(vt ast.ValueType) (ast.ValueType, error) {
	for {
		s, ok := p.valueTypeSuffixAt()
		if !ok {
			return vt, nil
		}
		start := p.pos().Offset
		next, err := s.parse(p, vt)
		if err != nil {
			return nil, err
		}
		if p.pos().Offset == start {
			// A suffix that consumed nothing would match again forever.
			return next, nil
		}
		vt = next
	}
}

func (p *parser) valueTypeSuffixAt() (valueTypeSuffix, bool) {
	for _, s := range valueTypeSuffixes {
		if s.at(p) {
			return s, true
		}
	}
	return valueTypeSuffix{}, false
}

// atConstructedValueType reports whether the current token opens a
// <constructed value type>: a <path value type>, a <list value type> that
// opens with its <list value type name>, or a <record type>.
func (p *parser) atConstructedValueType() bool {
	return constructedStarts.at(p) || p.atSymbol("{") ||
		(p.atKeyword("ANY") && p.peekKeyword(1, "RECORD"))
}

var constructedStarts = vpreKeywordSet("PATH", "LIST", "ARRAY", "GROUP", "RECORD")

// atDynamicUnionType reports whether the current token opens a <dynamic union
// type> that does not open with a <value type>: ANY or PROPERTY. Called after
// atPredefinedType and atConstructedValueType have declined ANY GRAPH, ANY
// RECORD, PROPERTY GRAPH and the like.
func (p *parser) atDynamicUnionType() bool {
	return p.atKeyword("ANY") || p.atKeyword("PROPERTY")
}

// atReferenceValueType reports whether the current token opens a <reference
// value type>: a graph, binding table, node or edge reference value type. A
// node or edge type pattern opens with a left parenthesis.
func (p *parser) atReferenceValueType() bool {
	switch {
	case p.atSymbol("("), referenceStarts.at(p):
		return true
	case p.atKeyword("PROPERTY"):
		return p.peekKeyword(1, "GRAPH")
	case p.atKeyword("ANY"):
		return referenceStarts.has(p.peek(1)) ||
			(p.peekKeyword(1, "PROPERTY") && p.peekKeyword(2, "GRAPH"))
	}
	return false
}

var referenceStarts = vpreKeywordSet("GRAPH", "BINDING", "TABLE", "NODE", "VERTEX", "EDGE", "RELATIONSHIP", "DIRECTED", "UNDIRECTED")

// atPredefinedType reports whether the current token opens a <predefined
// type>, or one of gqlc's extension types, which are filed beside them.
func (p *parser) atPredefinedType() bool {
	return predefinedStarts.at(p) || p.atNumericType() || p.atTemporalType() ||
		p.atReferenceValueType()
}

var predefinedStarts = vpreKeywordSet(
	"BOOL", "BOOLEAN",
	"STRING", "CHAR", "VARCHAR",
	"BYTES", "BINARY", "VARBINARY",
	"NULL", "NOTHING",
	"UUID", "VECTOR",
)

// parsePredefinedType parses a <predefined type>, or one of gqlc's extension
// types, UUID and VECTOR, which have no ISO production and are filed here
// (ADR 0052 decision 3).
func (p *parser) parsePredefinedType() (ast.PredefinedType, error) {
	switch {
	case p.atKeyword("BOOL"), p.atKeyword("BOOLEAN"):
		return widen[ast.PredefinedType](p.parseBooleanType())
	case p.atKeyword("STRING"), p.atKeyword("CHAR"), p.atKeyword("VARCHAR"):
		return widen[ast.PredefinedType](p.parseCharacterStringType())
	case p.atKeyword("BYTES"), p.atKeyword("BINARY"), p.atKeyword("VARBINARY"):
		return widen[ast.PredefinedType](p.parseByteStringType())
	case p.atNumericType():
		return widen[ast.PredefinedType](p.parseNumericType())
	case p.atTemporalType():
		return widen[ast.PredefinedType](p.parseTemporalType())
	case p.atKeyword("NULL"), p.atKeyword("NOTHING"):
		return widen[ast.PredefinedType](p.parseImmaterialValueType())
	case p.atKeyword("UUID"):
		return widen[ast.PredefinedType](p.uuidType())
	case p.atKeyword("VECTOR"):
		return widen[ast.PredefinedType](p.vectorType())
	case p.atReferenceValueType():
		return widen[ast.PredefinedType](p.parseReferenceValueType())
	}
	return nil, p.unexpected(production("predefined type"))
}

// parseBooleanType parses a <boolean type>.
func (p *parser) parseBooleanType() (*ast.BooleanType, error) {
	if !p.atKeyword("BOOL") && !p.atKeyword("BOOLEAN") {
		return nil, p.unexpected("BOOL", "BOOLEAN")
	}
	t := p.next()
	n := &ast.BooleanType{Pos: t.pos, Name: asciiUpper(t.text)}
	var err error
	n.NotNull, err = p.optionalNotNull()
	if err != nil {
		return nil, err
	}
	return n, nil
}

// parseCharacterStringType parses a <character string type>.
func (p *parser) parseCharacterStringType() (*ast.CharacterStringType, error) {
	st, err := p.stringType("STRING", "CHAR", "VARCHAR")
	if err != nil {
		return nil, err
	}
	return &ast.CharacterStringType{
		Pos: st.pos, Name: st.name, MinLength: st.minLen, MaxLength: st.maxLen, FixedLength: st.fixLen, NotNull: st.notNull,
	}, nil
}

// parseByteStringType parses a <byte string type>.
func (p *parser) parseByteStringType() (*ast.ByteStringType, error) {
	st, err := p.stringType("BYTES", "BINARY", "VARBINARY")
	if err != nil {
		return nil, err
	}
	return &ast.ByteStringType{
		Pos: st.pos, Name: st.name, MinLength: st.minLen, MaxLength: st.maxLen, FixedLength: st.fixLen, NotNull: st.notNull,
	}, nil
}

// stringTypeParts are the parts of a character or byte string type, which
// have one shape.
type stringTypeParts struct {
	pos     ast.Pos
	name    string
	minLen  *ast.MinLength
	maxLen  *ast.MaxLength
	fixLen  *ast.FixedLength
	notNull *ast.NotNull
}

// stringType reads a character or byte string type. ranged is the keyword
// that takes [ <min length> <comma> ] <max length> (STRING, BYTES), fixed the
// one that takes a <fixed length> (CHAR, BINARY), and varying the one that
// takes a <max length> (VARCHAR, VARBINARY); each length is optional, in
// parentheses, and a <not null> may follow.
func (p *parser) stringType(ranged, fixed, varying string) (stringTypeParts, error) {
	var st stringTypeParts
	if !p.atKeyword(ranged) && !p.atKeyword(fixed) && !p.atKeyword(varying) {
		return st, p.unexpected(ranged, fixed, varying)
	}
	t := p.next()
	st.pos, st.name = t.pos, asciiUpper(t.text)
	if p.atSymbol("(") {
		if err := p.openBracket("("); err != nil {
			return st, err
		}
		var err error
		switch st.name {
		case ranged:
			st.minLen, st.maxLen, err = p.lengthRange()
		case fixed:
			st.fixLen, err = p.parseFixedLength()
		default:
			st.maxLen, err = p.parseMaxLength()
		}
		if err != nil {
			return st, err
		}
		if err := p.closeBracket(")"); err != nil {
			return st, err
		}
	}
	var err error
	st.notNull, err = p.optionalNotNull()
	return st, err
}

// lengthRange reads [ <min length> <comma> ] <max length>. The min length is
// one token, so the comma after it says whether it is there.
func (p *parser) lengthRange() (*ast.MinLength, *ast.MaxLength, error) {
	var minLen *ast.MinLength
	if isSymbol(p.peek(1), ",") {
		var err error
		if minLen, err = p.parseMinLength(); err != nil {
			return nil, nil, err
		}
		p.next() // the comma
	}
	maxLen, err := p.parseMaxLength()
	if err != nil {
		return nil, nil, err
	}
	return minLen, maxLen, nil
}

// parseMinLength parses a <min length>.
func (p *parser) parseMinLength() (*ast.MinLength, error) {
	v, err := p.parseUnsignedInteger()
	if err != nil {
		return nil, err
	}
	return &ast.MinLength{Pos: v.Pos, Value: v}, nil
}

// parseMaxLength parses a <max length>. Area VCON calls it.
func (p *parser) parseMaxLength() (*ast.MaxLength, error) {
	v, err := p.parseUnsignedInteger()
	if err != nil {
		return nil, err
	}
	return &ast.MaxLength{Pos: v.Pos, Value: v}, nil
}

// parseFixedLength parses a <fixed length>.
func (p *parser) parseFixedLength() (*ast.FixedLength, error) {
	v, err := p.parseUnsignedInteger()
	if err != nil {
		return nil, err
	}
	return &ast.FixedLength{Pos: v.Pos, Value: v}, nil
}

// The keywords that are the whole of a numeric type's name, before its
// optional <not null>; the names that take a precision (INT, UINT, INTEGER,
// DECIMAL, DEC, FLOAT) or open a longer name (SIGNED, UNSIGNED, SMALL, BIG,
// DOUBLE) are read by their parse functions.
var (
	signedNames   = vpreKeywordSet("INT8", "INT16", "INT32", "INT64", "INT128", "INT256", "SMALLINT", "BIGINT")
	unsignedNames = vpreKeywordSet("UINT8", "UINT16", "UINT32", "UINT64", "UINT128", "UINT256", "USMALLINT", "UBIGINT")
	verboseNames  = vpreKeywordSet("INTEGER8", "INTEGER16", "INTEGER32", "INTEGER64", "INTEGER128", "INTEGER256")
	approxNames   = vpreKeywordSet("FLOAT16", "FLOAT32", "FLOAT64", "FLOAT128", "FLOAT256", "REAL")
)

func (p *parser) atNumericType() bool {
	return p.atExactNumericType() || p.atApproximateNumericType()
}

func (p *parser) atExactNumericType() bool {
	return p.atBinaryExactNumericType() || p.atKeyword("DECIMAL") || p.atKeyword("DEC")
}

func (p *parser) atBinaryExactNumericType() bool {
	return p.atSignedBinaryExactNumericType() || p.atUnsignedBinaryExactNumericType()
}

func (p *parser) atSignedBinaryExactNumericType() bool {
	return signedNames.at(p) || p.atKeyword("INT") || p.atKeyword("SIGNED") ||
		p.atVerboseBinaryExactNumericType()
}

func (p *parser) atUnsignedBinaryExactNumericType() bool {
	return unsignedNames.at(p) || p.atKeyword("UINT") || p.atKeyword("UNSIGNED")
}

func (p *parser) atVerboseBinaryExactNumericType() bool {
	return verboseNames.at(p) || p.atKeyword("INTEGER") || p.atKeyword("SMALL") || p.atKeyword("BIG")
}

func (p *parser) atApproximateNumericType() bool {
	return approxNames.at(p) || p.atKeyword("FLOAT") || p.atKeyword("DOUBLE")
}

// parseNumericType parses a <numeric type>.
func (p *parser) parseNumericType() (ast.NumericType, error) {
	switch {
	case p.atExactNumericType():
		return widen[ast.NumericType](p.parseExactNumericType())
	case p.atApproximateNumericType():
		return widen[ast.NumericType](p.parseApproximateNumericType())
	}
	return nil, p.unexpected(production("numeric type"))
}

// parseExactNumericType parses an <exact numeric type>.
func (p *parser) parseExactNumericType() (ast.ExactNumericType, error) {
	switch {
	case p.atBinaryExactNumericType():
		return widen[ast.ExactNumericType](p.parseBinaryExactNumericType())
	case p.atKeyword("DECIMAL"), p.atKeyword("DEC"):
		return widen[ast.ExactNumericType](p.parseDecimalExactNumericType())
	}
	return nil, p.unexpected(production("exact numeric type"))
}

// parseBinaryExactNumericType parses a <binary exact numeric type>.
func (p *parser) parseBinaryExactNumericType() (ast.BinaryExactNumericType, error) {
	switch {
	case p.atSignedBinaryExactNumericType():
		return widen[ast.BinaryExactNumericType](p.parseSignedBinaryExactNumericType())
	case p.atUnsignedBinaryExactNumericType():
		return widen[ast.BinaryExactNumericType](p.parseUnsignedBinaryExactNumericType())
	}
	return nil, p.unexpected(production("binary exact numeric type"))
}

// parseSignedBinaryExactNumericType parses a <signed binary exact numeric
// type>.
func (p *parser) parseSignedBinaryExactNumericType() (*ast.SignedBinaryExactNumericType, error) {
	n := &ast.SignedBinaryExactNumericType{Pos: p.pos()}
	var err error
	switch {
	case signedNames.at(p):
		n.Name = asciiUpper(p.next().text)
	case p.atKeyword("INT"):
		n.Name = asciiUpper(p.next().text)
		if n.Precision, err = p.optionalPrecision(); err != nil {
			return nil, err
		}
	case p.atKeyword("SIGNED"), p.atVerboseBinaryExactNumericType():
		n.Signed = p.acceptKeyword("SIGNED")
		if n.Verbose, err = p.parseVerboseBinaryExactNumericType(); err != nil {
			return nil, err
		}
		return n, nil
	default:
		return nil, p.unexpected(production("signed binary exact numeric type"))
	}
	if n.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseUnsignedBinaryExactNumericType parses an <unsigned binary exact numeric
// type>.
func (p *parser) parseUnsignedBinaryExactNumericType() (*ast.UnsignedBinaryExactNumericType, error) {
	n := &ast.UnsignedBinaryExactNumericType{Pos: p.pos()}
	var err error
	switch {
	case unsignedNames.at(p):
		n.Name = asciiUpper(p.next().text)
	case p.atKeyword("UINT"):
		n.Name = asciiUpper(p.next().text)
		if n.Precision, err = p.optionalPrecision(); err != nil {
			return nil, err
		}
	case p.atKeyword("UNSIGNED"):
		p.next()
		if n.Verbose, err = p.parseVerboseBinaryExactNumericType(); err != nil {
			return nil, err
		}
		return n, nil
	default:
		return nil, p.unexpected(production("unsigned binary exact numeric type"))
	}
	if n.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseVerboseBinaryExactNumericType parses a <verbose binary exact numeric
// type>.
func (p *parser) parseVerboseBinaryExactNumericType() (*ast.VerboseBinaryExactNumericType, error) {
	n := &ast.VerboseBinaryExactNumericType{Pos: p.pos()}
	var err error
	switch {
	case verboseNames.at(p):
		n.Name = asciiUpper(p.next().text)
	case p.atKeyword("INTEGER"):
		n.Name = asciiUpper(p.next().text)
		if n.Precision, err = p.optionalPrecision(); err != nil {
			return nil, err
		}
	case p.atKeyword("SMALL"), p.atKeyword("BIG"):
		first := asciiUpper(p.next().text)
		if _, err = p.expectKeyword("INTEGER"); err != nil {
			return nil, err
		}
		n.Name = first + " INTEGER"
	default:
		return nil, p.unexpected(production("verbose binary exact numeric type"))
	}
	if n.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseDecimalExactNumericType parses a <decimal exact numeric type>. ISO
// admits its <not null> only after a parenthesised precision: DECIMAL NOT NULL
// is DECIMAL with NOT NULL left to the caller.
func (p *parser) parseDecimalExactNumericType() (*ast.DecimalExactNumericType, error) {
	if !p.atKeyword("DECIMAL") && !p.atKeyword("DEC") {
		return nil, p.unexpected("DECIMAL", "DEC")
	}
	t := p.next()
	n := &ast.DecimalExactNumericType{Pos: t.pos, Name: asciiUpper(t.text)}
	var err error
	if n.Precision, n.Scale, err = p.optionalPrecisionAndScale(); err != nil {
		return nil, err
	}
	if n.Precision == nil {
		return n, nil // no <not null> without a precision
	}
	if n.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return n, nil
}

// optionalPrecision reads [ <left paren> <precision> <right paren> ].
func (p *parser) optionalPrecision() (*ast.Precision, error) {
	if !p.atSymbol("(") {
		return nil, nil
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	prec, err := p.parsePrecision()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return prec, nil
}

// optionalPrecisionAndScale reads [ <left paren> <precision> [ <comma> <scale>
// ] <right paren> ], and returns a nil precision when there is none.
func (p *parser) optionalPrecisionAndScale() (*ast.Precision, *ast.Scale, error) {
	if !p.atSymbol("(") {
		return nil, nil, nil
	}
	if err := p.openBracket("("); err != nil {
		return nil, nil, err
	}
	prec, err := p.parsePrecision()
	if err != nil {
		return nil, nil, err
	}
	var scale *ast.Scale
	if p.acceptSymbol(",") {
		if scale, err = p.parseScale(); err != nil {
			return nil, nil, err
		}
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, nil, err
	}
	return prec, scale, nil
}

// parsePrecision parses a <precision>.
func (p *parser) parsePrecision() (*ast.Precision, error) {
	v, err := p.parseUnsignedDecimalInteger()
	if err != nil {
		return nil, err
	}
	return &ast.Precision{Pos: v.Pos, Value: v}, nil
}

// parseScale parses a <scale>.
func (p *parser) parseScale() (*ast.Scale, error) {
	v, err := p.parseUnsignedDecimalInteger()
	if err != nil {
		return nil, err
	}
	return &ast.Scale{Pos: v.Pos, Value: v}, nil
}

// parseApproximateNumericType parses an <approximate numeric type>.
func (p *parser) parseApproximateNumericType() (*ast.ApproximateNumericType, error) {
	n := &ast.ApproximateNumericType{Pos: p.pos()}
	var err error
	switch {
	case approxNames.at(p):
		n.Name = asciiUpper(p.next().text)
	case p.atKeyword("FLOAT"):
		n.Name = asciiUpper(p.next().text)
		if n.Precision, n.Scale, err = p.optionalPrecisionAndScale(); err != nil {
			return nil, err
		}
	case p.atKeyword("DOUBLE"):
		p.next()
		n.Name = "DOUBLE"
		if p.acceptKeyword("PRECISION") {
			n.Name = "DOUBLE PRECISION"
		}
	default:
		return nil, p.unexpected(production("approximate numeric type"))
	}
	if n.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return n, nil
}

func (p *parser) atTemporalType() bool {
	return p.atTemporalInstantType() || p.atKeyword("DURATION")
}

func (p *parser) atTemporalInstantType() bool {
	return temporalInstantStarts.at(p)
}

var temporalInstantStarts = vpreKeywordSet("ZONED", "LOCAL", "TIMESTAMP", "DATE", "TIME")

// parseTemporalType parses a <temporal type>.
func (p *parser) parseTemporalType() (ast.TemporalType, error) {
	switch {
	case p.atTemporalInstantType():
		return widen[ast.TemporalType](p.parseTemporalInstantType())
	case p.atKeyword("DURATION"):
		return widen[ast.TemporalType](p.parseTemporalDurationType())
	}
	return nil, p.unexpected(production("temporal type"))
}

// parseTemporalInstantType parses a <temporal instant type>. ZONED and LOCAL
// open two alternatives each, told apart by DATETIME or TIME after them;
// TIMESTAMP is a <datetime type> when WITH follows it; TIME needs WITH or
// WITHOUT, since ISO has no bare TIME.
func (p *parser) parseTemporalInstantType() (ast.TemporalInstantType, error) {
	switch {
	case p.atKeyword("ZONED"), p.atKeyword("LOCAL"):
		return p.zonedOrLocalType()
	case p.atKeyword("TIMESTAMP"):
		if p.peekKeyword(1, "WITH") {
			return widen[ast.TemporalInstantType](p.parseDatetimeType())
		}
		return widen[ast.TemporalInstantType](p.parseLocaldatetimeType())
	case p.atKeyword("DATE"):
		return widen[ast.TemporalInstantType](p.parseDateType())
	case p.atKeyword("TIME"):
		switch {
		case p.peekKeyword(1, "WITH"):
			return widen[ast.TemporalInstantType](p.parseTimeType())
		case p.peekKeyword(1, "WITHOUT"):
			return widen[ast.TemporalInstantType](p.parseLocaltimeType())
		}
		return nil, p.unexpectedAhead(1, "WITH", "WITHOUT")
	}
	return nil, p.unexpected(production("temporal instant type"))
}

// zonedOrLocalType reads the <temporal instant type> that ZONED or LOCAL opens.
func (p *parser) zonedOrLocalType() (ast.TemporalInstantType, error) {
	zoned := p.atKeyword("ZONED")
	switch {
	case p.peekKeyword(1, "DATETIME") && zoned:
		return widen[ast.TemporalInstantType](p.parseDatetimeType())
	case p.peekKeyword(1, "DATETIME"):
		return widen[ast.TemporalInstantType](p.parseLocaldatetimeType())
	case p.peekKeyword(1, "TIME") && zoned:
		return widen[ast.TemporalInstantType](p.parseTimeType())
	case p.peekKeyword(1, "TIME"):
		return widen[ast.TemporalInstantType](p.parseLocaltimeType())
	}
	return nil, p.unexpectedAhead(1, "DATETIME", "TIME")
}

// parseDatetimeType parses a <datetime type>.
func (p *parser) parseDatetimeType() (*ast.DatetimeType, error) {
	pos, name, notNull, err := p.namedType([]string{"ZONED", "DATETIME"}, []string{"TIMESTAMP", "WITH", "TIME", "ZONE"})
	if err != nil {
		return nil, err
	}
	return &ast.DatetimeType{Pos: pos, Name: name, NotNull: notNull}, nil
}

// parseLocaldatetimeType parses a <localdatetime type>.
func (p *parser) parseLocaldatetimeType() (*ast.LocaldatetimeType, error) {
	pos, name, notNull, err := p.namedType([]string{"LOCAL", "DATETIME"}, []string{"TIMESTAMP", "WITHOUT", "TIME", "ZONE"}, []string{"TIMESTAMP"})
	if err != nil {
		return nil, err
	}
	return &ast.LocaldatetimeType{Pos: pos, Name: name, NotNull: notNull}, nil
}

// parseDateType parses a <date type>.
func (p *parser) parseDateType() (*ast.DateType, error) {
	pos, _, notNull, err := p.namedType([]string{"DATE"})
	if err != nil {
		return nil, err
	}
	return &ast.DateType{Pos: pos, NotNull: notNull}, nil
}

// parseTimeType parses a <time type>.
func (p *parser) parseTimeType() (*ast.TimeType, error) {
	pos, name, notNull, err := p.namedType([]string{"ZONED", "TIME"}, []string{"TIME", "WITH", "TIME", "ZONE"})
	if err != nil {
		return nil, err
	}
	return &ast.TimeType{Pos: pos, Name: name, NotNull: notNull}, nil
}

// parseLocaltimeType parses a <localtime type>.
func (p *parser) parseLocaltimeType() (*ast.LocaltimeType, error) {
	pos, name, notNull, err := p.namedType([]string{"LOCAL", "TIME"}, []string{"TIME", "WITHOUT", "TIME", "ZONE"})
	if err != nil {
		return nil, err
	}
	return &ast.LocaltimeType{Pos: pos, Name: name, NotNull: notNull}, nil
}

// namedType reads a type that is one of the keyword runs alts, then its
// optional <not null>, as typeKeywords and optionalNotNull do.
func (p *parser) namedType(alts ...[]string) (ast.Pos, string, *ast.NotNull, error) {
	pos, name, err := p.typeKeywords(alts...)
	if err != nil {
		return ast.Pos{}, "", nil, err
	}
	notNull, err := p.optionalNotNull()
	if err != nil {
		return ast.Pos{}, "", nil, err
	}
	return pos, name, notNull, nil
}

// parseTemporalDurationType parses a <temporal duration type>.
func (p *parser) parseTemporalDurationType() (*ast.TemporalDurationType, error) {
	t, err := p.expectKeyword("DURATION")
	if err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	n := &ast.TemporalDurationType{Pos: t.pos}
	if n.Qualifier, err = p.parseTemporalDurationQualifier(); err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	if n.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseTemporalDurationQualifier parses a <temporal duration qualifier>. Area
// TEMP calls it.
func (p *parser) parseTemporalDurationQualifier() (*ast.TemporalDurationQualifier, error) {
	pos, name, err := p.typeKeywords([]string{"YEAR", "TO", "MONTH"}, []string{"DAY", "TO", "SECOND"})
	if err != nil {
		return nil, err
	}
	return &ast.TemporalDurationQualifier{Pos: pos, Name: name}, nil
}

// parseImmaterialValueType parses an <immaterial value type>. NULL is a <null
// type> unless NOT NULL follows it, which makes it an <empty type>.
func (p *parser) parseImmaterialValueType() (ast.ImmaterialValueType, error) {
	switch {
	case p.atKeyword("NOTHING"), p.atKeyword("NULL") && p.peekKeyword(1, "NOT") && p.peekKeyword(2, "NULL"):
		return widen[ast.ImmaterialValueType](p.parseEmptyType())
	case p.atKeyword("NULL"):
		return widen[ast.ImmaterialValueType](p.parseNullType())
	}
	return nil, p.unexpected("NULL", "NOTHING")
}

// parseNullType parses a <null type>.
func (p *parser) parseNullType() (*ast.NullType, error) {
	t, err := p.expectKeyword("NULL")
	if err != nil {
		return nil, err
	}
	return &ast.NullType{Pos: t.pos}, nil
}

// parseEmptyType parses an <empty type>.
func (p *parser) parseEmptyType() (*ast.EmptyType, error) {
	switch {
	case p.atKeyword("NOTHING"):
		t := p.next()
		return &ast.EmptyType{Pos: t.pos, Name: "NOTHING"}, nil
	case p.atKeyword("NULL"):
		t := p.next()
		nn, err := p.parseNotNull()
		if err != nil {
			return nil, err
		}
		return &ast.EmptyType{Pos: t.pos, Name: "NULL", NotNull: nn}, nil
	}
	return nil, p.unexpected("NULL", "NOTHING")
}

// parseNotNull parses a <not null>. Area VCON calls it.
func (p *parser) parseNotNull() (*ast.NotNull, error) {
	t, err := p.expectKeywords("NOT", "NULL")
	if err != nil {
		return nil, err
	}
	return &ast.NotNull{Pos: t.pos}, nil
}

// optionalNotNull reads the [ <not null> ] that ends most value types. NOT
// with no NULL after it is not one, and is left to the caller.
func (p *parser) optionalNotNull() (*ast.NotNull, error) {
	if !p.atKeyword("NOT") || !p.peekKeyword(1, "NULL") {
		return nil, nil
	}
	return p.parseNotNull()
}

// uuidType reads gqlc's UUID extension type: UUID [ <not null> ] (ADR 0047).
// It is not a parse function, because it has no ISO production.
func (p *parser) uuidType() (*ast.UUIDType, error) {
	t, err := p.expectKeyword("UUID")
	if err != nil {
		return nil, err
	}
	n := &ast.UUIDType{Pos: t.pos}
	if n.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return n, nil
}

// vectorType reads gqlc's VECTOR extension type: VECTOR <left angle bracket>
// <value type> <right angle bracket> <left paren> <unsigned integer> <right
// paren> [ <not null> ], the spelling of Cypher 25 (ADR 0051). It is not a
// parse function, because it has no ISO production.
func (p *parser) vectorType() (*ast.VectorType, error) {
	t, err := p.expectKeyword("VECTOR")
	if err != nil {
		return nil, err
	}
	n := &ast.VectorType{Pos: t.pos}
	if err := p.openBracket("<"); err != nil {
		return nil, err
	}
	if n.Element, err = p.parseValueType(); err != nil {
		return nil, err
	}
	if err := p.closeBracket(">"); err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	if n.Dimension, err = p.parseUnsignedInteger(); err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	if n.NotNull, err = p.optionalNotNull(); err != nil {
		return nil, err
	}
	return n, nil
}

// typeKeywords reads one of the keyword runs alts, as in TIMESTAMP WITH TIME
// ZONE, and returns the position of its first keyword and the name it spells,
// upper case and separated by spaces.
//
// The run read is the one that matches the most keywords ahead, and of two
// that match as many, a complete one, then the first: so TIMESTAMP NOT NULL is
// TIMESTAMP, while TIMESTAMP WITHOUT TIME fails where ZONE is missing rather
// than stopping after TIMESTAMP. When the longest is incomplete, the error is
// at its first missing keyword; when none matches even its first keyword, the
// error expects the first keyword of each.
func (p *parser) typeKeywords(alts ...[]string) (ast.Pos, string, error) {
	best, bestLen := -1, 0
	for i, kws := range alts {
		n := p.keywordsAhead(kws)
		if n == 0 {
			continue
		}
		if n > bestLen || (n == bestLen && n == len(kws) && len(alts[best]) != bestLen) {
			best, bestLen = i, n
		}
	}
	if best < 0 {
		return ast.Pos{}, "", p.unexpected(firstKeywords(alts)...)
	}
	t, err := p.expectKeywords(alts[best]...)
	if err != nil {
		return ast.Pos{}, "", err
	}
	return t.pos, strings.Join(alts[best], " "), nil
}

// firstKeywords returns the first keyword of each run in alts, once each.
func firstKeywords(alts [][]string) []string {
	var firsts []string
	for _, kws := range alts {
		if !slices.Contains(firsts, kws[0]) {
			firsts = append(firsts, kws[0])
		}
	}
	return firsts
}

// keywordsAhead returns how many of the keywords kws, in order, are the tokens
// from the current one on.
func (p *parser) keywordsAhead(kws []string) int {
	n := 0
	for n < len(kws) && p.peekKeyword(n, kws[n]) {
		n++
	}
	return n
}

// vpreKeywords is a set of keywords, written in upper case, that VPRE chooses
// among: the start sets above and the one-keyword type names.
type vpreKeywords map[string]bool

func vpreKeywordSet(kws ...string) vpreKeywords {
	s := make(vpreKeywords, len(kws))
	for _, kw := range kws {
		s[kw] = true
	}
	return s
}

// has reports whether t is one of the keywords in s.
func (s vpreKeywords) has(t token) bool { return t.kind == tokWord && s[asciiUpper(t.text)] }

// at reports whether p's current token is one of the keywords in s.
func (s vpreKeywords) at(p *parser) bool { return s.has(p.tok()) }
