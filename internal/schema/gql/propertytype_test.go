package gql_test

import (
	"sort"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/grammar/gql/gen"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/schema"
	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

// parseFirstProperty drives the real grammar to the first propertyType context
// of the first node and returns the property the parser would record for it,
// so these tests exercise the actual spelling extraction, not a hand-built tree.
func parseFirstProperty(t *testing.T, valueType string) (schema.Property, error) {
	t.Helper()
	src := "CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: " + valueType + " }) }"
	if gql.UseISO {
		return isoFirstProperty(t, src, valueType)
	}

	errs := gql.NewListener(nil)
	lex := gen.NewGQLLexer(antlr.NewInputStream(src))
	lex.RemoveErrorListeners()
	lex.AddErrorListener(errs)
	ts := antlr.NewCommonTokenStream(lex, antlr.TokenDefaultChannel)
	gp := gen.NewGQLParser(ts)
	gp.RemoveErrorListeners()
	gp.AddErrorListener(errs)
	tree := gp.GqlProgram()
	require.NoError(t, errs.Err(), "fixture must parse; %q is not grammar-valid", valueType)

	c := &propertyCollector{ts: ts}
	antlr.NewParseTreeWalker().Walk(c, tree)
	require.NotNil(t, c.ctx, "no propertyType context found")
	return gql.Property(c.ctx, ts)
}

// isoFirstProperty is parseFirstProperty on the ISO parser, which has no
// parse tree to stop in: the source goes through Parse, the lowering's own
// door, and the property is read off the one node type of the Schema. A
// syntax error fails the fixture, as the ANTLR helper's does.
func isoFirstProperty(t *testing.T, src, valueType string) (schema.Property, error) {
	t.Helper()
	s, err := gql.New().Parse(strings.NewReader(src))
	skipPending(t, err)
	if err != nil {
		require.False(t, isSyntaxError(err), "fixture must parse; %q is not grammar-valid: %v", valueType, err)
		return schema.Property{}, err
	}
	require.Len(t, s.Nodes, 1)
	for _, n := range s.Nodes {
		p, ok := n.Properties["p"]
		require.True(t, ok, "no property p in %+v", n)
		return p, nil
	}
	return schema.Property{}, nil
}

type propertyCollector struct {
	*gen.BaseGQLListener
	ts  *antlr.CommonTokenStream
	ctx *gen.PropertyTypeContext
}

func (c *propertyCollector) EnterPropertyType(ctx *gen.PropertyTypeContext) {
	if c.ctx == nil {
		c.ctx = ctx
	}
}

// typePin is one spelling asserted to resolve, end to end through the real
// grammar, to a named model constant. typeEquivalence is one pair asserted to
// resolve to the same constant as each other, whichever that turns out to be —
// order carries no meaning, since the relation it feeds is symmetric.
//
// Both exist as package-level tables rather than literals inside their tests so
// that TestTypeSpellingsEveryRowPinned can range over them. That gate is what
// stops a typeSpellings row from being added, or silently repointed, with no
// end-to-end assertion behind it; see its doc comment for why the grounding is
// computed from these two shapes rather than read off typeSpellings itself.
type typePin struct {
	spelling string
	want     graph.PropertyType
}

type typeEquivalence struct{ a, b string }

// typeMappingPins is the base of the grounding relation: spellings whose
// resolved constant is written out by hand here, independently of the map under
// test.
var typeMappingPins = []typePin{
	{"STRING", graph.TypeString},
	{"CHAR", graph.TypeString},
	{"VARCHAR", graph.TypeString},
	{"BYTES", graph.TypeBytes},
	{"BINARY", graph.TypeBytes},
	{"VARBINARY", graph.TypeBytes},
	{"BOOL", graph.TypeBool},
	{"BOOLEAN", graph.TypeBool},
	{"DATE", graph.TypeDate},

	{"ZONED TIME", graph.TypeTime},
	{"TIME WITH TIME ZONE", graph.TypeTime},

	{"LOCAL TIME", graph.TypeLocalTime},
	{"TIME WITHOUT TIME ZONE", graph.TypeLocalTime},

	{"TIMESTAMP", graph.TypeTimestamp},
	{"ZONED DATETIME", graph.TypeTimestamp},
	{"LOCAL DATETIME", graph.TypeTimestamp},
	{"TIMESTAMP WITH TIME ZONE", graph.TypeTimestamp},
	{"TIMESTAMP WITHOUT TIME ZONE", graph.TypeTimestamp},

	{"DURATION(YEAR TO MONTH)", graph.TypeDuration},
	{"DURATION(DAY TO SECOND)", graph.TypeDuration},

	{"INT", graph.TypeInt},
	{"INTEGER", graph.TypeInt},
	{"SMALLINT", graph.TypeInt16},
	{"SMALL INTEGER", graph.TypeInt16},
	{"BIGINT", graph.TypeInt64},
	{"BIG INTEGER", graph.TypeInt64},
	{"INT8", graph.TypeInt8},
	{"INTEGER8", graph.TypeInt8},
	{"INT256", graph.TypeInt256},

	{"UINT", graph.TypeUint},
	{"USMALLINT", graph.TypeUint16},
	{"UBIGINT", graph.TypeUint64},
	{"UINT8", graph.TypeUint8},
	{"UINT256", graph.TypeUint256},

	{"FLOAT", graph.TypeFloat},
	{"REAL", graph.TypeFloat32},
	{"DOUBLE", graph.TypeFloat64},
	{"DOUBLE PRECISION", graph.TypeFloat64},
	{"FLOAT16", graph.TypeFloat16},
	{"FLOAT32", graph.TypeFloat32},
	{"FLOAT64", graph.TypeFloat64},
	{"FLOAT128", graph.TypeFloat128},
	{"FLOAT256", graph.TypeFloat256},

	{"DECIMAL", graph.TypeDecimal},
	{"DEC", graph.TypeDecimal},

	// One row, not a family: ISO 39075 names no UUID value type, so there is
	// no alias or verbose form to fold and the grammar admits only the bare
	// keyword (GQL.g4 uuidType).
	{"UUID", graph.TypeUUID},

	{"ANY VALUE", graph.TypeAnyPropertyValue},
	{"ANY", graph.TypeAnyPropertyValue},
	{"PROPERTY VALUE", graph.TypeAnyPropertyValue},
	{"ANY PROPERTY VALUE", graph.TypeAnyPropertyValue},
}

func TestPropertyTypeMapping(t *testing.T) {
	for _, tt := range typeMappingPins {
		t.Run(tt.spelling, func(t *testing.T) {
			got, err := parseFirstProperty(t, tt.spelling)
			require.NoError(t, err)
			require.Equal(t, tt.want, got.Type)
			require.Equal(t, "p", got.Name)
			require.True(t, got.Nullable, "GQL is nullable by default")
		})
	}
}

// TestPropertyLengthQualifiersDropped covers the length/precision parenthetical
// being stripped before normalisation (ADR 0002).
func TestPropertyLengthQualifiersDropped(t *testing.T) {
	cases := []struct {
		spelling string
		want     graph.PropertyType
	}{
		{"VARCHAR(255)", graph.TypeString},
		{"CHAR(8)", graph.TypeString},
		{"STRING(100)", graph.TypeString},
		{"DECIMAL(10, 2)", graph.TypeDecimal},
		{"FLOAT(10)", graph.TypeFloat},
	}

	for _, tt := range cases {
		t.Run(tt.spelling, func(t *testing.T) {
			got, err := parseFirstProperty(t, tt.spelling)
			require.NoError(t, err)
			require.Equal(t, tt.want, got.Type)
		})
	}
}

// widthFoldPins is the second base of the grounding relation: parenthesised
// widths on the lattice, whose folded constant is written out by hand. They
// reach the bare INT, INTEGER and UINT rows through truncateParenthetical,
// which is where normaliseType rounds them (ADR 0050); the off-lattice widths
// are TestPropertyBinaryWidthRoundsUp's.
var widthFoldPins = []typePin{
	{"INT(8)", graph.TypeInt8},
	{"INT(16)", graph.TypeInt16},
	{"INT(32)", graph.TypeInt32},
	{"INT(64)", graph.TypeInt64},
	{"INT(128)", graph.TypeInt128},
	{"INT(256)", graph.TypeInt256},

	{"INTEGER(8)", graph.TypeInt8},
	{"INTEGER(16)", graph.TypeInt16},
	{"INTEGER(32)", graph.TypeInt32},
	{"INTEGER(64)", graph.TypeInt64},
	{"INTEGER(128)", graph.TypeInt128},
	{"INTEGER(256)", graph.TypeInt256},

	{"UINT(8)", graph.TypeUint8},
	{"UINT(16)", graph.TypeUint16},
	{"UINT(32)", graph.TypeUint32},
	{"UINT(64)", graph.TypeUint64},
	{"UINT(128)", graph.TypeUint128},
	{"UINT(256)", graph.TypeUint256},
}

// TestPropertyBinaryWidthParenthesisedFolds covers the ISO GQL binary-width
// parenthetical folding onto the corresponding width constant, so `INT(8)` and
// `INT8` resolve to the same PropertyType. The fold applies only where the
// grammar makes the parenthesised form a sibling of an explicit width token
// AND the parenthetical admits no scale: signedBinaryExactNumericType
// (GQL.g4:1815), unsignedBinaryExactNumericType (:1828), and
// verboseBinaryExactNumericType (:1841). A width between two constants rounds
// up to the wider one, TestPropertyBinaryWidthRoundsUp's subject; these are the
// widths the lattice holds exactly. It does NOT apply to FLOAT(p), whose
// parenthetical carries a scale slot (:1871) — that case is pinned in
// TestPropertyBinaryWidthNonFolds. Distinct from TestPropertyLengthQualifiersDropped,
// which pins the decimal/character-length parenthetical as still being dropped.
func TestPropertyBinaryWidthParenthesisedFolds(t *testing.T) {
	for _, tt := range widthFoldPins {
		t.Run(tt.spelling, func(t *testing.T) {
			got, err := parseFirstProperty(t, tt.spelling)
			require.NoError(t, err)
			require.Equal(t, tt.want, got.Type)
		})
	}
}

// TestPropertyBinaryWidthNonFolds pins the parenthesised spellings that fall
// through to the truncated-spelling lookup and land on the bare type. Two
// flavours here, kept in one table because they share the fallback path (the
// binary-integer widths that also reach it are in
// TestPropertyBinaryWidthOutsideTheLattice):
//
//   - FLOAT(p) and FLOAT(p, s) (:1871). The parenthetical is byte-identical
//     in shape to DECIMAL(p, s) at :1854, not to the binary integers, and
//     nothing in the grammar establishes that FLOAT's precision counts bits.
//     FLOAT(16) therefore resolves to TypeFloat — 64-bit, a safe superset —
//     rather than the narrower TypeFloat16. ADR 0049 makes not folding
//     gqlc's settled decision.
//   - Length-qualifier and DECIMAL forms (STRING(5), VARCHAR(255), CHAR(8),
//     DEC(8), DECIMAL(10, 2)). ADR 0002 drops these; overlap with
//     TestPropertyLengthQualifiersDropped is intentional — this table pins
//     that they still land on the fallback even after the width fold.
func TestPropertyBinaryWidthNonFolds(t *testing.T) {
	cases := []struct {
		spelling string
		want     graph.PropertyType
	}{
		{"FLOAT(16)", graph.TypeFloat},
		{"FLOAT(24)", graph.TypeFloat},
		{"FLOAT(32)", graph.TypeFloat},
		{"FLOAT(64)", graph.TypeFloat},
		{"FLOAT(10, 2)", graph.TypeFloat},
		{"DEC(8)", graph.TypeDecimal},
		{"STRING(5)", graph.TypeString},
		{"VARCHAR(255)", graph.TypeString},
		{"CHAR(8)", graph.TypeString},
		{"DECIMAL(10, 2)", graph.TypeDecimal},
	}

	for _, tt := range cases {
		t.Run(tt.spelling, func(t *testing.T) {
			got, err := parseFirstProperty(t, tt.spelling)
			require.NoError(t, err)
			require.Equal(t, tt.want, got.Type)
		})
	}
}

// TestPropertyBinaryWidthRoundsUp pins ADR 0050: a parenthesised binary width
// resolves to the narrowest width constant that holds it, read as a count of
// bits. Every spelling of the parenthesised form is driven, because the five
// heads reach the rule independently and SIGNED INTEGER(8) is the precedent for
// one of them being missed while its siblings pass. The widths straddle each
// lattice step — one below, on, one above — so an off-by-one at any boundary,
// or a rule that rounds down, fails a named subtest.
func TestPropertyBinaryWidthRoundsUp(t *testing.T) {
	signed := []typePin{
		{"1", graph.TypeInt8},
		{"7", graph.TypeInt8},
		{"8", graph.TypeInt8},
		{"9", graph.TypeInt16},
		{"10", graph.TypeInt16},
		{"15", graph.TypeInt16},
		{"16", graph.TypeInt16},
		{"17", graph.TypeInt32},
		{"20", graph.TypeInt32},
		{"31", graph.TypeInt32},
		{"32", graph.TypeInt32},
		{"33", graph.TypeInt64},
		{"63", graph.TypeInt64},
		{"64", graph.TypeInt64},
		{"65", graph.TypeInt128},
		{"127", graph.TypeInt128},
		{"128", graph.TypeInt128},
		{"129", graph.TypeInt256},
		{"255", graph.TypeInt256},
		{"256", graph.TypeInt256},
	}
	unsigned := []typePin{
		{"1", graph.TypeUint8},
		{"7", graph.TypeUint8},
		{"8", graph.TypeUint8},
		{"9", graph.TypeUint16},
		{"10", graph.TypeUint16},
		{"15", graph.TypeUint16},
		{"16", graph.TypeUint16},
		{"17", graph.TypeUint32},
		{"20", graph.TypeUint32},
		{"31", graph.TypeUint32},
		{"32", graph.TypeUint32},
		{"33", graph.TypeUint64},
		{"63", graph.TypeUint64},
		{"64", graph.TypeUint64},
		{"65", graph.TypeUint128},
		{"127", graph.TypeUint128},
		{"128", graph.TypeUint128},
		{"129", graph.TypeUint256},
		{"255", graph.TypeUint256},
		{"256", graph.TypeUint256},
	}

	for _, family := range []struct {
		heads []string
		pins  []typePin
	}{
		{[]string{"INT", "INTEGER", "SIGNED INTEGER"}, signed},
		{[]string{"UINT", "UNSIGNED INTEGER"}, unsigned},
	} {
		for _, head := range family.heads {
			for _, pin := range family.pins {
				spelling := head + "(" + pin.spelling + ")"
				t.Run(spelling, func(t *testing.T) {
					got, err := parseFirstProperty(t, spelling)
					require.NoError(t, err)
					require.Equal(t, pin.want, got.Type)
				})
			}
		}
	}
}

// TestPropertyBinaryWidthOutsideTheLattice pins the parenthesised integer
// widths at and past the lattice's ends (ADR 0050). A width wider than 256 has
// no constant that holds it and takes the widest, INT256 or UINT256, which both
// codegen targets refuse; the schema still parses. That includes a number too
// large for uint64, which is still wider than 256. Zero bits is not a width and
// is the one case that keeps the unqualified machine word. The digit separator
// and the leading zero are the grammar's own spellings of a number
// (UNSIGNED_DECIMAL_INTEGER, GQL.g4), so they are read for their value.
func TestPropertyBinaryWidthOutsideTheLattice(t *testing.T) {
	for _, tt := range []typePin{
		{"INT(0)", graph.TypeInt},
		{"UINT(0)", graph.TypeUint},
		{"INT(257)", graph.TypeInt256},
		{"UINT(257)", graph.TypeUint256},
		{"SIGNED INTEGER(1000)", graph.TypeInt256},
		{"UNSIGNED INTEGER(65536)", graph.TypeUint256},
		{"INT(18446744073709551615)", graph.TypeInt256},
		{"INT(18446744073709551616)", graph.TypeInt256},
		{"UINT(99999999999999999999999)", graph.TypeUint256},
		{"INT(08)", graph.TypeInt8},
		{"INT(1_6)", graph.TypeInt16},
		{"UNSIGNED INTEGER(0_10)", graph.TypeUint16},
		{"INT(10) NOT NULL", graph.TypeInt16},
		{"uint ( 10 )", graph.TypeUint16},
	} {
		t.Run(tt.spelling, func(t *testing.T) {
			got, err := parseFirstProperty(t, tt.spelling)
			require.NoError(t, err)
			require.Equal(t, tt.want, got.Type)
		})
	}
}

// TestPropertyBinaryWidthIgnoresHiddenTokens pins that the width is read from
// the tokens the parser saw, not from the source text between them. A comment
// is a hidden-channel token (GQL.g4 BRACKETED_COMMENT), and NOT NULL needs no
// space before it after a closing paren; each of these once reached the
// spelling table as text no row or width matched, and resolved to the machine
// word or failed outright.
func TestPropertyBinaryWidthIgnoresHiddenTokens(t *testing.T) {
	for _, tt := range []struct {
		spelling string
		want     graph.PropertyType
		nullable bool
	}{
		{"INT(10)NOT NULL", graph.TypeInt16, false},
		{"UINT(8)NOT NULL", graph.TypeUint8, false},
		{"INT(/* c */10)", graph.TypeInt16, true},
		{"INT(10 /* c */)", graph.TypeInt16, true},
		{"INT /* c */ (10)", graph.TypeInt16, true},
		{"UNSIGNED /* c */ INTEGER(33)", graph.TypeUint64, true},
		{"ZONED /* c */ DATETIME", graph.TypeTimestamp, true},
		{"DECIMAL(10, /* c */ 2) NOT NULL", graph.TypeDecimal, false},
		{"STRING(10)NOT NULL", graph.TypeString, false},
	} {
		t.Run(tt.spelling, func(t *testing.T) {
			got, err := parseFirstProperty(t, tt.spelling)
			require.NoError(t, err)
			require.Equal(t, tt.want, got.Type)
			require.Equal(t, tt.nullable, got.Nullable)
		})
	}
}

// TestPropertyBinaryWidthWhitespaceAndCase covers spelling variants where
// the same construct can be written with internal whitespace inside the
// parenthetical, a trailing NOT NULL, or lowercased input, plus one row from
// the decimal branch: decimalExactNumericType (GQL.g4:1854) puts notNull
// inside the parenthesised alternative rather than as a sibling of it, so the
// canonicalSpelling ordering (trim `NOT NULL` first, collapse the
// parenthetical after) is what keeps `DECIMAL(10, 2) NOT NULL` reaching the
// truncated fallback rather than landing on a stray key.
func TestPropertyBinaryWidthWhitespaceAndCase(t *testing.T) {
	cases := []struct {
		spelling string
		want     graph.PropertyType
		nullable bool
	}{
		{"INT ( 8 )", graph.TypeInt8, true},
		{"INTEGER(8) NOT NULL", graph.TypeInt8, false},
		{"int(8)", graph.TypeInt8, true},
		{"DECIMAL(10, 2) NOT NULL", graph.TypeDecimal, false},
	}

	for _, tt := range cases {
		t.Run(tt.spelling, func(t *testing.T) {
			got, err := parseFirstProperty(t, tt.spelling)
			require.NoError(t, err)
			require.Equal(t, tt.want, got.Type)
			require.Equal(t, tt.nullable, got.Nullable)
		})
	}
}

// TestCanonicalSpellingCommaSpacingIrrelevant pins the one clause of
// collapseParenthetical's contract that no end-to-end fixture can reach: comma
// spacing inside a parenthetical must not change the lookup key.
//
// It asserts on canonicalSpelling directly, which the rest of this file only
// does through typeSpellingsRowFor, because the behaviour is currently
// unobservable from property(). The suite already drives every comma-bearing
// grammar arm — FLOAT(10, 2), DECIMAL(10, 2), DECIMAL(10, 2) NOT NULL, plus
// STRING(2, 5) and BYTES(1, 10) in corpus_area_d1_test.go — and none of them
// can see it, because no typeSpellings row holds a comma. Every comma-bearing
// spelling therefore misses the full lookup and resolves down
// truncateParenthetical, which discards the parenthetical the collapse just
// rewrote. Deleting both ReplaceAll calls leaves the tree green.
//
// The clause becomes load-bearing the moment a comma-bearing row exists, which
// is exactly what gqlc-5md adds: DECIMAL(10,2) would start hitting the full
// lookup, and an uncollapsed DECIMAL(10, 2) would miss it and fall back to bare
// DECIMAL. Hence a pin now rather than a deletion. gqlc-825 carries the proof
// that the two lines cannot change any output today.
//
// Asserting the equivalence rather than the literal key is deliberate: the
// canonical form is an internal spelling, and pinning it verbatim would fail on
// a re-spelling that kept the property that matters. Unlike gqlc-h9n.21, this
// stays green after gqlc-5md lands.
func TestCanonicalSpellingCommaSpacingIrrelevant(t *testing.T) {
	for _, spaced := range []string{
		"DECIMAL(10, 2)",
		"DECIMAL(10 ,2)",
		"DECIMAL(10 , 2)",
		"DECIMAL( 10,2 )",
	} {
		t.Run(spaced, func(t *testing.T) {
			require.Equal(t, gql.CanonicalSpelling("DECIMAL(10,2)"), gql.CanonicalSpelling(spaced))
		})
	}
}

// widthSpellingEquivalences pairs each explicit width token with its
// parenthesised spelling, read suffix-first: {"INT8", "INT(8)"}.
var widthSpellingEquivalences = []typeEquivalence{
	{"INT8", "INT(8)"},
	{"INT16", "INT(16)"},
	{"INT32", "INT(32)"},
	{"INT64", "INT(64)"},
	{"INT128", "INT(128)"},
	{"INT256", "INT(256)"},

	{"INTEGER8", "INTEGER(8)"},
	{"INTEGER16", "INTEGER(16)"},
	{"INTEGER32", "INTEGER(32)"},
	{"INTEGER64", "INTEGER(64)"},
	{"INTEGER128", "INTEGER(128)"},
	{"INTEGER256", "INTEGER(256)"},

	{"UINT8", "UINT(8)"},
	{"UINT16", "UINT(16)"},
	{"UINT32", "UINT(32)"},
	{"UINT64", "UINT(64)"},
	{"UINT128", "UINT(128)"},
	{"UINT256", "UINT(256)"},
}

// TestPropertyBinaryWidthSuffixAndParenthesisedEquivalent asserts the property
// the bead is actually about: for the binary integer branches whose grammar
// makes the parenthesised form a sibling of an explicit width token, the two
// spellings resolve to the same PropertyType. A future edit that breaks the
// equivalence fails on this test, not on an incidental constant.
//
// FLOAT is deliberately excluded: FLOAT(p) does NOT fold onto FLOATp (see
// TestPropertyBinaryWidthNonFolds and the typeSpellings doc comment). Adding
// FLOAT pairs here would assert an equivalence the code intentionally does
// not honour.
func TestPropertyBinaryWidthSuffixAndParenthesisedEquivalent(t *testing.T) {
	for _, pair := range widthSpellingEquivalences {
		t.Run(pair.a+"_vs_"+pair.b, func(t *testing.T) {
			suf, err := parseFirstProperty(t, pair.a)
			require.NoError(t, err)
			par, err := parseFirstProperty(t, pair.b)
			require.NoError(t, err)
			require.Equal(t, suf.Type, par.Type, "%s and %s must resolve to the same PropertyType", pair.a, pair.b)
		})
	}
}

// TestPropertyNullability covers the nullable-by-default rule: a property is
// nullable unless its value type carries NOT NULL.
func TestPropertyNullability(t *testing.T) {
	nullable, err := parseFirstProperty(t, "INT")
	require.NoError(t, err)
	require.True(t, nullable.Nullable)

	notNull, err := parseFirstProperty(t, "INT NOT NULL")
	require.NoError(t, err)
	require.False(t, notNull.Nullable)
	require.Equal(t, graph.TypeInt, notNull.Type, "NOT NULL must not corrupt the type")
}

// verboseSignednessEquivalences pairs each explicitly-signed verbose spelling
// with its bare counterpart, read prefixed-first: {"SIGNED INTEGER", "INTEGER"}.
//
// The parenthesised block at the end is the composition of this table's property
// with widthSpellingEquivalences', and it is listed rather than left to follow
// from the two because it did not follow: the prefix rows all used a suffix width
// and the parenthetical rows all used no prefix, so `SIGNED INTEGER(8)` appeared
// in neither and resolved to TypeInt, the machine word, with its declared eight
// bits dropped. Two properties each pinned across a whole width range can still
// leave their conjunction unpinned, and that is where the defect sat.
var verboseSignednessEquivalences = []typeEquivalence{
	{"SIGNED INTEGER", "INTEGER"},
	{"SIGNED INTEGER8", "INTEGER8"},
	{"SIGNED INTEGER16", "INTEGER16"},
	{"SIGNED INTEGER32", "INTEGER32"},
	{"SIGNED INTEGER64", "INTEGER64"},
	{"SIGNED INTEGER128", "INTEGER128"},
	{"SIGNED INTEGER256", "INTEGER256"},
	{"SIGNED SMALL INTEGER", "SMALL INTEGER"},
	{"SIGNED BIG INTEGER", "BIG INTEGER"},

	{"UNSIGNED INTEGER", "UINT"},
	{"UNSIGNED INTEGER8", "UINT8"},
	{"UNSIGNED INTEGER16", "UINT16"},
	{"UNSIGNED INTEGER32", "UINT32"},
	{"UNSIGNED INTEGER64", "UINT64"},
	{"UNSIGNED INTEGER128", "UINT128"},
	{"UNSIGNED INTEGER256", "UINT256"},
	{"UNSIGNED SMALL INTEGER", "USMALLINT"},
	{"UNSIGNED BIG INTEGER", "UBIGINT"},

	{"SIGNED INTEGER(8)", "INTEGER(8)"},
	{"SIGNED INTEGER(16)", "INTEGER(16)"},
	{"SIGNED INTEGER(32)", "INTEGER(32)"},
	{"SIGNED INTEGER(64)", "INTEGER(64)"},
	{"SIGNED INTEGER(128)", "INTEGER(128)"},
	{"SIGNED INTEGER(256)", "INTEGER(256)"},

	{"UNSIGNED INTEGER(8)", "UINT(8)"},
	{"UNSIGNED INTEGER(16)", "UINT(16)"},
	{"UNSIGNED INTEGER(32)", "UINT(32)"},
	{"UNSIGNED INTEGER(64)", "UINT(64)"},
	{"UNSIGNED INTEGER(128)", "UINT(128)"},
	{"UNSIGNED INTEGER(256)", "UINT(256)"},
}

// TestPropertyVerboseIntegerSignedness covers the SIGNED / UNSIGNED prefix on
// verboseBinaryExactNumericType (GQL.g4:1825 for SIGNED?, :1838 for UNSIGNED).
// Both signednesses are equivalent to their bare verbose counterpart under the
// no-dialect principle: SIGNED INTEGER32 is INT32, UNSIGNED INTEGER8 is UINT8,
// and so on across the six width slots plus the bare / SMALL / BIG spellings.
// A mutation that drops any single alias row fails the corresponding named
// subtest here rather than a bulk count.
//
// SIGNED is optional in the grammar; UNSIGNED is mandatory. So bare `INTEGER`
// pins the SIGNED-absent case implicitly (it's already covered by
// TestPropertyTypeMapping), and the SIGNED-present rows here pin the explicit
// keyword equivalence.
func TestPropertyVerboseIntegerSignedness(t *testing.T) {
	for _, pair := range verboseSignednessEquivalences {
		t.Run(pair.a+"_equals_"+pair.b, func(t *testing.T) {
			pref, err := parseFirstProperty(t, pair.a)
			require.NoError(t, err)
			bare, err := parseFirstProperty(t, pair.b)
			require.NoError(t, err)
			require.Equal(t, bare.Type, pref.Type, "%s must resolve to the same PropertyType as %s", pair.a, pair.b)
		})
	}
}

// TestPropertyBareDurationRejectedAtParse pins the invariant this bead's
// duration-qualifier drop depends on: bare `DURATION` (without the mandatory
// `(YEAR TO MONTH)` / `(DAY TO SECOND)` qualifier) cannot reach the schema
// mapper because the grammar (GQL.g4:1914, `DURATION LEFT_PAREN
// temporalDurationQualifier RIGHT_PAREN`) requires the parenthetical. If a
// future grammar edit made the qualifier optional, `truncateParenthetical`
// would silently accept bare `DURATION` on the strength of the alias row
// typeSpellings["DURATION"], and this test would tell us — the invariant we
// rely on to justify a single TypeDuration constant would have shifted under
// us. Positive assertion: the parser's error listener produced its
// "syntax error at ..." message, not merely that some error occurred and not
// merely that the word "unsupported" is absent.
func TestPropertyBareDurationRejectedAtParse(t *testing.T) {
	src := `CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: DURATION }) }`
	_, err := gql.New().Parse(strings.NewReader(src))
	require.Error(t, err)
	require.True(t,
		strings.HasPrefix(err.Error(), "syntax error at "),
		"bare DURATION must be rejected by the parser's error listener (grammar requires the qualifier); got: %v", err,
	)
}

// TestRecordPropertyResolves pins the four record shapes the grammar admits
// (GQL.g4:1977-1980) against the encoding gqlc-be1me settled on. The braceless
// forms and the empty-brace form are DISTINCT types: `RECORD` declares fields
// exist and does not say which, `RECORD { }` declares there are none, and
// collapsing them would let a schema that promises nothing unify with one that
// promises anything.
func TestRecordPropertyResolves(t *testing.T) {
	for _, tc := range []struct {
		spelling string
		want     graph.PropertyType
	}{
		{"RECORD", graph.TypeAnyRecord},
		{"ANY RECORD", graph.TypeAnyRecord},
		{"RECORD { }", "RECORD<>"},
		{"{ }", "RECORD<>"},
		{"RECORD { a :: INT }", "RECORD<a INT>"},
		{"RECORD { a :: INT, b :: STRING }", "RECORD<a INT,b STRING>"},
		// RECORD is optional before the brace (GQL.g4:1979) and `typed` is
		// optional before the field's value type (:1997); neither spelling
		// changes the type.
		{"{ a :: INT, b :: STRING }", "RECORD<a INT,b STRING>"},
		{"RECORD { a INT, b STRING }", "RECORD<a INT,b STRING>"},
		{"RECORD { a :: RECORD { x :: INT, y :: INT }, b :: STRING }", "RECORD<a RECORD<x INT,y INT>,b STRING>"},
		{"RECORD { a :: LIST<INT> }", "RECORD<a LIST<INT>>"},
	} {
		t.Run(tc.spelling, func(t *testing.T) {
			got, err := parseFirstProperty(t, tc.spelling)
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Type)
			require.True(t, got.Nullable, "no NOT NULL was spelled")
		})
	}
}

