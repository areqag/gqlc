package gql_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/schema"
	"github.com/chibidi-io/gqlc/internal/schema/gql"
	"github.com/chibidi-io/gqlc/internal/schema/gql/annexd"
)

// The corpus is a third fixture category beside valid/ and invalid/: every file
// in it is syntactically valid ISO GQL, and the manifest below states, for each,
// whether this parser resolves it today or rejects it with a named sentinel. A
// syntax error in a corpus file is a test failure, not an outcome — syntax
// negatives belong in invalid/.
//
// It exists because three separate defects shared one shape: a grammar
// alternative the ANTLR listener neither handled nor rejected, which parsed,
// collected nothing, and returned an empty schema with a nil error. Per-bug tests
// catch none of that, because nobody knows to write them. Until ADR 0052's
// cutover the obligation was enumerated from GQL.g4 (every reachable rule, token
// and alternative needed a corpus file); that gate went with the grammar it
// measured. What stands in for it now is the ISO production gate in
// internal/gql/parser, over all 814 of ISO's productions, and the lowering's own
// rule that a tree node it does not name is refused rather than skipped.
//
// The two counts below do something narrower, and it is worth being exact about
// which: the ratio is not a coverage measure. It makes support progress legible — implementing a construct
// moves entries from unsupported to resolves and bumps wantCorpusResolving.
//
// It does not make a support regression fail the build. Both counts are computed
// from the outcomes the manifest declares and never run the resolver, so no change
// to resolving code can move either one: forcing the edge type guard in resolve.go
// to reject, or making propertytype.go accept the RECORD value type it declines,
// leaves TestCorpusSize green and reddens TestCorpusOutcomes, which is the test that
// executes each file against the outcome its entry declares. A drop here is an
// author demoting an entry, not the resolver losing a construct.
//
// What wantCorpusEntries does catch, and nothing else does, is a file deleted from
// disk and from the manifest in one change. TestCorpusManifest's bijection is an
// ElementsMatch over the two sides, so it stays satisfied when both shrink together.
// The count is then the only assertion left that the corpus was ever larger — the same
// argument wantSemanticCases makes below, holding here for the same reason.
//
// One spelling is a trap when authoring files, pinned by TestCorpusSpellingTraps:
// a parameter reference carries two sigils. Working COPY OF sources are
// "CURRENT_SCHEMA/gt", "HOME_SCHEMA/gt", "./gt", "/a/b/gt", "../a/gt" and "$$gt";
// a bare "s/gt" is a syntax error, because an identifier is not a <schema
// reference>.
//
// wantSemanticCases is the same kind of pin for the third count, and it is the only
// thing that makes the number of declared blind spots anything other than
// self-declared: deleting a semanticCase row along with its entry's bead and reason
// is otherwise green, so a case that was never written and one that was quietly
// removed look identical. A drop is legitimate exactly once per case — when the bead
// lands, TestSemanticCaseCollisions goes red, and the row is deleted with this number
// — which is why it is a pin to repin rather than a lower bound.
//
// What the manifest deliberately does NOT do (gqlc-h9n.24). `resolves` says the
// file produced a schema and no error. It does not say which schema, so a change
// that makes a fixture resolve to a different but still plausible model — INT(8)
// moving off TypeInt8, an alias repointed — leaves every count here green. Two
// beads have now independently expected otherwise, so this is written down: the
// corpus is a coverage instrument, not a model-identity instrument, and that is
// on purpose rather than unfinished.
//
// The alternative was a `model:` field, or golden model snapshots per file.
// Golden snapshots are ruled out on evidence, not cost — gqlc-exl's standing
// argument is that round-tripping launders current behaviour into "expected", and
// -update silently rebases thereafter, which is a worse instrument than none. A
// `model:` field is opt-in, so it is only as good as the rows that opt in, and the
// row that matters is the one whose author did not think identity was at stake.
//
// So model identity is pinned where the model lives, by hand-written tables next
// to the code that produces it, and the discipline that used to rely on the author
// remembering is mechanical: TestTypeSpellingsEveryRowPinned fails if a
// typeSpellings row is added or repointed with no end-to-end pin behind it.
// semanticCase covers the other half — a fixture that resolves to a model known to
// be wrong — and TestSemanticCaseCollisions asserts those. Neither reads its
// expectations off the map under test, which is what keeps them evidence.
const (
	// 123 → 136 under gqlc-h9n.1: thirteen files, of which six are the targets
	// references now reach rather than spellings of their own (ADR 0034 §5.3).
	//
	// 136 → 137 under gqlc-h9n.33: constructed_record_field_name_repeated.gql,
	// which could not have been written before. A record was declined at its
	// outermost context and its fields never read, so a duplicate among them was
	// unreachable; the encoding that made fields resolve is what made the
	// duplicate a question with an answer.
	// 137 → 138 under gqlc-eg4b: 18.9-value-type/scalar_uuid.gql, the first
	// corpus file whose construct is not ISO's. The UUID keyword is gqlc's own
	// addition to GQL.g4, so no earlier corpus author could have written this
	// file — the grammar would not have parsed it.
	// 138 → 139 under gqlc-do1: 18.9-value-type/scalar_vector.gql, the
	// second, for the same reason — VECTOR is gqlc's addition too.
	wantCorpusEntries = 139
	// 68 → 67 under gqlc-4np: 18.2-node-type/property_name_repeated.gql was
	// demoted from resolves to unsupported, ADR 0030 having decided that a
	// repeated property name is rejected rather than silently resolved to one
	// of the two declarations. The file stayed; only its declared outcome moved.
	//
	// 67 → 78 under gqlc-h9n.1, the largest move this pin has recorded: five
	// COPY OF entries flip from unsupported to resolves now that a reference
	// names a file, and six of the new files resolve on their own.
	//
	// 78 → 86 under gqlc-h9n.33: the six record spellings and the two closed
	// dynamic unions in 18.9, which the parameterised PropertyType encoding
	// (ADR 0039) gives somewhere to resolve to. Measured, not derived — the
	// three files spelling RECORD incidentally, to pin that a collector forwards
	// a decline, moved to PATH and stayed unsupported rather than flipping, so
	// counting the retired sentinel's entries would have given 89.
	//
	// 86 → 87 under gqlc-eg4b: scalar_uuid.gql resolves, TypeUUID being a
	// parameterless width the flat enum already had room for.
	//
	// 87 → 88 under gqlc-do1: scalar_vector.gql resolves, to a VectorOf
	// encoding (ADR 0051).
	wantCorpusResolving = 88
	// 18 → 17 under gqlc-4np, the legitimate once-per-case drop this pin exists
	// to make an author account for: the property_name_repeated case is closed
	// by ErrDuplicatePropertyName, so it is an unsupported entry now rather than
	// a model known to be wrong.
	//
	// 17 → 15 under gqlc-h9n.31: INT(10) and UINT(10) round up to TypeInt16 and
	// TypeUint16 (ADR 0050), so they no longer collide with bare INT and UINT and
	// TestSemanticCaseCollisions went red on both rows, which were deleted with
	// this number. The scalar_float.gql case stays: FLOAT(p) is not folded
	// (ADR 0049).
	wantSemanticCases = 15
)

