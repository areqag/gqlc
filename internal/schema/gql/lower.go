package gql

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
	isoparser "github.com/chibidi-io/gqlc/internal/gql/parser"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// This file is the schema layer over internal/gql/parser (ADR 0052 decision 1):
// the parser turns text into an ISO syntax tree and applies no gqlc policy, and
// the lowering walks that tree into a rawSchema, which resolve() and the Loader
// take from there. Every gqlc refusal the tree can express lives here, under
// the sentinels the package has always returned for it: undirected edges, LIKE
// and COPY OF sources, the declined value type families, empty delimited
// names, and every statement that is not a catalog statement.

// parse reads r with internal/gql/parser and lowers the tree, so that Parse and
// the Loader share one reading of a file and differ only in what they do with
// a reference. It returns the unresolved schema, or the first error in source
// order.
//
// There is no pre-scan: the bounds are the parser's own (MaxDepth,
// MaxPathLength, at the bracket or separator that breaks them), and LIKE is
// refused where it stands, as a graph type source, rather than wherever the
// token appears.
func parse(r io.Reader) (rawSchema, error) {
	src, err := io.ReadAll(r)
	if err != nil {
		return rawSchema{}, err
	}
	prog, err := isoparser.ParseProgram(src,
		isoparser.MaxDepth(maxNestingDepth),
		isoparser.MaxPathLength(maxPathRun))
	if err != nil {
		if emptyProgram(err) {
			return rawSchema{}, ErrNoGraphType
		}
		return rawSchema{}, parserError(err)
	}
	lw := lowering{src: src}
	return lw.program(prog)
}

// parserError carries a parser error into this package's vocabulary. The four
// parser sentinels that have a counterpart here are rewrapped under it, so a
// caller's errors.Is keeps matching the sentinel it matched under ANTLR; every
// other syntax error stays a plain one, spelled as the ANTLR pipeline spelled
// it (syntax error at line:column, the column counted from 0), so a caller
// reading the message sees the shape it always has.
//
// ErrUnimplemented passes through unwrapped: it says the parser has not
// written a production yet, which is neither a syntax error nor a refusal, and
// the differential test tells it apart with errors.As.
func parserError(err error) error {
	var syn *isoparser.SyntaxError
	if !errors.As(err, &syn) {
		return err
	}
	at := fmt.Sprintf("syntax error at %d:%d", syn.Pos.Line, syn.Pos.Column-1)
	if syn.Found != "" {
		at += " near " + syn.Found
	}
	line, col := syn.Pos.Line, syn.Pos.Column-1
	switch {
	case errors.Is(syn.Err, isoparser.ErrTooDeep):
		return fmt.Errorf("%w: bracket at %d:%d opens past depth %d", ErrNestingTooDeep, line, col, maxNestingDepth)
	case errors.Is(syn.Err, isoparser.ErrPathTooLong):
		return fmt.Errorf("%w: separator at %d:%d takes a path past %d", ErrPathTooLong, line, col, maxPathRun)
	case errors.Is(syn.Err, isoparser.ErrIdentifierEscape):
		return fmt.Errorf("%w: %s", ErrIdentifierEscape, at)
	case errors.Is(syn.Err, isoparser.ErrNoEscapeIdentifier):
		return fmt.Errorf("%w: %s", ErrNoEscapeIdentifier, at)
	}
	return &syntaxError{at: at, err: syn}
}

// emptyProgram reports whether err is the parser's refusal of a source with no
// statement in it at all: nothing but white space and comments. ISO's
// <GQL-program> needs one, so to the parser that is a syntax error at the end
// of input; to gqlc it is a file that declares no graph type
// (ErrNoGraphType). It is told apart from
// every other end of input by what the parser expected there, which is
// exactly what it expects of an empty source.
func emptyProgram(err error) bool {
	var syn *isoparser.SyntaxError
	if !errors.As(err, &syn) || syn.Err != nil || syn.Found != "end of input" {
		return false
	}
	return slices.Equal(syn.Expected, programStartsISO())
}