// TestRecordFieldOrderCanonicalisedThroughParser is the guard the whole
// canonicalisation exists for, asserted where a user can reach it. Two schemas
// declaring the same fields in different orders describe one type, and the
// resolver unifies a query's property reference across labels by comparing
// whole types (the `prop.Type != unified.Type` refusal in
// func (s *scope) unifiedRefPropertyType, internal/resolver/scope.go) — so an
// implementation that encoded declaration order
// would refuse a valid query, and nothing else in the suite would notice.
func TestRecordFieldOrderCanonicalisedThroughParser(t *testing.T) {
	ab, err := parseFirstProperty(t, "RECORD { a :: INT, b :: STRING }")
	require.NoError(t, err)
	ba, err := parseFirstProperty(t, "RECORD { b :: STRING, a :: INT }")
	require.NoError(t, err)
	require.Equal(t, ab.Type, ba.Type)
}

// TestRecordNotNullBindsWhereItIsSpelled separates the record's own qualifier
// from its fields'. They are different syntax positions (recordType's own
// notNull? at GQL.g4:1979 versus the field's, inside its valueType) and reading
// the record's from a subtree scan would report a field's qualifier as the
// property's — the defect the list alternatives were written around: the
// `lt.NotNull() != nil` direct-child reads in func resolveValueType's
// ListValueTypeAlt* arms, stated in its doc comment's first bullet
// (propertytype.go). Reachable here through one more shape.
func TestRecordNotNullBindsWhereItIsSpelled(t *testing.T) {
	t.Run("on the record", func(t *testing.T) {
		got, err := parseFirstProperty(t, "RECORD { a :: INT } NOT NULL")
		require.NoError(t, err)
		require.Equal(t, graph.PropertyType("RECORD<a INT>"), got.Type)
		require.False(t, got.Nullable)
	})
	t.Run("on a field", func(t *testing.T) {
		got, err := parseFirstProperty(t, "RECORD { a :: INT NOT NULL }")
		require.NoError(t, err)
		require.Equal(t, graph.PropertyType("RECORD<a INT NOT NULL>"), got.Type)
		require.True(t, got.Nullable, "the field's qualifier is not the property's")
	})
	t.Run("on the braceless record", func(t *testing.T) {
		got, err := parseFirstProperty(t, "ANY RECORD NOT NULL")
		require.NoError(t, err)
		require.Equal(t, graph.TypeAnyRecord, got.Type)
		require.False(t, got.Nullable)
	})
}

