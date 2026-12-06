package isobnf_test

import (
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/gql/isobnf"
	ddl "github.com/chibidi-io/gqlc/internal/schema/gql/isobnf"
)

func TestProductionsSortedAndUnique(t *testing.T) {
	require.True(t, sort.StringsAreSorted(isobnf.Productions))
	seen := map[string]bool{}
	for _, p := range isobnf.Productions {
		require.False(t, seen[p], "duplicate %q", p)
		seen[p] = true
	}
}

// TestSnapshotCardinality pins the artefact's size. It moves only when ISO
// publishes a new edition.
func TestSnapshotCardinality(t *testing.T) {
	require.Len(t, isobnf.Productions, 814)
	require.Len(t, isobnf.Productions, ddl.TotalProductions)
}

// TestSameArtefactAsTheDDLClosure holds that both vendored lists come from one
// artefact: the same digest, and the DDL closure a subset of the whole.
func TestSameArtefactAsTheDDLClosure(t *testing.T) {
	require.Equal(t, ddl.SourceSHA256, isobnf.SourceSHA256)
	require.Subset(t, isobnf.Productions, ddl.DDLClosure)
}

// TestProseOnly pins the productions that defer to the Syntax Rules: 23, all
// of them productions, sorted.
func TestProseOnly(t *testing.T) {
	require.Len(t, isobnf.ProseOnly, 23)
	require.True(t, sort.StringsAreSorted(isobnf.ProseOnly))
	for _, p := range isobnf.ProseOnly {
		require.Contains(t, isobnf.Productions, p)
	}
}

// TestKeywordLists pins the three keyword lists to their productions' sizes,
// and holds them sorted and apart: a word is in at most one of them.
func TestKeywordLists(t *testing.T) {
	for _, c := range []struct {
		words []string
		n     int
	}{
		{isobnf.ReservedWords, 222},
		{isobnf.PreReservedWords, 40},
		{isobnf.NonReservedWords, 48},
	} {
		require.Len(t, c.words, c.n)
		require.True(t, sort.StringsAreSorted(c.words))
	}
	seen := map[string]bool{}
	for _, words := range [][]string{isobnf.ReservedWords, isobnf.PreReservedWords, isobnf.NonReservedWords} {
		for _, w := range words {
			require.False(t, seen[w], "%s is in two keyword lists", w)
			seen[w] = true
		}
	}
}
