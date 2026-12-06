package parser

import (
	"slices"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PRED, bead gqlc-ie2fj.6.9: <search condition> and the predicates.
//
// The predicates are read by the expression engine (expr.go), since each but
// the keyword-opened ones starts with an operand the engine has already read
// by the time it sees what follows. So area PRED registers:
//
//   - a postfix rule at bpComparison for each predicate's second part: IS
//     [NOT] NULL, the value type, NORMALIZED, DIRECTED, LABELED or a colon,
//     SOURCE OF and DESTINATION OF. The comparison operators of <comparison
//     predicate> are the engine's own infix operators;
//   - a primary rule built at bpComparison for each predicate that opens at a
//     keyword: EXISTS, ALL_DIFFERENT, SAME and PROPERTY_EXISTS. Each is a
//     <predicate>, so it is no operand of + or of a comparison.
//
// The parse function of each predicate is the engine read at bpComparison,
// held to give that predicate's node, so a predicate has one tree whichever
// way it is reached.
//
// The engine admits an operand by the set of levels it may have been built at
// (postfixRule.operands): a <value expression primary> for most second parts,
// and setStringValueExpression, a concatenation or a primary, for the
// normalized predicate. Where ISO's operand is narrower than any set of
// levels, the rule checks it: an <element variable reference> operand
// (directed, labeled, source/destination) must be a
// *ast.BindingVariableReference, the node of a bare variable, not read in
// parentheses (isParenthesized): (a) IS DIRECTED is refused at IS (bd
// gqlc-ie2fj.6.9.1).

func init() {
	for _, r := range predPrimaryRules {
		registerPrimary(r)
	}
	for _, r := range predPostfixRules {
		registerPostfix(r)
	}
}

// predPrimaryRules are area PRED's primary rules: the predicates that open at
// a keyword. Every one is reserved, so none can be a variable.
var predPrimaryRules = []primaryRule{
	keywordPredicate("exists predicate", "EXISTS", (*parser).parseExistsPredicate),
	keywordPredicate("all_different predicate", "ALL_DIFFERENT", (*parser).parseAllDifferentPredicate),
	keywordPredicate("same predicate", "SAME", (*parser).parseSamePredicate),
	keywordPredicate("property_exists predicate", "PROPERTY_EXISTS", (*parser).parsePropertyExistsPredicate),
}

// keywordPredicate is the primary rule, built at bpComparison, of a predicate
// that opens at keyword and is read by parse.
func keywordPredicate[N ast.ValueExpression](production, keyword string, parse func(*parser) (N, error)) primaryRule {
	return primaryRule{
		production: production,
		level:      bpComparison,
		at:         func(p *parser) bool { return p.atKeyword(keyword) },
		parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
			e, err := widen[ast.ValueExpression](parse(p))
			return e, 0, err
		},
	}
}

