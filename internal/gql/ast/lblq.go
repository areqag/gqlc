package ast

// Area LBLQ, bead gqlc-ie2fj.6.8: label expressions, the variable references
// of a graph pattern, graph pattern quantifiers, and the simplified path
// pattern expression family.
//
// Each level of a left-recursive production (<label disjunction>, <simplified
// concatenation> and the rest) is a binary node whose Left is the level itself
// and whose Right is the next tighter one, so the tree groups to the left, as
// the BNF does. A production that is only a wrapper around another, such as
// <lower bound> around <unsigned integer>, has the node of what it wraps, and
// a <label name> is an *Identifier: the marker methods at the end of this file
// make it an alternative wherever a label name is one.

// LabelExpression is a <label expression>, a choice: each alternative's node
// implements it. Areas PAT and PRED name it.
type LabelExpression interface {
	Node
	isLabelExpression()
}

// LabelTerm is a <label term>: a <label factor> or a <label conjunction>.
type LabelTerm interface {
	LabelExpression
	isLabelTerm()
}

// LabelFactor is a <label factor>: a <label primary> or a <label negation>.
type LabelFactor interface {
	LabelTerm
	isLabelFactor()
}

// LabelPrimary is a <label primary>: a <label name>, a <wildcard label> or a
// <parenthesized label expression>.
type LabelPrimary interface {
	LabelFactor
	isLabelPrimary()
}

// LabelDisjunction is a <label disjunction>: Left | Right.
type LabelDisjunction struct {
	Pos
	Left  LabelExpression
	Right LabelTerm
}

// LabelConjunction is a <label conjunction>: Left & Right.
type LabelConjunction struct {
	Pos
	Left  LabelTerm
	Right LabelFactor
}

// LabelNegation is a <label negation>: ! and a <label primary>.
type LabelNegation struct {
	Pos
	Primary LabelPrimary
}

// WildcardLabel is a <wildcard label>: %.
type WildcardLabel struct {
	Pos
}

// ParenthesizedLabelExpression is a <parenthesized label expression>.
type ParenthesizedLabelExpression struct {
	Pos
	Expression LabelExpression
}

// ElementVariableReference is an <element variable reference>. Areas AGGL,
// PRED, QRES and VEXP name it.
type ElementVariableReference struct {
	Pos
	Reference *BindingVariableReference
}

// PathVariableReference is a <path variable reference>. Area QRES names it.
type PathVariableReference struct {
	Pos
	Reference *BindingVariableReference
}

// GraphPatternQuantifier is a <graph pattern quantifier>, a choice: each
// alternative's node implements it. Area PAT names it.
type GraphPatternQuantifier interface {
	Node
	isGraphPatternQuantifier()
}

// QuantifierAsterisk is the <asterisk> alternative of a <graph pattern
// quantifier>: *, zero or more.
type QuantifierAsterisk struct {
	Pos
}

// QuantifierPlusSign is the <plus sign> alternative of a <graph pattern
// quantifier>: +, one or more.
type QuantifierPlusSign struct {
	Pos
}

// FixedQuantifier is a <fixed quantifier>: { Count }.
type FixedQuantifier struct {
	Pos
	Count *UnsignedInteger
}

// GeneralQuantifier is a <general quantifier>: { Lower , Upper }, where either
// bound may be absent.
type GeneralQuantifier struct {
	Pos
	Lower *UnsignedInteger
	Upper *UnsignedInteger
}

// SimplifiedPathPatternExpression is a <simplified path pattern expression>, a
// choice: each alternative's node implements it. Area PAT names it.
//
// Its seven alternatives are the seven <simplified defaulting ...> productions,
// each told apart by the delimiters around its contents, so each is a node of
// its own.
type SimplifiedPathPatternExpression interface {
	PathPrimary
	isSimplifiedPathPatternExpression()
}

// SimplifiedDefaultingLeft is a <simplified defaulting left>: <-/ ... /-.
type SimplifiedDefaultingLeft struct {
	Pos
	Contents SimplifiedContents
}

