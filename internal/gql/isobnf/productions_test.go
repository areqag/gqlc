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