// TestRecordDelimitedFieldNameQuoted is the forgery guard at the layer that can
// actually be forged. fieldName is an identifier (GQL.g4:2891) and identifier
// admits a delimited one, so a legal field name may contain the encoding's own
// separators, and RecordOf's quoting is what keeps a,b>c one field rather than
// three.
//
// The pin is the DECODED name, and that is the whole strength of the row. It
// used to be "`a,b>c`" with the argument that carrying the delimiters was
// consistency with propertyName — true then, and the consistency it demanded is
// what gqlc-tzu9r supplied by decoding at every identifier position instead. It
// also made this row weaker than it read: while the backticks travelled with the
// name they were themselves separator-free padding, so the two commas were never
// the only thing the encoding had to survive. Now they are.
func TestRecordDelimitedFieldNameQuoted(t *testing.T) {
	got, err := parseFirstProperty(t, "RECORD { `a,b>c` :: INT, z :: STRING }")
	require.NoError(t, err)

	fields := got.Type.Fields()
	require.Len(t, fields, 2, "the separators inside the delimited name must not split it")
	require.Equal(t, "a,b>c", fields[0].Name, "the delimiters are syntax, and only the name they delimit is the field's")
	require.Equal(t, graph.TypeInt, fields[0].Type)
	require.Equal(t, "z", fields[1].Name)
}

