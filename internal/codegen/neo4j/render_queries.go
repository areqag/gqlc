package neo4j

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/queryfile"
)

// sourceGroup carries one <name>.cypher.go file's worth of prepared
// queries in emission order. Grouping is by SourceFile basename minus
// extension, in first-appearance order.
type sourceGroup struct {
	filename string
	queries  []codegen.Query
}

// groupBySource groups prepared queries by SourceFile basename in
// first-appearance order (spec §5.5). A query with no SourceFile is
// unreachable at C1 (queryfile always records one) but defensively
// grouped under "queries" so the emission is uniform.
func groupBySource(prepared []codegen.Query) []sourceGroup {
	seen := make(map[string]int)
	var groups []sourceGroup
	for _, p := range prepared {
		base := p.SourceFile
		if base == "" {
			base = "queries"
		}
		base = filepath.Base(base)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		key := stem
		if idx, ok := seen[key]; ok {
			groups[idx].queries = append(groups[idx].queries, p)
			continue
		}
		seen[key] = len(groups)
		groups = append(groups, sourceGroup{
			filename: stem + ".cypher.go",
			queries:  []codegen.Query{p},
		})
	}
	return groups
}

// groupImports computes the C3 per-file import gates for one
// <name>.cypher.go source group. dbtype fires when any column or
// parameter decodes / encodes through a dbtype.<Kind> carrier
// (entity, DATE property, six temporal-column kinds except
// TemporalDateTime, or a list column whose leaf uses dbtype.<Kind>).
// time fires when any column or parameter uses time.Time (TIMESTAMP
// property, TemporalDateTime column, or a list column whose leaf is
// either). fmt fires when any method's body emits a decode wrapper
// (`fmt.Errorf`) — every :one / :many method does, and every write-
// with-projection method does; the C4 :exec three-line body does not
// (spec §5.5).
func groupImports(queries []codegen.Query) (needDbtype, needTime, needFmt, needIter bool) {
	for _, p := range queries {
		if p.Cardinality != queryfile.CardinalityExec {
			// Row-assembly bodies emit fmt.Errorf decode wrappers.
			needFmt = true
		}
		// iter fires on the :iter return type alone — iter.Seq2 is named
		// in the signature, which is the only place this file spells it.
		if p.Cardinality == queryfile.CardinalityIter {
			needIter = true
		}
		nd, nt := queryFieldsNeedImports(p)
		needDbtype = needDbtype || nd
		needTime = needTime || nt
	}
	return needDbtype, needTime, needFmt, needIter
}

// queryFieldsNeedImports reports whether any row or parameter field of
// one prepared query decodes / encodes through a dbtype or time.Time
// carrier.
func queryFieldsNeedImports(p codegen.Query) (needDbtype, needTime bool) {
	for _, f := range p.RowFields {
		nd, nt := columnNeedsImports(f)
		needDbtype = needDbtype || nd
		needTime = needTime || nt
	}
	for _, f := range p.ParamFields {
		nd, nt := goTypeNeedsImports(f.GoType)
		needDbtype = needDbtype || nd
		needTime = needTime || nt
	}
	return needDbtype, needTime
}

// columnNeedsImports reports whether one prepared row needs dbtype /
// time in the enclosing file's import block. The list arm walks the
// row's committed element plan recursively; every other arm delegates
// to a per-kind test on the row's emitted Go type.
func columnNeedsImports(f codegen.Row) (needDbtype, needTime bool) {
	switch f.Kind {
	case codegen.ColumnNode, codegen.ColumnEdge, codegen.ColumnEdgeUnion:
		// edgeUnion decode type-asserts dbtype.Relationship (§5.5); the
		// column's emitted Go type is the sealed interface (not a
		// dbtype.* text), so goTypeNeedsImports does not fire and the
		// need is declared here.
		return true, false
	case codegen.ColumnTemporal, codegen.ColumnProperty:
		return decodeNeedsImports(f.GoType)
	case codegen.ColumnScalar, codegen.ColumnScalarNull, codegen.ColumnAny:
		return false, false
	case codegen.ColumnList:
		return listElemNeedsImports(f.ListElem)
	}
	return false, false
}

// listElemNeedsImports walks a codegen.ListElem tree recursively,
// reporting whether the element decode uses dbtype / time carriers.
// Called by columnNeedsImports for codegen.ColumnList rows; render never sees
// a resolver type. Node / Edge / EdgeUnion arms need dbtype
// unconditionally (dbtype.Node / dbtype.Relationship carriers, §5.5);
// Property / Temporal delegate to goTypeNeedsImports on the arm's
// emitted GoType; List recurses; every other arm needs neither.
func listElemNeedsImports(e *codegen.ListElem) (needDbtype, needTime bool) {
	if e == nil {
		return false, false
	}
	switch e.Kind {
	case codegen.ColumnNode, codegen.ColumnEdge, codegen.ColumnEdgeUnion:
		return true, false
	case codegen.ColumnProperty, codegen.ColumnTemporal:
		return decodeNeedsImports(e.GoType)
	case codegen.ColumnList:
		return listElemNeedsImports(e.Nested)
	case codegen.ColumnScalar, codegen.ColumnScalarNull, codegen.ColumnAny:
		// bare `any` / plain scalar carriers — no dbtype / time.
		return false, false
	}
	return false, false
}

// goTypeNeedsImports reports whether a Go type text names dbtype or
// time. Both are tests on the LEAF, because a package qualifier can only
// appear there: leafType strips the slice prefixes and the
// element-nullability stars alike, so `[]*time.Time` answers the same as
// `time.Time` rather than falling through as a text equal to neither.
func goTypeNeedsImports(ty string) (bool, bool) {
	leaf := leafType(ty)
	return strings.HasPrefix(leaf, "dbtype."), leaf == "time.Time"
}

// decodeNeedsImports is goTypeNeedsImports for a decode position, where
// the imports follow the carrier the driver hands over rather than the
// type text the column is emitted as. A neutral temporal carrier (ADR
// 0033) names no package, and yet the site asserts or requests its
// dbtype counterpart before converting.
//
// A bind position takes the plain test instead: a parameter of a
// neutral carrier reaches the driver through from<X>, whose dbtype
// mention lives in temporal_neo4j.go. Answering true for it would put
// an import in the file that nothing there names.
func decodeNeedsImports(ty string) (bool, bool) {
	needDbtype, needTime := goTypeNeedsImports(ty)
	return needDbtype || isTemporalCarrier(leafType(ty)), needTime
}

// renderCypherFile emits one <name>.cypher.go file (spec §5.5). Per
// query in order: query-text const, Params struct (if any), Row struct
// (if any), method. The withDbtype flag toggles the dbtype import; the
// withTime flag toggles the time-stdlib import (C3, for TIMESTAMP /
// TemporalDateTime carriers). The withFmt flag toggles the fmt import
// (C4: a write-only file whose queries are all :exec emits no
// fmt.Errorf wrapper, so fmt is elided). The row-assembly template
// inlines the per-kind decode arm.
func renderCypherFile(pkg string, queries []codegen.Query, withDbtype, withTime, withFmt, withIter bool, target driverTarget) []byte {
	var b strings.Builder
	b.WriteString(codegen.Header())
	b.WriteString("package ")
	b.WriteString(pkg)
	b.WriteString("\n\n")
	writeCypherFileImports(&b, withDbtype, withTime, withFmt, withIter, target)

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

// writeCypherFileImports writes the import block of one <name>.cypher.go
// file.
func writeCypherFileImports(b *strings.Builder, withDbtype, withTime, withFmt, withIter bool, target driverTarget) {
	// Import order per goimports: stdlib first (context, fmt, iter, time),
	// then third-party (neo4j, dbtype). A single grouped import ()
	// block keeps gofmt output stable.
	b.WriteString("import (\n\t\"context\"\n")
	if withFmt {
		b.WriteString("\t\"fmt\"\n")
	}
	if withIter {
		b.WriteString("\t\"iter\"\n")
	}
	if withTime {
		b.WriteString("\t\"time\"\n")
	}
	b.WriteString("\n\t\"" + target.neo4jImport + "\"\n")
	if withDbtype {
		b.WriteString("\t\"" + target.dbtypeImport + "\"\n")
	}
	b.WriteString(")\n\n")
}

// writeParamsStruct writes the <Method>Params struct of a query taking
// two or more parameters; a query with fewer takes its parameter bare.
func writeParamsStruct(b *strings.Builder, p codegen.Query) {
	if len(p.ParamFields) < 2 {
		return
	}
	fmt.Fprintf(b, "type %sParams struct {\n", p.MethodName)
	for _, f := range p.ParamFields {
		b.WriteString("\t")
		b.WriteString(f.Field)
		b.WriteString(" ")
		if f.Nullable {
			b.WriteString("*")
		}
		b.WriteString(f.GoType)
		b.WriteString("\n")
	}
	b.WriteString("}\n\n")
}

// writeRowStruct writes the <Method>Row struct of a query projecting two
// or more columns; a single-column projection returns its column bare.
func writeRowStruct(b *strings.Builder, p codegen.Query) {
	if len(p.RowFields) < 2 {
		return
	}
	fmt.Fprintf(b, "type %sRow struct {\n", p.MethodName)
	for _, f := range p.RowFields {
		b.WriteString("\t")
		b.WriteString(f.Field)
		b.WriteString(" ")
		// EdgeUnion columns emit the bare interface, never
		// pointer-to-interface — even when nullable (§3.3).
		if f.Nullable && f.Kind != codegen.ColumnEdgeUnion {
			b.WriteString("*")
		}
		b.WriteString(f.GoType)
		b.WriteString("\n")
	}
	b.WriteString("}\n\n")
}

// writeMethodSignature writes one `MethodName(ctx context.Context,
// ...) (Return, error)` line — used both by the interface entry in
// querier.go and by the method definition in <name>.cypher.go. C4
// adds the :exec arm: the return list collapses to a bare `error`
// (no rows-to-decode).
func writeMethodSignature(b *strings.Builder, p codegen.Query) {
	b.WriteString(p.MethodName)
	b.WriteString("(ctx context.Context")
	switch len(p.ParamFields) {
	case 0:
		// bare arg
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
		b.WriteString(") ")
		b.WriteString(returnTypeText(p))
		return
	case queryfile.CardinalityOne, queryfile.CardinalityMany:
	}
	b.WriteString(") (")
	b.WriteString(returnTypeText(p))
	b.WriteString(", error)")
}

// rowElemText is the Go type of one decoded row: the column's own type
// for a single-column projection, the derived Row struct otherwise.
func rowElemText(p codegen.Query) string {
	if len(p.RowFields) != 1 {
		return p.MethodName + "Row"
	}
	elem := ""
	// Nullable columns wrap the emitted Go type in a pointer, EXCEPT
	// edgeUnion columns whose emitted type is a sealed interface —
	// nil is the natural absence value for an interface, and
	// pointer-to-interface is the Go anti-pattern ADR 0010 D3
	// Resolved (lines 343–345) forbids (§3.3).
	if p.RowFields[0].Nullable && p.RowFields[0].Kind != codegen.ColumnEdgeUnion {
		elem = "*"
	}
	return elem + p.RowFields[0].GoType
}

// returnTypeText composes the return-type text for a prepared query.
// :one → T or MethodRow; :many → []T or []MethodRow; :iter →
// iter.Seq2[T, error]. Bare-value shape used for single-column
// projections; struct shape otherwise.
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

// zeroValueText composes the zero-value expression for a prepared
// query's return type, matching the emitted method signature (§5.3).
// :many always returns a slice, whose zero value is nil. :one returns
// T (single column) or MethodRow (multi-column) — the T's zero value
// (or nil for a nullable pointer T; entity struct's zero-composite for
// a bare-value entity column). C3 extends the switch to temporals
// (dbtype.Kind{} / time.Time{}), lists (nil), scalars (bool/int64/
// float64/string), map (nil), and any (nil).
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
	// A single-column projection's return type is the column's own.
	f := p.RowFields[0]
	if f.Nullable {
		return "nil"
	}
	switch f.Kind {
	case codegen.ColumnNode, codegen.ColumnEdge:
		return f.GoType + "{}"
	case codegen.ColumnTemporal:
		return f.GoType + "{}"
	case codegen.ColumnList:
		return "nil"
	case codegen.ColumnAny, codegen.ColumnScalarNull, codegen.ColumnEdgeUnion:
		// edgeUnion single-column return type is the interface; its
		// zero value is nil (§3.1 / §5.5). codegen.ColumnScalarNull is
		// unreachable at the top level today (Phase B routes
		// ScalarNull to codegen.ColumnAny) but listed for exhaustive-switch
		// discipline.
		return "nil"
	case codegen.ColumnProperty, codegen.ColumnScalar:
		// Fall through to the per-Go-type dispatch below.
	}
	return goTypeZeroText(f.GoType)
}