// isValidFeature reports whether v is an accepted value of corpusEntry.feature:
// one of the two special-case tokens, or an Annex D optional-feature code from
// the vendored ISO list. A closed check rather than a documented one, because
// "do not cite an Annex D id" was a rule with no mechanism, and it was violated
// three times in nine entries before anyone noticed. Now an id that is not in
// annexd.Codes is rejected mechanically, so a fabricated one (e.g. GG99, which
// is not in the vendored snapshot) cannot land whatever the author intended.
func isValidFeature(v string) bool {
	return v == "mandatory" || v == "unsourced" || v == "extension" || annexd.Has(v)
}

const corpusDir = fixtureDir + "/corpus"

// outcome is what the Loader does with a corpus file, read with the file's own
// directory as the catalogue root (loadFixture). It has exactly two values, and
// the zero value is neither, so an entry that omits it fails the manifest check
// rather than defaulting into the weaker assertion.
//
// It was what Parse does until the file catalogue landed (ADR 0034). Parse can
// only ever decline a reference, having no catalogue to resolve one against, so
// under Parse every COPY OF file in the corpus was unsupported and the outcome
// said nothing about whether resolution works.
type outcome int

const (
	// resolves: Load returns a model and a nil error.
	resolves outcome = iota + 1
	// unsupported: Load returns the entry's sentinel.
	unsupported
)

// corpusEntry classifies one corpus file. Nothing here declares what the file
// covers: a declared list drifts from the grammar exactly the way the ANTLR
// listener did.
type corpusEntry struct {
	// file is the path under corpusDir, e.g. "18.2-node-type/pattern_bare.gql".
	file    string
	outcome outcome
	// sentinel is required iff outcome is unsupported, and must be one of
	// allSentinels so the corpus cannot pin to an ad-hoc error.
	sentinel error
	// feature classifies the construct's Annex D status. Three accepted shapes:
	//
	//   - "mandatory": declining this is non-conformant. On a resolves entry it
	//     is free; on an unsupported entry it declares a known conformance gap,
	//     and bead is what closes it.
	//   - an Annex D optional-feature code (e.g. "GG02", "GH02"): the construct
	//     is an ISO GQL optional feature, so declining it is conformant. The
	//     accepted set is annexd.Codes, sourced from ISO's normative XML
	//     digital-artefact — see internal/schema/gql/annexd/SOURCE.md.
	//   - "unsourced": we do not know. This is honest ONLY for a construct
	//     declined permanently, where the claim being made is "declining this
	//     is still conformant" — the one thing no snapshot of the standard can
	//     support without knowing the construct.
	//   - "extension": the construct is not in ISO GQL at all, so it has no
	//     Annex D status to cite and neither of the two above is true of it —
	//     "mandatory" would claim ISO requires it and "unsourced" would claim
	//     we looked and could not tell. gqlc's own UUID width is the first
	//     (bd gqlc-eg4b); ISO/IEC 39075 names no UUID value type, and the
	//     parser marks it as gqlc's own extension (ADR 0052 decision 3).
	//     Only honest for a construct the parser accepts because gqlc put it
	//     there: a construct ISO does have, that we merely failed to source,
	//     is "unsourced".
	//
	// isValidFeature is the mechanism. An id not in annexd.Codes (e.g. a
	// plausible but fabricated "GG99") is rejected, which closes the class where
	// the fabricator invents a code that does not exist at all. It does NOT
	// close the class where a real ISO code is applied to the wrong construct —
	// the earlier fabrications caught both: GG02 was cited on LIKE and GE03 on
	// undirected patterns; the codes are real but they name different
	// constructs, and only per-file research against the standard catches that.
	// So citing a real code on the right construct is on the author, not on
	// this guard.
	feature string
	// bead is the issue that will make an unsupported entry resolve. A construct
	// declined permanently names gqlc-0ri, the epic's ADR bead, rather than a
	// magic string: that bead cannot close without accounting for every entry
	// pointing at it, which is what stops a decline from becoming the
	// undocumented rejection this epic exists to close. A resolving entry names a
	// bead only when it resolves to a model that is known to be wrong, and names
	// gqlc-0ri on the same terms when that loss is a permanent decision
	// (scalar_float.gql, ADR 0049).
	bead string
	// reason is one line on why an unsupported entry is not supported, or on what
	// a resolving entry gets wrong.
	reason string
}

