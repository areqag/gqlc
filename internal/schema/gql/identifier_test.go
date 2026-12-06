package gql_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/schema"
	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

func parseSchema(t *testing.T, src string) (schema.Schema, error) {
	t.Helper()
	return gql.New().Parse(strings.NewReader(src))
}

// TestADelimitedIdentifierDenotesTheSameNameAsTheBareSpelling is the whole of
// bd gqlc-tzu9r in one table. A delimited identifier's delimiters are syntax,
// not content (GQL 18.9), so every row here spells ONE name three ways and the
// three must reach the same schema.
//
// The assertion is on the entire schema.Schema rather than on the one field
// each row varies. That is deliberate: the defect it guards is a name reaching
// the model undecoded, and where such a name LANDS differs per position — a
// graph type name lands in Schema.Name, a label in a map KEY, a property name
// in a map key one level down. Comparing the whole value catches the leak
// wherever it comes to rest, and catches a decode that fixes one position by
// corrupting another.
//
// Comparing against a parse of the bare spelling, rather than against a
// hand-written expected value, is what keeps the row honest about what it
// pins: the claim is that the three spellings AGREE, not that any one of them
// produces some particular literal. A hand-written expectation would have to
// be re-blessed whenever the model changes shape, and would then be re-blessed
// to whatever the code did that day.
func TestADelimitedIdentifierDenotesTheSameNameAsTheBareSpelling(t *testing.T) {
	for _, tt := range []struct {
		position string
		bare     string
		accent   string
		double   string
	}{
		{
			"graph type name",
			"CREATE GRAPH TYPE G { (:A) }",
			"CREATE GRAPH TYPE `G` { (:A) }",
			`CREATE GRAPH TYPE "G" { (:A) }`,
		},
		{
			"node label",
			"CREATE GRAPH TYPE G { (:A) }",
			"CREATE GRAPH TYPE G { (:`A`) }",
			`CREATE GRAPH TYPE G { (:"A") }`,
		},
		{
			"edge label",
			"CREATE GRAPH TYPE G { (:A), (:B), (:A)-[:E]->(:B) }",
			"CREATE GRAPH TYPE G { (:A), (:B), (:A)-[:`E`]->(:B) }",
			`CREATE GRAPH TYPE G { (:A), (:B), (:A)-[:"E"]->(:B) }`,
		},
		{
			"property name",
			"CREATE GRAPH TYPE G { (:A { city :: INT64 }) }",
			"CREATE GRAPH TYPE G { (:A { `city` :: INT64 }) }",
			`CREATE GRAPH TYPE G { (:A { "city" :: INT64 }) }`,
		},
		{
			"record field name",
			"CREATE GRAPH TYPE G { (:A { p :: RECORD { city :: INT64 NOT NULL } }) }",
			"CREATE GRAPH TYPE G { (:A { p :: RECORD { `city` :: INT64 NOT NULL } }) }",
			`CREATE GRAPH TYPE G { (:A { p :: RECORD { "city" :: INT64 NOT NULL } }) }`,
		},
	} {
		t.Run(tt.position, func(t *testing.T) {
			want, err := parseSchema(t, tt.bare)
			require.NoError(t, err,
				"the bare control does not parse, so every row below compares against nothing")

			for _, spelling := range []struct{ kind, src string }{
				{"accent-quoted", tt.accent},
				{"double-quoted", tt.double},
			} {
				t.Run(spelling.kind, func(t *testing.T) {
					got, err := parseSchema(t, spelling.src)
					require.NoError(t, err,
						"the delimited spelling does not parse, so this row tests nothing")
					require.Equal(t, want, got,
						"the %s spelling of the %s reaches the model as different bytes "+
							"from the bare one, so the two spellings declare two types that "+
							"never unify", spelling.kind, tt.position)
				})
			}
		})
	}
}