// goTypeZeroText is the zero-value expression of a property or scalar
// column's emitted Go type.
func goTypeZeroText(goType string) string {
	if strings.HasPrefix(goType, "[]") {
		// A slice-carried property column: a VECTOR (ADR 0051) or BYTES.
		// A LIST property never lands here — it is ColumnList, whose arm
		// above answers nil already — and the default arm's numeric 0
		// does not compile against a slice return.
		return "nil"
	}
	switch goType {
	case "string":
		return `""`
	case "bool":
		return "false"
	case "float32", "float64":
		return "0"
	case "map[string]any":
		return "nil"
	case "any":
		return "nil"
	case "time.Time", "Date", "Time", "LocalTime",
		"LocalDateTime", "Duration", codegen.UUIDCarrier:
		// The six temporal property widths carry a struct, whose zero
		// is a composite literal and not the numeric zero the default
		// arm spells. zeroValueText's ColumnTemporal arm does not
		// cover them: that is the kind a temporal *expression* takes, and a
		// projection of a stored TIMESTAMP property is ColumnProperty.
		// Unreached until a fixture ran a :one over one, at which point
		// the emitted `return 0, err` did not compile. UUID is an array
		// rather than a struct and is here on the same ground.
		return goType + "{}"
	default:
		return "0"
	}
}

// writeMethod writes the method definition + body (spec §5.3 / §5.5).
// C4 adds the :exec arm: three-line body (run, discard rows, return
// error) with no Row-struct decoding.
func writeMethod(b *strings.Builder, p codegen.Query) {
	// Doc comment: first 3 lines of query text, prefixed "//   ".
	writeDocComment(b, p)
	b.WriteString("func (q *queries) ")
	writeMethodSignature(b, p)
	b.WriteString(" {\n")

	// Three named arms and no `default`, matching the AGE side, whose
	// writeMethod carries the full account of what that buys and what it
	// does not. The short version: `exhaustive` checks a switch carrying no
	// `default` (.golangci.yml sets default-signifies-exhaustive), and the
	// silence an unnamed member gets instead is a backstop behind
	// codegen.Prepare's cardinality gate rather than a diagnostic anyone
	// meets, because generate calls Prepare before it renders.
	//
	// This side was an if/else until bd gqlc-h08nx, so `exhaustive` could
	// not see it at all and the trailing `else` answered for CardinalityMany
	// and for any member added later alike. Measured 2026-09-03: deleting
	// the CardinalityOne arm reds this line by name.
	//
	// :exec keeps its own body writer rather than an early return. The
	// return was only there to skip writeRunCall, which the switch now does
	// structurally, and an arm that returns from writeMethod would take the
	// closing brace with it.
	switch p.Cardinality {
	case queryfile.CardinalityExec:
		writeExecBody(b, p)
	case queryfile.CardinalityOne:
		writeRunCall(b, p)
		writeOneBody(b, p)
	case queryfile.CardinalityMany:
		writeRunCall(b, p)
		writeManyBody(b, p)
	case queryfile.CardinalityIter:
		writeIterBody(b, p)
	}
	b.WriteString("}\n")
}

// failExit is how one decoder emission leaves its enclosing function when a
// column will not decode. The decoder family below is shared by every
// cardinality, and the cardinalities disagree only about this: a :one/:many
// body is a method returning `(T, error)`, while a :iter body decodes inside
// a `func(*neo4j.Record, error) bool` callback where `return zero, err` does
// not compile. Threading the exit is what keeps ONE decoder family rather
// than a second copy per cardinality.
//
// It is a pair of strings rather than a func(string) string because each of
// the ~34 emission sites composes its error expression inside its own
// fmt.Fprintf format — open and close drop in as two more %s verbs, leaving
// every format string otherwise as it was.
type failExit struct {
	open  string
	close string
}

// pairExit is the exit for a body that returns `(T, error)`. It is
// byte-identical to what the family emitted before the exit was a parameter,
// which is what makes the golden diff the proof that threading it changed no
// :one/:many/:exec output: zeroExpr is the same `zero` those call sites used
// to pass.
func pairExit(zeroExpr string) failExit {
	return failExit{open: "return " + zeroExpr + ", "}
}

// yieldExit is the exit for a decode running inside the streaming seam's
// per-record callback. The error reaches the consumer as the sequence's last
// item, and `false` stops the seam — a decode failure ends the stream rather
// than skipping the row, so no consumer can mistake a short sequence for the
// whole result.
func yieldExit(zeroExpr string) failExit {
	return failExit{open: "yield(" + zeroExpr + ", ", close: ")\nreturn false"}
}

// writeIterBody emits the :iter body: a closure returning the sequence,
// whose own body drives the streaming seam and decodes one record per
// yield. No writeRunCall — :iter does not materialise, so there are no
// `records` to bind, and the parameter prelude moves INSIDE the returned
// closure because a binding failure has nowhere to go until the consumer
// ranges (the method itself returns no error).
//
// The func literal's parameter is named `yield`; the `func(Row, error)
// bool` inside the emitted iter.Seq2 TYPE keeps its parameters UNNAMED.
// That is deliberate: emitscan's FreeIdents reports a parameter name in
// a func *type* as free (bd gqlc-db0e), so naming them would put a model
// type's name into the free set and red the capture sweep as a false
// positive. It costs nothing to leave them unnamed.
//
// The decode is written STRAIGHT into the callback, through the same
// decoder family the other bodies use, with yieldExit supplying its
// failure form. An earlier draft wrapped it in an immediately-invoked
// `func() (Row, error)` so the family's own `return <zero>, err` would
// compile unchanged inside a callback returning bool — that emits a
// function literal whose results name a prepared entity, which is what
// TestEmittedClosuresNameNoEntityAndCompareNoString refuses: the census
// stands behind a claim that the emitted closures fill no decoder, and a
// closure returning a decoded Person is one. Parameterising the family's
// exit is what makes it cardinality-agnostic instead.
func writeIterBody(b *strings.Builder, p codegen.Query) {
	elem := rowElemText(p)
	zero := zeroValueText(p)
	exit := yieldExit(zero)
	fmt.Fprintf(b, "\treturn func(yield func(%s, error) bool) {\n", elem)

	// A fallible parameter binding is reported through the sequence, so
	// its failure yields once and stops rather than returning. It is the
	// sequence's OWN closure this sits in, not the per-record callback, so
	// the stop is a bare `return` and not exit's `return false`.
	hoisted := writeParamPrelude(b, p, fmt.Sprintf("yield(%s, err)\n\t\treturn", zero))

	fmt.Fprintf(b, "\t\tq.db.stream(ctx, %s, %s, func(record *neo4j.Record, err error) bool {\n",
		codegen.QueryTextConst(p), paramsMapText(p, hoisted))
	// Every error the seam delivers ends the sequence: one yield, then
	// false. Continuing past an error would let a consumer append a row
	// decoded from a record the server never sent.
	fmt.Fprintf(b, "\t\t\tif err != nil {\n\t\t\t\t%serr%s\n\t\t\t}\n", exit.open, exit.close)

	if len(p.RowFields) == 1 {
		writeSingleColumnDecodeIndent(b, p, p.RowFields[0], "record", exit, "\t\t\treturn yield(", ", nil)\n", "\t\t\t")
		b.WriteString("\t\t})\n\t}\n")
		return
	}
	fmt.Fprintf(b, "\t\t\tvar out %sRow\n", p.MethodName)
	for _, f := range p.RowFields {
		writeSingleColumnDecodeIndent(b, p, f, "record", exit, "\t\t\tout."+f.Field+" = ", "\n", "\t\t\t")
	}
	b.WriteString("\t\t\treturn yield(out, nil)\n")
	b.WriteString("\t\t})\n")
	b.WriteString("\t}\n")
}

// writeExecBody writes the :exec body: run, discard the rows, return the
// error. No Row-struct decoding, and no writeRunCall — an :exec method has
// no rows to bind, so it calls run inline and keeps the error alone.
func writeExecBody(b *strings.Builder, p codegen.Query) {
	hoisted := writeParamPrelude(b, p, "return err")
	// `=` rather than `:=` once a prelude ran: the prelude declared err,
	// and `_, err :=` beside it declares no new variable, which does not
	// compile. The row bodies below need no such care — `records` is new
	// on every path.
	assign := ":="
	if len(hoisted) > 0 {
		assign = "="
	}
	fmt.Fprintf(b, "\t_, err %s q.db.run(ctx, %s, %s, %s)\n", assign, codegen.QueryTextConst(p), paramsMapText(p, hoisted), accessModeText(p.IsWrite))
	b.WriteString("\treturn err\n")
}

