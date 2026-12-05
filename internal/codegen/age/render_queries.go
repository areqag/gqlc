package age

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/queryfile"
)

// namesInstant reports whether one query's emitted surface spells the
// instant type, which is the whole of what decides whether the file it
// lands in imports "time". A parameter or a projected column is enough:
// both put the type text into a signature, and the Row and Params
// structs are built from the same fields.
func namesInstant(p codegen.Query) bool {
	return slices.ContainsFunc(p.ParamFields, func(f codegen.Param) bool { return f.GoType == goInstant }) ||
		slices.ContainsFunc(p.RowFields, func(f codegen.Row) bool { return f.GoType == goInstant })
}

// namesIter reports whether one query's emitted surface spells iter.Seq2,
// which is the whole of what decides whether the file it lands in imports
// "iter".
//
// It reads the CARDINALITY where namesInstant reads a field's GoType, and
// the asymmetry is forced rather than stylistic: the sequence type is
// composed by returnTypeText out of the element type, so it appears in no
// ParamField's and no RowField's own type text. A scan shaped like
// namesInstant's could not find it however the needle were spelled.
func namesIter(p codegen.Query) bool {
	return p.Cardinality == queryfile.CardinalityIter
}

// sourceGroup carries one <name>.cypher.go file's worth of prepared
// queries in emission order. Grouping is by SourceFile basename minus
// extension, in first-appearance order.
type sourceGroup struct {
	filename string
	queries  []codegen.Query
}

// groupBySource groups prepared queries by SourceFile basename in
// first-appearance order (spec §5.5).
func groupBySource(prepared []codegen.Query) []sourceGroup {
	seen := make(map[string]int)
	var groups []sourceGroup
	for _, p := range prepared {
		base := filepath.Base(p.SourceFile)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if idx, ok := seen[stem]; ok {
			groups[idx].queries = append(groups[idx].queries, p)
			continue
		}
		seen[stem] = len(groups)
		groups = append(groups, sourceGroup{
			filename: stem + ".cypher.go",
			queries:  []codegen.Query{p},
		})
	}
	return groups
}

// dollarTag picks the delimiter that carries a query's text through the
// SQL parser to AGE, which reads cypher()'s query argument as a
// dollar-quoted constant and nothing else. The chosen tag closes the
// literal exactly once, at the far end, so the text can hold any quote,
// backslash or dollar sign an author writes.
//
// A candidate is judged on the text with the candidate appended, because
// what the scanner matches is the closing delimiter, and an occurrence
// of it can begin in the text's final bytes and finish in the tag: text
// ending $gqlc composes to a body ending $gqlc$gqlc$, whose first match
// is five bytes early. A first match at exactly len(text) is the
// delimiter the emission placed and no other.
func dollarTag(text string) string {
	for i := 0; ; i++ {
		tag := "$gqlc$"
		if i > 0 {
			tag = fmt.Sprintf("$gqlc%d$", i)
		}
		if strings.Index(text+tag, tag) == len(text) {
			return tag
		}
	}
}

// recordShape is the record definition a set-returning cypher() call
// declares: one agtype column per projected column, positionally named.
// The names are positional because a projection's own column name is an
// expression like p.name, which is not an SQL identifier.
//
// A body that projects nothing still declares exactly one agtype column.
// Measured against AGE 1.7.0: omitting the AS clause is PostgreSQL's "a
// column definition list is required for functions returning record",
// writing AS () is a SQL syntax error, and any list that is not a single
// agtype attribute is AGE's own 42804. One column is the only shape the
// server accepts, and it yields no rows.
func recordShape(p codegen.Query) string {
	if len(p.RowFields) == 0 {
		return "v0 ag_catalog.agtype"
	}
	cols := make([]string, len(p.RowFields))
	for i := range p.RowFields {
		cols[i] = fmt.Sprintf("v%d ag_catalog.agtype", i)
	}
	return strings.Join(cols, ", ")
}

// renderCypherFile emits one <name>.cypher.go file (spec §5.5). Per
// query in order: query-text const, Params struct (if any), Row struct
// (if any), method.
func renderCypherFile(pkg string, queries []codegen.Query) []byte {
	var b strings.Builder
	b.WriteString(codegen.Header())
	b.WriteString("package " + pkg + "\n\n")
	b.WriteString("import (\n\t\"context\"\n\t\"fmt\"\n")
	if slices.ContainsFunc(queries, namesIter) {
		b.WriteString("\t\"iter\"\n")
	}
	if slices.ContainsFunc(queries, namesInstant) {
		b.WriteString("\t\"time\"\n")
	}
	b.WriteString(")\n\n")

	for i, p := range queries {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "const %s = `%s`\n\n", codegen.QueryTextConst(p), p.SourceText)
		writeParamsStruct(&b, p)
		writeRowStruct(&b, p)
		writeMethod(&b, p)
	}
	return []byte(b.String())
}

// writeParamsStruct writes the `<Method>Params` struct, which exists only
// for a query of two or more parameters.
func writeParamsStruct(b *strings.Builder, p codegen.Query) {
	if len(p.ParamFields) < 2 {
		return
	}
	fmt.Fprintf(b, "type %sParams struct {\n", p.MethodName)
	for _, f := range p.ParamFields {
		b.WriteString("\t" + f.Field + " ")
		if f.Nullable {
			b.WriteString("*")
		}
		b.WriteString(f.GoType + "\n")
	}
	b.WriteString("}\n\n")
}

// writeRowStruct writes the `<Method>Row` struct, which exists only for
// a query of two or more columns.
func writeRowStruct(b *strings.Builder, p codegen.Query) {
	if len(p.RowFields) < 2 {
		return
	}
	fmt.Fprintf(b, "type %sRow struct {\n", p.MethodName)
	for _, f := range p.RowFields {
		b.WriteString("\t" + f.Field + " ")
		if pointerWrapped(f) {
			b.WriteString("*")
		}
		b.WriteString(f.GoType + "\n")
	}
	b.WriteString("}\n\n")
}