// TestDuplicateFieldNameRejected mirrors ADR 0030's reading of a repeated
// property name onto fields, for the same reason and, since ADR 0049, with the
// same permanent standing: the free ISO BNF states no uniqueness constraint, and of the two
// readings only "keep one and drop the other" can be wrong silently.
func TestDuplicateFieldNameRejected(t *testing.T) {
	_, err := parseFirstProperty(t, "RECORD { a :: INT, a :: STRING }")
	require.ErrorIs(t, err, gql.ErrDuplicateFieldName)
}

// TestClosedUnionPropertyResolves pins both closed-union alternatives
// (GQL.g4:1731-1732) and the set semantics gqlc-be1me chose for them: members
// sorted by their encoded spelling, exact duplicates dropped, and a lone
// unqualified member collapsing to itself, since `ANY VALUE<STRING>` admits
// precisely what `STRING` admits.
func TestClosedUnionPropertyResolves(t *testing.T) {
	for _, tc := range []struct {
		spelling string
		want     graph.PropertyType
	}{
		{"ANY VALUE<STRING | INT>", "UNION<INT|STRING>"},
		{"ANY<STRING | INT>", "UNION<INT|STRING>"},
		{"STRING | INT", "UNION<INT|STRING>"},
		{"INT | STRING", "UNION<INT|STRING>"},
		{"STRING | INT | DATE", "UNION<DATE|INT|STRING>"},
		{"STRING | STRING", graph.TypeString},
		{"ANY VALUE<STRING>", graph.TypeString},
		{"LIST<STRING> | INT", "UNION<INT|LIST<STRING>>"},
		{"ANY VALUE<STRING | ANY VALUE<INT | DATE>>", "UNION<DATE|INT|STRING>"},
	} {
		t.Run(tc.spelling, func(t *testing.T) {
			got, err := parseFirstProperty(t, tc.spelling)
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Type)
			require.True(t, got.Nullable, "no NOT NULL binds to the property here")
		})
	}
}

