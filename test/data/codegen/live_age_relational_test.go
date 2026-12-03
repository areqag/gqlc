//go:build codegen_live

// Generated AGE queries beside sqlc-generated SQL on one pool and in one
// transaction, as a project using both deploys them (bd gqlc-22cf5). The sqlc
// side is real sqlc output, committed under sqlc/ with the inputs that
// regenerate it.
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
	"github.com/stretchr/testify/require"

	"github.com/areqag/gqlc/test/data/codegen/sqlc/sqldb"
	tsage "github.com/areqag/gqlc/test/data/codegen/valid/timestamp_property_roundtrip/golden/apache-age-pgx-v5"
)

// Both generated packages name their handle Queries, so a struct cannot embed
// the two under that name. Aliases give the embedded fields distinct names and
// both method sets still promote; WithTx, declared by both at the same depth,
// is the one selector left ambiguous.
type (
	sqlcQueries = sqldb.Queries
	gqlcQueries = tsage.Queries
)

// sharedTxQueries is the one value a consumer holds over a shared transaction:
// sqlc's queries and gqlc's, side by side.
type sharedTxQueries struct {
	*sqlcQueries
	*gqlcQueries
}

// sharedQuerier is the interface spelling of the same union. It holds while
// the two packages' query names do not collide.
type sharedQuerier interface {
	sqldb.Querier
	tsage.Querier
}

var _ sharedQuerier = sharedTxQueries{}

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
		schema, err := os.ReadFile(filepath.Join("sqlc", "schema.sql"))
		require.NoError(t, err)
		_, err = pool.Exec(ctx, string(schema))
		require.NoError(t, err, "sqlc's schema, migrated unqualified over the same pool")

		const graph = "gqlc_shared_tx"
		users := sqldb.New(pool)
		events := tsage.New(pool, graph)
		require.NoError(t, events.EnsureGraph(ctx), "ensure graph %s", graph)
		t.Cleanup(func() {
			require.NoError(t, events.DropGraph(ctx), "drop graph %s", graph)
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
					tx, err := pool.Begin(ctx)
					require.NoError(t, err, "begin")
					t.Cleanup(func() { _ = tx.Rollback(ctx) })
					q := sharedTxQueries{sqlcQueries: users.WithTx(tx), gqlcQueries: events.WithTx(tx)}
					return q, func(commit bool) error {
						if commit {
							return tx.Commit(ctx)
						}
						return tx.Rollback(ctx)
					}
				},
			},
		}

		// The order rows vary which side writes first; the first row to run
		// rolls back the Event label's first CREATE, which is label DDL, so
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
						var userIDs, eventIDs []int64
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
								require.NoError(t, q.AddEvent(ctx, tsage.AddEventParams{Id: id, OccurredAt: sharedTxInstant(id)}),
									"gqlc write on the shared tx")
								got, err := q.EventAt(ctx, id)
								require.NoError(t, err, "the gqlc write is visible inside its transaction")
								require.True(t, sharedTxInstant(id).Equal(got), "event %d read back as %v", id, got)
								eventIDs = append(eventIDs, id)
							}
						}

						require.NoError(t, finish(commit))

						for _, id := range userIDs {
							got, err := users.GetUserName(ctx, id)
							if commit {
								require.NoError(t, err, "sqlc row %d survives the commit", id)
								require.Equal(t, name, got)
							} else {
								require.ErrorIs(t, err, pgx.ErrNoRows, "sqlc row %d is discarded with the rollback", id)
							}
						}
						for _, id := range eventIDs {
							got, err := events.EventAt(ctx, id)
							if commit {
								require.NoError(t, err, "gqlc write %d survives the commit", id)
								require.True(t, sharedTxInstant(id).Equal(got))
							} else {
								require.ErrorIs(t, err, tsage.ErrNoRows, "gqlc write %d is discarded with the rollback", id)
							}
						}
					})
				}
			}
		}
	})
}

// sharedTxInstant is the instant the event with this id is written at.
func sharedTxInstant(id int64) time.Time {
	return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC).Add(time.Duration(id) * time.Second)
}