// TestARecordFieldNameReachesTheEncodingDecoded is bd gqlc-tzu9r's own
// falsifier, kept as a row of its own rather than folded into the table above.
// The table asserts that the three spellings AGREE; this asserts what they agree
// ON, which is the half a comparison against a control cannot state. If both the
// bare and the delimited readings regressed together the table would still pass.
//
// The encoding is the thing the bead is about: it is what makes two spellings of
// a record ONE type, so a schema writing `city` and a query writing city declared
// two carriers and two helper pairs for what the author wrote once.
func TestARecordFieldNameReachesTheEncodingDecoded(t *testing.T) {
	for _, spelling := range []string{"city", "`city`", `"city"`} {
		t.Run(spelling, func(t *testing.T) {
			got, err := parseSchema(t,
				"CREATE GRAPH TYPE G { (:A { p :: RECORD { "+spelling+" :: INT64 NOT NULL } }) }")
			require.NoError(t, err)

			node := got.Nodes["A"]
			require.Equal(t, graph.PropertyType("RECORD<city INT64 NOT NULL>"), node.Properties["p"].Type)
		})
	}
}

// TestTwoSpellingsOfOneNameCollide is the consequence the table above cannot
// reach: if the three spellings denote one name, then writing two of them side
// by side declares the same name twice, and the duplicate rules must see it.
//
// It is a separate claim from equality because a decode placed BELOW the
// duplicate check would satisfy the table and fail here — the model would hold
// two identical names and the map that was supposed to notice would have been
// consulted on the source bytes. That is the ordering these rows pin, and the
// reason the decode sits at the identifier read rather than after it.
func TestTwoSpellingsOfOneNameCollide(t *testing.T) {
	t.Run("record field names", func(t *testing.T) {
		_, err := parseSchema(t,
			"CREATE GRAPH TYPE G { (:A { p :: RECORD { city :: INT64, `city` :: STRING } }) }")
		require.ErrorIs(t, err, gql.ErrDuplicateFieldName)
	})
	t.Run("property names", func(t *testing.T) {
		_, err := parseSchema(t,
			"CREATE GRAPH TYPE G { (:A { city :: INT64, `city` :: STRING }) }")
		require.ErrorIs(t, err, gql.ErrDuplicatePropertyName)
	})
}

// TestDelimitedIdentifierEscapes walks the decoder over the forms
// ESCAPED_CHARACTER admits (GQL.g4:3145-3186) and the doubled-delimiter rule
// beside it, one row per decision the byte walk makes.
//
// Each row asserts the DECODED name rather than merely that the source parses,
// because every one of these parsed before this bead too — the lexer has always
// admitted them, and it was the reader above it that took the bytes as the name.
//
// The doubled-delimiter rows are the reason decoding cannot live in the model
// constructors: each decodes to a name that CONTAINS the byte that delimited it,
// so a bare string arriving at graph.RecordOf cannot be asked whether it is
// still quoted.
func TestDelimitedIdentifierEscapes(t *testing.T) {
	for _, tt := range []struct {
		name     string
		spelling string
		want     string
	}{
		{"an undelimited body is itself", "`abc`", "abc"},
		{"a doubled accent is one accent", "`a``b`", "a`b"},
		{"a doubled double quote is one double quote", `"a""b"`, `a"b`},
		{"the other delimiter is ordinary content", "`a\"\"b`", `a""b`},
		{"an escaped accent", "`a\\`b`", "a`b"},
		{"an escaped reverse solidus", `"a\\b"`, `a\b`},
		{"an escaped tab", `"a\tb"`, "a\tb"},
		{"an escaped backspace", `"a\bb"`, "a\bb"},
		{"an escaped new line", `"a\nb"`, "a\nb"},
		{"an escaped carriage return", `"a\rb"`, "a\rb"},
		{"an escaped form feed", `"a\fb"`, "a\fb"},
		{"an escaped single quote", `"a\'b"`, "a'b"},
		{"an escaped double quote", "`a\\\"b`", `a"b`},
		{"a four-digit unicode escape", "`a" + "\\" + "u0041b`", "aAb"},
		{"a six-digit unicode escape", `"a\U01F600b"`, "a\U0001F600b"},
		{"a non-ASCII body copies through", "`дерево`", "дерево"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSchema(t, "CREATE GRAPH TYPE "+tt.spelling+" { (:A) }")
			require.NoError(t, err, "the spelling must parse, or the row asserts nothing")
			require.Equal(t, tt.want, got.Name)
		})
	}
}