// programStartsISO is what the parser expects of an empty source.
var programStartsISO = sync.OnceValue(func() []string {
	_, err := isoparser.ParseProgram(nil)
	var syn *isoparser.SyntaxError
	if !errors.As(err, &syn) {
		panic(fmt.Sprintf("internal/gql/parser accepts an empty program: %v", err))
	}
	return syn.Expected
})

// syntaxError is a parser syntax error with no sentinel of its own, spelled
// "syntax error at line:column ...". It unwraps to the parser's
// *SyntaxError, so a caller can still read the exact position and what was
// expected there.
type syntaxError struct {
	at  string
	err *isoparser.SyntaxError
}

func (e *syntaxError) Error() string {
	msg := e.at
	if len(e.err.Expected) > 0 {
		msg += ": expected " + orList(e.err.Expected)
	}
	return msg
}

func (e *syntaxError) Unwrap() error { return e.err }

// orList joins items as "a", "a or b", "a, b or c".
func orList(items []string) string {
	s := items[0]
	for i, it := range items[1:] {
		if i == len(items)-2 {
			s += " or " + it
		} else {
			s += ", " + it
		}
	}
	return s
}

// lowering is one walk of a program. It holds what lasts across statements:
// whether a graph type has been seen, and the raw schema being built.
type lowering struct {
	src           []byte
	seenGraphType bool
	raw           rawSchema
}

// unsupported is ErrUnsupportedStatement at the node that opens the refused
// statement, named by its first word, and its line and column, the column
// counted from 0 as the ANTLR pipeline counted it.
func (lw *lowering) unsupported(n ast.Node) error {
	p := n.Position()
	return fmt.Errorf("%w: %q at %d:%d opens one", ErrUnsupportedStatement, openingWord(lw.src, p.Offset), p.Line, p.Column-1)
}

// openingWord is the word that starts at off in src, or its first character
// when no word does. It reads runes, not bytes, so a word with a non-ASCII
// letter in it is one word (bd gqlc-ie2fj.3.1).
func openingWord(src []byte, off int) string {
	if off < 0 || off >= len(src) {
		return ""
	}
	end := off
	for end < len(src) {
		r, w := utf8.DecodeRune(src[end:])
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			break
		}
		end += w
	}
	if end == off {
		_, w := utf8.DecodeRune(src[off:])
		end = off + w
	}
	return string(src[off:end])
}

// program lowers a <GQL-program>. The shape gqlc reads is an optional START
// TRANSACTION, a procedure whose statements are catalog-modifying, an optional
// COMMIT or ROLLBACK and an optional SESSION CLOSE. A session SET or RESET, a
// binding variable definition, a query, a data-modifying statement or a
// procedure call is ErrUnsupportedStatement at its first token; statements are
// lowered in source order, so an error in an earlier statement is the one
// returned.
func (lw *lowering) program(prog *ast.GQLProgram) (rawSchema, error) {
	switch a := prog.Activity.(type) {
	case nil:
	case *ast.SessionActivity:
		if len(a.Sets) > 0 {
			return rawSchema{}, lw.unsupported(a.Sets[0])
		}
		if len(a.Resets) > 0 {
			return rawSchema{}, lw.unsupported(a.Resets[0])
		}
	case *ast.TransactionActivity:
		if a.Procedure != nil {
			if err := lw.procedure(a.Procedure.Body); err != nil {
				return rawSchema{}, err
			}
		}
	default:
		return rawSchema{}, lw.unsupported(a)
	}
	if !lw.seenGraphType {
		return rawSchema{}, ErrNoGraphType
	}
	return lw.raw, nil
}