// TestClosedUnionMemberOrderCanonicalisedThroughParser is the union half of
// TestRecordFieldOrderCanonicalisedThroughParser, and carries the same argument.
func TestClosedUnionMemberOrderCanonicalisedThroughParser(t *testing.T) {
	si, err := parseFirstProperty(t, "ANY VALUE<STRING | INT>")
	require.NoError(t, err)
	is, err := parseFirstProperty(t, "ANY VALUE<INT | STRING>")
	require.NoError(t, err)
	require.Equal(t, si.Type, is.Type)
}

// TestClosedUnionTrailingNotNullBindsToTheRightMember records a reading a schema
// author may well not expect, which is why it is pinned rather than left to
// follow from the code. Neither closed-union alternative admits a notNull of its
// own (GQL.g4:1731-1732), so the qualifier in `STRING | INT NOT NULL` is inside
// the right member's valueType and belongs to that member. gqlc takes the
// grammar's reading rather than the charitable one; ADR 0039 argues why.
func TestClosedUnionTrailingNotNullBindsToTheRightMember(t *testing.T) {
	got, err := parseFirstProperty(t, "STRING | INT NOT NULL")
	require.NoError(t, err)
	require.Equal(t, graph.PropertyType("UNION<INT NOT NULL|STRING>"), got.Type)
	require.True(t, got.Nullable, "the property itself is unqualified")
}