// semanticCase is a corpus file that parses, resolves, and is still wrong. No
// grammar gate can catch one, and whether a gate demands the file is beside the
// point: the undirected-arc case is undemandable, being a wrong combination of
// alternatives each fine on its own, while the DECIMAL case is demanded loudly,
// since precision and scale are reachable through no other construct. Coverage
// proves which alternatives were taken, never that the model they resolved to is
// right, so both are equally invisible to it.
//
// What makes them invisible is that the model has no field for what was discarded,
// so the wrong result is byte-identical to the right one. EdgeType has no
// undirectedness field, so an UNDIRECTED arc resolves as DIRECTED; PropertyType has
// no length field, so DECIMAL(10,2) resolves as bare DECIMAL.
//
// These are hand-maintained — there is no mechanical source for them, which is
// exactly why they are few and each cites the bead that gives the model somewhere
// to record the difference. Each is declared in the area that owns its file rather
// than in one shared list here: TestCorpusManifest requires the two to agree in
// both directions, so a row landing before its .gql file turns the manifest red in
// every author's worktree at once, and a shared list would make every semantic case
// an edit to a file its author does not own.
//
// spelling is what keeps a case honest. file, bead and why are three strings that
// describe a construct without being tied to one, so deleting the construct the case
// exists to record — rewriting CHAR(4) to STRING and leaving the header comment
// claiming otherwise — leaves the whole package green. Coverage cannot object, since
// being invisible to coverage is what makes it a semantic case. Requiring the source
// to contain the spelling is the only thing here that reads the file's content.
//
// siblings is what makes the spelling's job checkable rather than merely present.
// The spelling pin only asks that the construct still appear, so `spelling: "A"` on
// the CHAR(4) case passes while discriminating nothing; and a case could be added
// whose collision was never real. siblings names the other spellings this one must
// currently resolve identically to, and TestSemanticCaseCollisions asserts it. That
// inverts the signal: today a semantic case is a promise that something is broken,
// checked by nobody; asserted, it goes red the day the bead lands and the model
// gains the field, which is when the case should be deleted.
//
// It is a slice, not a scalar, because these are equivalence classes rather than
// pairs. The pre-DURATION rows all pair X(n) against a bare X, which reads as "the
// un-annotated spelling" and would fit a scalar; DURATION does not, since bare
// DURATION is a syntax error (TestPropertyBareDurationRejectedAtParse) and the
// collision is between two qualified spellings. DURATION(DAY TO HOUR) will be a
// third member of that class, and adding it must not mean revisiting the field's
// shape.
//
// The rule for populating it: every spelling the why claims this one collides with
// gets a row here, or the why says why it cannot. The why is the claim, siblings is
// the machine-checkable form of it, and the two drifting apart is the failure mode
// both exist to prevent. The escape is not hypothetical — the DECIMAL row's bare
// sibling is unreachable by substitution because ISO puts notNull inside the
// parenthesised group.
type semanticCase struct {
	file     string
	bead     string
	why      string
	spelling string
	siblings []string
}

// corpusArea is one author's share of the corpus: the path prefixes they own and the
// entries they have declared. prefixes is what makes the areas file-disjoint, and it
// is the only place a clause directory is named, so a typo in an entry's path fails
// instead of quietly creating a directory.
//
// Prefixes rather than whole directories because an oversized clause has to be split
// between two authors, and a prefix set can be checked for disjointness where a
// convention on filenames cannot. Three files nest a level deeper than their area
// prefix — the referenced files a COPY OF chain climbs to and from — and HasPrefix
// is what puts them in an area at all, where path.Dir equality would leave them
// unowned.
//
// Until ADR 0052's cutover a prefix also claimed its ISO clause's GQL.g4 names for
// the carriage gates, so six prefixes were held that backed no file. Those gates
// went with the grammar, and the prefixes with them; TestEveryAreaPrefixIsBacked
// keeps the remaining ones honest.
type corpusArea struct {
	prefixes []string
	entries  []corpusEntry
	semantic []semanticCase
}

// corpusAreas partitions the corpus so that authors never edit the same Go file.
// The split follows ISO's clauses, grouped into roughly equal shares. D1 and D2 split 18.9-value-type/ between them,
// because the value type grammar is half the obligation on its own.
var corpusAreas = map[string]corpusArea{
	"A": {
		prefixes: []string{"12.6-graph-type-statement/", "17-references/", "18.1-nested-graph-type/"},
		entries:  corpusAreaA,
		semantic: semanticAreaA,
	},
	"B": {
		prefixes: []string{"18.2-node-type/", "18.4-label-set/"},
		entries:  corpusAreaB,
		semantic: semanticAreaB,
	},
	"C": {
		prefixes: []string{"18.3-edge-type/"},
		entries:  corpusAreaC,
		semantic: semanticAreaC,
	},
	"D1": {
		prefixes: []string{"18.9-value-type/scalar_"},
		entries:  corpusAreaD1,
		semantic: semanticAreaD1,
	},
	"D2": {
		prefixes: []string{"18.8-binding-table-type/", "18.9-value-type/constructed_"},
		entries:  corpusAreaD2,
		semantic: semanticAreaD2,
	},
}

// requireOwnedByArea fails unless file matches one of the area's prefixes. Entries
// and semantic cases share it because an area's claim on a file is one claim, and a
// semantic case naming a file outside the area is the case nothing else catches: the
// manifest checks it against the entry that names the same bead, which the owning
// author wrote in their own area.
func requireOwnedByArea(t *testing.T, name string, area corpusArea, kind, file string) {
	t.Helper()

	require.True(t, slices.ContainsFunc(area.prefixes, func(prefix string) bool {
		return strings.HasPrefix(file, prefix)
	}), "%s %s declared in area %s must match one of that area's prefixes %v", kind, file, name, area.prefixes)
}

// corpusManifest flattens corpusAreas into one file-ordered list.
func corpusManifest(t *testing.T) []corpusEntry {
	t.Helper()

	var entries []corpusEntry
	for name, area := range corpusAreas {
		for _, entry := range area.entries {
			requireOwnedByArea(t, name, area, "entry", entry.file)
			entries = append(entries, entry)
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].file < entries[j].file })
	return entries
}