// predPostfixRules are area PRED's postfix rules: the second parts of the
// predicates that follow an operand. They are told apart by the word after IS
// [NOT], which is none of BNUM's truth values.
var predPostfixRules = []postfixRule{
	secondPart("null predicate part 2", 0, isForm("NULL"), (*parser).parseNullPredicatePart2,
		func(pos ast.Pos, o ast.ValueExpression, part2 *ast.NullPredicatePart2) ast.ValueExpression {
			return &ast.NullPredicate{Pos: pos, Operand: o, Part2: part2}
		}),
	secondPart("value type predicate part 2", 0, isForm("TYPED", "::"), (*parser).parseValueTypePredicatePart2,
		func(pos ast.Pos, o ast.ValueExpression, part2 *ast.ValueTypePredicatePart2) ast.ValueExpression {
			return &ast.ValueTypePredicate{Pos: pos, Operand: o, Part2: part2}
		}),
	secondPart("normalized predicate part 2", setStringValueExpression, isForm(append([]string{"NORMALIZED"}, normalForms...)...),
		(*parser).parseNormalizedPredicatePart2,
		func(pos ast.Pos, o ast.ValueExpression, part2 *ast.NormalizedPredicatePart2) ast.ValueExpression {
			return &ast.NormalizedPredicate{Pos: pos, Operand: o, Part2: part2}
		}),
	elementSecondPart("directed predicate part 2", isForm("DIRECTED"), (*parser).parseDirectedPredicatePart2,
		func(pos ast.Pos, o ast.ValueExpression, part2 *ast.DirectedPredicatePart2) ast.ValueExpression {
			return &ast.DirectedPredicate{Pos: pos, Operand: o, Part2: part2}
		}),
	elementSecondPart("labeled predicate part 2", func(p *parser) bool { return p.atSymbol(":") || p.atIsForm("LABELED") },
		(*parser).parseLabeledPredicatePart2,
		func(pos ast.Pos, o ast.ValueExpression, part2 *ast.LabeledPredicatePart2) ast.ValueExpression {
			return &ast.LabeledPredicate{Pos: pos, Operand: o, Part2: part2}
		}),
	elementSecondPart("source predicate part 2", isForm("SOURCE"), (*parser).parseSourcePredicatePart2,
		func(pos ast.Pos, o ast.ValueExpression, part2 *ast.SourcePredicatePart2) ast.ValueExpression {
			return &ast.SourceDestinationPredicate{Pos: pos, Node: o, Source: part2}
		}),
	elementSecondPart("destination predicate part 2", isForm("DESTINATION"), (*parser).parseDestinationPredicatePart2,
		func(pos ast.Pos, o ast.ValueExpression, part2 *ast.DestinationPredicatePart2) ast.ValueExpression {
			return &ast.SourceDestinationPredicate{Pos: pos, Node: o, Destination: part2}
		}),
}

// secondPart is the postfix rule, at bpComparison, of a predicate whose second
// part opens where at says and is read by part2, after an operand in the set
// operands, whose zero value is a <value expression primary>; build makes the
// predicate's node, at the operand's first token (startOf).
func secondPart[P ast.Node](
	production string, operands operandSet, at func(*parser) bool,
	part2 func(*parser) (P, error), build func(ast.Pos, ast.ValueExpression, P) ast.ValueExpression,
) postfixRule {
	return postfixRule{
		production: production, bp: bpComparison, operands: operands, at: at,
		parse: func(p *parser, o ast.ValueExpression) (ast.ValueExpression, error) {
			n, err := part2(p)
			if err != nil {
				return nil, err
			}
			return build(p.startOf(o), o, n), nil
		},
	}
}

// elementSecondPart is secondPart for a predicate whose operand is an
// <element variable reference>, which elementVariableOperand holds it to.
func elementSecondPart[P ast.Node](
	production string, at func(*parser) bool,
	part2 func(*parser) (P, error), build func(ast.Pos, ast.ValueExpression, P) ast.ValueExpression,
) postfixRule {
	r := secondPart(production, 0, at, part2, build)
	read := r.parse
	r.parse = func(p *parser, o ast.ValueExpression) (ast.ValueExpression, error) {
		if err := p.elementVariableOperand(o); err != nil {
			return nil, err
		}
		return read(p, o)
	}
	return r
}

// isForm returns a postfix rule's at for a second part that opens with IS, an
// optional NOT, and one of words.
func isForm(words ...string) func(*parser) bool {
	return func(p *parser) bool { return p.atIsForm(words...) }
}

// normalForms are the words of a <normal form>, which area STR reads.
var normalForms = []string{"NFC", "NFD", "NFKC", "NFKD"}

// setPredicate is <predicate>: what the engine builds at the predicate level,
// a comparison or a predicate's node.
var setPredicate = levels(bpComparison)

// compOps are the spellings of a <comp op>.
var compOps = []string{"=", "<>", "<", ">", "<=", ">="}

// atIsForm reports whether IS, an optional NOT, and then one of words open at
// the current token. A word is a keyword, or a symbol such as ::.
func (p *parser) atIsForm(words ...string) bool {
	if !p.atKeyword("IS") {
		return false
	}
	n := 1
	if p.peekKeyword(1, "NOT") {
		n = 2
	}
	return slices.ContainsFunc(words, func(w string) bool { return p.peekKeyword(n, w) || p.peekSymbol(n, w) })
}

