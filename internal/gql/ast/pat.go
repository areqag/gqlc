package ast

import "strconv"

// Area PAT, bead gqlc-ie2fj.6.7: graph patterns, path patterns, and element,
// node and edge patterns (ISO/IEC 39075 16.4 to 16.7).
//
// A production that is a choice between alternatives is a sealed interface;
// the marker methods below the types make each alternative's node satisfy it
// (doc.go).
//
// Three of ISO's levels are collapsed, each into one node that covers several
// productions, the way Identifier covers the name wrappers:
//
//   - PathTerm is a <path term>, and also a <path concatenation>: its factors,
//     one or more, are concatenated in order. ISO's <path concatenation> is
//     left-recursive; the node holds its factors flat.
//   - PathFactor is a <path factor>, and also a <quantified path primary> or a
//     <questioned path primary>, as its Quantifier or Questioned says.
//   - FullEdgePattern is a <full edge pattern> and each of its seven
//     direction productions, and AbbreviatedEdgePattern each of the seven
//     abbreviated ones: Direction names the production.
//
// PathPrimary, the choice the foundation declared here, keeps its method set:
// area LBLQ's <simplified path pattern expression> embeds it, so a path primary
// of either area is a PathPrimary and nothing more is asked of LBLQ's nodes.

// GraphPattern is a <graph pattern>. Areas PRED and QRES name it.
type GraphPattern struct {
	Pos
	MatchMode MatchMode
	Paths     *PathPatternList
	Keep      *KeepClause
	Where     *GraphPatternWhereClause
}

// MatchMode is a <match mode>, a choice: each alternative's node implements
// it.
type MatchMode interface {
	Node
	isMatchMode()
}

// RepeatableElementsMatchMode is a <repeatable elements match mode>:
// REPEATABLE and an <element bindings or elements>.
type RepeatableElementsMatchMode struct {
	Pos
	Elements *ElementBindingsOrElements
}

// DifferentEdgesMatchMode is a <different edges match mode>: DIFFERENT and an
// <edge bindings or edges>.
type DifferentEdgesMatchMode struct {
	Pos
	Edges *EdgeBindingsOrEdges
}

// ElementBindingsOrElements is an <element bindings or elements>: ELEMENT,
// ELEMENT BINDINGS when Bindings is set, or ELEMENTS when Elements is set.
type ElementBindingsOrElements struct {
	Pos
	Bindings bool
	Elements bool
}

// EdgeBindingsOrEdges is an <edge bindings or edges>: an <edge synonym>
// (Synonym), followed by BINDINGS when Bindings is set; or an <edges synonym>,
// whose keyword, EDGES or RELATIONSHIPS, is EdgesSynonym in upper case.
type EdgeBindingsOrEdges struct {
	Pos
	Synonym      *EdgeSynonym
	Bindings     bool
	EdgesSynonym string
}

// PathPatternList is a <path pattern list>: one or more path patterns,
// separated by commas.
type PathPatternList struct {
	Pos
	Patterns []*PathPattern
}

// PathPattern is a <path pattern>.
type PathPattern struct {
	Pos
	Variable   *PathVariableDeclaration
	Prefix     PathPatternPrefix
	Expression PathPatternExpression
}

// PathVariableDeclaration is a <path variable declaration>: a path variable
// and =.
type PathVariableDeclaration struct {
	Pos
	Variable *Identifier
}

// KeepClause is a <keep clause>: KEEP and a path pattern prefix.
type KeepClause struct {
	Pos
	Prefix PathPatternPrefix
}

// GraphPatternWhereClause is a <graph pattern where clause>: WHERE and a search
// condition.
type GraphPatternWhereClause struct {
	Pos
	Condition ValueExpression
}

// PathPatternPrefix is a <path pattern prefix>, a choice: each alternative's
// node implements it.
type PathPatternPrefix interface {
	Node
	isPathPatternPrefix()
}

// PathModePrefix is a <path mode prefix>: a path mode, then PATH or PATHS.
type PathModePrefix struct {
	Pos
	Mode        *PathMode
	PathOrPaths *PathOrPaths
}

// PathModeKeyword is the keyword of a <path mode>.
type PathModeKeyword int

