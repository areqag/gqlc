# A hand-written ISO GQL parser replaces the ANTLR GQL grammar

gqlc parses ISO GQL with its own hand-written lexer and recursive-descent
parser, in `internal/gql/ast` and `internal/gql/parser`, built from ISO's free
BNF. It replaces the vendored community ANTLR grammar
(`internal/grammar/gql/GQL.g4`). Its only consumer today is the schema parser,
`internal/schema/gql`. The parser covers all of ISO GQL, every one of the 814
productions in ISO's BNF, so that a GQL query consumer can be added later
without growing the parser first.

Written 2026-12-05 on the owner's ruling, under epic `gqlc-ie2fj`. Amended
2026-12-06, before merge, when the owner widened the scope from the
graph-type DDL productions to the whole grammar. The cutover (phase 3) landed
under `gqlc-ie2fj.4`: `internal/gql/parser` is the only GQL pipeline, and the
ANTLR GQL half phase 3 names is deleted.

## Context

What ANTLR costs here can be read off the tree as of `62abf5d7`:

- **Memory.** Without a bound, the ANTLR prediction DFA keeps every state that
  distinct nested inputs build: 1500 unclosed 110-deep property types parsed in
  one process grew it to 12 GB (measured 2026-12-05 at `6aba78d8`, bd
  `gqlc-jjot2.49`). `internal/grammar/dfacache` now caps it at 4096 states.
- **Time.** In `GQL.g4`, query, expression and session rules cost about 0.1 to
  0.4 ms a token in prediction (bd `gqlc-jjot2.34`, `.35`, `.37`). So the schema
  parser refuses, statement by statement, everything that reaches them
  (`ErrUnsupportedStatement`). That refusal also takes `CREATE GRAPH`'s
  `AS COPY OF <graph expression>`.
- **Bounds checked from outside.** `nesting` and `pathrun` scan the lexed tokens
  before the parser runs, so that the parser never sees the input that would
  blow it up.
- **Ambiguity settled by rule order.** `connectorPointingRight` and
  `connectorUndirected` both accept `TO`. ANTLR takes the first alternative, so
  `CONNECTING (a TO b)` always parses as directed. ISO settles that overlap in
  prose (`internal/grammar/gql/SOURCE.md`, adaptation 2).
- **Provenance.** `GQL.g4` is a community transcription, and nothing records
  how it was made or checked (`SOURCE.md`). The normative artefact, ISO's
  814-production BNF, is free, and the names of the 200 productions reachable
  from graph-type DDL are already vendored in `internal/schema/gql/isobnf`
  (ADR 0014).

A recursive-descent parser has none of these failure shapes. Its memory is
bounded by the input, its time is linear in the input, its bounds are ordinary
errors raised where the depth is reached, and each ambiguity is a line of code
someone can read and test.

## Decision

### 1. Two layers. Only the lower one knows ISO, and only the upper one knows gqlc

**`internal/gql/parser` turns text into a syntax tree.**

```go
func ParseProgram(src []byte, opts ...Option) (*ast.Program, error)

func MaxDepth(n int) Option      // replaces the nesting pre-scan
func MaxPathLength(n int) Option // replaces the pathrun pre-scan
```

- A syntax error is a `*SyntaxError{Pos, Found, Expected}`. Several can be
  joined into one error.
- A production that is recognised but not written yet fails as
  `ErrUnimplemented{Production}`, naming the ISO production. That keeps an
  unwritten construct distinguishable from malformed input while the parser
  grows.
- Lexical identifier errors belong to the parser: escape decoding
  (`ErrIdentifierEscape`) and the `@`-prefixed no-escape form
  (`ErrNoEscapeIdentifier`).
- `ParseProgram` parses ISO's `<GQL-program>`. The schema consumer reaches the
  graph-type DDL statements through it. Further entry points (one per grammar
  root) are added only where a consumer needs a root other than a program.