// isNot consumes IS and an optional NOT, and returns where IS stands and
// whether NOT followed.
func (p *parser) isNot() (ast.Pos, bool, error) {
	t, err := p.expectKeyword("IS")
	if err != nil {
		return ast.Pos{}, false, err
	}
	return t.pos, p.acceptKeyword("NOT"), nil
}

// elementVariableOperand refuses an operand that is not an <element variable
// reference>, at the second part that follows it, where the engine would have
// stopped had the rule not opened. A parenthesised variable, (a), gives the
// variable's node, but it is a <parenthesized value expression> and no element
// variable reference, so it is refused too (bd gqlc-ie2fj.6.9.1).
func (p *parser) elementVariableOperand(operand ast.ValueExpression) error {
	if _, ok := operand.(*ast.BindingVariableReference); !ok || p.isParenthesized(operand) {
		return p.unexpected()
	}
	return nil
}

// predicateAs reads a predicate as the engine reads it, in setPredicate, and
// holds it to be an N; part2 names what was wanted after the operand if it is
// another predicate.
func predicateAs[N ast.ValueExpression](p *parser, part2 string) (N, error) {
	var zero N
	e, err := p.expression(setPredicate)
	if err != nil {
		return zero, err
	}
	n, ok := e.(N)
	if !ok {
		return zero, p.unexpected(production(part2))
	}
	return n, nil
}

// parseSearchCondition parses a <search condition>, which is a <boolean value
// expression>. Areas PAT, QLIN, QRES and VEXP call it.
func (p *parser) parseSearchCondition() (ast.ValueExpression, error) {
	return p.parseBooleanValueExpression()
}

// parsePredicate parses a <predicate>: the engine read in setPredicate, so a
// comparison or one of the predicates' nodes. Area BNUM calls it.
func (p *parser) parsePredicate() (ast.ValueExpression, error) {
	return p.expression(setPredicate)
}

// parseComparisonPredicate parses a <comparison predicate>, as the
// BinaryExpression the engine builds for one.
func (p *parser) parseComparisonPredicate() (*ast.BinaryExpression, error) {
	left, err := p.parseComparisonPredicand()
	if err != nil {
		return nil, err
	}
	part2, err := p.parseComparisonPredicatePart2()
	if err != nil {
		return nil, err
	}
	return &ast.BinaryExpression{Pos: p.startOf(left), Operator: part2.Op.Operator, Left: left, Right: part2.Right}, nil
}

// parseComparisonPredicatePart2 parses a <comparison predicate part 2>. Area
// VEXP calls it.
func (p *parser) parseComparisonPredicatePart2() (*ast.ComparisonPredicatePart2, error) {
	op, err := p.parseCompOp()
	if err != nil {
		return nil, err
	}
	right, err := p.parseComparisonPredicand()
	if err != nil {
		return nil, err
	}
	return &ast.ComparisonPredicatePart2{Pos: op.Pos, Op: op, Right: right}, nil
}

// parseCompOp parses a <comp op>.
func (p *parser) parseCompOp() (*ast.CompOp, error) {
	t := p.tok()
	if t.kind != tokSymbol || !slices.Contains(compOps, t.text) {
		return nil, p.unexpected(production("comp op"))
	}
	p.next()
	return &ast.CompOp{Pos: t.pos, Operator: t.text}, nil
}

// parseComparisonPredicand parses a <comparison predicand>: a <common value
// expression> or a <boolean predicand>. Which is a matter of type, so it is
// the engine read in their union, setComparisonPredicand, which a predicate,
// NOT and the boolean operators are not in.
func (p *parser) parseComparisonPredicand() (ast.ValueExpression, error) {
	return p.expression(setComparisonPredicand)
}

// parseExistsPredicate parses an <exists predicate>.
func (p *parser) parseExistsPredicate() (*ast.ExistsPredicate, error) {
	t, err := p.expectKeyword("EXISTS")
	if err != nil {
		return nil, err
	}
	n := &ast.ExistsPredicate{Pos: t.pos}
	switch {
	case p.atSymbol("("):
		n.Parenthesized = true
		err = p.existsBody(n, "(", ")", p.atMatchStatement(1))
	case p.atSymbol("{") && p.existsBracesQuery():
		n.NestedQuerySpecification, err = p.parseNestedQuerySpecification()
	case p.atSymbol("{"):
		err = p.existsBody(n, "{", "}", p.atMatchStatement(1))
	default:
		err = p.unexpected(quoteSymbol("{"), quoteSymbol("("))
	}
	if err != nil {
		return nil, err
	}
	return n, nil
}