// SimplifiedDefaultingUndirected is a <simplified defaulting undirected>:
// ~/ ... /~.
type SimplifiedDefaultingUndirected struct {
	Pos
	Contents SimplifiedContents
}

// SimplifiedDefaultingRight is a <simplified defaulting right>: -/ ... /->.
type SimplifiedDefaultingRight struct {
	Pos
	Contents SimplifiedContents
}

// SimplifiedDefaultingLeftOrUndirected is a <simplified defaulting left or
// undirected>: <~/ ... /~.
type SimplifiedDefaultingLeftOrUndirected struct {
	Pos
	Contents SimplifiedContents
}

// SimplifiedDefaultingUndirectedOrRight is a <simplified defaulting undirected
// or right>: ~/ ... /~>.
type SimplifiedDefaultingUndirectedOrRight struct {
	Pos
	Contents SimplifiedContents
}

// SimplifiedDefaultingLeftOrRight is a <simplified defaulting left or right>:
// <-/ ... /->.
type SimplifiedDefaultingLeftOrRight struct {
	Pos
	Contents SimplifiedContents
}

// SimplifiedDefaultingAnyDirection is a <simplified defaulting any direction>:
// -/ ... /-.
type SimplifiedDefaultingAnyDirection struct {
	Pos
	Contents SimplifiedContents
}

// SimplifiedContents is a <simplified contents>: a <simplified term>, a
// <simplified path union> or a <simplified multiset alternation>.
type SimplifiedContents interface {
	Node
	isSimplifiedContents()
}

// SimplifiedPathUnion is a <simplified path union>: two or more terms
// separated by |.
type SimplifiedPathUnion struct {
	Pos
	Terms []SimplifiedTerm
}

// SimplifiedMultisetAlternation is a <simplified multiset alternation>: two or
// more terms separated by |+|.
type SimplifiedMultisetAlternation struct {
	Pos
	Terms []SimplifiedTerm
}

// SimplifiedTerm is a <simplified term>: a <simplified factor low> or a
// <simplified concatenation>.
type SimplifiedTerm interface {
	SimplifiedContents
	isSimplifiedTerm()
}

// SimplifiedConcatenation is a <simplified concatenation>: Left then Right,
// with nothing between them.
type SimplifiedConcatenation struct {
	Pos
	Left  SimplifiedTerm
	Right SimplifiedFactorLow
}

// SimplifiedFactorLow is a <simplified factor low>: a <simplified factor high>
// or a <simplified conjunction>.
type SimplifiedFactorLow interface {
	SimplifiedTerm
	isSimplifiedFactorLow()
}

// SimplifiedConjunction is a <simplified conjunction>: Left & Right.
type SimplifiedConjunction struct {
	Pos
	Left  SimplifiedFactorLow
	Right SimplifiedFactorHigh
}

// SimplifiedFactorHigh is a <simplified factor high>: a <simplified tertiary>,
// a <simplified quantified> or a <simplified questioned>.
type SimplifiedFactorHigh interface {
	SimplifiedFactorLow
	isSimplifiedFactorHigh()
}

// SimplifiedQuantified is a <simplified quantified>: a <simplified tertiary>
// and a <graph pattern quantifier>.
type SimplifiedQuantified struct {
	Pos
	Tertiary   SimplifiedTertiary
	Quantifier GraphPatternQuantifier
}

// SimplifiedQuestioned is a <simplified questioned>: a <simplified tertiary>
// and ?.
type SimplifiedQuestioned struct {
	Pos
	Tertiary SimplifiedTertiary
}

// SimplifiedTertiary is a <simplified tertiary>: a <simplified direction
// override> or a <simplified secondary>.
type SimplifiedTertiary interface {
	SimplifiedFactorHigh
	isSimplifiedTertiary()
}

// SimplifiedDirectionOverride is a <simplified direction override>, a choice
// between the seven <simplified override ...> productions, each told apart by
// the symbols around its <simplified secondary>.
type SimplifiedDirectionOverride interface {
	SimplifiedTertiary
	isSimplifiedDirectionOverride()
}