// The four alternatives of <path mode>.
const (
	PathModeWalk PathModeKeyword = iota + 1
	PathModeTrail
	PathModeSimple
	PathModeAcyclic
)

// String spells the keyword.
func (k PathModeKeyword) String() string {
	switch k {
	case PathModeWalk:
		return "WALK"
	case PathModeTrail:
		return "TRAIL"
	case PathModeSimple:
		return "SIMPLE"
	case PathModeAcyclic:
		return "ACYCLIC"
	}
	return "PathModeKeyword(" + strconv.Itoa(int(k)) + ")"
}

// PathMode is a <path mode>: WALK, TRAIL, SIMPLE or ACYCLIC.
type PathMode struct {
	Pos
	Mode PathModeKeyword
}

// PathOrPaths is a <path or paths>: PATH, or PATHS when Paths is set.
type PathOrPaths struct {
	Pos
	Paths bool
}

// PathSearchPrefix is a <path search prefix>, a choice: each alternative's node
// implements it. Every path search prefix is a path pattern prefix.
type PathSearchPrefix interface {
	PathPatternPrefix
	isPathSearchPrefix()
}

// AllPathSearch is an <all path search>: ALL, then optionally a path mode and
// PATH or PATHS.
type AllPathSearch struct {
	Pos
	Mode        *PathMode
	PathOrPaths *PathOrPaths
}

// AnyPathSearch is an <any path search>: ANY, then optionally a number of
// paths, a path mode and PATH or PATHS.
type AnyPathSearch struct {
	Pos
	NumberOfPaths *NumberOfPaths
	Mode          *PathMode
	PathOrPaths   *PathOrPaths
}

// NumberOfPaths is a <number of paths>.
type NumberOfPaths struct {
	Pos
	Value NonNegativeIntegerSpecification
}

// ShortestPathSearch is a <shortest path search>, a choice: each alternative's
// node implements it. Every shortest path search is a path search prefix.
type ShortestPathSearch interface {
	PathSearchPrefix
	isShortestPathSearch()
}

// AllShortestPathSearch is an <all shortest path search>: ALL SHORTEST, then
// optionally a path mode and PATH or PATHS.
type AllShortestPathSearch struct {
	Pos
	Mode        *PathMode
	PathOrPaths *PathOrPaths
}

// AnyShortestPathSearch is an <any shortest path search>: ANY SHORTEST, then
// optionally a path mode and PATH or PATHS.
type AnyShortestPathSearch struct {
	Pos
	Mode        *PathMode
	PathOrPaths *PathOrPaths
}

// CountedShortestPathSearch is a <counted shortest path search>: SHORTEST and
// a number of paths, then optionally a path mode and PATH or PATHS.
type CountedShortestPathSearch struct {
	Pos
	NumberOfPaths *NumberOfPaths
	Mode          *PathMode
	PathOrPaths   *PathOrPaths
}

// CountedShortestGroupSearch is a <counted shortest group search>: SHORTEST,
// then optionally a number of groups, a path mode and PATH or PATHS, and GROUP,
// or GROUPS when Groups is set.
type CountedShortestGroupSearch struct {
	Pos
	NumberOfGroups *NumberOfGroups
	Mode           *PathMode
	PathOrPaths    *PathOrPaths
	Groups         bool
}

// NumberOfGroups is a <number of groups>.
type NumberOfGroups struct {
	Pos
	Value NonNegativeIntegerSpecification
}

// PathPatternExpression is a <path pattern expression>, a choice: each
// alternative's node implements it. A lone <path term> is a *PathTerm.
type PathPatternExpression interface {
	Node
	isPathPatternExpression()
}

// PathMultisetAlternation is a <path multiset alternation>: two or more path
// terms separated by |+|.
type PathMultisetAlternation struct {
	Pos
	Terms []*PathTerm
}

// PathPatternUnion is a <path pattern union>: two or more path terms separated
// by |.
type PathPatternUnion struct {
	Pos
	Terms []*PathTerm
}

// PathTerm is a <path term>: one path factor, or, with more than one, a <path
// concatenation> of them in source order.
type PathTerm struct {
	Pos
	Factors []*PathFactor
}