// procedure lowers a <procedure body>. Its AT schema clause names where the
// statements run, which a schema file has no use for, and is read past.
func (lw *lowering) procedure(body *ast.ProcedureBody) error {
	if body == nil {
		return nil
	}
	if body.Bindings != nil && len(body.Bindings.Definitions) > 0 {
		return lw.unsupported(body.Bindings.Definitions[0])
	}
	if body.Statements == nil {
		return nil
	}
	if err := lw.statement(body.Statements.First); err != nil {
		return err
	}
	for _, next := range body.Statements.Next {
		if err := lw.statement(next.Statement); err != nil {
			return err
		}
	}
	return nil
}

// statement lowers one <statement>. Only a linear catalog-modifying statement
// is read; of its simple statements, a CREATE GRAPH TYPE is lowered and a
// DROP GRAPH TYPE read past.
//
// The schema and graph statements are read past, but for CREATE GRAPH's
// refused sources (createGraph). A
// primitive statement this switch does not name is refused rather than
// skipped, so one added to the tree later cannot be dropped in silence.
func (lw *lowering) statement(st ast.Statement) error {
	lin, ok := st.(*ast.LinearCatalogModifyingStatement)
	if !ok {
		return lw.unsupported(st)
	}
	for _, simple := range lin.Statements {
		switch s := simple.(type) {
		case *ast.CreateGraphTypeStatement:
			if err := lw.createGraphType(s); err != nil {
				return err
			}
		case *ast.DropGraphTypeStatement, *ast.CreateSchemaStatement, *ast.DropSchemaStatement, *ast.DropGraphStatement:
		case *ast.CreateGraphStatement:
			if err := lw.createGraph(s); err != nil {
				return err
			}
		default:
			// A CALL of a catalog-modifying procedure among them.
			return lw.unsupported(s)
		}
	}
	return nil
}

// createGraph reads past a <create graph statement>, but for the two sources
// it refuses: LIKE, whose graph expression can
// name session state (ErrLikeGraphSource), and AS COPY OF, which copies a
// graph expression (ErrUnsupportedStatement, at its AS).
func (lw *lowering) createGraph(s *ast.CreateGraphStatement) error {
	if like, ok := s.Of.(*ast.GraphTypeLikeGraph); ok {
		p := like.Position()
		return fmt.Errorf("%w: LIKE at %d:%d", ErrLikeGraphSource, p.Line, p.Column-1)
	}
	if s.Source != nil {
		p := s.Source.Position()
		return fmt.Errorf("%w: AS COPY OF at %d:%d copies a graph expression into a CREATE GRAPH statement", ErrUnsupportedStatement, p.Line, p.Column-1)
	}
	return nil
}

// createGraphType lowers a <create graph type statement>, as
// EnterCreateGraphTypeStatement does: a second one is ErrMultipleGraphTypes,
// the source is read before the name, and of the three sources a nested
// specification is lowered, a COPY OF reference is recorded for the Loader,
// and LIKE is refused (ErrLikeGraphSource, ADR 0016).
//
// The parent path of a catalogue-qualified name is discarded (ADR 0018).
func (lw *lowering) createGraphType(s *ast.CreateGraphTypeStatement) error {
	if lw.seenGraphType {
		return ErrMultipleGraphTypes
	}
	lw.seenGraphType = true

	src := s.Source
	if err := lw.graphTypeSource(src); err != nil {
		return err
	}

	name, err := identName(s.Name.Name)
	if err != nil {
		return err
	}
	lw.raw.name = name

	if src.Nested == nil || src.Nested.Body == nil {
		return nil
	}
	for _, el := range src.Nested.Body.Elements {
		if err := lw.element(el); err != nil {
			return err
		}
	}
	return nil
}