// TestDelimitedIdentifierRefusals is the other half of the decoder: the names it
// can read the shape of and not the meaning of.
//
// Every source here parses — the lexer admits all four — so before this bead each
// produced a name, silently. The rows are per position as well as per refusal
// because the refusal must reach every identifier read: a conversion missed at
// one site leaves that position minting the old name while the others refuse,
// and the module suite stays green, so only a row per site can see it.
//
// The nine converted sites, each of which some row below reaches:
//
//	listener.go     graph type name; node type name (pattern, phrase);
//	                edge type name (pattern, phrase)
//	nodetype.go     label, LABEL spelling; label, labelSetSpecification spelling
//	propertytype.go property name; record field name
//
// That list is the claim, and it is checkable: reverting any one of the nine to
// a raw .GetText() read must red a row here and nothing else. Five of the nine
// were unwitnessed when this test was first written — the four type-name sites
// (found in review, bd gqlc-izn02) and the LABEL spelling (found while adding
// rows for the other four). If a site is ever added, add its row or narrow this
// list; prose must not promise rows the table does not hold.
func TestDelimitedIdentifierRefusals(t *testing.T) {
	for _, tt := range []struct {
		name string
		src  string
		want error
	}{
		{
			"a no-escape graph type name",
			`CREATE GRAPH TYPE @"G" { (:A) }`,
			gql.ErrNoEscapeIdentifier,
		},
		{
			"a no-escape label",
			`CREATE GRAPH TYPE G { (:@"A") }`,
			gql.ErrNoEscapeIdentifier,
		},
		{
			"a no-escape property name",
			`CREATE GRAPH TYPE G { (:A { @"city" :: INT64 }) }`,
			gql.ErrNoEscapeIdentifier,
		},
		{
			"a no-escape record field name",
			`CREATE GRAPH TYPE G { (:A { p :: RECORD { @"city" :: INT64 } }) }`,
			gql.ErrNoEscapeIdentifier,
		},
		{
			"an empty graph type name",
			`CREATE GRAPH TYPE "" { (:A) }`,
			gql.ErrEmptyIdentifier,
		},
		{
			"an empty label",
			`CREATE GRAPH TYPE G { (:"") }`,
			gql.ErrEmptyIdentifier,
		},
		{
			"an empty property name",
			"CREATE GRAPH TYPE G { (:A { `` :: INT64 }) }",
			gql.ErrEmptyIdentifier,
		},
		{
			"an unpaired surrogate",
			`CREATE GRAPH TYPE "\uD800" { (:A) }`,
			gql.ErrIdentifierEscape,
		},
		{
			"a six-digit escape above the Unicode maximum",
			`CREATE GRAPH TYPE "\U110000" { (:A) }`,
			gql.ErrIdentifierEscape,
		},
		// Two rows stood here until gqlc-649co, both refusing a label carrying the
		// key separator with ErrAmpersandInLabel. They are not deleted coverage:
		// they became TestAnAmpersandBearingLabelKeysAsOneLabel below, which is
		// the same two sources asserted as acceptances.
		//
		// The four rows below are the node-type and edge-type NAME positions, one
		// per listener site: EnterNodeTypePattern, EnterNodeTypePhrase,
		// EnterEdgeTypePattern, EnterEdgeTypePhrase. Each was converted to
		// identifierName by this branch and each was reachable by no test until
		// now: reverting either node site to GetText() left the whole module suite
		// green while a raw delimited name reached NodeType.Name through the public
		// Parse, and the same held for both edge sites and Edge.Name (found in
		// review, bd gqlc-izn02). These names are not cosmetic — the node name keys
		// temporalCarrierSet and lands in the resolver's declared index — so a site
		// reverting silently is this bead's own defect returning at a position with
		// every gate green.
		{
			"a no-escape node type name in the pattern form",
			`CREATE PROPERTY GRAPH TYPE T AS { NODE TYPE @"N" (:A) }`,
			gql.ErrNoEscapeIdentifier,
		},
		{
			"a no-escape node type name in the phrase form",
			`CREATE PROPERTY GRAPH TYPE T AS { NODE TYPE @"N" :A }`,
			gql.ErrNoEscapeIdentifier,
		},
		{
			"a no-escape edge type name in the pattern form",
			`CREATE PROPERTY GRAPH TYPE T AS { (:A), (:B), DIRECTED EDGE TYPE @"E" (:A)-[:R]->(:B) }`,
			gql.ErrNoEscapeIdentifier,
		},
		{
			"a no-escape edge type name in the phrase form",
			`CREATE PROPERTY GRAPH TYPE T AS { NODE TYPE :A AS a, NODE TYPE :B AS b,
				DIRECTED EDGE TYPE @"E" :R CONNECTING (a -> b) }`,
			gql.ErrNoEscapeIdentifier,
		},
		// The LABEL spelling is a SEPARATE read from every other label row above.
		// labelSetPhrase has three alternatives (GQL.g4:1679) and only `LABEL
		// labelName` reaches labelSet's single-name branch; `:A` and `:A&B` both
		// route through labelSetSpecification's loop instead. So the four label
		// rows above all exercise the loop, and reverting the single-name branch to
		// GetText() left the entire module suite green. This row is the one that
		// reds it.
		{
			"a no-escape label in the LABEL spelling",
			`CREATE PROPERTY GRAPH TYPE T AS { NODE TYPE N (LABEL @"A") }`,
			gql.ErrNoEscapeIdentifier,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseSchema(t, tt.src)
			skipPending(t, err)
			require.ErrorIs(t, err, tt.want)
		})
	}
}