**`internal/gql/ast` holds the syntax tree.** Nodes are shaped after ISO
productions, every node carries its source position, and alternatives are
sealed interfaces, the pattern `internal/query` already uses.

**The parser applies no gqlc policy.** Undirected edges, `LIKE`, `COPY OF` and
`PATH` value types all parse into the tree. Refusing them is the schema layer's
job, under the sentinels it already has. A change of gqlc policy therefore
never touches the parser, and adding a syntax production never changes what
gqlc accepts.

**`internal/schema/gql` lowers the tree into `schema.Schema`.** `schema.Parser`,
`gql.New()` and the `Loader` keep their signatures and their sentinels.
`listener.go` is replaced by a walk over the tree. Whether a delimited
identifier that decodes to nothing is an error (`ErrEmptyIdentifier`) stays here,
because it depends on gqlc's convention that an empty name means an absent one.

### 2. The source of truth is ISO's BNF, not `GQL.g4`

Each parse function is named after the ISO production it implements. A gate
cross-checks the implemented names against all 814 production names of the
artefact, vendored as names only and derived mechanically, the way
`isobnf/productions.go` derives the 200 productions reachable from graph-type
DDL. It holds the count of absent ones to a ratchet, as ADR 0014 does, and the
ratchet runs down to zero. The 200-production DDL closure stays as the subset
the schema parity work (phase 2) is measured on.

What the gate counts as implemented:

- A production is implemented when a parse function, or a lexer rule for the
  token-level productions (single characters, operators, keywords, comments,
  whitespace), is named for it and registered with the gate.
- A stub that only returns `ErrUnimplemented` is not implemented. The gate
  counts it as absent.
- 23 of the 814 productions have syntax the free BNF does not fully give.
  Their bodies end in, or consist only of, "See the Syntax Rules", which are
  in the paid text whose purchase `gqlc-lir` declined on 2026-07-27, as ADR
  0049 records. Examples are `<identifier start>`,
  `<whitespace>`, `<SQL-datetime literal>` and `<external object reference>`.
  Each is implemented the ADR 0049 way: gqlc's reading is written down as a
  listed decision beside its code and pinned by a test. That row is what the
  gate counts.

### 3. UUID and VECTOR are accepted by default

Both are gqlc extensions with no ISO production (ADR 0047, ADR 0051). Both stay
non-reserved, and the tree marks them as extensions so a consumer can tell
them apart from ISO types. No option is needed to enable them: the corpus
already treats them as ordinary input (owner, 2026-12-05).

### 4. Phasing

1. **Scaffold** (`gqlc-ie2fj.2`): the lexer, the tree, and parse functions for
   the DDL productions. The lexer, the tree's node families, the entry point
   and the expression parser's precedence structure are built for the whole
   grammar from the start, and the lexer owns every token-level production of
   the 814, query side included.

   **Query side** (`gqlc-ie2fj.6`), required, in parallel with the DDL
   productions once the scaffold's foundation has landed: every other
   production outside the DDL closure, split by ISO clause (programs, sessions
   and transactions; procedures and statements; catalogue statements;
   data-modifying statements; queries; graph patterns; value expressions and
   predicates; literals).
2. **Parity** (`gqlc-ie2fj.3`): the schema lowering runs on the tree, behind a
   switch. A temporary test runs both pipelines and requires them to agree.
3. **Cutover** (`gqlc-ie2fj.4`): the new pipeline becomes the only one.
   `internal/grammar/gql`, the GQL tables in `lexfold`, and the GQL-only
   pre-scans and refusals in `schema/gql/parser.go` are deleted. `dfacache`,
   `lexonce`, `nesting` and the Cypher half of `lexfold` stay, because
   `internal/query/cypher` imports them.
4. **Hardening** (`gqlc-ie2fj.5`), in parallel with phases 2 and 3 once the
   scaffold has landed: fuzzing, resource bounds, and printer round-trips.