// SimplifiedOverrideLeft is a <simplified override left>: < and a secondary.
type SimplifiedOverrideLeft struct {
	Pos
	Secondary SimplifiedSecondary
}

// SimplifiedOverrideUndirected is a <simplified override undirected>: ~ and a
// secondary.
type SimplifiedOverrideUndirected struct {
	Pos
	Secondary SimplifiedSecondary
}

// SimplifiedOverrideRight is a <simplified override right>: a secondary and >.
type SimplifiedOverrideRight struct {
	Pos
	Secondary SimplifiedSecondary
}

// SimplifiedOverrideLeftOrUndirected is a <simplified override left or
// undirected>: <~ and a secondary.
type SimplifiedOverrideLeftOrUndirected struct {
	Pos
	Secondary SimplifiedSecondary
}

// SimplifiedOverrideUndirectedOrRight is a <simplified override undirected or
// right>: ~, a secondary and >.
type SimplifiedOverrideUndirectedOrRight struct {
	Pos
	Secondary SimplifiedSecondary
}

// SimplifiedOverrideLeftOrRight is a <simplified override left or right>: <, a
// secondary and >.
type SimplifiedOverrideLeftOrRight struct {
	Pos
	Secondary SimplifiedSecondary
}

// SimplifiedOverrideAnyDirection is a <simplified override any direction>: -
// and a secondary.
type SimplifiedOverrideAnyDirection struct {
	Pos
	Secondary SimplifiedSecondary
}

// SimplifiedSecondary is a <simplified secondary>: a <simplified primary> or a
// <simplified negation>.
type SimplifiedSecondary interface {
	SimplifiedTertiary
	isSimplifiedSecondary()
}

// SimplifiedNegation is a <simplified negation>: ! and a <simplified primary>.
type SimplifiedNegation struct {
	Pos
	Primary SimplifiedPrimary
}

// SimplifiedPrimary is a <simplified primary>: a <label name>, or
// <simplified contents> in parentheses (SimplifiedParenthesizedContents).
type SimplifiedPrimary interface {
	SimplifiedSecondary
	isSimplifiedPrimary()
}

// SimplifiedParenthesizedContents is the second alternative of a <simplified
// primary>, which ISO does not name: ( <simplified contents> ).
type SimplifiedParenthesizedContents struct {
	Pos
	Contents SimplifiedContents
}

// Label expressions. A <label name> is an *Identifier.

func (*Identifier) isLabelExpression() {}
func (*Identifier) isLabelTerm()       {}
func (*Identifier) isLabelFactor()     {}
func (*Identifier) isLabelPrimary()    {}

func (*LabelDisjunction) isLabelExpression() {}

func (*LabelConjunction) isLabelExpression() {}
func (*LabelConjunction) isLabelTerm()       {}

func (*LabelNegation) isLabelExpression() {}
func (*LabelNegation) isLabelTerm()       {}
func (*LabelNegation) isLabelFactor()     {}

func (*WildcardLabel) isLabelExpression() {}
func (*WildcardLabel) isLabelTerm()       {}
func (*WildcardLabel) isLabelFactor()     {}
func (*WildcardLabel) isLabelPrimary()    {}

func (*ParenthesizedLabelExpression) isLabelExpression() {}
func (*ParenthesizedLabelExpression) isLabelTerm()       {}
func (*ParenthesizedLabelExpression) isLabelFactor()     {}
func (*ParenthesizedLabelExpression) isLabelPrimary()    {}

// Graph pattern quantifiers.

func (*QuantifierAsterisk) isGraphPatternQuantifier() {}
func (*QuantifierPlusSign) isGraphPatternQuantifier() {}
func (*FixedQuantifier) isGraphPatternQuantifier()    {}
func (*GeneralQuantifier) isGraphPatternQuantifier()  {}

