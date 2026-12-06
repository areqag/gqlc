// Package ast is the syntax tree of ISO/IEC 39075 GQL, as internal/gql/parser
// builds it (ADR 0052).
//
// # Shape
//
// Nodes are shaped after ISO productions and named after them: the node for
// <create graph type statement> is CreateGraphTypeStatement. Every node embeds
// Pos, the position of its first token, so every node satisfies Node.
//
// A production whose body is a choice between alternatives is a sealed
// interface: an interface with an unexported marker method, satisfied only by
// the node types of its alternatives, in this package. That is the pattern
// internal/query uses for its sums. A production that is a sequence is a
// struct. Nodes are built and held as pointers.
//
// The tree records what the source says and nothing about whether gqlc
// supports it. Undirected edges, LIKE, COPY OF and PATH value types are ordinary
// nodes here; refusing them is the schema layer's job (ADR 0052 decision 1).
//
// Value expressions are one family, the sealed interface ValueExpression:
// ISO's typed operator levels (<numeric value expression>, <boolean term> and
// the rest) are not told apart by syntax, so the parser reads them as one, and
// an operator is a BinaryExpression or a UnaryExpression whatever its operands'
// types (expr.go).
//
// The same rule decides a choice production every one of whose alternatives
// is a value expression: it has no sealed interface of its own, and a field
// holding one is typed ValueExpression. So <result> (a <result expression> or
// a <null literal>), <cast operand> (a <value expression> or a <null
// literal>) and <case operand> (a <non-parenthesized value expression
// primary> or an <element variable reference>) are ValueExpression fields,
// and NULL there is the literal's node: an interface of their own would hold
// exactly the nodes ValueExpression does. TestValueExpressionChoices pins it
// (bd gqlc-ie2fj.6.10.1).
//
// # Who owns which file
//
// The parser is written in areas, one bead each, under epic gqlc-ie2fj;
// internal/gql/parser's package doc lists them, and its testdata/partition.tsv
// says which area owns each ISO production. Each area owns one file here, named
// after it in lower case (stmt.go for area STMT), and the file of the same name in internal/gql/parser, and fills
// in only those. The foundation (area F, bead gqlc-ie2fj.2.1) owns base.go,
// expr.go and dump.go, and laid every area file down, generated from ISO's BNF
// and the partition, declaring only the types another area has to name, with
// no fields yet. Everything else an area needs it declares itself, in its own
// file.
//
// A sealed interface lives in the file of the area that owns its production.
// An interface that is an alternative of another embeds it. An alternative's
// marker method lives beside the alternative's type when the two belong to the
// same area. Where the alternative belongs to another area, the marker is
// declared by whichever of the two areas lands first and needs it: the
// alternative's area beside its own type, so that widen compiles before the
// interface's area has landed, or the interface's area below the interface's
// types. Either way neither area edits the other's file, and the marker is
// declared once: the area that lands second finds it declared and does not
// declare it again, since a second declaration does not compile (bd
// gqlc-ie2fj.2.19). Area NEST's <element type specification> is one: NODE and
// EDGE declare its markers on their own types. TestMarkerPlacement holds every
// marker to one of the two files.
package ast