// writeMethodSignature writes one `MethodName(ctx context.Context, ...)
// (Return, error)` line — used both by the interface entry in querier.go
// and by the method definition in <name>.cypher.go.
func writeMethodSignature(b *strings.Builder, p codegen.Query) {
	b.WriteString(p.MethodName)
	b.WriteString("(ctx context.Context")
	switch len(p.ParamFields) {
	case 0:
	case 1:
		fmt.Fprintf(b, ", %s ", codegen.ParamArg)
		if p.ParamFields[0].Nullable {
			b.WriteString("*")
		}
		b.WriteString(p.ParamFields[0].GoType)
	default:
		fmt.Fprintf(b, ", %s %sParams", codegen.ParamArg, p.MethodName)
	}
	// A switch rather than a chain of ==, so `exhaustive` reds this site
	// when a cardinality is added: the return shape is per-member, and an
	// unnamed member silently taking the :one shape is the failure mode
	// this switch exists to make impossible.
	switch p.Cardinality {
	case queryfile.CardinalityExec:
		b.WriteString(") error")
		return
	case queryfile.CardinalityIter:
		// One return value, not two: iter.Seq2 carries the error in its
		// second type parameter, and the consumer's range loop binds it.
		b.WriteString(") " + returnTypeText(p))
		return
	case queryfile.CardinalityOne, queryfile.CardinalityMany:
	}
	b.WriteString(") (" + returnTypeText(p) + ", error)")
}

// returnTypeText composes the return-type text for a prepared query.
// :one → T or MethodRow; :many → []T or []MethodRow; :iter →
// iter.Seq2[T, error].
func returnTypeText(p codegen.Query) string {
	elem := rowElemText(p)
	switch p.Cardinality {
	case queryfile.CardinalityMany:
		return "[]" + elem
	case queryfile.CardinalityIter:
		return "iter.Seq2[" + elem + ", error]"
	case queryfile.CardinalityOne, queryfile.CardinalityExec:
		return elem
	}
	// Below the switch rather than in a `default`, so `exhaustive` still
	// checks it for a missing arm (bd gqlc-51l6m's pattern).
	return elem
}

// rowElemText is the Go type of one decoded row: the column's own type
// for a single-column projection, the derived Row struct otherwise.
func rowElemText(p codegen.Query) string {
	if len(p.RowFields) != 1 {
		return p.MethodName + "Row"
	}
	var elem string
	if pointerWrapped(p.RowFields[0]) {
		elem = "*"
	}
	return elem + p.RowFields[0].GoType
}

// pointerWrapped reports whether a nullable column's Go type takes a
// pointer to carry its absence. Every column kind this backend serves
// does: the one exception on the other backends is the sealed interface
// of a multi-candidate edge column, which holds nil already, and this
// backend refuses that column ahead of Prepare (edgeUnionReason).
func pointerWrapped(f codegen.Row) bool {
	return f.Nullable
}

// zeroValueText composes the zero-value expression for a prepared
// query's return type, matching the emitted method signature (§5.3).
func zeroValueText(p codegen.Query) string {
	// :iter deliberately does NOT take the :many arm below, and the
	// fall-through is correct rather than incidental. What a :iter body
	// zeroes is the ROW it yields beside an error, never the sequence —
	// a sequence is returned once, before any row is read, and is never
	// zeroed at all. So :iter wants the same per-element answer :one
	// gets, and a sweep converting this site to name :iter alongside
	// :many would emit `yield(nil, err)` for a non-nilable row type.
	if p.Cardinality == queryfile.CardinalityMany {
		return "nil"
	}
	if len(p.RowFields) != 1 {
		return p.MethodName + "Row{}"
	}
	f := p.RowFields[0]
	if pointerWrapped(f) {
		return "nil"
	}
	//gqlc:default-ok every non-entity kind zeroes through its Go type
	switch f.Kind {
	case codegen.ColumnNode, codegen.ColumnEdge:
		return f.GoType + "{}"
	default:
		return zeroLiteral(f.GoType)
	}
}

// zeroLiteral is the zero value of a non-entity Go type the emission
// produces. A slice, an interface and a map are all nil; what is left is
// a Go scalar, and the numeric widths share a literal.
func zeroLiteral(goType string) string {
	if strings.HasPrefix(goType, "[]") {
		return "nil"
	}
	switch goType {
	case "string":
		return `""`
	case "bool":
		return "false"
	case "any", goAnyRecord:
		return "nil"
	case goInstant, goDate, goLocalTime, goTime, goDuration, goUUID:
		// The instant and the neutral carriers are all structs, and a
		// UUID is an array, so their zero is the composite literal and
		// not a numeric one.
		return goType + "{}"
	default:
		return "0"
	}
}

// writeMethod writes the method definition + body (spec §5.3 / §5.5).
func writeMethod(b *strings.Builder, p codegen.Query) {
	writeDocComment(b, p)
	b.WriteString("func (q *queries) ")
	writeMethodSignature(b, p)
	b.WriteString(" {\n")
	// CardinalityMany is named rather than left to a `default`: it is a
	// declared member, so the default answered for it and for any member
	// added later alike — and Cardinality is documented as an open enum
	// with :iter reserved, so such a member is expected. What a default
	// would render for it is a method body in the generated driver, not a
	// diagnostic anyone reads.
	//
	// This buys two things. `exhaustive` checks this switch: it carries no
	// `default`, and .golangci.yml sets default-signifies-exhaustive, so a
	// `default` would take it out of the check entirely. Measured 2026-09-03
	// on bd gqlc-ptz4t — deleting the CardinalityOne arm reds this line by
	// name. It did not before that bead, when codegen re-exported the
	// members through a type alias `exhaustive` could not resolve.
	//
	// What it does NOT buy is a second, linter-independent failure. This
	// comment used to claim one — that an unnamed member writes no body, so
	// the generated method is missing its return and does not compile, where
	// the default silently emitted a :many body. The mechanism is real and is
	// witnessed by TestACardinalityNamingNoMemberEmitsAMethodWithNoBody. The
	// failure is not reachable: phaseAAdmit admits One, Many and Exec by name
	// and routes every other value through ErrInvalidCardinality, and generate
	// calls codegen.Prepare before renderCypherFile — so a member added
	// upstream is refused two phases earlier, no file is emitted, and nothing
	// gets as far as failing to compile. The silence below is a backstop
	// behind that gate, not a diagnostic anyone meets (bd gqlc-f5dkc).
	switch p.Cardinality {
	case queryfile.CardinalityExec:
		writeExecBody(b, p)
	case queryfile.CardinalityOne:
		writeQueryCall(b, p)
		writeOneBody(b, p)
	case queryfile.CardinalityMany:
		writeQueryCall(b, p)
		writeManyBody(b, p)
	case queryfile.CardinalityIter:
		writeIterBody(b, p)
	}
	b.WriteString("}\n")
}