// TestDeclinedFamilyInsideRecordOrUnionSurfacesItsOwnSentinel is the behaviour
// change the recursion brings, stated positively. declineValueType deliberately
// did not descend (func declineValueType, propertytype.go: its switch inspects the
// handed valueType's own alternative and never recurses) because the outer context was the only
// thing it could answer for; now that records and unions resolve their parts,
// the part that cannot resolve reports its own family. A reader who sees
// ErrUnsupportedType bare for `PATH | STRING` is reading a regression.
func TestDeclinedFamilyInsideRecordOrUnionSurfacesItsOwnSentinel(t *testing.T) {
	for _, tc := range []struct {
		spelling string
		want     error
	}{
		{"PATH | STRING", gql.ErrPathValueType},
		{"RECORD { p :: PATH }", gql.ErrPathValueType},
		{"RECORD { n :: ANY NODE }", gql.ErrReferenceValueType},
		{"ANY VALUE<STRING | NOTHING>", gql.ErrImmaterialValueType},
		{"RECORD { r :: RECORD { p :: PATH } }", gql.ErrPathValueType},
	} {
		t.Run(tc.spelling, func(t *testing.T) {
			_, err := parseFirstProperty(t, tc.spelling)
			require.ErrorIs(t, err, tc.want)
		})
	}
}