// TestAnAmpersandBearingLabelKeysAsOneLabel is the acceptance that replaced
// ErrAmpersandInLabel (bd gqlc-649co), taken through the public Parse at both
// label positions — a node's and an edge's, which reach labelSet through separate
// callers — func labelSet's `p.LabelName()` arm and its
// `spec.AllLabelName()` loop, both in nodetype.go.
//
// What it asserts is the KEY SPELLING, not merely that the parse succeeded, and
// that distinction is the whole test. Deleting the parser's refusal without
// quoting the key also makes both sources parse — and yields the key
// "A&B", which is byte-identical to the two-label set (:A&B) and is precisely the
// type-identity forgery the refusal existed to prevent. Only the spelling can
// tell those two changes apart, so a bare require.NoError here would vouch for
// the defect.
//
// The last stanza is that forgery stated as a value: the one-label and two-label
// sets must key differently, and each must decode back to what its author wrote.
func TestAnAmpersandBearingLabelKeysAsOneLabel(t *testing.T) {
	t.Run("a node label", func(t *testing.T) {
		got, err := parseSchema(t, "CREATE GRAPH TYPE G { (:`A&B`) }")
		require.NoError(t, err)
		require.Contains(t, got.Nodes, graph.LabelSetKey("`A&B`"),
			"the key quotes the label; spelled A&B it would be the two-label set")
		require.Equal(t, graph.LabelSet{"A&B"}, graph.LabelSetKey("`A&B`").Split())
	})

	t.Run("an edge label", func(t *testing.T) {
		got, err := parseSchema(t, "CREATE GRAPH TYPE G { (:A), (:B), (:A)-[:`E&F`]->(:B) }")
		require.NoError(t, err)
		require.Len(t, got.Edges, 1)
		for key := range got.Edges {
			require.Equal(t, graph.LabelSetKey("`E&F`"), key.KeyLabels)
			require.Equal(t, graph.LabelSet{"E&F"}, key.KeyLabels.Split())
		}
	})

	// The negative control, and the reason the acceptances above do not read as
	// "label validation was deleted". ErrAmpersandInLabel went because the key
	// stopped colliding, not because a label stopped being checked: the three
	// identifier refusals still stand at the same position, and a label that
	// decodes to no name at all is still refused there. Without this, every row
	// above would pass under a labelName that returned the raw token text.
	t.Run("a label that names nothing is still refused", func(t *testing.T) {
		_, err := parseSchema(t, "CREATE GRAPH TYPE G { (:``) }")
		require.ErrorIs(t, err, gql.ErrEmptyIdentifier)
	})

	t.Run("the two sets it must not forge", func(t *testing.T) {
		require.NotEqual(t, graph.LabelSet{"A", "B"}.Key(), graph.LabelSet{"A&B"}.Key(),
			"the forgery: one label spelling itself as two")
		require.Equal(t, graph.LabelSet{"A&B"}, graph.LabelSet{"A&B"}.Key().Split())
		require.Equal(t, graph.LabelSet{"A", "B"}, graph.LabelSet{"A", "B"}.Key().Split())
	})
}