// writeIterBody emits the :iter body: a closure returning the sequence,
// whose body is the :many cursor walk with the append replaced by a
// yield and the early returns replaced by yield-then-stop.
//
// Unlike the neo4j side there is no streaming seam to add: this backend's
// :many body ALREADY loops rows.Next() with a deferred rows.Close(), so
// :iter is that same loop consumed lazily. pgx has no managed retry, so
// there is no envelope to re-enter and no exit sentinel — the neo4j
// side's errIterStreamStarted has deliberately no counterpart here.
//
// The func literal's parameter is named `yield`; the `func(Row, error)
// bool` inside the emitted iter.Seq2 TYPE keeps its parameters UNNAMED,
// because emitscan's FreeIdents reports a parameter name in a func *type*
// as free (bd gqlc-db0e) and a model-typed name there would red the
// capture sweep as a false positive.
//
// The scan and decode are written STRAIGHT into the loop, through the same
// writeScan and writeColumnDecode the other bodies use, with yieldExit
// supplying their failure form. An earlier draft wrapped them in an
// immediately-invoked `func() (Row, error)` so the decoders' own
// `return <zero>, err` would compile unchanged — that emits a function
// literal whose results name a prepared entity, which is what
// TestEmittedClosuresNameNoEntityAndCompareNoString refuses: the census
// stands behind a claim that the emitted closures fill no decoder, and a
// closure returning a decoded Person is one.
func writeIterBody(b *strings.Builder, p codegen.Query) {
	elem := rowElemText(p)
	fail := yieldExit(p)
	fmt.Fprintf(b, "\treturn func(yield func(%s, error) bool) {\n", elem)

	// The statement composition and the query call move INSIDE the
	// closure: opening a cursor when the method is CALLED rather than
	// when it is ranged would hold a pooled connection for a sequence the
	// caller may never spend. Nothing is acquired until the range starts.
	argsExpr := writeStatement(b, p, fail)
	fmt.Fprintf(b, "\t\trows, err := q.db.Query(ctx, stmt, %s)\n", argsExpr)
	fmt.Fprintf(b, "\t\tif err != nil {\n\t\t\t%s\t\t}\n",
		fail(driverErr(p)))
	b.WriteString("\t\tdefer rows.Close()\n")

	b.WriteString("\t\tfor rows.Next() {\n")
	writeScan(b, p, "\t\t\t", fail)
	for i, f := range p.RowFields {
		writeColumnDecode(b, p, i, f, "\t\t\t", fail)
	}
	if len(p.RowFields) == 1 {
		fmt.Fprintf(b, "\t\t\tif !yield(%s, nil) {\n\t\t\t\treturn\n\t\t\t}\n", valueName(0))
	} else {
		fmt.Fprintf(b, "\t\t\tif !yield(%sRow{\n", p.MethodName)
		for i, f := range p.RowFields {
			fmt.Fprintf(b, "\t\t\t\t%s: %s,\n", f.Field, valueName(i))
		}
		b.WriteString("\t\t\t}, nil) {\n\t\t\t\treturn\n\t\t\t}\n")
	}
	b.WriteString("\t\t}\n")
	fmt.Fprintf(b, "\t\tif err := rows.Err(); err != nil {\n\t\t\t%s\t\t}\n",
		fail(driverErr(p)))
	b.WriteString("\t}\n")
}

// writeDocComment emits the per-method doc comment: the method name and
// the first 3 lines of the query text, prefixed //   .
//
// A :iter method gets one further paragraph, and it is emitted HERE rather
// than only written down in the ADR because the cost it discloses is paid by
// whoever calls the method, in a package they did not write and will read
// through their editor's hover rather than through docs/adr.
func writeDocComment(b *strings.Builder, p codegen.Query) {
	fmt.Fprintf(b, "// %s executes the %s query.\n//\n", p.MethodName, p.MethodName)
	lines := strings.Split(strings.TrimRight(p.SourceText, "\n"), "\n")
	limit := min(len(lines), 3)
	for i := range limit {
		fmt.Fprintf(b, "//   %s\n", lines[i])
	}
	if len(lines) > 3 {
		b.WriteString("//   ...\n")
	}
	if p.Cardinality == queryfile.CardinalityIter {
		b.WriteString(codegen.IterHoldDoc)
	}
}

// failPrefix is what a body's error returns place before the error
// itself. An :exec method returns error alone and so has nothing before
// it; every other cardinality returns the zero of its row type first.
func failPrefix(p codegen.Query) string {
	if p.Cardinality == queryfile.CardinalityExec {
		return ""
	}
	return zeroValueText(p) + ", "
}

// failExit composes the statements one of a method's early failures exits
// through, given the expression holding the error.
//
// It is a function rather than the prefix string above because the two
// forms are not one shape with two prefixes. A method whose result is
// (row, error) exits by returning that pair; a :iter method's result is
// the sequence, returned before any failure can happen, so its closure
// has no result at all and the consumer's yield is the only channel an
// error has. Passing one of these into writeStatement is what lets the
// composition and parameter encoding be shared across all four
// cardinalities instead of forked for the fourth.
type failExit func(errExpr string) string

// pairExit is the (row, error) form every non-:iter body takes.
func pairExit(p codegen.Query) failExit {
	fail := failPrefix(p)
	return func(errExpr string) string { return "return " + fail + errExpr + "\n" }
}

// yieldExit is the :iter form: deliver through the consumer, then stop.
// The yield's result is deliberately discarded — the closure returns
// either way, so whether the consumer wants another row is not a
// question this exit has to ask.
func yieldExit(p codegen.Query) failExit {
	zero := zeroValueText(p)
	return func(errExpr string) string {
		return "yield(" + zero + ", " + errExpr + ")\nreturn\n"
	}
}