// Simplified path pattern expressions. They are <path primary>s, area PAT's
// interface; the marker lives here, beside the types, because area PAT cannot
// name them before they exist.

func (*SimplifiedDefaultingLeft) isPathPrimary()                                  {}
func (*SimplifiedDefaultingLeft) isSimplifiedPathPatternExpression()              {}
func (*SimplifiedDefaultingUndirected) isPathPrimary()                            {}
func (*SimplifiedDefaultingUndirected) isSimplifiedPathPatternExpression()        {}
func (*SimplifiedDefaultingRight) isPathPrimary()                                 {}
func (*SimplifiedDefaultingRight) isSimplifiedPathPatternExpression()             {}
func (*SimplifiedDefaultingLeftOrUndirected) isPathPrimary()                      {}
func (*SimplifiedDefaultingLeftOrUndirected) isSimplifiedPathPatternExpression()  {}
func (*SimplifiedDefaultingUndirectedOrRight) isPathPrimary()                     {}
func (*SimplifiedDefaultingUndirectedOrRight) isSimplifiedPathPatternExpression() {}
func (*SimplifiedDefaultingLeftOrRight) isPathPrimary()                           {}
func (*SimplifiedDefaultingLeftOrRight) isSimplifiedPathPatternExpression()       {}
func (*SimplifiedDefaultingAnyDirection) isPathPrimary()                          {}
func (*SimplifiedDefaultingAnyDirection) isSimplifiedPathPatternExpression()      {}

// Simplified contents, from the loosest level to the tightest. A node is an
// alternative of its own level and of every looser one.

func (*SimplifiedPathUnion) isSimplifiedContents()           {}
func (*SimplifiedMultisetAlternation) isSimplifiedContents() {}

func (*SimplifiedConcatenation) isSimplifiedContents() {}
func (*SimplifiedConcatenation) isSimplifiedTerm()     {}

func (*SimplifiedConjunction) isSimplifiedContents()  {}
func (*SimplifiedConjunction) isSimplifiedTerm()      {}
func (*SimplifiedConjunction) isSimplifiedFactorLow() {}

func (*SimplifiedQuantified) isSimplifiedContents()   {}
func (*SimplifiedQuantified) isSimplifiedTerm()       {}
func (*SimplifiedQuantified) isSimplifiedFactorLow()  {}
func (*SimplifiedQuantified) isSimplifiedFactorHigh() {}
func (*SimplifiedQuestioned) isSimplifiedContents()   {}
func (*SimplifiedQuestioned) isSimplifiedTerm()       {}
func (*SimplifiedQuestioned) isSimplifiedFactorLow()  {}
func (*SimplifiedQuestioned) isSimplifiedFactorHigh() {}