// PathFactor is a <path factor>: a path primary alone; a <quantified path
// primary> when Quantifier is set; or a <questioned path primary> when
// Questioned is, the primary followed by ?. The parser never sets both.
type PathFactor struct {
	Pos
	Primary    PathPrimary
	Quantifier GraphPatternQuantifier
	Questioned bool
}

// PathPrimary is a <path primary>, a choice: each alternative's node implements
// it. Its alternatives include nodes of area LBLQ.
type PathPrimary interface {
	Node
	isPathPrimary()
}

// ElementPattern is an <element pattern>, a choice: each alternative's node
// implements it. Every element pattern is a path primary.
type ElementPattern interface {
	PathPrimary
	isElementPattern()
}

// NodePattern is a <node pattern>: an element pattern filler in parentheses.
type NodePattern struct {
	Pos
	Filler *ElementPatternFiller
}

// ElementPatternFiller is an <element pattern filler>, every part of which is
// optional. Its position is that of its first token, which for an empty filler
// is the closing bracket after it.
type ElementPatternFiller struct {
	Pos
	Variable  *ElementVariableDeclaration
	Label     *IsLabelExpression
	Predicate ElementPatternPredicate
}

// ElementVariableDeclaration is an <element variable declaration>: an element
// variable, after TEMP when Temp is set. Area DML names it.
type ElementVariableDeclaration struct {
	Pos
	Temp     bool
	Variable *Identifier
}

// IsLabelExpression is an <is label expression>: IS or a colon, then a label
// expression.
type IsLabelExpression struct {
	Pos
	IsOrColon *IsOrColon
	Label     LabelExpression
}

// ElementPatternPredicate is an <element pattern predicate>, a choice: each
// alternative's node implements it.
type ElementPatternPredicate interface {
	Node
	isElementPatternPredicate()
}

// ElementPatternWhereClause is an <element pattern where clause>: WHERE and a
// search condition.
type ElementPatternWhereClause struct {
	Pos
	Condition ValueExpression
}

// ElementPropertySpecification is an <element property specification>: a
// property key value pair list in braces. Area DML names it.
type ElementPropertySpecification struct {
	Pos
	Pairs *PropertyKeyValuePairList
}

// PropertyKeyValuePairList is a <property key value pair list>: one or more
// pairs, separated by commas. Area DML names it.
type PropertyKeyValuePairList struct {
	Pos
	Pairs []*PropertyKeyValuePair
}

// PropertyKeyValuePair is a <property key value pair>: a property name, a
// colon and a value expression.
type PropertyKeyValuePair struct {
	Pos
	Name  *Identifier
	Value ValueExpression
}

// EdgePattern is an <edge pattern>, a choice: each alternative's node
// implements it. Every edge pattern is an element pattern.
type EdgePattern interface {
	ElementPattern
	isEdgePattern()
}

// EdgeDirection is the direction of an edge pattern, one per alternative of
// <full edge pattern> and of <abbreviated edge pattern>; the two lists pair up.
type EdgeDirection int

// The seven directions, in the order of ISO's <full edge pattern>. The
// abbreviated edge each pairs with is in its comment.
const (
	// EdgePointingLeft is <full edge pointing left>, <-[ ]-, and the <left arrow>
	// <-.
	EdgePointingLeft EdgeDirection = iota + 1
	// EdgeUndirected is <full edge undirected>, ~[ ]~, and the <tilde> ~.
	EdgeUndirected
	// EdgePointingRight is <full edge pointing right>, -[ ]->, and the <right
	// arrow> ->.
	EdgePointingRight
	// EdgeLeftOrUndirected is <full edge left or undirected>, <~[ ]~, and the
	// <left arrow tilde> <~.
	EdgeLeftOrUndirected
	// EdgeUndirectedOrRight is <full edge undirected or right>, ~[ ]~>, and the
	// <tilde right arrow> ~>.
	EdgeUndirectedOrRight
	// EdgeLeftOrRight is <full edge left or right>, <-[ ]->, and the <left minus
	// right> <->.
	EdgeLeftOrRight
	// EdgeAnyDirection is <full edge any direction>, -[ ]-, and the <minus sign>
	// -.
	EdgeAnyDirection
)