// writeStatement emits the statement composition and the parameter
// encoding both bodies open with, returning the expression holding the
// agtype argument object. Shared so a read and a write reach the server
// through the same composed text and the same bound argument: the graph
// name is the only thing this backend ever interpolates, and it is
// escaped and length-checked inside cypherStmt.
func writeStatement(b *strings.Builder, p codegen.Query, fail failExit) string {
	fmt.Fprintf(b, "\tstmt, err := q.cypherStmt(%q, %s, %q)\n", dollarTag(p.SourceText), codegen.QueryTextConst(p), recordShape(p))
	fmt.Fprintf(b, "\tif err != nil {\n\t\t%s\t}\n", fail("err"))

	// A parameter whose encoding can fail is bound to a local first: an
	// expression that returns an error has no form inside the map literal
	// agtypeArgs takes. The failure names the parameter the author wrote,
	// because the helper it comes out of sees only a value.
	for i, f := range p.ParamFields {
		encode, ok := fallibleParamEncoder(f, paramAccess(p, f))
		if !ok {
			continue
		}
		fmt.Fprintf(b, "\t%s, err := %s\n", boundParamName(i), encode)
		fmt.Fprintf(b, "\tif err != nil {\n\t\t%s\t}\n",
			fail(fmt.Sprintf("fmt.Errorf(%q, err)", p.MethodName+": parameter $"+f.RawName+": %w")))
	}

	argsExpr := `"{}"`
	if len(p.ParamFields) > 0 {
		fmt.Fprintf(b, "\targs, err := agtypeArgs(%s)\n", argsMapText(p))
		fmt.Fprintf(b, "\tif err != nil {\n\t\t%s\t}\n", fail("err"))
		argsExpr = "args"
	}
	return argsExpr
}

// boundParamName is the local one fallibly-encoded parameter's result is
// bound to. Indexed rather than derived from the parameter name, which is
// the author's and could mangle to a Go keyword or to another local's
// name; nothing else in an emitted method body is spelled this way.
func boundParamName(i int) string { return fmt.Sprintf("param%d", i) }

// driverErr is the expression every error from the server is returned
// as: named for the method, and passed through sessionHint, which
// renderGraph emits beside SessionInit.
func driverErr(p codegen.Query) string {
	return fmt.Sprintf("fmt.Errorf(%q, sessionHint(err))", p.MethodName+": %w")
}

// writeQueryCall emits the statement composition, the parameter
// encoding, and the q.db.Query call every decoding body opens with.
func writeQueryCall(b *strings.Builder, p codegen.Query) {
	argsExpr := writeStatement(b, p, pairExit(p))
	zero := zeroValueText(p)
	fmt.Fprintf(b, "\trows, err := q.db.Query(ctx, stmt, %s)\n", argsExpr)
	fmt.Fprintf(b, "\tif err != nil {\n\t\treturn %s, %s\n\t}\n", zero, driverErr(p))
	b.WriteString("\tdefer rows.Close()\n")
}

// writeExecBody emits the whole of an :exec method: compose, encode,
// execute, report. The command tag is discarded rather than reported.
// Measured against AGE 1.7.0: the tag a cypher() call returns is the
// enclosing SELECT's, so its RowsAffected counts projected rows and is
// zero for every write that projects nothing — a CREATE of three
// vertices and a DELETE that matched none both report "SELECT 0". A
// count that cannot tell those apart is not a count of anything, and
// returning error alone is also what keeps this method's signature
// identical to the one the Neo4j targets emit.
func writeExecBody(b *strings.Builder, p codegen.Query) {
	argsExpr := writeStatement(b, p, pairExit(p))
	fmt.Fprintf(b, "\tif _, err := q.db.Exec(ctx, stmt, %s); err != nil {\n\t\treturn %s\n\t}\n",
		argsExpr, driverErr(p))
	b.WriteString("\treturn nil\n")
}

// argsMapText composes the map literal agtypeArgs encodes. Keys are the
// names the query text writes after the dollar sign, so what AGE
// substitutes is what the author wrote.
func argsMapText(p codegen.Query) string {
	var b strings.Builder
	b.WriteString("map[string]any{")
	for i, f := range p.ParamFields {
		if i > 0 {
			b.WriteString(", ")
		}
		value := encodeParam(f, paramAccess(p, f))
		if _, fallible := fallibleParamEncoder(f, ""); fallible {
			// Already encoded, into the local writeStatement bound it to.
			value = boundParamName(i)
		}
		fmt.Fprintf(&b, "%q: %s", f.RawName, value)
	}
	b.WriteString("}")
	return b.String()
}

// paramAccess is the expression reading one bound parameter out of the
// method's argument. A query binding one parameter takes it bare; two or
// more arrive in a Params struct.
func paramAccess(p codegen.Query, f codegen.Param) string {
	if len(p.ParamFields) > 1 {
		return codegen.ParamArg + "." + f.Field
	}
	return codegen.ParamArg
}

// encodeParam wraps one parameter's access in the encoder its Go type
// crosses the wire through, for the encodings that cannot fail. Every
// emitted type but a temporal is already a shape the JSON encoder writes
// as the agtype scalar it rides; an instant is not, and left alone would
// cross as a formatted string agtype orders by collation rather than by
// time. The three neutral carriers are not either, and left alone would
// cross as the JSON object their fields spell — which no decode in the
// emitted package reads and no ORDER BY sorts.
//
// Those three are encoded by fallibleParamEncoder instead, and reach the
// args map through a local. This answers for the instant and for
// everything that needs no encoder at all.
func encodeParam(f codegen.Param, access string) string {
	if f.GoType != goInstant {
		return access
	}
	if f.Nullable {
		return "agtypeNullableMicros(" + access + ")"
	}
	return "agtypeMicros(" + access + ")"
}

// encodedParamText is the agtype-side Go type one carrier encodes to: the
// string a DATE is stored as, the microsecond count the other three are,
// and the signed width the two unsigned ones are checked into. Named
// because the nullable-list composition below has to spell the inner
// encoder's signature.
var encodedParamText = map[string]string{
	goDate:      "string",
	goLocalTime: "int64",
	goTime:      "int64",
	goDuration:  "int64",
	"uint64":    "int64",
	"uint":      "int64",
}

