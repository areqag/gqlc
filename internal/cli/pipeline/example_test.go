package pipeline_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/cli/pipeline"
)

// exampleConfig is the gqlc config of the example whose generated package
// the live AGE battery imports.
const exampleConfig = "../../../test/data/codegen/examples/age-with-sqlc/gqlc.yaml"

// TestExampleGraphPackageIsCurrent holds the committed gqlc output of
// test/data/codegen/examples/age-with-sqlc to what the current emitter
// generates from its inputs, file set and bytes. The example's README
// names the command that regenerates it.
func TestExampleGraphPackageIsCurrent(t *testing.T) {
	res, err := pipeline.Run(exampleConfig, backendRegistry(t))
	require.NoError(t, err)
	require.Empty(t, res.Diagnostics)
	require.Len(t, res.Targets, 1)
	target := res.Targets[0]

	entries, err := os.ReadDir(target.OutDir)
	require.NoError(t, err)
	var committed []string
	for _, e := range entries {
		committed = append(committed, e.Name())
	}
	var emitted []string
	for _, f := range target.Files {
		emitted = append(emitted, f.Path)
	}
	require.Equal(t, slices.Sorted(slices.Values(emitted)), slices.Sorted(slices.Values(committed)),
		"%s holds a different file set than the emitter generates; regenerate it", target.OutDir)

	for _, f := range target.Files {
		got, err := os.ReadFile(filepath.Join(target.OutDir, f.Path))
		require.NoError(t, err)
		require.Equal(t, string(f.Contents), string(got),
			"%s is stale; regenerate it with go run ./cmd/gqlc generate -f test/data/codegen/examples/age-with-sqlc/gqlc.yaml", f.Path)
	}
}
