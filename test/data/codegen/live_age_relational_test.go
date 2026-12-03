//go:build codegen_live

// Generated AGE queries beside ordinary relational SQL on one pool, as a
// project that also uses sqlc deploys them (bd gqlc-22cf5). The relational
// statements are written out by hand in sqlc's shape: unqualified names, run
// through the pool or through the pgx.Tx that sqlc's WithTx would be handed.
//
// The name is spelled into the test-codegen-live-age recipe in the justfile
// and declared ArmAGE in internal/liverecipes.

package fixtures_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	mixedage "github.com/areqag/gqlc/test/data/codegen/valid/mixed_read_write_batch/golden/apache-age-pgx-v5"
	writeonlyage "github.com/areqag/gqlc/test/data/codegen/valid/write_only_batch/golden/apache-age-pgx-v5"
)

// TestAGEServesARelationalAppOnTheSamePool runs as ageAppRole with one grant
// beyond ageAppGrants: CREATE on public, which PostgreSQL 15 and later give
// only to the database owner and which a migration run as the app role needs
// whatever gqlc does. Both subtests fail when SessionInit puts ag_catalog
// ahead of the role's own schemas: the unqualified CREATE TABLE then targets
// ag_catalog, where this role may not create.
func TestAGEServesARelationalAppOnTheSamePool(t *testing.T) {
	if os.Getenv("GQLC_SKIP_LIVE") != "" {
		t.Skip("GQLC_SKIP_LIVE set; skipping live backend containers")
	}
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)

	endpoint := startAGEContainer(ctx, t)
	createAGEAppRole(ctx, t, endpoint)
	ageExecAsSuperuser(ctx, t, endpoint, ageDatabase, "GRANT CREATE ON SCHEMA public TO "+ageAppRole)
	dsn := ageDSN(endpoint, ageAppRole, ageAppPassword, ageDatabase)
	pool := openAGEPool(ctx, t, dsn, ageSessionInit)

	t.Run("unqualified DDL lands in the role's own schema", func(t *testing.T) {
		_, err := pool.Exec(ctx, "CREATE TABLE gqlc_migrated (id bigint PRIMARY KEY)")
		require.NoError(t, err, "a migration's unqualified CREATE TABLE over a SessionInit'd pool")

		var schema string
		require.NoError(t, pool.QueryRow(ctx,
			"SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relname = 'gqlc_migrated'",
		).Scan(&schema))
		require.Equal(t, "public", schema, "the table must land where the role's own search_path puts it, not in ag_catalog")

		// A connection that never ran SessionInit — psql, a migration tool's
		// own pool — has to find the table by the same unqualified name.
		plain, err := pgx.Connect(ctx, dsn)
		require.NoError(t, err, "connect without session init")
		t.Cleanup(func() {
			if err := plain.Close(ctx); err != nil {
				t.Logf("close plain connection: %v", err)
			}
		})
		var n int
		require.NoError(t, plain.QueryRow(ctx, "SELECT count(*) FROM gqlc_migrated").Scan(&n))
	})

	t.Run("one pgx.Tx carries relational and graph writes together", func(t *testing.T) {
		_, err := pool.Exec(ctx, "CREATE TABLE gqlc_accounts (id bigint PRIMARY KEY, name text NOT NULL)")
		require.NoError(t, err, "the relational schema, migrated unqualified over the same pool")

		const graph = "gqlc_shared_tx"
		writes := writeonlyage.New(pool, graph)
		reads := mixedage.New(pool, graph)
		require.NoError(t, writes.EnsureGraph(ctx), "ensure graph %s", graph)
		t.Cleanup(func() {
			require.NoError(t, writes.DropGraph(ctx), "drop graph %s", graph)
		})

		// Each row writes in its own order and then finishes the tx, so the
		// call order of relational and graph statements inside one tx is
		// what varies. The first row rolls back Person's first CREATE, which
		// is label DDL, so the next row has to create the label again.
		const sql, cypher = "sql", "cypher"
		for i, tc := range []struct {
			name    string
			steps   []string
			finish  func(pgx.Tx, context.Context) error
			visible bool
		}{
			{name: "graph then relational, rollback", steps: []string{cypher, sql}, finish: pgx.Tx.Rollback},
			{name: "graph then relational, commit", steps: []string{cypher, sql}, finish: pgx.Tx.Commit, visible: true},
			{name: "relational then graph, rollback", steps: []string{sql, cypher}, finish: pgx.Tx.Rollback},
			{name: "relational then graph, commit", steps: []string{sql, cypher}, finish: pgx.Tx.Commit, visible: true},
			{name: "graph, relational, graph, rollback", steps: []string{cypher, sql, cypher}, finish: pgx.Tx.Rollback},
			{name: "graph, relational, graph, commit", steps: []string{cypher, sql, cypher}, finish: pgx.Tx.Commit, visible: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				tx, err := pool.Begin(ctx)
				require.NoError(t, err, "begin")
				t.Cleanup(func() { _ = tx.Rollback(ctx) })

				// Ids are unique per row and per step, so a row reads back
				// only what it wrote.
				var relIDs, graphIDs []int64
				for j, step := range tc.steps {
					id := int64(10*(i+1) + j)
					switch step {
					case sql:
						_, err := tx.Exec(ctx, "INSERT INTO gqlc_accounts (id, name) VALUES ($1, $2)", id, tc.name)
						require.NoError(t, err, "relational insert on the shared tx")
						relIDs = append(relIDs, id)
					case cypher:
						require.NoError(t, writes.WithTx(tx).CreatePerson(ctx, writeonlyage.CreatePersonParams{Id: id, Name: tc.name}),
							"graph write on the shared tx")
						got, err := reads.WithTx(tx).GetPersonName(ctx, id)
						require.NoError(t, err, "the graph write is visible inside the transaction it joined")
						require.Equal(t, tc.name, got)
						graphIDs = append(graphIDs, id)
					}
				}

				require.NoError(t, tc.finish(tx, ctx))

				for _, id := range relIDs {
					var rows int
					require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM gqlc_accounts WHERE id = $1", id).Scan(&rows))
					if tc.visible {
						require.Equal(t, 1, rows, "relational row %d survives the commit", id)
					} else {
						require.Zero(t, rows, "relational row %d is discarded with the rollback", id)
					}
				}
				for _, id := range graphIDs {
					got, err := reads.GetPersonName(ctx, id)
					if tc.visible {
						require.NoError(t, err, "graph write %d survives the commit", id)
						require.Equal(t, tc.name, got)
					} else {
						require.ErrorIs(t, err, mixedage.ErrNoRows, "graph write %d is discarded with the rollback", id)
					}
				}
			})
		}
	})
}