// fallibleParamEncoder composes the encode expression for one parameter
// whose carrier's encoding can fail, with ok=false for every parameter
// that crosses as an expression inside the args map — which is what the
// call site in argsMapText reads it for, so access may be empty there.
//
// The encoder is chosen by the carrier at the leaf, and nullability and
// list nesting are carried by the two combinators wrapped around it, so
// the shapes a parameter of one of these widths can take are compositions
// of the same three names rather than one emitted helper each.
//
// The nesting is counted rather than stripped once, because ADR 0036
// admits these widths at EVERY depth and both the type table and the
// decode side already compose that way (listDepth, listHelperName). A
// single CutPrefix here left a depth-2 parameter matching no leaf arm, so
// it returned ok=false and the call site sent it through plain
// json.Marshal — carriers that define no MarshalJSON, crossing as their Go
// structs while decode expected ISO strings (bd gqlc-jc8mc).
// A declared RECORD is on the fallible list for a reason unlike either of
// the two above: not a shape change and not a range one, but that its Go
// value is not an agtype value at all. Left alone it crosses through
// json.Marshal as the struct, which writes the GO field names the mangle
// produced rather than the field names the schema declared, and a JSON
// null for a nullable field this store spells by absence. Every key on
// the wire is wrong and nothing fails, which is why it is guarded by an
// assertion on what the encoder WRITES and not only on what it is named.
//
// A nullable ELEMENT's star is stripped by the same walk and for the same
// reason (bd gqlc-dxhwp): `[]*Date` left `*Date` at the leaf, which
// matches no arm either, so the same silent fall-through to json.Marshal
// was one nullable element away from returning. It steps no width — the
// star is carrier text, not a level — which is why the two prefixes have
// separate arms in paramLeaf rather than one shared step.
func fallibleParamEncoder(f codegen.Param, access string) (string, bool) {
	leaf, leafWidth, _, _ := paramLeaf(f)
	encoder, ok := fallibleLeafEncoder(leaf, leafWidth)
	if !ok {
		return "", false
	}
	// The whole-value nullability is the Param's own flag rather than a
	// star in its text, so it is composed here; every level below is read
	// off the type by paramEncoder.
	switch elem, list := strings.CutPrefix(f.GoType, "[]"); {
	case f.Nullable:
		return fmt.Sprintf("agtypeEncodedNullable(%s, %s)", access, paramEncoder(f.GoType, f.Width, encoder)), true
	case list:
		return fmt.Sprintf("agtypeEncodedList(%s, %s)", access, elemEncoder(f.GoType, f.Width, elem, encoder)), true
	default:
		return fmt.Sprintf("%s(%s)", encoder, access), true
	}
}

// fallibleLeafEncoder names the fallible encoder for one leaf carrier,
// with ok=false for a leaf that encodes through plain json.Marshal.
func fallibleLeafEncoder(leaf string, leafWidth graph.PropertyType) (string, bool) {
	switch {
	case codegen.IsDeclaredRecord(leaf, leafWidth):
		return "encode" + codegen.RecordHelperSuffix(leafWidth), true
	case codegen.IsDeclaredUnion(leaf, leafWidth):
		// A closed union is on the fallible list for a reason unlike
		// every other entry: not a shape change and not a range one, but
		// that the declared member set is enforced HERE and nowhere else.
		// Left alone the `any` crosses through json.Marshal as whatever
		// the caller happened to put in it, and a value of no declared
		// member reaches the store — which is the one thing declaring the
		// members was for (spec §4).
		return "encode" + codegen.UnionHelperSuffix(leafWidth), true
	case leaf == goDate:
		return "agtypeDateText", true
	case leaf == goLocalTime:
		return "agtypeLocalTimeMicros", true
	case leaf == goTime:
		return "agtypeTimeMicros", true
	case leaf == goDuration:
		return "agtypeDurationMicros", true
	case leaf == "uint64" || leaf == "uint":
		// Not a shape change like the four above, but a range one: an
		// agtype integer is signed 64-bit, so these two widths are the
		// only ones carrying values the wire cannot hold at all. They
		// reach the same combinators because nullability and nesting ask
		// nothing about why the leaf can fail (bd gqlc-tzjqu).
		return "agtypeUnsigned", true
	}
	return "", false
}

// encodedText is the agtype-side Go type one carrier encodes to. A
// function and not the bare map lookup because a record's key would be
// its whole struct text: the table is written per NAMED carrier, and a
// record's carrier is a text the schema produced rather than one this
// file could list. Every record encodes to the same map whatever its
// fields, so there is one answer to give and no table to grow.
//
// A miss still answers the empty string, as the map alone did. That is
// not a silent default: the only caller is the closure paramEncoder
// spells, which is reached for a leaf fallibleParamEncoder already named
// an encoder for, so a miss here would be a leaf on that list and absent
// from this one — and it emits `([], error)`, which does not compile.
func encodedText(leaf string, width graph.PropertyType) string {
	if codegen.IsDeclaredRecord(leaf, width) {
		return "map[string]any"
	}
	if codegen.IsDeclaredUnion(leaf, width) {
		// The union's encoder answers the carrier it was handed, because
		// which member matched decides what the value widens to and that
		// is a run-time answer: a DATE member crosses as a string and an
		// INT32 member as itself. `any` is the one static type that holds
		// both, and it is the same text the carrier has, so the two sides
		// of the encode agree by construction rather than by a table row.
		return codegen.UnionCarrierText
	}
	return encodedParamText[leaf]
}

// paramEncoder is the encoder FUNCTION VALUE for one bound Go type: the
// bare leaf encoder at the leaf, a closure wrapping agtypeEncodedList
// around the one below per level of nesting, and one wrapping
// agtypeEncodedNullable per nullable element.
//
// It is directed by the TYPE rather than by a level count, because a
// nullable element's star is decided per level and a count cannot say
// which levels carry one (bd gqlc-dxhwp). For a star-free type it emits
// what the level-counting form emitted, byte for byte, which is why no
// golden of a NOT NULL-element parameter moved with it.
//
// The single tab below is not the emitted indentation. generate's only
// non-error return is codegen.Finalise, which runs format.Source over
// every file and is fail-closed — a rejection returns (nil, err), so
// there is no path that writes these bytes unformatted. What lands on
// disk is gofmt's indentation of this text rather than this text, and
// only enough whitespace to keep the closure parseable is owed here.
//
// This threaded an explicit indent argument until gqlc-swzh7, whose
// premise was that nothing gofmts the emission. Measured on 3ebea6e8:
// widening the tab run moved no golden, while renaming agtypeEncodedList
// inside this same format string moved three — so the regeneration
// pipeline was rewriting exactly the files an indent change would have
// touched, and the argument reached none of them.
//
// It was not dead, though, which is the correction the bead did not have:
// tests calling renderCypherFile reach it directly, ahead of Finalise, so
// they see this text. One of them pins it as a literal
// (TestUnsignedParamsAboveTheAgtypeRangeAreRefusedAtBind), and that is
// the cost of dropping the argument — a whole-expression assertion now
// spells the flat form.
//
// width descends with the text so the leaf can reach encodedText: a
// record's agtype-side type is its whole struct text rather than a name
// the table could key on.
func paramEncoder(goType string, width graph.PropertyType, encoder string) string {
	if elem, ok := strings.CutPrefix(goType, "[]"); ok {
		return fmt.Sprintf("func(in %s) (%s, error) {\n\treturn agtypeEncodedList(in, %s)\n}",
			goType, encodedParamType(goType, width), elemEncoder(goType, width, elem, encoder))
	}
	if elem, ok := strings.CutPrefix(goType, "*"); ok {
		// agtypeEncodedNullable is the whole-value combinator, reused here
		// for an element: a nullable element and a nullable parameter are
		// the same question one level apart, and its (*T, func(T) (E,
		// error)) -> (*E, error) shape answers both.
		return fmt.Sprintf("func(in %s) (%s, error) {\n\treturn agtypeEncodedNullable(in, %s)\n}",
			goType, encodedParamType(goType, width), paramEncoder(elem, width, encoder))
	}
	return encoder
}

