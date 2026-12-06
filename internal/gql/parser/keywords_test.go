package parser

import (
	"maps"
	"slices"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/isobnf"
)

// nonReservedWords are ISO's <non-reserved word>s, from the BNF, and gqlc's
// extension keywords UUID and VECTOR. The parser needs no list of them: a
// non-reserved word is a regular identifier wherever the grammar wants a name,
// and a keyword wherever the grammar names it. The list is here to hold the
// two classes apart.
var nonReservedWords = append(slices.Clone(isobnf.NonReservedWords), extensionKeywords...)

// extensionKeywords are gqlc's keywords that ISO does not have. Both are
// non-reserved.
var extensionKeywords = []string{"UUID", "VECTOR"}

// TestReservedWords holds reservedWords to ISO's lists by content, not by
// count (bd gqlc-ie2fj.2.10): it is exactly <reserved word> and <pre-reserved
// word>, which the BNF spells out and internal/gql/isobnf vendors mechanically.
// Renaming YIELD to YIELDS, count kept, goes red here.
func TestReservedWords(t *testing.T) {
	iso := slices.Concat(isobnf.ReservedWords, isobnf.PreReservedWords)
	mustSameElements(t, iso, slices.Collect(maps.Keys(reservedWords)), "reservedWords is ISO's reserved and pre-reserved words")
	mustLen(t, reservedWords, 262, "ISO's 222 reserved and 40 pre-reserved words")
	mustLen(t, nonReservedWords, 50, "ISO's 48 non-reserved words, and UUID and VECTOR")
	for _, w := range extensionKeywords {
		mustFalse(t, slices.Contains(isobnf.NonReservedWords, w), "%s is gqlc's, not ISO's", w)
	}
	for w := range reservedWords {
		mustEqual(t, asciiUpper(w), w, "reserved words are kept in upper case")
	}
	for _, w := range nonReservedWords {
		mustFalse(t, isReserved(w), "%s is non-reserved", w)
	}
	for _, w := range []string{"match", "Match", "CREATE", "abstract", "element_id", "yield"} {
		mustTrue(t, isReserved(w), "%s", w)
	}
	for _, w := range []string{"graph", "\u017fchema", "creat", "CREATED", "YIELDS", ""} {
		mustFalse(t, isReserved(w), "%q", w)
	}
}

func TestASCIIUpper(t *testing.T) {
	mustEqual(t, "MATCH", asciiUpper("match"))
	mustEqual(t, "\u017fCHEMA", asciiUpper("\u017fchema"), "only ASCII letters change")
	mustEqual(t, "\u00e4B", asciiUpper("\u00e4b"))
	mustEqual(t, "X1_", asciiUpper("x1_"))
	mustEqual(t, "ABC", asciiUpper("ABC"))
}