// semanticCases flattens the areas' semantic cases the same way, so that the
// manifest sees one list regardless of how many areas contributed to it.
func semanticCases(t *testing.T) []semanticCase {
	t.Helper()

	var cases []semanticCase
	for name, area := range corpusAreas {
		// An area whose `semantic:` is missing gets the zero value, and its cases are
		// dropped with nothing to notice: unlike `entries:`, whose absence the
		// file-against-entry match catches because the .gql files are still on disk,
		// a semantic case is anchored only by the bead on its entry, so an area
		// carrying no bead leaves nothing on the other side to differ from. Requiring
		// non-nil costs the nil spelling of an empty list, which is why all five say
		// []semanticCase{}.
		require.NotNil(t, area.semantic, "area %s has no `semantic:` entry in corpusAreas, so its semantic cases are silently dropped", name)
		for _, sc := range area.semantic {
			requireOwnedByArea(t, name, area, "semantic case", sc.file)
			cases = append(cases, sc)
		}
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].file < cases[j].file })
	return cases
}

// corpusFiles lists every .gql file under corpusDir, relative to it.
func corpusFiles(t *testing.T) []string {
	t.Helper()

	var files []string
	err := filepath.WalkDir(corpusDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(p) != ".gql" {
			return nil
		}
		rel, err := filepath.Rel(corpusDir, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	require.NoError(t, err)
	return files
}

// TestCorpusManifest checks the manifest against the files on disk in both
// directions, and checks each entry states everything its outcome requires.
// Without the file -> manifest half, dropping in an unclassified file would
// silently widen the corpus without asserting anything about it.
// TestCorpusAreasAreDisjoint pins that no area can own a file another area owns. The
// per-entry check in corpusManifest only says an entry matches its own area, which
// would still hold if two areas' prefixes overlapped: both authors would pass locally
// and the collision would surface only when the areas are merged, where the only
// recovery is discarding one author's work. Overlap is a prefix relation between the
// prefixes themselves, so it is checkable without reference to any file.
func TestCorpusAreasAreDisjoint(t *testing.T) {
	type owned struct{ area, prefix string }

	var all []owned
	for name, area := range corpusAreas {
		require.NotEmpty(t, area.prefixes, "area %s owns nothing", name)
		for _, prefix := range area.prefixes {
			require.NotEmpty(t, prefix, "area %s: an empty prefix owns the whole corpus", name)
			all = append(all, owned{area: name, prefix: prefix})
		}
	}

	for i, a := range all {
		for _, b := range all[i+1:] {
			if a.area == b.area {
				continue
			}
			require.False(t, strings.HasPrefix(a.prefix, b.prefix) || strings.HasPrefix(b.prefix, a.prefix),
				"areas %s and %s both own files under %q / %q", a.area, b.area, a.prefix, b.prefix)
		}
	}
}

// TestEveryAreaPrefixIsBacked pins that every prefix owns at least one corpus file.
// A prefix that matches none is invisible to every file-side check, because those
// all start from a file and ask which area owns it, so it would read as an
// unfinished directory to whoever finds it next.
func TestEveryAreaPrefixIsBacked(t *testing.T) {
	files := corpusFiles(t)
	for name, area := range corpusAreas {
		for _, prefix := range area.prefixes {
			require.True(t, slices.ContainsFunc(files, func(f string) bool { return strings.HasPrefix(f, prefix) }),
				"area %s's prefix %q matches no corpus file: add one, or drop the prefix", name, prefix)
		}
	}
}

// uncommented blanks GQL comments, preserving every other byte and the offsets of
// what is left, so a spelling stays matchable exactly as written — including the
// space in STRING(2, 5).
//
// It knows all three comment forms ISO gives, `--`, `//` and `/* */`, because the
// other two are one keystroke away from the one the corpus happens to use, and a
// scan that knew only one would silently stop discriminating the day someone
// wrote another. A quoted run (a string, or a delimited name) is skipped whole,
// so a comment opener inside one is content. A quote is closed by its own
// character; a doubled one closes and reopens, which leaves the scan in the
// same state, and a backslash escapes the character after it.
func uncommented(src string) string {
	out := []byte(src)
	blank := func(from, to int) {
		for k := from; k < to; k++ {
			if out[k] != '\n' {
				out[k] = ' '
			}
		}
	}
	for i := 0; i < len(src); {
		switch {
		case src[i] == '\'' || src[i] == '"' || src[i] == '`':
			q := src[i]
			i++
			for i < len(src) && src[i] != q {
				if src[i] == '\\' {
					i++
				}
				i++
			}
			i++
		case strings.HasPrefix(src[i:], "--") || strings.HasPrefix(src[i:], "//"):
			end := strings.IndexByte(src[i:], '\n')
			if end < 0 {
				end = len(src) - i
			}
			blank(i, i+end)
			i += end
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				end = len(src) - i - 2
			} else {
				end += 2
			}
			blank(i, i+2+end)
			i += 2 + end
		default:
			i++
		}
	}
	return string(out)
}

// TestUncommented pins the three comment forms and the quoted runs that hide
// one.
func TestUncommented(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"A -- c\nB", "A     \nB"},
		{"A // c\nB", "A     \nB"},
		{"A /* c\n */ B", "A     \n    B"},
		{"A /* open", "A        "},
		{`'--' "//" ` + "`/*`", `'--' "//" ` + "`/*`"},
		{`'it\'s' -- c`, `'it\'s'     `},
	} {
		require.Equal(t, tc.want, uncommented(tc.src), "%q", tc.src)
	}
}