// elemEncoder is the encoder function value for the elements of one bound
// list: paramEncoder one level in, with a nil element passed through ahead
// of a union's member switch. The switch refuses nil as carrying no member,
// which is right for a NOT NULL union and wrong for a list's element, whose
// null every spellable list of unions admits (nullableUnionElem, bd
// gqlc-3jhv). Not folded into the union's encoder for that first reason: a
// NOT NULL union parameter shares it and must go on refusing nil.
func elemEncoder(listType string, width graph.PropertyType, elem, encoder string) string {
	inner := paramEncoder(elem, elemWidth(width), encoder)
	if !nullableUnionElem(listType, width) {
		return inner
	}
	return fmt.Sprintf("func(v %s) (%s, error) {\n\tif v == nil {\n\t\treturn nil, nil\n\t}\n\treturn %s(v)\n}",
		codegen.UnionCarrierText, codegen.UnionCarrierText, inner)
}

// encodedParamType is the agtype-side Go type one bound Go type encodes
// to. Only the leaf changes: the nesting and the element stars are the
// same on both sides, since neither combinator alters the shape it walks.
func encodedParamType(goType string, width graph.PropertyType) string {
	if elem, ok := strings.CutPrefix(goType, "[]"); ok {
		return "[]" + encodedParamType(elem, elemWidth(width))
	}
	if elem, ok := strings.CutPrefix(goType, "*"); ok {
		return "*" + encodedParamType(elem, width)
	}
	return encodedText(goType, width)
}

// writeOneBody emits the :one arity check, the single row's decode, and
// the return. The arity check is two Next calls rather than a count of
// buffered rows: a second row is a broken assumption about the query,
// and reporting it is worth one more round of the cursor.
func writeOneBody(b *strings.Builder, p codegen.Query) {
	zero := zeroValueText(p)
	fmt.Fprintf(b, "\tif !rows.Next() {\n\t\tif err := rows.Err(); err != nil {\n\t\t\treturn %s, %s\n\t\t}\n\t\treturn %s, ErrNoRows\n\t}\n",
		zero, driverErr(p), zero)
	writeScan(b, p, "\t", pairExit(p))
	fmt.Fprintf(b, "\tif rows.Next() {\n\t\treturn %s, ErrMultipleResults\n\t}\n", zero)
	fmt.Fprintf(b, "\tif err := rows.Err(); err != nil {\n\t\treturn %s, %s\n\t}\n",
		zero, driverErr(p))
	for i, f := range p.RowFields {
		writeColumnDecode(b, p, i, f, "\t", pairExit(p))
	}
	if len(p.RowFields) == 1 {
		fmt.Fprintf(b, "\treturn %s, nil\n", valueName(0))
		return
	}
	fmt.Fprintf(b, "\treturn %sRow{\n", p.MethodName)
	for i, f := range p.RowFields {
		fmt.Fprintf(b, "\t\t%s: %s,\n", f.Field, valueName(i))
	}
	b.WriteString("\t}, nil\n")
}

// writeManyBody emits the :many cursor walk, the per-row decode, and the
// return. The slice is allocated empty rather than left nil so a query
// that matched nothing returns the same shape as one that matched.
func writeManyBody(b *strings.Builder, p codegen.Query) {
	fmt.Fprintf(b, "\tout := make([]%s, 0)\n", rowElemText(p))
	b.WriteString("\tfor rows.Next() {\n")
	writeScan(b, p, "\t\t", pairExit(p))
	for i, f := range p.RowFields {
		writeColumnDecode(b, p, i, f, "\t\t", pairExit(p))
	}
	if len(p.RowFields) == 1 {
		fmt.Fprintf(b, "\t\tout = append(out, %s)\n", valueName(0))
	} else {
		fmt.Fprintf(b, "\t\tout = append(out, %sRow{\n", p.MethodName)
		for i, f := range p.RowFields {
			fmt.Fprintf(b, "\t\t\t%s: %s,\n", f.Field, valueName(i))
		}
		b.WriteString("\t\t})\n")
	}
	b.WriteString("\t}\n")
	fmt.Fprintf(b, "\tif err := rows.Err(); err != nil {\n\t\treturn nil, %s\n\t}\n",
		driverErr(p))
	b.WriteString("\treturn out, nil\n")
}

// writeScan emits the row scan. Every column lands in a []byte because
// that is the shape that tells a SQL NULL apart from every agtype value:
// agtype's text is never empty, so a nil slice is the null and nothing
// else is.
func writeScan(b *strings.Builder, p codegen.Query, indent string, fail failExit) {
	targets := make([]string, len(p.RowFields))
	for i := range p.RowFields {
		fmt.Fprintf(b, "%svar %s []byte\n", indent, rawName(i))
		targets[i] = "&" + rawName(i)
	}
	fmt.Fprintf(b, "%sif err := rows.Scan(%s); err != nil {\n%s\t%s%s}\n",
		indent, strings.Join(targets, ", "), indent,
		fail(fmt.Sprintf("fmt.Errorf(%q, err)", p.MethodName+": scan row: %w")), indent)
}

// rawName is the scan target for the column at index i.
func rawName(i int) string { return fmt.Sprintf("raw%d", i) }

// valueName is the decoded local at index i — a projected column in a
// query method, a property in an entity decoder. Every local an emitted
// body declares is positional: a name taken from the query text or the
// schema is any Go identifier the author chose, including one the body
// already holds.
func valueName(i int) string { return fmt.Sprintf("value%d", i) }