// String names the direction after its full edge production.
func (d EdgeDirection) String() string {
	switch d {
	case EdgePointingLeft:
		return "pointing left"
	case EdgeUndirected:
		return "undirected"
	case EdgePointingRight:
		return "pointing right"
	case EdgeLeftOrUndirected:
		return "left or undirected"
	case EdgeUndirectedOrRight:
		return "undirected or right"
	case EdgeLeftOrRight:
		return "left or right"
	case EdgeAnyDirection:
		return "any direction"
	}
	return "EdgeDirection(" + strconv.Itoa(int(d)) + ")"
}

// FullEdgePattern is a <full edge pattern>, an element pattern filler between
// the two delimiters of one of its seven directions.
type FullEdgePattern struct {
	Pos
	Direction EdgeDirection
	Filler    *ElementPatternFiller
}

// AbbreviatedEdgePattern is an <abbreviated edge pattern>, a single token
// naming one of the seven directions.
type AbbreviatedEdgePattern struct {
	Pos
	Direction EdgeDirection
}

// ParenthesizedPathPatternExpression is a <parenthesized path pattern
// expression>.
type ParenthesizedPathPatternExpression struct {
	Pos
	Subpath    *SubpathVariableDeclaration
	Mode       *PathModePrefix
	Expression PathPatternExpression
	Where      *ParenthesizedPathPatternWhereClause
}

// SubpathVariableDeclaration is a <subpath variable declaration>: a subpath
// variable and =.
type SubpathVariableDeclaration struct {
	Pos
	Variable *Identifier
}

// ParenthesizedPathPatternWhereClause is a <parenthesized path pattern where
// clause>: WHERE and a search condition.
type ParenthesizedPathPatternWhereClause struct {
	Pos
	Condition ValueExpression
}

func (*RepeatableElementsMatchMode) isMatchMode() {}
func (*DifferentEdgesMatchMode) isMatchMode()     {}

func (*PathModePrefix) isPathPatternPrefix()             {}
func (*AllPathSearch) isPathPatternPrefix()              {}
func (*AnyPathSearch) isPathPatternPrefix()              {}
func (*AllShortestPathSearch) isPathPatternPrefix()      {}
func (*AnyShortestPathSearch) isPathPatternPrefix()      {}
func (*CountedShortestPathSearch) isPathPatternPrefix()  {}
func (*CountedShortestGroupSearch) isPathPatternPrefix() {}

func (*AllPathSearch) isPathSearchPrefix()              {}
func (*AnyPathSearch) isPathSearchPrefix()              {}
func (*AllShortestPathSearch) isPathSearchPrefix()      {}
func (*AnyShortestPathSearch) isPathSearchPrefix()      {}
func (*CountedShortestPathSearch) isPathSearchPrefix()  {}
func (*CountedShortestGroupSearch) isPathSearchPrefix() {}

func (*AllShortestPathSearch) isShortestPathSearch()      {}
func (*AnyShortestPathSearch) isShortestPathSearch()      {}
func (*CountedShortestPathSearch) isShortestPathSearch()  {}
func (*CountedShortestGroupSearch) isShortestPathSearch() {}

func (*PathMultisetAlternation) isPathPatternExpression() {}
func (*PathPatternUnion) isPathPatternExpression()        {}
func (*PathTerm) isPathPatternExpression()                {}

func (*NodePattern) isPathPrimary()                        {}
func (*FullEdgePattern) isPathPrimary()                    {}
func (*AbbreviatedEdgePattern) isPathPrimary()             {}
func (*ParenthesizedPathPatternExpression) isPathPrimary() {}

func (*NodePattern) isElementPattern()            {}
func (*FullEdgePattern) isElementPattern()        {}
func (*AbbreviatedEdgePattern) isElementPattern() {}

func (*FullEdgePattern) isEdgePattern()        {}
func (*AbbreviatedEdgePattern) isEdgePattern() {}

func (*ElementPatternWhereClause) isElementPatternPredicate()    {}
func (*ElementPropertySpecification) isElementPatternPredicate() {}
