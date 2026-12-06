// Package parser is gqlc's hand-written lexer and recursive-descent parser for
// ISO/IEC 39075 GQL, transcribed from ISO's BNF (ADR 0052). It turns text into
// an internal/gql/ast tree and applies no gqlc policy: whether gqlc supports
// what it parsed is the schema layer's question.
//
// It targets the whole grammar: all 814 productions of ISO's BNF, listed in
// internal/gql/isobnf. Graph-type DDL, the 200 productions of
// internal/schema/gql/isobnf.DDLClosure, is the subset the schema layer needs
// first.
//
// ParseProgram is the only entry point. It parses one <GQL-program>, and a
// schema file is one too: its graph type statements are catalog-modifying
// statements in it, so the DDL path is the program path, and the schema layer
// reads them off the tree. Entry points are added one per grammar root as
// consumers need them.
//
// # Errors
//
// A parse stops at its first error, which is the first in source order:
//
//   - *SyntaxError for input that is not GQL, at an exact line and column. Its
//     Err may carry a sentinel: ErrIdentifierEscape, ErrNoEscapeIdentifier,
//     ErrTooDeep, ErrPathTooLong.
//   - ErrUnimplemented for input that reaches an ISO production whose parse
//     function is not written yet, naming the production.
//
// # Parse functions
//
// Each production is a method of parser named parse and then the production's
// name, each word capitalised and the spaces, hyphens, solidi and underscores
// dropped, with id spelled ID: <create graph type statement> is
// parseCreateGraphTypeStatement, <GQL-program> is parseGQLProgram, <element_id
// function> is parseElementIDFunction. The name is the contract the production
// gate checks, so no other method may start with parse. A parse function starts
// at the current token, consumes exactly its production, and returns its node,
// or nil and an error. A function returning a sealed interface returns another
// parse function's concrete result through widen, never directly, or a failed
// parse would return a non-nil interface holding a nil pointer.
//
// The shared machinery is area F's, and every area uses it rather than its own:
//
//   - the cursor (parser.go): tok, peek(n), pos, next, atEOF;
//   - keywords and symbols (parser.go, keywords.go): atKeyword, peekKeyword,
//     acceptKeyword, expectKeyword, expectKeywords for a run such as NOT NULL,
//     and the same for symbols. A keyword is written in upper case and matches
//     in any case. A keyword is never a token kind of its own: isReserved says
//     whether a word may be a name;
//   - errors (parser.go, errors.go): unexpected(expected...) for a *SyntaxError
//     at the current token, unexpectedAhead for one at a token looked at ahead,
//     with production(name) and quoteSymbol(sym) to spell what was expected;
//     unimplemented(name) for an ErrUnimplemented;
//   - names and variables (names.go): parseIdentifier, parseRegularIdentifier,
//     the name wrappers (parseGraphTypeName, parseLabelName, parseGraphName and
//     the rest), the variables (parseBindingVariable, parseElementVariable and
//     the rest), parseGeneralParameterReference, parseUnsignedInteger,
//     parseImplies, atIdentifier, atImplies;
//   - value expressions (expr.go): see below.
//
// The lexer (lexer.go) reads every token of the grammar: words, delimited
// sequences, parameters, every ISO symbol, integers, and the other numeric,
// character string and byte string literals. Where a literal ends it learns
// from scanning functions in area LIT's file (lit.go); area LIT reads a
// literal's structure from the token's text. A <no escape> before any quote
// lexes, @"a" as well as @'a': the token says so, and the identifier
// productions refuse one (ErrNoEscapeIdentifier).
//
// Lexical errors reach the parse when the parser arrives at them: the cursor
// then reports end of input, so the running production fails and ParseProgram
// returns the lexical error in place of that failure.
//
// The bounds are the productions' to apply, because only a production knows
// what a token is. A production that opens a bracket opens it with
// openBracket and closes it with closeBracket, which count it towards
// MaxDepth, and recursion the grammar opens without a bracket counts itself
// with descend and ascend. A path production starts a pathRun and passes it
// each separator it consumes, which counts towards MaxPathLength. The cursor
// counts nothing: < is a comparison as often as a bracket, and / a division as
// often as a separator (review findings 1 and 2, PR #3187).
//
// The cursor enforces the half of that it can see: next, and so expectSymbol
// and acceptSymbol, refuses a bracket token with a panic, so ( ) [ ] { } and
// the arc and simplified-path delimiters (-[ ]-> -/ /-> and the rest,
// bracketTokens) are consumed by openBracket and closeBracket alone, and every
// one counts towards MaxDepth, however the production found it (bd
// gqlc-ie2fj.2.15). Under next sits consume, which takes any token; the gate
// refuses a call to it, or a write to the token buffer, outside parser.go. And
// ascend panics rather than take the depth below 0, which would buy nesting
// past MaxDepth (bd gqlc-ie2fj.2.17).
//
// The cursor cannot hold < and > the same way, since they are comparison
// operators as often as brackets: a production that takes one as a bracket,
// such as the angle brackets of a list type, counts it with descend and
// ascend, and nothing at run time holds it to that. A < or > that nests
// nothing, as in a <simplified direction override>, is consumed with
// acceptStandalone, parser.go's helper, which refuses every bracket token (bd
// gqlc-ie2fj.2.16). A lint in the gate gives early warning for both: outside
// parser.go, a bracket or < > passed to expectSymbol or acceptSymbol, a
// bracket passed to acceptStandalone, a symbol given to expectSymbol or
// acceptSymbol that is not a literal, or a function, or a function literal,
// that tests for one and consumes with next without openBracket, closeBracket
// or descend fails the gate. The lint misses a test made in another function,
// a test of the token's text, a bracket named by a constant, and a descend
// elsewhere in the same function (review round 3; a floor, not a census), so
// for < and > it is a check, not a guarantee.
//
// Tests use testProduction (helpers_test.go): a table of source text and
// either the golden tree, as ast.Dump prints it, or the exact error text, whose
// line:col pins the position. A row may expect its own area's ErrUnimplemented
// but not another area's, which would go red when that area lands. A row whose
// parse runs on into another area sets pending, naming the stops it reaches
// when written, at their positions, and states its eventual result. While
// nothing pending names has landed the parse must stop at one of them; once
// one has, it may stop at any stub still absent further along, another area's
// or back in its own, since that is decided by code its author did not write;
// it never passes by stopping at a landed stub (productionCase). So a landing
// in any order moves a row's stop further along its chain or to its eventual
// result, and either is accepted with no edit to the row, provided the areas
// on its path parse what ISO says, which is what the eventual result states.
//
// # Value expressions
//
// ISO spells each operator level of a value expression as a left-recursive
// production, which recursive descent cannot follow. expr.go reads them by
// precedence climbing instead, by binding power, loosest first: OR XOR, AND,
// NOT, the truth test, the predicates (comparison and the IS forms), ||, infix
// + -, * /, the signs, and postfix forms such as a property reference. The
// engine owns the operators and builds ast.BinaryExpression and
// ast.UnaryExpression for them.
//
// Binding power decides grouping; it does not decide what is valid, because
// ISO's operand rules are not monotone in it. A <boolean primary> is a
// predicate or a primary but not a sum, though + binds more tightly than any
// predicate, and the right operand of || is a primary, not a term. So every
// operand of an operator or postfix form is checked against an operandSet:
// the set of levels it may have been built at, transcribed from the ISO
// production the operand is (setBooleanPrimary, setTerm,
// setStringValueExpression and so on in expr.go). NOT a + b, a + b AND c, a ||
// b IS TRUE, a || b + c, a * b || c and NOT (a + b) are therefore errors,
// while NOT a = b, a + b = c AND d and (a + b) IS NULL are not. A left operand outside its set
// is refused at the operator; a right operand at the token after it, where an
// operator that would have brought it into its set, such as the comparison of
// NOT a + b = c, was wanted. The engine does not see operand types, so where
// one operator serves several families, as + serves the numeric, datetime and
// duration ones, its set is the union over them; a type error such as a
// string added to a number is left to resolution.
//
// The primaries and the postfix forms belong to the expression areas. An area
// adds one by calling registerPrimary or registerPostfix from an init function
// in its own source file, naming the ISO production it reads, so no list is
// shared between areas. A postfix form states its operands by naming a set;
// left zero, it takes the set ISO gives most forms at its level, a <boolean
// primary> for the truth test and a <value expression primary> for a
// predicate's second part or a postfix primary. A primary states the level it
// is built at; left zero, it is a primary. A predicate that opens with a
// keyword, such as <exists predicate>, is registered as a primary at
// bpComparison, so the engine offers it only where a <boolean primary> may
// stand, and x = EXISTS {...} is refused at EXISTS. A function ISO makes a
// primary of its type, such as <fold> or <absolute value expression>, but not
// a <value expression primary>, is registered at bpValueFunction, so UPPER(a)
// IS NULL is refused at IS. A primary's parse function
// returns the level it built, zero for its rule's: the one that returns
// another is the parenthesized expression, a single rule for both
// <parenthesized value expression> and <parenthesized boolean value
// expression> since both open at (, which reads its inside with expressionAt
// and returns parenthesizedLevel of the level there. So (a = b) is a <boolean
// predicand> and (a + b) only a <value expression primary>. Rules must not
// overlap: the first that matches is taken. A primary that opens at any token
// of a class, as <binding variable reference> opens at any word that is not
// reserved, is registered as a fallback, tried only once every other rule has
// declined. An area's production at one level, such as
// <numeric value expression>, is expression of that production's set,
// expression(setNumericValueExpression); a whole <value expression> is
// expression(setValueExpression). A primary that nests, such as a
// parenthesised expression, counts its bracket with openBracket.
//
// # Areas
//
// The parser is written in areas, one bead each under epic gqlc-ie2fj, and the
// areas land in any order. testdata/partition.tsv says which area owns each of
// the 814 productions. Each area owns one source file and one test file here,
// named after it in lower case (stmt.go and stmt_test.go for area STMT), and
// the file of the same name in internal/gql/ast, and edits nothing else. Area F, the foundation, owns the shared machinery:
//
//	area   bead              area   bead              area   bead
//	F      gqlc-ie2fj.2.1    PROG   gqlc-ie2fj.6.1    PRED   gqlc-ie2fj.6.9
//	STMT   gqlc-ie2fj.2.2    PROC   gqlc-ie2fj.6.2    VEXP   gqlc-ie2fj.6.10
//	NEST   gqlc-ie2fj.2.2    CAT    gqlc-ie2fj.6.3    AGGL   gqlc-ie2fj.6.11
//	REF    gqlc-ie2fj.2.3    DML    gqlc-ie2fj.6.4    BNUM   gqlc-ie2fj.6.12
//	NODE   gqlc-ie2fj.2.4    QLIN   gqlc-ie2fj.6.5    STR    gqlc-ie2fj.6.13
//	EDGE   gqlc-ie2fj.2.5    QRES   gqlc-ie2fj.6.6    TEMP   gqlc-ie2fj.6.14
//	LABEL  gqlc-ie2fj.2.6    PAT    gqlc-ie2fj.6.7    LIT    gqlc-ie2fj.6.15
//	VPRE   gqlc-ie2fj.2.7    LBLQ   gqlc-ie2fj.6.8
//	VCON   gqlc-ie2fj.2.8
//
// Area F's files are doc.go, errors.go, expr.go, keywords.go, lexer.go,
// names.go, options.go, parser.go and readings.go, with foundation_test.go and
// the other test files that are not an area's.
//
// The foundation laid every area's files down as stubs, generated from ISO's
// BNF and the partition. A stub parse function exists for each production that
// another area calls, and returns ErrUnimplemented; an area calls another's
// productions through those functions, and they start working when that area
// lands. The program path, <GQL-program> down to the dispatch between
// catalog-modifying, data-modifying and query statements, is written already,
// in the files of the areas that own it (PROG, PROC, CAT, QRES); those areas
// replace its stubs, not its structure.
//
// # The ISO production gate
//
// The gate (gate_test.go) measures the parser against all 814 productions, as
// ADR 0014 does for the ANTLR grammar, and also reports how many of the
// graph-type DDL closure are absent. It is built so that no two areas ever edit
// the same line:
//
//   - Who owns what is testdata/partition.tsv, which names every production
//     once. No area edits it.
//   - Each area registers itself from an init function in its own test file:
//     its name, bead, source files and absent-count ratchet. The registered
//     areas must be exactly the partition's.
//   - Whether a production is implemented is derived from the source, not
//     declared: it is implemented when its parse function exists and no source
//     file calls unimplemented with its name. Area F's lexical productions count
//     as implemented by the lexer when lexicalProductions in lexer_test.go has a
//     case for them.
//   - A production whose text lies inside one token, such as <exponent> or
//     <escaped tab>, is implemented as a lexical function, a plain function or
//     lexer method rather than a parse method. It counts when registered with
//     registerLexical from an init function in its owner's source file, naming
//     the function, which lives in the owner's source or in area F's, and a
//     Test function that pins it (readings.go). F's unescape decodes every
//     <escaped character>, for identifiers and strings alike: area LIT
//     registers its escape productions against it rather than writing a second
//     decoder. Area F's own token productions count through lexicalProductions
//     in lexer_test.go instead.
//   - The 23 productions whose ISO body defers to the Syntax Rules
//     (isobnf.ProseOnly), prose gqlc has not bought, count differently: one is
//     implemented when its reading, gqlc's own decision (ADR 0049), is
//     registered with registerReadings from an init function in its owner's
//     source file, states the decision, and names a Test function that pins it
//     (readings.go). A parse function alone does not count for one.
//   - Each area's ratchet is the count of its productions that are not
//     implemented, and the gate requires it to be exact. So when an area writes
//     a production, the gate fails until the area lowers its own ratchet, in its
//     own test file, and it prints the new count and what is still absent. The
//     ratchets head to zero.
//   - A parse function must live in a source file of the area that owns its
//     production, and a name passed to unimplemented must be a production the
//     calling file's area owns. To reach another area's production, call its
//     parse function, which reports itself unimplemented until written.
//
// The gate's rules are one function, checkGate, and TestGateRules gives each
// rule a synthetic violator, so none can pass over nothing.
//
// To fill in an area: replace the stubs in its source file, add a parse
// function per production, register its expression rules, readings and
// lexical functions if it has any, add its tests to its test file, run the
// gate, and set the ratchet to the count the gate prints.
package parser
