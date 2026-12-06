package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area REF, bead gqlc-ie2fj.2.3: references to schemas, directories, catalog
// objects and graph types, and substituted parameters (ISO clause 17).
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area REF owns this file (doc.go).
//
// # Where a parent reference ends
//
// A <catalog object parent reference> is always followed by the name of the
// object it is the parent of, as in <catalog graph type parent and name>, and a
// solidus may both end a directory and follow a schema name. So in /a/s/g the
// parent is /a/s/, with directory a and schema s, and g is the caller's name;
// read greedily, as a <schema reference> on its own is, the directory would take
// a/ and s/ and leave no name. The parent reference therefore looks ahead along
// the chain of names before it consumes anything (parentSplit), and takes the
// longest reading that still leaves the caller a name. Where ISO's grammar
// allows both, as in /s g, which is schema s and name g, or the root and name s
// followed by whatever g is, the longer parent is taken, unless the caller says
// its continuation cannot follow the name the longer parent leaves it
// (parentReading.nameThen): no lookahead this production can make sees the
// caller's continuation on its own. Area CAT's <create graph statement> says
// so, where CREATE GRAPH /g gt is the root, graph g and graph type gt (bd
// gqlc-ie2fj.2.13, createdGraphName in cat.go).
//
// # Path length
//
// A reference is one path for MaxPathLength, however many of this file's
// productions it spans: the outermost starts a pathRun and hands it down, and
// every separator consumed, solidus, double period or the period after an
// object name, goes through pathSeparator or acceptPathSeparator, which count
// it. The <period> that is a <predefined schema reference> is a name, not a
// separator, and does not count.

// External object reference: ISO's body defers to the Syntax Rules, so what the
// parser does there is gqlc's own reading (readings.go).
func init() {
	registerReadings(reading{
		production: "external object reference",
		pin:        "TestExternalObjectReference",
		decision: "" +
			"No syntax: the parser reads no <external object reference>, and parseExternalObjectReference " +
			"refuses whatever token it is called on, expecting the production by name. So COPY OF takes only " +
			"a <graph type reference>, which is also all the schema parser's ANTLR grammar accepts there " +
			"(copyOfGraphType), and the two parsers agree. Reading one would mean choosing a syntax for it, " +
			"such as a URI in a character string literal, which the free BNF does not give; " +
			"ast.ExternalObjectReference exists so that <copy of graph type> can name the alternative.",
	})
}

// parseSchemaReference parses a <schema reference>. Areas PROG and QRES call
// it.
func (p *parser) parseSchemaReference() (ast.SchemaReference, error) {
	return p.schemaReference(p.newPathRun(), nil)
}

// parentReading is how the <schema reference> at the head of a <catalog object
// parent reference> is read; a nil *parentReading reads a schema reference on
// its own.
type parentReading struct {
	// nameThen reports whether the name of the object the parent reference
	// is the parent of can stand n tokens ahead, with what the caller reads
	// after that name. parentSplit asks it only where ISO's grammar lets the
	// parent end in two places; nil takes the longer parent there.
	nameThen func(n int) bool
}

// schemaReference parses a <schema reference>; when parent is set it is the
// head of a <catalog object parent reference>, and ends where parentSplit says.
func (p *parser) schemaReference(run *pathRun, parent *parentReading) (ast.SchemaReference, error) {
	switch {
	case p.atSymbol("/"):
		return widen[ast.SchemaReference](p.absoluteCatalogSchemaReference(run, parent))
	case p.atRelativeCatalogSchemaReference():
		return widen[ast.SchemaReference](p.relativeCatalogSchemaReference(run, parent))
	case p.tok().kind == tokSubstitutedParameter:
		return widen[ast.SchemaReference](p.parseReferenceParameterSpecification())
	default:
		return nil, p.unexpected(production("schema reference"))
	}
}

// atSchemaReference reports whether the current token opens a <schema
// reference>.
func (p *parser) atSchemaReference() bool {
	return opensNamedSchemaReference(p.tok()) || p.tok().kind == tokSubstitutedParameter
}