// graphTypeSource reads a graph type's source: a nested specification is
// lowered after the name, a COPY OF reference is recorded for the Loader, and
// LIKE, or a source this switch does not name, is refused.
func (lw *lowering) graphTypeSource(src *ast.GraphTypeSource) error {
	switch {
	case src == nil:
		return ErrUnsupportedSource
	case src.Like != nil:
		p := src.Like.Position()
		return fmt.Errorf("%w: LIKE at %d:%d", ErrLikeGraphSource, p.Line, p.Column-1)
	case src.Copy != nil:
		ref, err := lowerCopyOf(src.Copy, lw.src)
		if err != nil {
			return err
		}
		lw.raw.copyRef = &ref
	case src.Nested == nil:
		return ErrUnsupportedSource
	}
	return nil
}

// element lowers one element type of the graph type body. An alternative this
// switch does not name is refused, so one added to the tree later cannot be
// dropped in silence.
func (lw *lowering) element(el ast.ElementTypeSpecification) error {
	switch e := el.(type) {
	case *ast.NodeTypePattern:
		return lw.node(e.Name, e.Alias, e.Filler)
	case *ast.NodeTypePhrase:
		switch f := e.Filler.(type) {
		case *ast.NodeTypePhraseFillerName:
			return lw.node(f.Name, e.Alias, f.Filler)
		case ast.NodeTypeFiller:
			return lw.node(nil, e.Alias, f)
		}
		return lw.node(nil, e.Alias, nil)
	case *ast.EdgeTypePattern:
		return lw.edgePattern(e)
	case *ast.EdgeTypePhrase:
		return lw.edgePhrase(e)
	}
	return fmt.Errorf("%w: element type %T", ErrUnsupportedSource, el)
}

// identName reads an identifier as the name it denotes. The parser has
// already decoded a delimited one; what is left is gqlc's convention that an
// empty name is an absent one, so a delimited identifier that decodes to
// nothing is ErrEmptyIdentifier (ADR 0052 decision 1).
func identName(id *ast.Identifier) (string, error) {
	if id == nil {
		return "", nil
	}
	if id.Name == "" && (id.Form == ast.DoubleQuotedIdentifier || id.Form == ast.AccentQuotedIdentifier) {
		return "", fmt.Errorf("%w at %s", ErrEmptyIdentifier, id.Pos)
	}
	return id.Name, nil
}

// aliasName is a local alias as written: ISO spells it as a regular
// identifier, so it is never delimited and needs no decoding.
func aliasName(id *ast.Identifier) string {
	if id == nil {
		return ""
	}
	return id.Name
}

// node lowers a node type, from either form, in source order: the name, the
// alias, then the filler.
func (lw *lowering) node(nameID, alias *ast.Identifier, filler ast.NodeTypeFiller) error {
	name, err := identName(nameID)
	if err != nil {
		return err
	}
	n := rawNode{name: name, alias: aliasName(alias)}
	fc, err := readFiller(nodeFillerParts(filler))
	if err != nil {
		return err
	}
	n.hasKeyLabelSet = fc.hasKeyLabelSet
	n.keyLabels = fc.keyLabels
	n.impliedLabels = fc.impliedLabels
	n.props = fc.props
	lw.raw.nodes = append(lw.raw.nodes, n)
	return nil
}

// isoFillerParts is a node or edge type filler reduced to the three phrases the
// two have in common.
type isoFillerParts struct {
	hasKeyLabelSet bool
	keyLabels      ast.LabelSetPhrase
	impliedLabels  ast.LabelSetPhrase
	props          *ast.PropertyTypesSpecification
}

// nodeFillerParts splits a node type filler at its <implies>.
func nodeFillerParts(f ast.NodeTypeFiller) isoFillerParts {
	var parts isoFillerParts
	var implied ast.NodeTypeImpliedContent
	switch f := f.(type) {
	case *ast.NodeTypeFillerKeyLabelSet:
		parts.hasKeyLabelSet = true
		if f.Key != nil {
			parts.keyLabels = f.Key.LabelSet
		}
		implied = f.ImpliedContent
	case ast.NodeTypeImpliedContent:
		implied = f
	}
	parts.impliedLabels, parts.props = nodeImpliedParts(implied)
	return parts
}