// writeColumnDecode emits one column's null handling and decode. A
// non-nullable column that arrives null fails the row: the schema says
// the value is there, and a Go zero would report absence as a value the
// graph holds.
func writeColumnDecode(b *strings.Builder, p codegen.Query, idx int, f codegen.Row, indent string, fail failExit) {
	raw, value := rawName(idx), valueName(idx)
	decodeFail := fail(fmt.Sprintf("fmt.Errorf(%q, %q, err)",
		fmt.Sprintf("%s: decode column %%q: %%w", p.MethodName), f.ColumnName))

	if !f.Nullable {
		writeNonNullGate(b, p, f, raw, indent, fail)
		fmt.Fprintf(b, "%s%s, err := %s(%s)\n", indent, value, columnDecoder(f), raw)
		fmt.Fprintf(b, "%sif err != nil {\n%s\t%s%s}\n", indent, indent, decodeFail, indent)
		return
	}

	fmt.Fprintf(b, "%svar %s *%s\n", indent, value, f.GoType)
	fmt.Fprintf(b, "%sif %s != nil {\n", indent, raw)
	fmt.Fprintf(b, "%s\tdecoded, err := %s(%s)\n", indent, columnDecoder(f), raw)
	fmt.Fprintf(b, "%s\tif err != nil {\n%s\t\t%s%s\t}\n", indent, indent, decodeFail, indent)
	fmt.Fprintf(b, "%s\t%s = &decoded\n", indent, value)
	fmt.Fprintf(b, "%s}\n", indent)
}

// writeNonNullGate emits the check that fails the row when a column the
// schema declares non-nullable arrives as SQL NULL, which is the shape
// an agtype null reaches the driver in.
func writeNonNullGate(b *strings.Builder, p codegen.Query, f codegen.Row, raw, indent string, fail failExit) {
	fmt.Fprintf(b, "%sif %s == nil {\n%s\t%s%s}\n",
		indent, raw, indent,
		fail(fmt.Sprintf("fmt.Errorf(%q, %q)",
			fmt.Sprintf("%s: column %%q is non-nullable but arrived null", p.MethodName), f.ColumnName)),
		indent)
}

// columnDecoder names the models.go helper that turns one column's
// undecoded text into its Go value. A whole vertex or edge decodes
// through the entity's own helper, which is where the label check lives;
// every other served column rides a single agtype scalar.
func columnDecoder(f codegen.Row) string {
	if f.Kind == codegen.ColumnNode || f.Kind == codegen.ColumnEdge {
		return "decode" + f.GoType
	}
	return decodeFunc(f.GoType, rowWidth(f))
}

// rowWidth is the width a column decodes by. A schema property's Row
// carries the width the author declared; a list EXPRESSION column — a
// list literal or collect() — carries none, because what it projects is
// not a property, so its width is rebuilt from the element plans, which
// do carry one per depth.
//
// Without it the column decoded by its Go text alone, and two element
// texts do not name their decoder: a closed union's `any`, which is ANY
// VALUE's text too, and a record's anonymous struct. A list of unions
// read through agtypeValue and handed back a DATE member as its ISO
// string and an INT32 member as int64, and a list of records failed
// generation with decodeFunc's codegen-bug panic (bd gqlc-k1dg). The
// rebuilt width does not move the decoder of an element whose text names
// one: measured 2026-10-04 over INT8, INT32, UINT64, FLOAT32, DATE, LOCAL
// TIME, DURATION, UUID and LIST<INT32>, whose wrappers came out the same.
//
// A level whose element resolved no property type — a scalar, a
// temporal expression, a value of unknown type — has no width to give,
// and the column falls back to the empty width and the text, as before.
func rowWidth(f codegen.Row) graph.PropertyType {
	if f.Width != "" || f.Kind != codegen.ColumnList || f.ListElem == nil {
		return f.Width
	}
	return listOfElem(f.ListElem)
}

// listOfElem is the list width whose element is e, or the empty width
// when e carries none.
//
// The element's NOT NULL is read off its plan. For a declared union it
// is the only place that answer lives: the `any` text carries no star,
// but the plan's Nullable does say whether the element may be null (bd
// gqlc-dkcz, #2986), and nullableUnionElem reads it back off this width
// to choose between the wrapper that passes a null through and the
// constructor-only one that refuses it. Every other element's Nullable
// is already the star in its text, which is what listHelperName reads
// there, so for those the plan's Nullable only keeps the rebuilt width
// agreeing with the text.
func listOfElem(e *codegen.ListElem) graph.PropertyType {
	elem := e.Width
	if elem == "" && e.Kind == codegen.ColumnList && e.Nested != nil {
		elem = listOfElem(e.Nested)
	}
	if elem == "" {
		return ""
	}
	return graph.ListOf(elem, !e.Nullable)
}