// opensNamedSchemaReference reports whether t opens a <schema reference> other
// than a <reference parameter specification>: / .. . HOME_SCHEMA or
// CURRENT_SCHEMA.
func opensNamedSchemaReference(t token) bool {
	return isSymbol(t, "/") || isSymbol(t, "..") || isSymbol(t, ".") ||
		isKeyword(t, "HOME_SCHEMA") || isKeyword(t, "CURRENT_SCHEMA")
}

// atRelativeCatalogSchemaReference reports whether the current token opens a
// <relative catalog schema reference>.
func (p *parser) atRelativeCatalogSchemaReference() bool {
	return p.atSymbol("..") || p.atPredefinedSchemaReference()
}

// atPredefinedSchemaReference reports whether the current token is a
// <predefined schema reference>.
func (p *parser) atPredefinedSchemaReference() bool {
	return p.atSymbol(".") || p.atKeyword("HOME_SCHEMA") || p.atKeyword("CURRENT_SCHEMA")
}

// parseAbsoluteCatalogSchemaReference parses an <absolute catalog schema
// reference>.
func (p *parser) parseAbsoluteCatalogSchemaReference() (ast.AbsoluteCatalogSchemaReference, error) {
	return p.absoluteCatalogSchemaReference(p.newPathRun(), nil)
}

func (p *parser) absoluteCatalogSchemaReference(run *pathRun, parent *parentReading) (ast.AbsoluteCatalogSchemaReference, error) {
	t := p.tok()
	if !isSymbol(t, "/") {
		return nil, p.unexpected(production("absolute catalog schema reference"))
	}
	pairs := p.directoryPairsAhead(1)
	dirs, root := pairs, pairs == 0 && !p.identifierAhead(1)
	if parent != nil {
		dirs, root = p.parentSplit(parent, 1, pairs, true)
	}
	if !root {
		return widen[ast.AbsoluteCatalogSchemaReference](p.absoluteDirectorySchemaReference(run, dirs))
	}
	if _, err := p.pathSeparator(run, "/"); err != nil {
		return nil, err
	}
	return &ast.RootSchemaReference{Pos: t.pos}, nil
}

// rootSchemaReference parses a solidus as the root schema, the first
// alternative of an <absolute catalog schema reference>, whatever follows it.
func (p *parser) rootSchemaReference() (*ast.RootSchemaReference, error) {
	t := p.tok()
	if _, err := p.pathSeparator(p.newPathRun(), "/"); err != nil {
		return nil, err
	}
	return &ast.RootSchemaReference{Pos: t.pos}, nil
}

// absoluteDirectorySchemaReference parses an <absolute directory path> of at
// most dirs directories, then a <schema name>.
func (p *parser) absoluteDirectorySchemaReference(run *pathRun, dirs int) (*ast.AbsoluteDirectorySchemaReference, error) {
	dir, err := p.absoluteDirectoryPath(run, dirs)
	if err != nil {
		return nil, err
	}
	name, err := p.parseSchemaName()
	if err != nil {
		return nil, err
	}
	return &ast.AbsoluteDirectorySchemaReference{Pos: dir.Pos, Directory: dir, Schema: name}, nil
}

// parseRelativeCatalogSchemaReference parses a <relative catalog schema
// reference>.
func (p *parser) parseRelativeCatalogSchemaReference() (ast.RelativeCatalogSchemaReference, error) {
	return p.relativeCatalogSchemaReference(p.newPathRun(), nil)
}

func (p *parser) relativeCatalogSchemaReference(run *pathRun, parent *parentReading) (ast.RelativeCatalogSchemaReference, error) {
	if p.atPredefinedSchemaReference() {
		return widen[ast.RelativeCatalogSchemaReference](p.parsePredefinedSchemaReference())
	}
	if !p.atSymbol("..") {
		return nil, p.unexpected(production("relative catalog schema reference"))
	}
	// Only a path that ends in a solidus may go on to directories; one that
	// does not is followed by the schema name straight away.
	dirs := 0
	if n, open := p.relativeHeadAhead(); open {
		dirs = p.directoryPairsAhead(n)
		if parent != nil {
			dirs, _ = p.parentSplit(parent, n, dirs, false)
		}
	}
	return widen[ast.RelativeCatalogSchemaReference](p.relativeDirectorySchemaReference(run, dirs))
}