func TestCorpusManifest(t *testing.T) {
	entries := corpusManifest(t)

	cases := semanticCases(t)
	semanticBeads := make(map[string]string, len(cases))
	semanticFiles := make([]string, 0, len(cases))
	for _, sc := range cases {
		require.NotEmpty(t, sc.bead, "%s: a semantic case needs the bead that will fix it", sc.file)
		require.NotEmpty(t, sc.why, "%s: a semantic case needs the reason no gate can catch it", sc.file)
		require.NotEmpty(t, sc.spelling, "%s: a semantic case needs the spelling it exists to record", sc.file)
		require.NotContains(t, semanticBeads, sc.file, "duplicate semantic case")

		// Non-empty rather than optional: an empty slice is the escape hatch that
		// puts a case back to prose nothing checks, which is what this field exists
		// to close. Every case today is an X-resolves-equal-to-Y; the one that was
		// not — kind_undirected_arc_directed, accepted where it should be rejected —
		// stopped being a semantic case when gqlc-h9n.3 gave it ErrEdgeKindArcMismatch,
		// so it is now an unsupported entry. Should a sibling-less case ever be
		// wanted again, it needs a second mode here and a reason for it, not a nil.
		require.NotEmpty(t, sc.siblings, "%s: a semantic case needs the spellings its model cannot be told apart from", sc.file)
		for _, sibling := range sc.siblings {
			require.NotEqual(t, sc.spelling, sibling, "%s: a spelling does not collide with itself", sc.file)
		}

		// The only check here that reads the file's GQL. Everything else about a
		// semantic case is prose, so without this the construct can be edited out
		// from under a row that still claims it and nothing goes red. Comments are
		// stripped first because a header quoting the construct would otherwise
		// satisfy the pin on behalf of GQL that no longer contains it — and 7 of the
		// 86 corpus files already quote a spelling verbatim in their header, so that
		// is a convention away, not a contrivance.
		src, err := os.ReadFile(filepath.Join(corpusDir, sc.file))
		require.NoError(t, err, "%s: semantic case names a file that does not exist", sc.file)
		require.Contains(t, uncommented(string(src)), sc.spelling,
			"%s: a semantic case is about a construct the model gets wrong, so the file must still spell %q", sc.file, sc.spelling)

		semanticBeads[sc.file] = sc.bead
		semanticFiles = append(semanticFiles, sc.file)
	}

	files := make([]string, 0, len(entries))
	var wrongModel []string
	resolving := 0
	for _, entry := range entries {
		require.NotContains(t, files, entry.file, "duplicate manifest entry")
		files = append(files, entry.file)

		require.True(t, isValidFeature(entry.feature),
			`%s: feature %q is not accepted; must be "mandatory", "unsourced", or an Annex D optional-feature code from annexd.Codes (see internal/schema/gql/annexd/SOURCE.md)`, entry.file, entry.feature)

		switch entry.outcome {
		case resolves:
			resolving++
			require.NoError(t, entry.sentinel, "%s: a resolving entry has no sentinel", entry.file)
			// An entry that resolves and still names a bead resolves to something
			// wrong, and semanticCases is the only place that is recorded, so the two
			// must agree in both directions.
			if entry.bead != "" {
				require.NotEmpty(t, entry.reason, "%s: say what the resolved model gets wrong", entry.file)
				require.Equal(t, entry.bead, semanticBeads[entry.file],
					"%s: resolves to a wrong model under bead %s, so semanticCases must carry the same bead", entry.file, entry.bead)
				wrongModel = append(wrongModel, entry.file)
			}
		case unsupported:
			require.Error(t, entry.sentinel, "%s: an unsupported entry must name the sentinel Load returns", entry.file)
			require.True(t, isSentinel(entry.sentinel), "%s: sentinel is not one of the parser's sentinels", entry.file)
			require.NotEmpty(t, entry.bead, "%s: an unsupported entry needs the bead that will fix it, or gqlc-0ri if it is declined permanently", entry.file)
			require.NotEmpty(t, entry.reason, "%s: an unsupported entry needs a reason", entry.file)
		default:
			t.Fatalf("%s: outcome is %d, must be resolves or unsupported", entry.file, entry.outcome)
		}
	}

	require.ElementsMatch(t, corpusFiles(t), files,
		"every corpus file needs a manifest entry, and every manifest entry needs a file")
	require.ElementsMatch(t, semanticFiles, wrongModel,
		"a semantic case is a file that resolves to a wrong model, so it must be a resolving entry naming that bead, and nothing else may be")

	t.Logf("corpus: %d entries, %d resolving", len(entries), resolving)
}

// TestCorpusSize is separate from TestCorpusManifest because the two have different
// lifetimes. The manifest checks are invariants — every file has an entry, every
// unsupported entry names a real sentinel — and hold no matter how the corpus grows.
// These three are pins to repin, stale by design the moment anyone adds a file, so an
// author who adds one must not be told that the manifest is broken. They are not
// regression pins: each reads the manifest, so each moves only when someone edits it.
func TestCorpusSize(t *testing.T) {
	entries := corpusManifest(t)

	resolving := 0
	for _, entry := range entries {
		if entry.outcome == resolves {
			resolving++
		}
	}

	require.Len(t, entries, wantCorpusEntries,
		"corpus size changed; repin wantCorpusEntries (a drop is the one deletion the manifest bijection cannot see, so name the file that went and why)")
	require.Equal(t, wantCorpusResolving, resolving,
		"declared resolving count changed; repin wantCorpusResolving (a drop is an entry demoted in the manifest — TestCorpusOutcomes is what catches the resolver losing a construct)")
	require.Len(t, semanticCases(t), wantSemanticCases,
		"semantic case count changed; repin wantSemanticCases (a drop means a blind spot closed, so say which bead closed it)")
}