func (*SimplifiedOverrideLeft) isSimplifiedContents()                       {}
func (*SimplifiedOverrideLeft) isSimplifiedTerm()                           {}
func (*SimplifiedOverrideLeft) isSimplifiedFactorLow()                      {}
func (*SimplifiedOverrideLeft) isSimplifiedFactorHigh()                     {}
func (*SimplifiedOverrideLeft) isSimplifiedTertiary()                       {}
func (*SimplifiedOverrideLeft) isSimplifiedDirectionOverride()              {}
func (*SimplifiedOverrideUndirected) isSimplifiedContents()                 {}
func (*SimplifiedOverrideUndirected) isSimplifiedTerm()                     {}
func (*SimplifiedOverrideUndirected) isSimplifiedFactorLow()                {}
func (*SimplifiedOverrideUndirected) isSimplifiedFactorHigh()               {}
func (*SimplifiedOverrideUndirected) isSimplifiedTertiary()                 {}
func (*SimplifiedOverrideUndirected) isSimplifiedDirectionOverride()        {}
func (*SimplifiedOverrideRight) isSimplifiedContents()                      {}
func (*SimplifiedOverrideRight) isSimplifiedTerm()                          {}
func (*SimplifiedOverrideRight) isSimplifiedFactorLow()                     {}
func (*SimplifiedOverrideRight) isSimplifiedFactorHigh()                    {}
func (*SimplifiedOverrideRight) isSimplifiedTertiary()                      {}
func (*SimplifiedOverrideRight) isSimplifiedDirectionOverride()             {}
func (*SimplifiedOverrideLeftOrUndirected) isSimplifiedContents()           {}
func (*SimplifiedOverrideLeftOrUndirected) isSimplifiedTerm()               {}
func (*SimplifiedOverrideLeftOrUndirected) isSimplifiedFactorLow()          {}
func (*SimplifiedOverrideLeftOrUndirected) isSimplifiedFactorHigh()         {}
func (*SimplifiedOverrideLeftOrUndirected) isSimplifiedTertiary()           {}
func (*SimplifiedOverrideLeftOrUndirected) isSimplifiedDirectionOverride()  {}
func (*SimplifiedOverrideUndirectedOrRight) isSimplifiedContents()          {}
func (*SimplifiedOverrideUndirectedOrRight) isSimplifiedTerm()              {}
func (*SimplifiedOverrideUndirectedOrRight) isSimplifiedFactorLow()         {}
func (*SimplifiedOverrideUndirectedOrRight) isSimplifiedFactorHigh()        {}
func (*SimplifiedOverrideUndirectedOrRight) isSimplifiedTertiary()          {}
func (*SimplifiedOverrideUndirectedOrRight) isSimplifiedDirectionOverride() {}
func (*SimplifiedOverrideLeftOrRight) isSimplifiedContents()                {}
func (*SimplifiedOverrideLeftOrRight) isSimplifiedTerm()                    {}
func (*SimplifiedOverrideLeftOrRight) isSimplifiedFactorLow()               {}
func (*SimplifiedOverrideLeftOrRight) isSimplifiedFactorHigh()              {}
func (*SimplifiedOverrideLeftOrRight) isSimplifiedTertiary()                {}
func (*SimplifiedOverrideLeftOrRight) isSimplifiedDirectionOverride()       {}
func (*SimplifiedOverrideAnyDirection) isSimplifiedContents()               {}
func (*SimplifiedOverrideAnyDirection) isSimplifiedTerm()                   {}
func (*SimplifiedOverrideAnyDirection) isSimplifiedFactorLow()              {}
func (*SimplifiedOverrideAnyDirection) isSimplifiedFactorHigh()             {}
func (*SimplifiedOverrideAnyDirection) isSimplifiedTertiary()               {}
func (*SimplifiedOverrideAnyDirection) isSimplifiedDirectionOverride()      {}

func (*SimplifiedNegation) isSimplifiedContents()   {}
func (*SimplifiedNegation) isSimplifiedTerm()       {}
func (*SimplifiedNegation) isSimplifiedFactorLow()  {}
func (*SimplifiedNegation) isSimplifiedFactorHigh() {}
func (*SimplifiedNegation) isSimplifiedTertiary()   {}
func (*SimplifiedNegation) isSimplifiedSecondary()  {}

func (*Identifier) isSimplifiedContents()   {}
func (*Identifier) isSimplifiedTerm()       {}
func (*Identifier) isSimplifiedFactorLow()  {}
func (*Identifier) isSimplifiedFactorHigh() {}
func (*Identifier) isSimplifiedTertiary()   {}
func (*Identifier) isSimplifiedSecondary()  {}
func (*Identifier) isSimplifiedPrimary()    {}

func (*SimplifiedParenthesizedContents) isSimplifiedContents()   {}
func (*SimplifiedParenthesizedContents) isSimplifiedTerm()       {}
func (*SimplifiedParenthesizedContents) isSimplifiedFactorLow()  {}
func (*SimplifiedParenthesizedContents) isSimplifiedFactorHigh() {}
func (*SimplifiedParenthesizedContents) isSimplifiedTertiary()   {}
func (*SimplifiedParenthesizedContents) isSimplifiedSecondary()  {}
func (*SimplifiedParenthesizedContents) isSimplifiedPrimary()    {}