// typeSpellingsRowFor resolves a spelling to the typeSpellings key normaliseType
// would read for it, mirroring that function's two-step lookup so that a row
// reached only through truncateParenthetical still counts. This is the one place
// the completeness gate touches the map under test, and the split matters: the
// map decides only *which* row a pin covers, never *whether* the pin is right,
// because every typePin's want is written out by hand.
func typeSpellingsRowFor(spelling string) (string, bool) {
	full := gql.CanonicalSpelling(spelling)
	if _, ok := gql.TypeSpellings[full]; ok {
		return full, true
	}
	truncated := gql.TruncateParenthetical(full)
	if _, ok := gql.TypeSpellings[truncated]; ok {
		return truncated, true
	}
	return "", false
}

// TestTypeSpellingsEveryRowPinned is the completeness gate: every row of
// typeSpellings must be grounded in a hand-written end-to-end assertion. A row
// is grounded if some typePin resolves to it, or if an equivalence pair links it
// to a row that is — the relation is symmetric and closed to a fixpoint, so
// `UNSIGNED INTEGER32` inherits its grounding from `UINT32` inheriting it from
// `TestPropertyTypeMapping`.
//
// The grounding is computed from the pin and equivalence tables rather than read
// off typeSpellings, because reading the expected constants off the map would
// make the gate agree with any repointing of it — the evidentiary circularity
// gqlc-exl rules out for golden snapshots, in a smaller form. What this catches
// instead is the silent failure mode of the status quo: a row added, or
// repointed onto an existing row, with no assertion behind it. A corpus entry
// saying the fixture "resolves" cannot catch that, which is the decision
// recorded next to the manifest in corpus_test.go.
//
// DURATION is grounded without an exemption: bare DURATION is a syntax error
// (TestPropertyBareDurationRejectedAtParse), but DURATION(YEAR TO MONTH) is
// pinned and reaches the row down the same fallback the production code takes.
func TestTypeSpellingsEveryRowPinned(t *testing.T) {
	grounded := make(map[string]bool, len(gql.TypeSpellings))
	row := func(spelling string) string {
		got, ok := typeSpellingsRowFor(spelling)
		require.True(t, ok, "pinned spelling %q reaches no typeSpellings row, so it grounds nothing", spelling)
		return got
	}

	for _, table := range [][]typePin{typeMappingPins, widthFoldPins} {
		for _, pin := range table {
			grounded[row(pin.spelling)] = true
		}
	}

	var linked [][2]string
	for _, table := range [][]typeEquivalence{widthSpellingEquivalences, verboseSignednessEquivalences} {
		for _, pair := range table {
			linked = append(linked, [2]string{row(pair.a), row(pair.b)})
		}
	}
	for changed := true; changed; {
		changed = false
		for _, pair := range linked {
			if grounded[pair[0]] != grounded[pair[1]] {
				grounded[pair[0]], grounded[pair[1]] = true, true
				changed = true
			}
		}
	}

	ungrounded := make([]string, 0, len(gql.TypeSpellings))
	for key := range gql.TypeSpellings {
		if !grounded[key] {
			ungrounded = append(ungrounded, key)
		}
	}
	sort.Strings(ungrounded)
	require.Empty(t, ungrounded,
		"every typeSpellings row needs an end-to-end pin: add the spelling to typeMappingPins or widthFoldPins with the constant you expect, "+
			"or to an equivalence table if it is an alias of a row that already has one")
}

// TestPropertyUUIDIsNotReserved is cited by name from GQL.g4, above the
// uuidType rule. ISO GQL has no UUID keyword, so a name spelled uuid is valid
// ISO input and must keep parsing: UUID is in nonReservedWords (bd gqlc-dftpc),
// as VECTOR is. Before that it was reserved and every bare row below failed
// with "no viable alternative".
//
// Each name position is its own row because nonReservedWords is reached from
// regularIdentifier, and a position that took a narrower identifier rule would
// stay broken while the others passed. The delimited spellings, once the only
// way to write the name, are kept so the change visibly costs them nothing.
func TestPropertyUUIDIsNotReserved(t *testing.T) {
	load := func(t *testing.T, src string) schema.Schema {
		t.Helper()
		got, err := gql.New().Parse(strings.NewReader(src))
		require.NoError(t, err, "UUID is non-reserved, so a name spelled uuid must parse")
		return got
	}

	for _, tt := range []struct{ src, name string }{
		{"CREATE PROPERTY GRAPH TYPE T AS { (:Doc { uuid :: STRING }) }", "uuid"},
		{"CREATE PROPERTY GRAPH TYPE T AS { (:Doc { UUID :: STRING }) }", "UUID"},
		{"CREATE PROPERTY GRAPH TYPE T AS { (uuid :Doc { uuid :: STRING }) }", "uuid"},
		{"CREATE PROPERTY GRAPH TYPE T AS { (:Doc { `uuid` :: STRING }) }", "uuid"},
		{`CREATE PROPERTY GRAPH TYPE T AS { (:Doc { "uuid" :: STRING }) }`, "uuid"},
	} {
		t.Run("property "+tt.src, func(t *testing.T) {
			got := load(t, tt.src)
			require.Len(t, got.Nodes, 1)
			for _, node := range got.Nodes {
				require.Len(t, node.Properties, 1)
				require.Contains(t, node.Properties, tt.name, "the name keeps its case")
				require.Equal(t, graph.TypeString, node.Properties[tt.name].Type)
			}
		})
	}

	for _, label := range []string{"Uuid", "UUID", "uuid"} {
		t.Run("node label "+label, func(t *testing.T) {
			got := load(t, "CREATE PROPERTY GRAPH TYPE T AS { (:"+label+" { id :: STRING }) }")
			require.Contains(t, got.Nodes, graph.LabelSetKey(label))
		})

		t.Run("edge label "+label, func(t *testing.T) {
			got := load(t, "CREATE GRAPH TYPE G { (:A), (:B), (:A)-[:"+label+"]->(:B) }")
			require.Len(t, got.Edges, 1)
			for key := range got.Edges {
				require.Equal(t, graph.LabelSetKey(label), key.KeyLabels)
			}
		})
	}

	// The type keyword still resolves in type position, beside the same word
	// as a label and a property name: non-reserved is not "no longer a type".
	t.Run("uuid :: UUID", func(t *testing.T) {
		got := load(t, "CREATE PROPERTY GRAPH TYPE T AS { (:Uuid { uuid :: UUID NOT NULL }) }")
		node, ok := got.Nodes[graph.LabelSetKey("Uuid")]
		require.True(t, ok)
		require.Equal(t, graph.TypeUUID, node.Properties["uuid"].Type)
		require.False(t, node.Properties["uuid"].Nullable)
	})
}

