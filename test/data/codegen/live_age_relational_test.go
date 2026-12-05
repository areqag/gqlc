//go:build codegen_live

// Generated AGE queries beside sqlc-generated SQL on one pool and in one
// transaction, as a project using both deploys them (bd gqlc-22cf5). Both
// sides are the packages examples/age-with-sqlc commits and runs, so the
// example is what this exercises.
//
// The name is spelled into the test-codegen-live-age recipe in the justfile
// and declared ArmAGE in internal/liverecipes.

package fixtures_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/appdb"
	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/graphdb"
	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/sqldb"
)

// exampleDir is the example module this file drives.
const exampleDir = "examples/age-with-sqlc"

// sharedQuerier is the interface spelling of the union appdb's structs
// embed. It holds while the two packages' query names do not collide.
type sharedQuerier interface {
	sqldb.Querier
	graphdb.Querier
}

var (
	_ sharedQuerier = appdb.Shared{}
	_ sharedQuerier = appdb.Owned{}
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

	t.Run("one transaction carries sqlc and gqlc writes together", func(t *testing.T) {
		schema, err := os.ReadFile(filepath.Join(exampleDir, "schema.sql"))
		require.NoError(t, err)
		_, err = pool.Exec(ctx, string(schema))
		require.NoError(t, err, "sqlc's schema, migrated unqualified over the same pool")

		const graph = "gqlc_shared_tx"
		users := sqldb.New(pool)
		people := graphdb.New(pool, graph)
		require.NoError(t, people.EnsureGraph(ctx), "ensure graph %s", graph)
		t.Cleanup(func() {
			require.NoError(t, people.DropGraph(ctx), "drop graph %s", graph)
		})

		// A direction opens the transaction one way and returns the union
		// over it and the call that ends it with the given outcome.
		directions := []struct {
			name string
			open func(t *testing.T) (q sharedQuerier, finish func(commit bool) error)
		}{
			{
				name: "pgx Begin, both WithTx",
				open: func(t *testing.T) (sharedQuerier, func(bool) error) {
					t.Helper()
					tx, err := pool.Begin(ctx)
					require.NoError(t, err, "begin")
					rollbackAtCleanup(ctx, t, tx)
					return appdb.NewShared(tx, users, people), func(commit bool) error {
						if commit {
							return tx.Commit(ctx)
						}
						return tx.Rollback(ctx)
					}
				},
			},
			{
				name: "gqlc Begin, sqlc WithTx on the Tx",
				open: func(t *testing.T) (sharedQuerier, func(bool) error) {
					t.Helper()
					o, err := appdb.BeginOwned(ctx, users, people)
					require.NoError(t, err, "begin")
					rollbackAtCleanup(ctx, t, o.Tx)
					return o, func(commit bool) error {
						if commit {
							return o.Commit(ctx)
						}
						return o.Rollback(ctx)
					}
				},
			},
		}

		// The order rows vary which side writes first; the first row to run
		// rolls back the Person label's first CREATE, which is label DDL, so
		// the next has to create it again.
		const sqlcStep, gqlcStep = "sqlc", "gqlc"
		orders := []struct {
			name  string
			steps []string
		}{
			{name: "gqlc then sqlc", steps: []string{gqlcStep, sqlcStep}},
			{name: "sqlc then gqlc", steps: []string{sqlcStep, gqlcStep}},
			{name: "gqlc, sqlc, gqlc", steps: []string{gqlcStep, sqlcStep, gqlcStep}},
		}

		row := 0
		for _, dir := range directions {
			for _, order := range orders {
				for _, commit := range []bool{false, true} {
					row++
					name := dir.name + "/" + order.name + "/rollback"
					if commit {
						name = dir.name + "/" + order.name + "/commit"
					}
					t.Run(name, func(t *testing.T) {
						q, finish := dir.open(t)

						// Ids are unique per row and per step, so a row reads
						// back only what it wrote.
						var userIDs, personIDs []int64
						for j, step := range order.steps {
							id := int64(10*row + j)
							switch step {
							case sqlcStep:
								require.NoError(t, q.CreateUser(ctx, sqldb.CreateUserParams{ID: id, Name: name}),
									"sqlc write on the shared tx")
								got, err := q.GetUserName(ctx, id)
								require.NoError(t, err, "the sqlc write is visible inside its transaction")
								require.Equal(t, name, got)
								userIDs = append(userIDs, id)
							case gqlcStep:
								require.NoError(t, q.CreatePerson(ctx, graphdb.CreatePersonParams{ID: id, Name: name}),
									"gqlc write on the shared tx")
								got, err := q.GetPersonName(ctx, id)
								require.NoError(t, err, "the gqlc write is visible inside its transaction")
								require.Equal(t, name, got)
								personIDs = append(personIDs, id)
							}
						}

						require.NoError(t, finish(commit))
						requireNoOpenTransaction(ctx, t, pool)

						for _, id := range userIDs {
							got, err := users.GetUserName(ctx, id)
							if commit {
								require.NoError(t, err, "sqlc row %d survives the commit", id)
								require.Equal(t, name, got)
							} else {
								require.ErrorIs(t, err, pgx.ErrNoRows, "sqlc row %d is discarded with the rollback", id)
							}
						}
						for _, id := range personIDs {
							got, err := people.GetPersonName(ctx, id)
							if commit {
								require.NoError(t, err, "gqlc write %d survives the commit", id)
								require.Equal(t, name, got)
							} else {
								require.ErrorIs(t, err, graphdb.ErrNoRows, "gqlc write %d is discarded with the rollback", id)
							}
						}
					})
				}
			}
		}

		// A caller holding the union writes one not-found check and one
		// finished-transaction check, pgx's, whichever package answered and
		// whichever way the transaction was opened (bd gqlc-w5del).
		for _, dir := range directions {
			t.Run(dir.name+"/pgx sentinels match both packages", func(t *testing.T) {
				q, finish := dir.open(t)
				const absent = -1
				_, sqlErr := q.GetUserName(ctx, absent)
				require.ErrorIs(t, sqlErr, pgx.ErrNoRows, "sqlc's not-found")
				_, gqlcErr := q.GetPersonName(ctx, absent)
				require.ErrorIs(t, gqlcErr, pgx.ErrNoRows, "gqlc's not-found, under pgx's check")
				require.ErrorIs(t, gqlcErr, graphdb.ErrNoRows, "gqlc's not-found, under its own check")
				require.True(t, gqlcErr == graphdb.ErrNoRows, "gqlc's not-found is the sentinel itself, so == still holds: %v", gqlcErr) //nolint:errorlint,testifylint // identity, not errors.Is or DeepEqual, is the property

				require.NoError(t, finish(true))
				require.ErrorIs(t, finish(true), pgx.ErrTxClosed, "a second Commit, under pgx's check")
			})
		}
		t.Run("a finished gqlc Tx's Commit is ErrTxDone and pgx.ErrTxClosed", func(t *testing.T) {
			gtx, err := people.Begin(ctx)
			require.NoError(t, err)
			rollbackAtCleanup(ctx, t, gtx)
			require.NoError(t, gtx.Commit(ctx))
			err = gtx.Commit(ctx)
			require.ErrorIs(t, err, graphdb.ErrTxDone)
			require.ErrorIs(t, err, pgx.ErrTxClosed)
			require.True(t, err == graphdb.ErrTxDone, "Commit returns the sentinel itself, so == still holds: %v", err) //nolint:errorlint,testifylint // identity, not errors.Is or DeepEqual, is the property
		})

		// A *graphdb.Tx is a pgx.Tx, so a handle bound to one is
		// transaction-bound and Begin on it must still be refused.
		t.Run("Begin is refused on a handle bound to a gqlc Tx", func(t *testing.T) {
			gtx, err := people.Begin(ctx)
			require.NoError(t, err)
			rollbackAtCleanup(ctx, t, gtx)
			for _, bound := range []*graphdb.Queries{graphdb.New(gtx, graph), people.WithTx(gtx)} {
				_, err := bound.Begin(ctx)
				require.ErrorContains(t, err, "gqlc: Begin on a transaction-bound Queries")
			}
		})
	})
}

// requireNoOpenTransaction asks the server whether any session of the app
// role is still inside a transaction. A row's absence checks cannot tell a
// rolled-back transaction from one that was abandoned or never ended:
// neither shows its writes to the pool.
func requireNoOpenTransaction(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var open int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM pg_stat_activity WHERE usename = $1 AND state LIKE 'idle in transaction%'", ageAppRole,
	).Scan(&open))
	require.Zero(t, open, "a session is still inside a transaction after the row finished it")
}
