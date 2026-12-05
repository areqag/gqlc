package gql

import (
	"errors"
	"fmt"
)

// Errors returned by Parse for GQL this parser rejects: constructs outside the
// supported subset, and schemas that violate the node/edge identity rules. They
// are sentinels so callers can branch with errors.Is.
//
// ErrEndpointFillerHasProperties is permanent gqlc behaviour, not a reading of
// ISO: whether the filler's properties declare or constrain is not in the free
// BNF, and discarding them is wrong under both readings. See ADR 0049.
var (
	ErrImpliedLabelIsKeyLabel      = errors.New("implied label is also a declared element type's key label: whether it inherits that type's properties is not settled by the standard")
	ErrUndirectedEdge              = errors.New("undirected edges are a distinct element kind, which gqlc does not model")
	ErrUnknownEndpoint             = errors.New("edge endpoint references an undeclared node type")
	ErrEndpointNotAlias            = errors.New("edge endpoint names a node type instead of a local alias bound to one")
	ErrEndpointFillerHasProperties = errors.New("edge endpoint filler carries properties: an inline endpoint may only name a node type by its label set")
	ErrEndpointFillerImpliesLabels = errors.New("edge endpoint filler implies labels: an inline endpoint may only name a node type by its key label set")
	ErrUnsupportedType             = errors.New("unsupported property value type")
	ErrUnnamedNodeType             = errors.New("node type has an empty key label set: node types are identified by that set, so an unlabelled one has no identity and no two of them could be told apart")
	ErrUnnamedEdgeType             = errors.New("edge type has an empty key label set: edge types are identified by that set together with their endpoints, so an unlabelled one has no identity of its own")
	ErrMultiLabelEdgeType          = errors.New("edge type has a multi-label key set: no Cypher conjunction syntax exists for edge labels, so no query can ever reference this type")
	ErrDuplicateNodeType           = errors.New("duplicate node type")
	ErrDuplicateEdgeType           = errors.New("duplicate edge type")
	ErrNoGraphType                 = errors.New("no graph type declaration")
	ErrMultipleGraphTypes          = errors.New("more than one graph type declaration")
)

// ErrEdgeKindArcMismatch is returned when a declaration's edgeKind
// (UNDIRECTED or DIRECTED) contradicts the arc connector direction
// (->, <-, ~, or TO). The rejection is permanent gqlc behaviour, not a
// reading of ISO: the grammar accepts the contradictory spelling, and whether
// the standard forbids it or names a winner is Syntax Rules prose gqlc does not
// have (the free implementation-defined list has no item for it). Rejection was
// chosen because letting either the kind or the arc win is a reading that can
// be wrong silently. See ADR 0049 for why it is final.
var ErrEdgeKindArcMismatch = errors.New("edge kind contradicts arc direction")

// ErrDuplicatePropertyName is returned when one propertyTypeList declares the
// same property name twice. The rejection is permanent gqlc behaviour, not a
// reading of ISO: the free BNF admits the syntax (<property type list> ::=
// <property type> [{ <comma> <property type> }...] states no uniqueness
// constraint), and whether a repeat is an error is Syntax Rules prose gqlc does
// not have. Rejection was chosen because the alternative — keeping one
// declaration and discarding the other — is the only reading that can be wrong
// silently. See ADR 0030 for the argument and ADR 0049 for why it is final.
var ErrDuplicatePropertyName = errors.New("property name declared more than once in one property types specification")

// ErrDuplicateFieldName is ErrDuplicatePropertyName's rule read onto record
// fields, and it is permanent on the same grounds: <field type list> ::=
// <field type> [{ <comma> <field type> }...] states no uniqueness constraint
// either, so the free BNF admits `RECORD { a :: INT, a :: STRING }` and the
// reading lives in Syntax Rules prose gqlc does not have.
//
// It is a sentinel of its own rather than a reuse of the property one because
// the two rejections are not interchangeable to a caller: a field name repeats
// inside one property's value type, and reporting it as a repeated PROPERTY
// name would send a reader to the property list, where the names are distinct.
// See ADR 0030 for the argument and ADR 0049 for why it is final.
var ErrDuplicateFieldName = errors.New("field name declared more than once in one record type")