// relativeDirectorySchemaReference parses a <relative directory path> of at
// most dirs directories, then a <schema name>.
func (p *parser) relativeDirectorySchemaReference(run *pathRun, dirs int) (*ast.RelativeDirectorySchemaReference, error) {
	dir, err := p.relativeDirectoryPath(run, dirs)
	if err != nil {
		return nil, err
	}
	name, err := p.parseSchemaName()
	if err != nil {
		return nil, err
	}
	return &ast.RelativeDirectorySchemaReference{Pos: dir.Pos, Directory: dir, Schema: name}, nil
}

// parsePredefinedSchemaReference parses a <predefined schema reference>.
func (p *parser) parsePredefinedSchemaReference() (*ast.PredefinedSchemaReference, error) {
	t := p.tok()
	var s ast.PredefinedSchema
	switch {
	case isKeyword(t, "HOME_SCHEMA"):
		s = ast.HomeSchema
	case isKeyword(t, "CURRENT_SCHEMA"):
		s = ast.CurrentSchema
	case isSymbol(t, "."):
		s = ast.PeriodSchema
	default:
		return nil, p.unexpected(production("predefined schema reference"))
	}
	p.next()
	return &ast.PredefinedSchemaReference{Pos: t.pos, Schema: s}, nil
}

// parseAbsoluteDirectoryPath parses an <absolute directory path>. Area CAT
// calls it.
func (p *parser) parseAbsoluteDirectoryPath() (*ast.AbsoluteDirectoryPath, error) {
	return p.absoluteDirectoryPath(p.newPathRun(), -1)
}

// absoluteDirectoryPath parses an <absolute directory path> whose simple
// directory path takes at most limit directories, or every one there is when
// limit is negative.
func (p *parser) absoluteDirectoryPath(run *pathRun, limit int) (*ast.AbsoluteDirectoryPath, error) {
	t, err := p.pathSeparator(run, "/")
	if err != nil {
		return nil, err
	}
	dir := &ast.AbsoluteDirectoryPath{Pos: t.pos}
	if dir.Path, err = p.optionalSimpleDirectoryPath(run, limit); err != nil {
		return nil, err
	}
	return dir, nil
}

// parseRelativeDirectoryPath parses a <relative directory path>.
func (p *parser) parseRelativeDirectoryPath() (*ast.RelativeDirectoryPath, error) {
	return p.relativeDirectoryPath(p.newPathRun(), -1)
}

// relativeDirectoryPath parses a <relative directory path> whose simple
// directory path takes at most limit directories, or every one there is when
// limit is negative.
//
// gqlc's reading (bd gqlc-ie2fj.2.23): ISO's BNF, read literally, lets the
// solidus that ends the path, and the <simple directory path> after it, follow
// only two double periods or more, so a one-level climb to a schema s under
// directory a would be spelled ..a/s and ../a/s would be refused. The parser
// also takes the solidus, and directories, after a single double period: ../s,
// ../a/s and ../s/g read as one parent, as the schema parser's ANTLR grammar
// and the schema corpus spell them (test/data/schema/gql/corpus/17-references).
// ..s, the literal spelling, still parses; the tree's Solidus tells it from
// ../s (bd gqlc-ie2fj.2.25). Pinned by
// the one-level rows of TestRelativeDirectoryPath, TestSchemaReference and
// TestCatalogObjectParentReference.
func (p *parser) relativeDirectoryPath(run *pathRun, limit int) (*ast.RelativeDirectoryPath, error) {
	t, err := p.pathSeparator(run, "..")
	if err != nil {
		return nil, err
	}
	dir := &ast.RelativeDirectoryPath{Pos: t.pos, Parents: 1}
	for p.atSymbol("/") && p.peekSymbol(1, "..") {
		if err := p.parentStep(run); err != nil {
			return nil, err
		}
		dir.Parents++
	}
	open, err := p.acceptPathSeparator(run, "/")
	switch {
	case err != nil:
		return nil, err
	case !open && dir.Parents > 1:
		return nil, p.unexpected(quoteSymbol("/"))
	case open:
		dir.Solidus = true
		if dir.Path, err = p.optionalSimpleDirectoryPath(run, limit); err != nil {
			return nil, err
		}
	}
	return dir, nil
}