// nodeImpliedParts reads a node type's implied content into its label set
// phrase and its property types, each nil where the content omits it.
func nodeImpliedParts(ic ast.NodeTypeImpliedContent) (ast.LabelSetPhrase, *ast.PropertyTypesSpecification) {
	switch ic := ic.(type) {
	case *ast.NodeTypeLabelSet:
		return ic.LabelSet, nil
	case *ast.NodeTypePropertyTypes:
		return nil, ic.PropertyTypes
	case *ast.NodeTypeImpliedContentLabelSet:
		var labels ast.LabelSetPhrase
		var props *ast.PropertyTypesSpecification
		if ic.LabelSet != nil {
			labels = ic.LabelSet.LabelSet
		}
		if ic.PropertyTypes != nil {
			props = ic.PropertyTypes.PropertyTypes
		}
		return labels, props
	}
	return nil, nil
}

// edgeFillerParts splits an edge type filler at its <implies>, as
// nodeFillerParts does a node's: the two fillers are mirror productions.
func edgeFillerParts(f ast.EdgeTypeFiller) isoFillerParts {
	var parts isoFillerParts
	var implied ast.EdgeTypeImpliedContent
	switch f := f.(type) {
	case *ast.EdgeTypeFillerKeyLabelSet:
		parts.hasKeyLabelSet = true
		if f.Key != nil {
			parts.keyLabels = f.Key.LabelSet
		}
		implied = f.ImpliedContent
	case ast.EdgeTypeImpliedContent:
		implied = f
	}
	switch ic := implied.(type) {
	case *ast.EdgeTypeLabelSet:
		parts.impliedLabels = ic.LabelSet
	case *ast.EdgeTypePropertyTypes:
		parts.props = ic.PropertyTypes
	case *ast.EdgeTypeImpliedContentLabelSet:
		if ic.LabelSet != nil {
			parts.impliedLabels = ic.LabelSet.LabelSet
		}
		if ic.PropertyTypes != nil {
			parts.props = ic.PropertyTypes.PropertyTypes
		}
	}
	return parts
}

// fillerContent is a node or edge type filler read off the tree, split at `=>`
// the way the grammar splits it. The two label sets are kept apart rather than
// unioned here because resolve() needs both: the key one becomes the type's
// identity and the union its complete label set, and inferring an absent key
// label set (GG22) is a semantic rule that belongs in the pure-Go pass, not in
// a tree read.
type fillerContent struct {
	hasKeyLabelSet bool
	keyLabels      graph.LabelSet
	impliedLabels  graph.LabelSet
	props          map[string]schema.Property
}

// readFiller reads a filler's three phrases in the order it declares them, so
// the first phrase that fails to read is the error returned.
func readFiller(parts isoFillerParts) (fillerContent, error) {
	fc := fillerContent{hasKeyLabelSet: parts.hasKeyLabelSet}
	var err error
	if fc.keyLabels, err = isoLabelSet(parts.keyLabels); err != nil {
		return fillerContent{}, err
	}
	if fc.impliedLabels, err = isoLabelSet(parts.impliedLabels); err != nil {
		return fillerContent{}, err
	}
	if fc.props, err = isoProperties(parts.props); err != nil {
		return fillerContent{}, err
	}
	return fc, nil
}