// existsBody reads a graph pattern or, if block, a match statement block
// into n, in the brackets open and closing.
func (p *parser) existsBody(n *ast.ExistsPredicate, open, closing string, block bool) error {
	if err := p.openBracket(open); err != nil {
		return err
	}
	var err error
	if block {
		n.MatchStatementBlock, err = p.parseMatchStatementBlock()
	} else {
		n.GraphPattern, err = p.parseGraphPattern()
	}
	if err != nil {
		return err
	}
	return p.closeBracket(closing)
}

// atMatchStatement reports whether a <match statement> opens at the token n
// places ahead: MATCH, or OPTIONAL. No <graph pattern> opens at either.
func (p *parser) atMatchStatement(n int) bool {
	return p.peekKeyword(n, "MATCH") || p.peekKeyword(n, "OPTIONAL")
}

// existsBracesQuery decides, at the left brace after EXISTS, between ISO's
// three alternatives that open with one: a graph pattern, a match statement
// block, and a nested query specification, whose <query specification> is a
// <procedure body>. ISO's BNF does not say how; this is gqlc's decision (bd
// gqlc-ie2fj.6.9), by looking ahead and consuming nothing:
//
//   - after the brace, a left brace, or a word that opens no graph pattern,
//     opens a procedure body, so it is a nested query specification. A graph
//     pattern opens at a bracket, an arc, a delimited path variable, a word
//     before = (a path variable), or a word of a match mode or path prefix
//     (graphPatternWords). Any other word opens a procedure body: a reserved
//     statement word, or a binding variable definition's GRAPH, TABLE,
//     PROPERTY GRAPH or BINDING TABLE, which are not reserved. GRAPH = (n)
//     stays a path variable declaration.
//   - MATCH or OPTIONAL opens both a match statement block and a procedure
//     body. A procedure body that opens with a match statement must go on to
//     a statement of another kind (a match statement block is the only
//     sequence of match statements ISO admits), and each such statement has a
//     reserved word of queryStatementWords at the brace's own depth, where no
//     match statement has one. So it is a nested query specification when one
//     stands at that depth before the closing brace, and a match statement
//     block otherwise.
//   - anything else is a graph pattern.
func (p *parser) existsBracesQuery() bool {
	first := p.peek(1)
	switch {
	case p.atMatchStatement(1):
		return p.queryStatementInBraces()
	case isSymbol(first, "{"):
		return true
	case first.kind != tokWord || p.peekSymbol(2, "="):
		return false
	}
	return !graphPatternWords[asciiUpper(first.text)]
}

// graphPatternWords are the words a <graph pattern> can open with other than
// a path variable: those of a <match mode> and a <path pattern prefix>.
var graphPatternWords = map[string]bool{
	"REPEATABLE": true, "DIFFERENT": true,
	"WALK": true, "TRAIL": true, "SIMPLE": true, "ACYCLIC": true,
	"ALL": true, "ANY": true, "SHORTEST": true,
}

// queryStatementWords are the reserved words that each statement other than a
// match statement has at its own depth, and that no match statement has at
// its: the result statements, the other query statements, the data-modifying
// statements, procedure calls, and the conjunctions and NEXT between
// statements. LET is not one, since a <let value expression> can stand in a
// match statement's WHERE.
var queryStatementWords = map[string]bool{
	"RETURN": true, "FINISH": true, "SELECT": true, "FILTER": true, "FOR": true,
	"ORDER": true, "OFFSET": true, "SKIP": true, "LIMIT": true, "CALL": true, "USE": true,
	"INSERT": true, "SET": true, "REMOVE": true, "DELETE": true, "DETACH": true, "NODETACH": true,
	"NEXT": true, "UNION": true, "EXCEPT": true, "INTERSECT": true, "OTHERWISE": true,
}