// TestSemanticCaseCollisions asserts the thing a semantic case is about, rather than
// the spelling it is written in. A case says the model has no field for what the
// parse discarded, and the observable form of that is a collision: the file and each
// of its siblings differ in source and not in model. TestCorpusManifest already pins
// that the file still spells the construct; this pins that spelling it still makes no
// difference.
//
// The sibling source is the case's own file with the spelling substituted, so the two
// differ in exactly the construct under test and in nothing else — no second corpus
// file to keep in step, and no bare-STRING carrier to invent for the four byte-string
// rows that have none. Substituting into the comment-blanked copy rather than the raw
// bytes keeps a header quoting the spelling from being rewritten into GQL's place;
// blanked comments are spaces, so the base still resolves to what the file does.
//
// Whole-schema equality rather than reaching for the one Property: the claim is that
// the discarded qualifier is unrecoverable downstream, and downstream sees the model,
// not the field someone thought to compare. It is also what makes the failure useful
// when it comes — the diff names the field the model gained.
func TestSemanticCaseCollisions(t *testing.T) {
	for _, sc := range semanticCases(t) {
		t.Run(sc.file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(corpusDir, sc.file))
			require.NoError(t, err)
			src := uncommented(string(raw))

			want, err := gql.New().Parse(strings.NewReader(src))
			require.NoError(t, err, "a semantic case is a file that resolves")

			for _, sibling := range sc.siblings {
				t.Run(sibling, func(t *testing.T) {
					variant := strings.ReplaceAll(src, sc.spelling, sibling)
					require.NotEqual(t, src, variant,
						"the spelling is not in the file's GQL, so this compares the file with itself")

					got, err := gql.New().Parse(strings.NewReader(variant))
					require.NoError(t, err, "the sibling spelling must resolve for there to be a collision")
					require.Equal(t, want, got,
						"%s still resolves differently from %s, so the model can tell them apart and %s has closed this blind spot",
						sc.spelling, sibling, sc.bead)
				})
			}
		})
	}
}

// typeArgument matches a parenthesised argument on an uppercase type keyword —
// STRING(0xFF), DEC(8), DURATION(DAY TO SECOND). It deliberately does not try to know
// which keywords are types: a stray match is harmless, because the verdict below comes
// from resolving the file rather than from this pattern. Nested parens are excluded so
// that a match ends at the first close, which keeps element type patterns like
// `(:X)-[:R]->(:Y)` from being read as one enormous argument.
var typeArgument = regexp.MustCompile(`\b([A-Z][A-Z_]*)\(([^()]*)\)`)

// TestNoUndeclaredLossiness closes the direction of the manifest that was open
// (gqlc-eh4): an entry that resolves and names a bead must carry a semanticCases row,
// and nothing else may, but an entry that resolved *lossily* and named no bead faced
// no assertion at all. "I did not think about it" and "I checked, it is lossless" were
// the same manifest, so silence was a valid answer where it should not have been. PR
// #439 shipped five entries through that gap in a single commit; this test, written
// after, found four more that were already in the corpus and had never been noticed.
//
// The check is a search, not a proof. For each parenthesised argument in the file it
// resolves the variant that spells the argument differently. An identical model proves
// the argument said nothing the model records, which is exactly lossiness and exactly
// what semanticCases exists to record. An argument with no rewrite, or one whose rewrite
// does not parse, yields no verdict, so this can never certify a file lossless. It can
// only refuse to let a demonstrated discard go unrecorded, which is the half that was
// missing.
//
// It rewrites rather than removes (gqlc-w2o). Removal was the first shape and it left a
// hole, because a bare spelling is not always grammatical and an ungrammatical variant
// is silence rather than a verdict: `DECIMAL NOT NULL` is not GQL, notNull? sitting
// inside the parenthesised group decimalExactNumericType spells (GQL.g4:1832), so a file
// of that shape could discard its precision indefinitely and never be asked about it.
// A rewrite leaves the argument's syntactic slot alone, so it is grammatical wherever
// the original was. The technique is not new, only mechanical now —
// scalar_decimal_precision_scale.gql's semanticCases row already carries DECIMAL(8) as
// its sibling, hand-picked for exactly this reason.
//
// Removal is gone rather than kept alongside: no type in GQL's vocabulary rejects a
// rewritten argument while accepting a bare one, so it could not reach a case a rewrite
// misses, and a branch that cannot fire is the theatre this manifest is meant to avoid.
//
// What is left is a non-numeric qualifier, whose rewrite nobody can derive — DURATION's
// field list is the one instance, and both its files are registered already.
//
// Entries already declaring a bead are skipped, TestSemanticCaseCollisions being the
// assertion they face instead. Nothing here reads bead or reason on the entries it does
// check: the verdict is a model comparison, so a wrong declaration cannot buy silence.
func TestNoUndeclaredLossiness(t *testing.T) {
	// Witnesses, because once the corpus is clean every file this test examines has
	// nothing to report, and a search that reports nothing looks identical to a search
	// that looks for nothing. Between them they fail if the search stops finding, if it
	// starts reporting whatever it sees, and if the rewrite it reports from stops being
	// a rewrite.
	t.Run("a discarded argument is reported", func(t *testing.T) {
		const src = "CREATE PROPERTY GRAPH TYPE t AS { (:Doc { s :: STRING(5) }) }"
		require.Equal(t, []string{"STRING(5)"}, discardedArguments(t, src),
			"STRING(5) still collides with STRING(1); if it has stopped, gqlc-5md landed and this witness needs a spelling that is still discarded")
	})

	t.Run("a discard only a rewrite can reach is reported", func(t *testing.T) {
		// The case removal could not reach: DECIMAL NOT NULL is a syntax error, so the
		// bare variant never got as far as a comparison. DECIMAL(1,1) NOT NULL is GQL,
		// and it resolves to the same model.
		const src = "CREATE PROPERTY GRAPH TYPE t AS { (:Doc { d :: DECIMAL(10,2) NOT NULL }) }"
		require.Equal(t, []string{"DECIMAL(10,2)"}, discardedArguments(t, src))
	})

	t.Run("an argument with no derivable rewrite yields no verdict", func(t *testing.T) {
		// No rewrite of DAY TO SECOND is derivable, so there is no second model to
		// compare against and no evidence either way. Reporting it would be reporting
		// a spelling never resolved.
		const src = "CREATE PROPERTY GRAPH TYPE t AS { (:Doc { d :: DURATION(DAY TO SECOND) }) }"
		require.Empty(t, discardedArguments(t, src))
	})

	// perturb is witnessed directly because the corpus cannot witness it. No type
	// argument reaches the model at all, so there is no source whose rewrite resolves
	// to a *different* model — a perturb that returned its input unchanged would report
	// every argument it saw and no end-to-end case would notice.
	t.Run("a perturbation differs from what it perturbs", func(t *testing.T) {
		for argument, want := range map[string]string{
			"10,2":  "1,1", // one digit throughout, so scale cannot come to exceed precision
			"1, 1":  "2, 2",
			"0xFF":  "0x1",
			"0b101": "0b1",
			"0o17":  "0o1",
			"0x1":   "0x2",
		} {
			got, ok := perturb(argument)
			require.True(t, ok, argument)
			require.Equal(t, want, got)
		}
	})

	// rewriteArguments is witnessed directly for the reason perturb is, and it is the
	// same reason: no verdict today distinguishes it from a plain string replacement.
	// No type argument reaches the model, so both halves of a collision are discarded
	// and the answer comes out right either way. The verdict starts depending on this
	// when one of them stops being discarded (gqlc-5md), which is also the first point
	// at which the gate has anything to distinguish.
	t.Run("a rewrite leaves a longer keyword ending in the same spelling alone", func(t *testing.T) {
		const src = "CREATE PROPERTY GRAPH TYPE t AS { (:Doc { a :: VARCHAR(10), b :: CHAR(10) }) }"
		require.Equal(t, "CREATE PROPERTY GRAPH TYPE t AS { (:Doc { a :: VARCHAR(10), b :: CHAR(1) }) }",
			rewriteArguments(src, "CHAR(10)", "CHAR(1)"),
			"CHAR(10) occurs inside VARCHAR(10), and only the one typeArgument reported is the argument under test")
	})

	t.Run("a rewrite reaches every occurrence of the spelling itself", func(t *testing.T) {
		const src = "CREATE PROPERTY GRAPH TYPE t AS { (:Doc { a :: CHAR(10), b :: CHAR(10) }) }"
		require.Equal(t, "CREATE PROPERTY GRAPH TYPE t AS { (:Doc { a :: CHAR(1), b :: CHAR(1) }) }",
			rewriteArguments(src, "CHAR(10)", "CHAR(1)"),
			"a copy the substitution did not reach would keep the models apart on its own")
	})

	t.Run("a partly non-numeric argument is declined", func(t *testing.T) {
		for _, argument := range []string{"DAY TO SECOND", "5 OCTETS", ""} {
			_, ok := perturb(argument)
			require.False(t, ok, "%q: rewriting the literals in an argument demonstrates "+
				"nothing about the rest of it, and the verdict is about the whole argument", argument)
		}
	})

	for _, entry := range corpusManifest(t) {
		if entry.outcome != resolves || entry.bead != "" {
			continue
		}

		t.Run(entry.file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(corpusDir, entry.file))
			require.NoError(t, err)

			// A file whose source is a reference declares no element types of its
			// own, so it holds no type argument for a model to discard and there is
			// nothing here to sweep. The arguments live in the file at the end of the
			// chain, which the corpus carries as an entry in its own right and sweeps
			// there. Read off the syntax tree rather than declared, so an entry cannot
			// opt itself out.
			if !declaredElements(t, string(raw)).declaresElements {
				return
			}

			require.Empty(t, discardedArguments(t, uncommented(string(raw))),
				"the model is the same with these arguments spelled differently, so it discards what they say. Give the entry the bead that will carry them and a reason, and add a semanticCases row for each")
		})
	}
}