// accessModeText picks the fourth q.db.run argument (spec §1.1).
// Dispatch is on committed data — codegen.Query.IsWrite — never on
// Validated.Statement.
func accessModeText(isWrite bool) string {
	if isWrite {
		return "neo4j.AccessModeWrite"
	}
	return "neo4j.AccessModeRead"
}

// writeDocComment emits the per-method doc comment: the method name
// and the first 3 lines of the query text, prefixed //   .
func writeDocComment(b *strings.Builder, p codegen.Query) {
	fmt.Fprintf(b, "// %s executes the %s query.\n//\n", p.MethodName, p.MethodName)
	lines := strings.Split(strings.TrimRight(p.SourceText, "\n"), "\n")
	limit := 3
	if len(lines) < limit {
		limit = len(lines)
	}
	for i := 0; i < limit; i++ {
		fmt.Fprintf(b, "//   %s\n", lines[i])
	}
	if len(lines) > 3 {
		b.WriteString("//   ...\n")
	}
	if p.Cardinality == queryfile.CardinalityIter {
		b.WriteString(codegen.IterHoldDoc)
	}
}

// writeRunCall emits the `records, err := q.db.run(...)` prelude.
// C4 threads the access mode dispatch per Validated.Statement (§5.5);
// the C1 hardcoded neo4j.AccessModeRead retires.
func writeRunCall(b *strings.Builder, p codegen.Query) {
	hoisted := writeParamPrelude(b, p, fmt.Sprintf("return %s, err", zeroValueText(p)))
	fmt.Fprintf(b, "\trecords, err := q.db.run(ctx, %s, %s, %s)\n", codegen.QueryTextConst(p), paramsMapText(p, hoisted), accessModeText(p.IsWrite))
	fmt.Fprintf(b, "\tif err != nil {\n\t\treturn %s, err\n\t}\n", zeroValueText(p))
}

// paramsMapText composes the driver-binding map literal. C3 extends
// the per-field expression with the FLOAT32 encode-widen contract:
// map[string]any{"x": float64(x)} for a float32 parameter, symmetric
// with the decode-narrow site (§5.5). Narrow-integer parameters keep
// the widen pattern (int64(v)) — the driver accepts the wider carrier.
// Nullable parameters go through binParamExpr, which handles the
// nil-pointer case by binding a bare nil literal.
// hoisted names the local a fallible binding was evaluated into by
// writeParamPrelude, keyed by the parameter's wire name; it is nil when
// the query has no fallible parameter, which is every query that declares
// no closed union.
func paramsMapText(p codegen.Query, hoisted map[string]string) string {
	if len(p.ParamFields) == 0 {
		return "nil"
	}
	var b strings.Builder
	b.WriteString("map[string]any{")
	for i, f := range p.ParamFields {
		if i > 0 {
			b.WriteString(", ")
		}
		access := codegen.ParamArg
		if len(p.ParamFields) > 1 {
			access = codegen.ParamArg + "." + f.Field
		}
		bind := paramBindExpr(f, access)
		if local, ok := hoisted[f.RawName]; ok {
			bind = local
		}
		fmt.Fprintf(&b, "%q: %s", f.RawName, bind)
	}
	b.WriteString("}")
	return b.String()
}

// paramBindExpr renders the driver-binding expression for one prepared
// parameter, given its access expression (a bare local for the single-
// param method form, or arg.Field for the multi-param form). Nullable
// parameters pass through unchanged (the driver accepts a nil pointer
// as SQL null). Non-nullable narrow-integer / float32 widen to their
// driver carrier via a Go conversion. Every other type binds bare.
//
// The neutral temporal carriers (ADR 0033) are the exception on both
// arms: they are gqlc's own structs, which the driver's reflective
// parameter marshalling has no encoding for, so each converts to its
// dbtype counterpart first. That includes the nullable arm, where the
// pass-the-pointer-through shape does not survive — *Date reaches the
// same reflective path as Date, one dereference later. TIMESTAMP's
// time.Time is an exception on both arms too, which the driver does pack
// but in a zone the server may refuse (renderTimestampConversions).
//
// Slices are asked separately, and must not be routed through
// driverCarrier: that function answers which neo4j.GetRecordValue[T] the
// driver hands a value back in, which is a decode question. Its answer
// for a list is []any, and rendering that as a widen produced
// `[]any(arg)` — not a Go conversion at all, so any query with a list
// parameter emitted a package that did not compile (bd gqlc-hrls).
func paramBindExpr(f codegen.Param, access string) string {
	if expr, ok := wrappedBindExpr(f, access); ok {
		return expr
	}
	if isAnyValueCarrier(f.GoType) {
		// Nullable or not: fromAnyValue's pointer arms answer a nil
		// *any or *[]any with the Cypher null.
		return fmt.Sprintf("fromAnyValue(%s)", access)
	}
	if isSliceType(f.GoType) {
		return sliceParamBindExpr(f.GoType, f.Width, f.Nullable, access)
	}
	if f.GoType == timestampCarrier {
		if f.Nullable {
			return fmt.Sprintf("from%sPtr(%s)", timestampHelper, access)
		}
		return fmt.Sprintf("from%s(%s)", timestampHelper, access)
	}
	if f.Nullable {
		return nullableScalarBindExpr(f, access)
	}
	if outrangesTheSignedCarrier(f.GoType) {
		return access
	}
	carrier := driverCarrier(f.GoType)
	if carrier != f.GoType {
		return widenExpr(f.GoType, f.Width, access)
	}
	return access
}

// nullableScalarBindExpr is paramBindExpr's answer for a nullable
// parameter that is neither a union, an ANY carrier, a slice nor a
// TIMESTAMP.
func nullableScalarBindExpr(f codegen.Param, access string) string {
	if isNeutralCarrier(f.GoType) {
		return fmt.Sprintf("from%sPtr(%s)", f.GoType, access)
	}
	if codegen.IsDeclaredRecord(f.GoType, f.Width) {
		// A declared record is in the temporal carriers' position
		// rather than in the pass-the-pointer-through one: packX's
		// reflect.Ptr arm indirects to a struct and hands it to
		// packStruct, which raises UnsupportedTypeError for a struct
		// it does not know. So the nil-to-Cypher-null job belongs to
		// an emitted wrapper here too, one indirection earlier than
		// the shape below survives.
		return fmt.Sprintf("encode%sPtr(%s)", codegen.RecordHelperSuffix(f.Width), access)
	}
	// Uniform: pass the pointer through as-is. A nil pointer binds
	// Cypher null via the driver's parameter marshalling.
	return access
}

// wrappedBindExpr renders the binding of a parameter whose width carries
// as a Go type that must not be bound by its type alone, and reports that
// it did: a vector, then a closed union or a list of one.
//
// The vector is asked first, and of its width, because its []T carrier is
// the text the slice test below reads as a LIST: bound as one, the server
// would store a list where the schema declared a vector (ADR 0051).
func wrappedBindExpr(f codegen.Param, access string) (string, bool) {
	if !isVector(f.Width) {
		return unionBindExpr(f, access)
	}
	if f.Nullable {
		return fmt.Sprintf("fromVectorPtr(%s)", access), true
	}
	return fmt.Sprintf("fromVector(%s)", access), true
}

// unionBindExpr renders the binding for a parameter whose declared width
// IS a closed union, or is a list of one, and reports that it did.
//
// Asked BEFORE the slice test below it, because a LIST<UNION<…>> carries
// as `[]any` — a text isSliceType deliberately excludes, since an ANY
// element is already the value the driver packs. A union element is not:
// it is validated against a declared member set before it reaches the
// wire, which is what declaring the members buys (spec §4).
//
// Every expression this renders is FALLIBLE — it answers (value, error),
// not a value — so a caller placing it inside the parameter map literal
// would emit a file that does not compile. paramBindIsFallible is the
// question, and writeParamPrelude is the answer: the binding is hoisted
// into a statement above the run call and the map names the local.
func unionBindExpr(f codegen.Param, access string) (string, bool) {
	switch {
	case codegen.IsDeclaredUnion(f.GoType, f.Width):
		suffix := codegen.UnionHelperSuffix(f.Width)
		if f.Nullable {
			return fmt.Sprintf("encode%sPtr(%s)", suffix, access), true
		}
		return fmt.Sprintf("encode%s(%s)", suffix, access), true
	case isUnionList(f.GoType, f.Width):
		suffix := codegen.UnionHelperSuffix(f.Width.Elem())
		if f.Nullable {
			return fmt.Sprintf("encode%sListPtr(%s)", suffix, access), true
		}
		return fmt.Sprintf("encode%sList(%s)", suffix, access), true
	}
	return "", false
}

// paramBindIsFallible reports whether the expression paramBindExpr
// rendered for this parameter answers (value, error) rather than a value.
//
// Exactly the bindings that route through a union's validation, directly
// or through a record field: a closed union refuses a value outside its
// declared member set at BIND time (spec §4), and every encode helper
// standing above one inherits that refusal. Every other binding on this
// backend is total — a widen is a Go conversion and a temporal or record
// encode is a field copy — so a hoisted local and an ignored error would
// be plumbing nothing can raise.
//
// codegen.ReachesUnion is asked of the WIDTH rather than the carrier text
// for IsDeclaredUnion's reason: `any` is also ANY VALUE's carrier and
// `[]any` also LIST<ANY>'s, and neither has a member set to validate
// against.
func paramBindIsFallible(f codegen.Param) bool {
	return codegen.ReachesUnion(f.Width)
}

// writeParamPrelude emits the statements a fallible parameter binding
// owes before the run call, and answers the expression each parameter
// binds through: a hoisted local for the fallible ones, the ordinary
// inline expression for the rest.
//
// Hoisted rather than inlined because the parameter map is a composite
// LITERAL, which has no room for an error check — and the error is the
// whole of what a closed union's bind-time validation buys. failReturn is
// the site's own `return …` line, because an :exec method returns one
// value where the row methods return two.
//
// The locals are positional, and so the generator's own: no identifier a
// schema or a query text chose reaches a body's scope through one.
func writeParamPrelude(b *strings.Builder, p codegen.Query, failReturn string) map[string]string {
	var hoisted map[string]string
	for i, f := range p.ParamFields {
		if !paramBindIsFallible(f) {
			continue
		}
		access := codegen.ParamArg
		if len(p.ParamFields) > 1 {
			access = codegen.ParamArg + "." + f.Field
		}
		local := fmt.Sprintf("param%d", i)
		fmt.Fprintf(b, "\t%s, err := %s\n", local, paramBindExpr(f, access))
		fmt.Fprintf(b, "\tif err != nil {\n\t\t%s\n\t}\n", failReturn)
		if hoisted == nil {
			hoisted = make(map[string]string, len(p.ParamFields))
		}
		hoisted[f.RawName] = local
	}
	return hoisted
}