// queryStatementInBraces reports whether a word of queryStatementWords stands
// at the depth of the left brace at the current token, before the brace
// closes. It looks ahead and consumes nothing.
//
// A scan from one brace passes the brackets nested in it, and records the
// answer for each one it closes, or reaches the end of input in, in
// p.queryInBraces. A nested EXISTS then finds its answer there instead of
// reading its text again, so the look-ahead reads each token a bounded number
// of times however deep the nesting (bd gqlc-ie2fj.6.9.2;
// TestExistsLookaheadIsLinear). A scan that stops early, at a query word at
// the brace's own depth, has closed every bracket it opened, and the brackets
// after that word are read by their own scans, which start past it.
func (p *parser) queryStatementInBraces() bool {
	if found, ok := p.queryInBraces[p.tok().pos.Offset]; ok {
		return found
	}
	if p.queryInBraces == nil {
		p.queryInBraces = map[int]bool{}
	}
	s := braceScan{answers: p.queryInBraces}
	for n := 0; ; n++ {
		if found, done := s.step(p.peek(n)); done {
			return found
		}
	}
}

// braceScan is one scan of queryStatementInBraces's. open holds the brackets
// it has not yet closed, innermost last; answers is p.queryInBraces.
type braceScan struct {
	open    []scannedBracket
	answers map[int]bool
}

// scannedBracket is a bracket a braceScan has opened: its offset, and whether
// a query word has stood at its depth.
type scannedBracket struct {
	offset int
	found  bool
}

// step reads the scan's next token, t, and reports the answer for the scan's
// first bracket once it is known.
func (s *braceScan) step(t token) (found, done bool) {
	switch {
	case t.kind == tokEOF || t.kind == tokError:
		for _, b := range s.open {
			s.answers[b.offset] = b.found
		}
		return false, true
	case bracketDepth(t) == 1:
		s.open = append(s.open, scannedBracket{offset: t.pos.Offset})
		return false, false
	case len(s.open) == 0:
		return false, true
	case bracketDepth(t) == -1:
		b := s.open[len(s.open)-1]
		s.answers[b.offset] = b.found
		s.open = s.open[:len(s.open)-1]
		return false, len(s.open) == 0
	case t.kind == tokWord && queryStatementWords[asciiUpper(t.text)]:
		if len(s.open) == 1 {
			s.answers[s.open[0].offset] = true
			return true, true
		}
		s.open[len(s.open)-1].found = true
	}
	return false, false
}

// bracketDepth is the change in nesting t makes: 1 for a bracket that opens,
// -1 for one that closes, and 0 for any other token.
func bracketDepth(t token) int {
	switch {
	case t.kind != tokSymbol || !bracketTokens[t.text]:
		return 0
	case openingBrackets[t.text]:
		return 1
	}
	return -1
}

// openingBrackets are the bracketTokens that open; the rest close.
var openingBrackets = map[string]bool{
	"(": true, "[": true, "{": true,
	"-[": true, "~[": true, "<-[": true, "<~[": true,
	"-/": true, "~/": true, "<-/": true, "<~/": true,
}

// parseNullPredicate parses a <null predicate>.
func (p *parser) parseNullPredicate() (*ast.NullPredicate, error) {
	return predicateAs[*ast.NullPredicate](p, "null predicate part 2")
}

// parseNullPredicatePart2 parses a <null predicate part 2>. Area VEXP calls it.
func (p *parser) parseNullPredicatePart2() (*ast.NullPredicatePart2, error) {
	pos, not, err := p.isNot()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("NULL"); err != nil {
		return nil, err
	}
	return &ast.NullPredicatePart2{Pos: pos, Not: not}, nil
}

// parseValueTypePredicate parses a <value type predicate>.
func (p *parser) parseValueTypePredicate() (*ast.ValueTypePredicate, error) {
	return predicateAs[*ast.ValueTypePredicate](p, "value type predicate part 2")
}