// isoLabelSet reads the labels off a label set phrase, in source order.
func isoLabelSet(p ast.LabelSetPhrase) (graph.LabelSet, error) {
	var ids []*ast.Identifier
	switch p := p.(type) {
	case nil:
		return nil, nil
	case *ast.LabelSetPhraseLabel:
		ids = []*ast.Identifier{p.Name}
	case *ast.LabelSetPhraseLabels:
		if p.Labels != nil {
			ids = p.Labels.Names
		}
	case *ast.LabelSetPhraseIsOrColon:
		if p.Labels != nil {
			ids = p.Labels.Names
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	labels := make(graph.LabelSet, len(ids))
	for i, id := range ids {
		label, err := identName(id)
		if err != nil {
			return nil, err
		}
		labels[i] = label
	}
	return labels, nil
}

// isoProperties lowers a property types specification into a map keyed by
// property name, refusing a repeated name (ErrDuplicatePropertyName, ADR 0030)
// while the list is still there to see it.
func isoProperties(spec *ast.PropertyTypesSpecification) (map[string]schema.Property, error) {
	if spec == nil || spec.List == nil {
		return nil, nil
	}
	out := make(map[string]schema.Property)
	for _, pt := range spec.List.Types {
		name, err := identName(pt.Name)
		if err != nil {
			return nil, err
		}
		vt, notNull, err := lowerValueType(pt.Type)
		if err != nil {
			return nil, err
		}
		if _, seen := out[name]; seen {
			return nil, fmt.Errorf("%w: %q", ErrDuplicatePropertyName, name)
		}
		out[name] = schema.Property{Name: name, Type: vt, Nullable: !notNull}
	}
	return out, nil
}

// edgeKindMismatch is edgeKindArcMismatch over the tree: a declared kind that
// contradicts the arc. An absent kind makes no claim.
func edgeKindMismatch(kind *ast.EdgeKind, arcDirected bool) bool {
	return kind != nil && kind.Undirected == arcDirected
}

// edgePattern lowers an <edge type pattern>, as EnterEdgeTypePattern does: a
// kind that contradicts the arc first (ErrEdgeKindArcMismatch), then an
// undirected arc (ErrUndirectedEdge, ADR 0016), then the name, the source and
// destination by role, and the filler.
func (lw *lowering) edgePattern(e *ast.EdgeTypePattern) error {
	src, dst, filler, err := patternEndpoints(e)
	if err != nil {
		return err
	}

	name, err := identName(e.Name)
	if err != nil {
		return err
	}
	ed := rawEdge{name: name}
	if ed.source, err = isoEndpoint(src); err != nil {
		return err
	}
	if ed.target, err = isoEndpoint(dst); err != nil {
		return err
	}
	return lw.addEdge(ed, filler)
}

// patternEndpoints reads a directed edge type pattern's source, destination
// and filler, by role, after checking its kind against its arc; an undirected
// arc is refused.
func patternEndpoints(e *ast.EdgeTypePattern) (ast.SourceNodeTypeReference, ast.DestinationNodeTypeReference, ast.EdgeTypeFiller, error) {
	var arc interface{ filler() ast.EdgeTypeFiller }
	var (
		src ast.SourceNodeTypeReference
		dst ast.DestinationNodeTypeReference
	)
	switch ep := e.Endpoints.(type) {
	case *ast.EdgeTypePatternPointingRight:
		src, dst, arc = ep.Source, ep.Destination, rightArc{ep.Arc}
	case *ast.EdgeTypePatternPointingLeft:
		src, dst, arc = ep.Source, ep.Destination, leftArc{ep.Arc}
	case *ast.EdgeTypePatternUndirected:
		if edgeKindMismatch(e.Kind, false) {
			return nil, nil, nil, ErrEdgeKindArcMismatch
		}
		return nil, nil, nil, ErrUndirectedEdge
	default:
		return nil, nil, nil, fmt.Errorf("%w: edge endpoints %T", ErrUnsupportedSource, e.Endpoints)
	}
	if edgeKindMismatch(e.Kind, true) {
		return nil, nil, nil, ErrEdgeKindArcMismatch
	}
	return src, dst, arc.filler(), nil
}

// rightArc and leftArc read the filler off the two directed arcs.
type (
	rightArc struct{ a *ast.ArcTypePointingRight }
	leftArc  struct{ a *ast.ArcTypePointingLeft }
)

func (r rightArc) filler() ast.EdgeTypeFiller {
	if r.a == nil {
		return nil
	}
	return r.a.Filler
}

func (l leftArc) filler() ast.EdgeTypeFiller {
	if l.a == nil {
		return nil
	}
	return l.a.Filler
}

// edgePhrase lowers an <edge type phrase>, as EnterEdgeTypePhrase does. Its
// endpoints are aliases only; one that names a node type is left for
// resolution to refuse (ErrEndpointNotAlias).
func (lw *lowering) edgePhrase(e *ast.EdgeTypePhrase) error {
	var pair ast.EndpointPair
	if e.Endpoints != nil {
		pair = e.Endpoints.Pair
	}
	var src, dst *ast.Identifier
	switch p := pair.(type) {
	case *ast.EndpointPairPointingRight:
		src, dst = p.Source, p.Destination
	case *ast.EndpointPairPointingLeft:
		src, dst = p.Source, p.Destination
	case *ast.EndpointPairUndirected:
		if edgeKindMismatch(e.Kind, false) {
			return ErrEdgeKindArcMismatch
		}
		return ErrUndirectedEdge
	default:
		return fmt.Errorf("%w: endpoint pair %T", ErrUnsupportedSource, pair)
	}
	if edgeKindMismatch(e.Kind, true) {
		return ErrEdgeKindArcMismatch
	}

	var nameID *ast.Identifier
	var filler ast.EdgeTypeFiller
	switch f := e.Filler.(type) {
	case *ast.EdgeTypePhraseFillerName:
		nameID, filler = f.Name, f.Filler
	case ast.EdgeTypeFiller:
		filler = f
	}
	name, err := identName(nameID)
	if err != nil {
		return err
	}
	ed := rawEdge{
		name:   name,
		source: rawEndpoint{alias: aliasName(src)},
		target: rawEndpoint{alias: aliasName(dst)},
	}
	return lw.addEdge(ed, filler)
}

// addEdge reads an edge's filler into ed and collects it.
func (lw *lowering) addEdge(ed rawEdge, filler ast.EdgeTypeFiller) error {
	fc, err := readFiller(edgeFillerParts(filler))
	if err != nil {
		return err
	}
	ed.hasKeyLabelSet = fc.hasKeyLabelSet
	ed.keyLabels = fc.keyLabels
	ed.impliedLabels = fc.impliedLabels
	ed.props = fc.props
	lw.raw.edges = append(lw.raw.edges, ed)
	return nil
}

// isoEndpoint reads one end of an edge type pattern: an alias, or an inline
// filler naming a node type by its label set, under fillerLabels' rules.
func isoEndpoint(ref ast.Node) (rawEndpoint, error) {
	switch r := ref.(type) {
	case *ast.NodeTypeReferenceAlias:
		return rawEndpoint{alias: aliasName(r.Alias)}, nil
	case *ast.NodeTypeReferenceFiller:
		labels, err := isoFillerLabels(r.Filler)
		if err != nil {
			return rawEndpoint{}, err
		}
		return rawEndpoint{labels: labels}, nil
	}
	return rawEndpoint{}, nil
}

// isoFillerLabels is fillerLabels over the tree: an inline endpoint names a
// node type by its key label set, or, with no key label set, by its implied
// one (GG22). Properties (ErrEndpointFillerHasProperties) and implied labels
// beside a key label set (ErrEndpointFillerImpliesLabels) are refused rather
// than dropped.
func isoFillerLabels(f ast.NodeTypeFiller) (graph.LabelSet, error) {
	if f == nil {
		return nil, nil
	}
	parts := nodeFillerParts(f)
	if parts.props != nil && parts.props.List != nil {
		return nil, ErrEndpointFillerHasProperties
	}
	if parts.hasKeyLabelSet {
		if parts.impliedLabels != nil {
			return nil, ErrEndpointFillerImpliesLabels
		}
		return isoLabelSet(parts.keyLabels)
	}
	return isoLabelSet(parts.impliedLabels)
}