// outrangesTheSignedCarrier reports whether a Go integer width holds
// values the driver's signed int64 carrier does not, which is true of
// uint64 and of uint on a 64-bit platform and of nothing else.
//
// Such a parameter binds bare, and that is a refusal rather than a
// permission. The driver checks this itself — packX and packV route
// `case reflect.Uint64, reflect.Uint` to packer.Uint64, whose
// checkOverflowInt raises an OverflowError above math.MaxInt64 and whose
// error outgoing.end feeds to onPackErr, failing the send. But the check
// sits on the uint64 entry point alone, so an emitted int64(v) reached it
// as an already-wrapped negative int64 and it could not fire: gqlc's own
// conversion was disarming the driver's guard, and the value the store
// then held was one the caller never wrote (bd gqlc-tzjqu).
//
// uint8, uint16 and uint32 are deliberately absent. Every one of their
// values fits int64, so their widen cannot lose one.
func outrangesTheSignedCarrier(goType string) bool {
	return goType == "uint64" || goType == "uint"
}

// sliceParamBindExpr renders the binding for a list parameter.
//
// Read off the driver's packer at v5.28.4 and v6.2.0
// (neo4j/internal/bolt/outgoing.go), which both have this shape: packX's
// reflect.Slice arm names five slice types it packs directly and ends in
// a default that walks ANY other slice element by element through packV,
// and packV handles bool, every int and uint width, both float widths,
// string, pointers and nested slices. So the widening the scalar arms
// here do per value, the packer already does per element, and a list
// reaches the wire needing no conversion at all. That covers the nullable
// case too: packX's reflect.Ptr arm indirects to the slice and packs it,
// and a nil pointer packs as the Cypher null the schema declared.
//
// The one value packV cannot reach is a struct the driver does not know.
// packStruct's cases are dbtype.Point2D/3D, time.Time and the five dbtype
// temporals, and its default raises UnsupportedTypeError. gqlc's neutral
// carriers are not among them, so a list whose leaf is one of those five
// is the sole list shape still owing a conversion — per element, into the
// driver's own array carrier, mirroring the per-element narrow the decode
// side has had since walkListElemBody.
//
// time.Time IS among them, and owes a conversion anyway: packStruct sends
// its location's name as a zone id the server may refuse, and a *time.Time
// element is no case there at all (renderTimestampConversions has both). A
// pointer to a scalar takes packV's indirecting branch, so []*int32 and the
// rest bind bare.
func sliceParamBindExpr(goType string, width graph.PropertyType, nullable bool, access string) string {
	leaf, leafWidth := leafType(goType), leafWidth(width)
	var helper string
	switch {
	case isNeutralCarrier(leaf):
		helper = temporalListHelper(leaf, listElemIsNullable(goType))
	case leaf == timestampCarrier:
		helper = temporalListHelper(timestampHelper, listElemIsNullable(goType))
	case codegen.IsDeclaredRecord(leaf, leafWidth):
		// The second leaf packStruct refuses, and it arrives here for
		// exactly the reason the paragraph above gives: packV walks the
		// slice element by element, and each element is a struct the
		// driver has no encoding for. LIST<RECORD<ANY>> is excluded by
		// isDeclaredRecord rather than by the kind, because its elements
		// are map[string]any and packV's default reaches packX's map arm
		// unaided.
		helper = "encode" + codegen.RecordHelperSuffix(leafWidth) + "List"
	default:
		return access
	}
	if nullable {
		helper += "Ptr"
	}
	return fmt.Sprintf("%s(%s)", helper, access)
}

// leafWidth strips the list levels off a declared width, yielding the
// element width the per-element helpers are NAMED from. The width-side
// mirror of leafType, and the two are asked together at every site: a
// disagreement between them would name a helper for one width while the
// carrier text held another.
func leafWidth(pt graph.PropertyType) graph.PropertyType {
	for pt.Kind() == graph.KindList {
		pt = pt.Elem()
	}
	return pt
}

// writeOneBody emits the :one arity-check + per-column decode + return.
func writeOneBody(b *strings.Builder, p codegen.Query) {
	zero := zeroValueText(p)
	fmt.Fprintf(b, "\tif len(records) == 0 {\n\t\treturn %s, ErrNoRows\n\t}\n", zero)
	fmt.Fprintf(b, "\tif len(records) > 1 {\n\t\treturn %s, ErrMultipleResults\n\t}\n", zero)

	if len(p.RowFields) == 1 {
		f := p.RowFields[0]
		writeSingleColumnDecode(b, p, f, "records[0]", pairExit(zero), "\treturn ", ", nil\n")
		return
	}

	fmt.Fprintf(b, "\tvar row %sRow\n", p.MethodName)
	for _, f := range p.RowFields {
		writeSingleColumnDecode(b, p, f, "records[0]", pairExit(zero), "\trow."+f.Field+" = ", "\n")
	}
	b.WriteString("\treturn row, nil\n")
}

// writeManyBody emits the :many loop + per-column decode + return.
func writeManyBody(b *strings.Builder, p codegen.Query) {
	var elem string
	if len(p.RowFields) == 1 {
		// EdgeUnion columns emit the bare interface, never
		// pointer-to-interface — even when nullable (§3.3).
		if p.RowFields[0].Nullable && p.RowFields[0].Kind != codegen.ColumnEdgeUnion {
			elem = "*"
		}
		elem += p.RowFields[0].GoType
	} else {
		elem = p.MethodName + "Row"
	}
	fmt.Fprintf(b, "\tout := make([]%s, 0, len(records))\n", elem)
	b.WriteString("\tfor _, record := range records {\n")

	if len(p.RowFields) == 1 {
		f := p.RowFields[0]
		writeSingleColumnDecode(b, p, f, "record", pairExit("nil"), "\t\tout = append(out, ", ")\n")
	} else {
		fmt.Fprintf(b, "\t\tvar row %sRow\n", p.MethodName)
		for _, f := range p.RowFields {
			writeSingleColumnDecodeIndent(b, p, f, "record", pairExit("nil"), "\t\trow."+f.Field+" = ", "\n", "\t\t")
		}
		b.WriteString("\t\tout = append(out, row)\n")
	}

	b.WriteString("\t}\n")
	b.WriteString("\treturn out, nil\n")
}

// writeSingleColumnDecode emits one column's GetRecordValue call + err
// handling + nullability check + assign/return line, at the standard
// method-body indent level.
func writeSingleColumnDecode(b *strings.Builder, p codegen.Query, f codegen.Row, recordExpr string, exit failExit, assignPrefix, assignSuffix string) {
	writeSingleColumnDecodeIndent(b, p, f, recordExpr, exit, assignPrefix, assignSuffix, "\t")
}

// writeSingleColumnDecodeIndent is writeSingleColumnDecode's inner
// variant, taking the block indent explicitly so the :many loop body
// can indent one level deeper.
//
// neo4j.GetRecordValue's T constraint is a narrow union (bool, int64,
// float64, string, plus driver types); Go's arbitrary numeric widths
// (int8..int32, int, uint*, float32) are NOT in it. C1's approach:
// decode via the driver's native carrier (int64 for every integer
// family, float64 for every float family), then narrow with a plain
// Go conversion. This matches sqlc's approach for narrow-width columns
// (its Int64 carrier + cast). Widening is safe; narrowing is the
// caller's contract per the schema author's declared width (FLOAT32
// schema-width contract is C3's business per §5.1).
func writeSingleColumnDecodeIndent(b *strings.Builder, p codegen.Query, f codegen.Row, recordExpr string, exit failExit, assignPrefix, assignSuffix, indent string) {
	site := columnDecodeSite{
		b:            b,
		p:            p,
		f:            f,
		recordExpr:   recordExpr,
		exit:         exit,
		assignPrefix: assignPrefix,
		assignSuffix: assignSuffix,
		indent:       indent,
		varName:      columnValueName(p, f),
	}
	switch f.Kind {
	case codegen.ColumnNode, codegen.ColumnEdge:
		writeEntityColumnDecodeIndent(site)
		return
	case codegen.ColumnAny, codegen.ColumnScalarNull:
		// codegen.ColumnScalarNull at the top level is unreachable today (Phase B
		// routes ScalarNull to codegen.ColumnAny), but shares codegen.ColumnAny's
		// record.Get lane and is listed for exhaustive-switch discipline.
		writeAnyColumnDecodeIndent(site)
		return
	case codegen.ColumnList:
		writeListColumnDecodeIndent(site)
		return
	case codegen.ColumnEdgeUnion:
		writeEdgeUnionColumnDecodeIndent(site)
		return
	case codegen.ColumnProperty:
		// A property of no declared shape rides no driver carrier, so
		// there is no neo4j.GetRecordValue[T] for it to go through:
		// `any` is a member of neither neo4j.PropertyValue nor
		// neo4j.RecordValue, and GetRecordValue[any] does not compile.
		// The same rule the entity path states as ridesADriverCarrier
		// and the element path as carriesElemBare, one axis up.
		if codegen.IsDeclaredUnion(f.GoType, f.Width) {
			writeUnionColumnDecodeIndent(site)
			return
		}
		if isVector(f.Width) {
			writeVectorColumnDecodeIndent(site)
			return
		}
		if !ridesADriverCarrier(f.GoType) {
			writeAnyColumnDecodeIndent(site)
			return
		}
	case codegen.ColumnTemporal, codegen.ColumnScalar:
		// Fall through to the GetRecordValue + narrow-convert path below.
	}
	writeCarrierColumnDecodeIndent(site)
}

// columnDecodeSite is one column's place in a row assembly, built once by
// writeSingleColumnDecodeIndent and handed whole to whichever column
// writer the column's kind selects: the builder, the query and row the
// failure wording names, the record expression the column is read from,
// how a failing decode leaves the method, the assignment the decoded
// value lands in, the block indent, and the local it is bound to.
type columnDecodeSite struct {
	b            *strings.Builder
	p            codegen.Query
	f            codegen.Row
	recordExpr   string
	exit         failExit
	assignPrefix string
	assignSuffix string
	indent       string
	varName      string
}