// parseValueTypePredicatePart2 parses a <value type predicate part 2>. Area
// VEXP calls it.
func (p *parser) parseValueTypePredicatePart2() (*ast.ValueTypePredicatePart2, error) {
	pos, not, err := p.isNot()
	if err != nil {
		return nil, err
	}
	typed, err := p.parseTyped()
	if err != nil {
		return nil, err
	}
	vt, err := p.parseValueType()
	if err != nil {
		return nil, err
	}
	return &ast.ValueTypePredicatePart2{Pos: pos, Not: not, Typed: typed, Type: vt}, nil
}

// parseNormalizedPredicate parses a <normalized predicate>.
func (p *parser) parseNormalizedPredicate() (*ast.NormalizedPredicate, error) {
	return predicateAs[*ast.NormalizedPredicate](p, "normalized predicate part 2")
}

// parseNormalizedPredicatePart2 parses a <normalized predicate part 2>. Area
// VEXP calls it.
func (p *parser) parseNormalizedPredicatePart2() (*ast.NormalizedPredicatePart2, error) {
	pos, not, err := p.isNot()
	if err != nil {
		return nil, err
	}
	n := &ast.NormalizedPredicatePart2{Pos: pos, Not: not}
	if slices.ContainsFunc(normalForms, p.atKeyword) {
		if n.NormalForm, err = p.parseNormalForm(); err != nil {
			return nil, err
		}
	} else if !p.atKeyword("NORMALIZED") {
		return nil, p.unexpected(production("normal form"), "NORMALIZED")
	}
	if _, err := p.expectKeyword("NORMALIZED"); err != nil {
		return nil, err
	}
	return n, nil
}

// parseDirectedPredicate parses a <directed predicate>.
func (p *parser) parseDirectedPredicate() (*ast.DirectedPredicate, error) {
	return predicateAs[*ast.DirectedPredicate](p, "directed predicate part 2")
}

// parseDirectedPredicatePart2 parses a <directed predicate part 2>. Area VEXP
// calls it.
func (p *parser) parseDirectedPredicatePart2() (*ast.DirectedPredicatePart2, error) {
	pos, not, err := p.isNot()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("DIRECTED"); err != nil {
		return nil, err
	}
	return &ast.DirectedPredicatePart2{Pos: pos, Not: not}, nil
}

// parseLabeledPredicate parses a <labeled predicate>.
func (p *parser) parseLabeledPredicate() (*ast.LabeledPredicate, error) {
	return predicateAs[*ast.LabeledPredicate](p, "labeled predicate part 2")
}

// parseLabeledPredicatePart2 parses a <labeled predicate part 2>. Area VEXP
// calls it.
func (p *parser) parseLabeledPredicatePart2() (*ast.LabeledPredicatePart2, error) {
	is, err := p.parseIsLabeledOrColon()
	if err != nil {
		return nil, err
	}
	label, err := p.parseLabelExpression()
	if err != nil {
		return nil, err
	}
	return &ast.LabeledPredicatePart2{Pos: is.Pos, IsLabeledOrColon: is, Label: label}, nil
}

// parseIsLabeledOrColon parses an <is labeled or colon>.
func (p *parser) parseIsLabeledOrColon() (*ast.IsLabeledOrColon, error) {
	if p.atSymbol(":") {
		return &ast.IsLabeledOrColon{Pos: p.next().pos, Colon: true}, nil
	}
	if !p.atKeyword("IS") {
		return nil, p.unexpected("IS", quoteSymbol(":"))
	}
	pos, not, err := p.isNot()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword("LABELED"); err != nil {
		return nil, err
	}
	return &ast.IsLabeledOrColon{Pos: pos, Not: not}, nil
}

// parseSourceDestinationPredicate parses a <source/destination predicate>.
func (p *parser) parseSourceDestinationPredicate() (*ast.SourceDestinationPredicate, error) {
	return predicateAs[*ast.SourceDestinationPredicate](p, "source predicate part 2")
}

// parseNodeReference parses a <node reference>, an <element variable
// reference>.
func (p *parser) parseNodeReference() (*ast.ElementVariableReference, error) {
	return p.parseElementVariableReference()
}

// parseEdgeReference parses an <edge reference>, an <element variable
// reference>.
func (p *parser) parseEdgeReference() (*ast.ElementVariableReference, error) {
	return p.parseElementVariableReference()
}

