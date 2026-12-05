package fixtures_test

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/graphdb"
)

// TestAGESentinelsMatchPgxs pins what lets a caller mixing sqlc and gqlc
// on apache-age-pgx-v5 write one not-found check and one closed-
// transaction check (bd gqlc-w5del): each sentinel matches pgx's of the
// same meaning, and only that one, while its own identity and message are
// unchanged. The package is the age-with-sqlc example's, which
// TestExampleGraphPackageIsCurrent holds equal to the emitter's output.
// No container: the live half, a real :one miss and a real double Commit,
// is in TestAGEServesARelationalAppOnTheSamePool.
func TestAGESentinelsMatchPgxs(t *testing.T) {
	rows := []struct {
		name     string
		sentinel error
		pgx      error
		other    error
		message  string
	}{
		{
			name:     "ErrNoRows",
			sentinel: graphdb.ErrNoRows,
			pgx:      pgx.ErrNoRows,
			other:    pgx.ErrTxClosed,
			message:  "gqlc: no rows in result set",
		},
		{
			name:     "ErrTxDone",
			sentinel: graphdb.ErrTxDone,
			pgx:      pgx.ErrTxClosed,
			other:    pgx.ErrNoRows,
			message:  "gqlc: transaction has already been committed or rolled back",
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			wrapped := fmt.Errorf("GetPersonName: %w", row.sentinel)
			require.ErrorIs(t, wrapped, row.sentinel)
			require.ErrorIs(t, wrapped, row.pgx)
			require.NotErrorIs(t, wrapped, row.other)
			require.Equal(t, row.message, row.sentinel.Error())
		})
	}
}