// ErrUnsupportedStatement is returned for a statement whose grammar reaches
// GQL's queries or expressions: a query, a data-modifying statement, a session
// SET or RESET, a procedure call, a binding variable definition, or a CREATE
// GRAPH statement with an AS COPY OF graph source. gqlc reads a GQL file for
// its graph type, and parse refuses such a statement at its first token (the
// copy source at its AS), before the parser predicts across it (see parse).
// Until gqlc-jjot2.37 such a statement was parsed and then ignored beside a
// graph type, or reported as ErrNoGraphType without one. The wrapped message
// names the token and its line and column. A statement after a lexer error is
// never seen, since lexing stops at that error (bd gqlc-jjot2.44), so Parse
// reports an error from before it instead: that lexer error, a parser error
// before it, or a bound broken anywhere before the lexer error.
var ErrUnsupportedStatement = errors.New("statement reaches GQL's query or expression grammar, which a schema file has no use for")

// ErrPathTooLong is returned for a source with a path of names joined by more
// than maxPathRun separators (/ . ..). It is a refusal for time, not a reading
// of ISO 39075, which sets no such limit: see pathRunTooLong. The wrapped
// message names the line and column of the separator past the limit. A path
// after a lexer error is never counted, since lexing stops at that error (bd
// gqlc-jjot2.44), so Parse reports an error from before it instead: that lexer
// error, a parser error before it, or another bound broken before it.
var ErrPathTooLong = errors.New("path has too many segments")

// The three ways a delimited identifier names nothing this parser can carry.
// They narrow what Parse accepts relative to gqlc-tzu9r's predecessor, which
// carried every delimited spelling through undecoded and so had no opinion about
// any of them; each is a decline of a name the decoder can read the shape of but
// not the meaning of.
//
// They stand alone rather than wrapping a class. ErrUnsupportedSource's leaves
// share a caller question ("was the source rejected") that is worth answering in
// one errors.Is; there is no such question here — an identifier is refused, and
// which of the three applies is the whole of what a reader needs.
var (
	ErrNoEscapeIdentifier = errors.New("@-prefixed identifier suppresses escape processing, and what its contents then denote is stated only in ISO 39075 prose gqlc has not bought: the candidate readings differ on whether a doubled delimiter and a reverse solidus keep their meaning, so either choice mints a name from a guess")
	ErrEmptyIdentifier    = errors.New("delimited identifier decodes to nothing: an empty name is how this parser records an ABSENT one, so a declaration that spells one would be indistinguishable from a declaration that omitted it")
	ErrIdentifierEscape   = errors.New("delimited identifier carries an escape denoting no character: a \\u or \\U value that is an unpaired surrogate or above the Unicode maximum has no encoding, and writing it as U+FFFD would give it a name it shares with every other unreadable escape")
)

// There is deliberately no fourth identifier sentinel here for a label carrying
// an ampersand. ErrAmpersandInLabel stood in this position between gqlc-tzu9r
// and gqlc-649co, refusing the label because graph.LabelSet.Key joined on an
// unquoted "&" and the one-label set {A&B} therefore keyed identically to the
// two-label set {A, B} — the type's own identity, forged.
//
// It was the fail-closed half of a choice whose other half has since been taken:
// LabelSetKey quotes such a label now, so the collision cannot be spelled and
// there is nothing left to decline. Restoring the refusal would reject an
// ISO-legal schema, and it would have to be copied into every other front end
// that reads a label into that same key rather than living at the key itself.