The schema lowering stays the only consumer. Cypher keeps its ANTLR grammar.
This ADR does not touch it.

## Testing

1. **Per-production unit tests.** Input text, and either a golden tree or an
   error at an exact line and column.
2. **The ISO production gate**, as in decision 2.
3. **Parity.** The existing corpus (`test/data/schema/gql/{corpus,valid,invalid}`,
   plus the resolver schemas) must give the same `schema.Schema`, or the same
   sentinel, through the new pipeline. That is `TestCorpusOutcomes`,
   `TestSentinelReachability` and the parser suite, unchanged. This is the gate
   for cutover.
4. **Differential testing, for the migration only.** Both pipelines run over
   every corpus file and over the `FuzzGQLParse` and `FuzzGQLLoad` corpora, and
   must agree on accept or reject and on the result. Each disagreement is
   triaged as either a recorded ANTLR defect or a fix to the new parser. The
   test is deleted at cutover.
5. **Fuzzing.** Properties: no panic, bounded time, bounded memory. Every input
   that blew up ANTLR (the `gqlc-jjot2` children) becomes a fixed regression
   row. An AST printer gives a print, re-parse, compare-equal property, and
   `rapid` generates valid programs from the grammar.
6. **Resource bounds.** A benchmark shows parse time is linear in input size,
   and `MaxDepth` and `MaxPathLength` fail with an error at the exact position.
7. **Mutation testing** on the parser and the lowering, under the repository's
   mutation rules (`docs/mutation/README.md`).

With no consumer, the query side is verified by items 1, 2 (the 814-production
ratchet at zero), 5 and 6, plus accept tests drawn from published GQL samples
where their licence allows vendoring them.

## Considered options

**Fix `GQL.g4` in place.** Rejected. The time and memory costs come from ANTLR's
adaptive prediction over this grammar, not from any one rule. The
local-modification discipline in `SOURCE.md` was designed to keep the vendored
file close to upstream, not to support a rewrite.

**Generate a parser from ISO's BNF.** Rejected. The BNF leaves ambiguities to
prose Syntax Rules, so a generator would bring back the ordered-choice problem
above. The licence boundary `isobnf/SOURCE.md` draws (names vendored, bodies
not) would also have to move.

**One package for the tree and the parser.** Rejected. The tree is what the
schema lowering, and later a query lowering, depend on. The parser is just one
thing that builds it. The split follows `go/ast` and `go/parser`.

**Parser applies gqlc's refusals.** Rejected. It would mix two reasons to
change in one package. It would also make "is this valid ISO GQL" impossible to
ask of the parser, and that is the question the production gate and the fuzz
properties depend on.

## Consequences

- When the cutover lands, the GQL half of the ANTLR toolchain leaves the tree.
  ANTLR stays as a dependency for Cypher.
- The `GQL.g4`-denominator coverage gate (ADR 0014's "both are kept") loses its
  subject at cutover and is removed with it. The ISO-denominator gate stays.
- Statements the schema parser now refuses for cost reasons
  (`ErrUnsupportedStatement`) become cheap to parse. Whether gqlc then supports
  any of them is a separate decision, not one this ADR makes. The graph type
  source refusals are not cost refusals and do not move: `LIKE` stays refused
  under `ErrLikeGraphSource` for the semantic reason ADR 0016 records, and
  `COPY OF` stays a `Parse` refusal resolved by the `Loader` (ADR 0034). After
  the cutover both parse into the tree: the schema layer refuses `LIKE`, and
  only its `Parse` refuses `COPY OF`.

## Falsifiers

This ADR is wrong if any of these is observed:

- The parity corpus cannot be made to agree without changing a sentinel or a
  `schema.Schema` that callers depend on.
- An input makes the new parser use time or memory that grows faster than
  linearly in the input, short of `MaxDepth` or `MaxPathLength`.
- A construct parsed under `internal/gql/parser` needs gqlc policy in order to
  produce a tree.
