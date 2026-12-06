package gql

import "github.com/chibidi-io/gqlc/internal/graph"

// typeSpellings maps a canonicalised GQL value-type spelling to its normalised
// PropertyType. Only grammar-reachable spellings appear: NUMERIC, CHARACTER
// and bare DATETIME/LOCALDATETIME are listed in some references but the GQL
// grammar does not accept them.
//
// The parenthesised binary-width spellings (INT(p), INTEGER(p), SIGNED
// INTEGER(p), UINT(p), UNSIGNED INTEGER(p)) have no rows. The lowering
// (binaryInteger in lower_types.go) rounds
// them onto binaryWidths from the type their unqualified head resolves to, so
// the five heads reach the rule through their bare rows here and none of them
// can be left out of it. That is the failure an explicit row per width once
// had: every SIGNED prefix row carried a suffix width and every parenthesised
// row carried no prefix, so SIGNED INTEGER(8) matched no row and resolved to
// TypeInt with its eight declared bits gone.
//
// SIGNED and UNSIGNED prefixes on <verbose binary exact numeric type> are
// represented as one alias row per verbose
// spelling. Alias rows over a pre-lookup normalisation because
// alternative-additions to the grammar are grep-visible here — the fact that
// SIGNED SMALL INTEGER maps to TypeInt16 lands in the same table an author or
// reviewer reads to find any other spelling. The corresponding
// TestPropertyVerboseIntegerSignedness rows go red if any alias row is deleted.
//
// FLOAT(p) is not folded even though its bare form is here. Its parenthetical
// takes a precision and an optional scale — a scale-bearing shape
// byte-identical to DECIMAL(p,s), not to the
// scale-free binary integer parentheticals. Nothing in the grammar establishes
// that FLOAT's precision counts bits, so FLOAT(16) falls through to the
// bare FLOAT row and lands on TypeFloat. That is gqlc's settled
// decision (ADR 0049), not one pending an ISO citation: the precision is
// dropped, and gqlc does not decide whether it counts bits or digits.
//
// DURATION is present only as the bare key: the grammar (<temporal duration
// type>) makes the `(YEAR TO MONTH)` / `(DAY TO SECOND)` qualifier mandatory, so
// `DURATION(YEAR TO MONTH)` and `DURATION(DAY TO SECOND)` both reach this
// table by their keywords and share a single row. Bare `DURATION`
// cannot appear in a well-formed source (pinned by
// TestPropertyBareDurationRejectedAtParse); if a future grammar edit made the
// qualifier optional, the bare row would silently accept it and that test
// would tell us.
//
// The length/character/decimal-digit parenthetical (VARCHAR(255), DECIMAL(p,s),
// STRING(10)) is not a spelling of a type the model already has — it is a
// qualifier ADR 0002 elects to drop, and it does so because the lowering looks a
// type up by its keywords and reads no row for its parenthetical. The
// duration qualifier drops the same way for a different reason (see ADR 0002
// §Consequences and the TypeDuration paragraph above). NOT NULL is read off the
// syntax tree and never part of a key.
var typeSpellings = map[string]graph.PropertyType{
	"STRING":    graph.TypeString,
	"CHAR":      graph.TypeString,
	"VARCHAR":   graph.TypeString,
	"BYTES":     graph.TypeBytes,
	"BINARY":    graph.TypeBytes,
	"VARBINARY": graph.TypeBytes,
	"BOOL":      graph.TypeBool,
	"BOOLEAN":   graph.TypeBool,
	"DATE":      graph.TypeDate,
	"TIMESTAMP": graph.TypeTimestamp,

	"ZONED TIME":          graph.TypeTime,
	"TIME WITH TIME ZONE": graph.TypeTime,

	"LOCAL TIME":             graph.TypeLocalTime,
	"TIME WITHOUT TIME ZONE": graph.TypeLocalTime,

	"ZONED DATETIME":              graph.TypeTimestamp,
	"LOCAL DATETIME":              graph.TypeTimestamp,
	"TIMESTAMP WITH TIME ZONE":    graph.TypeTimestamp,
	"TIMESTAMP WITHOUT TIME ZONE": graph.TypeTimestamp,

	"DURATION": graph.TypeDuration,

	"INT":                  graph.TypeInt,
	"INTEGER":              graph.TypeInt,
	"SIGNED INTEGER":       graph.TypeInt,
	"SMALLINT":             graph.TypeInt16,
	"SMALL INTEGER":        graph.TypeInt16,
	"SIGNED SMALL INTEGER": graph.TypeInt16,
	"BIGINT":               graph.TypeInt64,
	"BIG INTEGER":          graph.TypeInt64,
	"SIGNED BIG INTEGER":   graph.TypeInt64,
	"INT8":                 graph.TypeInt8,
	"INTEGER8":             graph.TypeInt8,
	"SIGNED INTEGER8":      graph.TypeInt8,
	"INT16":                graph.TypeInt16,
	"INTEGER16":            graph.TypeInt16,
	"SIGNED INTEGER16":     graph.TypeInt16,
	"INT32":                graph.TypeInt32,
	"INTEGER32":            graph.TypeInt32,
	"SIGNED INTEGER32":     graph.TypeInt32,
	"INT64":                graph.TypeInt64,
	"INTEGER64":            graph.TypeInt64,
	"SIGNED INTEGER64":     graph.TypeInt64,
	"INT128":               graph.TypeInt128,
	"INTEGER128":           graph.TypeInt128,
	"SIGNED INTEGER128":    graph.TypeInt128,
	"INT256":               graph.TypeInt256,
	"INTEGER256":           graph.TypeInt256,
	"SIGNED INTEGER256":    graph.TypeInt256,

	"UINT":                   graph.TypeUint,
	"UNSIGNED INTEGER":       graph.TypeUint,
	"USMALLINT":              graph.TypeUint16,
	"UNSIGNED SMALL INTEGER": graph.TypeUint16,
	"UBIGINT":                graph.TypeUint64,
	"UNSIGNED BIG INTEGER":   graph.TypeUint64,
	"UINT8":                  graph.TypeUint8,
	"UNSIGNED INTEGER8":      graph.TypeUint8,
	"UINT16":                 graph.TypeUint16,
	"UNSIGNED INTEGER16":     graph.TypeUint16,
	"UINT32":                 graph.TypeUint32,
	"UNSIGNED INTEGER32":     graph.TypeUint32,
	"UINT64":                 graph.TypeUint64,
	"UNSIGNED INTEGER64":     graph.TypeUint64,
	"UINT128":                graph.TypeUint128,
	"UNSIGNED INTEGER128":    graph.TypeUint128,
	"UINT256":                graph.TypeUint256,
	"UNSIGNED INTEGER256":    graph.TypeUint256,

	"FLOAT":            graph.TypeFloat,
	"REAL":             graph.TypeFloat32,
	"DOUBLE":           graph.TypeFloat64,
	"DOUBLE PRECISION": graph.TypeFloat64,
	"FLOAT16":          graph.TypeFloat16,
	"FLOAT32":          graph.TypeFloat32,
	"FLOAT64":          graph.TypeFloat64,
	"FLOAT128":         graph.TypeFloat128,
	"FLOAT256":         graph.TypeFloat256,

	"DECIMAL": graph.TypeDecimal,
	"DEC":     graph.TypeDecimal,

	// The one gqlc-owned spelling in this table. ISO 39075 names no UUID
	// value type, so there is no standard spelling to alias and no
	// parenthesised or verbose form to fold — the grammar admits the bare
	// keyword and nothing else (ADR 0047, ADR 0052 decision 3), so this row is the whole
	// of it and a second row here would be a spelling the parser refuses.
	"UUID": graph.TypeUUID,

	// Open dynamic union types: ANY VALUE, bare ANY (VALUE elided), and the two
	// spellings of the narrower ANY? PROPERTY VALUE. All map to TypeAnyPropertyValue
	// and emit Go's any. (ADR 0020)
	"ANY VALUE":          graph.TypeAnyPropertyValue,
	"ANY":                graph.TypeAnyPropertyValue,
	"PROPERTY VALUE":     graph.TypeAnyPropertyValue,
	"ANY PROPERTY VALUE": graph.TypeAnyPropertyValue,
}

// binaryWidths is the lattice a parenthesised binary width rounds up onto,
// keyed by the type the spelling's unqualified head resolves to. Only the two
// machine words key it, so INT, INTEGER and SIGNED INTEGER share the signed
// lattice, UINT and UNSIGNED INTEGER the unsigned one, and no other
// parenthetical (FLOAT(p), DECIMAL(p,s), STRING(n)) reaches it.
var binaryWidths = map[graph.PropertyType][]struct {
	bits uint64
	pt   graph.PropertyType
}{
	graph.TypeInt: {
		{8, graph.TypeInt8},
		{16, graph.TypeInt16},
		{32, graph.TypeInt32},
		{64, graph.TypeInt64},
		{128, graph.TypeInt128},
		{256, graph.TypeInt256},
	},
	graph.TypeUint: {
		{8, graph.TypeUint8},
		{16, graph.TypeUint16},
		{32, graph.TypeUint32},
		{64, graph.TypeUint64},
		{128, graph.TypeUint128},
		{256, graph.TypeUint256},
	},
}