// ErrUnsupportedSource is the class of rejected <graph type source> alternatives
// rather than a leaf sentinel: the two reachable rejections below wrap it, so a
// caller that only asks "was the source rejected" still matches with errors.Is,
// and splitting them did not narrow the public surface. It is also what an
// alternative added to the grammar after this was written would report, having
// no justification of its own to name yet.
//
// Hence its absence from allSentinels, which lists leaves — nothing produces it
// bare today. TestGraphTypeSourceErrorsWrapTheClass is what keeps that honest.
var ErrUnsupportedSource = errors.New("unsupported graph type source")

// ErrLikeGraphSource and ErrCopyOfSource are both rejections of a graph type
// source, and that is all they share. LIKE takes a graphExpression, which
// reaches CURRENT_GRAPH and binding variables — session state a static generator
// has no access to, so it is declined permanently. COPY OF names a graph type in
// the catalogue, which is statically resolvable and merely unimplemented.
//
// They were one error until gqlc-h9n.12, which is why the deviation record had
// to carry two incompatible justifications against a single sentinel and could
// not say which applied. See ADR 0016.
//
// ErrCopyOfSource narrowed under ADR 0034: a catalogue exists now, but only a
// Loader holds one. So it is what Parse alone reports, and its message is
// literally true of the io.Reader Parse is handed — a reader has no directory to
// resolve against. Load reports it never.
//
// Parse raises ErrLikeGraphSource from the lexed tokens, before the parse, so
// that the parser never predicts across LIKE's graph expression. A LIKE after
// a lexer error is never seen, since lexing stops at that error (bd
// gqlc-jjot2.44), so Parse reports an error from before it instead: that lexer
// error, a parser error before it, or another bound broken before it.
var (
	ErrLikeGraphSource = fmt.Errorf("%w: LIKE derives the graph type from a graph expression, which can name session state", ErrUnsupportedSource)
	ErrCopyOfSource    = fmt.Errorf("%w: COPY OF names a graph type this parser cannot reach, having no catalogue", ErrUnsupportedSource)
)

// The four graph type reference spellings gqlc declines permanently, each
// wrapping ErrUnsupportedSource so a caller asking only "was the source
// rejected" keeps matching (the ADR 0016 pattern: a rejection carries its own
// justification). They are judgments about the spelling and not about any
// particular catalogue, so they fire in the lowering and Parse and Load report
// them identically. ADR 0034 §3.3 argues each.
var (
	ErrReferenceParameter        = fmt.Errorf("%w: a substituted parameter reference is bound at execution time, and a build-time catalogue has no parameter values", ErrUnsupportedSource)
	ErrHomeSchemaReference       = fmt.Errorf("%w: HOME_SCHEMA is a property of a session, and gqlc has none; unlike CURRENT_SCHEMA it has no static referent to translate to", ErrUnsupportedSource)
	ErrObjectParentReference     = fmt.Errorf("%w: an object parent is a catalogue object containing other objects, and a directory-backed catalogue has no container between a directory and a file", ErrUnsupportedSource)
	ErrDelimitedReferenceSegment = fmt.Errorf("%w: a delimited identifier may contain a solidus, a full stop, or nothing at all, so it is not one safe path element", ErrUnsupportedSource)
)

// The four ways resolving a SUPPORTED reference spelling fails. They stand alone
// rather than wrapping ErrUnsupportedSource: the source was accepted and the
// catalogue could not honour it, which is a different question from whether gqlc
// reads the construct at all. No class is minted over four leaves — ADR 0034
// §3.6.
var (
	ErrReferenceOutsideCatalogue = errors.New("graph type reference climbs above the catalogue root")
	ErrDanglingReference         = errors.New("graph type reference names no file in the catalogue")
	ErrReferenceCycle            = errors.New("graph type references form a cycle")
	ErrReferenceNameMismatch     = errors.New("referenced file declares a different graph type name than the reference that found it")
)