// TestVectorPropertyResolves pins VECTOR's spellings end to end: the dimension
// dropped (ADR 0002, ADR 0051), the element resolved through the ordinary
// spelling table and then folded by graph.VectorOf, and the outer NOT NULL read
// from the vector's own node rather than from the element.
func TestVectorPropertyResolves(t *testing.T) {
	for _, tc := range []struct {
		spelling string
		want     graph.PropertyType
		nullable bool
	}{
		{"VECTOR<FLOAT32>(1024)", "VECTOR<FLOAT32>", true},
		{"VECTOR<FLOAT32>(3) NOT NULL", "VECTOR<FLOAT32>", false},
		{"vector<float32>(3)", "VECTOR<FLOAT32>", true},
		{"VECTOR<FLOAT64>(3)", "VECTOR<FLOAT64>", true},
		{"VECTOR<FLOAT>(3)", "VECTOR<FLOAT64>", true},
		{"VECTOR<INT8>(3)", "VECTOR<INT8>", true},
		{"VECTOR<INTEGER8>(3)", "VECTOR<INT8>", true},
		{"VECTOR<INT16>(3)", "VECTOR<INT16>", true},
		{"VECTOR<INT32>(3)", "VECTOR<INT32>", true},
		{"VECTOR<INT64>(3)", "VECTOR<INT64>", true},
		{"VECTOR<INT>(3)", "VECTOR<INT64>", true},
		{"VECTOR<INTEGER>(3)", "VECTOR<INT64>", true},
		{"VECTOR<SIGNED INTEGER64>(3)", "VECTOR<INT64>", true},
		{"VECTOR<BIGINT>(3)", "VECTOR<INT64>", true},
		{"LIST<VECTOR<INT16>(4)>", "LIST<VECTOR<INT16>>", true},
	} {
		t.Run(tc.spelling, func(t *testing.T) {
			got, err := parseFirstProperty(t, tc.spelling)
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Type)
			require.Equal(t, tc.nullable, got.Nullable)
		})
	}
}

// TestVectorDimensionIsNotPartOfTheType is the drop stated as an equality: two
// dimensions of one element are one type, as STRING(10) and STRING(20) are.
func TestVectorDimensionIsNotPartOfTheType(t *testing.T) {
	a, err := parseFirstProperty(t, "VECTOR<FLOAT32>(3)")
	require.NoError(t, err)
	b, err := parseFirstProperty(t, "VECTOR<FLOAT32>(4096)")
	require.NoError(t, err)
	require.Equal(t, a.Type, b.Type)
}

// TestVectorElementRefused pins ErrVectorElementType for every way an element
// can be wrong: a non-numeric, a numeric with no Cypher 25 coordinate, and an
// admitted element carrying a NOT NULL. A declined family inside the element
// reports its own family, as it does inside a record or a union.
func TestVectorElementRefused(t *testing.T) {
	for _, tc := range []struct {
		spelling string
		want     error
		detail   string
	}{
		{"VECTOR<STRING>(3)", gql.ErrVectorElementType, "element STRING"},
		{"VECTOR<UINT8>(3)", gql.ErrVectorElementType, "element UINT8"},
		{"VECTOR<FLOAT16>(3)", gql.ErrVectorElementType, "element FLOAT16"},
		{"VECTOR<DECIMAL>(3)", gql.ErrVectorElementType, "element DECIMAL"},
		{"VECTOR<LIST<FLOAT32>>(3)", gql.ErrVectorElementType, "element LIST<FLOAT32>"},
		{"VECTOR<FLOAT32 NOT NULL>(3)", gql.ErrVectorElementType, "element FLOAT32 NOT NULL"},
		{"VECTOR<PATH>(3)", gql.ErrPathValueType, ""},
	} {
		t.Run(tc.spelling, func(t *testing.T) {
			_, err := parseFirstProperty(t, tc.spelling)
			require.ErrorIs(t, err, tc.want)
			require.ErrorIs(t, err, gql.ErrUnsupportedType)
			if tc.detail != "" {
				require.ErrorContains(t, err, tc.detail)
			}
		})
	}
}

// TestVectorDimensionIsMandatory pins the grammar's reading: Cypher 25's
// property type constraints spell both parameters, and so does vectorType.
func TestVectorDimensionIsMandatory(t *testing.T) {
	for _, spelling := range []string{"VECTOR<FLOAT32>", "VECTOR(3)", "VECTOR"} {
		t.Run(spelling, func(t *testing.T) {
			_, err := gql.New().Parse(strings.NewReader("CREATE PROPERTY GRAPH TYPE T AS { (:A { p :: " + spelling + " }) }"))
			require.ErrorContains(t, err, "syntax error")
		})
	}
}

// TestPropertyVectorIsNotReserved is cited by name from GQL.g4, above the
// vectorType rule. VECTOR is in nonReservedWords, as UUID is, so adding the
// type cost a schema author no name: a property, a label and a variable spelled
// vector all still parse, including beside the type itself, and the delimited
// spellings still work too.
func TestPropertyVectorIsNotReserved(t *testing.T) {
	for _, src := range []string{
		"CREATE PROPERTY GRAPH TYPE T AS { (:Doc { vector :: STRING }) }",
		"CREATE PROPERTY GRAPH TYPE T AS { (:Vector { vector :: STRING }) }",
		"CREATE PROPERTY GRAPH TYPE T AS { (:Vector { vector :: VECTOR<FLOAT32>(4) NOT NULL }) }",
		"CREATE PROPERTY GRAPH TYPE T AS { (vector :Doc { vector :: STRING }) }",
		"CREATE PROPERTY GRAPH TYPE T AS { (:Doc { `vector` :: STRING }) }",
		`CREATE PROPERTY GRAPH TYPE T AS { (:Doc { "vector" :: STRING }) }`,
	} {
		t.Run(src, func(t *testing.T) {
			got, err := gql.New().Parse(strings.NewReader(src))
			require.NoError(t, err, "VECTOR is non-reserved, so a name spelled vector must parse")
			require.Len(t, got.Nodes, 1)
			for _, node := range got.Nodes {
				require.Contains(t, node.Properties, "vector")
				require.Len(t, node.Properties, 1)
			}
		})
	}

	got, err := gql.New().Parse(strings.NewReader(
		"CREATE PROPERTY GRAPH TYPE T AS { (:Vector { vector :: VECTOR<FLOAT32>(4) NOT NULL }) }"))
	require.NoError(t, err)
	for _, node := range got.Nodes {
		require.Equal(t, graph.PropertyType("VECTOR<FLOAT32>"), node.Properties["vector"].Type)
		require.False(t, node.Properties["vector"].Nullable)
	}
}
