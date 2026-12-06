package ast

// Area LABEL, bead gqlc-ie2fj.2.6: label set phrases and property types, the
// parts of a node or edge type's filler (ISO 18.4).

// IsOrColon is an <is or colon>: the keyword IS when Keyword is set, otherwise
// the colon.
type IsOrColon struct {
	Pos
	Keyword bool
}

// LabelSetPhrase is a <label set phrase>, a choice between
// LabelSetPhraseLabel, LabelSetPhraseLabels and LabelSetPhraseIsOrColon.
// Areas EDGE and NODE name it.
type LabelSetPhrase interface {
	Node
	isLabelSetPhrase()
}

// LabelSetPhraseLabel is the alternative of <label set phrase> that is LABEL
// and one label name, as in LABEL City.
type LabelSetPhraseLabel struct {
	Pos
	Name *Identifier
}

// LabelSetPhraseLabels is the alternative of <label set phrase> that is LABELS
// and a label set specification, as in LABELS City & Place.
type LabelSetPhraseLabels struct {
	Pos
	Labels *LabelSetSpecification
}

// LabelSetPhraseIsOrColon is the alternative of <label set phrase> that is an
// <is or colon> and a label set specification, as in :City & Place or IS City.
type LabelSetPhraseIsOrColon struct {
	Pos
	IsOrColon *IsOrColon
	Labels    *LabelSetSpecification
}

func (*LabelSetPhraseLabel) isLabelSetPhrase()     {}
func (*LabelSetPhraseLabels) isLabelSetPhrase()    {}
func (*LabelSetPhraseIsOrColon) isLabelSetPhrase() {}

// LabelSetSpecification is a <label set specification>: one or more label
// names joined by ampersands, in source order. Repeated names are kept; whether
// they are an error is not the parser's question (ADR 0052 decision 1).
type LabelSetSpecification struct {
	Pos
	Names []*Identifier
}

// PropertyTypesSpecification is a <property types specification>: braces
// around an optional property type list. List is nil for {}.
type PropertyTypesSpecification struct {
	Pos
	List *PropertyTypeList
}

// PropertyTypeList is a <property type list>: one or more property types
// separated by commas, in source order.
type PropertyTypeList struct {
	Pos
	Types []*PropertyType
}

// PropertyType is a <property type>: a property name, an optional <typed> (::
// or TYPED), and its <property value type>. ISO's <property value type> is
// only a <value type>, so Type holds the value type itself.
type PropertyType struct {
	Pos
	Name  *Identifier
	Typed *Typed
	Type  ValueType
}