// The value-type families gqlc declines, each wrapping ErrUnsupportedType so a
// caller asking only "was the property type rejected" keeps matching. Unlike
// ErrUnsupportedSource, the class here is also produced bare and so stays in
// allSentinels: LIST/ARRAY reports it (gqlc-h9n.5 owns that decline and it has
// no justification of its own to name yet), as does any predefined scalar
// spelling typeSpellings does not carry.
//
// Each is named after the ISO production it declines, and
// TestValueTypeFamiliesAreIsoProductions checks those names against
// isobnf.DDLClosure — so the taxonomy is the standard's rather than one gqlc
// invented to suit its internals.
//
// ADR 0019 split this class five ways and argued that the split ran two ways,
// not five: three of the leaves said what the construct *is*, and no change to
// the model or the target store would reach them; two said what gqlc had not
// built, and carried a "yet" to say so. Both of the second kind are now gone.
// ErrDynamicUnionType lost its open halves to gqlc-h9n.34 (ADR 0020) and its
// closed ones to gqlc-h9n.33, which also deleted ErrRecordValueType — the
// parameterised PropertyType encoding (ADR 0039) gave records and closed unions
// somewhere to put their fields and members, so parsing them is no longer
// deferred and there is nothing left for a "yet" to promise.
//
// So the three below are the permanent kind, and their absence of a "yet" is
// the claim. It used to be made by contrast with a sentinel one layer down —
// internal/codegen's ErrUnimplementedTypeKind, which carried the "yet" for the
// record and union EMISSION — and gqlc-x2uy deleted it, both kinds now emitting
// on both backends. The contrast is gone and the claim is stronger without it:
// no refusal on gqlc's type path carries a "yet" today, so the three below are
// permanent in a taxonomy with no other kind left to be.
var (
	ErrPathValueType       = fmt.Errorf("%w: PATH is a traversal a query produces, not a value an element stores", ErrUnsupportedType)
	ErrReferenceValueType  = fmt.Errorf("%w: a graph, node, edge or binding table reference is a handle into a graph rather than a value, and a property holding one would be a relationship no traversal can follow", ErrUnsupportedType)
	ErrImmaterialValueType = fmt.Errorf("%w: NULL admits only null, which the property's own nullability already records, and NOTHING (with NULL NOT NULL) admits nothing at all", ErrUnsupportedType)
)

// ErrVectorElementType is returned for a VECTOR whose element is not one of
// the coordinate types Cypher 25 defines. It wraps ErrUnsupportedType like the
// three families above, but it is not one of them and is not named after an
// ISO production: VECTOR is a gqlc extension to the grammar (GQL.g4
// vectorType), and ISO/IEC 39075 has no vector value type to name it after.
//
// The admitted set is graph.VectorElements. It is also exactly the element set
// neo4j-go-driver v6's dbtype.VectorElement admits, so an element refused here
// is one no target could carry as a vector coordinate (ADR 0051).
var ErrVectorElementType = fmt.Errorf("%w: a vector's element must be INT8, INT16, INT32, INT64 (or INT), FLOAT32 or FLOAT64 (or FLOAT), the coordinate types Cypher 25 defines", ErrUnsupportedType)

// ErrNestingTooDeep is returned for a source whose ( [ { and < > nest deeper
// than nesting.MaxDepth, counted together. It is a refusal for time, not a reading of ISO 39075,
// which sets no depth limit: ANTLR's prediction costs superlinear time in
// bracket depth, so a few thousand unclosed braces took seconds. The wrapped
// message names the line and column of the first bracket past the limit. The
// check runs on the lexed tokens before the parser does. bd gqlc-jjot2.31.
// The < > count since gqlc-jjot2.51: in the statements parse reads they are
// only type brackets, but the check runs before any statement is refused, so
// a refused query whose comparisons leave more than nesting.MaxDepth '<' open
// is now ErrNestingTooDeep where it was ErrUnsupportedStatement.
// Brackets after a lexer error are never counted, since lexing stops at that
// error (bd gqlc-jjot2.44), so Parse reports an error from before them
// instead: that lexer error, a parser error before it, or another bound broken
// before it.
var ErrNestingTooDeep = errors.New("brackets nested too deep")