// parentStep consumes a solidus and the double period after it, one more
// parent in a <relative directory path>.
func (p *parser) parentStep(run *pathRun) error {
	if _, err := p.pathSeparator(run, "/"); err != nil {
		return err
	}
	_, err := p.pathSeparator(run, "..")
	return err
}

// optionalSimpleDirectoryPath parses the <simple directory path> that may end
// a directory path, of at most limit directories, or of every one there is when
// limit is negative. It returns nil when limit is 0 or no directory follows.
func (p *parser) optionalSimpleDirectoryPath(run *pathRun, limit int) (*ast.SimpleDirectoryPath, error) {
	if limit == 0 || !p.atDirectoryPair(0) {
		return nil, nil
	}
	return p.simpleDirectoryPath(run, limit)
}

// parseSimpleDirectoryPath parses a <simple directory path>.
func (p *parser) parseSimpleDirectoryPath() (*ast.SimpleDirectoryPath, error) {
	return p.simpleDirectoryPath(p.newPathRun(), -1)
}

// simpleDirectoryPath parses a <simple directory path> of at most limit
// directories, or of every one there is when limit is negative. It always
// reads one.
func (p *parser) simpleDirectoryPath(run *pathRun, limit int) (*ast.SimpleDirectoryPath, error) {
	path := &ast.SimpleDirectoryPath{Pos: p.pos()}
	for {
		name, err := p.parseDirectoryName()
		if err != nil {
			return nil, err
		}
		if _, err := p.pathSeparator(run, "/"); err != nil {
			return nil, err
		}
		path.Directories = append(path.Directories, name)
		if len(path.Directories) == limit || !p.atDirectoryPair(0) {
			return path, nil
		}
	}
}

// parseCatalogObjectParentReference parses a <catalog object parent reference>,
// leaving the caller the name of the object it is the parent of (see the top of
// this file). Areas CAT and STMT call it, after atCatalogObjectParentReference.
func (p *parser) parseCatalogObjectParentReference() (ast.CatalogObjectParentReference, error) {
	return p.catalogObjectParentReference(&parentReading{})
}

// catalogObjectParentReferenceThen parses a <catalog object parent
// reference> as parseCatalogObjectParentReference does, except where ISO's
// grammar lets it end in two places: there it takes the longer parent only if
// nameThen accepts the name that parent leaves the caller (parentReading).
// Area CAT calls it.
func (p *parser) catalogObjectParentReferenceThen(nameThen func(n int) bool) (ast.CatalogObjectParentReference, error) {
	return p.catalogObjectParentReference(&parentReading{nameThen: nameThen})
}

// catalogObjectParentReference parses a <catalog object parent reference>
// whose schema reference, if it opens with one, is read as reading says.
func (p *parser) catalogObjectParentReference(reading *parentReading) (ast.CatalogObjectParentReference, error) {
	t := p.tok()
	run := p.newPathRun()
	if p.atSchemaReference() {
		schema, err := p.schemaReference(run, reading)
		if err != nil {
			return nil, err
		}
		ref := &ast.SchemaObjectParentReference{Pos: t.pos, Schema: schema}
		if ref.Solidus, err = p.acceptPathSeparator(run, "/"); err != nil {
			return nil, err
		}
		if ref.Objects, err = p.objectNames(run); err != nil {
			return nil, err
		}
		return ref, nil
	}
	if p.atIdentifier() && p.peekSymbol(1, ".") {
		objects, err := p.objectNames(run)
		if err != nil {
			return nil, err
		}
		return &ast.ObjectParentReference{Pos: t.pos, Objects: objects}, nil
	}
	return nil, p.unexpected(production("catalog object parent reference"))
}