// TestTheNoEscapeRefusalIsAboutTheLEADINGMarker is ErrNoEscapeIdentifier's
// negative control, and what it pins is the ANCHORING of that refusal rather than
// the refusal itself. `@` opens a no-escape identifier only in the marker
// position; inside a delimited body it is an ordinary character, matched by the
// character representation fragment like any other.
//
// Every one of the eight rows above spells the marker as `@"…"`, so all eight
// agree with a guard that merely asks whether an `@` appears ANYWHERE. Weakening
// strings.HasPrefix to strings.Contains left the whole module suite green
// (measured, bd gqlc-dlfvg) — and it is not an equivalent guard: it refuses this
// name, so a valid schema would be rejected with a sentinel about an escape
// convention its author did not use. The anchoring also carries the slice on the
// next line, which assumes byte 0 is the delimiter.
//
// Both delimiter kinds are spelled because the guard is read before the delimiter
// is known, and each body then decodes under a different delimiter byte.
func TestTheNoEscapeRefusalIsAboutTheLEADINGMarker(t *testing.T) {
	for _, tt := range []struct{ kind, src string }{
		{"accent-quoted", "CREATE GRAPH TYPE G { (:`a@b`) }"},
		{"double-quoted", `CREATE GRAPH TYPE G { (:"a@b") }`},
	} {
		t.Run(tt.kind, func(t *testing.T) {
			got, err := parseSchema(t, tt.src)
			require.NoError(t, err,
				"an @ inside the body is content, not the no-escape marker")
			require.NotErrorIs(t, err, gql.ErrNoEscapeIdentifier)
			require.Contains(t, got.Nodes, graph.LabelSetKey("a@b"))
		})
	}
}

// TestTheCorpusDelimitedIdentifiersFixtureResolvesDecoded pins the model that
// corpus file 12.6-graph-type-statement/delimited_identifiers.gql produces.
//
// The corpus manifest already lists it as `resolves`, and that is all it says: a
// resolving entry names no schema, so the file went on passing while both its
// names carried their delimiters (corpus_test.go states this limit outright —
// the corpus is a coverage instrument, not a model-identity instrument).
//
// This is the hand-written pin the corpus asks for in its place. It is not a
// golden snapshot: gqlc-exl's standing argument is that round-tripping launders
// current behaviour into "expected", and this file's current behaviour is
// precisely what was wrong. The two names below are written out, and the reason
// the file is worth a row of its own is that it spells BOTH delimiter kinds in
// one declaration — the mixed source no single-spelling row reaches.
func TestTheCorpusDelimitedIdentifiersFixtureResolvesDecoded(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(
		fixtureDir, "corpus", "12.6-graph-type-statement", "delimited_identifiers.gql"))
	require.NoError(t, err)

	got, err := parseSchema(t, string(src))
	require.NoError(t, err)
	require.Equal(t, "Seed", got.Name, "the accent-quoted graph type name")
	require.Contains(t, got.Nodes, graph.LabelSetKey("Person"), "the double-quoted label")
}