// decodeFunc names the models.go helper that decodes one value of an
// emitted Go type. A slice goes through the named wrapper emitted for
// it, a declared record through its own helper, a type of no declared
// shape through the agtype value vocabulary, and a scalar through the
// helper for the agtype scalar its carrier is — the caller narrows.
//
// The record arm is why this takes a width at all, and the width is the
// SECOND argument rather than the only one because every other arm keys
// on the text. A declared record's carrier is the anonymous struct
// codegen.RecordStructText builds, which does not run backwards into a
// PropertyType, so the helper's name — derived from the canonical
// encoding's digest — cannot be recovered from the argument the rest of
// this switch reads. width is the one the prepared surface carries
// beside the carrier it was derived from, and it is available at every
// call site: Param.Width and Row.Width are set for every schema property
// this backend serves, and the one Row construction that leaves Width
// empty, the list EXPRESSION column, has it rebuilt by rowWidth.
//
// A width that is empty or that disagrees with the text takes no arm and
// falls through to the panic below, which is the right failure: the
// alternative is naming a helper picked for some other shape, which
// emits a package that compiles and reads the value as the wrong Go type
// at run time.
//
// Every carrier the type table produces has an arm here, and a carrier
// with none panics. This is the first panic in the non-test code of
// internal/codegen/ — the conformance tests carry three of their own.
// The house shape for a broken internal invariant is a peer package's
// (internal/resolver/resolve.go, scope.go), and it is taken here because
// every caller renders into a []byte with no error to return, and every
// error generate can return is raised before the first render.
//
// What reaches here is a Go type text the table produced (types.go:
// Property, Scalar) or an element of one it composed, because every
// column kind whose text the table did NOT produce is taken before the
// call. A ColumnNode or ColumnEdge carries its entity struct name, and
// columnDecoder answers it with that entity's own decoder above. A
// ColumnEdgeUnion carries a synthesised interface name (prepare.go,
// phase B) and reaches no emission at all: edgeUnionReason refuses it
// ahead of Prepare wherever it binds two or more distinct labels, and
// Phase A's admitEdgeUnionCandidates refuses what that arm stands aside
// for — fewer than two candidates, or a label two candidates share —
// before any Row is derived. The table's third method contributes no
// text at all, which is why there is no arm for one: every arm of
// Temporal answers ok=false, so Prepare refuses a temporal column with
// ErrUnrepresentableTemporal and no ColumnTemporal Row is built here.
// That refusal is now reached by assembled input alone. Every spelling
// that puts a temporal into a query TEXT on this backend is a call into
// a constructor the server has no function for, and since bd gqlc-dy40s
// the namespaced spelling too, so the dialect gate answers on the text
// before Prepare is asked (ADR 0028 item 4). The invalid fixture that
// used to reach it went with that change; the witnesses that remain are
// the conformance suite's assembled column-temporal case and the
// declared-kind column this package assembles for itself.
//
// A list is not one of those bounds. A schema property of list width is
// SERVED: it arrives as a resolver.ResolvedProperty, typeMap.Property
// admits it at every nesting depth its element is admitted at — the
// instant excepted, for want of anywhere to put a per-element zone — and
// the emitted column decodes through the wrapper the slice arm below
// names, as the two_non_null_list_columns golden shows. What
// unservedColumn refuses is a list EXPRESSION column
// (resolver.ResolvedList), and that refusal is what keeps an entity or an
// edge union from arriving as a list element and reaching this switch as
// the element decoder writeListHelper asks for.
//
// So a carrier with no arm is a change to the table rather than anything
// an author wrote. Answering one with a helper picked for some other
// shape emits a package that compiles, because the field was typed from
// the same table, and reads the value as the wrong Go type at run time.
//
// The panic is still taken rather than returned, because the callers that
// render this helper's answer write into a *strings.Builder and have no
// error to return. What it is not is the end of the process: the value is
// a codegenBug, and generate recovers exactly that type at its own
// boundary (generate.go), so a codegen bug reached through Generate is
// (nil, error) carrying the sentence below. A caller OUTSIDE generate
// still takes the panic, which is why this package's own bare callers ask
// through decodeFuncOf, whose require.NotPanics contains it; the VALUE is
// pinned separately by TestDecodeFuncRefusesACarrierItWasNotTaught, which
// calls decodeFunc bare through require.PanicsWithValue. Tests that enter
// the RENDER layer directly are covered by a second fence on the
// export_test bridges (render_fence_test.go).
//
// TestDecodeFuncHasAnArmForEveryCarrierTheTypeTableProduces is what goes
// red when the table gains a carrier this switch was not taught: it walks
// the typeMap methods of every .go file in the package, so a new row that
// returns a literal fails a subtest of its own, and most other spellings
// fail the walk's refusal. The one spelling it reads without sweeping is
// named where the walk is, at typeTableGoTypes.
func decodeFunc(goType string, width graph.PropertyType) string {
	if strings.HasPrefix(goType, "[]") {
		return listHelperName(goType, width)
	}
	if codegen.IsDeclaredRecord(goType, width) {
		return "decode" + codegen.RecordHelperSuffix(width)
	}
	// A nullable ELEMENT (bd gqlc-dxhwp). Every arm below refuses the
	// literal null, which is right at the whole-value position — that one
	// is read by agtypeNullableProperty, and its star never reaches here.
	// Inside a list there is no such reader, so the combinator wraps the
	// element's own decoder and maps null to a nil pointer.
	if elem, ok := strings.CutPrefix(goType, "*"); ok {
		return "agtypeNullableElem(" + decodeFunc(elem, width) + ")"
	}
	// Asked before the `any` arm below, which would otherwise take every
	// closed union for a value of no declared shape: the two carrier texts
	// are the same string and only the width beside it tells them apart.
	// The difference is the whole of what declaring a member set buys — an
	// INT32 member comes back int32 through this dispatch and would come
	// back the store's int64 through agtypeValue.
	if codegen.IsDeclaredUnion(goType, width) {
		return "decode" + codegen.UnionHelperSuffix(width)
	}
	switch goType {
	case "any":
		return "agtypeValue"
	case goAnyRecord:
		return "agtypeMap"
	}
	carrier := agtypeCarrier(goType)
	if name, ok := carrierDecodeFunc(goType, carrier); ok {
		return name
	}
	panic(codegenBug(fmt.Sprintf("age codegen bug: Go type %q carries as %q, which decodeFunc has no arm for", goType, carrier)))
}

// carrierDecodeFunc names the decoder for one scalar carrier, with
// ok=false for a carrier no arm was taught.
func carrierDecodeFunc(goType, carrier string) (string, bool) {
	switch carrier {
	case "bool":
		return "agtypeBool", true
	case "int64":
		// A width narrower than the carrier decodes through the checked
		// narrowing, so the declared width is enforced once here rather
		// than at each of the sites that used to convert (ADR 0037).
		// An instantiated generic is valid both called and passed as a
		// function value, which is what lets every call shape below take
		// this the same way it takes the others.
		if goType != "int64" {
			return "agtypeIntAs[" + goType + "]", true
		}
		return "agtypeInt64", true
	case "float64":
		if goType == "float32" {
			return "agtypeFloat32", true
		}
		return "agtypeFloat64", true
	case "string":
		return "agtypeString", true
	}
	return temporalDecodeFunc(carrier)
}

// temporalDecodeFunc names the decoder for one carrier that decodes
// through a helper of its own — the five temporal ones and UUID, which is
// not a temporal and shares their shape of answer — with ok=false for any
// other text.
func temporalDecodeFunc(carrier string) (string, bool) {
	switch carrier {
	case goInstant:
		return "agtypeInstant", true
	case goDate:
		return "agtypeDate", true
	case goUUID:
		return "agtypeUUID", true
	case goLocalTime:
		return "agtypeLocalTime", true
	case goTime:
		return "agtypeTime", true
	case goDuration:
		return "agtypeDuration", true
	}
	return "", false
}