// writeAssign emits the caller-supplied `<prefix><value><suffix>` line at
// `indent + extraIndent`. assignPrefix arrives with the outer indent
// already baked in, so that much of it is dropped and the indent laid
// down here instead, which is what lets one arm sit a level deeper than
// its caller's baseline.
func (site columnDecodeSite) writeAssign(extraIndent, valueExpr string) {
	site.b.WriteString(site.indent)
	site.b.WriteString(extraIndent)
	site.b.WriteString(site.assignPrefix[len(site.indent):])
	site.b.WriteString(valueExpr)
	site.b.WriteString(site.assignSuffix)
}

// columnValueName is the local the decoded column f lands in: the bare
// `value` for a single-column projection, the positional valueName of
// f's index in the Row otherwise.
func columnValueName(p codegen.Query, f codegen.Row) string {
	if len(p.RowFields) <= 1 {
		return "value"
	}
	for i, r := range p.RowFields {
		if r.ColumnName == f.ColumnName && r.Field == f.Field {
			return valueName(i)
		}
	}
	return "value"
}

// writeCarrierColumnDecodeIndent emits the GetRecordValue arm of the row
// assembly, for the column kinds that ride a driver carrier.
func writeCarrierColumnDecodeIndent(site columnDecodeSite) {
	// codegen.ColumnProperty / codegen.ColumnTemporal / codegen.ColumnScalar all use GetRecordValue
	// with the driver-carrier + narrow-convert pattern. Temporals /
	// scalars have carrier == GoType; property FLOAT32 narrows float64 →
	// float32; property narrow-int narrows int64 → intN.
	carrier := driverCarrier(site.f.GoType)
	fmt.Fprintf(site.b, "%s%s, isNil, err := neo4j.GetRecordValue[%s](%s, %q)\n", site.indent, site.varName, carrier, site.recordExpr, site.f.ColumnName)
	fmt.Fprintf(site.b, "%sif err != nil {\n%s\t%sfmt.Errorf(\"%s: decode column %%q: %%w\", %q, err)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	// Emit the value expression: bare varName if carrier == GoType, else
	// the shape-changing to<X> for a temporal. A numeric width the driver
	// over-carries takes neither, because narrowing it can FAIL — those go
	// through a checked call in each arm below (ADR 0037, bd gqlc-awtb).
	checked := carrier != site.f.GoType && !isTemporalCarrier(site.f.GoType)
	valueExpr := site.varName
	if carrier != site.f.GoType && !checked {
		valueExpr = narrowExpr(site.f.GoType, site.varName)
	}
	narrowFail := site.exit.open + fmt.Sprintf("fmt.Errorf(\"%s: decode column %%q: %%w\", %q, err)", site.p.MethodName, site.f.ColumnName) + site.exit.close
	if site.f.Nullable {
		// Nullable: nil pointer when null, address of a narrowed local
		// otherwise.
		fmt.Fprintf(site.b, "%svar %sPtr *%s\n", site.indent, site.varName, site.f.GoType)
		if checked {
			fmt.Fprintf(site.b, "%sif !isNil {\n", site.indent)
			fmt.Fprintf(site.b, "%s\tv, err := %s\n", site.indent, narrowCall(site.f.GoType, site.f.Width, site.varName))
			fmt.Fprintf(site.b, "%s\tif err != nil {\n%s\t\t%s\n%s\t}\n", site.indent, site.indent, narrowFail, site.indent)
			fmt.Fprintf(site.b, "%s\t%sPtr = &v\n%s}\n", site.indent, site.varName, site.indent)
		} else {
			fmt.Fprintf(site.b, "%sif !isNil {\n%s\tv := %s\n%s\t%sPtr = &v\n%s}\n", site.indent, site.indent, valueExpr, site.indent, site.varName, site.indent)
		}
		site.writeAssign("", site.varName+"Ptr")
		return
	}
	// Non-nullable: error if isNil; else assign narrowed value.
	fmt.Fprintf(site.b, "%sif isNil {\n%s\t%sfmt.Errorf(\"%s: column %%q is non-nullable but arrived null\", %q)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	if checked {
		valueExpr = site.varName + "n"
		fmt.Fprintf(site.b, "%s%s, err := %s\n", site.indent, valueExpr, narrowCall(site.f.GoType, site.f.Width, site.varName))
		fmt.Fprintf(site.b, "%sif err != nil {\n%s\t%s\n%s}\n", site.indent, site.indent, narrowFail, site.indent)
	}
	site.writeAssign("", valueExpr)
}

// writeVectorColumnDecodeIndent emits the record.Get lane for a VECTOR
// column, through toVector (ADR 0051). The record.Get lane rather than
// GetRecordValue, for toVector's reason, and so with
// writeAnyColumnDecodeIndent's two gates: a missing key is a decode
// failure, and a null is the column's null when nullable and a failure
// when not.
func writeVectorColumnDecodeIndent(site columnDecodeSite) {
	in, v := site.indent, site.varName
	elem := vectorElem(site.f.GoType)
	fail := func(indent string) {
		fmt.Fprintf(site.b, "%sif err != nil {\n%s\t%sfmt.Errorf(\"%s: decode column %%q: %%w\", %q, err)%s\n%s}\n", indent, indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, indent)
	}
	fmt.Fprintf(site.b, "%s%s, ok := %s.Get(%q)\n", in, v, site.recordExpr, site.f.ColumnName)
	fmt.Fprintf(site.b, "%sif !ok {\n%s\t%sfmt.Errorf(\"%s: decode column %%q: key not found\", %q)%s\n%s}\n", in, in, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, in)
	if site.f.Nullable {
		fmt.Fprintf(site.b, "%svar %sPtr *%s\n", in, v, site.f.GoType)
		fmt.Fprintf(site.b, "%sif %s != nil {\n", in, v)
		fmt.Fprintf(site.b, "%s\tv, err := toVector[%s](%s)\n", in, elem, v)
		fail(in + "\t")
		fmt.Fprintf(site.b, "%s\t%sPtr = &v\n%s}\n", in, v, in)
		site.writeAssign("", v+"Ptr")
		return
	}
	fmt.Fprintf(site.b, "%sif %s == nil {\n%s\t%sfmt.Errorf(\"%s: column %%q is non-nullable but arrived null\", %q)%s\n%s}\n", in, v, in, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, in)
	fmt.Fprintf(site.b, "%s%sn, err := toVector[%s](%s)\n", in, v, elem, v)
	fail(in)
	site.writeAssign("", v+"n")
}

// valueName is the decoded local at position i. Positional, and so the
// generator's own: no identifier a schema or a query text chose reaches
// a body's scope through one.
func valueName(i int) string { return fmt.Sprintf("value%d", i) }

// writeAnyColumnDecodeIndent emits the record.Get lane for a column
// whose emitted Go type is `any` — ResolvedUnknown, ResolvedScalar
// {Null}, or a schema property whose declared width is ANY VALUE (spec
// §5.5). The driver's Get returns (any, bool) where bool is "found"
// (not "null"). The "not-found" branch is a decode error (the resolver
// committed the column, so the driver must produce it).
//
// Found-but-null is the second gate, and it is a separate question from
// found: Get reports a key the record holds, and a record holds a key
// for every column the query projected whatever the value under it is.
// A non-nullable column therefore reaches this arm with a nil value
// whenever the graph had none, and the gate is what stops that becoming
// the caller's problem. This lane went without one until bd gqlc-tez0,
// which is why the width needs the reminder its siblings do not: for
// every other width, a non-nullable column's Go type has no nil to
// return, so the gate merely improves an error message. `any` is
// inhabited by nil, so here the gate carries the whole promise — without
// it a broken NOT NULL is delivered as a value, indistinguishable from
// one the graph holds, beside a nil error.
//
// A nullable one carries the graph's null in its pointer, the way every
// other nullable column on this path carries isNil. That is where this
// differs from writeShapelessFieldDecode, whose pointer carries a
// missing Props key instead: a record holds a key for every column the
// query projected, so the pointer here has no absence to spend itself
// on, and a pointer that is never nil is a null the caller cannot read.
func writeAnyColumnDecodeIndent(site columnDecodeSite) {
	fmt.Fprintf(site.b, "%s%s, ok := %s.Get(%q)\n", site.indent, site.varName, site.recordExpr, site.f.ColumnName)
	fmt.Fprintf(site.b, "%sif !ok {\n%s\t%sfmt.Errorf(\"%s: decode column %%q: key not found\", %q)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	if site.f.Nullable {
		fmt.Fprintf(site.b, "%svar %sPtr *%s\n", site.indent, site.varName, site.f.GoType)
		fmt.Fprintf(site.b, "%sif %s != nil {\n%s\t%sPtr = &%s\n%s}\n", site.indent, site.varName, site.indent, site.varName, site.varName, site.indent)
		site.writeAssign("", site.varName+"Ptr")
		return
	}
	// Non-nullable: a nil value is a decode error, the same refusal in the
	// same words every other column lane on this backend emits and Apache
	// AGE emits for every kind it serves.
	fmt.Fprintf(site.b, "%sif %s == nil {\n%s\t%sfmt.Errorf(\"%s: column %%q is non-nullable but arrived null\", %q)%s\n%s}\n", site.indent, site.varName, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	site.writeAssign("", site.varName)
}

// writeUnionColumnDecodeIndent emits the record.Get lane for a column
// whose declared width is a DECLARED union. It takes the untyped `any`
// the way writeAnyColumnDecodeIndent does — a union has no carrier to
// force a neo4j.GetRecordValue[T] through — and then hands it to the
// decode helper the member set earned, so what reaches the caller is the
// member's declared width rather than the driver's.
//
// The not-found gate and the null gate are the two writeAnyColumnDecodeIndent
// states in the same words, and they stay separate here for the same
// reason: Get reports the key a projected column always has, whatever
// lies under it. The null gate additionally keeps nil away from the
// helper, which carries no member for it and would otherwise report a
// declared NOT NULL as an unmatched member.
func writeUnionColumnDecodeIndent(site columnDecodeSite) {
	suffix := codegen.UnionHelperSuffix(site.f.Width)
	fmt.Fprintf(site.b, "%s%s, ok := %s.Get(%q)\n", site.indent, site.varName, site.recordExpr, site.f.ColumnName)
	fmt.Fprintf(site.b, "%sif !ok {\n%s\t%sfmt.Errorf(\"%s: decode column %%q: key not found\", %q)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	if site.f.Nullable {
		fmt.Fprintf(site.b, "%svar %sPtr *%s\n", site.indent, site.varName, codegen.UnionCarrierText)
		fmt.Fprintf(site.b, "%sif %s != nil {\n", site.indent, site.varName)
		fmt.Fprintf(site.b, "%s\tv, err := decode%s(%s)\n", site.indent, suffix, site.varName)
		fmt.Fprintf(site.b, "%s\tif err != nil {\n%s\t\t%sfmt.Errorf(\"%s: decode column %%q: %%w\", %q, err)%s\n%s\t}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
		fmt.Fprintf(site.b, "%s\t%sPtr = &v\n%s}\n", site.indent, site.varName, site.indent)
		site.writeAssign("", site.varName+"Ptr")
		return
	}
	fmt.Fprintf(site.b, "%sif %s == nil {\n%s\t%sfmt.Errorf(\"%s: column %%q is non-nullable but arrived null\", %q)%s\n%s}\n", site.indent, site.varName, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	fmt.Fprintf(site.b, "%s%sU, err := decode%s(%s)\n", site.indent, site.varName, suffix, site.varName)
	fmt.Fprintf(site.b, "%sif err != nil {\n%s\t%sfmt.Errorf(\"%s: decode column %%q: %%w\", %q, err)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	site.writeAssign("", site.varName+"U")
}

// writeListColumnDecodeIndent emits the list-column arm (spec §5.5):
// neo4j.GetRecordValue[[]any] followed by a per-element loop that
// dispatches on the element type. The loop body is derived by
// walkListElemPlan, which recurses for nested list elements. Nullable
// list column produces *[]T via the standard pointer-wrap.
//
// The accumulator is positional, for the reason writeEntityFieldDecode
// gives about the local a value lands in: this one is declared at the
// row assembly's own indent, so a second list column in the same
// projection redeclares it — `no new variables on left side of :=`, plus
// whatever the two element types disagree about. A nullable list column
// hid that for a while by accident, its accumulator sitting inside the
// block its null gate opens; a second non-nullable one has nowhere to
// hide, and generation would still exit 0 because the format gate only
// parses.
func writeListColumnDecodeIndent(site columnDecodeSite) {
	// varName is "value" for a single-column projection and "valueN" for
	// a row field, so the same suffix numbers the accumulator without
	// renaming the single-column shape spec §5.5 spells out.
	accVar := "acc" + strings.TrimPrefix(site.varName, "value")
	walk := listElemSite{b: site.b, p: site.p, f: site.f, exit: site.exit, e: site.f.ListElem, accVar: accVar}
	fmt.Fprintf(site.b, "%s%s, isNil, err := neo4j.GetRecordValue[[]any](%s, %q)\n", site.indent, site.varName, site.recordExpr, site.f.ColumnName)
	fmt.Fprintf(site.b, "%sif err != nil {\n%s\t%sfmt.Errorf(\"%s: decode column %%q: %%w\", %q, err)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	if site.f.Nullable {
		// Nullable list: build a *[]T. Nil pointer on null; otherwise
		// address of the accumulated slice.
		fmt.Fprintf(site.b, "%svar %sPtr *%s\n", site.indent, site.varName, site.f.GoType)
		fmt.Fprintf(site.b, "%sif !isNil {\n", site.indent)
		fmt.Fprintf(site.b, "%s\t%s := make(%s, 0, len(%s))\n", site.indent, accVar, site.f.GoType, site.varName)
		walk.indent = site.indent + "\t"
		walkListElemPlan(walk, site.varName)
		fmt.Fprintf(site.b, "%s\t%sPtr = &%s\n", site.indent, site.varName, accVar)
		fmt.Fprintf(site.b, "%s}\n", site.indent)
		site.writeAssign("", site.varName+"Ptr")
		return
	}
	// Non-nullable: error if isNil; else build the accumulator + assign.
	fmt.Fprintf(site.b, "%sif isNil {\n%s\t%sfmt.Errorf(\"%s: column %%q is non-nullable but arrived null\", %q)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	fmt.Fprintf(site.b, "%s%s := make(%s, 0, len(%s))\n", site.indent, accVar, site.f.GoType, site.varName)
	walk.indent = site.indent
	walkListElemPlan(walk, site.varName)
	site.writeAssign("", accVar)
}

// listElemSite is one level of a list column's element walk, built by
// writeListColumnDecodeIndent for the column's own elements and by
// writeNestedListElemArm for a nested list's, and handed whole to every
// arm of walkListElemBody. The builder, the query and row the failure
// wording names, and the exit are the column's, and the same at every
// level; the rest is the level's own.
type listElemSite struct {
	b    *strings.Builder
	p    codegen.Query
	f    codegen.Row
	exit failExit
	// e is the plan for the elements this level iterates.
	e *codegen.ListElem
	// accVar is the accumulator to append into at this depth; iterVar is
	// the raw `elem` from the driver []any; indent is the arms' own,
	// already deepened by one level relative to the loop head.
	accVar  string
	iterVar string
	indent  string
	// depth is the list nesting level this loop iterates, counting the
	// column's own elements as 0, and is what elemLocal suffixes by, so
	// the locals a nested list arm declares belong to depth+1.
	depth int
}

// walkListElemPlan emits the per-element loop for a list column
// (spec §1.3, §5.5). The loop iterates the driver's []any slice one
// element at a time; the body dispatches on the plan's committed Kind
// via walkListElemBody.
//
// A new resolver variant needs an arm in two places, and the compiler
// demands neither: Go does not require a switch to be exhaustive, so
// deleting an arm from either site builds clean. The two sites are not
// guarded alike, and only one is guarded at all (gqlc-7hp5g).
//
// The emission arm is caught by golangci-lint's exhaustive, which reds
// with `missing cases in switch of type codegen.ColumnKind`. That works
// because walkListElemBody's switch carries no `default` and
// .golangci.yml sets default-signifies-exhaustive — so adding a
// `default` there would retire the check permanently, and the switch is
// deliberately without one.
//
// The prepare arm is caught by nothing at build time, and it is not a
// ColumnKind switch at all — buildListElemPlan dispatches on the
// resolver's own committed type, so what lands there is a resolver
// variant rather than a kind. codegen.ListElem.Kind carries why, and
// what reports it instead. (Naming that type here would trip
// TestRenderBoundaryNoResolverRef, which greps these files for the bare
// package qualifier and grants no exemptions — comments included.)
//
// srcVar is the raw driver []any at this depth. The loop local it is
// ranged into is this function's to name, so the site's iterVar is not
// read here: the body sees the one named through the site it is handed.
func walkListElemPlan(site listElemSite, srcVar string) {
	// The index variable is only used by the element-type-assertion
	// fail message, so the arms that assert nothing never name it and
	// ranging with `i` would emit an unused variable.
	indexVar := "i"
	if carriesElemBare(site.e) {
		indexVar = "_"
	}
	body := site
	body.iterVar = elemLocal("elem", site.depth)
	body.indent = site.indent + "\t"
	fmt.Fprintf(site.b, "%sfor %s, %s := range %s {\n", site.indent, indexVar, body.iterVar, srcVar)
	walkListElemBody(body)
	fmt.Fprintf(site.b, "%s}\n", site.indent)
}

// elemLocal names a local of the element loop at the given nesting
// depth. A nested list's loop is emitted inside the enclosing list's
// loop body, so under a fixed name the inner declaration shadows the
// enclosing one at the point the emission still appends to it — the
// accumulator, the value appended to it and the inner accumulator become
// one identifier, and the emitted package does not compile from a
// nesting depth of three.
//
// Depth 0 is unsuffixed because spec §5.5 spells out the loop a
// single-level list column emits.
//
// Only the ACCUMULATOR's suffix is load-bearing for the compiler, which
// is narrower than this function's blanket name suggests. Measured
// 2026-09-05 by fixing one name at a time and building the corpus, whose
// deepest fixture is valid/list_list_list_int:
//
//	innerAcc fixed -> BREAKS, `cannot use innerAcc (variable of type
//	                  []int64) as int64 value in argument to append`
//	inner    fixed -> compiles and vets
//	elem     fixed -> compiles and vets
//
// The other two shadow harmlessly, because each nesting level's body is
// its own block and everything downstream of the shadow wants the inner
// binding anyway. They are still suffixed, and should stay so: all three
// rows moved five goldens, so the committed corpus reds on any of them
// and readability is the reason, not compilation.
func elemLocal(name string, depth int) string {
	if depth == 0 {
		return name
	}
	return name + strconv.Itoa(depth)
}

// carriesElemBare reports whether the element loop appends what the
// driver handed it without asserting anything about it — which is also
// to say whether the loop body names the index at all. It is consulted
// by walkListElemPlan for the index variable and implemented by
// walkListElemBody, so that a body that stops asserting cannot leave a
// loop head declaring an index nothing reads.
//
// codegen.ColumnAny (Unknown) and codegen.ColumnScalarNull are bare
// because the plan says so. A codegen.ColumnProperty is bare when its
// element rides no driver carrier, for the reason isSliceType gives on
// the entity path: the carrier of an `any` element is `any`, and
// `elem.(any)` is false for a nil interface value — the null a list of
// no declared element shape exists to be allowed to hold. Asserting
// would fail the whole column on exactly that element, while AGE, whose
// agtypeValue maps null to nil, hands the same graph value back intact.
func carriesElemBare(e *codegen.ListElem) bool {
	//gqlc:default-ok a kind this switch does not name rides a carrier
	switch e.Kind {
	case codegen.ColumnAny, codegen.ColumnScalarNull:
		return true
	case codegen.ColumnProperty:
		// A DECLARED union rides no driver carrier either — its carrier
		// text is the same `any` — and yet it is not bare: the member set
		// is what makes the element answerable, so the body dispatches it
		// through decode<Suffix> and names the index in that call's
		// failure. Testing the carrier text alone would answer for both
		// and leave the loop head declaring an index the union arm reads.
		return !ridesADriverCarrier(e.GoType) && !codegen.IsDeclaredUnion(elemBase(e.GoType), e.Width)
	default:
		return false
	}
}

// writeNilElemArm emits the arm that admits a NULL list element: the
// accumulator takes an untyped nil — which is the nil pointer of the
// element's starred type — and the iteration ends before anything asks
// the driver value what it is.
//
// `continue` rather than an else block so the arms below stay at one
// indent level whether or not the element is nullable, which keeps the
// non-nullable emission byte-identical to what it was.
func writeNilElemArm(b *strings.Builder, accVar, iterVar, indent string) {
	fmt.Fprintf(b, "%sif %s == nil {\n", indent, iterVar)
	fmt.Fprintf(b, "%s\t%s = append(%s, nil)\n", indent, accVar, accVar)
	fmt.Fprintf(b, "%s\tcontinue\n", indent)
	fmt.Fprintf(b, "%s}\n", indent)
}

// writeUnionElemArm emits the element arm for a list whose elements are
// a DECLARED union: the driver value goes through the decode helper the
// member set earned, and what lands in the accumulator is the narrowed
// member rather than the raw `any` the bare arm would append.
//
// No type assertion precedes the call, which is what separates this arm
// from every other non-bare one: the helper's own type switch IS the
// assertion, and it refuses a shape no member carries by name. Asserting
// first would need a carrier to assert to, and a union has none beyond
// `any`.
func writeUnionElemArm(site listElemSite) {
	// The nil arm comes first for the reason the property arm's does: a
	// NULL element arrives as a nil `any`, which no member carries, so
	// the helper would refuse a value the schema declared legal.
	if site.e.Nullable {
		writeNilElemArm(site.b, site.accVar, site.iterVar, site.indent)
	}
	fmt.Fprintf(site.b, "%sv, err := decode%s(%s)\n", site.indent, codegen.UnionHelperSuffix(site.e.Width), site.iterVar)
	fmt.Fprintf(site.b, "%sif err != nil {\n%s\t%sfmt.Errorf(\"%s: decode column %%q element %%d: %%w\", %q, i, err)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	// Bare `v` whether or not the element is nullable: the accumulator is
	// []any, where `&v` compiles and hands the caller a *any.
	fmt.Fprintf(site.b, "%s%s = append(%s, v)\n", site.indent, site.accVar, site.accVar)
}

// addrIf prefixes an addressable local with `&` when the element it
// fills is nullable. Every caller passes a LOCAL rather than an
// expression, because Go has no address of a call result.
func addrIf(nullable bool, local string) string {
	if nullable {
		return "&" + local
	}
	return local
}

// walkListElemBody emits the body of one list-element loop iteration
// (spec §5.5). Every arm is a case on the plan's committed codegen.ColumnKind
// — the render layer walks committed data only, never a resolver type.
func walkListElemBody(site listElemSite) {
	switch site.e.Kind {
	case codegen.ColumnProperty:
		writePropertyElemArm(site)
	case codegen.ColumnTemporal:
		writeTemporalElemArm(site)
	case codegen.ColumnScalar:
		fmt.Fprintf(site.b, "%sv, ok := %s.(%s)\n", site.indent, site.iterVar, site.e.GoType)
		fmt.Fprintf(site.b, "%sif !ok {\n%s\t%sfmt.Errorf(\"%s: decode column %%q element %%d: expected %s, got %%T\", %q, i, %s)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.e.GoType, site.f.ColumnName, site.iterVar, site.exit.close, site.indent)
		fmt.Fprintf(site.b, "%s%s = append(%s, v)\n", site.indent, site.accVar, site.accVar)
	case codegen.ColumnScalarNull, codegen.ColumnAny:
		fmt.Fprintf(site.b, "%s%s = append(%s, %s)\n", site.indent, site.accVar, site.accVar, site.iterVar)
	case codegen.ColumnNode:
		writeEntityElemArm(site, "node", "dbtype.Node")
	case codegen.ColumnEdge:
		writeEntityElemArm(site, "rel", "dbtype.Relationship")
	case codegen.ColumnEdgeUnion:
		writeEdgeUnionElemArm(site)
	case codegen.ColumnList:
		writeNestedListElemArm(site)
	}
}

// writePropertyElemArm emits the element arm for a list of a declared
// property width: bare when the element rides no driver carrier, the
// union helper when the width is a declared union, and otherwise an
// assertion against the carrier followed by whichever narrowing the
// element's Go type owes.
func writePropertyElemArm(site listElemSite) {
	if carriesElemBare(site.e) {
		fmt.Fprintf(site.b, "%s%s = append(%s, %s)\n", site.indent, site.accVar, site.accVar, site.iterVar)
		return
	}
	if codegen.IsDeclaredUnion(elemBase(site.e.GoType), site.e.Width) {
		writeUnionElemArm(site)
		return
	}
	// A nullable element's nil arm comes BEFORE the assertion, or the
	// assertion is still the thing that runs: the driver hands a NULL
	// element back as a nil `any`, and `elem.(string)` is false for
	// one, so the column would fail on a value the schema declared
	// legal. Everything after it asks the driver about the BASE, the
	// wire having no pointer to offer.
	base := elemBase(site.e.GoType)
	if site.e.Nullable {
		writeNilElemArm(site.b, site.accVar, site.iterVar, site.indent)
	}
	carrier := driverCarrier(base)
	fmt.Fprintf(site.b, "%sv, ok := %s.(%s)\n", site.indent, site.iterVar, carrier)
	fmt.Fprintf(site.b, "%sif !ok {\n%s\t%sfmt.Errorf(\"%s: decode column %%q element %%d: expected %s, got %%T\", %q, i, %s)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, carrier, site.f.ColumnName, site.iterVar, site.exit.close, site.indent)
	switch {
	case isTemporalCarrier(base):
		// The conversion is bound to a local first when the element is
		// nullable, because Go has no address of a call result.
		if site.e.Nullable {
			fmt.Fprintf(site.b, "%svn := %s\n", site.indent, narrowExpr(base, "v"))
			fmt.Fprintf(site.b, "%s%s = append(%s, &vn)\n", site.indent, site.accVar, site.accVar)
			return
		}
		fmt.Fprintf(site.b, "%s%s = append(%s, %s)\n", site.indent, site.accVar, site.accVar, narrowExpr(base, "v"))
	case carrier != base:
		fmt.Fprintf(site.b, "%svn, err := %s\n", site.indent, narrowCall(base, site.e.Width, "v"))
		fmt.Fprintf(site.b, "%sif err != nil {\n%s\t%sfmt.Errorf(\"%s: decode column %%q element %%d: %%w\", %q, i, err)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
		// The address taken is the NARROWED local's, not the carrier's:
		// the field holds *int32, and &v would be an *int64.
		fmt.Fprintf(site.b, "%s%s = append(%s, %s)\n", site.indent, site.accVar, site.accVar, addrIf(site.e.Nullable, "vn"))
	default:
		fmt.Fprintf(site.b, "%s%s = append(%s, %s)\n", site.indent, site.accVar, site.accVar, addrIf(site.e.Nullable, "v"))
	}
}

// writeTemporalElemArm emits the element arm for a list of a temporal
// expression's width.
func writeTemporalElemArm(site listElemSite) {
	// The element arrives as the driver's carrier, which for the
	// four neutral temporal widths is not the emitted element type
	// (ADR 0033): assert against the carrier, then convert.
	elemCarrier := driverCarrier(site.e.GoType)
	fmt.Fprintf(site.b, "%sv, ok := %s.(%s)\n", site.indent, site.iterVar, elemCarrier)
	fmt.Fprintf(site.b, "%sif !ok {\n%s\t%sfmt.Errorf(\"%s: decode column %%q element %%d: expected %s, got %%T\", %q, i, %s)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, elemCarrier, site.f.ColumnName, site.iterVar, site.exit.close, site.indent)
	if elemCarrier != site.e.GoType {
		fmt.Fprintf(site.b, "%s%s = append(%s, %s)\n", site.indent, site.accVar, site.accVar, narrowExpr(site.e.GoType, "v"))
	} else {
		fmt.Fprintf(site.b, "%s%s = append(%s, v)\n", site.indent, site.accVar, site.accVar)
	}
}

// writeEntityElemArm emits the element arm for a list of one declared
// entity: assert the driver value to dbtypeName into the local named
// local, then hand it to the entity's decode<Name> helper.
func writeEntityElemArm(site listElemSite, local, dbtypeName string) {
	fmt.Fprintf(site.b, "%s%s, ok := %s.(%s)\n", site.indent, local, site.iterVar, dbtypeName)
	fmt.Fprintf(site.b, "%sif !ok {\n%s\t%sfmt.Errorf(\"%s: decode column %%q element %%d: expected %s, got %%T\", %q, i, %s)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, dbtypeName, site.f.ColumnName, site.iterVar, site.exit.close, site.indent)
	fmt.Fprintf(site.b, "%sdecoded, err := decode%s(%s)\n", site.indent, site.e.EntityName, local)
	fmt.Fprintf(site.b, "%sif err != nil {\n%s\t%sfmt.Errorf(\"%s: decode column %%q element %%d: %%w\", %q, i, err)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	fmt.Fprintf(site.b, "%s%s = append(%s, decoded)\n", site.indent, site.accVar, site.accVar)
}

// writeEdgeUnionElemArm emits the C5 list-of-edgeUnion element arm
// (§5.5). Plan carries an index into the owning codegen.Query.EdgeUnions
// slice; the dispatch keys are the committed EdgeKeys' Labels and the
// candidates are the committed entity struct names — no re-derivation.
func writeEdgeUnionElemArm(site listElemSite) {
	u := site.p.EdgeUnions[site.e.UnionIdx]
	fmt.Fprintf(site.b, "%srel, ok := %s.(dbtype.Relationship)\n", site.indent, site.iterVar)
	fmt.Fprintf(site.b, "%sif !ok {\n%s\t%sfmt.Errorf(\"%s: decode column %%q element %%d: expected dbtype.Relationship, got %%T\", %q, i, %s)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.iterVar, site.exit.close, site.indent)
	fmt.Fprintf(site.b, "%sswitch rel.Type {\n", site.indent)
	for i, ek := range u.EdgeKeys {
		fmt.Fprintf(site.b, "%scase %q:\n", site.indent, string(ek.KeyLabels))
		fmt.Fprintf(site.b, "%s\tentity, err := decode%s(rel)\n", site.indent, u.Candidates[i])
		fmt.Fprintf(site.b, "%s\tif err != nil {\n%s\t\t%sfmt.Errorf(\"%s: decode column %%q element %%d: %%w\", %q, i, err)%s\n%s\t}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
		fmt.Fprintf(site.b, "%s\t%s = append(%s, entity)\n", site.indent, site.accVar, site.accVar)
	}
	fmt.Fprintf(site.b, "%sdefault:\n%s\t%sfmt.Errorf(\"%s: decode column %%q element %%d: unexpected relationship type %%q\", %q, i, rel.Type)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
}

// writeNestedListElemArm emits the element arm for a nested list:
// type-assert to []any, then recurse.
//
// `ok` is fixed while the two locals beside it are suffixed, and
// the asymmetry is safe for a reason worth stating: a nested
// list's loop is emitted inside the enclosing loop's BODY, so
// every declaration here lands in a fresh block. A repeated `ok`
// shadows rather than redeclares, and `:=`'s one-new-name rule —
// which binds only within a single block — is never reached.
// gqlc-w1xz expected the opposite, that dropping the suffix on
// `inner` would emit `no new variables on left side of :=`. It
// does not: measured on the whole corpus, that emission compiles
// and vets clean. See elemLocal for which suffix does carry
// weight.
func writeNestedListElemArm(site listElemSite) {
	inner := elemLocal("inner", site.depth+1)
	innerAcc := elemLocal("innerAcc", site.depth+1)
	if site.e.Nullable {
		writeNilElemArm(site.b, site.accVar, site.iterVar, site.indent)
	}
	fmt.Fprintf(site.b, "%s%s, ok := %s.([]any)\n", site.indent, inner, site.iterVar)
	fmt.Fprintf(site.b, "%sif !ok {\n%s\t%sfmt.Errorf(\"%s: decode column %%q element %%d: expected []any, got %%T\", %q, i, %s)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.iterVar, site.exit.close, site.indent)
	fmt.Fprintf(site.b, "%s%s := make(%s, 0, len(%s))\n", site.indent, innerAcc, elemBase(site.e.GoType), inner)
	nested := site
	nested.e = site.e.Nested
	nested.accVar = innerAcc
	nested.depth = site.depth + 1
	walkListElemPlan(nested, inner)
	fmt.Fprintf(site.b, "%s%s = append(%s, %s)\n", site.indent, site.accVar, site.accVar, addrIf(site.e.Nullable, innerAcc))
}

// writeEdgeUnionColumnDecodeIndent emits the edgeUnion-column arm of
// the row assembly (spec §5.5, C5). The column is decoded via
// record.Get returning (any, bool), then type-asserted to
// dbtype.Relationship, then dispatched through a type-switch on
// rel.Type in resolver-canonical EdgeKeys order. Each case calls the
// entity's decode<Name> helper and either returns the entity
// (single-column :one), appends to out (single-column :many), or
// assigns to the Row field (multi-column). Nullable columns skip the
// raw==nil non-null gate and let the nil interface propagate as the
// natural absence value (§3.3, ADR 0010 D3 Resolved lines 343–345).
//
// Get is not forced here: neo4j.RecordValue admits Relationship, so
// neo4j.GetRecordValue[dbtype.Relationship] instantiates — it is what
// writeEntityColumnDecodeIndent below binds for an edge column. Taking
// the untyped any instead is what keeps a missing key and a wrong
// dynamic type as this arm's own refusals rather than as wrapped
// driver errors, and it is the same honest-any carrier
// writeAnyColumnDecodeIndent takes.
func writeEdgeUnionColumnDecodeIndent(site columnDecodeSite) {
	locals := edgeUnionColumnLocals{raw: "raw", rel: "rel", ok: "ok", entity: "entity"}
	if len(site.p.RowFields) > 1 {
		suffix := strings.TrimPrefix(site.varName, "value")
		locals = edgeUnionColumnLocals{raw: "raw" + suffix, rel: "rel" + suffix, ok: "ok" + suffix, entity: "entity" + suffix}
	}
	fmt.Fprintf(site.b, "%s%s, %s := %s.Get(%q)\n", site.indent, locals.raw, locals.ok, site.recordExpr, site.f.ColumnName)
	fmt.Fprintf(site.b, "%sif !%s {\n%s\t%sfmt.Errorf(\"%s: column %%q missing from record\", %q)%s\n%s}\n", site.indent, locals.ok, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	if site.f.Nullable {
		// Nullable: nil raw propagates as the nil interface value. The
		// dispatch body sits inside an `else` block, indented one tab
		// deeper than the caller's baseline.
		fmt.Fprintf(site.b, "%sif %s == nil {\n", site.indent, locals.raw)
		site.writeAssign("\t", "nil")
		fmt.Fprintf(site.b, "%s} else {\n", site.indent)
		writeEdgeUnionDispatchBody(site, locals, "\t")
		fmt.Fprintf(site.b, "%s}\n", site.indent)
		return
	}
	// Non-nullable: nil raw is a decode error.
	fmt.Fprintf(site.b, "%sif %s == nil {\n%s\t%sfmt.Errorf(\"%s: column %%q is non-nullable but arrived null\", %q)%s\n%s}\n", site.indent, locals.raw, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	writeEdgeUnionDispatchBody(site, locals, "")
}

// edgeUnionColumnLocals names the raw / rel / ok / entity bindings one
// edgeUnion column's decode arm declares. Distinct per column so
// multi-column Row-assembly bodies never shadow; single-column
// projections keep the bare "raw" / "rel" locals matching spec §5.5's
// snippets.
type edgeUnionColumnLocals struct {
	raw, rel, ok, entity string
}

// writeEdgeUnionDispatchBody emits the type-assert + type-switch
// dispatch that owns the edgeUnion column's decode arm. Factored out
// so the nullable arm can reuse the same body inside an `else` branch
// (skipping the non-null raw gate). The dispatch keys are EdgeKey.KeyLabels
// strings — the driver's wire labels — not the mangled entity struct
// names. Every arm assigns through the site's writeAssign, which keeps
// the raw assignPrefix / assignSuffix out of the dispatch-body inner
// loop so the indent arithmetic is done in exactly one place.
func writeEdgeUnionDispatchBody(site columnDecodeSite, locals edgeUnionColumnLocals, extraIndent string) {
	dispatchIndent := site.indent + extraIndent
	fmt.Fprintf(site.b, "%s%s, %s := %s.(dbtype.Relationship)\n", dispatchIndent, locals.rel, locals.ok, locals.raw)
	fmt.Fprintf(site.b, "%sif !%s {\n%s\t%sfmt.Errorf(\"%s: column %%q: expected dbtype.Relationship, got %%T\", %q, %s)%s\n%s}\n", dispatchIndent, locals.ok, dispatchIndent, site.exit.open, site.p.MethodName, site.f.ColumnName, locals.raw, site.exit.close, dispatchIndent)
	fmt.Fprintf(site.b, "%sswitch %s.Type {\n", dispatchIndent, locals.rel)
	for i, ek := range site.f.EdgeKeys {
		entityName := edgeKeyToEntityName(site.p, site.f, i)
		fmt.Fprintf(site.b, "%scase %q:\n", dispatchIndent, string(ek.KeyLabels))
		fmt.Fprintf(site.b, "%s\t%s, err := decode%s(%s)\n", dispatchIndent, locals.entity, entityName, locals.rel)
		fmt.Fprintf(site.b, "%s\tif err != nil {\n%s\t\t%sfmt.Errorf(\"%s: decode column %%q: %%w\", %q, err)%s\n%s\t}\n", dispatchIndent, dispatchIndent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, dispatchIndent)
		site.writeAssign(extraIndent+"\t", locals.entity)
	}
	fmt.Fprintf(site.b, "%sdefault:\n%s\t%sfmt.Errorf(\"%s: column %%q: unexpected relationship type %%q\", %q, %s.Type)%s\n%s}\n", dispatchIndent, dispatchIndent, site.exit.open, site.p.MethodName, site.f.ColumnName, locals.rel, site.exit.close, dispatchIndent)
}

// edgeKeyToEntityName resolves an EdgeKey position in a codegen.Row's
// EdgeKeys slice to the emitted entity struct name. The lookup walks
// the owning query's codegen.EdgeUnion entries, matching on ColumnName
// (unique per query), then indexes Candidates by the position. Every
// call site has a Phase B guarantee that the row's edgeUnion entry
// exists.
func edgeKeyToEntityName(p codegen.Query, f codegen.Row, i int) string {
	for _, u := range p.EdgeUnions {
		if u.ColumnName == f.ColumnName && u.FieldName == f.Field {
			return u.Candidates[i]
		}
	}
	// Unreachable: Phase B guarantees a matching codegen.EdgeUnion for
	// every codegen.ColumnEdgeUnion Row field. Returning the bare label keeps
	// the emission textually distinct so a regression surfaces at the
	// nested-module compile fence rather than silently miscompiling.
	return string(f.EdgeKeys[i].KeyLabels)
}

// writeEntityColumnDecodeIndent emits the entity-column arm of the row
// assembly (spec §5.5). Carrier is dbtype.Node for node columns, dbtype.
// Relationship for edge columns; the decode helper takes the driver
// value and returns the entity struct. Nullable columns produce a
// *EntityName pointer field via a local +address-of; non-nullable
// columns are a decode error when the driver value arrived null.
func writeEntityColumnDecodeIndent(site columnDecodeSite) {
	var carrier, decodeArg string
	if site.f.Kind == codegen.ColumnNode {
		carrier = "dbtype.Node"
		decodeArg = "node"
	} else {
		carrier = "dbtype.Relationship"
		decodeArg = "rel"
	}
	// Distinct local names per column position (numbered suffix) avoid
	// shadowing in multi-column rows; single-column projections use the
	// bare carrier local ("node" / "rel"), matching spec §5.5's shape.
	local := decodeArg
	if len(site.p.RowFields) > 1 {
		// varName is "value0", "value1", …; give the carrier a matching
		// numeric suffix so multi-column rows never shadow.
		suffix := strings.TrimPrefix(site.varName, "value")
		local = decodeArg + suffix
	}
	fmt.Fprintf(site.b, "%s%s, isNil, err := neo4j.GetRecordValue[%s](%s, %q)\n", site.indent, local, carrier, site.recordExpr, site.f.ColumnName)
	fmt.Fprintf(site.b, "%sif err != nil {\n%s\t%sfmt.Errorf(\"%s: decode column %%q: %%w\", %q, err)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	if site.f.Nullable {
		fmt.Fprintf(site.b, "%svar %sPtr *%s\n", site.indent, site.varName, site.f.GoType)
		fmt.Fprintf(site.b, "%sif !isNil {\n", site.indent)
		fmt.Fprintf(site.b, "%s\tv, err := decode%s(%s)\n", site.indent, site.f.GoType, local)
		fmt.Fprintf(site.b, "%s\tif err != nil {\n%s\t\t%sfmt.Errorf(\"%s: decode column %%q: %%w\", %q, err)%s\n%s\t}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
		fmt.Fprintf(site.b, "%s\t%sPtr = &v\n", site.indent, site.varName)
		fmt.Fprintf(site.b, "%s}\n", site.indent)
		site.writeAssign("", site.varName+"Ptr")
		return
	}
	fmt.Fprintf(site.b, "%sif isNil {\n%s\t%sfmt.Errorf(\"%s: column %%q is non-nullable but arrived null\", %q)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	fmt.Fprintf(site.b, "%s%s, err := decode%s(%s)\n", site.indent, site.varName, site.f.GoType, local)
	fmt.Fprintf(site.b, "%sif err != nil {\n%s\t%sfmt.Errorf(\"%s: decode column %%q: %%w\", %q, err)%s\n%s}\n", site.indent, site.indent, site.exit.open, site.p.MethodName, site.f.ColumnName, site.exit.close, site.indent)
	site.writeAssign("", site.varName)
}
