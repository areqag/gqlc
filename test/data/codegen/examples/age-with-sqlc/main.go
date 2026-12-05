// Command age-with-sqlc writes a user through sqlc and a person through
// gqlc in one PostgreSQL transaction, opened each of the two ways.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/appdb"
	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/graphdb"
	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/sqldb"
)

//go:embed schema.sql
var schema string

func main() {
	if err := run(context.Background(), os.Getenv("DATABASE_URL")); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dsn string) error {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return err
	}
	cfg.AfterConnect = graphdb.SessionInit
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	users := sqldb.New(pool)
	graph := graphdb.New(pool, "social")

	// Startup, outside any transaction.
	if _, err := pool.Exec(ctx, schema); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := graph.EnsureGraph(ctx); err != nil {
		return err
	}

	if err := sqlcWay(ctx, pool, users, graph); err != nil {
		return err
	}
	if err := gqlcWay(ctx, users, graph); err != nil {
		return err
	}

	for _, id := range []int64{1, 2} {
		user, uerr := users.GetUserName(ctx, id)
		person, perr := graph.GetPersonName(ctx, id)
		if _, err := fmt.Fprintf(os.Stdout, "id %d: user %q (%v), person %q (%v)\n", id, user, uerr, person, perr); err != nil {
			return err
		}
	}
	return nil
}

// sqlcWay opens a pgx.Tx, binds both packages to it, and commits.
func sqlcWay(ctx context.Context, pool *pgxpool.Pool, users *sqldb.Queries, graph *graphdb.Queries) (err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback(ctx))
		}
	}()
	q := appdb.NewShared(tx, users, graph)
	if err := q.CreateUser(ctx, sqldb.CreateUserParams{ID: 1, Name: "Ada"}); err != nil {
		return err
	}
	if err := q.CreatePerson(ctx, graphdb.CreatePersonParams{ID: 1, Name: "Ada"}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// gqlcWay opens the transaction with graphdb's Begin, binds sqlc to the
// *graphdb.Tx, and rolls back, so neither write is kept.
func gqlcWay(ctx context.Context, users *sqldb.Queries, graph *graphdb.Queries) (err error) {
	o, err := appdb.BeginOwned(ctx, users, graph)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, o.Rollback(ctx))
		}
	}()
	if err := o.CreatePerson(ctx, graphdb.CreatePersonParams{ID: 2, Name: "Grace"}); err != nil {
		return err
	}
	if err := o.CreateUser(ctx, sqldb.CreateUserParams{ID: 2, Name: "Grace"}); err != nil {
		return err
	}
	return o.Rollback(ctx)
}