// discardedArguments returns the parenthesised arguments in src that say nothing the
// resolved model records: rewriting the argument to a different one leaves the model
// identical. Every occurrence of a spelling is rewritten at once, so that a source
// spelling the same argument twice cannot keep the models apart on the copy the
// substitution did not reach. An argument with no derivable rewrite, or one whose
// rewrite does not parse, is skipped rather than reported: there is no model to compare,
// so there is no evidence either way.
func discardedArguments(t *testing.T, src string) []string {
	t.Helper()

	want, err := gql.New().Parse(strings.NewReader(src))
	require.NoError(t, err, "only a source that resolves has a model to compare against")

	var discarded []string
	seen := make(map[string]bool)
	for _, match := range typeArgument.FindAllStringSubmatchIndex(src, -1) {
		spelling, keyword, argument := src[match[0]:match[1]], src[match[2]:match[3]], src[match[4]:match[5]]
		if seen[spelling] {
			continue
		}
		seen[spelling] = true

		// Declining here rather than resolving KEYWORD(): that spelling is not GQL
		// either, so the outcome would be the same today, but by accident of the
		// grammar rather than because there was nothing to compare.
		rewritten, ok := perturb(argument)
		if !ok {
			continue
		}

		variant := rewriteArguments(src, spelling, keyword+"("+rewritten+")")
		if got, err := gql.New().Parse(strings.NewReader(variant)); err == nil && reflect.DeepEqual(want, got) {
			discarded = append(discarded, spelling)
		}
	}
	return discarded
}

// rewriteArguments replaces spelling at every offset the typeArgument scan reported
// it, and nowhere else.
//
// Every reported occurrence rather than the one under test, for the reason above: a
// source spelling the same argument twice would otherwise keep the models apart on
// the copy the substitution did not reach. Nowhere else, because a plain string
// replacement also rewrites the tail of a longer keyword ending in this one. GQL
// spells CHAR and VARCHAR, and BINARY and VARBINARY, and typeArgument's leading \b
// makes VARCHAR(10) one match rather than two — so in a file holding both, CHAR(10)
// occurs inside VARCHAR(10) and the verdict returned under the shorter name would be
// a verdict about both. The direction that bites is silence: if the neighbour records
// its argument and the one under test discards it, the variant's model differs and
// the discard goes unreported, which is the gap gqlc-eh4 opened this test to close.
func rewriteArguments(src, spelling, replacement string) string {
	var out strings.Builder
	end := 0
	for _, at := range typeArgument.FindAllStringIndex(src, -1) {
		if src[at[0]:at[1]] != spelling {
			continue
		}
		out.WriteString(src[end:at[0]])
		out.WriteString(replacement)
		end = at[1]
	}
	out.WriteString(src[end:])
	return out.String()
}

// numericLiteral matches a literal in every radix GQL spells one: 255, 0xFF, 0b101, 0o17.
var numericLiteral = regexp.MustCompile(`0[xXbBoO][0-9A-Fa-f]+|[0-9]+`)