// atCatalogObjectParentReference reports whether a <catalog object parent
// reference> opens at the current token, where one may stand before the name of
// a catalog object. It is the one lookahead for that question: areas CAT and
// STMT call it, and keep no copy of the set (bd gqlc-ie2fj.6.16).
//
// One opens with the / .. . HOME_SCHEMA or CURRENT_SCHEMA that open a <schema
// reference>, with a $$ parameter followed by a solidus or a name
// (parameterParentAhead), or with an <object name> followed by a period. A $$
// parameter followed by anything else is a whole reference, a <reference
// parameter specification>, where the production allows one: $$p( is the
// procedure $$p and its arguments. An identifier with no period after it is the
// name itself.
func (p *parser) atCatalogObjectParentReference() bool {
	switch t := p.tok(); {
	case opensNamedSchemaReference(t):
		return true
	case t.kind == tokSubstitutedParameter:
		return p.parameterParentAhead()
	}
	return p.atIdentifier() && p.peekSymbol(1, ".")
}

// parameterParentAhead reports whether the $$ parameter at the current token is
// followed by a solidus or a name, and so is the <schema reference> of a parent
// reference rather than a <reference parameter specification> on its own.
func (p *parser) parameterParentAhead() bool {
	return p.peekSymbol(1, "/") || p.identifierAhead(1)
}

