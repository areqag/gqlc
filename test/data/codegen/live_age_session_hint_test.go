//go:build codegen_live

// Generated methods on a connection that never ran SessionInit, as a pool
// built without AfterConnect hands one out (bd gqlc-llvmr).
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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/graphdb"
	certifiedlistelementage "github.com/chibidi-io/gqlc/test/data/codegen/valid/certified_list_element/golden/apache-age-pgx-v5"
	writeexecnullableparamage "github.com/chibidi-io/gqlc/test/data/codegen/valid/write_exec_nullable_param/golden/apache-age-pgx-v5"
)

// requireSessionHint requires err to be the server's error with the code a
// session without SessionInit was measured to get, and to name pkg's
// SessionInit.
func requireSessionHint(t *testing.T, err error, pkg, code string) {
	t.Helper()
	require.Error(t, err)
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr, "the server's error is still reachable with errors.As")
	require.Equal(t, code, pgErr.Code, "%v", err)
	require.Contains(t, err.Error(), "(gqlc: has this connection run "+pkg+".SessionInit?")
}

// connectWithoutSessionInit opens the connection a pool built without
// AfterConnect would hand out.
func connectWithoutSessionInit(ctx context.Context, t *testing.T, dsn string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(ctx, dsn)
	require.NoError(t, err, "connect without session init")
	t.Cleanup(func() {
		if err := conn.Close(ctx); err != nil {
			t.Logf("close connection: %v", err)
		}
	})
	return conn
}

// TestAGEExplainsAConnectionThatSkippedSessionInit drives every failure
// sessionHint matches on against the server. The graphs are created and
// populated through a pool that runs SessionInit, as a deployment's
// startup would, and queried through a connection that did not.
func TestAGEExplainsAConnectionThatSkippedSessionInit(t *testing.T) {
	if os.Getenv("GQLC_SKIP_LIVE") != "" {
		t.Skip("GQLC_SKIP_LIVE set; skipping live backend containers")
	}
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)

	t.Run("AGE preloaded", func(t *testing.T) {
		t.Parallel()
		endpoint := startAGEContainer(ctx, t)
		createAGEAppRole(ctx, t, endpoint)
		dsn := ageDSN(endpoint, ageAppRole, ageAppPassword, ageDatabase)
		pool := openAGEPool(ctx, t, dsn, ageSessionInit)

		// populated has the Person label and one vertex in it; unlabelled
		// has no label at all.
		const populated, unlabelled = "gqlc_hint_populated", "gqlc_hint_unlabelled"
		for _, graph := range []string{populated, unlabelled} {
			q := graphdb.New(pool, graph)
			require.NoError(t, q.EnsureGraph(ctx), "ensure graph %s", graph)
			t.Cleanup(func() { require.NoError(t, q.DropGraph(ctx), "drop graph %s", graph) })
		}
		require.NoError(t, graphdb.New(pool, populated).CreatePerson(ctx, graphdb.CreatePersonParams{ID: 1, Name: "a"}))

		skipped := connectWithoutSessionInit(ctx, t, dsn)
		tag := "x"
		for _, tc := range []struct {
			name string
			pkg  string
			code string
			call func() error
		}{
			{"WHERE comparison", "graphdb", "22023", func() error {
				_, err := graphdb.New(skipped, populated).GetPersonName(ctx, 1)
				return err
			}},
			{"first CREATE of a label", "graphdb", "42704", func() error {
				return graphdb.New(skipped, unlabelled).CreatePerson(ctx, graphdb.CreatePersonParams{ID: 2, Name: "b"})
			}},
			{"EnsureGraph of a new graph", "graphdb", "42704", func() error {
				return graphdb.New(skipped, "gqlc_hint_new").EnsureGraph(ctx)
			}},
			{"arithmetic", "certifiedlistelement", "42883", func() error {
				_, err := certifiedlistelementage.New(skipped, populated).PersonFoldPair(ctx)
				return err
			}},
			{"property-map MATCH", "writeexecnullableparam", "42883", func() error {
				return writeexecnullableparamage.New(skipped, populated).RemoveByTag(ctx, &tag)
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				requireSessionHint(t, tc.call(), tc.pkg, tc.code)
			})
		}

		// Measured, not chosen: a comparison that meets no row is never
		// evaluated, so the connection answers as one that ran SessionInit
		// does. Nothing in the generated code reaches this case.
		t.Run("a WHERE over an absent label answers as a SessionInit'd connection does", func(t *testing.T) {
			_, err := graphdb.New(skipped, unlabelled).GetPersonName(ctx, 1)
			require.ErrorIs(t, err, graphdb.ErrNoRows)
			require.ErrorIs(t, err, pgx.ErrNoRows)
			_, err = graphdb.New(pool, unlabelled).GetPersonName(ctx, 1)
			require.ErrorIs(t, err, graphdb.ErrNoRows)
		})

		t.Run("the same calls through SessionInit carry no hint", func(t *testing.T) {
			got, err := graphdb.New(pool, populated).GetPersonName(ctx, 1)
			require.NoError(t, err)
			require.Equal(t, "a", got)
			_, err = certifiedlistelementage.New(pool, populated).PersonFoldPair(ctx)
			require.NoError(t, err)
			require.NoError(t, writeexecnullableparamage.New(pool, populated).RemoveByTag(ctx, &tag))

			_, err = graphdb.New(pool, "gqlc_hint_absent").GetPersonName(ctx, 1)
			var pgErr *pgconn.PgError
			require.ErrorAs(t, err, &pgErr)
			require.Equal(t, "3F000", pgErr.Code, "%v", err)
			require.NotContains(t, err.Error(), "SessionInit")
		})
	})

	// The image's command preloads AGE, so the first row here needs a
	// server started without it: then the library is loaded by whatever
	// evaluates an AGE function first, which SessionInit's canary does and
	// a bare cypher() call does not.
	t.Run("AGE not preloaded", func(t *testing.T) {
		t.Parallel()
		endpoint := startAGEContainerCmd(ctx, t, []string{"postgres"})
		createAGEAppRole(ctx, t, endpoint)
		dsn := ageDSN(endpoint, ageAppRole, ageAppPassword, ageDatabase)
		pool := openAGEPool(ctx, t, dsn, ageSessionInit)

		const graph = "gqlc_hint_unloaded"
		q := graphdb.New(pool, graph)
		require.NoError(t, q.EnsureGraph(ctx))
		t.Cleanup(func() { require.NoError(t, q.DropGraph(ctx), "drop graph %s", graph) })
		require.NoError(t, q.CreatePerson(ctx, graphdb.CreatePersonParams{ID: 1, Name: "a"}))

		skipped := connectWithoutSessionInit(ctx, t, dsn)
		_, err := graphdb.New(skipped, graph).GetPersonName(ctx, 1)
		requireSessionHint(t, err, "graphdb", "XX000")
	})
}