// perturb rewrites a type argument into a different argument occupying the same
// syntactic slot, so that the variant is grammatical wherever the original was. Every
// literal becomes the same digit — DECIMAL(10,2) becomes DECIMAL(1,1), not
// DECIMAL(1,2) — because a per-literal rewrite could invert an ordering the type
// constrains, and DECIMAL(1,2) is rejected for a scale exceeding its precision. The
// second digit is for arguments already spelling the first, which would otherwise be
// rewritten to themselves and collide with the original for that reason alone.
//
// An argument that is not made only of literals and the separators between them is
// declined. Perturbing the literals in DURATION(DAY TO SECOND) would demonstrate
// something about those literals, and the verdict is about the whole argument.
func perturb(argument string) (string, bool) {
	if strings.Trim(numericLiteral.ReplaceAllString(argument, ""), ", \t\r\n") != "" {
		return "", false
	}

	for _, digit := range []string{"1", "2"} {
		rewritten := numericLiteral.ReplaceAllStringFunc(argument, func(literal string) string {
			return radixPrefix(literal) + digit
		})
		if rewritten != argument {
			return rewritten, true
		}
	}
	return "", false
}

func radixPrefix(literal string) string {
	if len(literal) > 2 && literal[0] == '0' && strings.ContainsRune("xXbBoO", rune(literal[1])) {
		return literal[:2]
	}
	return ""
}

// TestCorpusOutcomes asserts each entry's outcome, and for resolving entries that the
// element types the source declared all reached the model. It is a count, not a model
// comparison: what a property type discards is TestNoUndeclaredLossiness' subject.
//
// Each file is loaded with its OWN directory as the catalogue root, which is what
// gives the reference fixtures their outcomes: `/gt` in 17-references/ means
// 17-references/gt.gql, and `../s/base` in 17-references/sub/climber.gql escapes
// when that file is the entry and resolves when copy_of_chain_climb.gql reaches it
// as a hop. Anchoring every entry at corpusDir instead would collapse that pair.
func TestCorpusOutcomes(t *testing.T) {
	for _, entry := range corpusManifest(t) {
		t.Run(entry.file, func(t *testing.T) {
			full := filepath.Join(corpusDir, entry.file)
			src, err := os.ReadFile(full)
			require.NoError(t, err)

			decl := declaredElements(t, string(src))

			got, parseErr := loadFixture(full)

			switch entry.outcome {
			case resolves:
				require.NoError(t, parseErr)
				assertNothingDropped(t, decl, got)
			case unsupported:
				require.ErrorIs(t, parseErr, entry.sentinel)
				require.Equal(t, schema.Schema{}, got, "the model must be the zero value on error")
			default:
				t.Fatalf("outcome is %d, must be resolves or unsupported", entry.outcome)
			}
		})
	}
}

// assertNothingDropped is the direct check on the defect class this corpus exists
// for: a listener that ignores a grammar alternative drops the declaration and
// reports nothing, so a nil error alone proves nothing about the model.
//
// Which of the two forms applies is read off the syntax tree rather than declared
// per entry, so an entry cannot opt itself into the weaker one.
func assertNothingDropped(t *testing.T, src declared, got schema.Schema) {
	t.Helper()

	elements := len(got.Nodes) + len(got.Edges)
	if !src.declaresElements {
		// COPY OF and LIKE name a graph whose element types are not in this file,
		// so there is no count to compare. The model must still be non-empty:
		// resolving one of these to an empty schema is the defect itself, and the
		// equality below would hold vacuously at 0 == 0 and pass it.
		require.NotZero(t, elements,
			"a source that inherits its element types resolved to an empty model")
		return
	}
	require.NotZero(t, src.elementTypes,
		"a nested graph type body cannot be empty; if this trips, the count is wrong")
	require.Equal(t, src.elementTypes, elements,
		"%d element type declarations in the source, %d node and edge types in the model",
		src.elementTypes, elements)
}

// TestCorpusSpellingTraps pins the spelling trap described in the package
// comment, because it is silent: the wrong spelling differs from the working
// one by a single character. A comment alone rots; this fails if the parser
// moves.
func TestCorpusSpellingTraps(t *testing.T) {
	_, err := gql.New().Parse(strings.NewReader("CREATE GRAPH TYPE t COPY OF $gt"))
	require.True(t, isSyntaxError(err), "only a substituted parameter reference ($$) is a schema reference: %v", err)

	_, err = gql.New().Parse(strings.NewReader("CREATE GRAPH TYPE t COPY OF s/gt"))
	require.True(t, isSyntaxError(err), "an identifier is not a <schema reference>, so s/gt is not a path: %v", err)
	require.ErrorContains(t, err, `1:29 near "/"`)

	_, err = gql.New().Parse(strings.NewReader("CREATE GRAPH TYPE t COPY OF $$gt"))
	require.ErrorIs(t, err, gql.ErrReferenceParameter, "$$gt parses, and is refused as a reference parameter")
}

// TestIsValidFeature pins the corpusEntry.feature guard: the three special-case
// tokens and at least one real Annex D code are accepted, and a plausible-but-
// fabricated id is rejected. The rejection half is the one that matters — that
// is the class this bead exists to close (bd gqlc-cfj) and a check that admits
// any /^G../ shape would restore the fabrication hole with a regex over it.
func TestIsValidFeature(t *testing.T) {
	for _, v := range []string{"mandatory", "unsourced", "extension", "GG02", "GH02", "G002", "GV90"} {
		require.True(t, isValidFeature(v), "isValidFeature(%q) is false; a special-case token or real Annex D code must be accepted", v)
	}

	for _, v := range []string{"GG99", "GX99", "gg02", "GG02 ", "", "Mandatory", "unsourced ", "extension ", "Extension", "annexd"} {
		require.False(t, isValidFeature(v), "isValidFeature(%q) is true; a value outside the accepted set must be rejected", v)
	}
}