// parseSourcePredicatePart2 parses a <source predicate part 2>. Area VEXP
// calls it.
func (p *parser) parseSourcePredicatePart2() (*ast.SourcePredicatePart2, error) {
	pos, not, edge, err := p.endpointOf("SOURCE")
	if err != nil {
		return nil, err
	}
	return &ast.SourcePredicatePart2{Pos: pos, Not: not, Edge: edge}, nil
}

// parseDestinationPredicatePart2 parses a <destination predicate part 2>.
// Area VEXP calls it.
func (p *parser) parseDestinationPredicatePart2() (*ast.DestinationPredicatePart2, error) {
	pos, not, edge, err := p.endpointOf("DESTINATION")
	if err != nil {
		return nil, err
	}
	return &ast.DestinationPredicatePart2{Pos: pos, Not: not, Edge: edge}, nil
}

// endpointOf reads IS [NOT] endpoint OF <edge reference>, the body of both a
// source and a destination predicate's second part.
func (p *parser) endpointOf(endpoint string) (ast.Pos, bool, *ast.ElementVariableReference, error) {
	pos, not, err := p.isNot()
	if err != nil {
		return ast.Pos{}, false, nil, err
	}
	if _, err := p.expectKeywords(endpoint, "OF"); err != nil {
		return ast.Pos{}, false, nil, err
	}
	edge, err := p.parseEdgeReference()
	if err != nil {
		return ast.Pos{}, false, nil, err
	}
	return pos, not, edge, nil
}

// parseAllDifferentPredicate parses an <all_different predicate>.
func (p *parser) parseAllDifferentPredicate() (*ast.AllDifferentPredicate, error) {
	pos, refs, err := p.referenceList("ALL_DIFFERENT")
	if err != nil {
		return nil, err
	}
	return &ast.AllDifferentPredicate{Pos: pos, References: refs}, nil
}

// parseSamePredicate parses a <same predicate>.
func (p *parser) parseSamePredicate() (*ast.SamePredicate, error) {
	pos, refs, err := p.referenceList("SAME")
	if err != nil {
		return nil, err
	}
	return &ast.SamePredicate{Pos: pos, References: refs}, nil
}

// referenceList reads keyword and, in parentheses, two or more element
// variable references separated by commas: the body of both the
// all_different and the same predicate.
func (p *parser) referenceList(keyword string) (ast.Pos, []*ast.ElementVariableReference, error) {
	t, err := p.expectKeyword(keyword)
	if err != nil {
		return ast.Pos{}, nil, err
	}
	if err := p.openBracket("("); err != nil {
		return ast.Pos{}, nil, err
	}
	var refs []*ast.ElementVariableReference
	for len(refs) < 2 || p.atSymbol(",") {
		if len(refs) > 0 {
			if _, err := p.expectSymbol(","); err != nil {
				return ast.Pos{}, nil, err
			}
		}
		ref, err := p.parseElementVariableReference()
		if err != nil {
			return ast.Pos{}, nil, err
		}
		refs = append(refs, ref)
	}
	if !p.atSymbol(")") {
		// Past two references a comma may follow as well as the bracket.
		return ast.Pos{}, nil, p.unexpected(quoteSymbol(","), quoteSymbol(")"))
	}
	if err := p.closeBracket(")"); err != nil {
		return ast.Pos{}, nil, err
	}
	return t.pos, refs, nil
}

// parsePropertyExistsPredicate parses a <property_exists predicate>.
func (p *parser) parsePropertyExistsPredicate() (*ast.PropertyExistsPredicate, error) {
	t, err := p.expectKeyword("PROPERTY_EXISTS")
	if err != nil {
		return nil, err
	}
	if err := p.openBracket("("); err != nil {
		return nil, err
	}
	ref, err := p.parseElementVariableReference()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectSymbol(","); err != nil {
		return nil, err
	}
	name, err := p.parsePropertyName()
	if err != nil {
		return nil, err
	}
	if err := p.closeBracket(")"); err != nil {
		return nil, err
	}
	return &ast.PropertyExistsPredicate{Pos: t.pos, Reference: ref, Property: name}, nil
}