// objectNames reads the <object name>s of a <catalog object parent reference>,
// each followed by a period, for as long as there are any.
func (p *parser) objectNames(run *pathRun) ([]*ast.Identifier, error) {
	var names []*ast.Identifier
	for p.atIdentifier() && p.peekSymbol(1, ".") {
		name, err := p.parseObjectName()
		if err != nil {
			return nil, err
		}
		if _, err := p.pathSeparator(run, "."); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}

// parseGraphTypeReference parses a <graph type reference>. Areas CAT and STMT
// call it.
//
// A $$ parameter alone is a <reference parameter specification>; followed by a
// solidus or a name, it is the schema of a <catalog graph type parent and
// name>, as in $$p/g.
func (p *parser) parseGraphTypeReference() (ast.GraphTypeReference, error) {
	if p.tok().kind == tokSubstitutedParameter && !p.parameterParentAhead() {
		return widen[ast.GraphTypeReference](p.parseReferenceParameterSpecification())
	}
	return widen[ast.GraphTypeReference](p.parseCatalogGraphTypeParentAndName())
}

// atGraphTypeReference reports whether a <graph type reference> opens at the
// current token: a <catalog graph type parent and name>, which opens with a
// catalog object parent reference or with the <identifier> that is a graph
// type name, or the $$ of a <reference parameter specification>. Area STMT
// calls it.
func (p *parser) atGraphTypeReference() bool {
	return p.atCatalogObjectParentReference() || p.atIdentifier() || p.tok().kind == tokSubstitutedParameter
}

// parseReferenceParameterSpecification parses a <reference parameter
// specification>. Area CAT calls it.
func (p *parser) parseReferenceParameterSpecification() (*ast.ReferenceParameterSpecification, error) {
	t := p.tok()
	if t.kind != tokSubstitutedParameter {
		return nil, p.unexpected(production("reference parameter specification"))
	}
	param, err := p.parseSubstitutedParameterReference()
	if err != nil {
		return nil, err
	}
	return &ast.ReferenceParameterSpecification{Pos: t.pos, Parameter: param}, nil
}

// parseSubstitutedParameterReference parses a <substituted parameter
// reference>: $$ and a <parameter name>, which the lexer reads as one token.
func (p *parser) parseSubstitutedParameterReference() (*ast.SubstitutedParameterReference, error) {
	t := p.tok()
	if t.kind != tokSubstitutedParameter {
		return nil, p.unexpected(production("substituted parameter reference"))
	}
	name, err := p.parseParameterName()
	if err != nil {
		return nil, err
	}
	return &ast.SubstitutedParameterReference{Pos: t.pos, Name: name}, nil
}

// parseExternalObjectReference parses an <external object reference>, which
// gqlc reads as having no syntax (the reading registered above), so it refuses
// the current token. Area STMT calls it.
func (p *parser) parseExternalObjectReference() (*ast.ExternalObjectReference, error) {
	return nil, p.unexpected(production("external object reference"))
}

// pathSeparator consumes the path separator sym, a solidus, a period or a
// double period, and counts it towards run's length. It fails with a
// *SyntaxError that expects sym when the current token is not sym, and with
// ErrPathTooLong at the separator when the path grows too long.
func (p *parser) pathSeparator(run *pathRun, sym string) (token, error) {
	if !p.atSymbol(sym) {
		return token{}, p.unexpected(quoteSymbol(sym))
	}
	t := p.next()
	return t, run.separator(t)
}

// acceptPathSeparator consumes the current token if it is the path separator
// sym, counting it as pathSeparator does, and reports whether it did.
func (p *parser) acceptPathSeparator(run *pathRun, sym string) (bool, error) {
	if !p.atSymbol(sym) {
		return false, nil
	}
	_, err := p.pathSeparator(run, sym)
	return err == nil, err
}

// identifierAhead reports whether the token n places ahead is an <identifier>.
func (p *parser) identifierAhead(n int) bool {
	t := p.peek(n)
	return t.kind == tokDelimited || (t.kind == tokWord && !isReserved(t.text))
}

// atDirectoryPair reports whether a <directory name> and a solidus start n
// tokens ahead.
func (p *parser) atDirectoryPair(n int) bool {
	return p.identifierAhead(n) && p.peekSymbol(n+1, "/")
}

// directoryPairsAhead counts the run of <directory name> and solidus pairs that
// starts n tokens ahead, up to one more than MaxPathLength allows: a longer run
// is refused at the bound whichever reading is taken, so looking further would
// only buffer input the parse never reads.
func (p *parser) directoryPairsAhead(n int) int {
	pairs := 0
	for pairs <= p.cfg.maxPathLength && p.atDirectoryPair(n+2*pairs) {
		pairs++
	}
	return pairs
}

// relativeHeadAhead looks at the <relative directory path> that opens at the
// current token, a double period, without consuming it. It reports whether the
// path ends in the solidus after which a <simple directory path> may follow
// (relativeDirectoryPath), and if so the offset just past that solidus. It
// looks no further than MaxPathLength allows, and reports a longer path as not
// open: the parse then refuses it at the bound.
func (p *parser) relativeHeadAhead() (n int, open bool) {
	n = 1
	for p.peekSymbol(n, "/") && p.peekSymbol(n+1, "..") {
		if n > 2*p.cfg.maxPathLength {
			return n, false
		}
		n += 2
	}
	if !p.peekSymbol(n, "/") {
		return n, false
	}
	return n + 1, true
}

// parentSplit decides where the schema reference at the head of a <catalog
// object parent reference> ends. Its directory path is followed, n tokens
// ahead, by pairs pairs of a name and a solidus, then a token T. It returns how
// many of the pairs the directory path takes, and, for an absolute reference
// (absolute set), whether the reference is the bare solidus.
//
// T a name followed by another is the schema name, and the name after it is an
// object name or the caller's, unless reading's nameThen refuses the caller's
// name that leaves. Otherwise T is an object name or the caller's, or no name
// at all, which the caller then reports: the schema name is the last pair's,
// and that pair's solidus the optional one after the schema. With no pairs, an
// absolute reference is the bare solidus, and a relative one has T for its
// schema name, which leaves the caller no name.
func (p *parser) parentSplit(reading *parentReading, n, pairs int, absolute bool) (dirs int, root bool) {
	tail := n + 2*pairs
	switch {
	case p.identifierAhead(tail) && p.identifierAhead(tail+1) && reading.longerParent(p, tail+1):
		return pairs, false
	case pairs >= 1:
		return pairs - 1, false
	default:
		return 0, absolute
	}
}

// longerParent reports whether the longer parent may be taken when the schema
// name it would end with is followed, n tokens ahead, by a name: whether
// nameThen accepts the caller's name, which stands past the <object name>s and
// periods that open at n (objectNames). It looks past no more pairs than
// MaxPathLength allows, since the parse refuses a longer run at the bound
// (TestCreateGraphParentReadsNoFurtherThanTheBound).
func (r *parentReading) longerParent(p *parser, n int) bool {
	if r.nameThen == nil {
		return true
	}
	for objects := 0; objects <= p.cfg.maxPathLength && p.identifierAhead(n) && p.peekSymbol(n+1, "."); objects++ {
		n += 2
	}
	return r.nameThen(n)
}
